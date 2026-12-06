package style

import (
	"strings"
	"unicode"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Render is text in s as escape sequences, the same string lipgloss renders
// for s.Lipgloss(), for code that builds styled strings. Tabs become four
// spaces and the lines of multi-line text are padded to one width.
func (s Style) Render(text string) string {
	text = strings.ReplaceAll(text, "\t", "    ")
	if s.set == 0 {
		return text
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")

	cell := s.cell
	underline := cell.Underline != uv.UnderlineStyleNone
	strikethrough := cell.Attrs&uv.AttrStrikethrough != 0
	reverse := cell.Attrs&uv.AttrReverse != 0

	var te, teSpace, teWhitespace ansi.Style
	if cell.Attrs&uv.AttrBold != 0 {
		te = te.Bold()
	}
	if cell.Attrs&uv.AttrItalic != 0 {
		te = te.Italic(true)
	}
	if underline {
		te = te.Underline(true)
	}
	if reverse {
		teWhitespace = teWhitespace.Reverse(true)
		te = te.Reverse(true)
	}
	if cell.Attrs&uv.AttrBlink != 0 {
		te = te.Blink(true)
	}
	if cell.Attrs&uv.AttrFaint != 0 {
		te = te.Faint()
	}
	if cell.Fg != nil {
		te = te.ForegroundColor(cell.Fg)
		if reverse {
			teWhitespace = teWhitespace.ForegroundColor(cell.Fg)
		}
		if underline || strikethrough {
			teSpace = teSpace.ForegroundColor(cell.Fg)
		}
	}
	if cell.Bg != nil {
		te = te.BackgroundColor(cell.Bg)
		teWhitespace = teWhitespace.BackgroundColor(cell.Bg)
		if underline || strikethrough {
			teSpace = teSpace.BackgroundColor(cell.Bg)
		}
	}
	if cell.UnderlineColor != nil {
		te = te.UnderlineColor(cell.UnderlineColor)
		teWhitespace = teWhitespace.UnderlineColor(cell.UnderlineColor)
		if underline || strikethrough {
			teSpace = teSpace.UnderlineColor(cell.UnderlineColor)
		}
	}
	if underline {
		te = te.UnderlineStyle(cell.Underline)
		teSpace = teSpace.Underline(true)
	}
	if strikethrough {
		te = te.Strikethrough(true)
		teSpace = teSpace.Strikethrough(true)
	}

	lines := strings.Split(text, "\n")
	widest := 0
	for i, line := range lines {
		lines[i] = styledLine(line, te, teSpace, underline || strikethrough)
		widest = max(widest, ansi.StringWidth(lines[i]))
	}
	if len(lines) > 1 {
		for i, line := range lines {
			if short := widest - ansi.StringWidth(line); short > 0 {
				lines[i] = line + teWhitespace.Styled(strings.Repeat(" ", short))
			}
		}
	}
	return strings.Join(lines, "\n")
}

// styledLine styles line in te. Under underline or strikethrough, spaces take
// spaceStyle and escape sequences already in line pass through unstyled.
func styledLine(line string, te, spaceStyle ansi.Style, styleSpaces bool) string {
	if !styleSpaces {
		return te.Styled(line)
	}
	var b strings.Builder
	var state byte
	for len(line) > 0 {
		seq, width, n, newState := ansi.DecodeSequence(line, state, nil)
		if n == 0 {
			break
		}
		switch {
		case width == 0:
			b.WriteString(seq)
		case isSpace(seq):
			b.WriteString(spaceStyle.Styled(seq))
		default:
			b.WriteString(te.Styled(seq))
		}
		line = line[n:]
		state = newState
	}
	return b.String()
}

func isSpace(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return s != ""
}
