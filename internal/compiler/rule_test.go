package compiler

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/xtls/xray-core/app/router"
	"github.com/xtls/xray-core/common/geodata"
	"github.com/xtls/xray-core/common/serial"
	"github.com/xtls/xray-core/core"
	"google.golang.org/protobuf/proto"
)

const sampleRule = `{"ruleTag":"sample","domain":["full:local.example.test"],"ip":["192.0.2.0/24"],"inboundTag":["fixture"],"outboundTag":"direct"}`

func TestRuleNativeCompilerSelection(t *testing.T) {
	for _, raw := range []string{
		`{"domain":["geosite:FIXTURE"]}`,
		`{"domains":"ext-domain:site.dat:FIXTURE"}`,
		`{"ip":["!geoip:FIXTURE"]}`,
		`{"SourceIP":"ext-ip:custom.dat:FIXTURE"}`,
		`{"localIP":["!!ext:geoip.dat:FIXTURE"]}`,
		`{"source":["geoip:FIXTURE"]}`,
		`{"domain":["\u0067eosite:FIXTURE"]}`,
	} {
		if useNative, err := ruleNeedsAssets(json.RawMessage(raw)); err != nil || !useNative {
			t.Fatalf("%s: asset compiler required: %v", raw, err)
		}
	}
	c := Compiler{Binary: "/does-not-exist"}
	if _, err := c.Rule(t.Context(), json.RawMessage(sampleRule), embeddedRuleVersion); err != nil {
		t.Fatalf("embedded official builder unavailable: %v", err)
	}
	for _, raw := range []json.RawMessage{nil, json.RawMessage("[]"), json.RawMessage("{}")} {
		if _, err := c.Rule(t.Context(), raw, embeddedRuleVersion); !errors.Is(err, ErrInvalidRule) {
			t.Fatalf("invalid rule %s: %v", raw, err)
		}
	}
}

func TestInstalledRuleCompilerUsesSelectedAssets(t *testing.T) {
	binary := os.Getenv("XRAY_TEST_BINARY")
	if binary == "" {
		t.Skip("set XRAY_TEST_BINARY to the pinned Xray executable")
	}
	work := t.TempDir()
	data, err := proto.Marshal(&geodata.GeoSiteList{Entry: []*geodata.GeoSite{{
		Code: "ROUTE_TEST", Domain: []*geodata.Domain{{Type: geodata.Domain_Full, Value: "test.example.test"}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "test.dat"), data, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	c := Compiler{Binary: binary, WorkDir: work, Assets: work}
	rule := json.RawMessage(`{"domains":["ext-site:test.dat:ROUTE_TEST"],"outboundTag":"direct"}`)
	compiled, err := c.Rule(ctx, rule, embeddedRuleVersion)
	if err != nil {
		t.Fatal(err)
	}
	cfg := new(router.Config)
	if err := proto.Unmarshal(compiled.GetValue(), cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.GetRule()) != 1 || len(cfg.Rule[0].Domain) != 1 ||
		cfg.Rule[0].Domain[0].GetGeosite().GetCode() != "ROUTE_TEST" {
		t.Fatalf("unexpected native asset rule: %v", cfg)
	}
	if _, err := c.Rule(ctx, rule, embeddedRuleVersion); err != nil {
		t.Fatal(err)
	}
	missing := Compiler{Binary: binary, WorkDir: work, Assets: t.TempDir()}
	if _, err := missing.Rule(ctx, rule, embeddedRuleVersion); !errors.Is(err, ErrInvalidRule) {
		t.Fatalf("missing asset was not rejected by the installed compiler: %v", err)
	}
}

func BenchmarkRoutingRuleCompilation(b *testing.B) {
	binary := os.Getenv("XRAY_TEST_BINARY")
	if binary == "" {
		b.Skip("set XRAY_TEST_BINARY to the pinned Xray executable")
	}
	work := b.TempDir()
	c := Compiler{Binary: binary, WorkDir: work}
	raw := json.RawMessage(sampleRule)
	document := `{"routing":{"rules":[` + sampleRule + `]}}`
	input, output := filepath.Join(work, "config.json"), filepath.Join(work, "config.pb")

	files := func() (*serial.TypedMessage, error) {
		if err := os.WriteFile(input, []byte(document), 0600); err != nil {
			return nil, err
		}
		cmd := exec.CommandContext(b.Context(), binary, "convert", "pb", "-o", output, input)
		cmd.Dir = work
		if err := cmd.Run(); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(output)
		if err != nil {
			return nil, err
		}
		var compiled core.Config
		if err = proto.Unmarshal(data, &compiled); err != nil {
			return nil, err
		}
		for _, message := range compiled.GetApp() {
			if message.GetType() == serial.GetMessageType(&router.Config{}) {
				return message, nil
			}
		}
		return nil, ErrInvalidRule
	}
	pipe := func() (*serial.TypedMessage, error) { return c.Rule(b.Context(), raw, "installed") }
	embedded := func() (*serial.TypedMessage, error) { return c.Rule(b.Context(), raw, embeddedRuleVersion) }
	want, err := files()
	if err != nil {
		b.Fatal(err)
	}
	checks := []struct {
		name  string
		build func() (*serial.TypedMessage, error)
	}{{"native-files", files}, {"native-pipe", pipe}, {"embedded-native", embedded}}
	for _, check := range checks {
		got, err := check.build()
		if err != nil || !proto.Equal(got, want) {
			b.Fatalf("%s compiled a different rule: %v", check.name, err)
		}
		b.Run(check.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := check.build(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
