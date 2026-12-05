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
	options drawOptions
	onClick tea.Msg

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

// Styled writes text in s straight into cells. Tabs become four spaces, as
// lipgloss renders them. Text with escape sequences of its own is drawn as
// lipgloss renders it in s.
func (tb *TextBuilder) Styled(text string, s style.Style) *TextBuilder {
	return tb.cells(text, s, nil)
}

// Clickable writes text as Styled does and sends onClick when it is clicked.
func (tb *TextBuilder) Clickable(text string, s style.Style, onClick tea.Msg) *TextBuilder {
	return tb.cells(text, s, onClick)
}

// WriteClickable writes text as Write does and sends onClick when it is clicked.
func (tb *TextBuilder) WriteClickable(text string, onClick tea.Msg) *TextBuilder {
	return tb.add(text, lipgloss.Style{}, onClick)
}

// OnClick makes what is written next send msg when it is clicked, until
// OnClick(nil).
func (tb *TextBuilder) OnClick(msg tea.Msg) *TextBuilder {
	tb.onClick = msg
	return tb
}

func (tb *TextBuilder) cells(text string, s style.Style, onClick tea.Msg) *TextBuilder {
	if onClick == nil {
		onClick = tb.onClick
	}
	if s.NeedsLipgloss() || strings.Contains(text, "\x1b") {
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
	if onClick == nil {
		onClick = tb.onClick
	}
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

// Align places text within a width.
type Align int

const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

// Pad writes columns blank columns in the background of s, reversed when s
// is, as lipgloss draws padding.
func (tb *TextBuilder) Pad(columns int, s style.Style) *TextBuilder {
	if columns <= 0 {
		return tb
	}
	blank := style.Style{}.Background(s.GetBackground())
	if s.GetReverse() {
		blank = blank.Foreground(s.GetForeground()).Reverse(true)
	}
	return tb.cells(strings.Repeat(" ", columns), blank, nil)
}

// Sized writes a line of text in s within width columns, placed by align and
// padded as Pad does. Text wider than width is cut to it.
func (tb *TextBuilder) Sized(text string, s style.Style, width int, align Align) *TextBuilder {
	text = ansi.Truncate(strings.ReplaceAll(text, "\t", "    "), max(width, 0), "")
	gap := max(width-StringWidth(text), 0)
	left := 0
	switch align {
	case AlignCenter:
		left = gap / 2
	case AlignRight:
		left = gap
	}
	return tb.Pad(left, s).Styled(text, s).Pad(gap-left, s)
}

// PreserveBackground keeps the background already drawn under the cells the
// text leaves without one.
func (tb *TextBuilder) PreserveBackground() *TextBuilder {
	tb.options.PreserveBackground = true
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
		tb.dl.addDraw(rect, rendered, tb.z, tb.options)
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
		tb.dl.addCells(rect, text, run.style, tb.z, tb.options)
		if run.onClick != nil {
			tb.dl.AddInteraction(rect, run.onClick, InteractionClick, tb.z)
		}
	}
	if cap(tb.runs) > 0 {
		tb.dl.runs = append(tb.dl.runs, tb.runs[:0])
		tb.runs = nil
	}
	for _, c := range tb.cursors {
		tb.dl.SetCursorAt(c.cursor, tb.x+c.x, tb.y+c.y, tb.z)
	}
}
