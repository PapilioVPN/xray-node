package httpapi

import (
	"net/http"

	"github.com/PapilioVPN/xray-node/internal/apierror"
	"github.com/PapilioVPN/xray-node/internal/inventory"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
)

func registerInventory(mux *http.ServeMux, manager *lifecycle.Manager) {
	handle := func(run func(inventory.Target, *http.Request) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			target, ok := manager.InventoryTarget()
			if !ok {
				fail(w, http.StatusConflict, "not_running")
				return
			}
			value, err := run(target, r)
			if err != nil {
				failure := apierror.Inventory(err)
				fail(w, failure.HTTP, failure.Reason)
				return
			}
			reply(w, http.StatusOK, value)
		}
	}
	mux.HandleFunc("GET /v1/inbounds", handle(func(target inventory.Target, r *http.Request) (any, error) {
		return target.Inbounds(r.Context())
	}))
	mux.HandleFunc("GET /v1/outbounds", handle(func(target inventory.Target, r *http.Request) (any, error) {
		return target.Outbounds(r.Context())
	}))
	mux.HandleFunc("GET /v1/inbounds/users/count", handle(func(target inventory.Target, r *http.Request) (any, error) {
		q, err := singleQuery(r, "tag")
		if err != nil {
			return nil, inventory.ErrInvalidSelection
		}
		return target.CountInboundUsers(r.Context(), q.Get("tag"))
	}))
	mux.HandleFunc("GET /v1/inbounds/users/membership", handle(func(target inventory.Target, r *http.Request) (any, error) {
		q, err := singleQuery(r, "tag", "email")
		if err != nil {
			return nil, inventory.ErrInvalidSelection
		}
		return target.HasInboundUser(r.Context(), q.Get("tag"), q.Get("email"))
	}))
}
