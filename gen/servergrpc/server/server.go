package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"time"

	gwruntime "github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"go.uber.org/zap"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	exampleservergrpc "github.com/ingvarmattis/example/gen/servergrpc/example"
	"github.com/ingvarmattis/example/src/log"
	rpcexample "github.com/ingvarmattis/example/src/rpctransport/example"
	svcexample "github.com/ingvarmattis/example/src/services/example"
)

const (
	domain = "mattis.dev"

	maxRecvMsgSize = 64 << 10
)

type GRPCExampleHandlers interface {
	ServiceName(ctx context.Context, req *emptypb.Empty) (*exampleservergrpc.ServiceNameResponse, error)
	Status(ctx context.Context, req *exampleservergrpc.StatusRequest) (*exampleservergrpc.StatusResponse, error)
}

type Server struct {
	exampleservergrpc.UnimplementedExampleServiceServer

	exampleHandlers GRPCExampleHandlers
	logger          *log.Zap

	grpcServer *grpc.Server
	health     *health.Server
	httpServer *http.Server
}

type NewServerOptions struct {
	ServiceName string

	GRPCPort int
	HTTPPort int

	ExampleHandlers GRPCExampleHandlers
	Logger          *log.Zap

	UnaryInterceptors []grpc.UnaryServerInterceptor
}

func NewServer(ctx context.Context, opts *NewServerOptions) (*Server, error) {
	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(opts.UnaryInterceptors...),
		grpc.NumStreamWorkers(uint32(runtime.GOMAXPROCS(0))), //nolint:gosec // GOMAXPROCS is small
		grpc.MaxRecvMsgSize(maxRecvMsgSize),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			MaxConnectionIdle: 5 * time.Minute,
			Time:              2 * time.Minute,
			Timeout:           20 * time.Second,
		}),
		grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{
			MinTime:             30 * time.Second,
			PermitWithoutStream: true,
		}),
	)

	s := &Server{
		exampleHandlers: opts.ExampleHandlers,
		logger:          opts.Logger,
		grpcServer:      grpcServer,
		health:          health.NewServer(),
	}

	exampleservergrpc.RegisterExampleServiceServer(grpcServer, s)
	healthgrpc.RegisterHealthServer(grpcServer, s.health)
	s.health.SetServingStatus(opts.ServiceName, healthgrpc.HealthCheckResponse_SERVING)

	reflection.Register(grpcServer)

	gateway := gwruntime.NewServeMux()
	if err := exampleservergrpc.RegisterExampleServiceHandlerFromEndpoint(
		ctx, gateway, net.JoinHostPort("localhost", strconv.Itoa(opts.GRPCPort)),
		[]grpc.DialOption{
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		},
	); err != nil {
		return nil, fmt.Errorf("register gateway | %w", err)
	}

	s.httpServer = &http.Server{
		Addr:              net.JoinHostPort("", strconv.Itoa(opts.HTTPPort)),
		Handler:           gateway,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	return s, nil
}

func (s *Server) Serve(ctx context.Context, port int) error {
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", net.JoinHostPort("", strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("listen | %w", err)
	}

	s.logger.Info("starting grpc server", zap.Int("port", port))

	if err = s.grpcServer.Serve(l); err != nil {
		return fmt.Errorf("serve grpc | %w", err)
	}

	return nil
}

func (s *Server) ServeHTTP() error {
	s.logger.Info("starting http server", zap.String("addr", s.httpServer.Addr))

	if err := s.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve http | %w", err)
	}

	return nil
}

func (s *Server) SetServing(serviceName string, serving bool) {
	st := healthgrpc.HealthCheckResponse_NOT_SERVING
	if serving {
		st = healthgrpc.HealthCheckResponse_SERVING
	}

	s.health.SetServingStatus(serviceName, st)
}

func (s *Server) Shutdown(ctx context.Context) {
	s.health.Shutdown()

	if err := s.httpServer.Shutdown(ctx); err != nil {
		s.logger.Error("http server shutdown", zap.Error(err))
	}

	stopped := make(chan struct{})
	go s.gracefulStop(stopped)

	select {
	case <-stopped:
	case <-ctx.Done():
		s.grpcServer.Stop()
	}
}

func (s *Server) gracefulStop(stopped chan<- struct{}) {
	s.grpcServer.GracefulStop()
	close(stopped)
}

func (s *Server) ServiceName(
	ctx context.Context, req *emptypb.Empty,
) (*exampleservergrpc.ServiceNameResponse, error) {
	resp, err := s.exampleHandlers.ServiceName(ctx, req)
	if err != nil {
		return nil, s.toStatus(err)
	}

	return resp, nil
}

func (s *Server) Status(
	ctx context.Context, req *exampleservergrpc.StatusRequest,
) (*exampleservergrpc.StatusResponse, error) {
	resp, err := s.exampleHandlers.Status(ctx, req)
	if err != nil {
		return nil, s.toStatus(err)
	}

	return resp, nil
}

func (s *Server) toStatus(err error) error {
	var code codes.Code

	switch {
	case errors.Is(err, rpcexample.ErrInvalidServiceName):
		code = codes.InvalidArgument
	case errors.Is(err, svcexample.ErrNotFound):
		code = codes.NotFound
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	default:
		s.logger.Error("request failed", zap.Error(err))

		return status.Error(codes.Internal, "internal error")
	}

	st, detailsErr := status.New(code, err.Error()).WithDetails(&errdetails.ErrorInfo{
		Reason: err.Error(),
		Domain: domain,
	})
	if detailsErr != nil {
		return status.Error(code, err.Error())
	}

	return st.Err()
}
