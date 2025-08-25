package logger

import "log/slog"

type LogConfig struct {
	Level     string
	Format    string
	SentryURL string
}

type Logger struct {
	*slog.Logger
	level *slog.LevelVar
}

type prettyTextHandler struct {
	slog.Handler
}
