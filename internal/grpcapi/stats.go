package grpcapi

import (
	"context"

	"github.com/PapilioVPN/xray-node/internal/apierror"
	"github.com/PapilioVPN/xray-node/internal/grpcapi/nodev1"
	"github.com/PapilioVPN/xray-node/internal/stats"
)

func (s *service) statsTarget() (stats.Target, error) {
	target, ok := s.manager.StatsTarget()
	if !ok {
		return stats.Target{}, notRunning()
	}
	return target, nil
}

func (s *service) Runtime(ctx context.Context, _ *nodev1.Empty) (*nodev1.RuntimeStats, error) {
	target, err := s.statsTarget()
	if err != nil {
		return nil, err
	}
	out, err := target.Runtime(ctx)
	if err != nil {
		return nil, failure(apierror.Stats(err))
	}
	return &nodev1.RuntimeStats{ExecutionId: out.ExecutionID, Goroutines: out.Goroutines, Gc: out.GC,
		Alloc: out.Alloc, TotalAlloc: out.TotalAlloc, Sys: out.Sys, Mallocs: out.Mallocs, Frees: out.Frees,
		LiveObjects: out.LiveObjects, PauseNs: out.PauseNS, Uptime: out.Uptime}, nil
}

func (s *service) ReadTraffic(ctx context.Context, req *nodev1.TrafficSelection) (*nodev1.TrafficStats, error) {
	return s.traffic(ctx, req, false)
}

func (s *service) ResetTraffic(ctx context.Context, req *nodev1.TrafficSelection) (*nodev1.TrafficStats, error) {
	return s.traffic(ctx, req, true)
}

func (s *service) traffic(ctx context.Context, req *nodev1.TrafficSelection, reset bool) (*nodev1.TrafficStats, error) {
	target, err := s.statsTarget()
	if err != nil {
		return nil, err
	}
	sel := stats.Selection{Scope: stats.Scope(req.GetScope()), Name: req.Name}
	var out stats.Traffic
	if reset {
		out, err = target.ResetTraffic(ctx, sel)
	} else {
		out, err = target.ReadTraffic(ctx, sel)
	}
	if err != nil {
		return nil, failure(apierror.Stats(err))
	}
	counters := make([]*nodev1.Counter, len(out.Stats))
	for i, v := range out.Stats {
		counters[i] = &nodev1.Counter{Name: v.Name, Link: v.Link, Type: v.Type, Value: v.Value}
	}
	return &nodev1.TrafficStats{ExecutionId: out.ExecutionID, Stats: counters}, nil
}

func (s *service) OnlineCount(ctx context.Context, req *nodev1.Email) (*nodev1.OnlineCountResult, error) {
	target, err := s.statsTarget()
	if err != nil {
		return nil, err
	}
	out, err := target.UserOnlineCount(ctx, req.GetEmail())
	if err != nil {
		return nil, failure(apierror.Stats(err))
	}
	return &nodev1.OnlineCountResult{ExecutionId: out.ExecutionID, Name: out.Name, Value: out.Value}, nil
}

func (s *service) OnlineIPs(ctx context.Context, req *nodev1.Email) (*nodev1.OnlineIPsResult, error) {
	target, err := s.statsTarget()
	if err != nil {
		return nil, err
	}
	out, err := target.UserOnlineIPs(ctx, req.GetEmail())
	if err != nil {
		return nil, failure(apierror.Stats(err))
	}
	return &nodev1.OnlineIPsResult{ExecutionId: out.ExecutionID, Name: out.Name, Ips: out.IPs}, nil
}

func (s *service) Latency(ctx context.Context, req *nodev1.Tag) (*nodev1.OutboundLatency, error) {
	target, err := s.statsTarget()
	if err != nil {
		return nil, err
	}
	out, err := target.OutboundLatency(ctx, req.GetTag())
	if err != nil {
		return nil, failure(apierror.Stats(err))
	}
	latencies := make([]*nodev1.LatencyEntry, len(out.Latencies))
	for i, v := range out.Latencies {
		latencies[i] = &nodev1.LatencyEntry{Name: v.Name, Alive: v.Alive, Delay: v.Delay, Link: v.Link,
			LastSeenTime: v.LastSeenTime, LastTryTime: v.LastTryTime, Source: v.Source}
	}
	return &nodev1.OutboundLatency{ExecutionId: out.ExecutionID, Latencies: latencies}, nil
}
