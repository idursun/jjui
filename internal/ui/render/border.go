package render

import (
	"strings"

	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/layout"
)

// Border is the characters of a box's edges and corners.
type Border struct {
	Top, Bottom, Left, Right                   string
	TopLeft, TopRight, BottomLeft, BottomRight string
}

var (
	NormalBorder  = Border{"─", "─", "│", "│", "┌", "┐", "└", "┘"}
	RoundedBorder = Border{"─", "─", "│", "│", "╭", "╮", "╰", "╯"}
)

// AddBorder draws border along the edges of rect in s and fills inside it
// with the background of s.
func (dl *DisplayContext) AddBorder(rect layout.Rectangle, border Border, s style.Style, z int) {
	w, h := rect.Dx(), rect.Dy()
	if w < 2 || h < 2 {
		return
	}
	dl.AddFill(rect, ' ', style.Style{}.Background(s.GetBackground()), z)
	cell := s.UV()
	inner := strings.Repeat(border.Top, w-2)
	dl.addCells(layout.Rect(rect.Min.X, rect.Min.Y, w, 1), border.TopLeft+inner+border.TopRight, cell, z, drawOptions{})
	inner = strings.Repeat(border.Bottom, w-2)
	dl.addCells(layout.Rect(rect.Min.X, rect.Max.Y-1, w, 1), border.BottomLeft+inner+border.BottomRight, cell, z, drawOptions{})
	for y := rect.Min.Y + 1; y < rect.Max.Y-1; y++ {
		dl.addCells(layout.Rect(rect.Min.X, y, 1, 1), border.Left, cell, z, drawOptions{})
		dl.addCells(layout.Rect(rect.Max.X-1, y, 1, 1), border.Right, cell, z, drawOptions{})
	}
}
