package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"

	"github.com/PapilioVPN/xray-node/internal/accounts"
)

type inbound struct {
	fields   map[string]json.RawMessage
	settings map[string]json.RawMessage
	target   accounts.Inbound
}

func setStartupAccounts(doc map[string]json.RawMessage, initial map[string][]json.RawMessage, exclude []string, users []accounts.User) error {
	if len(initial) == 0 && users == nil {
		return nil
	}
	if len(initial) != 0 && users != nil {
		return fmt.Errorf("%w: users and initial_accounts are mutually exclusive", ErrInvalid)
	}

	raw, parsed, err := managedInbounds(doc, exclude)
	if err != nil {
		return err
	}
	targets := make([]accounts.Inbound, len(parsed))
	for i := range parsed {
		targets[i] = parsed[i].target
	}

	var assignments []json.RawMessage
	if users != nil {
		assignments, err = accounts.Snapshot(targets, users)
	} else {
		assignments, err = nativeAssignments(targets, initial)
	}
	if err != nil {
		return err
	}
	for i, assignment := range assignments {
		if assignment == nil {
			continue
		}
		in := parsed[i]
		in.settings[in.target.NativeField()] = assignment
		in.fields["settings"], err = json.Marshal(in.settings)
		if err != nil {
			return err
		}
		raw[i], err = json.Marshal(in.fields)
		if err != nil {
			return err
		}
	}
	if len(raw) != 0 {
		doc["inbounds"], err = json.Marshal(raw)
	}
	return err
}

func managedInbounds(doc map[string]json.RawMessage, exclude []string) ([]json.RawMessage, []inbound, error) {
	var raw []json.RawMessage
	if data, ok := doc["inbounds"]; ok {
		if err := json.Unmarshal(data, &raw); err != nil {
			return nil, nil, fmt.Errorf("%w: expected a native inbounds array", ErrInvalid)
		}
	}
	excluded := make(map[string]bool, len(exclude))
	for _, tag := range exclude {
		excluded[tag] = true
	}
	parsed := make([]inbound, len(raw))
	for idx, data := range raw {
		in, err := decodeInbound(data, excluded)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: inbound %d: %v", ErrInvalid, idx, err)
		}
		parsed[idx] = in
	}
	return raw, parsed, nil
}

func decodeInbound(raw json.RawMessage, excluded map[string]bool) (inbound, error) {
	fields, err := Object(raw)
	if err != nil {
		return inbound{}, err
	}
	in := inbound{fields: fields}
	if tag, ok := fields["tag"]; ok {
		if err := json.Unmarshal(tag, &in.target.Tag); err != nil {
			return inbound{}, err
		}
	}
	if protocol, ok := fields["protocol"]; ok {
		if err := json.Unmarshal(protocol, &in.target.Protocol); err != nil {
			return inbound{}, err
		}
	}
	in.target.Excluded = excluded[in.target.Tag]
	in.target.Protocol = strings.ToLower(in.target.Protocol)
	if in.target.NativeField() == "" {
		return in, nil
	}
	if settings := bytes.TrimSpace(fields["settings"]); len(settings) > 0 && !bytes.Equal(settings, []byte("null")) {
		in.settings, err = Object(settings)
		if err != nil {
			return inbound{}, err
		}
	} else {
		in.settings = make(map[string]json.RawMessage)
	}
	_ = json.Unmarshal(in.settings["method"], &in.target.Method)
	_ = json.Unmarshal(in.settings["flow"], &in.target.Flow)
	if strings.EqualFold(in.target.Protocol, "wireguard") {
		if address, present := in.settings["address"]; present {
			in.target.FilterPeerIPs = true
			var addresses []json.RawMessage
			if json.Unmarshal(address, &addresses) == nil {
				in.target.Addresses = wireguardPools(addresses)
			}
		}
	}
	return in, nil
}

func wireguardPools(native []json.RawMessage) []netip.Prefix {
	var pools []netip.Prefix
	for _, raw := range native {
		var address string
		if json.Unmarshal(raw, &address) != nil {
			continue
		}
		address = strings.TrimSpace(address)
		if prefix, err := netip.ParsePrefix(address); err == nil {
			pools = append(pools, prefix.Masked())
		} else if addr, err := netip.ParseAddr(address); err == nil {
			addr = addr.Unmap()
			pools = append(pools, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	return pools
}

func nativeAssignments(targets []accounts.Inbound, initial map[string][]json.RawMessage) ([]json.RawMessage, error) {
	seen := make(map[string]bool, len(initial))
	assignments := make([]json.RawMessage, len(targets))
	for i, in := range targets {
		list, specified := initial[in.Tag]
		if !specified {
			continue
		}
		if seen[in.Tag] {
			return nil, fmt.Errorf("%w: ambiguous inbound %q", ErrInvalid, in.Tag)
		}
		seen[in.Tag] = true
		if in.Excluded {
			continue
		}
		if in.NativeField() == "" {
			return nil, fmt.Errorf("%w: inbound %q does not take managed accounts", ErrInvalid, in.Tag)
		}
		for _, raw := range list {
			if _, err := Object(raw); err != nil {
				return nil, fmt.Errorf("%w: non-object account for inbound %q", ErrInvalid, in.Tag)
			}
		}
		if list == nil {
			list = []json.RawMessage{}
		}
		raw, err := json.Marshal(list)
		if err != nil {
			return nil, err
		}
		assignments[i] = raw
	}
	for tag := range initial {
		if !seen[tag] {
			return nil, fmt.Errorf("%w: unknown inbound %q", ErrInvalid, tag)
		}
	}
	return assignments, nil
}
