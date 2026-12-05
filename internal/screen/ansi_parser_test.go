package screen

import (
	"testing"

	"charm.land/lipgloss/v2"
	"fmt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/idursun/jjui/internal/style"
	"github.com/stretchr/testify/assert"
	"strconv"
	"strings"
)

func TestApplyParamsToStyle(t *testing.T) {
	type args struct {
		style lipgloss.Style
		param string
	}
	tests := []struct {
		name string
		args args
		want lipgloss.Style
	}{
		{
			name: "apply underline to existing bold style",
			args: args{
				style: lipgloss.NewStyle().Bold(true),
				param: "4",
			},
			want: lipgloss.NewStyle().Bold(true).Underline(true),
		},
		{
			name: "apply color to existing underline style",
			args: args{
				style: lipgloss.NewStyle().Underline(true),
				param: "38;5;3",
			},
			want: lipgloss.NewStyle().Underline(true).Foreground(lipgloss.Color("3")),
		},
		{
			name: "apply multiple styles to existing style",
			args: args{
				style: lipgloss.NewStyle().Bold(true),
				param: "4;38;5;3",
			},
			want: lipgloss.NewStyle().Bold(true).Underline(true).Foreground(lipgloss.Color("3")),
		},
		{
			name: "reset should clear existing style",
			args: args{
				style: lipgloss.NewStyle().Bold(true).Underline(true),
				param: "0",
			},
			want: lipgloss.NewStyle(),
		},
		{
			name: "24 should disable underline",
			args: args{
				style: lipgloss.NewStyle().Underline(true),
				param: "24",
			},
			want: lipgloss.NewStyle().Underline(true).UnsetUnderline(),
		},
		{
			name: "24 should disable underline with other styles",
			args: args{
				style: lipgloss.NewStyle().Bold(true).Underline(true),
				param: "24",
			},
			want: lipgloss.NewStyle().Bold(true).Underline(true).UnsetUnderline(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equalf(t, tt.want, applyParamsToStyle(tt.args.style, tt.args.param), "applyParamsToStyle(%v, %v)", tt.args.style, tt.args.param)
		})
	}
}

// applyParamsToStyle is the lipgloss mapping segments were drawn with before
// style.Style, kept as the reference applyParamsToCell must match.
func applyParamsToStyle(style lipgloss.Style, param string) lipgloss.Style {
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
			// Reset all
			style = lipgloss.NewStyle()
		case code == 1:
			// Bold
			style = style.Bold(true)
		case code == 2:
			// Dim
			style = style.Faint(true)
		case code == 3:
			// Italic
			style = style.Italic(true)
		case code == 4:
			// Underline
			style = style.Underline(true)
		case code == 5 || code == 6:
			// Blink (slow or rapid)
			style = style.Blink(true)
		case code == 7:
			// Reverse
			style = style.Reverse(true)
		case code == 8:
			// Hidden
			// Not directly supported in lipgloss, could use faint + background
			style = style.Faint(true)
		case code == 9:
			// Strikethrough
			style = style.Strikethrough(true)
		case code == 22:
			// Disable bold/dim
			style = style.UnsetBold().UnsetFaint()
		case code == 23:
			// Disable italic
			style = style.UnsetItalic()
		case code == 24:
			// Disable underline
			style = style.UnsetUnderline()
		case code == 25:
			// Disable blink
			style = style.UnsetBlink()
		case code == 27:
			// Disable reverse
			style = style.UnsetReverse()
		case code == 28:
			// Disable hidden (not directly supported, but we can try to reset faint)
			style = style.UnsetFaint()
		case code == 29:
			// Disable strikethrough
			style = style.UnsetStrikethrough()
		case code >= 30 && code <= 37:
			// Foreground color
			style = style.Foreground(lipgloss.ANSIColor(code - 30))
		case code == 38 && i+2 < len(parts):
			// Extended foreground color
			if parts[i+1] == "5" && i+2 < len(parts) { // 8-bit color
				colorIndex, err := strconv.Atoi(parts[i+2])
				if err == nil {
					style = style.Foreground(lipgloss.Color(strconv.Itoa(colorIndex)))
				}
				i += 2
			} else if parts[i+1] == "2" && i+4 < len(parts) { // 24-bit color
				r, errR := strconv.Atoi(parts[i+2])
				g, errG := strconv.Atoi(parts[i+3])
				b, errB := strconv.Atoi(parts[i+4])
				if errR == nil && errG == nil && errB == nil {
					hexColor := fmt.Sprintf("#%02x%02x%02x", r, g, b)
					style = style.Foreground(lipgloss.Color(hexColor))
				}
				i += 4
			}
		case code == 39:
			// Default foreground
			style = style.UnsetForeground()
		case code >= 40 && code <= 47:
			// Background color
			style = style.Background(lipgloss.ANSIColor(code - 40))
		case code == 48 && i+2 < len(parts):
			// Extended background color
			if parts[i+1] == "5" && i+2 < len(parts) { // 8-bit color
				colorIndex, err := strconv.Atoi(parts[i+2])
				if err == nil {
					style = style.Background(lipgloss.Color(strconv.Itoa(colorIndex)))
				}
				i += 2
			} else if parts[i+1] == "2" && i+4 < len(parts) { // 24-bit color
				r, errR := strconv.Atoi(parts[i+2])
				g, errG := strconv.Atoi(parts[i+3])
				b, errB := strconv.Atoi(parts[i+4])
				if errR == nil && errG == nil && errB == nil {
					hexColor := fmt.Sprintf("#%02x%02x%02x", r, g, b)
					style = style.Background(lipgloss.Color(hexColor))
				}
				i += 4
			}
		case code == 49:
			// Default background
			style = style.UnsetBackground()
		case code >= 90 && code <= 97:
			// Bright foreground color
			style = style.Foreground(lipgloss.ANSIColor(code - 90 + 8))
		case code >= 100 && code <= 107:
			// Bright background color
			style = style.Background(lipgloss.ANSIColor(code - 100 + 8))
		}
	}

	return style
}

// drawnStyle is the cell style a lipgloss style draws its text with. Spaces
// can differ: lipgloss draws them without bold, italic and the like when the
// style underlines or strikes through.
func drawnStyle(style lipgloss.Style) uv.Style {
	buf := uv.NewScreenBuffer(3, 1)
	uv.NewStyledString(style.Render("abc")).Draw(buf, buf.Bounds())
	return buf.CellAt(1, 0).Style
}

func TestApplyParamsToCell_DrawsAsTheLipglossStyle(t *testing.T) {
	var params []string
	for code := 0; code <= 107; code++ {
		params = append(params, fmt.Sprint(code))
	}
	for i := 0; i < 256; i += 5 {
		params = append(params, fmt.Sprintf("38;5;%d", i), fmt.Sprintf("48;5;%d", i))
	}
	params = append(params, "38;2;1;2;3", "48;2;250;128;0", "38;5", "38;2;1;2", "38;5;x;1", "38;2;a;2;3;1", "1;4;38;5;3", "38;5;300", "x;1", "")

	bases := []string{"", "1;3;4;5;7;9;38;5;3;48;5;100", "2;31;42"}
	for _, base := range bases {
		for _, param := range params {
			t.Run(base+"|"+param, func(t *testing.T) {
				style := applyParamsToStyle(applyParamsToStyle(lipgloss.NewStyle(), base), param)
				cell := applyParamsToCell(applyParamsToCell(uv.Style{}, base), param)
				assert.Equal(t, drawnStyle(style), cell)
			})
		}
	}
}

func TestApplyParamsToCell_RendersTheSameBytesAsTheLipglossStyle(t *testing.T) {
	var params []string
	for code := 0; code <= 107; code++ {
		params = append(params, fmt.Sprint(code))
	}
	for i := 0; i < 256; i += 5 {
		params = append(params, fmt.Sprintf("38;5;%d", i), fmt.Sprintf("48;5;%d", i))
	}
	params = append(params, "38;2;1;2;3", "48;2;250;128;0", "38;5;300", "1;4;38;5;3", "")
	for _, base := range []string{"", "1;3;4;5;7;9;38;5;3;48;5;100", "2;31;42"} {
		for _, param := range params {
			t.Run(base+"|"+param, func(t *testing.T) {
				want := applyParamsToStyle(applyParamsToStyle(lipgloss.NewStyle(), base), param)
				got := style.FromUV(applyParamsToCell(applyParamsToCell(uv.Style{}, base), param)).Lipgloss()
				assert.Equal(t, want.Render("a b\tc"), got.Render("a b\tc"))
			})
		}
	}
}
