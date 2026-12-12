package log

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type Zap struct {
	logger *zap.Logger
}

func NewZap(debug bool) *Zap {
	level := zap.InfoLevel
	if debug {
		level = zap.DebugLevel
	}

	encoderCfg := zapcore.EncoderConfig{
		MessageKey:  "_m",
		NameKey:     "logger",
		LevelKey:    "_l",
		EncodeLevel: zapcore.LowercaseLevelEncoder,
		TimeKey:     "_t",
		EncodeTime:  zapcore.ISO8601TimeEncoder,
	}

	return &Zap{
		logger: zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(encoderCfg), zapcore.Lock(os.Stdout), level)),
	}
}

func (z *Zap) Debug(msg string, fields ...zap.Field) {
	z.logger.Debug(msg, fields...)
}

func (z *Zap) Info(msg string, fields ...zap.Field) {
	z.logger.Info(msg, fields...)
}

func (z *Zap) Warn(msg string, fields ...zap.Field) {
	z.logger.Warn(msg, fields...)
}

func (z *Zap) Error(msg string, fields ...zap.Field) {
	z.logger.Error(msg, fields...)
}

func (z *Zap) With(fields ...zap.Field) *Zap {
	return &Zap{logger: z.logger.With(fields...)}
}

func (z *Zap) Close() error {
	if err := z.logger.Sync(); err != nil && !isSyncInvalidError(err) {
		return fmt.Errorf("sync logger | %w", err)
	}

	return nil
}

func isSyncInvalidError(err error) bool {
	var pathErr *os.PathError

	return errors.As(err, &pathErr) && (errors.Is(pathErr.Err, syscall.ENOTTY) || errors.Is(pathErr.Err, syscall.EINVAL))
}
