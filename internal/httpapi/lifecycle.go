package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"github.com/PapilioVPN/xray-node/internal/stats"
)

func NewHandler(instance *lifecycle.Instance, backend *stats.Client) http.Handler {
	id := instance.ID()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/instances/{id}", handle(id, func(*http.Request) (lifecycle.Status, error) {
		return instance.Status(), nil
	}))
	mux.HandleFunc("POST /v1/instances/{id}/executions", handle(id, func(r *http.Request) (lifecycle.Status, error) {
		return instance.Start(r.Context())
	}))
	mux.HandleFunc("DELETE /v1/instances/{id}/executions/{execution}", handle(id, func(r *http.Request) (lifecycle.Status, error) {
		return instance.Stop(r.Context(), r.PathValue("execution"))
	}))
	mux.HandleFunc("GET /v1/instances/{id}/backend-stats", instanceRoute(id, backendStats(backend)))
	mux.HandleFunc("GET /v1/instances/{id}/traffic", instanceQueryRoute(id, trafficStats(backend, false)))
	mux.HandleFunc("POST /v1/instances/{id}/traffic/reset", instanceQueryRoute(id, trafficStats(backend, true)))
	return mux
}

func instanceRoute(instanceID string, next http.HandlerFunc) http.HandlerFunc {
	return instanceQueryRoute(instanceID, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			writeError(w, http.StatusBadRequest, "unexpected_request_data")
			return
		}
		next(w, r)
	})
}

func instanceQueryRoute(instanceID string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.PathValue("id") != instanceID {
			writeError(w, http.StatusNotFound, "instance_not_found")
			return
		}
		if r.ContentLength != 0 {
			writeError(w, http.StatusBadRequest, "unexpected_request_data")
			return
		}

		next(w, r)
	}
}

func handle(instanceID string, operation func(*http.Request) (lifecycle.Status, error)) http.HandlerFunc {
	return instanceRoute(instanceID, func(w http.ResponseWriter, r *http.Request) {
		status, err := operation(r)
		switch {
		case err == nil:
			_ = json.NewEncoder(w).Encode(statusResponse{
				InstanceID: status.InstanceID, EngineVersion: status.EngineVersion, State: string(status.State),
				ExecutionID: status.ExecutionID, PID: status.PID, StartedAt: status.StartedAt,
				FinishedAt: status.FinishedAt, ExitCode: status.ExitCode, ExitSignal: status.ExitSignal,
			})
		case errors.Is(err, lifecycle.ErrExecutionChanged):
			writeError(w, http.StatusConflict, "execution_changed")
		case errors.Is(err, lifecycle.ErrStopping):
			writeError(w, http.StatusConflict, "stopping")
		case errors.Is(err, lifecycle.ErrClosed):
			writeError(w, http.StatusServiceUnavailable, "closed")
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeError(w, http.StatusGatewayTimeout, "outcome_unconfirmed")
		default:
			writeError(w, http.StatusInternalServerError, "start_failed")
		}
	})
}

type statusResponse struct {
	InstanceID    string    `json:"instance_id"`
	EngineVersion string    `json:"engine_version"`
	State         string    `json:"state"`
	ExecutionID   string    `json:"execution_id,omitempty"`
	PID           int       `json:"pid,omitempty"`
	StartedAt     time.Time `json:"started_at,omitzero"`
	FinishedAt    time.Time `json:"finished_at,omitzero"`
	ExitCode      *int      `json:"exit_code,omitempty"`
	ExitSignal    string    `json:"exit_signal,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Code string `json:"code"`
	}{code})
}
