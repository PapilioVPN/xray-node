package routing

import (
	"context"
	"errors"
	"reflect"
	"testing"

	router "github.com/xtls/xray-core/app/router/command"
	xnet "github.com/xtls/xray-core/common/net"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type recorder struct {
	router.RoutingServiceClient
	test *router.TestRouteRequest
	err  error
	adds int
}

func (r *recorder) TestRoute(_ context.Context, req *router.TestRouteRequest, _ ...grpc.CallOption) (*router.RoutingContext, error) {
	r.test = req
	return &router.RoutingContext{OutboundTag: "local"}, nil
}

func (r *recorder) AddRule(context.Context, *router.AddRuleRequest, ...grpc.CallOption) (*router.AddRuleResponse, error) {
	r.adds++
	return nil, r.err
}

func TestRouteForwardsNativeContextAndSelectors(t *testing.T) {
	r := new(recorder)
	target := Target{Service: r, ExecutionID: "borrowed"}
	want := TestRequest{
		InboundTag: "fixture", TargetIP: "192.0.2.1", TargetDomain: "local.example.test",
		Network: "UDP", TargetPort: 53, Protocol: "dns", User: "client@example.test",
		Attributes: map[string]string{"fixture": "value"}, FieldSelectors: []string{"outbound"}, PublishResult: true,
	}
	out, err := target.Test(t.Context(), want)
	if err != nil || out.OutboundTag != "local" || out.ExecutionID != "borrowed" || out.Network != "" {
		t.Fatalf("native route: %+v, %v", out, err)
	}
	ctx := r.test.GetRoutingContext()
	if ctx.GetNetwork() != xnet.Network_UDP || ctx.GetInboundTag() != want.InboundTag ||
		len(ctx.GetTargetIPs()) != 1 || ctx.GetTargetPort() != want.TargetPort || ctx.GetTargetDomain() != want.TargetDomain ||
		ctx.GetProtocol() != want.Protocol || ctx.GetUser() != want.User || !reflect.DeepEqual(ctx.GetAttributes(), want.Attributes) ||
		!reflect.DeepEqual(r.test.GetFieldSelectors(), want.FieldSelectors) || !r.test.GetPublishResult() {
		t.Fatalf("routing request differs: %v", r.test)
	}
}

func TestRoutingWriteNeverReplaysNativeMutation(t *testing.T) {
	r := &recorder{err: status.Error(codes.Unavailable, "transport closed after send")}
	target := Target{Service: r}
	if err := target.Add(t.Context(), nil, false); !errors.Is(err, ErrUnconfirmed) || r.adds != 1 {
		t.Fatalf("one ambiguous write expected: %d calls, %v", r.adds, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := target.Add(ctx, nil, false); !errors.Is(err, context.Canceled) || r.adds != 1 {
		t.Fatalf("abandoned write should not reach Xray: %d calls, %v", r.adds, err)
	}
}
