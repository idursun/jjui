package style

import (
	"fmt"
	"image/color"
	"testing"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

// Parsed jj output only ever sets attributes on.
var parsed = []lipgloss.Style{
	lipgloss.NewStyle(),
	lipgloss.NewStyle().Bold(true).Foreground(ansi.IndexedColor(5)),
	lipgloss.NewStyle().Faint(true).Italic(true).Background(ansi.BasicColor(3)),
	lipgloss.NewStyle().Reverse(true).Blink(true).Foreground(lipgloss.Color("#102030")),
	lipgloss.NewStyle().Underline(true).Strikethrough(true),
}

var themes = []lipgloss.Style{
	lipgloss.NewStyle(),
	lipgloss.NewStyle().Bold(false).Italic(false).Underline(false).Reverse(false).Strikethrough(false),
	lipgloss.NewStyle().Bold(true).Italic(true).Underline(true).Reverse(true).Strikethrough(true),
	lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Background(lipgloss.Color("#405060")),
	lipgloss.NewStyle().Foreground(lipgloss.NoColor{}).Background(lipgloss.NoColor{}),
	lipgloss.NewStyle().Background(lipgloss.Color("8")).Bold(true).Padding(0, 2).Margin(1),
	lipgloss.NewStyle().Underline(false).Reverse(true).UnderlineColor(lipgloss.Color("1")),
}

func TestInherit_InheritsAsLipglossDoes(t *testing.T) {
	for i, child := range parsed {
		for j, theme := range themes {
			for k, matched := range themes {
				t.Run(fmt.Sprint(i, j, k), func(t *testing.T) {
					base := FromUV(drawn(child)).Inherit(fromLipgloss(theme))
					assert.Equal(t, drawn(child.Inherit(theme)), base.UV())
					match := base.Inherit(fromLipgloss(matched))
					assert.Equal(t, drawn(child.Inherit(theme).Inherit(matched)), match.UV())
				})
			}
		}
	}
}

func TestLipgloss_RoundTripsThroughfromLipgloss(t *testing.T) {
	var styles []Style
	for _, s := range append(parsed, themes...) {
		styles = append(styles, fromLipgloss(s))
	}
	styles = append(styles,
		Style{},
		Style{}.Bold(true).Bold(false),
		Style{}.Foreground(nil).Background(ansi.Red),
		Style{}.Underline(true).UnderlineColor(ansi.IndexedColor(200)),
	)
	for i, s := range styles {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			assert.Equal(t, s, fromLipgloss(s.Lipgloss()))
		})
	}
}

func TestBuilders_DrawAsTheirLipglossCounterparts(t *testing.T) {
	tests := []struct {
		style    Style
		lipgloss lipgloss.Style
	}{
		{Style{}.Bold(true), lipgloss.NewStyle().Bold(true)},
		{Style{}.Faint(true), lipgloss.NewStyle().Faint(true)},
		{Style{}.Italic(true), lipgloss.NewStyle().Italic(true)},
		{Style{}.Blink(true), lipgloss.NewStyle().Blink(true)},
		{Style{}.Reverse(true), lipgloss.NewStyle().Reverse(true)},
		{Style{}.Strikethrough(true), lipgloss.NewStyle().Strikethrough(true)},
		{Style{}.Underline(true), lipgloss.NewStyle().Underline(true)},
		{Style{}.Bold(true).Italic(true).Bold(false), lipgloss.NewStyle().Italic(true)},
		{Style{}.Foreground(ansi.Red), lipgloss.NewStyle().Foreground(ansi.Red)},
		{Style{}.Background(ansi.IndexedColor(100)), lipgloss.NewStyle().Background(ansi.IndexedColor(100))},
		{Style{}.Underline(true).UnderlineColor(lipgloss.Color("#ff8800")), lipgloss.NewStyle().Underline(true).UnderlineColor(lipgloss.Color("#ff8800"))},
	}
	for i, tt := range tests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			assert.Equal(t, drawn(tt.lipgloss), tt.style.UV())
			assert.Equal(t, fromLipgloss(tt.lipgloss).UV(), tt.style.UV())
		})
	}
}

func TestFromUV_SetsWhatIsNotZero(t *testing.T) {
	parent := Style{}.Bold(true).Italic(true).Foreground(ansi.Red).Background(ansi.Blue)
	child := FromUV(uv.Style{Attrs: uv.AttrBold, Fg: ansi.Green})
	assert.Equal(t, uv.Style{Attrs: uv.AttrBold | uv.AttrItalic, Fg: ansi.Green, Bg: ansi.Blue}, child.Inherit(parent).UV())
}

func TestColours_NoColorIsNoColour(t *testing.T) {
	s := Style{}.Foreground(lipgloss.NoColor{}).Background(lipgloss.NoColor{}).UnderlineColor(lipgloss.NoColor{})
	assert.Equal(t, uv.Style{}, s.UV())
	assert.Equal(t, lipgloss.NoColor{}, s.GetForeground())
	assert.Equal(t, lipgloss.NoColor{}, s.GetBackground())
	// Set, so it still stops a parent's colour.
	assert.Nil(t, s.Inherit(Style{}.Foreground(ansi.Red)).UV().Fg)
}

func TestGetters_ReadAsLipglossDoes(t *testing.T) {
	for i, l := range append(parsed, themes...) {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			s := fromLipgloss(l)
			assert.Equal(t, l.GetBold(), s.GetBold())
			assert.Equal(t, l.GetFaint(), s.GetFaint())
			assert.Equal(t, l.GetItalic(), s.GetItalic())
			assert.Equal(t, l.GetReverse(), s.GetReverse())
			assert.Equal(t, l.GetStrikethrough(), s.GetStrikethrough())
			assert.Equal(t, l.GetUnderline(), s.GetUnderline())
			assert.Equal(t, fmt.Sprint(l.GetForeground()), fmt.Sprint(s.GetForeground()))
			assert.Equal(t, fmt.Sprint(l.GetBackground()), fmt.Sprint(s.GetBackground()))
		})
	}
}

const lipglossAttrMask = fields(uv.AttrBold | uv.AttrFaint | uv.AttrItalic | uv.AttrBlink | uv.AttrReverse | uv.AttrStrikethrough)

// sentinel sets everything, to tell what a lipgloss style leaves unset.
var sentinel = lipgloss.NewStyle().
	Bold(true).Faint(true).Italic(true).Underline(true).Blink(true).Reverse(true).Strikethrough(true).
	Foreground(color.RGBA{R: 1, G: 2, B: 3, A: 0xff}).
	Background(color.RGBA{R: 1, G: 2, B: 3, A: 0xff}).
	UnderlineColor(color.RGBA{R: 1, G: 2, B: 3, A: 0xff})

// fromLipgloss is what style passes on through lipgloss.Style.Inherit:
// margins, padding and the like are left out. It renders style twice, so
// convert once rather than per use.
func fromLipgloss(style lipgloss.Style) Style {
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

func TestRender_RendersAsLipgloss(t *testing.T) {
	texts := []string{
		"", "word", "two words", "  lead and trail  ", "tab\there", "a\nlonger line\n", "crlf\r\nline",
		"\x1b[1;31mred\x1b[0m and plain", "日本 語", " ", "nbsp here", "x\n\n  y",
	}
	styles := []Style{
		{},
		Style{}.Bold(false),
		Style{}.Foreground(lipgloss.NoColor{}),
		Style{}.Bold(true).Italic(true).Faint(true).Blink(true),
		Style{}.Foreground(ansi.Red).Background(lipgloss.Color("#203040")),
		Style{}.Reverse(true).Foreground(ansi.IndexedColor(200)).Background(ansi.Blue),
		Style{}.Underline(true).Foreground(ansi.Green).Background(ansi.Black),
		Style{}.Strikethrough(true).Bold(true).Background(ansi.Yellow),
		Style{}.Underline(true).UnderlineColor(lipgloss.Color("#ff8800")).Reverse(true),
		Style{}.Underline(true).Strikethrough(true).Italic(true),
	}
	for _, l := range append(parsed, themes...) {
		styles = append(styles, fromLipgloss(l))
	}
	for i, s := range styles {
		for j, text := range texts {
			t.Run(fmt.Sprint(i, "/", j), func(t *testing.T) {
				assert.Equal(t, s.Lipgloss().Render(text), s.Render(text))
			})
		}
	}
}
