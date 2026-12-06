package test

import (
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
)

// RenderImmediate renders an immediate model into a fixed-size buffer.
func RenderImmediate(model interface {
	ViewRect(dl *render.DisplayContext, box layout.Box)
}, width, height int) string {
	dl := render.NewDisplayContext()
	box := layout.NewBox(layout.Rect(0, 0, width, height))
	model.ViewRect(dl, box)
	buf := render.NewScreenBuffer(width, height)
	dl.Render(buf)
	return buf.Render()
}

// RenderInline returns the plain text an operation writes at an anchor of the commit's line.
// It is generic so that this package needs no import of the operations package.
func RenderInline[C, A any](op interface {
	RenderInline(tb *render.TextBuilder, commit C, at A)
}, commit C, at A) string {
	dl := render.NewDisplayContext()
	tb := dl.Text(0, 0, 0)
	op.RenderInline(tb, commit, at)
	width, height := tb.Measure()
	if width == 0 {
		return ""
	}
	tb.Done()
	buf := render.NewScreenBuffer(width, height)
	dl.Render(buf)
	return Stripped(buf.Render())
}

// RenderBlock returns the plain text of a slot drawn width cells wide, or "" when the operation skips it.
func RenderBlock[C, S any](op interface {
	BlockHeight(commit C, slot S, width int) int
	RenderBlock(dl *render.DisplayContext, commit C, slot S, rect layout.Rectangle)
}, commit C, slot S, width int) string {
	height := op.BlockHeight(commit, slot, width)
	if height == 0 {
		return ""
	}
	dl := render.NewDisplayContext()
	op.RenderBlock(dl, commit, slot, layout.Rect(0, 0, width, height))
	buf := render.NewScreenBuffer(width, height)
	dl.Render(buf)
	return Stripped(buf.Render())
}

// RenderDisplay renders dl into a width by height buffer.
func RenderDisplay(dl *render.DisplayContext, width, height int) string {
	buf := render.NewScreenBuffer(width, height)
	dl.Render(buf)
	return buf.Render()
}
