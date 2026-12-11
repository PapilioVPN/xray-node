package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/PapilioVPN/xray-node/internal/accounts"
)

var (
	ErrSnapshotFailed   = errors.New("Xray rejected the replacement account snapshot")
	ErrRollbackFailed   = errors.New("previous Xray execution could not be restored")
	ErrSnapshotRequired = errors.New("an explicit account snapshot is required")
)

// SyncUsers applies an authoritative set. It uses the same native startup
// path as Start; it deliberately does not inherit the same-config shortcut.
func (m *Manager) SyncUsers(ctx context.Context, users []accounts.User) (Info, error) {
	if users == nil {
		return Info{}, ErrSnapshotRequired
	}
	m.control.Lock()
	defer m.control.Unlock()
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	if m.ctx.Err() != nil {
		return Info{}, ErrClosed
	}
	running := m.snapshot()
	if running == nil || running.Exited() {
		return Info{}, ErrNotRunning
	}
	prev := m.recoveryRequest()
	next := prev
	next.InitialAccounts, next.Users, next.liveAccounts = nil, users, nil

	// Before admission the caller owns cancellation. After admitting the
	// replacement the daemon owns both readiness and bounded restoration.
	admitted, cancel := context.WithTimeout(m.ctx, startLimit)
	info, err := m.replace(admitted, next, true)
	cancel()
	if err == nil {
		return info, nil
	}
	failed := fmt.Errorf("%w: %w", ErrSnapshotFailed, err)
	if m.snapshot() == running && !running.Exited() {
		return Info{}, failed
	}
	return Info{}, m.restorePrevious(prev, failed)
}

// restorePrevious reinstates the last accepted config after retirement or an unconfirmed live change.
// The control path is still held and the original error remains inspectable.
func (m *Manager) restorePrevious(prev StartRequest, failed error) error {
	if m.ctx.Err() != nil {
		return errors.Join(failed, ErrClosed)
	}
	restore, cancel := context.WithTimeout(m.ctx, recoveryLimit)
	defer cancel()
	if _, err := m.replace(restore, prev, true); err != nil {
		return errors.Join(failed, fmt.Errorf("%w: %w", ErrRollbackFailed, err))
	}
	return failed
}
