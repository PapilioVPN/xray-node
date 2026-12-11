package lifecycle

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/PapilioVPN/xray-node/internal/accounts"
	"github.com/PapilioVPN/xray-node/internal/config"
)

var (
	ErrNotRunning = errors.New("Xray is not running")
	ErrClosed     = errors.New("Xray Node is closing")
)

// StartRequest describes the desired native configuration. Initial accounts
// replace the native account list of the designated inbound at process creation.
type StartRequest struct {
	Config          string                       `json:"config"`
	Users           []accounts.User              `json:"users,omitempty"`
	InitialAccounts map[string][]json.RawMessage `json:"initial_accounts,omitempty"`
	ExcludeInbounds []string                     `json:"exclude_inbounds,omitempty"`
	liveAccounts    map[string][]json.RawMessage
	KeepAlive       uint64 `json:"keep_alive_seconds"`
}

const maxLease = uint64((math.MaxInt64 - leaseGrace) / time.Second)

func (r StartRequest) sameConfig(active StartRequest) bool {
	return r.Config == active.Config && slices.Equal(r.ExcludeInbounds, active.ExcludeInbounds)
}

func (r StartRequest) accountSource() config.AccountSource {
	return config.AccountSource{
		Initial: r.InitialAccounts, Exclude: r.ExcludeInbounds,
		Users: r.Users, Overrides: r.liveAccounts,
	}
}
