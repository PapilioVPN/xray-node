package xray

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

func (n *Instance) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/instances/{id}", n.serve(func(*http.Request) (Status, error) {
		return n.Status(), nil
	}))
	mux.HandleFunc("POST /v1/instances/{id}/executions", n.serve(func(r *http.Request) (Status, error) {
		return n.Start(r.Context())
	}))
	mux.HandleFunc("DELETE /v1/instances/{id}/executions/{execution}", n.serve(func(r *http.Request) (Status, error) {
		return n.Stop(r.Context(), r.PathValue("execution"))
	}))
	return mux
}

func (n *Instance) serve(operation func(*http.Request) (Status, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.PathValue("id") != n.cfg.ID {
			writeError(w, http.StatusNotFound, "instance_not_found")
			return
		}
		if r.ContentLength != 0 || r.URL.RawQuery != "" {
			writeError(w, http.StatusBadRequest, "unexpected_request_data")
			return
		}
		status, err := operation(r)
		switch {
		case err == nil:
			_ = json.NewEncoder(w).Encode(status)
		case errors.Is(err, ErrExecutionChanged):
			writeError(w, http.StatusConflict, "execution_changed")
		case errors.Is(err, ErrStopping):
			writeError(w, http.StatusConflict, "stopping")
		case errors.Is(err, ErrClosed):
			writeError(w, http.StatusServiceUnavailable, "closed")
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeError(w, http.StatusGatewayTimeout, "outcome_unconfirmed")
		default:
			writeError(w, http.StatusInternalServerError, "start_failed")
		}
	}
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Code string `json:"code"`
	}{code})
}
