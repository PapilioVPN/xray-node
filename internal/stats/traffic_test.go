package stats

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/xtls/xray-core/app/stats/command"
)

func TestTrafficPattern(t *testing.T) {
	name := "u+2@example.org"
	for _, scope := range []Scope{User, Inbound, Outbound} {
		group, groupErr := (Selection{Scope: scope}).pattern()
		named, namedErr := (Selection{Scope: scope, Name: &name}).pattern()
		if groupErr != nil || namedErr != nil || group != string(scope)+">>>" ||
			named != string(scope)+">>>"+name+">>>" {
			t.Fatalf("%s: group %q (%v), named %q (%v)", scope, group, groupErr, named, namedErr)
		}
	}
	empty := ""
	if _, err := (Selection{Scope: User, Name: &empty}).pattern(); err == nil {
		t.Fatal("empty name broadened the selection")
	}
}

func TestCounterProjection(t *testing.T) {
	input := []*command.Stat{
		nil, {Name: "invalid"}, {Name: "s>>>n>>>l"}, {Name: "s>>>>>>traffic>>>uplink"},
		{Name: "s>>>n>>>>>>uplink"}, {Name: "s>>>n>>>traffic>>>>>>too-many"},
		{Name: "s>>>n>>>traffic>>>uplink", Value: -3},
		{Name: "odd>>>n>>>traffic>>>downlink>>>extra", Value: 7},
		{Name: "s>>>n>>>traffic>>>uplink"},
	}
	want := []Counter{
		{Name: "n", Link: "traffic", Type: "uplink", Value: -3},
		{Name: "n", Link: "traffic", Type: "downlink", Value: 7},
		{Name: "n", Link: "traffic", Type: "uplink", Value: 0},
	}
	if got := projectCounters(input); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// Split is the reference allocation shape; the same output container and
// inputs in both cases isolate projection cost from native gRPC and scanning.
func splitProjection(in []*command.Stat) []Counter {
	out := make([]Counter, 0, len(in))
	for _, record := range in {
		segments := strings.Split(record.GetName(), ">>>")
		if len(segments) >= 4 && segments[1] != "" && segments[2] != "" && segments[3] != "" {
			out = append(out, Counter{
				Name: segments[1], Link: segments[2], Type: segments[3], Value: record.GetValue(),
			})
		}
	}
	return out
}

var counterSink []Counter

func BenchmarkTrafficProjection(b *testing.B) {
	for _, size := range []int{32, 4096} {
		in := make([]*command.Stat, size)
		for i := range in {
			in[i] = &command.Stat{Name: fmt.Sprintf("user>>>%d@example.org>>>traffic>>>uplink", i), Value: int64(i)}
		}
		for _, impl := range []struct {
			name string
			run  func([]*command.Stat) []Counter
		}{{"split", splitProjection}, {"cut", projectCounters}} {
			b.Run(fmt.Sprintf("%d/%s", size, impl.name), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					counterSink = impl.run(in)
				}
			})
		}
	}
}
