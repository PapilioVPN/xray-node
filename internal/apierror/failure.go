// Package apierror keeps operation failure reasons consistent across transports.
package apierror

import (
	"context"
	"errors"
	"net/http"

	"github.com/PapilioVPN/xray-node/internal/compiler"
	"github.com/PapilioVPN/xray-node/internal/config"
	"github.com/PapilioVPN/xray-node/internal/inventory"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"github.com/PapilioVPN/xray-node/internal/routing"
	"github.com/PapilioVPN/xray-node/internal/stats"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Failure describes the stable client-visible form of a management error.
type Failure struct {
	HTTP   int
	Reason string
}

func Start(err error) Failure {
	switch {
	case errors.Is(err, lifecycle.ErrRollbackFailed):
		return Failure{http.StatusBadGateway, "rollback_failed"}
	case errors.Is(err, context.DeadlineExceeded):
		return Failure{http.StatusGatewayTimeout, "start_timed_out"}
	case errors.Is(err, config.ErrInvalid):
		return Failure{http.StatusBadRequest, "invalid_config"}
	case errors.Is(err, lifecycle.ErrClosed):
		return Failure{http.StatusServiceUnavailable, "closed"}
	default:
		return Failure{http.StatusBadGateway, "start_failed"}
	}
}

func Validation(err error) Failure {
	switch {
	case errors.Is(err, config.ErrInvalid):
		return Failure{http.StatusBadRequest, "invalid_config"}
	case errors.Is(err, lifecycle.ErrClosed):
		return Failure{http.StatusServiceUnavailable, "closed"}
	case errors.Is(err, context.DeadlineExceeded):
		return Failure{http.StatusGatewayTimeout, "validation_timed_out"}
	default:
		return Failure{http.StatusBadGateway, "validation_failed"}
	}
}

func Accounts(err error) Failure {
	switch {
	case errors.Is(err, lifecycle.ErrSnapshotRequired):
		return Failure{http.StatusBadRequest, "snapshot_required"}
	case errors.Is(err, lifecycle.ErrUserEmail), errors.Is(err, lifecycle.ErrUsersRequired):
		return Failure{http.StatusBadRequest, "invalid_user"}
	case errors.Is(err, lifecycle.ErrNotRunning):
		return Failure{http.StatusConflict, "not_running"}
	case errors.Is(err, lifecycle.ErrClosed):
		return Failure{http.StatusServiceUnavailable, "closed"}
	case errors.Is(err, lifecycle.ErrRollbackFailed):
		return Failure{http.StatusBadGateway, "rollback_failed"}
	case errors.Is(err, lifecycle.ErrSnapshotFailed):
		return Failure{http.StatusBadGateway, "snapshot_failed"}
	default:
		return Failure{http.StatusBadGateway, "sync_failed"}
	}
}

func Routing(err error) Failure {
	switch {
	case errors.Is(err, routing.ErrTagRequired):
		return Failure{http.StatusBadRequest, "invalid_selection"}
	case errors.Is(err, compiler.ErrInvalidRule), status.Code(err) == codes.InvalidArgument:
		return Failure{http.StatusBadRequest, "invalid_rule"}
	case errors.Is(err, routing.ErrNoMatch):
		return Failure{http.StatusNotFound, "no_route"}
	case errors.Is(err, routing.ErrUnknownBalancer):
		return Failure{http.StatusNotFound, "balancer_not_found"}
	case errors.Is(err, routing.ErrDuplicateRule):
		return Failure{http.StatusConflict, "duplicate_rule"}
	case errors.Is(err, routing.ErrExecutionChanged):
		return Failure{http.StatusConflict, "execution_changed"}
	case errors.Is(err, lifecycle.ErrNativeBinaryChanged):
		return Failure{http.StatusConflict, "native_binary_changed"}
	case errors.Is(err, lifecycle.ErrNotRunning):
		return Failure{http.StatusConflict, "not_running"}
	case errors.Is(err, lifecycle.ErrClosed):
		return Failure{http.StatusServiceUnavailable, "closed"}
	case errors.Is(err, routing.ErrUnconfirmed):
		return Failure{http.StatusBadGateway, "outcome_unconfirmed"}
	case status.Code(err) == codes.DeadlineExceeded, errors.Is(err, context.DeadlineExceeded):
		return Failure{http.StatusGatewayTimeout, "routing_timed_out"}
	default:
		return Failure{http.StatusBadGateway, "routing_failed"}
	}
}

func Stats(err error) Failure {
	switch {
	case errors.Is(err, stats.ErrInvalidSelection):
		return Failure{http.StatusBadRequest, "invalid_selection"}
	case errors.Is(err, stats.ErrResetUnconfirmed):
		return Failure{http.StatusBadGateway, "outcome_unconfirmed"}
	case errors.Is(err, stats.ErrLatencyUnavailable):
		return Failure{http.StatusBadGateway, "latency_unavailable"}
	case errors.Is(err, stats.ErrExecutionChanged):
		return Failure{http.StatusConflict, "execution_changed"}
	case status.Code(err) == codes.NotFound:
		return Failure{http.StatusNotFound, "stat_not_found"}
	case status.Code(err) == codes.DeadlineExceeded:
		return Failure{http.StatusGatewayTimeout, "stats_timed_out"}
	default:
		return Failure{http.StatusBadGateway, "stats_unavailable"}
	}
}

func Inventory(err error) Failure {
	switch {
	case errors.Is(err, inventory.ErrInvalidSelection):
		return Failure{http.StatusBadRequest, "invalid_selection"}
	case errors.Is(err, inventory.ErrInboundNotFound):
		return Failure{http.StatusNotFound, "inbound_not_found"}
	case errors.Is(err, inventory.ErrUnsupported):
		return Failure{http.StatusNotImplemented, "user_management_unsupported"}
	case errors.Is(err, inventory.ErrExecutionChanged):
		return Failure{http.StatusConflict, "execution_changed"}
	case errors.Is(err, lifecycle.ErrNotRunning):
		return Failure{http.StatusConflict, "not_running"}
	case status.Code(err) == codes.DeadlineExceeded, errors.Is(err, context.DeadlineExceeded):
		return Failure{http.StatusGatewayTimeout, "inventory_timed_out"}
	default:
		return Failure{http.StatusBadGateway, "inventory_unavailable"}
	}
}
