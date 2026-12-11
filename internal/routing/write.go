package routing

import (
	"context"

	router "github.com/xtls/xray-core/app/router/command"
	"github.com/xtls/xray-core/common/serial"
)

func (t Target) Add(ctx context.Context, config *serial.TypedMessage, reset bool) error {
	if err := t.alive(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := t.Service.AddRule(ctx, &router.AddRuleRequest{Config: config, ShouldAppend: !reset})
	return mutationError(err)
}

func (t Target) Remove(ctx context.Context, tag string) error {
	if tag == "" {
		return ErrTagRequired
	}
	if err := t.alive(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := t.Service.RemoveRule(ctx, &router.RemoveRuleRequest{RuleTag: tag})
	return mutationError(err)
}

func (t Target) Override(ctx context.Context, balancer, target string) error {
	if balancer == "" {
		return ErrTagRequired
	}
	if err := t.alive(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := t.Service.OverrideBalancerTarget(ctx, &router.OverrideBalancerTargetRequest{BalancerTag: balancer, Target: target})
	return mutationError(err)
}
