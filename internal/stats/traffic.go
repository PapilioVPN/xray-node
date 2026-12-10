package stats

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
)

const maxTrafficReply = 4 << 20

var ErrInvalidTrafficSelection = errors.New("invalid traffic selection")
var ErrResetUnconfirmed = errors.New("traffic reset outcome unconfirmed")

type Scope string

const (
	User     Scope = "user"
	Inbound  Scope = "inbound"
	Outbound Scope = "outbound"
)

// Selection addresses every counter in a scope when Name is nil, or a
// single named entity (which can have multiple counters) otherwise.
type Selection struct {
	Scope Scope
	Name  *string
}

type Counter struct {
	Name  string
	Link  string
	Type  string
	Value int64
}

type Traffic struct {
	InstanceID  string
	ExecutionID string
	Counters    []Counter
}

func (s Selection) pattern() (string, error) {
	switch s.Scope {
	case User, Inbound, Outbound:
	default:
		return "", ErrInvalidTrafficSelection
	}
	if s.Name == nil {
		return string(s.Scope) + ">>>", nil
	}
	if *s.Name == "" {
		return "", ErrInvalidTrafficSelection
	}
	return string(s.Scope) + ">>>" + *s.Name + ">>>", nil
}

// ReadTraffic preserves PasarGuard's native substring-match selection.
func (c *Client) ReadTraffic(ctx context.Context, selection Selection) (Traffic, error) {
	return c.traffic(ctx, selection, false)
}

// ResetTraffic returns the values observed while resetting the same selection.
// A dispatched request with no confirmed reply must not be replayed blindly.
func (c *Client) ResetTraffic(ctx context.Context, selection Selection) (Traffic, error) {
	return c.traffic(ctx, selection, true)
}

func (c *Client) traffic(ctx context.Context, selection Selection, reset bool) (Traffic, error) {
	pattern, err := selection.pattern()
	if err != nil {
		return Traffic{}, err
	}
	before, err := c.running()
	if err != nil {
		return Traffic{}, err
	}
	if err := ctx.Err(); err != nil {
		return Traffic{}, err
	}
	ctx, cancel := sampleContext(ctx)
	defer cancel()
	reply, err := c.api.QueryStats(ctx, &command.QueryStatsRequest{
		Pattern: pattern, Reset_: reset,
	}, grpc.MaxCallRecvMsgSize(maxTrafficReply))
	if err != nil {
		return Traffic{}, trafficFailure(reset, fmt.Errorf("query native counters: %w", err))
	}
	if !c.stillRunning(before.ExecutionID) {
		return Traffic{}, trafficFailure(reset, ErrExecutionChanged)
	}
	return Traffic{
		InstanceID: before.InstanceID, ExecutionID: before.ExecutionID,
		Counters: projectCounters(reply.GetStat()),
	}, nil
}

func trafficFailure(reset bool, err error) error {
	if reset {
		return errors.Join(ErrResetUnconfirmed, err)
	}
	return err
}

func projectCounters(native []*command.Stat) []Counter {
	counters := make([]Counter, 0, len(native))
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
		if kind == "" {
			continue
		}
		counters = append(counters, Counter{Name: name, Link: link, Type: kind, Value: record.GetValue()})
	}
	return counters
}
