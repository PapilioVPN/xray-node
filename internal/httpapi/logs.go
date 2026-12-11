package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"github.com/PapilioVPN/xray-node/internal/logstream"
)

func streamLogs(manager *lifecycle.Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		logs, err := manager.Logs()
		if err != nil {
			fail(w, http.StatusConflict, "not_running")
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		rc := http.NewResponseController(w)
		if flush(rc) != nil {
			return
		}
		enc := json.NewEncoder(w)
		for {
			item, err := logs.Next(r.Context())
			if errors.Is(err, logstream.ErrLag) {
				if rc.SetWriteDeadline(time.Now().Add(10*time.Second)) == nil {
					_ = enc.Encode(errorReply{Code: "log_lag"})
					_ = flush(rc)
				}
				return
			}
			if errors.Is(err, io.EOF) {
				if rc.SetWriteDeadline(time.Now().Add(10*time.Second)) == nil {
					_ = enc.Encode(struct {
						End bool `json:"end"`
					}{End: true})
					_ = flush(rc)
				}
				return
			}
			if err != nil {
				return
			}
			if rc.SetWriteDeadline(time.Now().Add(10*time.Second)) != nil ||
				enc.Encode(item) != nil || flush(rc) != nil {
				return
			}
		}
	}
}

func flush(rc *http.ResponseController) error {
	if err := rc.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	if err := rc.Flush(); err != nil {
		return err
	}
	return rc.SetWriteDeadline(time.Time{})
}
