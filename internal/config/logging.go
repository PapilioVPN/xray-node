package config

import (
	"bytes"
	"encoding/json"
)

// consoleLogs keeps one native feed for streaming. File paths are handed to
// the log owner, while native log levels and explicit "none" stay in Xray.
func consoleLogs(doc map[string]json.RawMessage) (access, errors string, err error) {
	raw := bytes.TrimSpace(doc["log"])
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		doc["log"] = json.RawMessage(`{"loglevel":"info"}`)
		return "", "", nil
	}
	fields, err := Object(raw)
	if err != nil {
		return "", "", err
	}
	names := []*string{&access, &errors}
	for i, field := range []string{"access", "error"} {
		if rawPath, ok := fields[field]; ok {
			var path string
			if err := json.Unmarshal(rawPath, &path); err != nil {
				return "", "", err
			}
			if path != "" && path != "none" {
				*names[i] = path
				delete(fields, field)
			}
		}
	}
	if access != "" || errors != "" {
		doc["log"], err = json.Marshal(fields)
	}
	return access, errors, err
}
