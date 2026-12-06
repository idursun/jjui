package autocompletion

import (
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/ui/theme"
	"github.com/stretchr/testify/assert"
)

func TestWithStyleScope(t *testing.T) {
	palette := theme.NewPalette()
	palette.Update(map[string]config.Color{
		"text":          {Fg: "red"},
		"dimmed":        {Fg: "white"},
		"revset text":   {Fg: "green"},
		"revset dimmed": {Fg: "blue"},
	})

	originalPalette := theme.DefaultPalette
	theme.DefaultPalette = palette
	defer func() { theme.DefaultPalette = originalPalette }()

	scoped := &AutoCompletionInput{}
	WithStyleScope("revset")(scoped)
	assert.Equal(t, lipgloss.Color("2"), scoped.Styles.Text.GetForeground())
	assert.Equal(t, lipgloss.Color("4"), scoped.Styles.Dimmed.GetForeground())

	generic := &AutoCompletionInput{}
	WithStyleScope("")(generic)
	assert.Equal(t, lipgloss.Color("1"), generic.Styles.Text.GetForeground())
	assert.Equal(t, lipgloss.Color("7"), generic.Styles.Dimmed.GetForeground())
}
