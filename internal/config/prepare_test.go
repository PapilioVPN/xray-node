package config

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestPrepareInitialAccounts(t *testing.T) {
	config := `{"inbounds":[{"tag":"managed","protocol":"vless","settings":{"decryption":"none","clients":[{"email":"old"}]}},{"tag":"manual","protocol":"vless","settings":{"clients":[{"email":"kept"}]}}],"routing":{"domainStrategy":"AsIs"}}`
	initial := map[string][]json.RawMessage{
		"managed": {json.RawMessage(`{"email":"new"}`)},
		"manual":  {json.RawMessage(`{"email":"ignored"}`)},
	}
	exclude := []string{"manual"}
	out, err := Prepare(config, AccountSource{Initial: initial, Exclude: exclude}, "/tmp/test/api.sock")
	if err != nil {
		t.Fatal(err)
	}
	for _, wants := range []string{`"email":"new"`, `"email":"kept"`, `"decryption":"none"`, `"listen":"/tmp/test/api.sock"`, `"domainStrategy":"AsIs"`} {
		if !strings.Contains(string(out.JSON), wants) {
			t.Errorf("missing %s in %s", wants, out.JSON)
		}
	}
	for _, excludes := range []string{`"email":"old"`, `"email":"ignored"`} {
		if strings.Contains(string(out.JSON), excludes) {
			t.Errorf("unexpected %s in %s", excludes, out.JSON)
		}
	}
	initial["missing"] = nil
	if _, err := Prepare(config, AccountSource{Initial: initial, Exclude: exclude}, "/tmp/test/api.sock"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown inbound: %v", err)
	}
}

func TestPreparePreservesConfiguredStatisticsPolicy(t *testing.T) {
	cfg := `{"policy":{"levels":{"0":{"statsUserOnline":true,"handshake":7},"2":{"statsUserUplink":false}},"system":{"statsInboundDownlink":false,"statsInboundUplink":true}}}`
	prepared, err := Prepare(cfg, AccountSource{}, "/tmp/test/api.sock")
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Stats  json.RawMessage
		Policy struct {
			Levels map[string]map[string]any
			System map[string]bool
		}
	}
	if err := json.Unmarshal(prepared.JSON, &out); err != nil {
		t.Fatal(err)
	}
	zero, other, system := out.Policy.Levels["0"], out.Policy.Levels["2"], out.Policy.System
	if string(out.Stats) != "{}" || zero["statsUserUplink"] != true || zero["statsUserDownlink"] != true ||
		zero["statsUserOnline"] != true || zero["handshake"] != float64(7) || len(other) != 1 ||
		other["statsUserUplink"] != false || !system["statsOutboundUplink"] || !system["statsOutboundDownlink"] ||
		!system["statsInboundUplink"] || system["statsInboundDownlink"] {
		t.Fatalf("incorrect measured policy: %s", prepared.JSON)
	}
}
