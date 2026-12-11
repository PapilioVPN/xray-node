package grpcapi_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PapilioVPN/xray-node/internal/grpcapi/nodev1"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func TestPackagedTransports(t *testing.T) {
	dir := os.Getenv("XRAY_NODE_PACKAGE_RUNTIME")
	if dir == "" {
		t.Skip("set XRAY_NODE_PACKAGE_RUNTIME to the running package socket directory")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	rpc, err := grpc.NewClient("unix://"+filepath.Join(dir, "node-grpc.sock"),
		grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithDisableRetry())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rpc.Close() })
	client := nodev1.NewNodeClient(rpc)
	started, err := client.Start(ctx, &nodev1.StartRequest{Config: "{}"}, grpc.WaitForReady(true))
	if err != nil || !started.GetStarted() || started.GetCoreVersion() != "26.10.21" {
		t.Fatalf("gRPC start: %+v, %v", started, err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = client.Stop(ctx, &nodev1.Empty{})
	})
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", filepath.Join(dir, "node.sock"))
	}}
	defer transport.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://local/v1/info", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var info lifecycle.Info
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil || resp.StatusCode != http.StatusOK ||
		info.ExecutionID != started.GetExecutionId() {
		t.Fatalf("HTTP info: %+v, status %v, %v", info, resp.StatusCode, err)
	}
	if _, err := client.Stop(ctx, &nodev1.Empty{}); err != nil {
		t.Fatal(err)
	}
}
