package compiler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/xtls/xray-core/app/router"
	"github.com/xtls/xray-core/common/serial"
	native "github.com/xtls/xray-core/infra/conf"
)

// The embedded rule builder matches the supported native executable. Let the
// installed compiler handle other versions and rules whose build reads assets.
const embeddedRuleVersion = "26.10.21"

var ErrInvalidRule = errors.New("invalid Xray routing rule")

func (c Compiler) Rule(ctx context.Context, raw json.RawMessage, nativeVersion string) (*serial.TypedMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	access, err := ruleNeedsAssets(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidRule, err)
	}
	if nativeVersion == embeddedRuleVersion && !access {
		return buildRule(raw)
	}
	app, err := c.compileNative(ctx, struct {
		Routing native.RouterConfig `json:"routing"`
	}{Routing: native.RouterConfig{RuleList: []json.RawMessage{raw}}})
	if err != nil {
		if errors.Is(err, ErrNativeConfig) {
			return nil, errors.Join(ErrInvalidRule, err)
		}
		return nil, err
	}
	for _, message := range app.GetApp() {
		if message.GetType() == serial.GetMessageType(&router.Config{}) {
			return message, nil
		}
	}
	return nil, ErrInvalidRule
}

func buildRule(raw json.RawMessage) (*serial.TypedMessage, error) {
	result, err := (&native.RouterConfig{RuleList: []json.RawMessage{raw}}).Build()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidRule, err)
	}
	if len(result.Rule) != 1 {
		return nil, ErrInvalidRule
	}
	return serial.ToTypedMessage(result), nil
}

// Follow the asset-bearing fields of the pinned Xray JSON builder. This only
// chooses the environment for that builder; it does not interpret any rules.
func ruleNeedsAssets(raw json.RawMessage) (bool, error) {
	var fields struct {
		Domain   native.StringList `json:"domain"`
		Domains  native.StringList `json:"domains"`
		IP       native.StringList `json:"ip"`
		SourceIP native.StringList `json:"sourceIP"`
		Source   native.StringList `json:"source"`
		LocalIP  native.StringList `json:"localIP"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return false, err
	}
	for _, list := range []native.StringList{fields.Domain, fields.Domains, fields.IP, fields.SourceIP, fields.Source, fields.LocalIP} {
		for _, matcher := range list {
			prefix, _, _ := strings.Cut(strings.TrimLeft(matcher, "!"), ":")
			switch prefix {
			case "geoip", "geosite", "ext", "ext-ip", "ext-domain", "ext-site":
				return true, nil
			}
		}
	}
	return false, nil
}
