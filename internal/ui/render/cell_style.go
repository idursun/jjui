package render

import (
	"image/color"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// CellStyle is a cell style that knows which attributes it sets, so it can
// inherit the way lipgloss.Style.Inherit does.
type CellStyle struct {
	uv.Style
	set cellFields
}

// cellFields has a bit for each uv attribute, then the ones below.
type cellFields uint16

const (
	fieldFg cellFields = 1 << (8 + iota)
	fieldBg
	fieldUnderlineColor
	fieldUnderline
)

// ParsedCellStyle is the cell style of parsed jj output, which sets only
// what is not zero.
func ParsedCellStyle(style uv.Style) CellStyle {
	set := cellFields(style.Attrs)
	if style.Fg != nil {
		set |= fieldFg
	}
	if style.Bg != nil {
		set |= fieldBg
	}
	if style.UnderlineColor != nil {
		set |= fieldUnderlineColor
	}
	if style.Underline != uv.UnderlineStyleNone {
		set |= fieldUnderline
	}
	return CellStyle{Style: style, set: set}
}

// sentinel sets everything, to tell what a style leaves unset.
var sentinel = lipgloss.NewStyle().
	Bold(true).Faint(true).Italic(true).Underline(true).Blink(true).Reverse(true).Strikethrough(true).
	Foreground(color.RGBA{R: 1, G: 2, B: 3, A: 0xff}).
	Background(color.RGBA{R: 1, G: 2, B: 3, A: 0xff}).
	UnderlineColor(color.RGBA{R: 1, G: 2, B: 3, A: 0xff})

// CellStyleOf is what style passes on through lipgloss.Style.Inherit, as a
// cell style.
func CellStyleOf(style lipgloss.Style) CellStyle {
	inherited := lipgloss.NewStyle().Inherit(style)
	// What is unset comes out as zero alone and as the sentinel's value on
	// top of the sentinel; what is set comes out the same both times.
	alone := drawnCellStyle(inherited)
	over := drawnCellStyle(inherited.Inherit(sentinel))
	set := cellFields(^(alone.Attrs ^ over.Attrs))
	if alone.Fg == over.Fg {
		set |= fieldFg
	}
	if alone.Bg == over.Bg {
		set |= fieldBg
	}
	if alone.UnderlineColor == over.UnderlineColor {
		set |= fieldUnderlineColor
	}
	if alone.Underline == over.Underline {
		set |= fieldUnderline
	}
	return CellStyle{Style: alone, set: set}
}

func drawnCellStyle(style lipgloss.Style) uv.Style {
	buf := uv.NewScreenBuffer(1, 1)
	uv.NewStyledString(style.Render("x")).Draw(buf, buf.Bounds())
	return buf.CellAt(0, 0).Style
}

// Inherit fills in what s leaves unset from parent, as
// lipgloss.Style.Inherit does.
func (s CellStyle) Inherit(parent CellStyle) CellStyle {
	free := ^s.set & parent.set
	s.Attrs |= parent.Attrs & uint8(free)
	if free&fieldFg != 0 {
		s.Fg = parent.Fg
	}
	if free&fieldBg != 0 {
		s.Bg = parent.Bg
	}
	if free&fieldUnderlineColor != 0 {
		s.UnderlineColor = parent.UnderlineColor
	}
	if free&fieldUnderline != 0 {
		s.Underline = parent.Underline
	}
	s.set |= parent.set
	return s
}

// NeedsLipgloss reports whether lipgloss draws text in this style differently
// from its cells: it leaves most attributes off spaces when it underlines or
// strikes through.
func (s CellStyle) NeedsLipgloss() bool {
	return s.Underline != uv.UnderlineStyleNone || s.Attrs&uv.AttrStrikethrough != 0
}
