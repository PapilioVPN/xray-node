package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func (cfg Config) validate() error {
	if !idPattern.MatchString(cfg.ID) || cfg.StopGrace <= 0 || cfg.StopGrace > 5*time.Second {
		return errors.New("invalid instance ID or stop grace")
	}
	for _, path := range []string{cfg.Binary, cfg.ConfigFile} {
		if !filepath.IsAbs(path) {
			return errors.New("binary and config require absolute paths")
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular file: %s", path)
		}
	}
	return nil
}

func checkVersion(ctx context.Context, binary, want string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "version")
	cmd.Env = []string{}
	cmd.WaitDelay = time.Second
	var out versionOutput
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("read Xray version: %w", err)
	}
	fields := strings.Fields(out.buf.String())
	if len(fields) < 2 || fields[0] != "Xray" || fields[1] != want {
		return fmt.Errorf("binary does not report Xray version %s", want)
	}
	return nil
}

type versionOutput struct{ buf bytes.Buffer }

func (w *versionOutput) Write(p []byte) (int, error) {
	if len(p) > 4096-w.buf.Len() {
		return 0, errors.New("version output exceeds 4096 bytes")
	}
	return w.buf.Write(p)
}
