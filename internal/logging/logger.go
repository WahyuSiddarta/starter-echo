package logging

import (
	"log/slog"
	"math/rand/v2"
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"
	"go.uber.org/zap/zapcore"

	"starter-echo/internal/config"
)

// stdout is shared by every logger so their lines never interleave.
var stdout = zapcore.Lock(os.Stdout)

func jsonEncoder() zapcore.Encoder {
	return zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig())
}

// New creates a Zap JSON logger that writes to stdout.
func New(settings config.Logging) *zap.Logger {
	core := zapcore.NewCore(jsonEncoder(), stdout, settings.Level)
	return zap.New(samplingCore{Core: core, percent: settings.SamplePercent})
}

// NewSQL creates the logger for ant's statement logs when LOG_SQL is on. It
// writes the same JSON to stdout as New, named "sql", at debug level and
// without sampling, so every statement appears whatever LOG_LEVEL and
// LOG_SAMPLE_PERCENT say.
func NewSQL() *slog.Logger {
	core := zapcore.NewCore(jsonEncoder(), stdout, zapcore.DebugLevel)
	return slog.New(zapslog.NewHandler(core, zapslog.WithName("sql")))
}

type samplingCore struct {
	zapcore.Core
	percent int
}

func (c samplingCore) With(fields []zapcore.Field) zapcore.Core {
	c.Core = c.Core.With(fields)
	return c
}

func (c samplingCore) Check(entry zapcore.Entry, checked *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if entry.Level < zapcore.ErrorLevel && c.percent < 100 && rand.IntN(100) >= c.percent {
		return checked
	}
	return c.Core.Check(entry, checked)
}
