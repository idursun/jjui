package render

import (
	"testing"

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
