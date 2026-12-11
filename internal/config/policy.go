package config

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// setStatsPolicy matches the reference traffic defaults without enabling
// online tracking or changing explicitly configured inbound counters.
func setStatsPolicy(doc map[string]json.RawMessage) error {
	if missing(doc["stats"]) {
		doc["stats"] = json.RawMessage("{}")
	}
	policy, err := objectOrEmpty(doc["policy"])
	if err != nil {
		return fmt.Errorf("policy: %w", err)
	}
	levels, err := objectOrEmpty(policy["levels"])
	if err != nil {
		return fmt.Errorf("policy levels: %w", err)
	}
	level, err := objectOrEmpty(levels["0"])
	if err != nil {
		return fmt.Errorf("policy level 0: %w", err)
	}
	system, err := objectOrEmpty(policy["system"])
	if err != nil {
		return fmt.Errorf("system policy: %w", err)
	}
	level["statsUserUplink"] = json.RawMessage("true")
	level["statsUserDownlink"] = json.RawMessage("true")
	system["statsOutboundUplink"] = json.RawMessage("true")
	system["statsOutboundDownlink"] = json.RawMessage("true")

	// Every value was parsed from valid JSON or constructed above.
	if levels["0"], err = json.Marshal(level); err != nil {
		return err
	}
	if policy["levels"], err = json.Marshal(levels); err != nil {
		return err
	}
	if policy["system"], err = json.Marshal(system); err != nil {
		return err
	}
	doc["policy"], err = json.Marshal(policy)
	return err
}

func missing(raw json.RawMessage) bool {
	return len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func objectOrEmpty(raw json.RawMessage) (map[string]json.RawMessage, error) {
	if missing(raw) {
		return map[string]json.RawMessage{}, nil
	}
	return Object(raw)
}
