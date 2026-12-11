package stats

import (
	"context"
	"errors"
	"strings"

	"github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
)

type Scope string

const (
	User     Scope = "user"
	Inbound  Scope = "inbound"
	Outbound Scope = "outbound"
)

// Without a name, every counter in the scope is selected.
type Selection struct {
	Scope Scope
	Name  *string
}

type Counter struct {
	Name  string `json:"name"`
	Link  string `json:"link"`
	Type  string `json:"type"`
	Value int64  `json:"value,string"`
}

type Traffic struct {
	ExecutionID string    `json:"execution_id"`
	Stats       []Counter `json:"stats"`
}

func (s Selection) pattern() (string, error) {
	switch s.Scope {
	case User, Inbound, Outbound:
	default:
		return "", ErrInvalidSelection
	}
	if s.Name == nil {
		return string(s.Scope) + ">>>", nil
	}
	if *s.Name == "" {
		return "", ErrInvalidSelection
	}
	return string(s.Scope) + ">>>" + *s.Name + ">>>", nil
}

func (t Target) ReadTraffic(ctx context.Context, s Selection) (Traffic, error) {
	return t.traffic(ctx, s, false)
}

// ResetTraffic obtains the values in the same native call that zeroes them.
// A failed native response does not establish that the reset did not run.
func (t Target) ResetTraffic(ctx context.Context, s Selection) (Traffic, error) {
	return t.traffic(ctx, s, true)
}

func (t Target) traffic(ctx context.Context, s Selection, reset bool) (Traffic, error) {
	pattern, err := s.pattern()
	if err != nil {
		return Traffic{}, err
	}
	if err := t.alive(); err != nil {
		return Traffic{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return Traffic{}, err
	}
	r, err := t.Service.QueryStats(ctx, &command.QueryStatsRequest{Pattern: pattern, Reset_: reset}, grpc.MaxCallRecvMsgSize(MaxNativeReply))
	if err != nil {
		if reset {
			return Traffic{}, errors.Join(ErrResetUnconfirmed, err)
		}
		return Traffic{}, err
	}
	if !reset {
		if err := t.alive(); err != nil {
			return Traffic{}, err
		}
	}
	return Traffic{ExecutionID: t.ExecutionID, Stats: project(r.GetStat())}, nil
}

func project(native []*command.Stat) []Counter {
	result := make([]Counter, 0, len(native))
	for _, record := range native {
		_, rest, found := strings.Cut(record.GetName(), ">>>")
		if !found {
			continue
		}
		name, rest, found := strings.Cut(rest, ">>>")
		if !found || name == "" {
			continue
		}
		link, rest, found := strings.Cut(rest, ">>>")
		if !found || link == "" {
			continue
		}
		kind, _, _ := strings.Cut(rest, ">>>")
		if kind != "" {
			result = append(result, Counter{Name: name, Link: link, Type: kind, Value: record.GetValue()})
		}
	}
	return result
}
