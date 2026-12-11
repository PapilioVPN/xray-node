package grpcapi

import (
	"context"

	"github.com/PapilioVPN/xray-node/internal/apierror"
	"github.com/PapilioVPN/xray-node/internal/grpcapi/nodev1"
)

func (s *service) ListInbounds(ctx context.Context, _ *nodev1.Empty) (*nodev1.HandlerTags, error) {
	target, ok := s.manager.InventoryTarget()
	if !ok {
		return nil, notRunning()
	}
	value, err := target.Inbounds(ctx)
	if err != nil {
		return nil, failure(apierror.Inventory(err))
	}
	return &nodev1.HandlerTags{ExecutionId: value.ExecutionID, Tags: value.Tags}, nil
}

func (s *service) ListOutbounds(ctx context.Context, _ *nodev1.Empty) (*nodev1.HandlerTags, error) {
	target, ok := s.manager.InventoryTarget()
	if !ok {
		return nil, notRunning()
	}
	value, err := target.Outbounds(ctx)
	if err != nil {
		return nil, failure(apierror.Inventory(err))
	}
	return &nodev1.HandlerTags{ExecutionId: value.ExecutionID, Tags: value.Tags}, nil
}

func (s *service) CountInboundUsers(ctx context.Context, q *nodev1.Tag) (*nodev1.InboundUserCount, error) {
	target, ok := s.manager.InventoryTarget()
	if !ok {
		return nil, notRunning()
	}
	value, err := target.CountInboundUsers(ctx, q.GetTag())
	if err != nil {
		return nil, failure(apierror.Inventory(err))
	}
	return &nodev1.InboundUserCount{ExecutionId: value.ExecutionID, InboundTag: value.InboundTag, Count: value.Count}, nil
}

func (s *service) HasInboundUser(ctx context.Context, q *nodev1.InboundUser) (*nodev1.InboundMembership, error) {
	target, ok := s.manager.InventoryTarget()
	if !ok {
		return nil, notRunning()
	}
	value, err := target.HasInboundUser(ctx, q.GetTag(), q.GetEmail())
	if err != nil {
		return nil, failure(apierror.Inventory(err))
	}
	return &nodev1.InboundMembership{ExecutionId: value.ExecutionID, InboundTag: value.InboundTag,
		Email: value.Email, Present: value.Present}, nil
}
