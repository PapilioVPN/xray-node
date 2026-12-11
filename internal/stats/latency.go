package stats

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/xtls/xray-core/app/observatory"
	"github.com/xtls/xray-core/app/observatory/command"
	"google.golang.org/grpc"
)

var ErrLatencyUnavailable = errors.New("Xray has no outbound observations")

type Latency struct {
	Name         string `json:"name"`
	Alive        bool   `json:"alive"`
	Delay        int64  `json:"delay,string"`
	Link         string `json:"link"`
	LastSeenTime int64  `json:"last_seen_time"`
	LastTryTime  int64  `json:"last_try_time"`
	Source       string `json:"source"`
}

type Latencies struct {
	ExecutionID string    `json:"execution_id"`
	Latencies   []Latency `json:"latencies"`
}

// OutboundLatency reads the same native observation used by Xray's metrics
// handler, without collecting unrelated runtime and traffic metrics.
func (t Target) OutboundLatency(ctx context.Context, name string) (Latencies, error) {
	if t.Observatory == nil {
		return Latencies{}, ErrLatencyUnavailable
	}
	if err := t.alive(); err != nil {
		return Latencies{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	r, err := t.Observatory.GetOutboundStatus(ctx, &command.GetOutboundStatusRequest{}, grpc.MaxCallRecvMsgSize(MaxNativeReply))
	if err != nil {
		return Latencies{}, err
	}
	if err := t.alive(); err != nil {
		return Latencies{}, err
	}
	out, err := projectLatency(r.GetStatus().GetStatus(), name, t.ExcludedLatencyTags)
	return Latencies{ExecutionID: t.ExecutionID, Latencies: out}, err
}

func projectLatency(input []*observatory.OutboundStatus, name string, excluded map[string]bool) ([]Latency, error) {
	if len(input) == 0 {
		return nil, ErrLatencyUnavailable
	}
	byTag := make(map[string]*observatory.OutboundStatus)
	for _, status := range input {
		if tag := status.GetOutboundTag(); (name == "" || tag == name) && !excluded[tag] {
			byTag[tag] = status
		}
	}
	out := make([]Latency, 0, len(byTag))
	for tag, status := range byTag {
		out = append(out, Latency{
			Name: tag, Link: tag, Alive: status.GetAlive(), Delay: status.GetDelay(),
			LastSeenTime: status.GetLastSeenTime(), LastTryTime: status.GetLastTryTime(),
			Source: "xray-observatory",
		})
	}
	slices.SortFunc(out, func(a, b Latency) int { return cmp.Compare(a.Name, b.Name) })
	return out, nil
}
