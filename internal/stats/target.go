// Package stats reads the native counters of one managed Xray execution.
package stats

import (
	"context"
	"errors"
	"time"

	observatory "github.com/xtls/xray-core/app/observatory/command"
	"github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
)

const Timeout = 5 * time.Second

// MaxNativeReply matches the reference client's traffic reply limit.
const MaxNativeReply = 64 << 20

var (
	ErrInvalidSelection = errors.New("invalid statistics selection")
	ErrExecutionChanged = errors.New("Xray execution changed during observation")
	ErrResetUnconfirmed = errors.New("native reset outcome is unconfirmed")
)

// Target borrows the connection for one execution. It never dials a replacement.
type Target struct {
	ExecutionID         string
	Service             command.StatsServiceClient
	Observatory         observatory.ObservatoryServiceClient
	ExcludedLatencyTags map[string]bool
	Done                <-chan struct{}
}

func (t Target) alive() error {
	select {
	case <-t.Done:
		return ErrExecutionChanged
	default:
		return nil
	}
}

// Probe and Runtime both use the same native uptime and runtime source.
// Startup optionally waits for the execution's Unix socket connection.
func Probe(ctx context.Context, service command.StatsServiceClient, wait bool) (*command.SysStatsResponse, error) {
	return service.GetSysStats(ctx, &command.SysStatsRequest{}, grpc.WaitForReady(wait))
}
