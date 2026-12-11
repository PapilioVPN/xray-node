package reload

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/PapilioVPN/xray-node/internal/config"
)

type liveOutbound struct {
	tag  string
	kind string
	raw  json.RawMessage
}

type liveConfig struct {
	static   map[string]any
	router   map[string]any
	outbound []liveOutbound
}

func splitLive(rawConfig string) (liveConfig, error) {
	doc, err := config.Object([]byte(rawConfig))
	if err != nil {
		return liveConfig{}, err
	}
	var raw []json.RawMessage
	if out, ok := doc["outbounds"]; ok {
		if err := json.Unmarshal(out, &raw); err != nil {
			return liveConfig{}, err
		}
	}
	if err := config.NormalizeObservatory(doc); err != nil {
		return liveConfig{}, err
	}
	delete(doc, "outbounds")
	c := liveConfig{router: map[string]any{}}
	outs := make(map[string]bool, len(raw))
	for _, data := range raw {
		var out struct{ Tag, Protocol string }
		if err := json.Unmarshal(data, &out); err != nil {
			return liveConfig{}, err
		}
		if out.Tag == "" || outs[out.Tag] {
			return liveConfig{}, errors.New("live update needs unique outbound tags")
		}
		outs[out.Tag] = true
		c.outbound = append(c.outbound, liveOutbound{out.Tag, strings.ToLower(out.Protocol), data})
	}

	if raw, ok := doc["routing"]; ok {
		opts, err := config.Object(raw)
		if err != nil {
			return liveConfig{}, err
		}
		for _, k := range []string{"rules", "balancers"} {
			if data, ok := opts[k]; ok {
				var value any
				if err := decodeNumbers(data, &value); err != nil {
					return liveConfig{}, err
				}
				c.router[k] = value
				delete(opts, k)
			}
		}
		if len(opts) == 0 {
			delete(doc, "routing")
		} else {
			doc["routing"], err = json.Marshal(opts)
			if err != nil {
				return liveConfig{}, err
			}
		}
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return liveConfig{}, err
	}
	if err := decodeNumbers(data, &c.static); err != nil {
		return liveConfig{}, err
	}
	return c, nil
}

func decodeNumbers(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return decoder.Decode(target)
}

type outboundStep struct {
	tag    string
	remove bool
}

type ChangeSet struct {
	beforeRules []outboundStep
	afterRules  []outboundStep
	router      bool
}

func planLive(current, next liveConfig) (plan ChangeSet, ok bool) {
	if !reflect.DeepEqual(current.static, next.static) {
		return plan, false
	}
	plan.router = !reflect.DeepEqual(current.router, next.router)
	if len(current.outbound) == 0 || len(next.outbound) == 0 {
		return plan, false
	}
	old, newSet := outboundIndex(current.outbound), outboundIndex(next.outbound)
	handled := make(map[string]bool, 2)
	remove := func(tag string, before bool) bool {
		// Native RemoveOutbound drops the tag, but does not close the
		// handler. Only protocols without a persistent handler can use it.
		switch old[tag].kind {
		case "freedom", "direct", "blackhole", "block", "loopback", "dns", "http", "socks", "shadowsocks", "vless", "vmess", "trojan", "hysteria":
		default:
			return false
		}
		step := outboundStep{tag: tag, remove: true}
		if before {
			plan.beforeRules = append(plan.beforeRules, step)
		} else {
			plan.afterRules = append(plan.afterRules, step)
		}
		return true
	}
	add := func(tag string) {
		plan.beforeRules = append(plan.beforeRules, outboundStep{tag: tag})
	}

	oldDefault, nextDefault := current.outbound[0].tag, next.outbound[0].tag
	_, defaultKept := newSet[oldDefault]
	defaultReplaced := oldDefault != nextDefault || !bytes.Equal(old[oldDefault].raw, newSet[nextDefault].raw)
	if defaultReplaced {
		if !remove(oldDefault, true) {
			return plan, false
		}
		if _, exists := old[nextDefault]; nextDefault != oldDefault && exists && !remove(nextDefault, true) {
			return plan, false
		}
		// The first native add after removing the default sets its replacement.
		add(nextDefault)
		if defaultKept && oldDefault != nextDefault {
			add(oldDefault)
		}
		handled[oldDefault], handled[nextDefault] = true, true
	}
	for _, out := range next.outbound {
		if handled[out.tag] {
			continue
		}
		prior, exists := old[out.tag]
		if exists {
			if bytes.Equal(prior.raw, out.raw) {
				continue
			}
			if !remove(out.tag, true) {
				return plan, false
			}
		}
		add(out.tag)
	}
	for _, out := range current.outbound {
		if _, exists := newSet[out.tag]; !exists && !handled[out.tag] && !remove(out.tag, false) {
			return plan, false
		}
	}
	return plan, true
}

func outboundIndex(list []liveOutbound) map[string]liveOutbound {
	result := make(map[string]liveOutbound, len(list))
	for _, out := range list {
		result[out.tag] = out
	}
	return result
}

// Plan limits a live change to stateless outbounds and replaceable router rules.
func Plan(current, next string) (ChangeSet, bool) {
	before, err := splitLive(current)
	if err != nil {
		return ChangeSet{}, false
	}
	after, err := splitLive(next)
	if err != nil {
		return ChangeSet{}, false
	}
	return planLive(before, after)
}

func (p ChangeSet) Empty() bool {
	return len(p.beforeRules) == 0 && len(p.afterRules) == 0 && !p.router
}
