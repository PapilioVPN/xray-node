package execution

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/fsnotify/fsnotify"
)

// waitForSocket waits on a directory watch registered before Xray starts.
// The socket is only a wake-up signal. Start still requires a successful
// Xray GetSysStats call.
func waitForSocket(ctx context.Context, w *fsnotify.Watcher, socket string, p *Process) error {
	for {
		info, err := os.Lstat(socket)
		switch {
		case err == nil && info.Mode()&os.ModeSocket != 0:
			return p.Ready(ctx, true)
		case err == nil:
			return errors.New("Xray API path is not a socket")
		case !errors.Is(err, os.ErrNotExist):
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-p.done:
			return errors.New("Xray stopped before opening its API socket")
		case event, open := <-w.Events:
			if !open {
				return errors.New("Xray API socket watch closed")
			}
			if event.Name != socket {
				continue
			}
		case err, open := <-w.Errors:
			if !open {
				return errors.New("Xray API socket watch closed")
			}
			return fmt.Errorf("watch Xray API socket: %w", err)
		}
	}
}
