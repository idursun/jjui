package render

import (
	"fmt"
	"testing"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestBlockWidthUsesWidestLine(t *testing.T) {
	t.Cleanup(func() {
		SetWidthMethod(ansi.WcWidth)
	})

	for _, method := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
		SetWidthMethod(method)
		assert.Equal(t, 3, BlockWidth("ab\n中d"))
		assert.Equal(t, 5, StringWidth("ab\n中d"))
	}
}

func TestReuseScreenBufferClearsTheLastFrame(t *testing.T) {
	buf := ReuseScreenBuffer(uv.ScreenBuffer{}, 10, 3)
	uv.NewStyledString("last frame").Draw(buf, buf.Bounds())

	reused := ReuseScreenBuffer(buf, 10, 3)

	assert.Same(t, buf.RenderBuffer, reused.RenderBuffer)
	assert.Equal(t, NewScreenBuffer(10, 3).Render(), reused.Render())
}

func TestReuseScreenBufferFollowsTheTerminalSize(t *testing.T) {
	buf := ReuseScreenBuffer(uv.ScreenBuffer{}, 10, 3)

	resized := ReuseScreenBuffer(buf, 12, 4)

	assert.Equal(t, 12, resized.Width())
	assert.Equal(t, 4, resized.Height())
}

func TestReuseScreenBufferFollowsTheWidthMethod(t *testing.T) {
	t.Cleanup(func() {
		SetWidthMethod(ansi.WcWidth)
	})
	buf := ReuseScreenBuffer(uv.ScreenBuffer{}, 10, 3)

	SetWidthMethod(ansi.GraphemeWidth)
	reused := ReuseScreenBuffer(buf, 10, 3)

	assert.Equal(t, ansi.GraphemeWidth, reused.Method)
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
				assert.Equal(t, lipgloss.Wrap(text, width, ""), Wrap(text, width))
			})
		}
	}
}
