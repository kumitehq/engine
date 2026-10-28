package proxy

import (
	"reflect"
	"testing"
)

// feed is the whole point of lineBuffer: it must survive chunks the browser
// splits arbitrarily and turn raw tty bytes into the command lines a user ran.
func TestLineBufferFeed(t *testing.T) {
	tests := []struct {
		name string
		msgs []string
		want []string
	}{
		{
			name: "simple line",
			msgs: []string{"ls -la\r"},
			want: []string{"ls -la"},
		},
		{
			name: "line split across chunks",
			msgs: []string{"mk", "dir notes", "\r"},
			want: []string{"mkdir notes"},
		},
		{
			name: "several lines in one chunk",
			msgs: []string{"pwd\nls\r"},
			want: []string{"pwd", "ls"},
		},
		{
			name: "paste with carriage returns",
			msgs: []string{"cp a b\rrm c\r"},
			want: []string{"cp a b", "rm c"},
		},
		{
			name: "backspace edits the line",
			msgs: []string{"lss\x7f\r"},
			want: []string{"ls"},
		},
		{
			name: "tab is stripped, completion prefix kept",
			msgs: []string{"cat /etc/pas\t\r"},
			want: []string{"cat /etc/pas"},
		},
		{
			name: "ctrl-c abandons the line",
			msgs: []string{"grep foo\x03ls\r"},
			want: []string{"ls"},
		},
		{
			name: "ctrl-u abandons the line",
			msgs: []string{"wc -l\x15pwd\r"},
			want: []string{"pwd"},
		},
		{
			name: "ctrl-w deletes the previous word",
			msgs: []string{"cp a b\x17\r"},
			want: []string{"cp a"},
		},
		{
			name: "escape-only line emits nothing",
			msgs: []string{"\x1b[A\r"},
			want: nil,
		},
		{
			name: "empty enter emits nothing",
			msgs: []string{"\r\n\r"},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b lineBuffer

			var got []string
			for _, m := range tt.msgs {
				got = append(got, b.feed([]byte(m))...)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("feed = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCleanup(t *testing.T) {
	// ANSI colours and other control bytes never reach the captured line.
	for _, tt := range []struct{ in, want string }{
		{"\x1b[31mred\x1b[0m", "red"},
		{"a\tb", "ab"},
		{"\x1b]0;title\x07ls", "ls"},
	} {
		if got := cleanup(tt.in); got != tt.want {
			t.Errorf("cleanup(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestLineBufferIgnoresEscapeSequences(t *testing.T) {
	var b lineBuffer

	// Bracketed paste split across chunks, plus colour and OSC sequences.
	msgs := []string{
		"cat fi\x1b[20",
		"0~le\x1b[20",
		"1~\r",
		"echo \x1b[3",
		"1mred\x1b[0m\r",
		"printf x\x1b]0;title",
		"\x07y\r",
	}
	var got []string
	for _, m := range msgs {
		got = append(got, b.feed([]byte(m))...)
	}

	want := []string{"cat file", "echo red", "printf xy"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("feed = %q, want %q", got, want)
	}
}
