package render

import (
	"strings"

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
	text = ansi.Wrap(text, width, "")
	var (
		b     strings.Builder
		style uv.Style
		link  uv.Link
	)
	p := ansi.GetParser()
	defer ansi.PutParser(p)
	p.SetHandler(ansi.Handler{
		HandleCsi: func(cmd ansi.Cmd, params ansi.Params) {
			if cmd == 'm' {
				uv.ReadStyle(params, &style)
			}
		},
		HandleOsc: func(cmd int, data []byte) {
			if cmd == 8 {
				uv.ReadLink(data, &link)
			}
		},
	})
	b.Grow(len(text) + len(text)/8)
	start := 0
	for i := range len(text) {
		p.Advance(text[i])
		if text[i] != '\n' {
			continue
		}
		b.WriteString(text[start:i])
		closeStyles(&b, style, link)
		b.WriteByte('\n')
		start = i + 1
		if !link.IsZero() {
			b.WriteString(ansi.SetHyperlink(link.URL, link.Params))
		}
		if !style.IsZero() {
			b.WriteString(style.String())
		}
	}
	b.WriteString(text[start:])
	closeStyles(&b, style, link)
	return b.String()
}

func closeStyles(b *strings.Builder, style uv.Style, link uv.Link) {
	if !style.IsZero() {
		b.WriteString(ansi.ResetStyle)
	}
	if !link.IsZero() {
		b.WriteString(ansi.ResetHyperlink())
	}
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
