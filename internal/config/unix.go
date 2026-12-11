package config

import (
	"encoding/json"
	"strings"
)

// unixInbounds understands Xray's path,mode listen syntax. TCP addresses
// and abstract Unix sockets do not name filesystem resources.
func unixInbounds(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var inbounds []struct {
		Listen string `json:"listen"`
	}
	if err := json.Unmarshal(raw, &inbounds); err != nil {
		return nil, err
	}
	var paths []string
	seen := make(map[string]bool)
	for _, in := range inbounds {
		path, _, _ := strings.Cut(strings.TrimSpace(in.Listen), ",")
		if strings.HasPrefix(path, "/") && !seen[path] {
			seen[path] = true
			paths = append(paths, path)
		}
	}
	return paths, nil
}
