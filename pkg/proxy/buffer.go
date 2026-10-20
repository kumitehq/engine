package proxy

// lineBuffer reconstructs the command lines a user types from raw terminal
// input. The tty delivers bytes exactly as typed, so this mirrors the editing
// keys that change the line (backspace, Ctrl+W) and the ones that abandon it
// (Ctrl+C, Ctrl+U).
type lineBuffer struct{ line []byte }

// feed consumes a chunk of input and returns the command lines completed in
// it. A chunk may split a line or hold several; state carries across calls.
func (b *lineBuffer) feed(msg []byte) []string {
	var out []string

	for _, c := range msg {
		switch c {
		case '\r', '\n':
			if s := cleanup(string(b.line)); s != "" {
				out = append(out, s)
			}
			b.line = b.line[:0]
		case 0x03, 0x15: // Ctrl+C, Ctrl+U: abandon the line
			b.line = b.line[:0]
		case 0x17: // Ctrl+W: delete the previous word
			b.line = trimWord(b.line)
		case 0x7f, 0x08: // backspace
			if len(b.line) > 0 {
				b.line = b.line[:len(b.line)-1]
			}
		default:
			b.line = append(b.line, c)
		}
	}

	return out
}
