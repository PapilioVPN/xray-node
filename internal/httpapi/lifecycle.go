package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/PapilioVPN/xray-node/internal/apierror"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
)

func Handler(manager *lifecycle.Manager) http.Handler {
	mux := http.NewServeMux()
	registerStats(mux, manager)
	registerUsers(mux, manager)
	registerRouting(mux, manager)
	registerInventory(mux, manager)
	mux.HandleFunc("POST /v1/start", func(w http.ResponseWriter, r *http.Request) {
		var req lifecycle.StartRequest
		if !decodeCommand(w, r, &req) || r.Context().Err() != nil {
			return
		}
		info, err := manager.Start(req)
		if err != nil {
			failure := apierror.Start(err)
			fail(w, failure.HTTP, failure.Reason)
			return
		}
		reply(w, http.StatusOK, info)
	})
	mux.HandleFunc("POST /v1/config/validate", func(w http.ResponseWriter, r *http.Request) {
		var req lifecycle.StartRequest
		if !decodeCommand(w, r, &req) || r.Context().Err() != nil {
			return
		}
		if err := manager.ValidateConfig(r.Context(), req); err != nil {
			failure := apierror.Validation(err)
			fail(w, failure.HTTP, failure.Reason)
			return
		}
		w.WriteHeader(http.StatusNoContent)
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
