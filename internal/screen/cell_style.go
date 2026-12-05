package screen

import (
	"image/color"
	"strconv"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// applyParamsToCell follows applyParamsToStyle code for code, building the
// cell style that the lipgloss style draws as.
func applyParamsToCell(style uv.Style, param string) uv.Style {
	if param == "" {
		return style
	}

	parts := strings.Split(param, ";")

	for i := 0; i < len(parts); i++ {
		code, err := strconv.Atoi(parts[i])
		if err != nil {
			continue
		}

		switch {
		case code == 0:
			style = uv.Style{}
		case code == 1:
			style.Attrs |= uv.AttrBold
		case code == 2, code == 8:
			style.Attrs |= uv.AttrFaint
		case code == 3:
			style.Attrs |= uv.AttrItalic
		case code == 4:
			style.Underline = uv.UnderlineStyleSingle
		case code == 5 || code == 6:
			style.Attrs |= uv.AttrBlink
		case code == 7:
			style.Attrs |= uv.AttrReverse
		case code == 9:
			style.Attrs |= uv.AttrStrikethrough
		case code == 22:
			style.Attrs &^= uv.AttrBold | uv.AttrFaint
		case code == 23:
			style.Attrs &^= uv.AttrItalic
		case code == 24:
			style.Underline = uv.UnderlineStyleNone
		case code == 25:
			style.Attrs &^= uv.AttrBlink
		case code == 27:
			style.Attrs &^= uv.AttrReverse
		case code == 28:
			style.Attrs &^= uv.AttrFaint
		case code == 29:
			style.Attrs &^= uv.AttrStrikethrough
		case code >= 30 && code <= 37:
			style.Fg = ansi.IndexedColor(code - 30)
		case code == 38 && i+2 < len(parts):
			if c, n := extendedCellColor(parts[i+1:]); n > 0 {
				if c != nil {
					style.Fg = c
				}
				i += n
			}
		case code == 39:
			style.Fg = nil
		case code >= 40 && code <= 47:
			style.Bg = ansi.IndexedColor(code - 40)
		case code == 48 && i+2 < len(parts):
			if c, n := extendedCellColor(parts[i+1:]); n > 0 {
				if c != nil {
					style.Bg = c
				}
				i += n
			}
		case code == 49:
			style.Bg = nil
		case code >= 90 && code <= 97:
			style.Fg = ansi.IndexedColor(code - 90 + 8)
		case code >= 100 && code <= 107:
			style.Bg = ansi.IndexedColor(code - 100 + 8)
		}
	}

	return style
}

// extendedCellColor reads the colour after a 38 or 48 and how many parts it
// used; a colour that doesn't parse is nil but still skips its parts.
func extendedCellColor(parts []string) (color.Color, int) {
	switch {
	case parts[0] == "5":
		index, err := strconv.Atoi(parts[1])
		if err != nil {
			return nil, 2
		}
		if index < 0 {
			index = -index
		}
		switch {
		case index < 16:
			return ansi.BasicColor(index), 2
		case index < 256:
			return ansi.IndexedColor(index), 2
		}
		return color.RGBA{R: uint8(index >> 16), G: uint8(index >> 8), B: uint8(index), A: 0xff}, 2
	case parts[0] == "2" && len(parts) > 3:
		r, errR := strconv.Atoi(parts[1])
		g, errG := strconv.Atoi(parts[2])
		b, errB := strconv.Atoi(parts[3])
		if errR != nil || errG != nil || errB != nil {
			return nil, 4
		}
		return color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 0xff}, 4
	}
	return nil, 0
}
