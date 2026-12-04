package render

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/idursun/jjui/internal/ui/layout"
)

type TextBuilder struct {
	dl      *DisplayContext
	lines   []placedLine
	cursors []placedLine
	x       int
	y       int
	z       int

	// Where the next text goes, and the extent of what has been written.
	col        int
	row        int
	width      int
	hasContent bool
}

// placedLine is styled text, or a cursor, at its position in the builder.
type placedLine struct {
	x        int
	y        int
	width    int
	rendered string
	onClick  tea.Msg
	cursor   *tea.Cursor
}

func (dl *DisplayContext) Text(x, y, z int) *TextBuilder {
	return &TextBuilder{
		dl: dl,
		x:  x,
		y:  y,
		z:  z,
	}
}

func (tb *TextBuilder) Write(text string) *TextBuilder {
	return tb.add(text, lipgloss.Style{}, nil)
}

func (tb *TextBuilder) NewLine() *TextBuilder {
	return tb.add("\n", lipgloss.Style{}, nil)
}

func (tb *TextBuilder) Styled(text string, style lipgloss.Style) *TextBuilder {
	return tb.add(text, style, nil)
}

func (tb *TextBuilder) Clickable(text string, style lipgloss.Style, onClick tea.Msg) *TextBuilder {
	return tb.add(text, style, onClick)
}

func (tb *TextBuilder) add(text string, style lipgloss.Style, onClick tea.Msg) *TextBuilder {
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			tb.row++
			tb.col = 0
		}
		if line == "" {
			continue
		}
		rendered := style.Render(line)
		width := StringWidth(rendered)
		if width == 0 {
			continue
		}
		tb.lines = append(tb.lines, placedLine{x: tb.col, y: tb.row, width: width, rendered: rendered, onClick: onClick})
		tb.col += width
		tb.width = max(tb.width, tb.col)
		tb.hasContent = true
	}
	return tb
}

// Cursor places the frame cursor, offset by its own position, where the next
// text would be written.
func (tb *TextBuilder) Cursor(cursor *tea.Cursor) *TextBuilder {
	if cursor != nil {
		tb.cursors = append(tb.cursors, placedLine{x: tb.col, y: tb.row, cursor: cursor})
	}
	return tb
}

func (tb *TextBuilder) Measure() (int, int) {
	if !tb.hasContent {
		return 0, 0
	}
	return tb.width, tb.row + 1
}

func (tb *TextBuilder) Done() {
	for _, line := range tb.lines {
		rect := layout.Rect(tb.x+line.x, tb.y+line.y, line.width, 1)
		tb.dl.AddDraw(rect, line.rendered, tb.z)
		if line.onClick != nil {
			tb.dl.AddInteraction(rect, line.onClick, InteractionClick, tb.z)
		}
	}
	for _, c := range tb.cursors {
		tb.dl.SetCursorAt(c.cursor, tb.x+c.x, tb.y+c.y)
	}
}
