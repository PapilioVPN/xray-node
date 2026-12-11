package lifecycle

import (
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRemoveOwnedSocketsPreservesReplacedPath(t *testing.T) {
	dir, err := os.MkdirTemp("", "xnode-sockets-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	existing, owned := filepath.Join(dir, "existing.sock"), filepath.Join(dir, "owned.sock")
	listenOnce(t, existing)
	if got := absentSockets([]string{existing, owned}); !reflect.DeepEqual(got, []string{owned}) {
		t.Fatalf("absent paths: %v", got)
	}
	listenOnce(t, owned)
	saved := captureSockets([]string{owned})
	if len(saved) != 1 {
		t.Fatal("owned socket was not captured")
	}

	if err := os.Rename(owned, filepath.Join(dir, "old.sock")); err != nil {
		t.Fatal(err)
	}
	listenOnce(t, owned)
	if err := removeOwnedSockets(saved); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{existing, owned} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatalf("unowned socket removed: %q, %v", path, err)
		}
	}
}

func listenOnce(t *testing.T, path string) {
	t.Helper()
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	l.SetUnlinkOnClose(false)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}
