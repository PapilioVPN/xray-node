package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/PapilioVPN/xray-node/internal/config"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
)

const maxStartBytes = 64 << 20

func Handler(manager *lifecycle.Manager) http.Handler {
	mux := http.NewServeMux()
	registerStats(mux, manager)
	mux.HandleFunc("POST /v1/start", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxStartBytes)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		var req lifecycle.StartRequest
		if err := dec.Decode(&req); err != nil {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
			fail(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if r.Context().Err() != nil {
			return
		}
		info, err := manager.Start(req)
		switch {
		case errors.Is(err, config.ErrInvalid):
			fail(w, http.StatusBadRequest, "invalid_config")
		case errors.Is(err, lifecycle.ErrClosed):
			fail(w, http.StatusServiceUnavailable, "closed")
		case err != nil:
			fail(w, http.StatusBadGateway, "start_failed")
		default:
			reply(w, http.StatusOK, info)
		}
	})
	mux.HandleFunc("GET /v1/info", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, manager.Info())
	})
	mux.HandleFunc("POST /v1/stop", func(w http.ResponseWriter, _ *http.Request) {
		if err := manager.Stop(); err != nil {
			fail(w, http.StatusBadGateway, "stop_failed")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v1/logs", streamLogs(manager))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		manager.Touch()
		defer manager.Touch()
		mux.ServeHTTP(w, r)
	})
}

type errorReply struct {
	Code string `json:"code"`
}

func fail(w http.ResponseWriter, status int, code string) {
	reply(w, status, errorReply{Code: code})
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
