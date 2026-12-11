package lifecycle

import (
	"context"
	"slices"

	"github.com/PapilioVPN/xray-node/internal/execution"
	"github.com/PapilioVPN/xray-node/internal/reload"
)

func (m *Manager) tryLive(ctx context.Context, p *execution.Process, r StartRequest) (applied, attempted bool) {
	if !slices.Equal(r.ExcludeInbounds, m.active.ExcludeInbounds) {
		return false, false
	}
	plan, ok := reload.Plan(m.active.Config, r.Config)
	if !ok {
		return false, false
	}
	if plan.Empty() {
		return true, false
	}
	if !p.SameExecutable(m.settings.Binary) {
		return false, false
	}
	compiled, err := m.compiler().Compile(ctx, r.Config)
	if err != nil {
		return false, false
	}
	return plan.Apply(ctx, p.Connection(), compiled), true
}
