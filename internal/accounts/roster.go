package accounts

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
)

type InboundAccounts struct {
	Inbound Inbound
	Native  []json.RawMessage
}

// Roster is used by the serialized control path. It indexes both current
// assignments and inbound capabilities. Raw account objects are retained for
// native recovery, without serializing an entire inbound after each change.
type Roster struct {
	byTag  map[string]*inboundRoster
	byUser map[string]map[*inboundRoster]struct{}
}

type inboundRoster struct {
	Inbound
	entries   map[string]record
	anonymous []json.RawMessage
	dirty     bool
}

type record struct {
	entry
	raw json.RawMessage
}

func NewRoster(inbounds []InboundAccounts) (*Roster, error) {
	r := &Roster{byTag: make(map[string]*inboundRoster, len(inbounds)), byUser: make(map[string]map[*inboundRoster]struct{})}
	for _, spec := range inbounds {
		if spec.Inbound.Tag == "" || spec.Inbound.NativeField() == "" {
			continue
		}
		if r.byTag[spec.Inbound.Tag] != nil {
			return nil, fmt.Errorf("ambiguous managed inbound %q", spec.Inbound.Tag)
		}
		in := &inboundRoster{Inbound: spec.Inbound, entries: make(map[string]record)}
		r.byTag[in.Tag] = in
		for _, raw := range spec.Native {
			var a entry
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, fmt.Errorf("decode managed accounts for %q: %w", in.Tag, err)
			}
			if a.Email == "" {
				in.anonymous = append(in.anonymous, raw)
				continue
			}
			if a.ID != "" {
				if id, err := uuid.Parse(a.ID); err == nil {
					a.ID = id.String()
				}
			}
			if in.Protocol == "vless" && a.Flow == "" {
				a.Flow = in.Flow
			}
			if in.Protocol == "wireguard" {
				a.PublicKey, _ = wireguardKey(a.PublicKey)
				a.PreSharedKey, _ = wireguardKey(a.PreSharedKey)
			}
			r.store(in, record{entry: a, raw: raw})
		}
	}
	return r, nil
}

func (in *inboundRoster) key(email string) string {
	switch in.Protocol {
	case "wireguard", "hysteria", "hysteria2":
		return email
	default:
		return strings.ToLower(email)
	}
}

func (r *Roster) store(in *inboundRoster, row record) {
	key := in.key(row.Email)
	in.entries[key] = row
	if r.byUser[key] == nil {
		r.byUser[key] = make(map[*inboundRoster]struct{})
	}
	r.byUser[key][in] = struct{}{}
}

func (r *Roster) forget(in *inboundRoster, email string) {
	key := in.key(email)
	delete(in.entries, key)
	delete(r.byUser[key], in)
	if len(r.byUser[key]) == 0 {
		delete(r.byUser, key)
	}
}

// Snapshot returns configuration overrides for a replacement execution.
func (r *Roster) Snapshot() map[string][]json.RawMessage {
	out := make(map[string][]json.RawMessage)
	for tag, in := range r.byTag {
		if !in.dirty {
			continue
		}
		names := make([]string, 0, len(in.entries))
		for name := range in.entries {
			names = append(names, name)
		}
		slices.Sort(names)
		rows := make([]json.RawMessage, 0, len(in.anonymous)+len(names))
		rows = append(rows, in.anonymous...)
		for _, name := range names {
			rows = append(rows, in.entries[name].raw)
		}
		if len(rows) == 0 && in.Protocol == "shadowsocks" && strings.HasPrefix(in.Method, "2022-blake3-aes") {
			raw, _ := json.Marshal(multiUserGuard(in.Method))
			rows = append(rows, raw)
		}
		out[tag] = rows
	}
	return out
}
