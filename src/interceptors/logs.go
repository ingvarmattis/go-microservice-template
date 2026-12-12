package interceptors

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"

	"github.com/ingvarmattis/example/src/log"
)

func UnaryServerLogInterceptor(logger *log.Zap, debugMode bool) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()

		resp, err := handler(ctx, req)

		fields := make([]zap.Field, 0, 6)
		fields = append(fields,
			zap.String("method", info.FullMethod),
			zap.Duration("duration", time.Since(start)),
			zap.String("status", status.Code(err).String()),
		)

		if sc := trace.SpanContextFromContext(ctx); sc.HasTraceID() {
			fields = append(fields, zap.Stringer("traceID", sc.TraceID()))
		}

		if err != nil {
			fields = append(fields, zap.Error(err))
		}

		// Requests may carry secrets: never log them outside debug.
		if debugMode {
			fields = append(fields, zap.Any("request", req))
		}

		logger.Info("grpc request", fields...)

		return resp, err
	}
}
