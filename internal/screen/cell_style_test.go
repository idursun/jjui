package screen

import (
	"fmt"
	"testing"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/stretchr/testify/assert"
)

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
