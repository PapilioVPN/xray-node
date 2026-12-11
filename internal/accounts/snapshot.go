package accounts

import (
	"encoding/json"
	"net/netip"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// Inbound describes the part of the native inbound relevant to provisioning.
type Inbound struct {
	Tag           string
	Protocol      string
	Method        string
	Flow          string
	Addresses     []netip.Prefix
	FilterPeerIPs bool
	Excluded      bool
}

func (in Inbound) NativeField() string {
	if in.Excluded {
		return ""
	}
	switch strings.ToLower(in.Protocol) {
	case "vmess", "vless", "trojan", "shadowsocks", "hysteria", "hysteria2", "masque":
		return "clients"
	case "wireguard":
		return "peers"
	default:
		return ""
	}
}

type entry struct {
	Email        string   `json:"email"`
	Level        uint32   `json:"level"`
	ID           string   `json:"id,omitempty"`
	Flow         string   `json:"flow,omitempty"`
	Password     string   `json:"password,omitempty"`
	Method       string   `json:"method,omitempty"`
	Auth         string   `json:"auth,omitempty"`
	Pass         string   `json:"pass,omitempty"`
	PublicKey    string   `json:"publicKey,omitempty"`
	PreSharedKey string   `json:"preSharedKey,omitempty"`
	AllowedIPs   []string `json:"allowedIPs,omitempty"`
}

func (a entry) equal(b entry) bool {
	return a.Email == b.Email && a.Level == b.Level && a.ID == b.ID && a.Flow == b.Flow &&
		a.Password == b.Password && a.Method == b.Method && a.Auth == b.Auth && a.Pass == b.Pass &&
		a.PublicKey == b.PublicKey && a.PreSharedKey == b.PreSharedKey &&
		slices.Equal(a.AllowedIPs, b.AllowedIPs)
}

type selected struct {
	entries []entry
	index   map[string]int
}

func (s *selected) set(account entry) {
	if i, ok := s.index[account.Email]; ok {
		s.entries[i] = account
		return
	}
	if s.index == nil {
		s.index = make(map[string]int)
	}
	s.index[account.Email] = len(s.entries)
	s.entries = append(s.entries, account)
}

// Snapshot returns one native account array per managed inbound, in input
// order. nil entries are untouched. A managed inbound with no assigned users
// gets an empty list, except for the Shadowsocks 2022 multi-user guard.
func Snapshot(inbounds []Inbound, users []User) ([]json.RawMessage, error) {
	byTag := make(map[string][]int, len(inbounds))
	buckets := make([]selected, len(inbounds))
	for i, in := range inbounds {
		if in.NativeField() != "" {
			byTag[in.Tag] = append(byTag[in.Tag], i)
		}
	}
	for _, user := range users {
		for _, tag := range user.Inbounds {
			for _, i := range byTag[tag] {
				if account, ok := resolve(inbounds[i], user); ok {
					buckets[i].set(account)
				}
			}
		}
	}

	result := make([]json.RawMessage, len(inbounds))
	for i, in := range inbounds {
		if in.NativeField() == "" {
			continue
		}
		items := buckets[i].entries
		if len(items) == 0 {
			if strings.EqualFold(in.Protocol, "shadowsocks") && strings.HasPrefix(in.Method, "2022-blake3-aes") {
				items = []entry{multiUserGuard(in.Method)}
			} else {
				result[i] = json.RawMessage("[]")
				continue
			}
		}
		raw, err := json.Marshal(items)
		if err != nil {
			return nil, err
		}
		result[i] = raw
	}
	return result, nil
}

func resolve(in Inbound, user User) (entry, bool) {
	p := user.Proxies
	a := entry{Email: user.Email}
	switch strings.ToLower(in.Protocol) {
	case "vmess":
		if p.VMess != nil {
			id, err := uuid.Parse(p.VMess.ID)
			a.ID = id.String()
			return a, err == nil
		}
	case "vless":
		if p.VLESS != nil {
			id, err := uuid.Parse(p.VLESS.ID)
			a.ID, a.Flow = id.String(), p.VLESS.Flow
			return a, err == nil
		}
	case "trojan":
		if p.Trojan != nil {
			a.Password = p.Trojan.Password
			return a, true
		}
	case "shadowsocks":
		if p.Shadowsocks != nil {
			a.Password = p.Shadowsocks.Password
			if strings.HasPrefix(in.Method, "2022-blake3") {
				a.Password = shadowsocksKey(a.Password, in.Method)
			} else {
				a.Method = legacyCipher(p.Shadowsocks.Method)
			}
			return a, true
		}
	case "wireguard":
		if p.WireGuard != nil {
			return wireguardEntry(a, in, *p.WireGuard)
		}
	case "hysteria", "hysteria2":
		if p.Hysteria != nil {
			a.Auth = p.Hysteria.Auth
			return a, true
		}
	case "masque":
		if p.MASQUE != nil && p.MASQUE.Pass != "" {
			a.Pass = p.MASQUE.Pass
			return a, true
		}
	}
	return entry{}, false
}
