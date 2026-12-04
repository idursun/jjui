package render

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/idursun/jjui/internal/ui/layout"
)

type testClickMsg struct {
	ID int
}

func TestTextBuilder_Write(t *testing.T) {
	dl := NewDisplayContext()

	dl.Text(0, 0, 0).
		Write("Hello").
		Done()

	draws := make([]Draw, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.Draw
	}
	if len(draws) != 1 {
		t.Fatalf("expected 1 draw, got %d", len(draws))
	}

	if draws[0].Content != "Hello" {
		t.Errorf("expected content 'Hello', got '%s'", draws[0].Content)
	}
}

func TestTextBuilder_Styled(t *testing.T) {
	dl := NewDisplayContext()
	style := lipgloss.NewStyle().Bold(true)

	dl.Text(0, 0, 0).
		Styled("Bold", style).
		Done()

	draws := make([]Draw, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.Draw
	}
	if len(draws) != 1 {
		t.Fatalf("expected 1 draw, got %d", len(draws))
	}

	// Content should contain the text (styling may or may not add ANSI codes depending on terminal)
	if draws[0].Content != style.Render("Bold") {
		t.Errorf("expected styled content '%s', got '%s'", style.Render("Bold"), draws[0].Content)
	}
}

func TestTextBuilder_Clickable(t *testing.T) {
	dl := NewDisplayContext()

	dl.Text(0, 0, 0).
		Clickable("Click", lipgloss.Style{}, testClickMsg{ID: 1}).
		Done()

	draws := make([]Draw, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.Draw
	}
	if len(draws) != 1 {
		t.Fatalf("expected 1 draw, got %d", len(draws))
	}

	interactions := make([]InteractionOp, len(dl.interactions))
	for i, op := range dl.interactions {
		interactions[i] = op.InteractionOp
	}
	if len(interactions) != 1 {
		t.Fatalf("expected 1 interaction, got %d", len(interactions))
	}

	if interactions[0].Type != InteractionClick {
		t.Errorf("expected InteractionClick type, got %v", interactions[0].Type)
	}

	msg, ok := interactions[0].Msg.(testClickMsg)
	if !ok {
		t.Fatalf("expected testClickMsg, got %T", interactions[0].Msg)
	}
	if msg.ID != 1 {
		t.Errorf("expected ID 1, got %d", msg.ID)
	}
}

func TestTextBuilder_MultipleSegments(t *testing.T) {
	dl := NewDisplayContext()

	dl.Text(0, 0, 0).
		Write("A").
		Clickable("B", lipgloss.Style{}, testClickMsg{ID: 1}).
		Write("C").
		Done()

	draws := make([]Draw, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.Draw
	}
	if len(draws) != 3 {
		t.Fatalf("expected 3 draws, got %d", len(draws))
	}

	// Check positions
	if draws[0].Rect.Min.X != 0 {
		t.Errorf("expected first segment at x=0, got x=%d", draws[0].Rect.Min.X)
	}
	if draws[1].Rect.Min.X != 1 {
		t.Errorf("expected second segment at x=1, got x=%d", draws[1].Rect.Min.X)
	}
	if draws[2].Rect.Min.X != 2 {
		t.Errorf("expected third segment at x=2, got x=%d", draws[2].Rect.Min.X)
	}

	// Check only one interaction (for "B")
	interactions := make([]InteractionOp, len(dl.interactions))
	for i, op := range dl.interactions {
		interactions[i] = op.InteractionOp
	}
	if len(interactions) != 1 {
		t.Fatalf("expected 1 interaction, got %d", len(interactions))
	}
}

func TestTextBuilder_BackdropSwallowsClick(t *testing.T) {
	dl := NewDisplayContext()

	backdropRect := layout.Rect(0, 0, 50, 10)
	dl.AddBackdrop(backdropRect, 10)

	dl.Text(5, 5, 20).
		Clickable("Click", lipgloss.Style{}, testClickMsg{ID: 1}).
		Done()

	hitMsg := tea.MouseClickMsg{X: 5, Y: 5, Button: tea.MouseLeft}
	result, handled := dl.ProcessMouseEvent(hitMsg)
	if !handled {
		t.Fatal("expected mouse event to be handled")
	}
	msg, ok := result.(testClickMsg)
	if !ok {
		t.Fatalf("expected testClickMsg, got %T", result)
	}
	if msg.ID != 1 {
		t.Errorf("expected ID 1, got %d", msg.ID)
	}

	missMsg := tea.MouseClickMsg{X: 40, Y: 5, Button: tea.MouseLeft}
	result2, handled2 := dl.ProcessMouseEvent(missMsg)
	if !handled2 {
		t.Fatal("expected backdrop to swallow the click (handled=true)")
	}
	if result2 != nil {
		t.Errorf("expected nil message from backdrop, got %v", result2)
	}
}

func TestTextBuilder_EmptyText(t *testing.T) {
	dl := NewDisplayContext()

	dl.Text(0, 0, 0).
		Write("").
		Write("Hello").
		Done()

	draws := make([]Draw, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.Draw
	}
	// Empty string should be skipped
	if len(draws) != 1 {
		t.Fatalf("expected 1 draw (empty skipped), got %d", len(draws))
	}

	if draws[0].Content != "Hello" {
		t.Errorf("expected 'Hello', got '%s'", draws[0].Content)
	}
}

func TestTextBuilder_NewLineAndMeasure(t *testing.T) {
	dl := NewDisplayContext()

	tb := dl.Text(0, 0, 0).
		Write("A").
		NewLine().
		Write("BB")

	width, height := tb.Measure()
	if width != 2 || height != 2 {
		t.Fatalf("expected width=2 height=2, got width=%d height=%d", width, height)
	}

	tb.Done()
	draws := make([]Draw, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.Draw
	}
	if len(draws) != 2 {
		t.Fatalf("expected 2 draws, got %d", len(draws))
	}

	if draws[0].Rect.Min.X != 0 || draws[0].Rect.Min.Y != 0 {
		t.Errorf("expected first segment at 0,0 got %d,%d", draws[0].Rect.Min.X, draws[0].Rect.Min.Y)
	}
	if draws[1].Rect.Min.X != 0 || draws[1].Rect.Min.Y != 1 {
		t.Errorf("expected second segment at 0,1 got %d,%d", draws[1].Rect.Min.X, draws[1].Rect.Min.Y)
	}
}

func TestTextBuilder_CursorLandsWhereTheNextTextWouldGo(t *testing.T) {
	dl := NewDisplayContext()
	cursor := tea.NewCursor(1, 0)

	dl.Text(10, 4, 0).
		Styled("ab", lipgloss.NewStyle()).
		NewLine().
		Write("cde").
		Cursor(cursor).
		Write("f").
		Done()

	got := dl.Cursor()
	if got == nil {
		t.Fatal("expected a cursor")
	}
	if got.Position.X != 10+3+1 || got.Position.Y != 4+1 {
		t.Fatalf("cursor at (%d,%d), want (14,5)", got.Position.X, got.Position.Y)
	}
	if w, h := dl.Text(0, 0, 0).Cursor(cursor).Measure(); w != 0 || h != 0 {
		t.Fatalf("a cursor alone measured %dx%d, want 0x0", w, h)
	}
}

func TestTextBuilder_StyleWidthCountsTowardsLayout(t *testing.T) {
	dl := NewDisplayContext()
	padded := lipgloss.NewStyle().PaddingLeft(1)

	tb := dl.Text(0, 0, 0).
		Styled("ab\ncd", padded).
		Write("x")

	width, height := tb.Measure()
	if width != 4 || height != 2 {
		t.Fatalf("expected width=4 height=2, got width=%d height=%d", width, height)
	}

	tb.Done()
	want := []struct {
		content string
		x, y    int
	}{
		{padded.Render("ab"), 0, 0},
		{padded.Render("cd"), 0, 1},
		{"x", 3, 1},
	}
	if len(dl.draws) != len(want) {
		t.Fatalf("expected %d draws, got %d", len(want), len(dl.draws))
	}
	for i, w := range want {
		got := dl.draws[i].Draw
		if got.Content != w.content || got.Rect.Min.X != w.x || got.Rect.Min.Y != w.y {
			t.Errorf("draw %d: expected %q at %d,%d, got %q at %d,%d", i, w.content, w.x, w.y, got.Content, got.Rect.Min.X, got.Rect.Min.Y)
		}
	}
}

func TestTextBuilder_MeasureWhileBuilding(t *testing.T) {
	tb := NewDisplayContext().Text(0, 0, 0)
	if w, h := tb.Measure(); w != 0 || h != 0 {
		t.Fatalf("empty builder: expected 0x0, got %dx%d", w, h)
	}

	tb.Styled("ab", lipgloss.NewStyle().PaddingLeft(1))
	before, _ := tb.Measure()
	tb.Write("cd").NewLine().Write("e")
	after, height := tb.Measure()

	if before != 3 || after != 5 || height != 2 {
		t.Fatalf("expected widths 3 then 5 and height 2, got %d then %d and height %d", before, after, height)
	}

	tb.NewLine()
	if _, h := tb.Measure(); h != 3 {
		t.Fatalf("expected a trailing newline to add a row, got height %d", h)
	}
}
