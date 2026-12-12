package server

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"

	"github.com/ingvarmattis/example/src/log"
)

type MetricsServer struct {
	*http.Server

	logger *log.Zap
}

func NewMetricsServer(logger *log.Zap, port int) *MetricsServer {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())

	return &MetricsServer{
		Server: &http.Server{
			Addr:              net.JoinHostPort("", strconv.Itoa(port)),
			Handler:           mux,
			ReadHeaderTimeout: 10 * time.Second,
		},
		logger: logger,
	}
}

func (m *MetricsServer) ListenAndServe() error {
	m.logger.Info("starting http metrics server", zap.String("addr", m.Addr))

	if err := m.Server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve metrics | %w", err)
	}

	return nil
}
