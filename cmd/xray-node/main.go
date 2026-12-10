package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/PapilioVPN/xray-node/internal/httpapi"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"github.com/PapilioVPN/xray-node/internal/stats"
)

const version = "0.1.0-alpha.5"

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	cancel()
	os.Exit(code)
}

func run(ctx context.Context, args []string, out, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "check-config" {
		return checkConfig(ctx, args[1:], out, stderr)
	}
	flags := flag.NewFlagSet("xray-node", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: xray-node [flags] | xray-node check-config [flags]")
		flags.PrintDefaults()
	}
	showVersion := flags.Bool("version", false, "print the Xray Node version")
	id := flags.String("id", "", "instance ID")
	binary := flags.String("xray", "", "absolute path to the Xray executable")
	config := flags.String("config", "", "absolute path to the Xray configuration")
	socket := flags.String("socket", "", "absolute management socket path in a private directory")
	apiSocket := flags.String("api-socket", "", "optional private Unix socket for native Xray runtime stats")
	engineVersion := flags.String("engine-version", "26.11.9", "required native Xray version")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(stderr, "unexpected positional arguments")
		return 2
	}
	if *showVersion {
		if _, err := fmt.Fprintln(out, version); err != nil {
			return 1
		}
		return 0
	}
	cfg := lifecycle.Config{ID: *id, Binary: *binary, ConfigFile: *config, EngineVersion: *engineVersion, StopGrace: 2 * time.Second}
	if err := serve(ctx, cfg, *socket, *apiSocket); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func serve(ctx context.Context, cfg lifecycle.Config, path, apiSocket string) error {
	if err := privateSocketPath(path); err != nil {
		return err
	}
	instance, err := lifecycle.New(ctx, cfg)
	if err != nil {
		return err
	}
	var backend *stats.Client
	if apiSocket != "" {
		if filepath.Clean(apiSocket) == filepath.Clean(path) {
			return errors.New("management and native API sockets must be different")
		}
		if err := privateSocketPath(apiSocket); err != nil {
			return fmt.Errorf("native API socket: %w", err)
		}
		backend, err = stats.Open(apiSocket, instance)
		if err != nil {
			return err
		}
		defer backend.Close()
	}

	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return err
	}
	defer listener.Close()

	srv := &http.Server{
		Handler: httpapi.NewHandler(instance, backend), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 3 * time.Second,
		WriteTimeout: 6 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(listener) }()
	var serveErr error
	select {
	case serveErr = <-served:
	case <-ctx.Done():
	}
	deadline, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	engineErr := instance.Close(deadline)
	httpErr := srv.Shutdown(deadline)
	if httpErr != nil {
		httpErr = errors.Join(httpErr, srv.Close())
	}
	if serveErr == nil {
		serveErr = <-served
	}
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	return errors.Join(serveErr, engineErr, httpErr)
}

func privateSocketPath(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("socket requires an absolute path")
	}
	dir, err := os.Lstat(filepath.Dir(path))
	if err != nil {
		return err
	}
	owner, ok := dir.Sys().(*syscall.Stat_t)
	if !dir.IsDir() || dir.Mode().Perm() != 0700 || !ok || owner.Uid != uint32(os.Geteuid()) {
		return errors.New("socket parent must be an owned directory with mode 0700")
	}
	return nil
}
