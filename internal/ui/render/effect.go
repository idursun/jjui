package render

import (
	"image/color"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/layout"
)

// cellEffect is the interface that all effect operations must implement.
// Effects are post-processing operations that modify already-rendered content.
type cellEffect interface {
	// Apply applies the effect to the buffer
	Apply(buf uv.Screen)
	// GetZ returns the Z-index for layering (higher Z renders later)
	GetZ() int
}

// dimEffect dims the content by setting the Faint attribute.
type dimEffect struct {
	Rect layout.Rectangle
	Z    int
}

func (e dimEffect) Apply(buf uv.Screen) {
	iterateCells(buf, e.Rect, func(cell *uv.Cell) *uv.Cell {
		if cell == nil {
			return nil
		}
		newCell := cell.Clone()
		newCell.Style.Attrs |= uv.AttrFaint
		return newCell
	})
}

func (e dimEffect) GetZ() int { return e.Z }

// highlightEffect applies a highlight style by changing the background color.
// Extracts the background color from the style and applies it to cells.
type highlightEffect struct {
	Rect  layout.Rectangle
	Style style.Style
	Z     int
	Force bool
}

func (e highlightEffect) Apply(buf uv.Screen) {
	background := e.Style.GetBackground()
	if _, isNoColor := background.(lipgloss.NoColor); isNoColor {
		return
	}

	bgColor := toAnsiColor(background)

	iterateCells(buf, e.Rect, func(cell *uv.Cell) *uv.Cell {
		if cell == nil {
			return nil
		}
		if e.Force || cell.Style.Bg == nil {
			newCell := cell.Clone()
			newCell.Style.Bg = bgColor
			return newCell
		}
		return nil
	})
}

func (e highlightEffect) GetZ() int { return e.Z }

// attributesEffect adds the text attributes of a style (bold, underline, ...)
// to the cells in a rectangle while keeping their colors.
type attributesEffect struct {
	Rect  layout.Rectangle
	Style style.Style
	Z     int
}

func (e attributesEffect) Apply(buf uv.Screen) {
	attrs := e.Style.UV()
	if attrs.Attrs == 0 && attrs.Underline == 0 {
		return
	}
	iterateCells(buf, e.Rect, func(cell *uv.Cell) *uv.Cell {
		if cell == nil {
			return nil
		}
		newCell := cell.Clone()
		newCell.Style.Attrs |= attrs.Attrs
		if attrs.Underline != 0 {
			newCell.Style.Underline = attrs.Underline
		}
		return newCell
	})
}

func (e attributesEffect) GetZ() int { return e.Z }

type fillEffect struct {
	Rect  layout.Rectangle
	Char  rune
	Style uv.Style
	Z     int
}

func (e fillEffect) Apply(buf uv.Screen) {
	cell := &uv.Cell{
		Content: string(e.Char),
		Width:   1,
		Style:   e.Style,
	}
	bounds := buf.Bounds().Intersect(e.Rect)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			buf.SetCell(x, y, cell)
		}
	}
}

func (e fillEffect) GetZ() int { return e.Z }

// toAnsiColor converts a color.Color to the correct ansi.Color concrete type
// so that palette colors emit palette escape codes instead of 24-bit RGB.
func toAnsiColor(c color.Color) ansi.Color {
	switch c := c.(type) {
	case ansi.BasicColor:
		return c
	case ansi.IndexedColor: // = lipgloss.ANSIColor
		return c
	default:
		if ac, ok := c.(ansi.Color); ok {
			return ac
		}
		return nil
	}
}

// transformEffect replaces each cell in Rect with what Transform returns for it.
type transformEffect struct {
	Rect      layout.Rectangle
	Transform func(*uv.Cell) *uv.Cell
	Z         int
}

func (e transformEffect) Apply(buf uv.Screen) { iterateCells(buf, e.Rect, e.Transform) }
func (e transformEffect) GetZ() int           { return e.Z }

// iterateCells iterates over all cells in a rectangle, applies a transformation,
// and writes the modified cells back to the buffer.
func iterateCells(buf uv.Screen, rect layout.Rectangle, transform func(*uv.Cell) *uv.Cell) {
	bounds := buf.Bounds()
	// Clamp rect to buffer bounds
	rect = rect.Intersect(bounds)

	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; {
			cell := buf.CellAt(x, y)
			if cell == nil {
				x++
				continue
			}

			// Skip width-0 placeholder cells that belong to wide graphemes.
			// Writing to these positions causes the buffer to blank the leading cell,
			// which corrupts emoji/CJK rendering when applying effects.
			if cell.Width == 0 {
				x++
				continue
			}

			newCell := transform(cell)
			if newCell != nil {
				buf.SetCell(x, y, newCell)
			}

			if cell.Width > 1 {
				x += cell.Width
			} else {
				x++
			}
		}
	}
}
