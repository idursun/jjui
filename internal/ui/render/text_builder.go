package render

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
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
	clip    *layout.Rectangle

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

// placedRun is text written with Styled, kept apart from placedLine so
// lipgloss text doesn't carry a cell style.
type placedRun struct {
	x, y, width int
	text        string
	style       uv.Style
	onClick     tea.Msg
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

// Styled writes text in s, drawn straight into cells rather than rendered
// by lipgloss and parsed back, as StyledLipgloss(text, s.Lipgloss()) would
// draw it. Tabs become four spaces, as lipgloss renders them.
func (tb *TextBuilder) Styled(text string, s style.Style) *TextBuilder {
	return tb.cells(text, s, nil)
}

// StyledLipgloss writes text rendered by lipgloss, for styles that pad,
// size or otherwise lay out the text.
func (tb *TextBuilder) StyledLipgloss(text string, style lipgloss.Style) *TextBuilder {
	return tb.add(text, style, nil)
}

// Clickable writes text as Styled does and sends onClick when it is clicked.
func (tb *TextBuilder) Clickable(text string, s style.Style, onClick tea.Msg) *TextBuilder {
	return tb.cells(text, s, onClick)
}

// ClickableLipgloss writes text as StyledLipgloss does and sends onClick
// when it is clicked.
func (tb *TextBuilder) ClickableLipgloss(text string, style lipgloss.Style, onClick tea.Msg) *TextBuilder {
	return tb.add(text, style, onClick)
}

func (tb *TextBuilder) cells(text string, s style.Style, onClick tea.Msg) *TextBuilder {
	if s.NeedsLipgloss() {
		return tb.add(text, s.Lipgloss(), onClick)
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
		tb.runs = append(tb.runs, placedRun{x: tb.col, y: tb.row, width: width, text: line, style: cell, onClick: onClick})
		tb.col += width
		tb.width = max(tb.width, tb.col)
		tb.hasContent = true
	}
	return tb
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

// Clip keeps the text inside rect: what falls outside it isn't drawn.
func (tb *TextBuilder) Clip(rect layout.Rectangle) *TextBuilder {
	tb.clip = &rect
	return tb
}

// clipped cuts text, which starts at rect, to the clip rectangle.
func (tb *TextBuilder) clipped(rect layout.Rectangle, text string) (layout.Rectangle, string, bool) {
	if tb.clip == nil {
		return rect, text, true
	}
	visible := rect.Intersect(*tb.clip)
	if visible.Empty() {
		return visible, "", false
	}
	if visible.Min.X > rect.Min.X {
		text = ansi.Cut(text, visible.Min.X-rect.Min.X, rect.Dx())
	}
	return visible, text, true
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
		rect, rendered, ok := tb.clipped(layout.Rect(tb.x+line.x, tb.y+line.y, line.width, 1), line.rendered)
		if !ok {
			continue
		}
		tb.dl.AddDraw(rect, rendered, tb.z)
		if line.onClick != nil {
			tb.dl.AddInteraction(rect, line.onClick, InteractionClick, tb.z)
		}
	}
	// Text never overlaps within a builder, so runs can follow the lines.
	for _, run := range tb.runs {
		rect, text, ok := tb.clipped(layout.Rect(tb.x+run.x, tb.y+run.y, run.width, 1), run.text)
		if !ok {
			continue
		}
		tb.dl.addCells(rect, text, run.style, tb.z)
		if run.onClick != nil {
			tb.dl.AddInteraction(rect, run.onClick, InteractionClick, tb.z)
		}
	}
	if cap(tb.runs) > 0 {
		tb.dl.runs = append(tb.dl.runs, tb.runs[:0])
		tb.runs = nil
	}
	for _, c := range tb.cursors {
		tb.dl.SetCursorAt(c.cursor, tb.x+c.x, tb.y+c.y)
	}
}
