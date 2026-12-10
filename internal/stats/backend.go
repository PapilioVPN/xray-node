package stats

import (
	"context"
	"errors"
	"fmt"
	"net"
	"syscall"
	"time"

	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var ErrNotRunning = errors.New("instance is not running")
var ErrExecutionChanged = errors.New("instance execution changed during observation")

type Backend struct {
	InstanceID    string
	ExecutionID   string
	Goroutines    uint32
	GCCycles      uint32
	AllocBytes    uint64
	TotalAlloc    uint64
	SysBytes      uint64
	Mallocs       uint64
	Frees         uint64
	LiveObjects   uint64
	PauseTotalNS  uint64
	UptimeSeconds uint32
}

type Client struct {
	instance *lifecycle.Instance
	conn     *grpc.ClientConn
	api      command.StatsServiceClient
}

// Open constructs a reusable connection. The socket is dialed on the first read.
func Open(socket string, instance *lifecycle.Instance) (*Client, error) {
	conn, err := grpc.NewClient("passthrough:///native-xray-stats",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDisableRetry(),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(4<<10)),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return dialInstance(ctx, socket, instance)
		}))
	if err != nil {
		return nil, err
	}
	return &Client{instance: instance, conn: conn, api: command.NewStatsServiceClient(conn)}, nil
}

func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) Read(ctx context.Context) (Backend, error) {
	before, err := c.running()
	if err != nil {
		return Backend{}, err
	}
	ctx, cancel := sampleContext(ctx)
	defer cancel()
	native, err := c.api.GetSysStats(ctx, &command.SysStatsRequest{})
	if err != nil {
		return Backend{}, fmt.Errorf("read native runtime stats: %w", err)
	}
	if !c.stillRunning(before.ExecutionID) {
		return Backend{}, ErrExecutionChanged
	}
	return Backend{
		InstanceID: before.InstanceID, ExecutionID: before.ExecutionID,
		Goroutines: native.GetNumGoroutine(), GCCycles: native.GetNumGC(),
		AllocBytes: native.GetAlloc(), TotalAlloc: native.GetTotalAlloc(), SysBytes: native.GetSys(),
		Mallocs: native.GetMallocs(), Frees: native.GetFrees(), LiveObjects: native.GetLiveObjects(),
		PauseTotalNS: native.GetPauseTotalNs(), UptimeSeconds: native.GetUptime(),
	}, nil
}

func sampleContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, 2*time.Second)
}

func (c *Client) running() (lifecycle.Status, error) {
	state := c.instance.Status()
	if state.State != lifecycle.Running {
		return lifecycle.Status{}, ErrNotRunning
	}
	return state, nil
}

func (c *Client) stillRunning(executionID string) bool {
	state := c.instance.Status()
	return state.State == lifecycle.Running && state.ExecutionID == executionID
}

func dialInstance(ctx context.Context, socket string, instance *lifecycle.Instance) (net.Conn, error) {
	before := instance.Status()
	if before.State != lifecycle.Running {
		return nil, ErrNotRunning
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, err
	}
	pid, err := unixPeerPID(conn.(*net.UnixConn))
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	after := instance.Status()
	if pid != before.PID || before.ExecutionID != after.ExecutionID || after.State != lifecycle.Running {
		_ = conn.Close()
		return nil, errors.New("native stats socket does not belong to the current Xray process")
	}
	return conn, nil
}

func unixPeerPID(conn *net.UnixConn) (int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *syscall.Ucred
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		cred, sockErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return 0, err
	}
	if sockErr != nil {
		return 0, sockErr
	}
	return int(cred.Pid), nil
}
