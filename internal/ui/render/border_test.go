package render

import (
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/stretchr/testify/assert"
)

func TestAddBorder_DrawsWhatLipglossDrawsForABorderedBlock(t *testing.T) {
	s := style.Style{}.Foreground(lipgloss.Color("2")).Background(lipgloss.Color("#101040"))
	want := NewDisplayContext()
	want.AddDraw(layout.Rect(1, 1, 6, 4), lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
		Foreground(s.GetForeground()).Background(s.GetBackground()).
		BorderForeground(s.GetForeground()).BorderBackground(s.GetBackground()).
		Width(6).Height(4).Render(""), 0)

	got := NewDisplayContext()
	got.AddBorder(layout.Rect(1, 1, 6, 4), RoundedBorder, s, 0)

	assert.Equal(t, want.RenderToString(8, 6), got.RenderToString(8, 6))
}

func TestAddBorder_DrawsNothingInARectTooSmallForIt(t *testing.T) {
	dl := NewDisplayContext()
	dl.AddBorder(layout.Rect(0, 0, 1, 3), NormalBorder, style.Style{}, 0)
	assert.Equal(t, " \n \n ", dl.RenderToString(1, 3))
}
