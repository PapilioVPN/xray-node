package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/PapilioVPN/xray-node/internal/apierror"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"github.com/PapilioVPN/xray-node/internal/stats"
)

func registerStats(mux *http.ServeMux, manager *lifecycle.Manager) {
	handle := func(run func(context.Context, stats.Target, *http.Request) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			target, ok := manager.StatsTarget()
			if !ok {
				fail(w, http.StatusConflict, "not_running")
				return
			}
			result, err := run(r.Context(), target, r)
			if err != nil {
				if errors.Is(err, errInvalidQuery) {
					err = stats.ErrInvalidSelection
				}
				failure := apierror.Stats(err)
				fail(w, failure.HTTP, failure.Reason)
				return
			}
			reply(w, http.StatusOK, result)
		}
	}
	mux.HandleFunc("GET /v1/stats/runtime", handle(func(ctx context.Context, t stats.Target, _ *http.Request) (any, error) {
		return t.Runtime(ctx)
	}))
	traffic := func(reset bool) http.HandlerFunc {
		return handle(func(ctx context.Context, t stats.Target, r *http.Request) (any, error) {
			q, err := singleQuery(r, "scope", "name")
			if err != nil {
				return nil, err
			}
			sel := stats.Selection{Scope: stats.Scope(q.Get("scope"))}
			if values := q["name"]; len(values) == 1 {
				sel.Name = &values[0]
			}
			if reset {
				return t.ResetTraffic(ctx, sel)
			}
			return t.ReadTraffic(ctx, sel)
		})
	}
	mux.HandleFunc("GET /v1/stats/traffic", traffic(false))
	mux.HandleFunc("POST /v1/stats/traffic/reset", traffic(true))
	mux.HandleFunc("GET /v1/stats/online/count", handle(func(ctx context.Context, t stats.Target, r *http.Request) (any, error) {
		q, err := singleQuery(r, "email")
		if err != nil {
			return nil, err
		}
		return t.UserOnlineCount(ctx, q.Get("email"))
	}))
	mux.HandleFunc("GET /v1/stats/online/ips", handle(func(ctx context.Context, t stats.Target, r *http.Request) (any, error) {
		q, err := singleQuery(r, "email")
		if err != nil {
			return nil, err
		}
		return t.UserOnlineIPs(ctx, q.Get("email"))
	}))
	mux.HandleFunc("GET /v1/stats/latency", handle(func(ctx context.Context, t stats.Target, r *http.Request) (any, error) {
		q, err := singleQuery(r, "name")
		if err != nil {
			return nil, err
		}
		return t.OutboundLatency(ctx, q.Get("name"))
	}))
}
