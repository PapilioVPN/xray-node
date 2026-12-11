package accounts

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/netip"
	"strings"
	"sync"
)

func legacyCipher(method string) string {
	switch method {
	case "aes-128-gcm", "aes-256-gcm", "chacha20-poly1305", "chacha20-ietf-poly1305",
		"xchacha20-poly1305", "xchacha20-ietf-poly1305", "none":
		return method
	default:
		return "none"
	}
}

func shadowKeySize(method string) int {
	if strings.Contains(method, "aes-128-gcm") {
		return 16
	}
	return 32
}

func shadowsocksKey(password, method string) string {
	size := shadowKeySize(method)
	b, err := base64.StdEncoding.DecodeString(password)
	if err == nil && len(b) == size {
		return password
	}
	sum := sha256.Sum256([]byte(password))
	return base64.StdEncoding.EncodeToString(sum[:size])
}

var guardKey = sync.OnceValue(func() [32]byte {
	var key [32]byte
	rand.Read(key[:])
	return key
})

func multiUserGuard(method string) entry {
	key := guardKey()
	return entry{Email: "papiliovpn-placeholder", Password: base64.StdEncoding.EncodeToString(key[:shadowKeySize(method)])}
}

// A message with no key is an absent protocol assignment, as in PasarGuard.
// A supplied key with invalid credentials is not an explicit removal.
func invalidWireGuard(wg *WireGuard) bool {
	if wg == nil || wg.PublicKey == "" {
		return false
	}
	_, public := wireguardKey(wg.PublicKey)
	if !public || len(wg.PeerIPs) == 0 {
		return true
	}
	if wg.PreSharedKey != "" {
		if _, ok := wireguardKey(wg.PreSharedKey); !ok {
			return true
		}
	}
	for _, cidr := range wg.PeerIPs {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			return true
		}
	}
	return false
}

func wireguardEntry(a entry, in Inbound, wg WireGuard) (entry, bool) {
	var ok bool
	a.PublicKey, ok = wireguardKey(wg.PublicKey)
	if !ok {
		return entry{}, false
	}
	if wg.PreSharedKey != "" {
		a.PreSharedKey, ok = wireguardKey(wg.PreSharedKey)
		if !ok {
			return entry{}, false
		}
	}
	for _, cidr := range wg.PeerIPs {
		prefix, err := netip.ParsePrefix(cidr)
		if err != nil {
			return entry{}, false
		}
		if !in.FilterPeerIPs || insidePool(prefix, in.Addresses) {
			a.AllowedIPs = append(a.AllowedIPs, cidr)
		}
	}
	return a, len(a.AllowedIPs) != 0
}

func insidePool(prefix netip.Prefix, pools []netip.Prefix) bool {
	for _, pool := range pools {
		if prefix.Bits() >= pool.Bits() && pool.Contains(prefix.Masked().Addr()) {
			return true
		}
	}
	return false
}

func wireguardKey(encoded string) (string, bool) {
	s := strings.TrimSpace(encoded)
	if len(s) == 64 {
		if _, err := hex.DecodeString(s); err == nil {
			return strings.ToLower(s), true
		}
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(b) != 32 {
		return "", false
	}
	return hex.EncodeToString(b), true
}
