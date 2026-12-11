package routing

import (
	"context"
	"net"
	"strings"

	router "github.com/xtls/xray-core/app/router/command"
	xnet "github.com/xtls/xray-core/common/net"
	"google.golang.org/grpc"
)

type Rule struct {
	RuleTag     string `json:"rule_tag"`
	OutboundTag string `json:"outbound_tag"`
}

type Rules struct {
	ExecutionID string `json:"execution_id"`
	Rules       []Rule `json:"rules"`
}

type Balancer struct {
	ExecutionID     string   `json:"execution_id"`
	OverrideTarget  string   `json:"override_target"`
	PrincipleTarget []string `json:"principle_target"`
}

type TestRequest struct {
	InboundTag     string            `json:"inbound_tag"`
	Network        string            `json:"network"`
	TargetIP       string            `json:"target_ip"`
	TargetDomain   string            `json:"target_domain"`
	TargetPort     uint32            `json:"target_port"`
	Protocol       string            `json:"protocol"`
	User           string            `json:"user"`
	Attributes     map[string]string `json:"attributes"`
	FieldSelectors []string          `json:"field_selectors"`
	PublishResult  bool              `json:"publish_result"`
}

type Route struct {
	ExecutionID       string   `json:"execution_id"`
	OutboundTag       string   `json:"outbound_tag"`
	OutboundGroupTags []string `json:"outbound_group_tags"`
	InboundTag        string   `json:"inbound_tag"`
	Network           string   `json:"network,omitempty"`
	TargetDomain      string   `json:"target_domain"`
}

func (t Target) List(ctx context.Context) (Rules, error) {
	if err := t.alive(); err != nil {
		return Rules{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	reply, err := t.Service.ListRule(ctx, &router.ListRuleRequest{}, grpc.MaxCallRecvMsgSize(maxNativeReply))
	if err != nil {
		return Rules{}, readError(err)
	}
	if err := t.alive(); err != nil {
		return Rules{}, err
	}
	rules := make([]Rule, 0, len(reply.GetRules()))
	for _, r := range reply.GetRules() {
		rules = append(rules, Rule{OutboundTag: r.GetTag(), RuleTag: r.GetRuleTag()})
	}
	return Rules{ExecutionID: t.ExecutionID, Rules: rules}, nil
}

func (t Target) Balancer(ctx context.Context, tag string) (Balancer, error) {
	if tag == "" {
		return Balancer{}, ErrTagRequired
	}
	if err := t.alive(); err != nil {
		return Balancer{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	reply, err := t.Service.GetBalancerInfo(ctx, &router.GetBalancerInfoRequest{Tag: tag}, grpc.MaxCallRecvMsgSize(maxNativeReply))
	if err != nil {
		return Balancer{}, readError(err)
	}
	if err := t.alive(); err != nil {
		return Balancer{}, err
	}
	b := reply.GetBalancer()
	return Balancer{ExecutionID: t.ExecutionID, OverrideTarget: b.GetOverride().GetTarget(),
		PrincipleTarget: b.GetPrincipleTarget().GetTag()}, nil
}

func (t Target) Test(ctx context.Context, req TestRequest) (Route, error) {
	if err := t.alive(); err != nil {
		return Route{}, err
	}
	var network xnet.Network
	switch strings.ToLower(req.Network) {
	case "tcp":
		network = xnet.Network_TCP
	case "udp":
		network = xnet.Network_UDP
	}
	input := &router.RoutingContext{
		InboundTag: req.InboundTag, Network: network, TargetDomain: req.TargetDomain, TargetPort: req.TargetPort,
		Protocol: req.Protocol, User: req.User, Attributes: req.Attributes,
	}
	if ip := net.ParseIP(req.TargetIP); ip != nil {
		input.TargetIPs = [][]byte{ip}
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	result, err := t.Service.TestRoute(ctx, &router.TestRouteRequest{
		RoutingContext: input, FieldSelectors: req.FieldSelectors, PublishResult: req.PublishResult,
	}, grpc.MaxCallRecvMsgSize(maxNativeReply))
	if err != nil {
		return Route{}, readError(err)
	}
	if err := t.alive(); err != nil {
		return Route{}, err
	}
	out := Route{ExecutionID: t.ExecutionID, OutboundTag: result.GetOutboundTag(), OutboundGroupTags: result.GetOutboundGroupTags(),
		InboundTag: result.GetInboundTag(), TargetDomain: result.GetTargetDomain()}
	if networkSelected(req.FieldSelectors) {
		out.Network = strings.ToLower(result.GetNetwork().String())
	}
	return out, nil
}

// Match Xray's prefix selectors. Its non-optional network enum cannot
// distinguish an unselected field from a selected unknown value on its own.
func networkSelected(selectors []string) bool {
	if len(selectors) == 0 {
		return true
	}
	for _, selector := range selectors {
		if strings.HasPrefix("network", selector) {
			return true
		}
	}
	return false
}
