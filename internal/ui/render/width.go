package render

import (
	"strings"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

var widthMethod = ansi.WcWidth

// SetWidthMethod updates the render width method.
func SetWidthMethod(m ansi.Method) {
	widthMethod = m
}

// StringWidth returns the display width of a string.
func StringWidth(s string) int {
	return widthMethod.StringWidth(s)
}

// BlockWidth returns the display width of the widest line in a multiline string.
func BlockWidth(s string) int {
	width := 0
	for line := range strings.SplitSeq(s, "\n") {
		width = max(width, StringWidth(line))
	}
	return width
}

// Wrap breaks text, which may carry escape sequences, into lines no wider
// than width, at spaces where it can. Each line carries the styles that
// were open where it starts.
func Wrap(text string, width int) string {
	return lipgloss.Wrap(text, width, "")
}

// NewScreenBuffer creates a screen buffer using the current width method.
func NewScreenBuffer(w, h int) uv.ScreenBuffer {
	buf := uv.NewScreenBuffer(w, h)
	buf.Method = widthMethod
	return buf
}

// ReuseScreenBuffer returns buf cleared for the next frame, or a new buffer
// when there is none yet or the size changed.
func ReuseScreenBuffer(buf uv.ScreenBuffer, w, h int) uv.ScreenBuffer {
	if buf.RenderBuffer == nil || buf.Width() != w || buf.Height() != h {
		return NewScreenBuffer(w, h)
	}
	buf.Clear()
	buf.Method = widthMethod
	return buf
}
