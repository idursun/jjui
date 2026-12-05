package render

import (
	"image"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/ui/layout"
)

// Draw represents a content rendering operation.
// DrawOps are rendered first, sorted by Z-index (lower values render first).
type Draw struct {
	Rect    layout.Rectangle // The area to draw in
	Content string           // Rendered ANSI string (from lipgloss, etc.)
	Z       int              // Z-index for layering (lower = back, higher = front)
	Options DrawOptions
	// Plain marks Content as text without escape sequences, written straight
	// into cells with Style instead of being parsed.
	Plain bool
	Style uv.Style
}

type DrawOptions struct {
	PreserveBackground bool
}

type DrawOption func(*DrawOptions)

func PreserveBackground() DrawOption {
	return func(opts *DrawOptions) {
		opts.PreserveBackground = true
	}
}

// ReplayTerminalOutput replays captured command output through an offscreen
// terminal buffer. Applied to the rendering of flash message and command
// history
func ReplayTerminalOutput(content string) string {
	width := 1
	for field := range strings.FieldsFuncSeq(content, func(r rune) bool {
		return r == '\r' || r == '\n'
	}) {
		// finds the max width of the content
		width = max(width, StringWidth(field))
	}

	height := strings.Count(content, "\n") + 1
	// builds an offscreen terminal and draws the content
	buf := NewScreenBuffer(width, height)
	uv.NewStyledString(content).Draw(buf, layout.Rect(0, 0, width, height))
	return buf.Render()
}

// drawCells writes text, which has no escape sequences or newlines, into the
// first line of area with style: the cells uv.StyledString draws for
// style.StyledLipgloss(text) when area is as wide as text. cell is scratch space, so
// the cells handed to buf don't each escape to the heap.
func drawCells(buf uv.Screen, area layout.Rectangle, text string, style *uv.Style, cell *uv.Cell) {
	method := ansi.WcWidth
	if buf.WidthMethod() == ansi.GraphemeWidth {
		method = ansi.GraphemeWidth
	}
	x := area.Min.X
	for len(text) > 0 {
		cluster, width := ansi.FirstGraphemeCluster(text, method)
		text = text[len(cluster):]
		if width <= 0 {
			continue
		}
		// A cluster that doesn't fit whole is left out, as ansi.Truncate does.
		if image.Pt(x, area.Min.Y).In(area) && x+width <= area.Max.X {
			*cell = uv.Cell{Content: cluster, Width: width, Style: *style}
			buf.SetCell(x, area.Min.Y, cell)
		}
		x += width
	}
}
