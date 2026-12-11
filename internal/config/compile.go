package config

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/xtls/xray-core/core"
	"google.golang.org/protobuf/proto"
)

// Compiler uses the installed Xray binary to compile only the native
// routing and outbound configuration needed for a live update.
type Compiler struct {
	Binary  string
	WorkDir string
	Assets  string
	RunDir  string
}

func (c Compiler) Compile(ctx context.Context, raw string) (*core.Config, error) {
	dir, err := os.MkdirTemp(c.RunDir, "convert-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	doc, err := Object([]byte(raw))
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
	config, err := json.Marshal(subset)
	if err != nil {
		return nil, err
	}
	input, output := filepath.Join(dir, "in.json"), filepath.Join(dir, "out.pb")
	if err := os.WriteFile(input, config, 0600); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, c.Binary, "convert", "pb", "-o", output, input)
	cmd.Dir = c.WorkDir
	if c.Assets != "" {
		cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+c.Assets)
	}
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	file, err := os.Open(output)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	const maxProto = 32 << 20
	data, err := io.ReadAll(io.LimitReader(file, maxProto+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxProto {
		return nil, errors.New("native live config exceeds size limit")
	}
	var result core.Config
	if err := proto.Unmarshal(data, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
