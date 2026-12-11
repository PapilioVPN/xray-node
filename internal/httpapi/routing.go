package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/PapilioVPN/xray-node/internal/apierror"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"github.com/PapilioVPN/xray-node/internal/routing"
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
	if err != nil {
		if errors.Is(err, errInvalidQuery) {
			err = routing.ErrTagRequired
		}
		failure := apierror.Routing(err)
		fail(w, failure.HTTP, failure.Reason)
		return
	}
	if result == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	reply(w, http.StatusOK, result)
}
