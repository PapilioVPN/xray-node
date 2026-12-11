package accounts

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestSnapshotAssignmentAndEmptyShadowsocks(t *testing.T) {
	targets := []Inbound{
		{Tag: "active", Protocol: "vless"},
		{Tag: "manual", Protocol: "vless", Excluded: true},
		{Tag: "empty", Protocol: "shadowsocks", Method: "2022-blake3-aes-128-gcm"},
		{Tag: "unsupported", Protocol: "socks"},
	}
	user := User{Email: "client@example.test", Inbounds: []string{"active", "manual", "unknown"},
		Proxies: Proxies{VLESS: &VLESS{ID: "48db2773-f77c-4da9-be96-c9cd3a46cc10"}}}
	second := user
	second.Proxies.VLESS = &VLESS{ID: "2c18bef1-8774-4eb6-a10c-e776a436e202"}
	bad := second
	bad.Proxies.VLESS = &VLESS{ID: "invalid"}
	out, err := Snapshot(targets, []User{user, second, bad})
	if err != nil {
		t.Fatal(err)
	}
	var active, empty []entry
	if err := json.Unmarshal(out[0], &active); err != nil {
		t.Fatal(err)
	}
	if len(active) != 1 || active[0].ID != second.Proxies.VLESS.ID {
		t.Fatal("last valid account did not win")
	}
	if out[1] != nil || out[3] != nil {
		t.Fatal("excluded or unmanaged inbound was changed")
	}
	if err := json.Unmarshal(out[2], &empty); err != nil {
		t.Fatal(err)
	}
	if len(empty) != 1 || empty[0].Email == "" {
		t.Fatal("Shadowsocks 2022 empty snapshot must stay in multi-user mode")
	}
	key, err := base64.StdEncoding.DecodeString(empty[0].Password)
	if err != nil || len(key) != 16 {
		t.Fatal("invalid fixture multi-user guard key")
	}
}

func BenchmarkSnapshotAssignment(b *testing.B) {
	const usersCount, inboundsCount = 16_384, 128
	inbounds := make([]Inbound, inboundsCount)
	for i := range inbounds {
		inbounds[i] = Inbound{Tag: fmt.Sprintf("in-%d", i), Protocol: "vless"}
	}
	users := make([]User, usersCount)
	for i := range users {
		users[i] = User{Email: fmt.Sprintf("user-%d@example.test", i), Inbounds: []string{inbounds[i%inboundsCount].Tag, inbounds[(i+7)%inboundsCount].Tag},
			Proxies: Proxies{VLESS: &VLESS{ID: "48db2773-f77c-4da9-be96-c9cd3a46cc10"}}}
	}
	// The comparison isolates native account planning and JSON encoding.
	// Both routes call the same normalization and serialize the same ordered lists.
	scan := func() ([]json.RawMessage, error) {
		out := make([]json.RawMessage, len(inbounds))
		for i, in := range inbounds {
			var bucket selected
			for _, user := range users {
				if slices.Contains(user.Inbounds, in.Tag) {
					if value, ok := resolve(in, user); ok {
						bucket.set(value)
					}
				}
			}
			var err error
			out[i], err = json.Marshal(bucket.entries)
			if err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	check, err := scan()
	if err != nil {
		b.Fatal(err)
	}
	got, err := Snapshot(inbounds, users)
	if err != nil || len(got) != len(check) {
		b.Fatalf("snapshot: %v", err)
	}
	for i, raw := range got {
		if strings.Compare(string(raw), string(check[i])) != 0 {
			b.Fatalf("inbound %d differs", i)
		}
	}
	bench := func(b *testing.B, f func() ([]json.RawMessage, error)) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := f(); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.Run("scan-per-inbound", func(b *testing.B) { bench(b, scan) })
	b.Run("index-by-tag", func(b *testing.B) { bench(b, func() ([]json.RawMessage, error) { return Snapshot(inbounds, users) }) })
}
