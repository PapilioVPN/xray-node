package lifecycle

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/PapilioVPN/xray-node/internal/compiler"
	"github.com/PapilioVPN/xray-node/internal/routing"
)

var ErrNativeBinaryChanged = errors.New("installed Xray executable changed during the active execution")

func (p *process) routingTarget() routing.Target {
	return routing.Target{Service: p.routes, ExecutionID: p.id, Done: p.done}
}

func (m *Manager) RoutingTarget() (routing.Target, bool) {
	p := m.snapshot()
	if p == nil || p.exited() || p.stopping.Load() {
		return routing.Target{}, false
	}
	return p.routingTarget(), true
}

func (m *Manager) AddRoutingRule(ctx context.Context, rule json.RawMessage, reset bool) error {
	return m.changeRoute(ctx, func(ctx context.Context, p *process) error {
		if !p.sameExecutable(m.settings.Binary) {
			return ErrNativeBinaryChanged
		}
		message, err := m.compiler().Rule(ctx, rule, m.coreVersion)
		if err != nil {
			return err
		}
		return p.routingTarget().Add(ctx, message, reset)
	})
}

func (m *Manager) RemoveRoutingRule(ctx context.Context, tag string) error {
	return m.changeRoute(ctx, func(ctx context.Context, p *process) error {
		return p.routingTarget().Remove(ctx, tag)
	})
}

func (m *Manager) OverrideBalancerTarget(ctx context.Context, balancer, target string) error {
	return m.changeRoute(ctx, func(ctx context.Context, p *process) error {
		return p.routingTarget().Override(ctx, balancer, target)
	})
}

func (m *Manager) changeRoute(ctx context.Context, run func(context.Context, *process) error) error {
	m.control.Lock()
	defer m.control.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.ctx.Err() != nil {
		return ErrClosed
	}
	p := m.snapshot()
	if p == nil || p.exited() || p.stopping.Load() {
		return ErrNotRunning
	}
	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()
	stopCancellation := context.AfterFunc(m.ctx, cancel)
	defer stopCancellation()

	// Routing changes apply to this execution only, not the persisted active
	// configuration, as with PasarGuard's routing service.
	return run(ctx, p)
}

func (m *Manager) compiler() compiler.Compiler {
	return compiler.Compiler{Binary: m.settings.Binary, WorkDir: m.settings.WorkDir, Assets: m.settings.Assets}
}
