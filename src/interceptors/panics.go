package interceptors

import (
	"context"
	"runtime/debug"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ingvarmattis/example/src/log"
)

func UnaryServerPanicsInterceptor(logger *log.Zap, serviceName string) grpc.UnaryServerInterceptor {
	panics := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: strings.ReplaceAll(serviceName, "-", "_"),
		Subsystem: "grpc",
		Name:      "panics_count",
		Help:      "Panics count by method.",
	}, []string{"method"})

	prometheus.MustRegister(panics)

	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		defer func() {
			if r := recover(); r != nil {
				logger.Error("panic in grpc handler",
					zap.String("method", info.FullMethod),
					zap.Any("panic", r),
					zap.ByteString("stack", debug.Stack()))
				panics.WithLabelValues(shortMethodName(info.FullMethod)).Inc()

				resp, err = nil, status.Error(codes.Internal, "internal error")
			}
		}()

		return handler(ctx, req)
	}
}
