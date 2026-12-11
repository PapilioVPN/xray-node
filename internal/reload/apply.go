package reload

import (
	"context"

	"github.com/PapilioVPN/xray-node/internal/routing"

	handler "github.com/xtls/xray-core/app/proxyman/command"
	"github.com/xtls/xray-core/app/router"
	native "github.com/xtls/xray-core/app/router/command"
	"github.com/xtls/xray-core/common/serial"
	"github.com/xtls/xray-core/core"
	"google.golang.org/grpc"
)

// Apply executes the plan in native order. On any failure the lifecycle
// owner must reconcile the process because earlier steps may have succeeded.
func (plan ChangeSet) Apply(ctx context.Context, conn *grpc.ClientConn, compiled *core.Config) bool {
	handlers := make(map[string]*core.OutboundHandlerConfig, len(compiled.Outbound))
	for _, out := range compiled.Outbound {
		handlers[out.GetTag()] = out
	}
	var rules *serial.TypedMessage
	if plan.router {
		for _, app := range compiled.App {
			if app.GetType() == serial.GetMessageType(&router.Config{}) {
				rules = app
				break
			}
		}
		if rules == nil {
			return false
		}
	}
	for _, step := range plan.beforeRules {
		if !step.remove && handlers[step.tag] == nil {
			return false
		}
	}
	h := handler.NewHandlerServiceClient(conn)
	changeOutbound := func(step outboundStep) error {
		if step.remove {
			_, err := h.RemoveOutbound(ctx, &handler.RemoveOutboundRequest{Tag: step.tag})
			return err
		}
		_, err := h.AddOutbound(ctx, &handler.AddOutboundRequest{Outbound: handlers[step.tag]})
		return err
	}
	for _, step := range plan.beforeRules {
		if err := changeOutbound(step); err != nil {
			return false
		}
	}
	if rules != nil {
		client := routing.Target{Service: native.NewRoutingServiceClient(conn)}
		if err := client.Add(ctx, rules, true); err != nil {
			return false
		}
	}
	for _, step := range plan.afterRules {
		if err := changeOutbound(step); err != nil {
			return false
		}
	}
	return true
}
