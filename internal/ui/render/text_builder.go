package render

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/idursun/jjui/internal/ui/layout"
)

type TextBuilder struct {
	dl       *DisplayContext
	segments []textSegment
	x        int
	y        int
	z        int
}

type textSegment struct {
	// lines holds the text split at newlines, each line already styled.
	lines   []string
	onClick tea.Msg
	cursor  *tea.Cursor
}

type layoutSegment struct {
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
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = style.Render(line)
		}
	}
	tb.segments = append(tb.segments, textSegment{lines: lines, onClick: onClick})
	return tb
}

// Cursor places the frame cursor, offset by its own position, where the next
// text would be written.
func (tb *TextBuilder) Cursor(cursor *tea.Cursor) *TextBuilder {
	if cursor != nil {
		tb.segments = append(tb.segments, textSegment{cursor: cursor})
	}
	return tb
}

func (tb *TextBuilder) Measure() (int, int) {
	_, width, height := tb.layout()
	return width, height
}

func (tb *TextBuilder) Done() {
	segs, _, _ := tb.layout()
	for _, seg := range segs {
		if seg.cursor != nil {
			tb.dl.SetCursorAt(seg.cursor, tb.x+seg.x, tb.y+seg.y)
			continue
		}
		segRect := layout.Rect(tb.x+seg.x, tb.y+seg.y, seg.width, 1)
		tb.dl.AddDraw(segRect, seg.rendered, tb.z)
		if seg.onClick != nil {
			tb.dl.AddInteraction(segRect, seg.onClick, InteractionClick, tb.z)
		}
	}
}

func (tb *TextBuilder) layout() ([]layoutSegment, int, int) {
	var segments, cursors []layoutSegment
	maxWidth := 0
	row := 0
	col := 0
	hasContent := false

	for _, seg := range tb.segments {
		if seg.cursor != nil {
			cursors = append(cursors, layoutSegment{x: col, y: row, cursor: seg.cursor})
			continue
		}
		for i, rendered := range seg.lines {
			if i > 0 {
				if col > maxWidth {
					maxWidth = col
				}
				row++
				col = 0
			}

			if rendered == "" {
				continue
			}

			width := StringWidth(rendered)
			if width == 0 {
				continue
			}

			segments = append(segments, layoutSegment{
				x:        col,
				y:        row,
				width:    width,
				rendered: rendered,
				onClick:  seg.onClick,
			})
			col += width
			hasContent = true
			if col > maxWidth {
				maxWidth = col
			}
		}
	}

	if !hasContent {
		return cursors, 0, 0
	}

	return append(segments, cursors...), maxWidth, row + 1
}
