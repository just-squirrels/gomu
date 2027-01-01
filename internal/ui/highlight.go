package ui

import (
	"regexp"
	"strings"

	"gomu/internal/config"

	"github.com/charmbracelet/lipgloss"
)

type compiledHighlight struct {
	pattern   *regexp.Regexp
	style     lipgloss.Style
	wholeLine bool
}

type highlighter struct {
	rules []compiledHighlight
}

func newHighlighter(highlights []config.Highlight) *highlighter {
	var rules []compiledHighlight
	for _, highlight := range highlights {
		pattern, err := regexp.Compile(highlight.Pattern)
		if err != nil {
			continue
		}
		style := lipgloss.NewStyle().
			Bold(highlight.Style.Bold).
			Italic(highlight.Style.Italic).
			Underline(highlight.Style.Underline)
		if highlight.Style.Foreground != "" {
			style = style.Foreground(highlightColor(highlight.Style.Foreground))
		}
		if highlight.Style.Background != "" {
			style = style.Background(highlightColor(highlight.Style.Background))
		}
		rules = append(rules, compiledHighlight{
			pattern: pattern, style: style, wholeLine: highlight.WholeLine,
		})
	}
	if len(rules) == 0 {
		return nil
	}
	return &highlighter{rules: rules}
}

func (h *highlighter) Apply(text string) string {
	lines := strings.Split(text, "\n")
	for index, line := range lines {
		for _, rule := range h.rules {
			line = applyHighlight(line, rule)
		}
		lines[index] = line
	}
	return strings.Join(lines, "\n")
}

func applyHighlight(line string, rule compiledHighlight) string {
	plain, offsets := visibleText(line)
	if rule.wholeLine {
		if line != "" && rule.pattern.MatchString(plain) {
			return rule.style.Render(line)
		}
		return line
	}
	matches := rule.pattern.FindAllStringIndex(plain, -1)
	for index := len(matches) - 1; index >= 0; index-- {
		match := matches[index]
		if match[0] == match[1] {
			continue
		}
		start := offsets[match[0]]
		end := offsets[match[1]]
		line = line[:start] + rule.style.Render(line[start:end]) + line[end:]
	}
	return line
}

func visibleText(line string) (string, []int) {
	var plain strings.Builder
	plain.Grow(len(line))
	offsets := make([]int, 0, len(line)+1)
	for index := 0; index < len(line); {
		if line[index] == 0x1b && index+1 < len(line) && line[index+1] == '[' {
			end := index + 2
			for end < len(line) && (line[end] < 0x40 || line[end] > 0x7e) {
				end++
			}
			if end < len(line) {
				index = end + 1
				continue
			}
		}
		plain.WriteByte(line[index])
		offsets = append(offsets, index)
		index++
	}
	offsets = append(offsets, len(line))
	return plain.String(), offsets
}

var highlightColors = map[string]lipgloss.Color{
	"black":   lipgloss.Color("#000000"),
	"red":     lipgloss.Color("#FF0000"),
	"green":   lipgloss.Color("#00FF00"),
	"yellow":  lipgloss.Color("#FFFF00"),
	"blue":    lipgloss.Color("#0000FF"),
	"magenta": lipgloss.Color("#FF00FF"),
	"cyan":    lipgloss.Color("#00FFFF"),
	"white":   lipgloss.Color("#FFFFFF"),
	"pink":    lipgloss.Color("#FFC0CB"),
	"purple":  lipgloss.Color("#A855F7"),
	"orange":  lipgloss.Color("#FFA500"),
	"gray":    lipgloss.Color("#808080"),
	"grey":    lipgloss.Color("#808080"),
}

func highlightColor(value string) lipgloss.Color {
	color, exists := highlightColors[strings.ToLower(value)]
	if exists {
		return color
	}
	return lipgloss.Color(value)
}
