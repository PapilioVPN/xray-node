package stats

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
)

type queryRecorder struct {
	command.StatsServiceClient
	pattern string
	reset   bool
	calls   int
	err     error
}

func (s *queryRecorder) QueryStats(_ context.Context, req *command.QueryStatsRequest, _ ...grpc.CallOption) (*command.QueryStatsResponse, error) {
	s.pattern, s.reset = req.GetPattern(), req.GetReset_()
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return &command.QueryStatsResponse{Stat: []*command.Stat{
		{Name: "user>>>client+tag@example.test>>>traffic>>>uplink", Value: 15},
		{Name: "user>>>client+tag@example.test>>>traffic>>>downlink>>>extra", Value: 24},
		{Name: "user>>>>>>traffic>>>uplink", Value: 31},
		{Name: "user>>>client+tag@example.test>>>online", Value: 1},
	}}, nil
}

func TestResetTrafficDelegatesOneNativeMutation(t *testing.T) {
	s := new(queryRecorder)
	target := Target{ExecutionID: "execution", Service: s}
	name := "client+tag@example.test"
	out, err := target.ResetTraffic(t.Context(), Selection{Scope: User, Name: &name})
	if err != nil || s.calls != 1 || !s.reset || s.pattern != "user>>>client+tag@example.test>>>" {
		t.Fatalf("unexpected native reset: %+v, %v", s, err)
	}
	want := Traffic{ExecutionID: "execution", Stats: []Counter{
		{Name: name, Link: "traffic", Type: "uplink", Value: 15},
		{Name: name, Link: "traffic", Type: "downlink", Value: 24},
	}}
	if !reflect.DeepEqual(out, want) {
		t.Fatalf("unexpected counter projection: %+v, want %+v", out, want)
	}

	s.err = errors.New("native transport interrupted")
	if _, err := target.ResetTraffic(t.Context(), Selection{Scope: Inbound}); !errors.Is(err, ErrResetUnconfirmed) {
		t.Fatalf("lost response should be inconclusive: %v", err)
	}
	if s.calls != 2 || s.pattern != "inbound>>>" {
		t.Fatalf("the caller must not replay a failed reset: %+v", s)
	}

	if _, err := target.ResetTraffic(t.Context(), Selection{Scope: "unknown"}); !errors.Is(err, ErrInvalidSelection) {
		t.Fatalf("invalid selector should not reach the core: %v", err)
	}
	done := make(chan struct{})
	close(done)
	target.Done = done
	if _, err := target.ResetTraffic(t.Context(), Selection{Scope: Outbound}); !errors.Is(err, ErrExecutionChanged) {
		t.Fatalf("the old execution should not receive a reset: %v", err)
	}
	if s.calls != 2 {
		t.Fatalf("unexpected native call: %+v", s)
	}
}
