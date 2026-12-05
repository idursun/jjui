package render

import (
	"image"
	"strings"
	"testing"

	"github.com/idursun/jjui/internal/style"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/stretchr/testify/assert"
)

func TestDisplayContext_AddDraw(t *testing.T) {
	dl := NewDisplayContext()
	rect := layout.Rect(0, 0, 10, 1)

	dl.AddDraw(rect, "test", 0)

	if len(dl.draws) != 1 {
		t.Errorf("AddDraw: expected 1 draw op, got %d", len(dl.draws))
	}

	if dl.draws[0].Content != "test" {
		t.Errorf("AddDraw: expected content 'test', got '%s'", dl.draws[0].Content)
	}
}

func TestDisplayContext_BasicRender(t *testing.T) {
	dl := NewDisplayContext()

	// Create a simple draw operation
	dl.AddDraw(layout.Rect(0, 0, 5, 1), "Hello", 0)

	// Render to buffer
	buf := uv.NewScreenBuffer(10, 1)
	dl.Render(buf)

	// Verify content was rendered
	output := buf.Render()
	if !strings.Contains(output, "Hello") {
		t.Errorf("Expected output to contain 'Hello', got: %s", output)
	}
}

func TestDisplayContext_LayeredRender(t *testing.T) {
	dl := NewDisplayContext()

	// Layer 0: Background
	dl.AddDraw(layout.Rect(0, 0, 10, 1), "Background", 0)

	// Layer 1: Foreground (should overwrite)
	dl.AddDraw(layout.Rect(0, 0, 5, 1), "Front", 1)

	buf := uv.NewScreenBuffer(10, 1)
	dl.Render(buf)

	output := buf.Render()

	// Front should be visible (higher Z-index)
	if !strings.Contains(output, "Front") {
		t.Errorf("Expected 'Front' in output, got: %s", output)
	}
}

func TestEffectOp_AppliesWithoutPanic(t *testing.T) {
	tests := []struct {
		name    string
		applyFn func(dl *DisplayContext, rect layout.Rectangle)
	}{
		{"Dim", func(dl *DisplayContext, rect layout.Rectangle) { dl.AddDim(rect, 0) }},
		{"Highlight", func(dl *DisplayContext, rect layout.Rectangle) {
			dl.AddHighlight(rect, style.Style{}.Background(lipgloss.Color("4")), 0)
		}},
		{"Fill", func(dl *DisplayContext, rect layout.Rectangle) {
			dl.AddFill(rect, 'x', style.Style{}, 0)
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dl := NewDisplayContext()
			rect := layout.Rect(0, 0, 4, 1)
			dl.AddDraw(rect, "Test", 0)
			tc.applyFn(dl, rect)

			buf := uv.NewScreenBuffer(10, 1)
			dl.Render(buf)

			cell := buf.CellAt(0, 0)
			if cell == nil {
				t.Fatal("Expected cell at (0,0), got nil")
			}
		})
	}
}

func TestEffectOp_MultipleEffects(t *testing.T) {
	dl := NewDisplayContext()

	// Draw content
	dl.AddDraw(layout.Rect(0, 0, 10, 1), "MultiStyle", 0)

	// Apply multiple effects
	dl.AddDim(layout.Rect(0, 0, 5, 1), 0)
	dl.AddHighlight(layout.Rect(5, 0, 5, 1), style.Style{}.Background(lipgloss.Color("4")), 1)

	buf := uv.NewScreenBuffer(15, 1)
	dl.Render(buf)

	// Verify both effects were applied to their respective regions
	leftCell := buf.CellAt(0, 0)
	rightCell := buf.CellAt(7, 0)

	if leftCell == nil || rightCell == nil {
		t.Fatal("Expected cells to exist after rendering")
	}
}

func TestEffectOp_EffectAfterDraw(t *testing.T) {
	dl := NewDisplayContext()

	// Important: DrawOps must be rendered before EffectOps
	dl.AddDraw(layout.Rect(0, 0, 6, 1), "Normal", 0)
	dl.AddDim(layout.Rect(0, 0, 6, 1), 0)

	buf := uv.NewScreenBuffer(10, 1)
	dl.Render(buf)

	// Content should be present with effect applied
	output := buf.Render()
	if !strings.Contains(output, "Normal") {
		t.Errorf("Expected 'Normal' in output, got: %s", output)
	}
}

func TestRenderToString(t *testing.T) {
	dl := NewDisplayContext()

	dl.AddDraw(layout.Rect(0, 0, 5, 1), "Quick", 0)

	output := dl.RenderToString(10, 1)

	if !strings.Contains(output, "Quick") {
		t.Errorf("RenderToString: expected 'Quick', got: %s", output)
	}
}

func TestIterateCells_BoundsChecking(t *testing.T) {
	dl := NewDisplayContext()

	// Try to draw outside buffer bounds
	dl.AddDraw(layout.Rect(0, 0, 5, 1), "Hello", 0)

	// Apply effect partially outside bounds
	dl.AddDim(layout.Rect(3, 0, 20, 1), 0)

	// Should not panic
	buf := uv.NewScreenBuffer(10, 1)
	dl.Render(buf)

	// Effect should be clipped to buffer bounds
	cell := buf.CellAt(4, 0) // Inside buffer
	if cell == nil {
		t.Error("Expected cell at (4,0) to exist")
	}
}

func TestDisplayContext_ForcedPaintWithNoBackgroundDoesNotClearExistingBackground(t *testing.T) {
	plain := NewDisplayContext()
	rect := layout.Rect(0, 0, 5, 1)
	text := lipgloss.NewStyle().Background(lipgloss.Color("1")).Render("hello")
	plain.AddDraw(rect, text, 0)

	plainBuf := uv.NewScreenBuffer(5, 1)
	plain.Render(plainBuf)
	wantBg := plainBuf.CellAt(0, 0).Style.Bg

	painted := NewDisplayContext()
	painted.AddDraw(rect, text, 0)
	painted.AddPaint(rect, style.Style{}.Foreground(lipgloss.Color("2")), 1)

	paintedBuf := uv.NewScreenBuffer(5, 1)
	painted.Render(paintedBuf)

	assert.Equal(t, wantBg, paintedBuf.CellAt(0, 0).Style.Bg, "forced paint without a background should leave existing backgrounds unchanged")
}

func TestDisplayContext_PreserveBackgroundDrawOptionKeepsFilledBackground(t *testing.T) {
	dl := NewDisplayContext()
	rect := layout.Rect(0, 0, 5, 1)
	fillStyle := style.Style{}.Background(lipgloss.Color("1"))
	dl.AddFill(rect, ' ', fillStyle, 0)
	dl.AddDraw(rect, "hello", 1, PreserveBackground())

	buf := uv.NewScreenBuffer(5, 1)
	dl.Render(buf)

	assert.Equal(t, toAnsiColor(fillStyle.GetBackground()), buf.CellAt(0, 0).Style.Bg)
}

func TestDisplayContext_PreserveBackgroundDrawOptionKeepsExplicitSourceBackground(t *testing.T) {
	dl := NewDisplayContext()
	rect := layout.Rect(0, 0, 5, 1)
	fillStyle := style.Style{}.Background(lipgloss.Color("1"))
	text := lipgloss.NewStyle().Background(lipgloss.Color("4")).Render("hello")
	dl.AddFill(rect, ' ', fillStyle, 0)
	dl.AddDraw(rect, text, 1, PreserveBackground())

	buf := uv.NewScreenBuffer(5, 1)
	dl.Render(buf)

	assert.Equal(t, toAnsiColor(lipgloss.Color("4")), buf.CellAt(0, 0).Style.Bg)
}

func TestDisplayContext_HighlightPreservesWideCharacters(t *testing.T) {
	dl := NewDisplayContext()

	text := "A🙂B"
	rect := layout.Rect(0, 0, 4, 1)

	dl.AddDraw(rect, text, 0)
	dl.AddHighlight(rect, style.Style{}.Background(lipgloss.Color("4")), 1)

	buf := uv.NewScreenBuffer(4, 1)
	dl.Render(buf)

	out := buf.Render()
	assert.Contains(t, out, "🙂", "highlighted output should preserve emoji")
}

func TestDisplayContext_HighlightPreservesWideCharactersWithExistingBackground(t *testing.T) {
	dl := NewDisplayContext()

	text := lipgloss.NewStyle().Background(lipgloss.Color("0")).Render("hello🙂中文어👨‍👩‍👧‍👦Ａあ가")
	rect := layout.Rect(0, 0, 28, 1)

	dl.AddDraw(rect, text, 0)
	dl.AddHighlight(rect, style.Style{}.Background(lipgloss.Color("4")), 1)

	buf := uv.NewScreenBuffer(28, 1)
	dl.Render(buf)

	out := buf.Render()
	assert.Contains(t, out, "🙂", "highlighted output should preserve emoji with existing background")
	assert.Contains(t, out, "中", "highlighted output should preserve CJK glyphs with existing background")
	assert.Contains(t, out, "文", "highlighted output should preserve CJK glyphs with existing background")
	assert.Contains(t, out, "어", "highlighted output should preserve Korean glyphs with existing background")
	assert.Contains(t, out, "👨‍👩‍👧‍👦", "highlighted output should preserve ZWJ emoji sequences with existing background")
	assert.Contains(t, out, "Ａ", "highlighted output should preserve full-width Latin characters with existing background")
	assert.Contains(t, out, "あ", "highlighted output should preserve Hiragana glyphs with existing background")
	assert.Contains(t, out, "가", "highlighted output should preserve Hangul glyphs with existing background")
}

func TestEmptyDisplayContext(t *testing.T) {
	dl := NewDisplayContext()

	// Rendering empty display context should not panic
	buf := uv.NewScreenBuffer(10, 1)
	dl.Render(buf)

	// Should not panic - that's the main test
	// Empty buffer output may be empty or whitespace, both are valid
	_ = buf.Render()
}

func TestDisplayContext_PassiveCursorDoesNotReplaceCursor(t *testing.T) {
	dl := NewDisplayContext()
	dl.SetPassiveCursorAt(tea.NewCursor(0, 0), 1, 1, 0)
	assert.Equal(t, 1, dl.Cursor().Position.X)

	dl = NewDisplayContext()
	dl.SetCursorAt(tea.NewCursor(0, 0), 5, 2, 0)
	dl.SetPassiveCursorAt(tea.NewCursor(0, 0), 1, 1, 0)
	assert.Equal(t, 5, dl.Cursor().Position.X)
}

func TestDisplayContext_TopmostCursorWinsWhateverTheDrawOrder(t *testing.T) {
	dl := NewDisplayContext()
	dl.SetCursorAt(tea.NewCursor(0, 0), 7, 0, 10)
	dl.SetCursorAt(tea.NewCursor(0, 0), 3, 0, 0)
	assert.Equal(t, 7, dl.Cursor().Position.X, "a lower cursor drawn later")

	dl = NewDisplayContext()
	dl.SetCursorAt(tea.NewCursor(0, 0), 3, 0, 0)
	dl.SetCursorAt(tea.NewCursor(0, 0), 7, 0, 0)
	assert.Equal(t, 7, dl.Cursor().Position.X, "the last one on a tie")

	dl = NewDisplayContext()
	dl.SetPassiveCursorAt(tea.NewCursor(0, 0), 3, 0, 0)
	dl.SetPassiveCursorAt(tea.NewCursor(0, 0), 7, 0, 10)
	dl.SetPassiveCursorAt(tea.NewCursor(0, 0), 9, 0, 10)
	assert.Equal(t, 7, dl.Cursor().Position.X, "the topmost passive, the first one on a tie")

	dl = NewDisplayContext()
	dl.SetPassiveCursorAt(tea.NewCursor(0, 0), 7, 0, 10)
	dl.SetCursorAt(tea.NewCursor(0, 0), 3, 0, 0)
	assert.Equal(t, 3, dl.Cursor().Position.X, "an active cursor under a passive one")
}

func TestTextBuilder_OverlayCursorDrawnBeforeTheContentUnderItWins(t *testing.T) {
	dl := NewDisplayContext()
	dl.Text(2, 1, 100).Write("> ").Cursor(&tea.Cursor{}).Done()
	dl.Text(0, 0, 0).Cursor(&tea.Cursor{}).Write("log").Done()

	if assert.NotNil(t, dl.Cursor()) {
		assert.Equal(t, 4, dl.Cursor().Position.X)
		assert.Equal(t, 1, dl.Cursor().Position.Y)
	}
}

func TestDisplayContext_ResetForgetsTheLastFrame(t *testing.T) {
	dl := NewDisplayContext()
	dl.AddDraw(layout.Rect(0, 0, 5, 1), "Old", 1)
	dl.AddFill(layout.Rect(0, 1, 5, 1), '#', style.Style{}, 0)
	dl.AddInteraction(layout.Rect(0, 0, 5, 2), "clicked", InteractionClick, 0)
	dl.SetCursorAt(tea.NewCursor(0, 0), 1, 1, 0)
	assert.Contains(t, dl.RenderToString(5, 2), "Old")

	dl.Reset()
	dl.AddDraw(layout.Rect(0, 0, 5, 1), "New", 0)

	assert.Equal(t, "New  \n     ", ansi.Strip(dl.RenderToString(5, 2)))
	_, handled := dl.ProcessMouseEvent(tea.MouseClickMsg{X: 1, Y: 0})
	assert.False(t, handled)
	assert.Nil(t, dl.Cursor())
}

func TestAddBuffer_DrawsCellsFromAnOffsetAndClearsTheRest(t *testing.T) {
	src := NewScreenBuffer(3, 3)
	child := NewDisplayContext()
	child.Text(0, 0, 0).Write("abc").NewLine().Write("def").NewLine().Write("g").Done()
	child.Render(src)

	dl := NewDisplayContext()
	dl.AddFill(layout.Rect(0, 0, 5, 4), '.', style.Style{}, -1)
	dl.AddBuffer(layout.Rect(1, 0, 3, 3), src, image.Pt(1, 1), 0)

	assert.Equal(t, ".ef .\n.   .\n.   .\n.....", dl.RenderToString(5, 4))
}

func TestAddBuffer_PreserveBackgroundKeepsTheBackgroundUnderBlankCells(t *testing.T) {
	src := NewScreenBuffer(2, 1)
	child := NewDisplayContext()
	child.Text(0, 0, 0).Write("a").Done()
	child.Render(src)

	dl := NewDisplayContext()
	bg := style.Style{}.Background(lipgloss.Color("4"))
	dl.AddFill(layout.Rect(0, 0, 3, 1), ' ', bg, -1)
	dl.AddBuffer(layout.Rect(0, 0, 2, 1), src, image.Point{}, 0, PreserveBackground())

	buf := NewScreenBuffer(3, 1)
	dl.Render(buf)
	for x := range 3 {
		assert.NotNil(t, buf.CellAt(x, 0).Style.Bg, "column %d", x)
	}
	assert.Equal(t, "a  ", ansi.Strip(buf.Render()))
}

func TestAddChild_BlanksWideCellsCutByTheEdges(t *testing.T) {
	child := NewDisplayContext()
	child.Text(0, 0, 0).Write("a界b界").Done()

	dl := NewDisplayContext()
	dl.AddFill(layout.Rect(0, 0, 6, 1), '.', style.Style{}, -1)
	dl.AddChild(child, layout.Rect(1, 0, 3, 1), image.Pt(2, 0), 0)

	// Columns stay where they are: the halves of 界 at both edges are blank.
	assert.Equal(t, ". b ..", dl.RenderToString(6, 1))
}

func TestAddChild_MovesInteractionsAndCursorWithTheChild(t *testing.T) {
	child := NewDisplayContext()
	child.Text(0, 0, 0).Clickable("ab", style.Style{}, testClickMsg{ID: 1}).NewLine().
		Clickable("cd", style.Style{}, testClickMsg{ID: 2}).Cursor(&tea.Cursor{}).Done()

	dl := NewDisplayContext()
	dl.AddChild(child, layout.Rect(3, 5, 4, 1), image.Pt(0, 1), 0)

	assert.Equal(t, "cd", strings.TrimSpace(strings.Split(dl.RenderToString(8, 6), "\n")[5]))
	if assert.Len(t, dl.interactions, 1) {
		assert.Equal(t, layout.Rect(3, 5, 2, 1), dl.interactions[0].Rect)
		assert.Equal(t, testClickMsg{ID: 2}, dl.interactions[0].Msg)
	}
	if assert.NotNil(t, dl.Cursor()) {
		assert.Equal(t, 5, dl.Cursor().Position.X)
		assert.Equal(t, 5, dl.Cursor().Position.Y)
	}
}

func TestAddChild_DropsACursorOutsideTheRect(t *testing.T) {
	child := NewDisplayContext()
	child.Text(0, 0, 0).Cursor(&tea.Cursor{}).Write("abcdef").Done()

	dl := NewDisplayContext()
	dl.AddChild(child, layout.Rect(0, 0, 3, 1), image.Pt(2, 0), 0)

	assert.Nil(t, dl.Cursor())
}

func TestAddTransform_ReplacesCellsAfterWhatIsBelowIt(t *testing.T) {
	dl := NewDisplayContext()
	dl.AddTransform(layout.Rect(1, 0, 10, 1), func(cell *uv.Cell) *uv.Cell {
		if cell.Content == "b" {
			return &uv.Cell{Content: "B", Width: 1}
		}
		return nil
	}, 1)
	dl.Text(0, 0, 0).Write("abcb界").Done()

	assert.Equal(t, "aBcB界", dl.RenderToString(6, 1))
}
