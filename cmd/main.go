package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ingvarmattis/example/build/app/migrations"
	exampleservergrpc "github.com/ingvarmattis/example/gen/servergrpc/example"
	"github.com/ingvarmattis/example/gen/servergrpc/server"
	"github.com/ingvarmattis/example/src/box"
	_ "github.com/ingvarmattis/example/src/grpccodec"
	"github.com/ingvarmattis/example/src/interceptors"
	"github.com/ingvarmattis/example/src/log"
	"github.com/ingvarmattis/example/src/migrate"
	repoexample "github.com/ingvarmattis/example/src/repositories/example"
	rpcexample "github.com/ingvarmattis/example/src/rpctransport/example"
	"github.com/ingvarmattis/example/src/services"
	svcexample "github.com/ingvarmattis/example/src/services/example"
	"github.com/ingvarmattis/example/src/telegram"
)

const (
	shutdownTimeout   = 20 * time.Second
	readinessInterval = 5 * time.Second
	readinessTimeout  = 2 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	err := run(ctx)
	stop()

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	env, err := box.NewENV(ctx)
	if err != nil {
		return fmt.Errorf("init | %w", err)
	}
	defer closeEnv(env)

	logger := env.Logger
	cfg := env.Config

	applied, err := migrate.Up(ctx, env.PGXPool, migrations.FS)
	if err != nil {
		return fmt.Errorf("migrate | %w", err)
	}
	logger.Info("migrations", zap.Strings("applied", applied))

	handlers, err := newExampleHandlers(ctx, env)
	if err != nil {
		return err
	}

	bot, err := newTelegramBot(env)
	if err != nil {
		return err
	}

	srv, err := server.NewServer(ctx, &server.NewServerOptions{
		ServiceName:       cfg.ServiceName,
		GRPCPort:          cfg.GRPCServerListenPort,
		HTTPPort:          cfg.HTTPServerListenPort,
		ExampleHandlers:   handlers,
		Logger:            logger,
		UnaryInterceptors: unaryInterceptors(env),
	})
	if err != nil {
		return err
	}

	metricsServer := server.NewMetricsServer(logger, cfg.HTTPMetricsServerListenPort)

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { return srv.Serve(gctx, cfg.GRPCServerListenPort) })
	g.Go(srv.ServeHTTP)
	g.Go(metricsServer.ListenAndServe)
	g.Go(func() error { return bot.Run(gctx) })
	g.Go(func() error { return watchDatabase(gctx, logger, env.PGXPool, srv, cfg.ServiceName) })
	g.Go(func() error { return shutdown(gctx, logger, srv, metricsServer) })

	if err = g.Wait(); err != nil {
		return err
	}

	logger.Info("service has been shut down")

	return nil
}

func unaryInterceptors(env *box.Env) []grpc.UnaryServerInterceptor {
	cfg := env.Config

	unary := []grpc.UnaryServerInterceptor{
		interceptors.UnaryServerPanicsInterceptor(env.Logger, cfg.ServiceName),
		interceptors.UnaryServerMetricsInterceptor(cfg.ServiceName),
	}
	if env.TracingEnabled() {
		unary = append(unary, interceptors.UnaryServerTraceInterceptor(env.Tracer, cfg.ServiceName))
	}

	unary = append(unary, interceptors.UnaryServerLogInterceptor(env.Logger, cfg.Debug))

	if env.Auth != nil {
		unary = append(unary, interceptors.UnaryServerAuthInterceptor(env.Auth,
			exampleservergrpc.ExampleService_ServiceName_FullMethodName,
		))
	}

	return unary
}

func newExampleHandlers(ctx context.Context, env *box.Env) (*rpcexample.Handlers, error) {
	exampleService, err := svcexample.NewService(ctx, env.Config.ServiceName, repoexample.NewPostgres(env.PGXPool))
	if err != nil {
		return nil, fmt.Errorf("example service | %w", err)
	}

	return &rpcexample.Handlers{
		Service: services.SvcLayer{ExampleService: exampleService},
	}, nil
}

func newTelegramBot(env *box.Env) (*telegram.Bot, error) {
	cfg := env.Config
	if cfg.TelegramToken == "" {
		return nil, nil
	}

	return telegram.New(env.Logger, cfg.TelegramToken, cfg.TelegramPollTimeout, cfg.TelegramAllowedChatIDs)
}

// Only the readiness probe checks serviceName: a lost database drains the pod instead of restarting it.
func watchDatabase(ctx context.Context, logger *log.Zap, pool *pgxpool.Pool, srv *server.Server, serviceName string) error {
	ticker := time.NewTicker(readinessInterval)
	defer ticker.Stop()

	ready := true
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}

		err := ping(ctx, pool)
		if (err == nil) == ready {
			continue
		}
		ready = err == nil

		if ready {
			logger.Info("database is reachable again, serving")
		} else {
			logger.Error("database is unreachable, not serving", zap.Error(err))
		}
		srv.SetServing(serviceName, ready)
	}
}

func ping(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, readinessTimeout)
	defer cancel()

	return pool.Ping(ctx)
}

func shutdown(ctx context.Context, logger *log.Zap, srv *server.Server, metricsServer *server.MetricsServer) error {
	<-ctx.Done()
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	srv.Shutdown(shutdownCtx)

	return metricsServer.Shutdown(shutdownCtx)
}

func closeEnv(env *box.Env) {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := env.Close(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "close:", err)
	}
}
