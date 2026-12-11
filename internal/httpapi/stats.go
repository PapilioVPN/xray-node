package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"github.com/PapilioVPN/xray-node/internal/stats"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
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
			switch {
			case err == nil:
				reply(w, http.StatusOK, result)
			case errors.Is(err, stats.ErrInvalidSelection):
				fail(w, http.StatusBadRequest, "invalid_selection")
			case errors.Is(err, stats.ErrResetUnconfirmed):
				fail(w, http.StatusBadGateway, "outcome_unconfirmed")
			case errors.Is(err, stats.ErrLatencyUnavailable):
				fail(w, http.StatusBadGateway, "latency_unavailable")
			case errors.Is(err, stats.ErrExecutionChanged):
				fail(w, http.StatusConflict, "execution_changed")
			case status.Code(err) == codes.NotFound:
				fail(w, http.StatusNotFound, "stat_not_found")
			case status.Code(err) == codes.DeadlineExceeded:
				fail(w, http.StatusGatewayTimeout, "stats_timed_out")
			default:
				fail(w, http.StatusBadGateway, "stats_unavailable")
			}
		}
	}
	mux.HandleFunc("GET /v1/stats/runtime", handle(func(ctx context.Context, t stats.Target, _ *http.Request) (any, error) {
		return t.Runtime(ctx)
	}))
	traffic := func(reset bool) http.HandlerFunc {
		return handle(func(ctx context.Context, t stats.Target, r *http.Request) (any, error) {
			q, err := statsQuery(r, "scope", "name")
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
		q, err := statsQuery(r, "email")
		if err != nil {
			return nil, err
		}
		return t.UserOnlineCount(ctx, q.Get("email"))
	}))
	mux.HandleFunc("GET /v1/stats/online/ips", handle(func(ctx context.Context, t stats.Target, r *http.Request) (any, error) {
		q, err := statsQuery(r, "email")
		if err != nil {
			return nil, err
		}
		return t.UserOnlineIPs(ctx, q.Get("email"))
	}))
	mux.HandleFunc("GET /v1/stats/latency", handle(func(ctx context.Context, t stats.Target, r *http.Request) (any, error) {
		q, err := statsQuery(r, "name")
		if err != nil {
			return nil, err
		}
		return t.OutboundLatency(ctx, q.Get("name"))
	}))
}

func statsQuery(r *http.Request, allowed ...string) (url.Values, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, stats.ErrInvalidSelection
	}
	for name, values := range q {
		if len(values) != 1 {
			return nil, stats.ErrInvalidSelection
		}
		known := false
		for _, field := range allowed {
			if name == field {
				known = true
				break
			}
		}
		if !known {
			return nil, stats.ErrInvalidSelection
		}
	}
	return q, nil
}
