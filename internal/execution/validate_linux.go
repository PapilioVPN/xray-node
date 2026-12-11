package execution

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/PapilioVPN/xray-node/internal/config"
)

const validateLimit = 15 * time.Second

func (s Settings) configure(cmd *exec.Cmd) {
	cmd.Dir = s.WorkDir
	cmd.WaitDelay = time.Second
	if s.Assets != "" {
		cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+s.Assets)
	}
}

// Validate uses the installed executable and the same prepared config as
// Start. Native test mode does not start the data-plane listeners.
func Validate(ctx context.Context, settings Settings, native config.Prepared) error {
	ctx, cancel := context.WithTimeout(ctx, validateLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, settings.Binary, "run", "-test", "-config", "stdin:", "-format", "json")
	settings.configure(cmd)
	cmd.Stdin = bytes.NewReader(native.JSON)
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 23 {
			return fmt.Errorf("%w: native Xray validation rejected the configuration", config.ErrInvalid)
		}
		return fmt.Errorf("run native Xray validation: %w", err)
	}
	return nil
}
