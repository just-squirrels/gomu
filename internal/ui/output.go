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

type outputSegment struct {
	text   string
	server bool
}

type outputBuffer struct {
	segments  []outputSegment
	length    int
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
	b.append(cleaned.String(), true)
	b.limit()
}

func (b *outputBuffer) WriteLocal(text string) {
	if b.length > 0 && !strings.HasSuffix(b.segments[len(b.segments)-1].text, "\n") {
		b.append("\n", b.segments[len(b.segments)-1].server)
	}
	b.append(text, false)
	if b.length == 0 || !strings.HasSuffix(b.segments[len(b.segments)-1].text, "\n") {
		b.append("\n", false)
	}
	b.pendingCR = false
	b.limit()
}

func (b *outputBuffer) Clear() {
	b.segments = nil
	b.length = 0
	b.sequence = nil
	b.pendingCR = false
	b.mode = outputText
}

func (b *outputBuffer) Render(highlights *highlighter) string {
	var rendered strings.Builder
	rendered.Grow(b.length)
	for _, segment := range b.segments {
		if segment.server && highlights != nil {
			rendered.WriteString(highlights.Apply(segment.text))
		} else {
			rendered.WriteString(segment.text)
		}
	}
	return rendered.String()
}

func (b *outputBuffer) append(text string, server bool) {
	if text == "" {
		return
	}
	if len(b.segments) > 0 && b.segments[len(b.segments)-1].server == server {
		b.segments[len(b.segments)-1].text += text
	} else {
		b.segments = append(b.segments, outputSegment{text: text, server: server})
	}
	b.length += len(text)
}

func (b *outputBuffer) limit() {
	if b.length <= maxOutputBytes {
		return
	}
	start := b.length - maxOutputBytes
	for len(b.segments) > 0 && start >= len(b.segments[0].text) {
		start -= len(b.segments[0].text)
		b.length -= len(b.segments[0].text)
		b.segments = b.segments[1:]
	}
	if start == 0 {
		return
	}
	segment := &b.segments[0]
	cut := start
	if newline := strings.IndexByte(segment.text[start:], '\n'); newline >= 0 {
		cut = start + newline + 1
	}
	segment.text = segment.text[cut:]
	b.length -= cut
	if segment.text == "" {
		b.segments = b.segments[1:]
	}
}
