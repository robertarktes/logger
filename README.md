# Logger

`logger` is a simple logging library. The library supports asynchronous log writing and various logging levels: `Info`, `Debug`, `Warning`.

## Installation:

   ```bash
   go get github.com/robertarktes/logger
   ```

## Usage example:
   ```golang
package main

import (
    "context"
    "log/slog"
    "strings"

    "github.com/robertarktes/logger/logger"
)

func main() {
    // 1. Logger configuration
    loggerCfg := logger.LogConfig{
        Level:     "debug", // possible values: "error", "warn", "info", "debug"
        Format:    "text",  // "text" or "JSON"
        SentryURL: "",      // DSN for Sentry, leave empty to disable
    }

    // 2. Initialize logger (Sentry handler for slog is connected internally if DSN is provided)
    logger.NewLogger(loggerCfg)

    // 3. Get global logger
    log := logger.GetLogger()

    // 4. Make it the default logger for slog
    slog.SetDefault(log.Logger)

    // 5. Examples
    if strings.ToLower(loggerCfg.Level) == "debug" {
        log.Debug("Debug information", "key", "value")
    }

    log.Info("INFO level message", "exampleKey", "exampleValue")

    // Error without context — will go to Sentry if DSN is provided
    log.Error("Error message", "errorDetail", "some error info")

    // Error with context — use slog methods with context
    ctx := context.WithValue(context.Background(), "trace_id", "abc-123")
    ctx = context.WithValue(ctx, "user_id", "user-456")
    ctx = context.WithValue(ctx, "environment", "dev")
    log.Logger.ErrorContext(ctx, "Error with context", "code", "E_TEST")
}
```

### Sentry Integration
- Simply specify `SentryURL` (DSN) in `LogConfig`. Logs with Error level and above will be sent to Sentry.
- To pass context (e.g., `trace_id`, `user_id`, `environment`), use `slog.*Context(ctx, ...)` methods.
- All fields added through `With` or as key-value pairs will appear in Sentry as extras/tags.

Minimal configuration:
```golang
logger.NewLogger(logger.LogConfig{
    Level:     "info",
    Format:    "text",
    SentryURL: "<your DSN>",
})
```