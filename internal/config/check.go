package config

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxFiles       = 32
	maxSourceBytes = 16 << 20
	maxDiagnostics = 16 << 10
)

// Input names a trusted native executable and an ordered set of local sources.
type Input struct {
	Binary string
	Files  []string
}

type Report struct {
	Diagnostics string
	Truncated   bool
}

// Check builds the native configuration without starting a runtime.
func Check(ctx context.Context, in Input) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if err := checkInput(in); err != nil {
		return Report{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	args := append([]string{"convert", "pb", "-o", os.DevNull}, in.Files...)
	cmd := exec.CommandContext(ctx, in.Binary, args...)
	cmd.Dir = filepath.Dir(in.Files[0])
	cmd.Env = []string{}
	cmd.WaitDelay = 500 * time.Millisecond
	var output limitedDiagnostics
	cmd.Stdout, cmd.Stderr = &output, &output
	err := cmd.Run()
	text := strings.TrimSpace(output.buf.String())
	header := "Output ProtoBuf file is  " + os.DevNull
	text = strings.TrimSpace(strings.TrimPrefix(text, header))
	report := Report{Diagnostics: text, Truncated: output.truncated}
	if err == nil {
		return report, nil
	}
	if ctx.Err() != nil {
		return report, fmt.Errorf("check configuration: %w", ctx.Err())
	}
	return report, fmt.Errorf("check configuration: %w", err)
}

func checkInput(in Input) error {
	if !filepath.IsAbs(in.Binary) {
		return errors.New("Xray executable path must be absolute")
	}
	if len(in.Files) == 0 || len(in.Files) > maxFiles {
		return fmt.Errorf("provide 1 to %d config files", maxFiles)
	}
	var total int64
	for _, path := range in.Files {
		if !filepath.IsAbs(path) {
			return fmt.Errorf("config path must be absolute: %q", path)
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".json", ".jsonc", ".yaml", ".yml", ".toml":
		default:
			return fmt.Errorf("unsupported config format: %q", path)
		}
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("inspect config: %w", err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("config must be a regular file: %q", path)
		}
		if info.Size() > maxSourceBytes-total {
			return errors.New("config sources exceed 16 MiB")
		}
		total += info.Size()
	}
	return nil
}

type limitedDiagnostics struct {
	buf       bytes.Buffer
	truncated bool
}

func (d *limitedDiagnostics) Write(p []byte) (int, error) {
	n := min(len(p), maxDiagnostics-d.buf.Len())
	_, _ = d.buf.Write(p[:n])
	d.truncated = d.truncated || n < len(p)
	return len(p), nil
}
