package lifecycle

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/PapilioVPN/xray-node/internal/config"
	"github.com/PapilioVPN/xray-node/internal/execution"
)

func (m *Manager) executionSettings() execution.Settings {
	return execution.Settings{Binary: m.settings.Binary, WorkDir: m.settings.WorkDir, Assets: m.settings.Assets}
}

func validateLease(r StartRequest) error {
	if r.KeepAlive > maxLease {
		return fmt.Errorf("%w: keep-alive cannot be represented as a duration", config.ErrInvalid)
	}
	return nil
}

// ValidateConfig prepares and tests a candidate without touching the execution
// or binding its listeners. It does not promise that runtime ports are free.
func (m *Manager) ValidateConfig(ctx context.Context, r StartRequest) error {
	if m.ctx.Err() != nil {
		return ErrClosed
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateLease(r); err != nil {
		return err
	}
	native, err := config.Prepare(r.Config, r.accountSource(), filepath.Join(m.settings.RunDir, "validate.sock"))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(m.ctx, cancel)
	defer stop()
	return execution.Validate(ctx, m.executionSettings(), native)
}
