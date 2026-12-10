package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/PapilioVPN/xray-node/internal/stats"
)

func trafficStats(client *stats.Client, reset bool) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		selection, err := trafficSelection(req.URL.RawQuery)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_traffic_selection")
			return
		}
		if client == nil {
			writeError(w, http.StatusServiceUnavailable, "stats_not_configured")
			return
		}
		read := client.ReadTraffic
		if reset {
			read = client.ResetTraffic
		}
		sample, err := read(req.Context(), selection)
		switch {
		case errors.Is(err, stats.ErrInvalidTrafficSelection):
			writeError(w, http.StatusBadRequest, "invalid_traffic_selection")
		case errors.Is(err, stats.ErrResetUnconfirmed):
			writeError(w, http.StatusBadGateway, "outcome_unconfirmed")
		case errors.Is(err, stats.ErrNotRunning):
			writeError(w, http.StatusConflict, "instance_not_running")
		case errors.Is(err, stats.ErrExecutionChanged):
			writeError(w, http.StatusConflict, "execution_changed")
		case err != nil:
			writeError(w, http.StatusBadGateway, "native_stats_unavailable")
		default:
			counters := make([]trafficCounter, 0, len(sample.Counters))
			for _, c := range sample.Counters {
				counters = append(counters, trafficCounter(c))
			}
			_ = json.NewEncoder(w).Encode(trafficResponse{
				InstanceID: sample.InstanceID, ExecutionID: sample.ExecutionID, Counters: counters,
			})
		}
	}
}

func trafficSelection(raw string) (stats.Selection, error) {
	values, err := url.ParseQuery(raw)
	if err != nil || len(values["scope"]) != 1 {
		return stats.Selection{}, stats.ErrInvalidTrafficSelection
	}
	selection := stats.Selection{Scope: stats.Scope(values.Get("scope"))}
	for key, items := range values {
		switch {
		case key == "scope":
		case key == "name" && len(items) == 1 && items[0] != "":
			selection.Name = &items[0]
		default:
			return stats.Selection{}, stats.ErrInvalidTrafficSelection
		}
	}
	switch selection.Scope {
	case stats.User, stats.Inbound, stats.Outbound:
		return selection, nil
	default:
		return stats.Selection{}, stats.ErrInvalidTrafficSelection
	}
}

type trafficResponse struct {
	InstanceID  string           `json:"instance_id"`
	ExecutionID string           `json:"execution_id"`
	Counters    []trafficCounter `json:"counters"`
}

type trafficCounter struct {
	Name  string `json:"name"`
	Link  string `json:"link"`
	Type  string `json:"type"`
	Value int64  `json:"value,string"`
}
