package box

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.40.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/ingvarmattis/example/src/auth"
	"github.com/ingvarmattis/example/src/config"
	"github.com/ingvarmattis/example/src/log"
)

type Env struct {
	Config *config.Config

	PGXPool *pgxpool.Pool
	Logger  *log.Zap
	Auth    *auth.Verifier

	Tracer        trace.Tracer
	traceProvider *sdktrace.TracerProvider
}

func NewENV(ctx context.Context) (*Env, error) {
	cfg, err := config.FromEnv()
	if err != nil {
		return nil, err
	}

	pool, err := newPGXPool(ctx, cfg.PostgresURL)
	if err != nil {
		return nil, fmt.Errorf("postgres | %w", err)
	}

	e := &Env{
		Config:  cfg,
		PGXPool: pool,
		Logger:  log.NewZap(cfg.Debug),
		Tracer:  noop.NewTracerProvider().Tracer(cfg.ServiceName),
	}

	if cfg.JWKSURL != "" {
		e.Auth = auth.NewVerifier(cfg.JWKSURL, cfg.JWTIssuer)
	}

	if cfg.OpenTelemetryCollectorURL != "" {
		if e.traceProvider, err = newTraceProvider(ctx, cfg); err != nil {
			pool.Close()
			return nil, fmt.Errorf("tracing | %w", err)
		}

		e.Tracer = e.traceProvider.Tracer(cfg.ServiceName)
	}

	return e, nil
}

func (e *Env) TracingEnabled() bool {
	return e.traceProvider != nil
}

func (e *Env) Close(ctx context.Context) error {
	var errs []error

	if e.traceProvider != nil {
		errs = append(errs, e.traceProvider.Shutdown(ctx))
	}

	e.PGXPool.Close()
	errs = append(errs, e.Logger.Close())

	return errors.Join(errs...)
}

func newPGXPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse url | %w", err)
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pool | %w", err)
	}

	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping | %w", err)
	}

	return pool, nil
}

func newTraceProvider(ctx context.Context, cfg *config.Config) (*sdktrace.TracerProvider, error) {
	opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(cfg.OpenTelemetryCollectorURL)}
	if !cfg.OpenTelemetryUseTLS {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}

	exporter, err := otlptracegrpc.New(ctx, opts...)
	if err != nil {
		return nil, err
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(cfg.ServiceName))),
	)

	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	return tp, nil
}
