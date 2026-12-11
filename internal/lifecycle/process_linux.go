package lifecycle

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
	"github.com/PapilioVPN/xray-node/internal/logstream"
	"github.com/PapilioVPN/xray-node/internal/stats"

	observatory "github.com/xtls/xray-core/app/observatory/command"
	routes "github.com/xtls/xray-core/app/router/command"
	"github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/credentials/insecure"
)

type process struct {
	cmd                 *exec.Cmd
	done                chan struct{}
	err                 error // Set before done is closed.
	logs                *logstream.Buffer
	conn                *grpc.ClientConn
	stats               command.StatsServiceClient
	routes              routes.RoutingServiceClient
	observatory         observatory.ObservatoryServiceClient
	excludedLatencyTags map[string]bool
	id                  string
	binary              os.FileInfo
	inboundSockets      []ownedSocket
	stopping            atomic.Bool
}

func spawn(settings Settings, dir string, native config.Prepared, id string, logs *logstream.Buffer) (*process, error) {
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
		grpc.WithConnectParams(grpc.ConnectParams{Backoff: delay, MinConnectTimeout: probeLimit}),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(8<<10)),
		grpc.WithDisableRetry(),
	)
	if err != nil {
		stdout.Close()
		return nil, err
	}

	cmd := exec.Command(settings.Binary, "run", "-config", "stdin:", "-format", "json")
	cmd.Dir = settings.WorkDir
	cmd.Stdin = bytes.NewReader(native.JSON)
	cmd.Stdout, cmd.Stderr = writer, writer
	cmd.WaitDelay = time.Second
	if settings.Assets != "" {
		cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+settings.Assets)
	}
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

	p := &process{cmd: cmd, done: make(chan struct{}), logs: logs,
		conn: conn, stats: command.NewStatsServiceClient(conn), routes: routes.NewRoutingServiceClient(conn), id: id, binary: binary}
	p.excludedLatencyTags = native.ExcludedLatencyTags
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

func (p *process) sameExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && os.SameFile(info, p.binary) && info.Size() == p.binary.Size() &&
		info.ModTime().Equal(p.binary.ModTime())
}

func (p *process) exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (p *process) ready(ctx context.Context, wait bool) error {
	_, err := stats.Probe(ctx, p.stats, wait)
	return err
}

func (p *process) stop() error {
	if p.exited() {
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

func binaryVersion(ctx context.Context, path string) (string, error) {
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
