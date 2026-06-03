package config

import (
	"github.com/caarlos0/env/v11"
	"go.uber.org/zap/zapcore"
)

type LogLevel string

const (
	DebugLogLevel = "debug"
	InfoLogLevel  = "info"
	ErrorLogLevel = "error"
	// There are definitely more levels you could support but these are the main three.
)

type Config struct {
	ListenAddress string   `env:"LISTEN_ADDRESS" envDefault:"0.0.0.0"`
	HTTPPort      int      `env:"HTTP_PORT" envDefault:"8088"`
	GRPCPort      int      `env:"GRPC_PORT" envDefault:"50051"`
	LogLevel      LogLevel `env:"LOG_LEVEL" envDefault:"error"`

	ZapLogLevel zapcore.Level
}

func Parse() (*Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return nil, err
	}

	switch cfg.LogLevel {
	case "debug":
		cfg.ZapLogLevel = zapcore.DebugLevel
	case "info":
		cfg.ZapLogLevel = zapcore.InfoLevel
	default:
		cfg.ZapLogLevel = zapcore.ErrorLevel
	}

	return &cfg, nil
}
