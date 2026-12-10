package httpapi

import (
	"testing"

	"github.com/PapilioVPN/xray-node/internal/stats"
)

func TestTrafficSelection(t *testing.T) {
	s, err := trafficSelection("scope=user&name=a%2Bb%40example.org")
	if err != nil || s.Scope != stats.User || s.Name == nil || *s.Name != "a+b@example.org" {
		t.Fatalf("named selection: %+v, %v", s, err)
	}
	s, err = trafficSelection("scope=outbound")
	if err != nil || s.Scope != stats.Outbound || s.Name != nil {
		t.Fatalf("group selection: %+v, %v", s, err)
	}
	for _, query := range []string{"", "scope=host", "scope=user&scope=outbound", "scope=user&name=", "scope=user&name=a&name=b", "scope=user&reset=true", "scope=user&name=%"} {
		if _, err := trafficSelection(query); err == nil {
			t.Errorf("accepted %q", query)
		}
	}
}
