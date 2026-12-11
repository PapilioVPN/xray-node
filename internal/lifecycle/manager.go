package lifecycle

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/PapilioVPN/xray-node/internal/accounts"
	"github.com/PapilioVPN/xray-node/internal/config"
	"github.com/PapilioVPN/xray-node/internal/execution"
	"github.com/PapilioVPN/xray-node/internal/logstream"
	"github.com/fsnotify/fsnotify"
)

const (
	startLimit    = 3 * time.Minute
	recoveryLimit = 30 * time.Second
	probeEvery    = 2 * time.Second
	failuresMax   = 10
	leaseGrace    = 5 * time.Second
)

type Settings struct {
	Binary  string
	WorkDir string
	Assets  string
	RunDir  string
	Version string
}

type Info struct {
	Started     bool   `json:"started"`
	CoreVersion string `json:"core_version"`
	NodeVersion string `json:"node_version"`
	ExecutionID string `json:"execution_id,omitempty"`
}

type Manager struct {
	ctx         context.Context
	cancel      context.CancelFunc
	done        chan struct{}
	settings    Settings
	coreVersion string

	control             sync.Mutex
	mu                  sync.Mutex
	current             *execution.Process
	lease               time.Duration
	seen                time.Time
	excludedLatencyTags map[string]bool

	// These fields are accessed only by the serialized control path.
	active  StartRequest
	roster  *accounts.Roster
	desired bool
	logs    *logstream.Buffer
}

func New(ctx context.Context, settings Settings) (*Manager, error) {
	if !filepath.IsAbs(settings.Binary) || !filepath.IsAbs(settings.WorkDir) ||
		!filepath.IsAbs(settings.RunDir) || (settings.Assets != "" && !filepath.IsAbs(settings.Assets)) {
		return nil, fmt.Errorf("binary, work, runtime and optional asset paths must be absolute")
	}
	coreVersion, err := execution.Version(ctx, settings.Binary)
	if err != nil {
		return nil, fmt.Errorf("read Xray version: %w", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	m := &Manager{ctx: ctx, cancel: cancel, settings: settings, coreVersion: coreVersion, done: make(chan struct{})}
	go m.maintain()
	return m, nil
}

func (m *Manager) snapshot() *execution.Process {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current
}

func (m *Manager) Info() Info {
	info := Info{NodeVersion: m.settings.Version}
	if p := m.snapshot(); p != nil {
		info.CoreVersion, info.ExecutionID = m.coreVersion, p.ID()
		info.Started = !p.Exited()
	}
	return info
}

// Touch records contact with the management client without delaying its call.
func (m *Manager) Touch() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lease != 0 {
		m.seen = time.Now()
	}
}

func (m *Manager) setLease(seconds uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lease = time.Duration(seconds) * time.Second
	m.seen = time.Now()
}

// Start serializes configuration changes. Once a complete request is
// admitted, the daemon, not the HTTP connection, owns the bounded operation.
func (m *Manager) Start(r StartRequest) (Info, error) {
	m.control.Lock()
	defer m.control.Unlock()
	if m.ctx.Err() != nil {
		return Info{}, ErrClosed
	}
	if err := validateLease(r); err != nil {
		return Info{}, err
	}
	ctx, cancel := context.WithTimeout(m.ctx, startLimit)
	defer cancel()
	p := m.snapshot()
	var liveAttempt bool
	if p != nil && !p.Exited() {
		if healthy(ctx, p) {
			same := r.sameConfig(m.active)
			if !same {
				excluded, err := config.LatencyExclusions(r.Config)
				if err == nil {
					same, liveAttempt = m.tryLive(ctx, p, r)
				}
				if same {
					m.mu.Lock()
					m.excludedLatencyTags = excluded
					m.mu.Unlock()
				}
			}
			if same {
				// Neither attach nor a live route change reinitializes users.
				m.active.Config = r.Config
				m.active.KeepAlive = r.KeepAlive
				m.setLease(r.KeepAlive)
				return Info{Started: true, CoreVersion: m.coreVersion, NodeVersion: m.settings.Version, ExecutionID: p.ID()}, nil
			}
		}
	}
	info, err := m.replace(ctx, r, false)
	if err == nil {
		m.setLease(r.KeepAlive)
	} else if p != nil && (m.snapshot() != p || liveAttempt) {
		// Capture live account changes only after retirement or an
		// unconfirmed live mutation. Otherwise preflight rejection leaves
		// the previous execution and roster untouched.
		err = m.restorePrevious(m.recoveryRequest(), err)
	}
	return info, err
}

// replace is called with control held. A candidate is prepared before stopping
// the old process. It is not made observable as started until native readiness.
func (m *Manager) replace(ctx context.Context, r StartRequest, recovering bool) (Info, error) {
	dir, err := os.MkdirTemp(m.settings.RunDir, "run-")
	if err != nil {
		return Info{}, err
	}
	socket := filepath.Join(dir, "api.sock")
	native, err := config.Prepare(r.Config, r.accountSource(), socket)
	if err != nil {
		os.RemoveAll(dir)
		return Info{}, err
	}
	settings := m.executionSettings()
	if !recovering {
		if old := m.snapshot(); old != nil && !old.Exited() {
			if err := execution.Validate(ctx, settings, native); err != nil {
				os.RemoveAll(dir)
				return Info{}, err
			}
		}
	}
	watch, err := fsnotify.NewWatcher()
	if err != nil {
		os.RemoveAll(dir)
		return Info{}, err
	}
	defer watch.Close()
	if err := watch.Add(dir); err != nil {
		os.RemoveAll(dir)
		return Info{}, err
	}
	if err := ctx.Err(); err != nil {
		os.RemoveAll(dir)
		return Info{}, err
	}
	if err := m.stopCurrent(); err != nil {
		os.RemoveAll(dir)
		return Info{}, err
	}
	if !recovering {
		m.closeLogs()
	}
	if err := ctx.Err(); err != nil {
		os.RemoveAll(dir)
		return Info{}, err
	}
	if m.logs == nil {
		m.logs = logstream.New()
	}
	p, err := execution.Start(ctx, watch, settings, dir, native, rand.Text(), m.logs)
	if err != nil {
		return Info{}, err
	}
	m.active, m.desired, m.roster = r, true, nil
	m.mu.Lock()
	m.current = p
	m.excludedLatencyTags = native.ExcludedLatencyTags
	m.mu.Unlock()
	return Info{Started: true, CoreVersion: m.coreVersion, NodeVersion: m.settings.Version, ExecutionID: p.ID()}, nil
}

func (m *Manager) stopCurrent() error {
	p := m.snapshot()
	if p == nil {
		return nil
	}
	if err := p.Stop(); err != nil {
		return err
	}
	m.mu.Lock()
	m.current = nil
	m.excludedLatencyTags = nil
	m.mu.Unlock()
	return p.CleanSockets()
}

func (m *Manager) Stop() error {
	m.control.Lock()
	defer m.control.Unlock()
	m.desired, m.active, m.roster = false, StartRequest{}, nil
	m.setLease(0)
	err := m.stopCurrent()
	m.closeLogs()
	return err
}

func (m *Manager) closeLogs() {
	if m.logs != nil {
		m.logs.Close()
		m.logs = nil
	}
}

// Logs returns a snapshot-and-follow cursor for the current managed core.
func (m *Manager) Logs() (*logstream.Cursor, error) {
	p := m.snapshot()
	if p == nil || p.Exited() {
		return nil, ErrNotRunning
	}
	return p.Logs(), nil
}

func (m *Manager) Close() error {
	m.cancel()
	<-m.done
	return m.Stop()
}
