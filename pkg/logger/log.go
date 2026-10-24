package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/tjblackheart/kumite-engine/pkg/env"
)

var isDev = env.IsDevelopment()

type proxyWriter struct{ dest io.Writer }

func (p *proxyWriter) Write(b []byte) (n int, err error) {
	return p.dest.Write(b)
}

type Logger struct {
	*slog.Logger
	writer *proxyWriter
}

func New(pkg string) *Logger {
	level := slog.LevelInfo
	if isDev {
		level = slog.LevelDebug
	}

	opts := &slog.HandlerOptions{Level: level}
	pwr := &proxyWriter{dest: os.Stdout}
	hnd := slog.NewTextHandler(pwr, opts)

	logger := &Logger{
		Logger: slog.New(hnd).With("pkg", pkg),
		writer: pwr,
	}

	slog.SetDefault(logger.Logger)

	return logger
}

func (log *Logger) SetOutput(w io.Writer) {
	log.writer.dest = w
}

func (log *Logger) Errorf(format string, args ...any) {
	log.Error(fmt.Sprintf(format, args...))
}

func (log *Logger) Warnf(format string, args ...any) {
	log.Warn(fmt.Sprintf(format, args...))
}

func (log *Logger) Infof(format string, args ...any) {
	log.Info(fmt.Sprintf(format, args...))
}

func (log *Logger) Debugf(format string, args ...any) {
	if !log.Enabled(context.Background(), slog.LevelDebug) {
		return
	}
	log.Debug(fmt.Sprintf(format, args...))
}

func (log *Logger) Fatalf(format string, args ...any) {
	log.Error(fmt.Sprintf(format, args...))
	os.Exit(1)
}
