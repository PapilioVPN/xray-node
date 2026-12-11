package compiler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/PapilioVPN/xray-node/internal/config"
	"github.com/xtls/xray-core/core"
	"google.golang.org/protobuf/proto"
)

// Compiler uses the installed Xray binary when compilation needs its native
// asset environment, or a full native reload configuration.
type Compiler struct {
	Binary  string
	WorkDir string
	Assets  string
}

func (c Compiler) Compile(ctx context.Context, raw string) (*core.Config, error) {
	doc, err := config.Object([]byte(raw))
	if err != nil {
		return nil, err
	}
	// The native converter only needs the routing and outbound JSON here.
	subset := map[string]json.RawMessage{
		"routing":   json.RawMessage("{}"),
		"outbounds": doc["outbounds"],
	}
	if route, ok := doc["routing"]; ok {
		subset["routing"] = route
	}
	return c.compileNative(ctx, subset)
}

var ErrNativeConfig = errors.New("native Xray compiler rejected the configuration")

func (c Compiler) compileNative(ctx context.Context, document any) (*core.Config, error) {
	data, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	stream, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	defer writer.Close()

	// Xray's converter uses a named output and writes diagnostics on stdout.
	// An inherited descriptor keeps the protobuf separate, without temp files.
	cmd := exec.CommandContext(ctx, c.Binary, "convert", "pb", "-o", "/proc/self/fd/3", "stdin:")
	cmd.Dir = c.WorkDir
	cmd.WaitDelay = time.Second
	cmd.Stdin = bytes.NewReader(data)
	cmd.ExtraFiles = []*os.File{writer}
	if c.Assets != "" {
		cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+c.Assets)
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	_ = writer.Close()
	stopRead := context.AfterFunc(ctx, func() { _ = stream.Close() })
	defer stopRead()
	const maxProto = 32 << 20
	output, readErr := io.ReadAll(io.LimitReader(stream, maxProto+1))
	_ = stream.Close()
	waitErr := cmd.Wait()
	if len(output) > maxProto {
		return nil, errors.New("native live config exceeds size limit")
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if readErr != nil {
		return nil, readErr
	}
	if waitErr != nil {
		var exit *exec.ExitError
		if errors.As(waitErr, &exit) && exit.ExitCode() > 0 {
			return nil, fmt.Errorf("%w: %w", ErrNativeConfig, waitErr)
		}
		return nil, waitErr
	}
	var result core.Config
	if err := proto.Unmarshal(output, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
