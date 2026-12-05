// Package style holds how jjui draws text: colours and attributes, each
// either set or left for an outer style to fill in, as lipgloss.Style.Inherit
// does. It draws as uv cells and converts to and from lipgloss styles for the
// code that still renders with lipgloss.
package style

import (
	"image/color"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

// Style is a cell style that knows which of its attributes are set.
type Style struct {
	cell uv.Style
	set  fields
}

// fields has a bit for each uv attribute, then the ones below.
type fields uint16

const (
	fieldFg fields = 1 << (8 + iota)
	fieldBg
	fieldUnderlineColor
	fieldUnderline
)

// FromUV is the style that sets what cell has that isn't zero, as parsed
// terminal output does.
func FromUV(cell uv.Style) Style {
	set := fields(cell.Attrs)
	if cell.Fg != nil {
		set |= fieldFg
	}
	if cell.Bg != nil {
		set |= fieldBg
	}
	if cell.UnderlineColor != nil {
		set |= fieldUnderlineColor
	}
	if cell.Underline != uv.UnderlineStyleNone {
		set |= fieldUnderline
	}
	return Style{cell: cell, set: set}
}

// UV is the cell style s draws with.
func (s Style) UV() uv.Style {
	return s.cell
}

func (s Style) attr(attr uint8, v bool) Style {
	if v {
		s.cell.Attrs |= attr
	} else {
		s.cell.Attrs &^= attr
	}
	s.set |= fields(attr)
	return s
}

func (s Style) Bold(v bool) Style          { return s.attr(uv.AttrBold, v) }
func (s Style) Faint(v bool) Style         { return s.attr(uv.AttrFaint, v) }
func (s Style) Italic(v bool) Style        { return s.attr(uv.AttrItalic, v) }
func (s Style) Blink(v bool) Style         { return s.attr(uv.AttrBlink, v) }
func (s Style) Reverse(v bool) Style       { return s.attr(uv.AttrReverse, v) }
func (s Style) Strikethrough(v bool) Style { return s.attr(uv.AttrStrikethrough, v) }

// Underline sets a single underline, or none.
func (s Style) Underline(v bool) Style {
	s.cell.Underline = uv.UnderlineStyleNone
	if v {
		s.cell.Underline = uv.UnderlineStyleSingle
	}
	s.set |= fieldUnderline
	return s
}

// Foreground sets the text colour; nil or lipgloss.NoColor is the
// terminal's default.
func (s Style) Foreground(c color.Color) Style {
	s.cell.Fg = orNil(c)
	s.set |= fieldFg
	return s
}

// Background sets the background colour; nil or lipgloss.NoColor is the
// terminal's default.
func (s Style) Background(c color.Color) Style {
	s.cell.Bg = orNil(c)
	s.set |= fieldBg
	return s
}

// UnderlineColor sets the underline colour; nil or lipgloss.NoColor is the
// text colour.
func (s Style) UnderlineColor(c color.Color) Style {
	s.cell.UnderlineColor = orNil(c)
	s.set |= fieldUnderlineColor
	return s
}

// orNil turns lipgloss.NoColor into nil, which is how cells say "no colour".
func orNil(c color.Color) color.Color {
	if _, ok := c.(lipgloss.NoColor); ok {
		return nil
	}
	return c
}

// GetForeground is the text colour, or lipgloss.NoColor, as lipgloss
// returns it.
func (s Style) GetForeground() color.Color { return orNoColor(s.cell.Fg) }

// GetBackground is the background colour, or lipgloss.NoColor, as lipgloss
// returns it.
func (s Style) GetBackground() color.Color { return orNoColor(s.cell.Bg) }

func (s Style) GetBold() bool          { return s.cell.Attrs&uv.AttrBold != 0 }
func (s Style) GetFaint() bool         { return s.cell.Attrs&uv.AttrFaint != 0 }
func (s Style) GetItalic() bool        { return s.cell.Attrs&uv.AttrItalic != 0 }
func (s Style) GetReverse() bool       { return s.cell.Attrs&uv.AttrReverse != 0 }
func (s Style) GetStrikethrough() bool { return s.cell.Attrs&uv.AttrStrikethrough != 0 }
func (s Style) GetUnderline() bool     { return s.cell.Underline != uv.UnderlineStyleNone }

// Inherit fills in what s leaves unset from parent, as
// lipgloss.Style.Inherit does.
func (s Style) Inherit(parent Style) Style {
	free := ^s.set & parent.set
	s.cell.Attrs |= parent.cell.Attrs & uint8(free)
	if free&fieldFg != 0 {
		s.cell.Fg = parent.cell.Fg
	}
	if free&fieldBg != 0 {
		s.cell.Bg = parent.cell.Bg
	}
	if free&fieldUnderlineColor != 0 {
		s.cell.UnderlineColor = parent.cell.UnderlineColor
	}
	if free&fieldUnderline != 0 {
		s.cell.Underline = parent.cell.Underline
	}
	s.set |= parent.set
	return s
}

// NeedsLipgloss reports whether lipgloss draws text in this style differently
// from its cells: it leaves most attributes off spaces when it underlines or
// strikes through.
func (s Style) NeedsLipgloss() bool {
	return s.cell.Underline != uv.UnderlineStyleNone || s.cell.Attrs&uv.AttrStrikethrough != 0
}

// lipglossAttrs pairs the uv attributes lipgloss can draw with its setters.
var lipglossAttrs = []struct {
	attr uint8
	set  func(lipgloss.Style, bool) lipgloss.Style
}{
	{uv.AttrBold, lipgloss.Style.Bold},
	{uv.AttrFaint, lipgloss.Style.Faint},
	{uv.AttrItalic, lipgloss.Style.Italic},
	{uv.AttrBlink, lipgloss.Style.Blink},
	{uv.AttrReverse, lipgloss.Style.Reverse},
	{uv.AttrStrikethrough, lipgloss.Style.Strikethrough},
}

const lipglossAttrMask = fields(uv.AttrBold | uv.AttrFaint | uv.AttrItalic | uv.AttrBlink | uv.AttrReverse | uv.AttrStrikethrough)

// Lipgloss is s as a lipgloss style that sets what s sets. Rapid blink and
// conceal have no lipgloss setter and are left out.
func (s Style) Lipgloss() lipgloss.Style {
	out := lipgloss.NewStyle()
	for _, a := range lipglossAttrs {
		if s.set&fields(a.attr) != 0 {
			out = a.set(out, s.cell.Attrs&a.attr != 0)
		}
	}
	if s.set&fieldUnderline != 0 {
		out = out.UnderlineStyle(s.cell.Underline)
	}
	if s.set&fieldFg != 0 {
		out = out.Foreground(orNoColor(s.cell.Fg))
	}
	if s.set&fieldBg != 0 {
		out = out.Background(orNoColor(s.cell.Bg))
	}
	if s.set&fieldUnderlineColor != 0 {
		out = out.UnderlineColor(orNoColor(s.cell.UnderlineColor))
	}
	return out
}

func orNoColor(c color.Color) color.Color {
	if c == nil {
		return lipgloss.NoColor{}
	}
	return c
}

// sentinel sets everything, to tell what a lipgloss style leaves unset.
var sentinel = lipgloss.NewStyle().
	Bold(true).Faint(true).Italic(true).Underline(true).Blink(true).Reverse(true).Strikethrough(true).
	Foreground(color.RGBA{R: 1, G: 2, B: 3, A: 0xff}).
	Background(color.RGBA{R: 1, G: 2, B: 3, A: 0xff}).
	UnderlineColor(color.RGBA{R: 1, G: 2, B: 3, A: 0xff})

// FromLipgloss is what style passes on through lipgloss.Style.Inherit:
// margins, padding and the like are left out. It renders style twice, so
// convert once rather than per use.
func FromLipgloss(style lipgloss.Style) Style {
	inherited := lipgloss.NewStyle().Inherit(style)
	// What is unset comes out as zero alone and as the sentinel's value on
	// top of the sentinel; what is set comes out the same both times.
	alone := drawn(inherited)
	over := drawn(inherited.Inherit(sentinel))
	set := fields(^(alone.Attrs ^ over.Attrs)) & lipglossAttrMask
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
	return Style{cell: alone, set: set}
}

// drawn is the cell style lipgloss draws a letter with.
func drawn(style lipgloss.Style) uv.Style {
	buf := uv.NewScreenBuffer(1, 1)
	uv.NewStyledString(style.Render("x")).Draw(buf, buf.Bounds())
	return buf.CellAt(0, 0).Style
}
