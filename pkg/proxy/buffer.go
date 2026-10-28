package proxy

// lineBuffer turns raw terminal input into submitted command lines. It mirrors
// the keys that edit or abandon the current line and ignores terminal escape
// sequences, including bracketed-paste markers split across chunks.
type lineBuffer struct {
	line  []byte
	state byte
}

const (
	escNone  byte = 0
	escStart byte = 'e'
	escCSI   byte = '['
	escOSC   byte = ']'
	escStr   byte = 's'
	escSS3   byte = 'o'
)

// feed consumes a chunk and returns the lines completed in it. A chunk may
// split a line or hold several; state carries across calls.
func (b *lineBuffer) feed(msg []byte) []string {
	var out []string

	for _, c := range msg {
		if b.state != escNone {
			if c == '\r' || c == '\n' {
				b.reset()
				out = appendLine(out, string(b.line))
				b.line = b.line[:0]
				continue
			}
			b.skip(c)
			continue
		}

		switch c {
		case '\r', '\n':
			out = appendLine(out, string(b.line))
			b.line = b.line[:0]
		case 0x03, 0x15: // Ctrl+C, Ctrl+U: abandon the line
			b.line = b.line[:0]
		case 0x17: // Ctrl+W: delete the previous word
			b.line = trimWord(b.line)
		case 0x7f, 0x08: // backspace
			if len(b.line) > 0 {
				b.line = b.line[:len(b.line)-1]
			}
		case 0x1b:
			b.state = escStart
		default:
			b.line = append(b.line, c)
		}
	}

	return out
}

func appendLine(out []string, line string) []string {
	if s := cleanup(line); s != "" {
		return append(out, s)
	}
	return out
}

func (b *lineBuffer) reset() { b.state = escNone }

func (b *lineBuffer) skip(c byte) {
	switch b.state {
	case escStart:
		switch c {
		case '[':
			b.state = escCSI
		case ']':
			b.state = escOSC
		case 'O':
			b.state = escSS3
		case 'P', '^', '_':
			b.state = escStr
		default:
			b.reset()
		}
	case escCSI, escSS3:
		// Final byte of a control sequence.
		if c >= 0x40 && c <= 0x7e {
			b.reset()
		}
	case escOSC, escStr:
		if c == 0x07 { // BEL ends OSC
			b.reset()
			return
		}
		if c == 0x1b {
			b.state = escStart // possible ST: ESC \
		}
	}
}
