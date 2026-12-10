package config

import (
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeCheck(t *testing.T) {
	binary := os.Getenv("XRAY_TEST_BINARY")
	if binary == "" {
		t.Skip("set XRAY_TEST_BINARY to the absolute path to official Xray v26.11.9")
	}
	owned, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer owned.Close()

	dir := t.TempDir()
	logPath := filepath.Join(dir, "not-created.log")
	port := owned.Addr().(*net.TCPAddr).Port
	first := writeFixture(t, filepath.Join(dir, "base.jsonc"), fmt.Sprintf(`{
		// Native parsing accepts JSON with comments.
		"log": {"access": %q},
		"inbounds": [{"listen": "127.0.0.1", "port": %d, "protocol": "http"}]
	}`, logPath, port))
	second := writeFixture(t, filepath.Join(dir, "other.yaml"), "outbounds:\n  - protocol: freedom\n")
	if report, err := Check(t.Context(), Input{Binary: binary, Files: []string{first, second}}); err != nil {
		t.Fatalf("valid native sources: %+v, %v", report, err)
	}
	bad := writeFixture(t, filepath.Join(dir, "invalid.json"), `{"outbounds":[{"protocol":"not-a-protocol"}]}`)
	report, err := Check(t.Context(), Input{Binary: binary, Files: []string{first, bad}})
	if err == nil || !strings.Contains(report.Diagnostics, "not-a-protocol") {
		t.Fatalf("invalid native source: %+v, %v", report, err)
	}
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Fatalf("compiler created configured log or stat failed: %v", err)
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatalf("source not retained: %v", err)
	}
	if items, err := os.ReadDir(dir); err != nil || len(items) != 3 {
		t.Fatalf("unexpected output files: %v (%v)", directoryNames(items), err)
	}
}

func directoryNames(items []fs.DirEntry) []string {
	var names []string
	for _, item := range items {
		names = append(names, item.Name())
	}
	return names
}
