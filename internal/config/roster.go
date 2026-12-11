package config

import (
	"encoding/json"
	"fmt"

	"github.com/PapilioVPN/xray-node/internal/accounts"
)

// AccountRoster loads the managed part of the same native configuration used
// at startup. The raw settings of unmanaged inbounds are left untouched.
func AccountRoster(raw string, source AccountSource) (*accounts.Roster, error) {
	doc, err := Object([]byte(raw))
	if err != nil {
		return nil, err
	}
	if err := source.apply(doc); err != nil {
		return nil, err
	}
	_, parsed, err := managedInbounds(doc, source.Exclude)
	if err != nil {
		return nil, err
	}
	items := make([]accounts.InboundAccounts, 0, len(parsed))
	for _, in := range parsed {
		field := in.target.NativeField()
		if field == "" || in.target.Tag == "" {
			continue
		}
		raw := in.settings[field]
		if field == "clients" && missing(raw) {
			raw = in.settings["users"]
		}
		var native []json.RawMessage
		if !missing(raw) {
			if err := json.Unmarshal(raw, &native); err != nil {
				return nil, fmt.Errorf("invalid native account array for %q: %w", in.target.Tag, err)
			}
		}
		items = append(items, accounts.InboundAccounts{Inbound: in.target, Native: native})
	}
	return accounts.NewRoster(items)
}
