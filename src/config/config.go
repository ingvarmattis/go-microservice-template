package config

import (
	"errors"
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
)

var ErrTelegramChats = errors.New("EXAMPLE_TELEGRAM_ALLOWED_CHAT_IDS is required when EXAMPLE_TELEGRAM_TOKEN is set")

type Config struct {
	Debug                       bool   `env:"EXAMPLE_DEBUG" envDefault:"false"`
	ServiceName                 string `env:"EXAMPLE_SERVICE_NAME" envDefault:"example"`
	GRPCServerListenPort        int    `env:"EXAMPLE_GRPC_SERVER_LISTEN_PORT" envDefault:"8000"`
	HTTPServerListenPort        int    `env:"EXAMPLE_HTTP_SERVER_LISTEN_PORT" envDefault:"8001"`
	HTTPMetricsServerListenPort int    `env:"EXAMPLE_HTTP_METRICS_SERVER_LISTEN_PORT" envDefault:"8002"`

	PostgresURL string `env:"EXAMPLE_POSTGRES_URL,required"`

	OpenTelemetryCollectorURL string `env:"EXAMPLE_OPENTELEMETRY_COLLECTOR_URL"`
	OpenTelemetryUseTLS       bool   `env:"EXAMPLE_OPENTELEMETRY_USE_TLS" envDefault:"false"`

	JWKSURL   string `env:"EXAMPLE_JWKS_URL"`
	JWTIssuer string `env:"EXAMPLE_JWT_ISSUER" envDefault:"user"`

	TelegramToken          string        `env:"EXAMPLE_TELEGRAM_TOKEN"`
	TelegramPollTimeout    time.Duration `env:"EXAMPLE_TELEGRAM_POLL_TIMEOUT" envDefault:"10s"`
	TelegramAllowedChatIDs []int64       `env:"EXAMPLE_TELEGRAM_ALLOWED_CHAT_IDS"`
}

func FromEnv() (*Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return nil, fmt.Errorf("parse environment | %w", err)
	}

	if cfg.TelegramToken != "" && len(cfg.TelegramAllowedChatIDs) == 0 {
		return nil, ErrTelegramChats
	}

	return &cfg, nil
}
