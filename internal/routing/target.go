package routing

import (
	"context"
	"errors"
	"strings"
	"time"

	router "github.com/xtls/xray-core/app/router/command"
	"github.com/xtls/xray-core/common"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const Timeout = 5 * time.Second
const maxNativeReply = 64 << 20

var (
	ErrExecutionChanged = errors.New("Xray execution changed during routing operation")
	ErrNoMatch          = errors.New("no matching route")
	ErrUnknownBalancer  = errors.New("unknown balancer")
	ErrDuplicateRule    = errors.New("duplicate rule tag")
	ErrTagRequired      = errors.New("routing tag is required")
	ErrUnconfirmed      = errors.New("native routing mutation outcome is unconfirmed")
)

// Target borrows the routing service of one owned execution.
type Target struct {
	Service     router.RoutingServiceClient
	ExecutionID string
	Done        <-chan struct{}
}

func (t Target) alive() error {
	select {
	case <-t.Done:
		return ErrExecutionChanged
	default:
		return nil
	}
}

func readError(err error) error {
	if err == nil {
		return nil
	}
	switch nativeMessage(err) {
	case common.ErrNoClue.Error():
		return errors.Join(ErrNoMatch, err)
	case "cannot find tag":
		return errors.Join(ErrUnknownBalancer, err)
	}
	return err
}

func mutationError(err error) error {
	if err == nil {
		return nil
	}
	msg := nativeMessage(err)
	switch {
	case strings.HasPrefix(msg, "duplicate ruleTag "):
		return errors.Join(ErrDuplicateRule, err)
	case strings.HasPrefix(msg, "balancer ") && strings.HasSuffix(msg, " not found"):
		return errors.Join(ErrUnknownBalancer, err)
	}
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled, codes.Internal, codes.ResourceExhausted:
		return errors.Join(ErrUnconfirmed, err)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errors.Join(ErrUnconfirmed, err)
	}
	return readError(err)
}

func nativeMessage(err error) string {
	return strings.TrimPrefix(status.Convert(err).Message(), "app/router: ")
}
