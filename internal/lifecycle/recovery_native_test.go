package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/PapilioVPN/xray-node/internal/accounts"
	"github.com/PapilioVPN/xray-node/internal/execution"
	handler "github.com/xtls/xray-core/app/proxyman/command"
	"github.com/xtls/xray-core/proxy/vless"
)

func TestNativeCrashRecoversAndStopEndsOwnership(t *testing.T) {
	binary := os.Getenv("XRAY_TEST_BINARY")
	if binary == "" {
		t.Skip("set XRAY_TEST_BINARY to the absolute path to the pinned Xray")
	}
	work, err := os.MkdirTemp("", "xnode-recover-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(work) })
	ctx, cancel := context.WithTimeout(t.Context(), 11*time.Second)
	defer cancel()
	m, err := New(ctx, Settings{Binary: binary, WorkDir: work, RunDir: work, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := m.Close(); err != nil {
			t.Error(err)
		}
	})

	path := filepath.Join(work, "inbound.sock")
	payload, err := json.Marshal(map[string]any{"inbounds": []map[string]any{{
		"tag": "service", "listen": path, "protocol": "vless",
		"settings": map[string]string{"decryption": "none"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	const email = "recovered@example.test"
	const newID = "2c18bef1-8774-4eb6-a10c-e776a436e202"
	first, err := m.Start(StartRequest{Config: string(payload), Users: []accounts.User{{
		Email: email, Inbounds: []string{"service"},
		Proxies: accounts.Proxies{VLESS: &accounts.VLESS{ID: "48db2773-f77c-4da9-be96-c9cd3a46cc10"}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if same, err := m.SyncUser(ctx, accounts.User{
		Email: email, Inbounds: []string{"service"},
		Proxies: accounts.Proxies{VLESS: &accounts.VLESS{ID: newID}},
	}); err != nil || same.ExecutionID != first.ExecutionID {
		t.Fatalf("update before crash: %+v %v", same, err)
	}
	logs, err := m.Logs()
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(m.snapshot().PID(), syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		info := m.Info()
		if info.Started && info.ExecutionID != first.ExecutionID {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("no native replacement: %+v", info)
		case <-ticker.C:
		}
	}
	crashed := false
	for {
		record, err := logs.Next(ctx)
		if err != nil {
			t.Fatalf("log stream broke across automatic recovery: %v", err)
		}
		if strings.Contains(record.Detail, "process exited unexpectedly") {
			crashed = true
		}
		if crashed && strings.Contains(record.Detail, "Xray") && strings.Contains(record.Detail, "started") {
			break
		}
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		t.Fatal("configured inbound did not recover:", err)
	}
	conn.Close()
	result, err := handler.NewHandlerServiceClient(m.snapshot().Connection()).GetInboundUsers(ctx, &handler.GetInboundUserRequest{Tag: "service"})
	if err != nil || len(result.GetUsers()) != 1 || result.Users[0].GetEmail() != email {
		t.Fatalf("account not restored: %v", err)
	}
	native, err := result.Users[0].GetAccount().GetInstance()
	if a, ok := native.(*vless.Account); err != nil || !ok || a.GetId() != newID {
		t.Fatalf("live account update was not restored: %v", err)
	}
	if err := m.Stop(); err != nil {
		t.Fatal(err)
	}
	if m.Info().Started {
		t.Fatal("still started after Stop")
	}
	for {
		if _, err := logs.Next(ctx); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal("log stream did not end after explicit Stop:", err)
		}
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("owned inbound socket survived Stop: %v", err)
	}
}

func TestNativeHungProcessRecovery(t *testing.T) {
	binary := os.Getenv("XRAY_TEST_BINARY")
	if binary == "" || testing.Short() {
		t.Skip("requires the pinned Xray executable and the full test suite")
	}
	work, err := os.MkdirTemp("", "xnode-hung-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(work) })
	ctx, cancel := context.WithTimeout(t.Context(), 55*time.Second)
	defer cancel()
	m, err := New(ctx, Settings{Binary: binary, WorkDir: work, RunDir: work, Version: "test"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	first, err := m.Start(StartRequest{Config: "{}"})
	if err != nil {
		t.Fatal(err)
	}
	p := m.snapshot()
	if err := syscall.Kill(p.PID(), syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	// The health supervisor should not restart a process for one slow probe.
	timer := time.NewTimer(probeEvery + execution.ProbeLimit + 250*time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := syscall.Kill(p.PID(), syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	if !healthy(ctx, p) || m.Info().ExecutionID != first.ExecutionID {
		t.Fatal("a temporary stall replaced the execution")
	}
	// Leave exactly one child unresponsive for the consecutive-probe policy.
	if err := syscall.Kill(p.PID(), syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		info := m.Info()
		if info.Started && info.ExecutionID != first.ExecutionID {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("no replacement after consecutive native probe failures: %+v", info)
		case <-ticker.C:
		}
	}
	if !p.Exited() {
		t.Fatal("recovered process while the owned stalled child still existed")
	}
}
