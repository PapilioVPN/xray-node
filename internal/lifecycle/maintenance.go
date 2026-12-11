package lifecycle

import (
	"context"
	"time"

	"github.com/PapilioVPN/xray-node/internal/execution"
)

func (m *Manager) leaseExpired() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lease != 0 && time.Since(m.seen) >= m.lease+leaseGrace
}

func healthy(parent context.Context, p *execution.Process) bool {
	ctx, cancel := context.WithTimeout(parent, execution.ProbeLimit)
	defer cancel()
	return p.Ready(ctx, false) == nil
}

// maintain observes the current native API and repairs an unhealthy execution.
// It shares the same serialized start path as explicit operations.
func (m *Manager) maintain() {
	defer close(m.done)
	tick := time.NewTicker(probeEvery)
	defer tick.Stop()
	var previous *execution.Process
	failures := 0
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-tick.C:
		}

		p := m.snapshot()
		if p != previous {
			previous, failures = p, 0
		}
		expired := m.leaseExpired()
		if !expired && p != nil && !p.Exited() {
			if healthy(m.ctx, p) {
				failures = 0
				continue
			}
			failures++
			if failures < failuresMax {
				continue
			}
		}

		m.control.Lock()
		if m.ctx.Err() == nil && m.desired && m.snapshot() == p {
			if m.leaseExpired() {
				m.desired, m.active, m.roster = false, StartRequest{}, nil
				m.setLease(0)
				_ = m.stopCurrent()
				m.closeLogs()
			} else if !expired {
				// Stop/Start can refresh the lease while a health call runs.
				// A changed execution is excluded before this replacement.
				failures = 0
				// Recheck after gaining control so a short outage does not
				// turn a now healthy process into a needless restart.
				if p == nil || p.Exited() || !healthy(m.ctx, p) {
					ctx, cancel := context.WithTimeout(m.ctx, recoveryLimit)
					// Automatic recovery is not contact from the client.
					_, _ = m.replace(ctx, m.recoveryRequest(), true)
					cancel()
				}
			}
		}
		m.control.Unlock()
	}
}
