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
	out, err := Prepare(config, initial, exclude, nil, "/tmp/test/api.sock")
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
	if _, err := Prepare(config, initial, exclude, nil, "/tmp/test/api.sock"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown inbound: %v", err)
	}
}
