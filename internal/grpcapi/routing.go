package grpcapi

import (
	"context"

	"github.com/PapilioVPN/xray-node/internal/apierror"
	"github.com/PapilioVPN/xray-node/internal/grpcapi/nodev1"
	"github.com/PapilioVPN/xray-node/internal/routing"
)

func (s *service) routeTarget() (routing.Target, error) {
	target, ok := s.manager.RoutingTarget()
	if !ok {
		return routing.Target{}, notRunning()
	}
	return target, nil
}

func (s *service) ListRules(ctx context.Context, _ *nodev1.Empty) (*nodev1.Rules, error) {
	target, err := s.routeTarget()
	if err != nil {
		return nil, err
	}
	out, err := target.List(ctx)
	if err != nil {
		return nil, failure(apierror.Routing(err))
	}
	rules := make([]*nodev1.Rule, len(out.Rules))
	for i, r := range out.Rules {
		rules[i] = &nodev1.Rule{RuleTag: r.RuleTag, OutboundTag: r.OutboundTag}
	}
	return &nodev1.Rules{ExecutionId: out.ExecutionID, Rules: rules}, nil
}

func (s *service) Balancer(ctx context.Context, req *nodev1.Tag) (*nodev1.BalancerInfo, error) {
	target, err := s.routeTarget()
	if err != nil {
		return nil, err
	}
	out, err := target.Balancer(ctx, req.GetTag())
	if err != nil {
		return nil, failure(apierror.Routing(err))
	}
	return &nodev1.BalancerInfo{ExecutionId: out.ExecutionID, OverrideTarget: out.OverrideTarget,
		PrincipleTarget: out.PrincipleTarget}, nil
}

func (s *service) TestRoute(ctx context.Context, req *nodev1.TestRequest) (*nodev1.RouteResult, error) {
	target, err := s.routeTarget()
	if err != nil {
		return nil, err
	}
	out, err := target.Test(ctx, routing.TestRequest{
		InboundTag: req.GetInboundTag(), Network: req.GetNetwork(), TargetIP: req.GetTargetIp(),
		TargetDomain: req.GetTargetDomain(), TargetPort: req.GetTargetPort(), Protocol: req.GetProtocol(),
		User: req.GetUser(), Attributes: req.GetAttributes(), FieldSelectors: req.GetFieldSelectors(),
		PublishResult: req.GetPublishResult(),
	})
	if err != nil {
		return nil, failure(apierror.Routing(err))
	}
	return &nodev1.RouteResult{ExecutionId: out.ExecutionID, OutboundTag: out.OutboundTag,
		OutboundGroupTags: out.OutboundGroupTags, InboundTag: out.InboundTag, Network: out.Network,
		TargetDomain: out.TargetDomain}, nil
}

func (s *service) AddRule(ctx context.Context, req *nodev1.AddRequest) (*nodev1.Empty, error) {
	if err := s.manager.AddRoutingRule(ctx, req.GetRule(), req.GetShouldReset()); err != nil {
		return nil, failure(apierror.Routing(err))
	}
	return &nodev1.Empty{}, nil
}

func (s *service) RemoveRule(ctx context.Context, req *nodev1.Tag) (*nodev1.Empty, error) {
	if err := s.manager.RemoveRoutingRule(ctx, req.GetTag()); err != nil {
		return nil, failure(apierror.Routing(err))
	}
	return &nodev1.Empty{}, nil
}

func (s *service) OverrideBalancer(ctx context.Context, req *nodev1.OverrideRequest) (*nodev1.Empty, error) {
	if err := s.manager.OverrideBalancerTarget(ctx, req.GetBalancerTag(), req.GetTarget()); err != nil {
		return nil, failure(apierror.Routing(err))
	}
	return &nodev1.Empty{}, nil
}
