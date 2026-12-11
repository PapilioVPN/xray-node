package config

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/PapilioVPN/xray-node/internal/accounts"
)

var ErrInvalid = errors.New("invalid Xray configuration")

// Prepared carries the engine bytes and filesystem sockets created by native inbounds.
type Prepared struct {
	JSON                []byte
	UnixInbounds        []string
	AccessLog           string
	ErrorLog            string
	Observatory         bool
	ExcludedLatencyTags map[string]bool
}

type AccountSource struct {
	Initial   map[string][]json.RawMessage
	Exclude   []string
	Users     []accounts.User
	Overrides map[string][]json.RawMessage
}

func (a AccountSource) apply(doc map[string]json.RawMessage) error {
	if err := setStartupAccounts(doc, a.Initial, a.Exclude, a.Users); err != nil {
		return err
	}
	return setStartupAccounts(doc, a.Overrides, a.Exclude, nil)
}

func Prepare(raw string, source AccountSource, socket string) (Prepared, error) {
	doc, err := Object([]byte(raw))
	if err != nil {
		return Prepared{}, fmt.Errorf("%w: config must be a JSON object", ErrInvalid)
	}
	observatory, excluded, err := prepareAPI(doc, socket)
	if err != nil {
		return Prepared{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if _, ok := doc["routing"]; !ok {
		doc["routing"] = json.RawMessage("{}")
	}
	if err := setStatsPolicy(doc); err != nil {
		return Prepared{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	access, errorLog, err := consoleLogs(doc)
	if err != nil {
		return Prepared{}, fmt.Errorf("%w: invalid log settings: %v", ErrInvalid, err)
	}
	if err := source.apply(doc); err != nil {
		return Prepared{}, err
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return Prepared{}, err
	}
	paths, err := unixInbounds(doc["inbounds"])
	if err != nil {
		return Prepared{}, fmt.Errorf("%w: invalid inbounds: %v", ErrInvalid, err)
	}
	return Prepared{JSON: data, UnixInbounds: paths, AccessLog: access, ErrorLog: errorLog, Observatory: observatory, ExcludedLatencyTags: excluded}, nil
}

func Object(data []byte) (map[string]json.RawMessage, error) {
	var v map[string]json.RawMessage
	err := json.Unmarshal(data, &v)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, errors.New("expected non-null JSON object")
	}
	return v, nil
}
