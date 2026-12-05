package render

import (
	"fmt"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestCellStyle_InheritsAsLipglossDoes(t *testing.T) {
	// Parsed jj output only ever sets attributes on.
	parsed := []lipgloss.Style{
		lipgloss.NewStyle(),
		lipgloss.NewStyle().Bold(true).Foreground(ansi.IndexedColor(5)),
		lipgloss.NewStyle().Faint(true).Italic(true).Background(ansi.BasicColor(3)),
		lipgloss.NewStyle().Reverse(true).Blink(true).Foreground(lipgloss.Color("#102030")),
		lipgloss.NewStyle().Underline(true).Strikethrough(true),
	}
	themes := []lipgloss.Style{
		lipgloss.NewStyle(),
		lipgloss.NewStyle().Bold(false).Italic(false).Underline(false).Reverse(false).Strikethrough(false),
		lipgloss.NewStyle().Bold(true).Italic(true).Underline(true).Reverse(true).Strikethrough(true),
		lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Background(lipgloss.Color("#405060")),
		lipgloss.NewStyle().Foreground(lipgloss.NoColor{}).Background(lipgloss.NoColor{}),
		lipgloss.NewStyle().Background(lipgloss.Color("8")).Bold(true).Padding(0, 2).Margin(1),
		lipgloss.NewStyle().Underline(false).Reverse(true),
	}
	for i, child := range parsed {
		for j, theme := range themes {
			for k, matched := range themes {
				t.Run(fmt.Sprint(i, j, k), func(t *testing.T) {
					cell := ParsedCellStyle(drawnCellStyle(child))
					base := cell.Inherit(CellStyleOf(theme))
					assert.Equal(t, drawnCellStyle(child.Inherit(theme)), base.Style)
					match := base.Inherit(CellStyleOf(matched))
					assert.Equal(t, drawnCellStyle(child.Inherit(theme).Inherit(matched)), match.Style)
				})
			}
		}
	}
}
