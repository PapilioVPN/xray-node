package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/PapilioVPN/xray-node/internal/compiler"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"github.com/PapilioVPN/xray-node/internal/routing"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func registerRouting(mux *http.ServeMux, manager *lifecycle.Manager) {
	handleRead := func(run func(routing.Target, http.ResponseWriter, *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			target, ok := manager.RoutingTarget()
			if !ok {
				replyRouting(w, nil, lifecycle.ErrNotRunning)
				return
			}
			run(target, w, r)
		}
	}
	mux.HandleFunc("GET /v1/routing/rules", handleRead(func(target routing.Target, w http.ResponseWriter, r *http.Request) {
		list, err := target.List(r.Context())
		replyRouting(w, list, err)
	}))
	mux.HandleFunc("GET /v1/routing/balancer", handleRead(func(target routing.Target, w http.ResponseWriter, r *http.Request) {
		q, err := singleQuery(r, "tag")
		if err != nil {
			replyRouting(w, nil, err)
			return
		}
		out, err := target.Balancer(r.Context(), q.Get("tag"))
		replyRouting(w, out, err)
	}))
	mux.HandleFunc("POST /v1/routing/test", handleRead(func(target routing.Target, w http.ResponseWriter, r *http.Request) {
		var input routing.TestRequest
		if decodeCommand(w, r, &input) {
			out, err := target.Test(r.Context(), input)
			replyRouting(w, out, err)
		}
	}))
	mux.HandleFunc("POST /v1/routing/rules", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Rule        json.RawMessage `json:"rule"`
			ShouldReset bool            `json:"should_reset"`
		}
		if decodeCommand(w, r, &input) {
			replyRouting(w, nil, manager.AddRoutingRule(r.Context(), input.Rule, input.ShouldReset))
		}
	})
	mux.HandleFunc("DELETE /v1/routing/rules", func(w http.ResponseWriter, r *http.Request) {
		q, err := singleQuery(r, "tag")
		if err == nil {
			err = manager.RemoveRoutingRule(r.Context(), q.Get("tag"))
		}
		replyRouting(w, nil, err)
	})
	mux.HandleFunc("PUT /v1/routing/balancer", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			BalancerTag string `json:"balancer_tag"`
			Target      string `json:"target"`
		}
		if decodeCommand(w, r, &input) {
			replyRouting(w, nil, manager.OverrideBalancerTarget(r.Context(), input.BalancerTag, input.Target))
		}
	})
}

func replyRouting(w http.ResponseWriter, result any, err error) {
	switch {
	case err == nil && result == nil:
		w.WriteHeader(http.StatusNoContent)
	case err == nil:
		reply(w, http.StatusOK, result)
	case errors.Is(err, errInvalidQuery), errors.Is(err, routing.ErrTagRequired):
		fail(w, http.StatusBadRequest, "invalid_selection")
	case errors.Is(err, compiler.ErrInvalidRule), status.Code(err) == codes.InvalidArgument:
		fail(w, http.StatusBadRequest, "invalid_rule")
	case errors.Is(err, routing.ErrNoMatch):
		fail(w, http.StatusNotFound, "no_route")
	case errors.Is(err, routing.ErrUnknownBalancer):
		fail(w, http.StatusNotFound, "balancer_not_found")
	case errors.Is(err, routing.ErrDuplicateRule):
		fail(w, http.StatusConflict, "duplicate_rule")
	case errors.Is(err, routing.ErrExecutionChanged):
		fail(w, http.StatusConflict, "execution_changed")
	case errors.Is(err, lifecycle.ErrNativeBinaryChanged):
		fail(w, http.StatusConflict, "native_binary_changed")
	case errors.Is(err, lifecycle.ErrNotRunning):
		fail(w, http.StatusConflict, "not_running")
	case errors.Is(err, lifecycle.ErrClosed):
		fail(w, http.StatusServiceUnavailable, "closed")
	case errors.Is(err, routing.ErrUnconfirmed):
		fail(w, http.StatusBadGateway, "outcome_unconfirmed")
	case status.Code(err) == codes.DeadlineExceeded, errors.Is(err, context.DeadlineExceeded):
		fail(w, http.StatusGatewayTimeout, "routing_timed_out")
	default:
		fail(w, http.StatusBadGateway, "routing_failed")
	}
}
