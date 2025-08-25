package logger

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/getsentry/sentry-go"
	sentryslog "github.com/getsentry/sentry-go/slog"
)

var (
	globalLogger *Logger
	once         sync.Once
)

func GetLogger() *Logger {
	return globalLogger
}

type MultiHandler struct {
	handlers []slog.Handler
}

func (m *MultiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, h := range m.handlers {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (m *MultiHandler) Handle(ctx context.Context, r slog.Record) error {
	var err error
	for _, h := range m.handlers {
		if e := h.Handle(ctx, r); e != nil {
			err = e
		}
	}
	return err
}

func (m *MultiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	hs := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		hs[i] = h.WithAttrs(attrs)
	}
	return &MultiHandler{handlers: hs}
}

func (m *MultiHandler) WithGroup(name string) slog.Handler {
	hs := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		hs[i] = h.WithGroup(name)
	}
	return &MultiHandler{handlers: hs}
}

func NewLogger(cfg LogConfig) *Logger {
	var logLevel = new(slog.LevelVar)

	var sentryHandler slog.Handler
	if cfg.SentryURL != "" {
		if err := sentry.Init(sentry.ClientOptions{
			Dsn:              cfg.SentryURL,
			TracesSampleRate: 1.0,
		}); err != nil {
			slog.Error("Sentry initialization failed", "error", err)
		}
		ctx := context.Background()
		sentryHandler = sentryslog.Option{
			EventLevel: []slog.Level{slog.LevelError},
		}.NewSentryHandler(ctx)
	}

	handlers := []slog.Handler{createHandler(cfg, logLevel)}
	if sentryHandler != nil {
		handlers = append(handlers, sentryHandler)
	}
	multiHandler := &MultiHandler{handlers: handlers}

	once.Do(func() {
		globalLogger = &Logger{
			Logger: slog.New(multiHandler),
			level:  logLevel,
		}
		globalLogger.SetLevel(cfg.Level)
		slog.SetDefault(globalLogger.Logger)
	})

	return globalLogger
}

func (l *Logger) SetLevel(level string) {
	level = strings.ToLower(level)
	switch level {
	case "error":
		l.level.Set(slog.LevelError)
	case "debug":
		l.level.Set(slog.LevelDebug)
	case "warn":
		l.level.Set(slog.LevelWarn)
	case "info":
		l.level.Set(slog.LevelInfo)
	default:
		l.level.Set(slog.LevelInfo)
	}
}

func createHandler(cfg LogConfig, level *slog.LevelVar) slog.Handler {
	opts := &slog.HandlerOptions{
		Level:     level,
		AddSource: true,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if cfg.Format == "JSON" {
				switch a.Key {
				case slog.TimeKey:
					return slog.String(slog.TimeKey, time.Now().Format(time.DateTime))
				default:
					return a
				}
			}
			switch a.Key {
			case slog.TimeKey:
				return slog.String("time", time.Now().Format(time.DateTime))
			case slog.LevelKey:
				return slog.Attr{
					Key:   "level",
					Value: slog.StringValue(colorizeLevel(a.Value.Any().(slog.Level))),
				}
			case slog.SourceKey:
				source := a.Value.Any().(*slog.Source)
				trimmed := trimSourcePath(source.File)
				return slog.String("source", fmt.Sprintf("%s:%d", trimmed, source.Line))
			case slog.MessageKey:
				return slog.String("msg", "\033[1m"+a.Value.String()+"\033[0m")
			}
			return a
		},
	}

	if cfg.Format == "JSON" {
		return slog.NewJSONHandler(os.Stdout, opts)
	}

	// Custom text handler for pretty output
	return &prettyTextHandler{
		Handler: slog.NewTextHandler(os.Stdout, opts),
	}
}

func colorizeLevel(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "\033[31mERROR\033[0m" // Red
	case level >= slog.LevelWarn:
		return "\033[33mWARN \033[0m" // Yellow
	case level >= slog.LevelInfo:
		return "\033[32mINFO \033[0m" // Green
	default:
		return "\033[95mDEBUG\033[0m" // Light Magenta
	}
}

func trimSourcePath(path string) string {
	dir := filepath.Dir(path)
	baseDir := filepath.Base(dir)
	file := filepath.Base(path)
	return fmt.Sprintf("%s/%s", baseDir, file)
}

func (h *prettyTextHandler) Handle(ctx context.Context, r slog.Record) error {
	fmt.Printf("%s %s %s\n",
		r.Time.Format(time.DateTime),
		colorizeLevel(r.Level),
		"\033[1m"+r.Message+"\033[0m", // Bold message
	)

	r.Attrs(func(a slog.Attr) bool {
		key := a.Key
		value := a.Value
		if value.Any() != nil && isStruct(value.Any()) {
			fmt.Printf("  ├─ \033[33m%s\033[0m:\n", key)
			handleStruct(value.Any())
		} else if key == "source" {
			fmt.Printf("  └─ \033[90m%s\033[0m\n", value.String())
		} else {
			if isSensitiveKey(key) {
				value = slog.StringValue("******")
			}
			fmt.Printf("  ├─ \033[33m%s\033[0m=%v\n", key, value.Any())
		}
		return true
	})
	return nil
}

func isStruct(v any) bool {
	val := reflect.ValueOf(v)
	return val.Kind() == reflect.Struct
}

func handleStruct(v any) {
	val := reflect.ValueOf(v)

	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}

	typ := val.Type()

	for i := 0; i < val.NumField(); i++ {
		field := typ.Field(i)
		fieldValue := val.Field(i)

		fieldName := field.Name
		var fieldOutput any

		if fieldValue.CanInterface() {
			fieldOutput = fieldValue.Interface()
		} else {
			fieldOutput = "[unexported]"
		}

		if isSensitiveKey(strings.ToLower(fieldName)) {
			fieldOutput = "******"
		}

		fmt.Printf("    ├─ \033[33m%s\033[0m=%v\n", fieldName, fieldOutput)
	}
}

func isSensitiveKey(key string) bool {
	sensitiveKeys := []string{
		"password", "token", "key", "secret", "authorization", "login", "username",
	}
	for _, sensitive := range sensitiveKeys {
		if strings.Contains(strings.ToLower(key), sensitive) {
			return true
		}
	}
	return false
}
