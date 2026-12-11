package stats

import (
	"context"

	"github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
)

type OnlineCount struct {
	ExecutionID string `json:"execution_id"`
	Name        string `json:"name"`
	Value       int64  `json:"value,string"`
}

type OnlineIPs struct {
	ExecutionID string           `json:"execution_id"`
	Name        string           `json:"name"`
	IPs         map[string]int64 `json:"ips"`
}

func (t Target) UserOnlineCount(ctx context.Context, email string) (OnlineCount, error) {
	if email == "" {
		return OnlineCount{}, ErrInvalidSelection
	}
	if err := t.alive(); err != nil {
		return OnlineCount{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	r, err := t.Service.GetStatsOnline(ctx, &command.GetStatsRequest{Name: "user>>>" + email + ">>>online"})
	if err != nil {
		return OnlineCount{}, err
	}
	if err := t.alive(); err != nil {
		return OnlineCount{}, err
	}
	return OnlineCount{ExecutionID: t.ExecutionID, Name: email, Value: r.GetStat().GetValue()}, nil
}

func (t Target) UserOnlineIPs(ctx context.Context, email string) (OnlineIPs, error) {
	if email == "" {
		return OnlineIPs{}, ErrInvalidSelection
	}
	if err := t.alive(); err != nil {
		return OnlineIPs{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	r, err := t.Service.GetStatsOnlineIpList(ctx,
		&command.GetStatsRequest{Name: "user>>>" + email + ">>>online"}, grpc.MaxCallRecvMsgSize(MaxNativeReply))
	if err != nil {
		return OnlineIPs{}, err
	}
	if err := t.alive(); err != nil {
		return OnlineIPs{}, err
	}
	ips := r.GetIps()
	if ips == nil {
		ips = map[string]int64{}
	}
	return OnlineIPs{ExecutionID: t.ExecutionID, Name: email, IPs: ips}, nil
}
