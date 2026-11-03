package handlers

import (
	"slices"
	"testing"
)

func TestCommandLines(t *testing.T) {
	raw := "ls -la\n\n cat app.pid \n./run.sh\n"
	got := commandLines(raw)
	want := []string{"ls -la", "cat app.pid", "./run.sh"}
	if !slices.Equal(got, want) {
		t.Errorf("commandLines = %v, want %v", got, want)
	}
}
