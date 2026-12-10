package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestVersion(t *testing.T) {
	var out bytes.Buffer
	code := run(t.Context(), []string{"-version"}, &out, io.Discard)
	if code != 0 || out.String() != version+"\n" {
		t.Fatalf("version exit %d: %s", code, &out)
	}
}

func TestPrivateSocketParent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "api.sock")
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := privateSocketPath(path); err == nil {
		t.Fatal("accepted a non-private directory")
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := privateSocketPath(path); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if err := privateSocketPath(filepath.Join(link, "api.sock")); err == nil {
		t.Fatal("accepted a symlink parent")
	}
}
