package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/PapilioVPN/xray-node/internal/httpapi"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
)

const version = "0.1.0-alpha.1"

func main() {
	var settings lifecycle.Settings
	socket := flag.String("socket", "", "absolute Unix management socket path in a private directory")
	flag.StringVar(&settings.Binary, "xray", "", "absolute Xray executable path")
	flag.StringVar(&settings.Assets, "assets", "", "optional absolute Xray asset directory")
	flag.StringVar(&settings.WorkDir, "work-dir", "", "absolute working directory for Xray (defaults to socket directory)")
	printVersion := flag.Bool("version", false, "print Xray Node version")
	flag.Parse()
	if *printVersion {
		fmt.Println(version)
		return
	}
	if flag.NArg() != 0 {
		log.Fatal("unexpected positional arguments")
	}
	settings.Version = version
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := serve(ctx, *socket, settings); err != nil {
		log.Fatal(err)
	}
}

func serve(ctx context.Context, socket string, settings lifecycle.Settings) error {
	if !filepath.IsAbs(socket) {
		return errors.New("socket path must be absolute")
	}
	parent := filepath.Dir(socket)
	info, err := os.Lstat(parent)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode().Perm() != 0700 || st.Uid != uint32(os.Geteuid()) {
		return errors.New("socket directory must be owned by the daemon user and have mode 0700")
	}
	settings.RunDir = parent
	if settings.WorkDir == "" {
		settings.WorkDir = parent
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		return err
	}
	defer listener.Close()

	manager, err := lifecycle.New(ctx, settings)
	if err != nil {
		return err
	}

	server := &http.Server{
		Handler: httpapi.Handler(manager), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 15 * time.Second,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	var serveErr error
	select {
	case serveErr = <-done:
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	closeErr := manager.Close()
	shutdownErr := server.Shutdown(shutdown)
	if shutdownErr != nil {
		_ = server.Close()
	}
	if serveErr == nil {
		serveErr = <-done
	}
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	return errors.Join(serveErr, shutdownErr, closeErr)
}
