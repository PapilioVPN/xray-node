package grpcapi

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/PapilioVPN/xray-node/internal/apierror"
	"github.com/PapilioVPN/xray-node/internal/grpcapi/nodev1"
	"github.com/PapilioVPN/xray-node/internal/lifecycle"
	"github.com/PapilioVPN/xray-node/internal/logstream"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const maxMessageBytes = 64 << 20

type service struct {
	nodev1.UnimplementedNodeServer
	manager *lifecycle.Manager
}

// New attaches a management service to the same manager as HTTP.
func New(manager *lifecycle.Manager) *grpc.Server {
	server := grpc.NewServer(
		grpc.MaxRecvMsgSize(maxMessageBytes),
		grpc.MaxSendMsgSize(maxMessageBytes),
		grpc.UnaryInterceptor(func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
			if err := ctx.Err(); err != nil {
				return nil, status.FromContextError(err).Err()
			}
			manager.Touch()
			defer manager.Touch()
			return next(ctx, req)
		}),
		grpc.StreamInterceptor(func(srv any, stream grpc.ServerStream, _ *grpc.StreamServerInfo, next grpc.StreamHandler) error {
			manager.Touch()
			defer manager.Touch()
			return next(srv, stream)
		}),
	)
	nodev1.RegisterNodeServer(server, &service{manager: manager})
	return server
}

func failure(f apierror.Failure) error {
	code := codes.Internal
	switch f.HTTP {
	case http.StatusBadRequest:
		code = codes.InvalidArgument
	case http.StatusNotFound:
		code = codes.NotFound
	case http.StatusConflict:
		code = codes.FailedPrecondition
		if f.Reason == "duplicate_rule" {
			code = codes.AlreadyExists
		}
	case http.StatusServiceUnavailable:
		code = codes.Unavailable
	case http.StatusGatewayTimeout:
		code = codes.DeadlineExceeded
	case http.StatusNotImplemented:
		code = codes.Unimplemented
	case http.StatusRequestEntityTooLarge:
		code = codes.ResourceExhausted
	}
	return failureWithCode(code, f)
}

func failureWithCode(code codes.Code, f apierror.Failure) error {
	s, err := status.New(code, f.Reason).WithDetails(&nodev1.Failure{
		Reason: f.Reason, HttpStatus: uint32(f.HTTP),
	})
	if err != nil {
		return status.Error(code, f.Reason)
	}
	return s.Err()
}

func execution(info lifecycle.Info) *nodev1.Execution {
	return &nodev1.Execution{Started: info.Started, NodeVersion: info.NodeVersion,
		CoreVersion: info.CoreVersion, ExecutionId: info.ExecutionID}
}

func (s *service) Info(context.Context, *nodev1.Empty) (*nodev1.Execution, error) {
	return execution(s.manager.Info()), nil
}

func (s *service) Start(ctx context.Context, req *nodev1.StartRequest) (*nodev1.Execution, error) {
	input, err := startRequest(req)
	if err != nil {
		return nil, failure(apierror.Failure{HTTP: http.StatusBadRequest, Reason: "invalid_request"})
	}
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	info, err := s.manager.Start(input)
	if err != nil {
		return nil, failure(apierror.Start(err))
	}
	return execution(info), nil
}

func (s *service) ValidateConfig(ctx context.Context, req *nodev1.StartRequest) (*nodev1.Empty, error) {
	input, err := startRequest(req)
	if err != nil {
		return nil, failure(apierror.Failure{HTTP: http.StatusBadRequest, Reason: "invalid_request"})
	}
	if err := s.manager.ValidateConfig(ctx, input); err != nil {
		return nil, failure(apierror.Validation(err))
	}
	return &nodev1.Empty{}, nil
}

func (s *service) Stop(context.Context, *nodev1.Empty) (*nodev1.Empty, error) {
	if err := s.manager.Stop(); err != nil {
		return nil, failure(apierror.Failure{HTTP: http.StatusBadGateway, Reason: "stop_failed"})
	}
	return &nodev1.Empty{}, nil
}

func (s *service) OpenLogs(_ *nodev1.Empty, stream grpc.ServerStreamingServer[nodev1.LogRecord]) error {
	cursor, err := s.manager.Logs()
	if err != nil {
		return notRunning()
	}
	if err := stream.SendHeader(metadata.Pairs("xray-node-logs", "ready")); err != nil {
		return err
	}
	for {
		item, err := cursor.Next(stream.Context())
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case errors.Is(err, logstream.ErrLag):
			return failureWithCode(codes.ResourceExhausted, apierror.Failure{HTTP: http.StatusOK, Reason: "log_lag"})
		case err != nil:
			return status.FromContextError(err).Err()
		}
		if err := stream.Send(&nodev1.LogRecord{Sequence: item.Sequence, Detail: item.Detail}); err != nil {
			return err
		}
	}
}

func notRunning() error {
	return failure(apierror.Failure{HTTP: http.StatusConflict, Reason: "not_running"})
}
