package stats

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PapilioVPN/xray-node/internal/lifecycle"
)

func TestDialRejectsUnownedPeer(t *testing.T) {
	dir, err := os.MkdirTemp("", "xray-stats-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	binary := filepath.Join(dir, "test-xray")
	config := filepath.Join(dir, "config.json")
	contents := "#!/bin/sh\nif [ \"$1\" = version ]; then printf 'Xray 26.11.9\\n'; exit; fi\nexec /bin/sleep 120\n"
	if err := os.WriteFile(binary, []byte(contents), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	instance, err := lifecycle.New(t.Context(), lifecycle.Config{
		ID: "test", Binary: binary, ConfigFile: config, EngineVersion: "26.11.9", StopGrace: 25 * time.Millisecond,
	})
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
	if _, err := instance.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "native.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	conn, err := dialInstance(t.Context(), socket, instance)
	if conn != nil {
		_ = conn.Close()
		t.Fatal("connected to an unmanaged process")
	}
	if err == nil || !strings.Contains(err.Error(), "does not belong") {
		t.Fatalf("unexpected peer error: %v", err)
	}
}
