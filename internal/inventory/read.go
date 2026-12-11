// Package inventory reads the effective handlers of one borrowed execution.
package inventory

import (
	"context"
	"errors"
	"strings"
	"time"

	handler "github.com/xtls/xray-core/app/proxyman/command"
	"google.golang.org/grpc"
)

const Timeout = 5 * time.Second

var (
	ErrInvalidSelection = errors.New("inbound tag and account email must not be blank")
	ErrExecutionChanged = errors.New("Xray execution changed during inventory read")
	ErrInboundNotFound  = errors.New("native inbound not found")
	ErrUnsupported      = errors.New("native inbound does not implement user management")
)

type Target struct {
	Service     handler.HandlerServiceClient
	ExecutionID string
	Done        <-chan struct{}
}

type Handlers struct {
	ExecutionID string   `json:"execution_id"`
	Tags        []string `json:"tags"`
}

type UserCount struct {
	ExecutionID string `json:"execution_id"`
	InboundTag  string `json:"inbound_tag"`
	Count       int64  `json:"count,string"`
}

type Membership struct {
	ExecutionID string `json:"execution_id"`
	InboundTag  string `json:"inbound_tag"`
	Email       string `json:"email"`
	Present     bool   `json:"present"`
}

func (t Target) alive() error {
	select {
	case <-t.Done:
		return ErrExecutionChanged
	default:
		return nil
	}
}

func (t Target) Inbounds(ctx context.Context) (Handlers, error) {
	if err := t.alive(); err != nil {
		return Handlers{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	reply, err := t.Service.ListInbounds(ctx, &handler.ListInboundsRequest{IsOnlyTags: true}, grpc.MaxCallRecvMsgSize(64<<20))
	if err = t.result(err); err != nil {
		return Handlers{}, err
	}
	tags := make([]string, 0, len(reply.GetInbounds()))
	for _, in := range reply.GetInbounds() {
		tags = append(tags, in.GetTag())
	}
	return Handlers{ExecutionID: t.ExecutionID, Tags: tags}, nil
}

func (t Target) Outbounds(ctx context.Context) (Handlers, error) {
	if err := t.alive(); err != nil {
		return Handlers{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	// The pinned native outbound RPC has no tag-only option. Do not expose
	// the returned sender or proxy configuration through the Node API.
	reply, err := t.Service.ListOutbounds(ctx, &handler.ListOutboundsRequest{}, grpc.MaxCallRecvMsgSize(64<<20))
	if err = t.result(err); err != nil {
		return Handlers{}, err
	}
	tags := make([]string, 0, len(reply.GetOutbounds()))
	for _, out := range reply.GetOutbounds() {
		tags = append(tags, out.GetTag())
	}
	return Handlers{ExecutionID: t.ExecutionID, Tags: tags}, nil
}

func (t Target) CountInboundUsers(ctx context.Context, tag string) (UserCount, error) {
	if strings.TrimSpace(tag) == "" {
		return UserCount{}, ErrInvalidSelection
	}
	if err := t.alive(); err != nil {
		return UserCount{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	reply, err := t.Service.GetInboundUsersCount(ctx, &handler.GetInboundUserRequest{Tag: tag})
	if err = t.result(err); err != nil {
		return UserCount{}, err
	}
	return UserCount{ExecutionID: t.ExecutionID, InboundTag: tag, Count: reply.GetCount()}, nil
}

func (t Target) HasInboundUser(ctx context.Context, tag, email string) (Membership, error) {
	if strings.TrimSpace(tag) == "" || strings.TrimSpace(email) == "" {
		return Membership{}, ErrInvalidSelection
	}
	if err := t.alive(); err != nil {
		return Membership{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	reply, err := t.Service.GetInboundUsers(ctx, &handler.GetInboundUserRequest{Tag: tag, Email: email})
	if err = t.result(err); err != nil {
		return Membership{}, err
	}
	users := reply.GetUsers()
	present := len(users) == 1 && users[0].GetEmail() != ""
	return Membership{ExecutionID: t.ExecutionID, InboundTag: tag, Email: email, Present: present}, nil
}

func (t Target) result(err error) error {
	if changed := t.alive(); changed != nil {
		return changed
	}
	if err != nil {
		// Native Xray reports these two errors as codes.Unknown at this pin.
		switch {
		case strings.Contains(err.Error(), "handler not found:"):
			return ErrInboundNotFound
		case strings.Contains(err.Error(), "proxy is not a UserManager"):
			return ErrUnsupported
		}
	}
	return err
}
