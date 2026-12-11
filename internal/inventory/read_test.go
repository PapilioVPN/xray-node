package inventory

import (
	"context"
	"errors"
	"slices"
	"testing"

	handler "github.com/xtls/xray-core/app/proxyman/command"
	"github.com/xtls/xray-core/common/protocol"
	"github.com/xtls/xray-core/core"
	"google.golang.org/grpc"
)

type native struct {
	handler.HandlerServiceClient
	t *testing.T

	inbounds, counts, lookups int
}

func (n *native) ListInbounds(_ context.Context, req *handler.ListInboundsRequest, _ ...grpc.CallOption) (*handler.ListInboundsResponse, error) {
	n.inbounds++
	if !req.GetIsOnlyTags() {
		n.t.Fatal("listing inbounds must not ask Xray for full handler configs")
	}
	return &handler.ListInboundsResponse{Inbounds: []*core.InboundHandlerConfig{{Tag: "live"}}}, nil
}

func (n *native) GetInboundUsersCount(_ context.Context, req *handler.GetInboundUserRequest, _ ...grpc.CallOption) (*handler.GetInboundUsersCountResponse, error) {
	n.counts++
	if req.GetTag() != "live" {
		n.t.Fatalf("wrong inbound count target: %q", req.GetTag())
	}
	return &handler.GetInboundUsersCountResponse{Count: 12345}, nil
}

func (n *native) GetInboundUsers(_ context.Context, req *handler.GetInboundUserRequest, _ ...grpc.CallOption) (*handler.GetInboundUserResponse, error) {
	n.lookups++
	if req.GetTag() != "live" || req.GetEmail() != "alice" {
		n.t.Fatalf("lookup did not use an exact native query: %+v", req)
	}
	return &handler.GetInboundUserResponse{Users: []*protocol.User{{Email: "alice"}}}, nil
}

func TestInventoryUsesOneNativeRead(t *testing.T) {
	n := &native{t: t}
	done := make(chan struct{})
	target := Target{Service: n, ExecutionID: "borrowed", Done: done}
	tags, err := target.Inbounds(t.Context())
	if err != nil || tags.ExecutionID != "borrowed" || !slices.Equal(tags.Tags, []string{"live"}) {
		t.Fatalf("list tags: %+v, %v", tags, err)
	}
	count, err := target.CountInboundUsers(t.Context(), "live")
	if err != nil || count.Count != 12345 || n.lookups != 0 {
		t.Fatalf("native count must not load a list: %+v, %v", count, err)
	}
	if _, err := target.HasInboundUser(t.Context(), "live", " "); !errors.Is(err, ErrInvalidSelection) {
		t.Fatalf("blank lookup: %v", err)
	}
	member, err := target.HasInboundUser(t.Context(), "live", "alice")
	if err != nil || !member.Present {
		t.Fatalf("native lookup: %+v, %v", member, err)
	}
	close(done)
	if _, err := target.CountInboundUsers(t.Context(), "live"); !errors.Is(err, ErrExecutionChanged) {
		t.Fatalf("retired execution lookup: %v", err)
	}
	if n.inbounds != 1 || n.counts != 1 || n.lookups != 1 {
		t.Fatalf("unexpected native reads: %+v", n)
	}
}
