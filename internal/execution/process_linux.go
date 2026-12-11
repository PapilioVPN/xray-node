package execution

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/PapilioVPN/xray-node/internal/config"
	"github.com/PapilioVPN/xray-node/internal/inventory"
	"github.com/PapilioVPN/xray-node/internal/logstream"
	"github.com/PapilioVPN/xray-node/internal/routing"
	"github.com/PapilioVPN/xray-node/internal/stats"
	"github.com/fsnotify/fsnotify"

	observatory "github.com/xtls/xray-core/app/observatory/command"
	handler "github.com/xtls/xray-core/app/proxyman/command"
	routes "github.com/xtls/xray-core/app/router/command"
	"github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
)

const ProbeLimit = 3 * time.Second

type Settings struct {
	Binary  string
	WorkDir string
	Assets  string
}

type Process struct {
	cmd            *exec.Cmd
	done           chan struct{}
	err            error // Set before done is closed.
	logs           *logstream.Buffer
	conn           *grpc.ClientConn
	stats          command.StatsServiceClient
	handlers       handler.HandlerServiceClient
	routes         routes.RoutingServiceClient
	observatory    observatory.ObservatoryServiceClient
	id             string
	binary         os.FileInfo
	inboundSockets []ownedSocket
	stopping       atomic.Bool
}

// Start takes ownership of dir and returns only once the native API is ready.
func Start(ctx context.Context, watch *fsnotify.Watcher, settings Settings, dir string, native config.Prepared, id string, logs *logstream.Buffer) (*Process, error) {
	candidates := absentSockets(native.UnixInbounds)
	p, err := spawn(settings, dir, native, id, logs)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("spawn Xray: %w", err)
	}
	if err := waitForSocket(ctx, watch, filepath.Join(dir, "api.sock"), p); err != nil {
		_ = p.Stop()
		if p.Exited() && p.err != nil {
			return nil, fmt.Errorf("Xray exited before readiness: %w", p.err)
		}
		return nil, fmt.Errorf("Xray API not ready: %w", err)
	}
	p.inboundSockets = captureSockets(candidates)
	return p, nil
}

func (p *Process) InventoryTarget() inventory.Target {
	return inventory.Target{Service: p.handlers, ExecutionID: p.id, Done: p.done}
}

func (p *Process) RoutingTarget() routing.Target {
	return routing.Target{Service: p.routes, ExecutionID: p.id, Done: p.done}
}

func (p *Process) StatsTarget(excluded map[string]bool) stats.Target {
	return stats.Target{Service: p.stats, ExecutionID: p.id, Done: p.done, Observatory: p.observatory, ExcludedLatencyTags: excluded}
}

func (p *Process) Connection() *grpc.ClientConn { return p.conn }
func (p *Process) ID() string                   { return p.id }
func (p *Process) PID() int                     { return p.cmd.Process.Pid }
func (p *Process) Stopping() bool               { return p.stopping.Load() }
func (p *Process) Logs() *logstream.Cursor      { return p.logs.Subscribe() }
func (p *Process) CleanSockets() error          { return removeOwnedSockets(p.inboundSockets) }

func spawn(settings Settings, dir string, native config.Prepared, id string, logs *logstream.Buffer) (*Process, error) {
	binary, err := os.Stat(settings.Binary)
	if err != nil {
		return nil, err
	}
	stdout, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer writer.Close()

	// bind can publish the socket a moment before listen completes.
	delay := backoff.DefaultConfig
	delay.BaseDelay = 20 * time.Millisecond
	conn, err := grpc.NewClient("unix://"+filepath.Join(dir, "api.sock"),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{Backoff: delay, MinConnectTimeout: ProbeLimit}),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(8<<10)),
		grpc.WithDisableRetry(),
	)
	if err != nil {
		stdout.Close()
		return nil, err
	}

	cmd := exec.Command(settings.Binary, "run", "-config", "stdin:", "-format", "json")
	settings.configure(cmd)
	cmd.Stdin = bytes.NewReader(native.JSON)
	cmd.Stdout, cmd.Stderr = writer, writer
	files, err := logstream.OpenFiles(settings.WorkDir, native.AccessLog, native.ErrorLog)
	if err != nil {
		conn.Close()
		stdout.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		files.Close()
		conn.Close()
		stdout.Close()
		return nil, err
	}

	p := &Process{cmd: cmd, done: make(chan struct{}), logs: logs,
		conn: conn, handlers: handler.NewHandlerServiceClient(conn), stats: command.NewStatsServiceClient(conn), routes: routes.NewRoutingServiceClient(conn), id: id, binary: binary}
	if native.Observatory {
		p.observatory = observatory.NewObservatoryServiceClient(conn)
	}
	go func() {
		read := make(chan struct{})
		go func() {
			p.logs.Capture(stdout, files)
			close(read)
		}()
		p.err = cmd.Wait()
		// In the normal case EOF drains all remaining output. A deadline also
		// frees the log reader if a descendant inherited the pipe.
		_ = stdout.SetReadDeadline(time.Now().Add(time.Second))
		<-read
		_ = stdout.Close()
		files.Close()
		if !p.stopping.Load() {
			line := "Xray process exited unexpectedly"
			if p.err != nil {
				line += ": " + p.err.Error()
			}
			p.logs.Publish(line)
		}
		_ = conn.Close()
		_ = os.RemoveAll(dir)
		close(p.done)
	}()
	return p, nil
}

func (p *Process) SameExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && os.SameFile(info, p.binary) && info.Size() == p.binary.Size() &&
		info.ModTime().Equal(p.binary.ModTime())
}

func (p *Process) Exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (p *Process) Ready(ctx context.Context, wait bool) error {
	_, err := stats.Probe(ctx, p.stats, wait)
	return err
}

func (p *Process) Stop() error {
	if p.Exited() {
		return nil
	}
	p.stopping.Store(true)
	err := p.cmd.Process.Signal(syscall.SIGTERM)
	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	select {
	case <-p.done:
		return nil
	case <-timer.C:
	}
	if err := p.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	<-p.done
	return nil
}

func Version(ctx context.Context, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "version")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	fields := strings.Fields(strings.SplitN(string(out), "\n", 2)[0])
	if len(fields) < 2 || fields[0] != "Xray" {
		return "", fmt.Errorf("unrecognized Xray version")
	}
	return fields[1], nil
}
