package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/PapilioVPN/xray-node/internal/stats"
)

func backendStats(client *stats.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if client == nil {
			writeError(w, http.StatusServiceUnavailable, "stats_not_configured")
			return
		}
		value, err := client.Read(req.Context())
		switch {
		case errors.Is(err, stats.ErrNotRunning):
			writeError(w, http.StatusConflict, "instance_not_running")
		case errors.Is(err, stats.ErrExecutionChanged):
			writeError(w, http.StatusConflict, "execution_changed")
		case err != nil:
			writeError(w, http.StatusBadGateway, "native_stats_unavailable")
		default:
			_ = json.NewEncoder(w).Encode(backendResponse{
				InstanceID: value.InstanceID, ExecutionID: value.ExecutionID,
				Goroutines: value.Goroutines, GCCycles: value.GCCycles, AllocBytes: value.AllocBytes,
				TotalAlloc: value.TotalAlloc, SysBytes: value.SysBytes, Mallocs: value.Mallocs, Frees: value.Frees,
				LiveObjects: value.LiveObjects, PauseTotalNS: value.PauseTotalNS, UptimeSeconds: value.UptimeSeconds,
			})
		}
	}
}

// 64-bit counters use decimal strings to preserve exact JSON values.
type backendResponse struct {
	InstanceID    string `json:"instance_id"`
	ExecutionID   string `json:"execution_id"`
	Goroutines    uint32 `json:"goroutines"`
	GCCycles      uint32 `json:"gc_cycles"`
	AllocBytes    uint64 `json:"alloc_bytes,string"`
	TotalAlloc    uint64 `json:"total_alloc_bytes,string"`
	SysBytes      uint64 `json:"sys_bytes,string"`
	Mallocs       uint64 `json:"mallocs,string"`
	Frees         uint64 `json:"frees,string"`
	LiveObjects   uint64 `json:"live_objects,string"`
	PauseTotalNS  uint64 `json:"pause_total_ns,string"`
	UptimeSeconds uint32 `json:"uptime_seconds"`
}
