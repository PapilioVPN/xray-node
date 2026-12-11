package grpcapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/PapilioVPN/xray-node/internal/accounts"
	"github.com/PapilioVPN/xray-node/internal/apierror"
	"github.com/PapilioVPN/xray-node/internal/grpcapi/nodev1"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func startRequest(req *nodev1.StartRequest) (lifecycle.StartRequest, error) {
	out := lifecycle.StartRequest{Config: req.GetConfig(), KeepAlive: req.GetKeepAliveSeconds(),
		ExcludeInbounds: req.GetExcludeInbounds()}
	if users := req.GetUsers(); users != nil {
		out.Users = decodeUsers(users.GetUsers())
	}
	if initial := req.GetInitialAccounts(); initial != nil {
		out.InitialAccounts = make(map[string][]json.RawMessage, len(initial))
		for tag, msg := range initial {
			entries := make([]json.RawMessage, 0, len(msg.GetJson()))
			for _, raw := range msg.GetJson() {
				if !json.Valid(raw) {
					return lifecycle.StartRequest{}, errors.New("invalid native account JSON")
				}
				entries = append(entries, json.RawMessage(raw))
			}
			out.InitialAccounts[tag] = entries
		}
	}
	return out, nil
}

func decodeUsers(in []*nodev1.User) []accounts.User {
	out := make([]accounts.User, len(in))
	for i, user := range in {
		out[i] = decodeUser(user)
	}
	return out
}

func decodeUser(in *nodev1.User) accounts.User {
	out := accounts.User{Email: in.GetEmail(), Inbounds: in.GetInbounds()}
	p := in.GetProxies()
	if x := p.GetVmess(); x != nil {
		out.Proxies.VMess = &accounts.VMess{ID: x.GetId()}
	}
	if x := p.GetVless(); x != nil {
		out.Proxies.VLESS = &accounts.VLESS{ID: x.GetId(), Flow: x.GetFlow()}
	}
	if x := p.GetTrojan(); x != nil {
		out.Proxies.Trojan = &accounts.Trojan{Password: x.GetPassword()}
	}
	if x := p.GetShadowsocks(); x != nil {
		out.Proxies.Shadowsocks = &accounts.Shadowsocks{Password: x.GetPassword(), Method: x.GetMethod()}
	}
	if x := p.GetWireguard(); x != nil {
		out.Proxies.WireGuard = &accounts.WireGuard{PublicKey: x.GetPublicKey(), PeerIPs: x.GetPeerIps(), PreSharedKey: x.GetPreSharedKey()}
	}
	if x := p.GetHysteria(); x != nil {
		out.Proxies.Hysteria = &accounts.Hysteria{Auth: x.GetAuth()}
	}
	if x := p.GetMasque(); x != nil {
		out.Proxies.MASQUE = &accounts.MASQUE{Pass: x.GetPass()}
	}
	return out
}

func (s *service) SyncOne(ctx context.Context, user *nodev1.User) (*nodev1.Execution, error) {
	info, err := s.manager.SyncUser(ctx, decodeUser(user))
	if err != nil {
		return nil, failure(apierror.Accounts(err))
	}
	return execution(info), nil
}

func (s *service) Replace(ctx context.Context, req *nodev1.Snapshot) (*nodev1.Execution, error) {
	if req.GetUsers() == nil {
		return nil, failure(apierror.Accounts(lifecycle.ErrSnapshotRequired))
	}
	info, err := s.manager.SyncUsers(ctx, decodeUsers(req.GetUsers().GetUsers()))
	if err != nil {
		return nil, failure(apierror.Accounts(err))
	}
	return execution(info), nil
}

func (s *service) SyncBatch(stream grpc.ClientStreamingServer[nodev1.UserChunk, nodev1.Execution]) error {
	chunks := make(accounts.Chunks)
	var received int
	invalid := apierror.Failure{HTTP: http.StatusBadRequest, Reason: "invalid_chunks"}
	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return failure(invalid)
		}
		if err != nil {
			return err
		}
		// Bound total admission memory, not just individual protobuf messages.
		received += proto.Size(chunk) + 5
		if received > maxMessageBytes {
			return failure(apierror.Failure{HTTP: http.StatusRequestEntityTooLarge, Reason: "request_too_large"})
		}
		chunks.Add(chunk.GetIndex(), decodeUsers(chunk.GetUsers()))
		if !chunk.GetLast() {
			continue
		}
		users, err := chunks.Complete(chunk.GetIndex())
		if err != nil {
			return failure(invalid)
		}
		ctx := stream.Context()
		if err := ctx.Err(); err != nil {
			return status.FromContextError(err).Err()
		}
		info, err := s.manager.SyncUserBatch(ctx, users)
		if err != nil {
			return failure(apierror.Accounts(err))
		}
		return stream.SendAndClose(execution(info))
	}
}
