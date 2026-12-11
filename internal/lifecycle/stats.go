package lifecycle

import "github.com/PapilioVPN/xray-node/internal/stats"

func (m *Manager) StatsTarget() (stats.Target, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.current
	if p == nil || p.exited() || p.stopping.Load() {
		return stats.Target{}, false
	}
	return stats.Target{ExecutionID: p.id, Service: p.stats, Observatory: p.observatory, ExcludedLatencyTags: p.excludedLatencyTags, Done: p.done}, true
}
