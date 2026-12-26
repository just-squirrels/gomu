package ui

import "strings"

const maxOutputBytes = 1024 * 1024

type outputMode int

const (
	outputText outputMode = iota
	outputEscape
	outputCSI
	outputOSC
	outputOSCEscape
)

type outputBuffer struct {
	text      string
	mode      outputMode
	sequence  []byte
	pendingCR bool
}

func (b *outputBuffer) WriteServer(data []byte) {
	var cleaned strings.Builder
	cleaned.Grow(len(data))
	for _, value := range data {
		switch b.mode {
		case outputText:
			switch value {
			case 0x1b:
				b.pendingCR = false
				b.mode = outputEscape
			case '\r':
				cleaned.WriteByte('\n')
				b.pendingCR = true
			case '\n':
				if !b.pendingCR {
					cleaned.WriteByte(value)
				}
				b.pendingCR = false
			case 0, '\a', '\b':
				b.pendingCR = false
			default:
				if value >= 32 || value == '\t' {
					cleaned.WriteByte(value)
				}
				b.pendingCR = false
			}
		case outputEscape:
			switch value {
			case '[':
				b.sequence = append(b.sequence[:0], 0x1b, '[')
				b.mode = outputCSI
			case ']':
				b.mode = outputOSC
			default:
				b.mode = outputText
			}
		case outputCSI:
			b.sequence = append(b.sequence, value)
			if value >= 0x40 && value <= 0x7e {
				if value == 'm' && len(b.sequence) <= 128 {
					cleaned.Write(b.sequence)
				}
				b.sequence = b.sequence[:0]
				b.mode = outputText
			} else if len(b.sequence) > 128 || value < 0x20 {
				b.sequence = b.sequence[:0]
				b.mode = outputText
			}
		case outputOSC:
			switch value {
			case '\a':
				b.mode = outputText
			case 0x1b:
				b.mode = outputOSCEscape
			}
		case outputOSCEscape:
			if value == '\\' {
				b.mode = outputText
			} else if value != 0x1b {
				b.mode = outputOSC
			}
		}
	}
	b.text += cleaned.String()
	b.limit()
}

func (b *outputBuffer) WriteLocal(text string) {
	if b.text != "" && !strings.HasSuffix(b.text, "\n") {
		b.text += "\n"
	}
	b.text += text
	if !strings.HasSuffix(b.text, "\n") {
		b.text += "\n"
	}
	b.pendingCR = false
	b.limit()
}

func (b *outputBuffer) Clear() {
	b.text = ""
	b.sequence = nil
	b.pendingCR = false
	b.mode = outputText
}

func (b *outputBuffer) String() string {
	return b.text
}

func (b *outputBuffer) limit() {
	if len(b.text) <= maxOutputBytes {
		return
	}
	start := len(b.text) - maxOutputBytes
	if newline := strings.IndexByte(b.text[start:], '\n'); newline >= 0 {
		b.text = b.text[start+newline+1:]
	} else {
		b.text = b.text[start:]
	}
}
