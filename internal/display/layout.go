package display

import "strings"

const visibleLines = 2

// layoutLines uses rendered widths, not character counts. Like tblogin, a
// one- or two-word message gets one word per line. Longer messages are packed
// greedily. An overwide word is split at rune boundaries to avoid losing text.
func layoutLines(text string, width float32, measure func(string) float32) []string {
	words := strings.Fields(text)
	var lines []string
	line := ""
	for _, word := range words {
		if len(words) > visibleLines && line != "" && measure(line+" "+word) <= width {
			line += " " + word
			continue
		}
		if line != "" {
			lines = append(lines, line)
			line = ""
		}
		for _, r := range word {
			next := line + string(r)
			if line != "" && measure(next) > width {
				lines = append(lines, line)
				line = ""
			}
			line += string(r)
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
