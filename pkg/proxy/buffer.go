package proxy

// lineBuffer turns raw terminal input into submitted command lines. It
// mirrors the keys that edit or abandon the current line.
type lineBuffer struct{ line []byte }

// feed consumes a chunk and returns the lines completed in it. A chunk may
// split a line or hold several; state carries across calls.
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
