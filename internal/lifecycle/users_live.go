package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"

	"github.com/PapilioVPN/xray-node/internal/accounts"
	"github.com/PapilioVPN/xray-node/internal/config"
	handler "github.com/xtls/xray-core/app/proxyman/command"
)

var (
	ErrUserEmail     = errors.New("account email is required")
	ErrLiveSync      = errors.New("native live account synchronization failed")
	ErrUsersRequired = errors.New("at least one user is required for a live update")
)

func (m *Manager) SyncUser(ctx context.Context, user accounts.User) (Info, error) {
	return m.syncLive(ctx, []accounts.User{user}, false)
}

func (m *Manager) SyncUserBatch(ctx context.Context, users []accounts.User) (Info, error) {
	return m.syncLive(ctx, users, true)
}

func (m *Manager) syncLive(ctx context.Context, users []accounts.User, batch bool) (Info, error) {
	if len(users) == 0 {
		return Info{}, ErrUsersRequired
	}
	for _, user := range users {
		if user.Email == "" {
			return Info{}, ErrUserEmail
		}
	}
	m.control.Lock()
	defer m.control.Unlock()
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	if m.ctx.Err() != nil {
		return Info{}, ErrClosed
	}
	p := m.snapshot()
	if p == nil || p.Exited() {
		return Info{}, ErrNotRunning
	}
	live, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()
	stopCancellation := context.AfterFunc(m.ctx, cancel)
	defer stopCancellation()
	if m.roster == nil {
		roster, err := config.AccountRoster(m.active.Config, m.active.accountSource())
		if err != nil {
			return Info{}, fmt.Errorf("%w: %w", ErrLiveSync, err)
		}
		m.roster = roster
	}
	client := handler.NewHandlerServiceClient(p.Connection())
	var err error
	if batch {
		err = m.roster.SyncBatch(live, client, users)
	} else {
		err = m.roster.SyncOne(live, client, users[0])
	}
	if err != nil {
		return Info{}, fmt.Errorf("%w: %w", ErrLiveSync, err)
	}
	return m.Info(), nil
}

// recoveryRequest materializes only changed inbounds, and only for a native
// replacement. Normal live calls do not copy all accounts or write a config.
func (m *Manager) recoveryRequest() StartRequest {
	r := m.active
	if m.roster == nil {
		return r
	}
	current := m.roster.Snapshot()
	if len(current) == 0 {
		return r
	}
	r.liveAccounts = maps.Clone(r.liveAccounts)
	if r.liveAccounts == nil {
		r.liveAccounts = make(map[string][]json.RawMessage, len(current))
	}
	maps.Copy(r.liveAccounts, current)
	return r
}
