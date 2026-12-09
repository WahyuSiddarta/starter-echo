package logging

import (
	"math/rand/v2"
	"os"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"starter-echo/internal/config"
)

// New creates a Zap JSON logger that writes to stdout.
func New(settings config.Logging) *zap.Logger {
	encoder := zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig())
	core := zapcore.NewCore(encoder, zapcore.Lock(os.Stdout), settings.Level)
	return zap.New(samplingCore{Core: core, percent: settings.SamplePercent})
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
