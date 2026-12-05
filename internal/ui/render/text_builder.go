package render

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/layout"
)

type TextBuilder struct {
	dl      *DisplayContext
	lines   []placedLine
	runs    []placedRun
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

// placedRun is text written with StyledCells, kept apart from placedLine so
// lipgloss text doesn't carry a cell style.
type placedRun struct {
	x, y, width int
	text        string
	style       uv.Style
}

func (dl *DisplayContext) Text(x, y, z int) *TextBuilder {
	tb := &TextBuilder{
		dl: dl,
		x:  x,
		y:  y,
		z:  z,
	}
	if n := len(dl.runs); n > 0 {
		tb.runs = dl.runs[n-1]
		dl.runs = dl.runs[:n-1]
	}
	return tb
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

// StyledCells writes text as Styled(text, s.Lipgloss()) would, but drawn
// straight into cells rather than rendered by lipgloss and parsed back. Tabs
// become four spaces, as lipgloss renders them.
func (tb *TextBuilder) StyledCells(text string, s style.Style) *TextBuilder {
	if s.NeedsLipgloss() {
		return tb.add(text, s.Lipgloss(), nil)
	}
	cell := s.UV()
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			tb.row++
			tb.col = 0
		}
		line = strings.ReplaceAll(line, "\t", "    ")
		width := StringWidth(line)
		if width == 0 {
			continue
		}
		tb.runs = append(tb.runs, placedRun{x: tb.col, y: tb.row, width: width, text: line, style: cell})
		tb.col += width
		tb.width = max(tb.width, tb.col)
		tb.hasContent = true
	}
	return tb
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
	// Text never overlaps within a builder, so runs can follow the lines.
	for _, run := range tb.runs {
		tb.dl.AddCells(layout.Rect(tb.x+run.x, tb.y+run.y, run.width, 1), run.text, run.style, tb.z)
	}
	if cap(tb.runs) > 0 {
		tb.dl.runs = append(tb.dl.runs, tb.runs[:0])
		tb.runs = nil
	}
	for _, c := range tb.cursors {
		tb.dl.SetCursorAt(c.cursor, tb.x+c.x, tb.y+c.y)
	}
}
