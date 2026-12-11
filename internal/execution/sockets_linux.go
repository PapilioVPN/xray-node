package execution

import (
	"errors"
	"fmt"
	"os"
)

type ownedSocket struct {
	path string
	file os.FileInfo
}

// absentSockets is called after the previous run stops and before spawning
// Xray. Never claim a path that was already present.
func absentSockets(paths []string) []string {
	var absent []string
	for _, path := range paths {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			absent = append(absent, path)
		}
	}
	return absent
}

// captureSockets runs only after native readiness. Track the filesystem
// objects for this execution rather than assuming permanent path ownership.
func captureSockets(paths []string) []ownedSocket {
	var owned []ownedSocket
	for _, path := range paths {
		if file, err := os.Lstat(path); err == nil && file.Mode()&os.ModeSocket != 0 {
			owned = append(owned, ownedSocket{path: path, file: file})
		}
	}
	return owned
}

func removeOwnedSockets(sockets []ownedSocket) error {
	var failures []error
	for _, socket := range sockets {
		file, err := os.Lstat(socket.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil {
			if file.Mode()&os.ModeSocket == 0 || !os.SameFile(file, socket.file) {
				continue
			}
			err = os.Remove(socket.path)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			failures = append(failures, fmt.Errorf("clean up owned inbound %q: %w", socket.path, err))
		}
	}
	return errors.Join(failures...)
}
