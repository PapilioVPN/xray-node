package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PapilioVPN/xray-node/internal/lifecycle"
)

func TestStatusResponse(t *testing.T) {
	finishedAt := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	exitCode := 0
	tests := []struct {
		name   string
		status lifecycle.Status
		want   map[string]any
	}{
		{
			name:   "stopped before a start",
			status: lifecycle.Status{InstanceID: "test", EngineVersion: "26.11.9", State: lifecycle.Stopped},
			want:   map[string]any{"instance_id": "test", "engine_version": "26.11.9", "state": "stopped"},
		},
		{
			name: "finished with an explicit zero exit code",
			status: lifecycle.Status{InstanceID: "test", EngineVersion: "26.11.9", State: lifecycle.Exited,
				ExecutionID: "execution", FinishedAt: finishedAt, ExitCode: &exitCode},
			want: map[string]any{"instance_id": "test", "engine_version": "26.11.9", "state": "exited",
				"execution_id": "execution", "finished_at": "2026-12-10T12:00:00Z", "exit_code": float64(0)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := handle("test", func(*http.Request) (lifecycle.Status, error) { return tt.status, nil })
			req := httptest.NewRequest(http.MethodGet, "/v1/instances/test", nil)
			req.SetPathValue("id", "test")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status %d, headers %v", rec.Code, rec.Header())
			}
			var got map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("fields: got %v, want %v", got, tt.want)
			}
			for key, value := range tt.want {
				if got[key] != value {
					t.Errorf("%s: got %v, want %v", key, got[key], value)
				}
			}
		})
	}
}

func TestLifecycleFailures(t *testing.T) {
	tests := []struct {
		name, id, query, body, code string
		err                         error
		status                      int
		wantCall                    bool
	}{
		{name: "unknown instance", id: "other", code: "instance_not_found", status: 404},
		{name: "request body", id: "test", body: "{}", code: "unexpected_request_data", status: 400},
		{name: "request query", id: "test", query: "?unexpected=1", code: "unexpected_request_data", status: 400},
		{name: "stale execution", id: "test", err: lifecycle.ErrExecutionChanged, code: "execution_changed", status: 409, wantCall: true},
		{name: "unconfirmed outcome", id: "test", err: context.DeadlineExceeded, code: "outcome_unconfirmed", status: 504, wantCall: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			handler := handle("test", func(*http.Request) (lifecycle.Status, error) {
				called = true
				return lifecycle.Status{}, tt.err
			})
			req := httptest.NewRequest(http.MethodPost, "/v1/instances/"+tt.id+"/executions"+tt.query, strings.NewReader(tt.body))
			req.SetPathValue("id", tt.id)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			var body struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if rec.Code != tt.status || body.Code != tt.code || called != tt.wantCall {
				t.Fatalf("status %d, error %q, called %t", rec.Code, body.Code, called)
			}
		})
	}
}
