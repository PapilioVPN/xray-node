package grpcapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	const email = "package@example.test"
	startReq := &nodev1.StartRequest{
		Config: fmt.Sprintf(`{"inbounds":[{"listen":"127.0.0.1","port":%d,"tag":"packaged","protocol":"vless","settings":{"decryption":"none"}}],"outbounds":[{"tag":"direct","protocol":"freedom"}]}`, port),
		Users: &nodev1.Users{Users: []*nodev1.User{{Email: email, Inbounds: []string{"packaged"},
			Proxies: &nodev1.Proxies{Vless: &nodev1.VLESS{Id: "48db2773-f77c-4da9-be96-c9cd3a46cc10"}}}}},
	}
	started, err := client.Start(ctx, startReq, grpc.WaitForReady(true))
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
	if _, err := client.ValidateConfig(ctx, &nodev1.StartRequest{Config: "{}"}); err != nil {
		t.Fatalf("gRPC validation: %v", err)
	}
	out, err := client.ListOutbounds(ctx, &nodev1.Empty{})
	if err != nil || out.GetExecutionId() != started.GetExecutionId() || !slices.Contains(out.GetTags(), "direct") {
		t.Fatalf("gRPC outbound inventory after validation: %+v, %v", out, err)
	}
	in, err := client.ListInbounds(ctx, &nodev1.Empty{})
	if err != nil || in.GetExecutionId() != started.GetExecutionId() || !slices.Contains(in.GetTags(), "packaged") {
		t.Fatalf("gRPC inbound inventory: %+v, %v", in, err)
	}
	count, err := client.CountInboundUsers(ctx, &nodev1.Tag{Tag: "packaged"})
	if err != nil || count.GetCount() != 1 {
		t.Fatalf("gRPC native account count: %+v, %v", count, err)
	}
	member, err := client.HasInboundUser(ctx, &nodev1.InboundUser{Tag: "packaged", Email: email})
	if err != nil || !member.GetPresent() {
		t.Fatalf("gRPC account membership: %+v, %v", member, err)
	}
	if _, err := client.Stop(ctx, &nodev1.Empty{}); err != nil {
		t.Fatal(err)
	}
}
