package flash

import (
	"fmt"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/stretchr/testify/assert"
)

func TestBlockWidth_UsesWidestLine(t *testing.T) {
	t.Cleanup(func() {
		render.SetWidthMethod(ansi.WcWidth)
	})

	for _, method := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
		render.SetWidthMethod(method)
		assert.Equal(t, 3, blockWidth("ab\n中d"))
		assert.Equal(t, 5, render.StringWidth("ab\n中d"))
	}
}

func TestWrap_WrapsAsLipgloss(t *testing.T) {
	texts := []string{
		"",
		"short",
		"a line long enough to wrap at a few spaces",
		"\x1b[1;31mbold red text that runs over the edge\x1b[0m then plain words after it",
		"\x1b[4munderlined\nwith a newline inside\x1b[0m",
		"\x1b]8;;https://example.com\x07a link that wraps over lines\x1b]8;;\x07 done",
		"averyveryverylongwordwithoutanyspaces",
		"日本語の文章を折り返す テスト",
		"trailing reset at the end\x1b[m",
	}
	for i, text := range texts {
		for _, width := range []int{1, 5, 12, 40} {
			t.Run(fmt.Sprint(i, "/", width), func(t *testing.T) {
				assert.Equal(t, lipgloss.Wrap(text, width, ""), wrap(text, width))
			})
		}
	}
}
