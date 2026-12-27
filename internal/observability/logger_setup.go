package observability

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/contrib/bridges/otelslog"
)

type Logger struct{}

func LoggerNew(serviceName string) *slog.Logger {
	// Forces to take all the LevelTypes and also points to the OTel API
	logger := otelslog.NewLogger(serviceName)
	slog.SetDefault(logger)
	return logger
}

func SetLogger(ctx context.Context, log *slog.Logger) context.Context {
	// The key to fetch it will be "Logger{}"
	return context.WithValue(ctx, Logger{}, log)
}

func GetLogger(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(Logger{}).(*slog.Logger); ok {
		return logger
	}
	return slog.Default()
}
