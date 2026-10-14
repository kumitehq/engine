package logger

import "log/slog"

type Option func(*slog.HandlerOptions)

func WithSource() Option {
	return func(opts *slog.HandlerOptions) {
		opts.AddSource = true
	}
}

func WithLevel(level slog.Level) Option {
	return func(opts *slog.HandlerOptions) {
		opts.Level = level
	}
}
