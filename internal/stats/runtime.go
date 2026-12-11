package stats

import "context"

type Runtime struct {
	ExecutionID string `json:"execution_id"`
	Goroutines  uint32 `json:"num_goroutine"`
	GC          uint32 `json:"num_gc"`
	Alloc       uint64 `json:"alloc,string"`
	TotalAlloc  uint64 `json:"total_alloc,string"`
	Sys         uint64 `json:"sys,string"`
	Mallocs     uint64 `json:"mallocs,string"`
	Frees       uint64 `json:"frees,string"`
	LiveObjects uint64 `json:"live_objects,string"`
	PauseNS     uint64 `json:"pause_total_ns,string"`
	Uptime      uint32 `json:"uptime"`
}

func (t Target) Runtime(ctx context.Context) (Runtime, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	if err := t.alive(); err != nil {
		return Runtime{}, err
	}
	s, err := Probe(ctx, t.Service, false)
	if err != nil {
		return Runtime{}, err
	}
	if err := t.alive(); err != nil {
		return Runtime{}, err
	}
	return Runtime{
		ExecutionID: t.ExecutionID, Goroutines: s.GetNumGoroutine(), GC: s.GetNumGC(),
		Alloc: s.GetAlloc(), TotalAlloc: s.GetTotalAlloc(), Sys: s.GetSys(),
		Mallocs: s.GetMallocs(), Frees: s.GetFrees(), LiveObjects: s.GetLiveObjects(),
		PauseNS: s.GetPauseTotalNs(), Uptime: s.GetUptime(),
	}, nil
}
