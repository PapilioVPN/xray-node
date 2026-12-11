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

	"github.com/PapilioVPN/xray-node/internal/grpcapi"
	"github.com/PapilioVPN/xray-node/internal/httpapi"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"google.golang.org/grpc"
)

const version = "0.1.0-alpha.2"

func main() {
	var settings lifecycle.Settings
	socket := flag.String("socket", "", "absolute Unix management socket path in a private directory")
	grpcSocket := flag.String("grpc-socket", "", "optional absolute Unix socket for the management gRPC service")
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
	if err := serve(ctx, *socket, *grpcSocket, settings); err != nil {
		log.Fatal(err)
	}
}

func serve(ctx context.Context, socket, grpcSocket string, settings lifecycle.Settings) error {
	if socket == grpcSocket && grpcSocket != "" {
		return errors.New("HTTP and gRPC must use distinct Unix sockets")
	}
	listener, err := listenPrivate(socket)
	if err != nil {
		return err
	}
	defer listener.Close()

	var rpcListener *net.UnixListener
	if grpcSocket != "" {
		rpcListener, err = listenPrivate(grpcSocket)
		if err != nil {
			return err
		}
		defer rpcListener.Close()
	}

	settings.RunDir = filepath.Dir(socket)
	if settings.WorkDir == "" {
		settings.WorkDir = settings.RunDir
	}

	manager, err := lifecycle.New(ctx, settings)
	if err != nil {
		return err
	}

	server := &http.Server{
		Handler: httpapi.Handler(manager), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 15 * time.Second,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	done := make(chan error, 2)
	go func() { done <- server.Serve(listener) }()
	var rpc *grpc.Server
	remaining := 1
	if rpcListener != nil {
		rpc = grpcapi.New(manager)
		remaining++
		go func() { done <- rpc.Serve(rpcListener) }()
	}
	var serveErr error
	select {
	case err := <-done:
		serveErr = listenerError(err)
		remaining--
	case <-ctx.Done():
	}
	closeErr := manager.Close()
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if rpc != nil {
		stopGRPC(shutdown, rpc)
	}
	shutdownErr := server.Shutdown(shutdown)
	if shutdownErr != nil {
		_ = server.Close()
	}
	for ; remaining > 0; remaining-- {
		serveErr = errors.Join(serveErr, listenerError(<-done))
	}
	return errors.Join(serveErr, shutdownErr, closeErr)
}

func listenPrivate(socket string) (*net.UnixListener, error) {
	if !filepath.IsAbs(socket) {
		return nil, errors.New("socket path must be absolute")
	}
	info, err := os.Lstat(filepath.Dir(socket))
	if err != nil {
		return nil, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode().Perm() != 0700 || st.Uid != uint32(os.Geteuid()) {
		return nil, errors.New("socket directory must be owned by the daemon user and have mode 0700")
	}
	return net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
}

func listenerError(err error) error {
	if errors.Is(err, http.ErrServerClosed) || errors.Is(err, grpc.ErrServerStopped) {
		return nil
	}
	return err
}

func stopGRPC(ctx context.Context, server *grpc.Server) {
	done := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		server.Stop()
		<-done
	}
}
