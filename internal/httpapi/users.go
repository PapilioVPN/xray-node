package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/PapilioVPN/xray-node/internal/accounts"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
)

const maxCommandBytes = 64 << 20

func registerUsers(mux *http.ServeMux, manager *lifecycle.Manager) {
	mux.HandleFunc("PUT /v1/user", func(w http.ResponseWriter, r *http.Request) {
		var user accounts.User
		if !decodeCommand(w, r, &user) || r.Context().Err() != nil {
			return
		}
		info, err := manager.SyncUser(r.Context(), user)
		replyUserSync(w, info, err)
	})
	mux.HandleFunc("PUT /v1/users", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Users []accounts.User `json:"users"`
		}
		if !decodeCommand(w, r, &input) || r.Context().Err() != nil {
			return
		}
		info, err := manager.SyncUsers(r.Context(), input.Users)
		replyUserSync(w, info, err)
	})
	mux.HandleFunc("PUT /v1/users/chunks", func(w http.ResponseWriter, r *http.Request) {
		dec := commandDecoder(w, r)
		users, err := readUserChunks(dec)
		if err != nil {
			fail(w, http.StatusBadRequest, "invalid_chunks")
			return
		}
		if r.Context().Err() != nil {
			return
		}
		info, err := manager.SyncUserBatch(r.Context(), users)
		replyUserSync(w, info, err)
	})
}

func replyUserSync(w http.ResponseWriter, info lifecycle.Info, err error) {
	switch {
	case err == nil:
		reply(w, http.StatusOK, info)
	case errors.Is(err, lifecycle.ErrSnapshotRequired):
		fail(w, http.StatusBadRequest, "snapshot_required")
	case errors.Is(err, lifecycle.ErrUserEmail), errors.Is(err, lifecycle.ErrUsersRequired):
		fail(w, http.StatusBadRequest, "invalid_user")
	case errors.Is(err, lifecycle.ErrNotRunning):
		fail(w, http.StatusConflict, "not_running")
	case errors.Is(err, lifecycle.ErrClosed):
		fail(w, http.StatusServiceUnavailable, "closed")
	case errors.Is(err, lifecycle.ErrRollbackFailed):
		fail(w, http.StatusBadGateway, "rollback_failed")
	case errors.Is(err, lifecycle.ErrSnapshotFailed):
		fail(w, http.StatusBadGateway, "snapshot_failed")
	default:
		fail(w, http.StatusBadGateway, "sync_failed")
	}
}

func commandDecoder(w http.ResponseWriter, r *http.Request) *json.Decoder {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCommandBytes))
	dec.DisallowUnknownFields()
	return dec
}

func decodeCommand(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := commandDecoder(w, r)
	if err := dec.Decode(dst); err != nil {
		fail(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		fail(w, http.StatusBadRequest, "invalid_request")
		return false
	}
	return true
}
