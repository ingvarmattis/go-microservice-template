package interceptors

import (
	"context"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

func UnaryServerMetricsInterceptor(serviceName string) grpc.UnaryServerInterceptor {
	namespace := strings.ReplaceAll(serviceName, "-", "_")

	durations := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: namespace,
		Subsystem: "grpc",
		Name:      "responses_duration_seconds",
		Help:      "Response time by method and status code.",
		Buckets:   []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
	}, []string{"method", "code"})

	errorsTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: namespace,
		Subsystem: "grpc",
		Name:      "error_requests_count",
		Help:      "Error requests count by method and status code.",
	}, []string{"method", "code"})

	prometheus.MustRegister(durations, errorsTotal)

	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()

		resp, err := handler(ctx, req)

		method := shortMethodName(info.FullMethod)
		code := status.Code(err).String()

		if err != nil {
			errorsTotal.WithLabelValues(method, code).Inc()
		}
		durations.WithLabelValues(method, code).Observe(time.Since(start).Seconds())

		return resp, err
	}
}

func shortMethodName(fullMethod string) string {
	return fullMethod[strings.LastIndexByte(fullMethod, '/')+1:]
}
