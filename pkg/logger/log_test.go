package logger

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestLogger(t *testing.T) {
	var buf bytes.Buffer
	log := New("test", WithLevel(slog.LevelDebug))
	log.SetOutput(&buf)

	log.Infof("hello %s", "world")
	if !strings.Contains(buf.String(), "hello world") {
		t.Errorf("Infof output missing message: %q", buf.String())
	}
	buf.Reset()

	log.Warnf("warn %d", 1)
	if !strings.Contains(buf.String(), "warn 1") {
		t.Errorf("Warnf output missing message: %q", buf.String())
	}
	buf.Reset()

	log.Errorf("err %s", "x")
	if !strings.Contains(buf.String(), "err x") {
		t.Errorf("Errorf output missing message: %q", buf.String())
	}
	buf.Reset()

	// WithSource must add source info stripped to its basename (no directory).
	src := New("test", WithSource(), WithLevel(slog.LevelDebug))
	src.SetOutput(&buf)
	src.Infof("with source")
	if !strings.Contains(buf.String(), "source=log.go") {
		t.Errorf("expected basename source in output: %q", buf.String())
	}
	if strings.Contains(buf.String(), "/log.go") {
		t.Errorf("source should be a basename, got directory path: %q", buf.String())
	}
	buf.Reset()

	// proxyWriter forwards verbatim to its destination.
	var dest bytes.Buffer
	pw := &proxyWriter{dest: &dest}
	n, err := pw.Write([]byte("abc"))
	if err != nil {
		t.Fatalf("proxyWriter.Write: %v", err)
	}
	if n != 3 || dest.String() != "abc" {
		t.Errorf("proxyWriter.Write forwarded %q (%d bytes), want %q", dest.String(), n, "abc")
	}
}
