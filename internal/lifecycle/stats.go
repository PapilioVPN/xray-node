package lifecycle

import "github.com/PapilioVPN/xray-node/internal/stats"

func (m *Manager) StatsTarget() (stats.Target, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.current
	if p == nil || p.Exited() || p.Stopping() {
		return stats.Target{}, false
	}
	return p.StatsTarget(m.excludedLatencyTags), true
}
