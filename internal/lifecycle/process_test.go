package lifecycle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testInstance(t *testing.T, run string) *Instance {
	t.Helper()
	dir := t.TempDir()
	binary := filepath.Join(dir, "test-xray")
	config := filepath.Join(dir, "config.json")
	script := "#!/bin/sh\nif [ \"$1\" = version ]; then printf 'Xray 26.11.9 (test)\\n'; exit; fi\n" + run + "\n"
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	instance, err := New(t.Context(), Config{ID: "test", Binary: binary, ConfigFile: config, EngineVersion: "26.11.9", StopGrace: 25 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := instance.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	return instance
}

func TestLifecycle(t *testing.T) {
	n := testInstance(t, "exec /bin/sleep 120")
	if current := n.Status(); current.State != Stopped || current.ExecutionID != "" {
		t.Fatalf("initial status: %+v", current)
	}
	ctx, cancel := context.WithCancel(t.Context())
	start, err := n.Start(ctx)
	cancel()
	if err != nil || start.State != Running || start.ExecutionID == "" || start.PID <= 0 {
		t.Fatalf("start: %+v, %v", start, err)
	}
	repeated, err := n.Start(t.Context())
	if err != nil || repeated.ExecutionID != start.ExecutionID || repeated.PID != start.PID {
		t.Fatalf("repeat start: %+v, %v", repeated, err)
	}
	if _, err := n.Stop(t.Context(), "some-other-execution"); !errors.Is(err, ErrExecutionChanged) {
		t.Fatalf("stale stop error: %v", err)
	}
	stop, err := n.Stop(t.Context(), start.ExecutionID)
	if err != nil || stop.State != Stopped || stop.FinishedAt.IsZero() {
		t.Fatalf("stop: %+v, %v", stop, err)
	}
	restarted, err := n.Start(t.Context())
	if err != nil || restarted.ExecutionID == start.ExecutionID {
		t.Fatalf("restart: %+v, %v", restarted, err)
	}
	if _, err := n.Stop(t.Context(), start.ExecutionID); !errors.Is(err, ErrExecutionChanged) {
		t.Fatalf("delayed stop error: %v", err)
	}
}

func TestUnexpectedExit(t *testing.T) {
	n := testInstance(t, "exit 23")
	if _, err := n.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	wait := time.NewTimer(time.Second)
	defer wait.Stop()
	poll := time.NewTicker(time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case <-wait.C:
			t.Fatal("child was not reaped")
		case <-poll.C:
			status := n.Status()
			if status.State == Exited {
				if status.ExitCode == nil || *status.ExitCode != 23 {
					t.Fatalf("exit: %+v", status)
				}
				return
			}
		}
	}
}

func TestStopJoinsForcedExit(t *testing.T) {
	n := testInstance(t, "trap '' TERM; printf ready > ready; exec /bin/sleep 120")
	start, err := n.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	timer := time.NewTicker(time.Millisecond)
	defer timer.Stop()
	for {
		if _, err := os.Stat(filepath.Join(filepath.Dir(n.cfg.ConfigFile), "ready")); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("child did not install its signal handler")
		case <-timer.C:
		}
	}
	stopped, err := n.Stop(ctx, start.ExecutionID)
	if err != nil || stopped.State != Stopped || stopped.ExitSignal != "killed" {
		t.Fatalf("forced stop: %+v, %v", stopped, err)
	}
}

func TestCanceledStartHasNoEffect(t *testing.T) {
	n := testInstance(t, "exec /bin/sleep 120")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := n.Start(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("start error: %v", err)
	}
	if status := n.Status(); status.State != Stopped || status.ExecutionID != "" {
		t.Fatalf("start on canceled request: %+v", status)
	}
}
