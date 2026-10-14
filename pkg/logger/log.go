package logger

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

type proxyWriter struct {
	dest io.Writer
}

func (p *proxyWriter) Write(b []byte) (n int, err error) {
	return p.dest.Write(b)
}

//

type Logger struct {
	*slog.Logger
	writer *proxyWriter
}

func New(pkg string, opt ...Option) *Logger {
	opts := &slog.HandlerOptions{
		Level: slog.LevelInfo,
		ReplaceAttr: func(groups []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.SourceKey {
				src, _ := attr.Value.Any().(*slog.Source)
				src.File = filepath.Base(src.File)
				return slog.Any(attr.Key, src)
			}
			return attr
		},
	}

	for _, o := range opt {
		o(opts)
	}

	pw := &proxyWriter{dest: os.Stdout}
	hn := slog.NewTextHandler(pw, opts)
	log := &Logger{
		Logger: slog.New(hn).With("pkg", pkg),
		writer: pw,
	}

	slog.SetDefault(log.Logger)

	return log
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

func (log *Logger) Fatalf(format string, args ...any) {
	log.Error(fmt.Sprintf(format, args...))
	os.Exit(1)
}
