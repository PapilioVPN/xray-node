package xray

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

type State string

const (
	Stopped  State = "stopped"
	Running  State = "running"
	Stopping State = "stopping"
	Exited   State = "exited"
)

var (
	ErrClosed           = errors.New("instance is closed")
	ErrStopping         = errors.New("execution is stopping")
	ErrExecutionChanged = errors.New("execution does not match")
	idPattern           = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
)

type Config struct {
	ID            string
	Binary        string
	ConfigFile    string
	EngineVersion string
	StopGrace     time.Duration
}

type Status struct {
	InstanceID    string    `json:"instance_id"`
	EngineVersion string    `json:"engine_version"`
	State         State     `json:"state"`
	ExecutionID   string    `json:"execution_id,omitempty"`
	PID           int       `json:"pid,omitempty"`
	StartedAt     time.Time `json:"started_at,omitzero"`
	FinishedAt    time.Time `json:"finished_at,omitzero"`
	ExitCode      *int      `json:"exit_code,omitempty"`
	ExitSignal    string    `json:"exit_signal,omitempty"`
}

type Instance struct {
	cfg    Config
	mu     sync.Mutex
	status Status
	child  *execution
	closed bool
}

type execution struct {
	process *os.Process
	done    chan struct{}
	timer   *time.Timer
	forced  chan struct{}
	final   Status
}

func New(ctx context.Context, cfg Config) (*Instance, error) {
	if !idPattern.MatchString(cfg.ID) || cfg.StopGrace <= 0 || cfg.StopGrace > 5*time.Second {
		return nil, errors.New("invalid instance ID or stop grace")
	}
	for _, path := range []string{cfg.Binary, cfg.ConfigFile} {
		if !filepath.IsAbs(path) {
			return nil, errors.New("binary and config require absolute paths")
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("not a regular file: %s", path)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cfg.Binary, "version")
	cmd.Env = []string{}
	cmd.WaitDelay = time.Second
	var out versionOutput
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("read Xray version: %w", err)
	}
	v := strings.Fields(out.buf.String())
	if len(v) < 2 || v[0] != "Xray" || v[1] != cfg.EngineVersion {
		return nil, fmt.Errorf("binary does not report Xray version %s", cfg.EngineVersion)
	}
	return &Instance{cfg: cfg, status: Status{
		InstanceID: cfg.ID, EngineVersion: v[1], State: Stopped,
	}}, nil
}

type versionOutput struct{ buf bytes.Buffer }

func (w *versionOutput) Write(p []byte) (int, error) {
	if len(p) > 4096-w.buf.Len() {
		return 0, errors.New("version output exceeds 4096 bytes")
	}
	return w.buf.Write(p)
}

func (n *Instance) Status() Status {
	n.mu.Lock()
	defer n.mu.Unlock()
	return copyStatus(n.status)
}

func copyStatus(s Status) Status {
	if s.ExitCode != nil {
		code := *s.ExitCode
		s.ExitCode = &code
	}
	return s
}

// Start acknowledges process creation, not native readiness. Once created, the
// process belongs to the instance even if the request context is canceled.
func (n *Instance) Start(ctx context.Context) (Status, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	if n.closed {
		return Status{}, ErrClosed
	}
	if n.child != nil {
		if n.status.State == Stopping {
			return Status{}, ErrStopping
		}
		return n.status, nil
	}

	id := rand.Text()
	cmd := exec.Command(n.cfg.Binary, "run", "-config", n.cfg.ConfigFile)
	cmd.Dir = filepath.Dir(n.cfg.ConfigFile)
	cmd.Env = []string{}
	if err := cmd.Start(); err != nil {
		return Status{}, fmt.Errorf("start Xray: %w", err)
	}
	child := &execution{process: cmd.Process, done: make(chan struct{})}
	n.child = child
	n.status = Status{
		InstanceID: n.cfg.ID, EngineVersion: n.cfg.EngineVersion,
		State: Running, ExecutionID: id, PID: cmd.Process.Pid, StartedAt: time.Now().UTC(),
	}
	go n.reap(cmd, child)
	return n.status, nil
}

func (n *Instance) reap(cmd *exec.Cmd, child *execution) {
	_ = cmd.Wait()

	n.mu.Lock()
	defer n.mu.Unlock()
	if child.timer != nil && !child.timer.Stop() {
		<-child.forced
	}
	status := n.status
	if status.State == Stopping {
		status.State = Stopped
	} else {
		status.State = Exited
	}
	status.FinishedAt = time.Now().UTC()
	status.PID = 0
	if cmd.ProcessState != nil {
		if code := cmd.ProcessState.ExitCode(); code >= 0 {
			status.ExitCode = &code
		} else if s, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && s.Signaled() {
			status.ExitSignal = s.Signal().String()
		}
	}
	n.status = status
	n.child = nil
	child.final = status
	close(child.done)
}

func (n *Instance) Stop(ctx context.Context, executionID string) (Status, error) {
	n.mu.Lock()
	if err := ctx.Err(); err != nil {
		n.mu.Unlock()
		return Status{}, err
	}
	if executionID == "" || n.status.ExecutionID != executionID {
		n.mu.Unlock()
		return Status{}, ErrExecutionChanged
	}
	if n.child == nil {
		status := copyStatus(n.status)
		n.mu.Unlock()
		return status, nil
	}
	child := n.stopLocked()
	n.mu.Unlock()
	return wait(ctx, child)
}

func (n *Instance) stopLocked() *execution {
	child := n.child
	if child != nil && n.status.State != Stopping {
		n.status.State = Stopping
		_ = child.process.Signal(syscall.SIGTERM)
		child.forced = make(chan struct{})
		child.timer = time.AfterFunc(n.cfg.StopGrace, func() {
			_ = child.process.Kill()
			close(child.forced)
		})
	}
	return child
}

func wait(ctx context.Context, child *execution) (Status, error) {
	select {
	case <-child.done:
		return copyStatus(child.final), nil
	case <-ctx.Done():
		select {
		case <-child.done:
			return copyStatus(child.final), nil
		default:
			return Status{}, ctx.Err()
		}
	}
}

// Close stops admission and joins shutdown of the owned child.
func (n *Instance) Close(ctx context.Context) error {
	n.mu.Lock()
	n.closed = true
	child := n.stopLocked()
	n.mu.Unlock()
	if child == nil {
		return nil
	}
	_, err := wait(ctx, child)
	return err
}
