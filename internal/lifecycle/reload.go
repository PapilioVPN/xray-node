package lifecycle

import (
	"context"
	"slices"

	"github.com/PapilioVPN/xray-node/internal/config"
	"github.com/PapilioVPN/xray-node/internal/reload"
)

func (m *Manager) tryLive(ctx context.Context, p *process, r StartRequest) bool {
	if !slices.Equal(r.ExcludeInbounds, m.active.ExcludeInbounds) {
		return false
	}
	plan, ok := reload.Plan(m.active.Config, r.Config)
	if !ok {
		return false
	}
	if plan.Empty() {
		return true
	}
	if !p.sameExecutable(m.settings.Binary) {
		return false
	}
	compiler := config.Compiler{
		Binary: m.settings.Binary, WorkDir: m.settings.WorkDir,
		Assets: m.settings.Assets, RunDir: m.settings.RunDir,
	}
	compiled, err := compiler.Compile(ctx, r.Config)
	return err == nil && plan.Apply(ctx, p.conn, compiled)
}
