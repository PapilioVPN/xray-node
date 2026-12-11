package config

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// prepareAPI keeps management on the execution-owned Unix listener and
// enables the optional observatory feature only when configured or requested.
func prepareAPI(doc map[string]json.RawMessage, socket string) (bool, map[string]bool, error) {
	provided, err := apiServices(doc["api"])
	if err != nil {
		return false, nil, err
	}
	enabled, excluded, err := normalizeObservatory(doc, provided)
	if err != nil {
		return false, nil, err
	}
	services := []string{"HandlerService", "LoggerService", "StatsService", "RoutingService"}
	if slices.Contains(provided, "reflectionservice") {
		services = append(services, "ReflectionService")
	}
	if enabled {
		services = append(services, "ObservatoryService")
	}
	doc["api"], err = json.Marshal(struct {
		Tag      string   `json:"tag"`
		Listen   string   `json:"listen"`
		Services []string `json:"services"`
	}{Tag: "papiliovpn-node-api", Listen: socket, Services: services})
	return enabled, excluded, err
}

func apiServices(raw json.RawMessage) ([]string, error) {
	if missing(raw) {
		return nil, nil
	}
	var api struct {
		Services []string `json:"services"`
	}
	if err := json.Unmarshal(raw, &api); err != nil {
		return nil, fmt.Errorf("api: %w", err)
	}
	for i, service := range api.Services {
		api.Services[i] = strings.ToLower(strings.TrimSpace(service))
	}
	return api.Services, nil
}

// NormalizeObservatory applies the startup selectors without rewriting the API.
// Reload planning compares the resulting static observers before using live RPCs.
func NormalizeObservatory(doc map[string]json.RawMessage) error {
	services, err := apiServices(doc["api"])
	if err != nil {
		return err
	}
	_, _, err = normalizeObservatory(doc, services)
	return err
}

func normalizeObservatory(doc map[string]json.RawMessage, services []string) (bool, map[string]bool, error) {
	enabled := !missing(doc["observatory"]) || !missing(doc["burstObservatory"])
	byTag, err := outboundProtocols(doc["outbounds"])
	if err != nil {
		return false, nil, err
	}
	excluded := excludedTags(byTag)
	if !enabled && slices.Contains(services, "observatoryservice") {
		var tags []string
		for tag := range byTag {
			if !excluded[tag] {
				tags = append(tags, tag)
			}
		}
		slices.Sort(tags)
		// This is the reference default for an explicitly requested service.
		raw, err := json.Marshal(struct {
			Tags     []string `json:"subjectSelector"`
			ProbeURL string   `json:"probeURL"`
			Interval string   `json:"probeInterval"`
		}{Tags: tags, ProbeURL: "https://www.google.com/generate_204", Interval: "10s"})
		if err != nil {
			return false, nil, err
		}
		doc["observatory"] = raw
		enabled = true
	}
	if enabled {
		for _, name := range []string{"observatory", "burstObservatory"} {
			raw := doc[name]
			if missing(raw) || len(excluded) == 0 {
				continue
			}
			obj, err := Object(raw)
			if err != nil {
				return false, nil, fmt.Errorf("%s: %w", name, err)
			}
			var selectors []string
			if raw := obj["subjectSelector"]; !missing(raw) {
				if err := json.Unmarshal(raw, &selectors); err != nil {
					return false, nil, fmt.Errorf("%s selectors: %w", name, err)
				}
				selectors = slices.DeleteFunc(selectors, func(tag string) bool { return excluded[strings.TrimSpace(tag)] })
				obj["subjectSelector"], err = json.Marshal(selectors)
				if err != nil {
					return false, nil, err
				}
				doc[name], err = json.Marshal(obj)
				if err != nil {
					return false, nil, err
				}
			}
		}
	}
	return enabled, excluded, nil
}

func outboundProtocols(raw json.RawMessage) (map[string]string, error) {
	if missing(raw) {
		return nil, nil
	}
	var outbounds []struct {
		Tag      string `json:"tag"`
		Protocol string `json:"protocol"`
	}
	if err := json.Unmarshal(raw, &outbounds); err != nil {
		return nil, fmt.Errorf("outbounds: %w", err)
	}
	out := make(map[string]string, len(outbounds))
	for _, item := range outbounds {
		if tag, protocol := strings.TrimSpace(item.Tag), strings.TrimSpace(item.Protocol); tag != "" && protocol != "" {
			out[tag] = protocol
		}
	}
	return out, nil
}

func excludedTags(protocols map[string]string) map[string]bool {
	excluded := make(map[string]bool)
	for tag, protocol := range protocols {
		switch protocol {
		case "blackhole", "dns", "loopback":
			excluded[tag] = true
		}
	}
	return excluded
}

func LatencyExclusions(config string) (map[string]bool, error) {
	doc, err := Object([]byte(config))
	if err != nil {
		return nil, err
	}
	byTag, err := outboundProtocols(doc["outbounds"])
	if err != nil {
		return nil, err
	}
	return excludedTags(byTag), nil
}
