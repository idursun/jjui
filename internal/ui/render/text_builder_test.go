package render

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/stretchr/testify/assert"
)

type testClickMsg struct {
	ID int
}

func TestTextBuilder_Write(t *testing.T) {
	dl := NewDisplayContext()

	dl.Text(0, 0, 0).
		Write("Hello").
		Done()

	draws := make([]drawCmd, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.drawCmd
	}
	if len(draws) != 1 {
		t.Fatalf("expected 1 draw, got %d", len(draws))
	}

	if draws[0].Content != "Hello" {
		t.Errorf("expected content 'Hello', got '%s'", draws[0].Content)
	}
}

func TestTextBuilder_WriteKeepsRenderedText(t *testing.T) {
	dl := NewDisplayContext()
	style := lipgloss.NewStyle().Bold(true)

	dl.Text(0, 0, 0).
		Write(style.Render("Bold")).
		Done()

	draws := make([]drawCmd, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.drawCmd
	}
	if len(draws) != 1 {
		t.Fatalf("expected 1 draw, got %d", len(draws))
	}

	// Content should contain the text (styling may or may not add ANSI codes depending on terminal)
	if draws[0].Content != style.Render("Bold") {
		t.Errorf("expected styled content '%s', got '%s'", style.Render("Bold"), draws[0].Content)
	}
}

func TestTextBuilder_OnClick(t *testing.T) {
	dl := NewDisplayContext()

	dl.Text(0, 0, 0).
		OnClick(testClickMsg{ID: 1}).Styled("Click", style.Style{}).OnClick(nil).
		Done()

	draws := make([]drawCmd, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.drawCmd
	}
	if len(draws) != 1 {
		t.Fatalf("expected 1 draw, got %d", len(draws))
	}

	interactions := make([]interactionRegion, len(dl.interactions))
	for i, op := range dl.interactions {
		interactions[i] = op.interactionRegion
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
		OnClick(testClickMsg{ID: 1}).Styled("B", style.Style{}).OnClick(nil).
		Write("C").
		Done()

	draws := make([]drawCmd, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.drawCmd
	}
	if len(draws) != 3 {
		t.Fatalf("expected 3 draws, got %d", len(draws))
	}

	// Cell runs are drawn after rendered text, so check positions by content.
	x := map[string]int{}
	for _, d := range draws {
		x[d.Content] = d.Rect.Min.X
	}
	assert.Equal(t, map[string]int{"A": 0, "B": 1, "C": 2}, x)

	// Check only one interaction (for "B")
	interactions := make([]interactionRegion, len(dl.interactions))
	for i, op := range dl.interactions {
		interactions[i] = op.interactionRegion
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
		OnClick(testClickMsg{ID: 1}).Styled("Click", style.Style{}).OnClick(nil).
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

	draws := make([]drawCmd, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.drawCmd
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
	draws := make([]drawCmd, len(dl.draws))
	for i, op := range dl.draws {
		draws[i] = op.drawCmd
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
		Write("ab").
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
		Write(padded.Render("ab")).
		NewLine().
		Write(padded.Render("cd")).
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
		got := dl.draws[i].drawCmd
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

	tb.Write(lipgloss.NewStyle().PaddingLeft(1).Render("ab"))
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

func TestTextBuilder_StyledDrawsWhatLipglossDraws(t *testing.T) {
	styles := []style.Style{
		{},
		style.Style{}.Foreground(ansi.BasicColor(2)),
		style.Style{}.Foreground(ansi.IndexedColor(208)).Background(ansi.BasicColor(4)).Bold(true),
		style.Style{}.Foreground(color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 0xff}).Underline(true).Bold(true),
		style.Style{}.Faint(true).Italic(true).Reverse(true).Strikethrough(true),
		style.Style{}.Bold(false).Foreground(nil).Reverse(true),
	}
	texts := []string{"plain text", "wide 日本語 text", "emoji 👨‍👩‍👧‍👦 family", "café", "tab\there", "two\nlines  "}
	t.Cleanup(func() { SetWidthMethod(ansi.WcWidth) })
	for _, method := range []ansi.Method{ansi.WcWidth, ansi.GraphemeWidth} {
		SetWidthMethod(method)
		for _, s := range styles {
			for _, text := range texts {
				viaCells, viaString := NewDisplayContext(), NewDisplayContext()
				cells := viaCells.Text(2, 1, 0).Write("> ").Styled(text, s).Write(" <")
				str := viaString.Text(2, 1, 0).Write("> ")
				for i, line := range strings.Split(text, "\n") {
					if i > 0 {
						str.NewLine()
					}
					str.Write(s.Lipgloss().Render(line))
				}
				str.Write(" <")
				assert.Equal(t, fmt.Sprint(str.Measure()), fmt.Sprint(cells.Measure()), "%q", text)
				cells.Done()
				str.Done()
				assert.Equal(t, renderString(viaString, 40, 4), renderString(viaCells, 40, 4), "method %v, style %v, %q", method, s, text)
			}
		}
	}
}

func TestTextBuilder_WritingAfterDoneLeavesTheNextBuilderAlone(t *testing.T) {
	dl := NewDisplayContext()
	red := style.Style{}.Foreground(ansi.Red)

	first := dl.Text(0, 0, 0).Styled("a", red).Styled("b", red).Styled("c", red)
	first.Done()
	second := dl.Text(0, 1, 0).Styled("w", red).Styled("x", red).Styled("y", red).Styled("z", red)
	first.Styled("late", red)
	second.Done()

	var contents []string
	for _, op := range dl.draws {
		contents = append(contents, op.Content)
	}
	assert.Equal(t, []string{"a", "b", "c", "w", "x", "y", "z"}, contents)
}

func TestTextBuilder_ClipLeavesOutWhatFallsOutside(t *testing.T) {
	dl := NewDisplayContext()
	dl.Text(0, 0, 0).Clip(layout.Rect(2, 0, 4, 1)).
		Styled("a", style.Style{}).
		OnClick(testClickMsg{ID: 1}).Styled("bcd", style.Style{}).OnClick(nil).
		Styled("e界", style.Style{}).
		Styled("gh", style.Style{}).
		Done()

	assert.Equal(t, "  cde   ", renderString(dl, 8, 1))
	if assert.Len(t, dl.interactions, 1) {
		assert.Equal(t, layout.Rect(2, 0, 2, 1), dl.interactions[0].Rect)
	}
}

func TestTextBuilder_ClipCutsTextThatStartsBeforeIt(t *testing.T) {
	dl := NewDisplayContext()
	dl.Text(0, 0, 0).Clip(layout.Rect(1, 0, 2, 1)).
		Write(lipgloss.NewStyle().Bold(true).Render("abcd")).
		Done()
	assert.Equal(t, " bc ", ansi.Strip(renderString(dl, 4, 1)))
}

func TestTextBuilder_SizedDrawsWhatLipglossDrawsForAWidth(t *testing.T) {
	base := style.Style{}.Foreground(lipgloss.Color("1")).Background(lipgloss.Color("4")).Bold(true)
	styles := []style.Style{base, base.Underline(true), base.Reverse(true), base.Strikethrough(true), {}}
	aligns := map[Align]lipgloss.Position{AlignLeft: lipgloss.Left, AlignCenter: lipgloss.Center, AlignRight: lipgloss.Right}
	for _, s := range styles {
		for align, position := range aligns {
			for _, text := range []string{"ab", "日本", "", "exact"} {
				for _, width := range []int{5, 8} {
					want, got := NewDisplayContext(), NewDisplayContext()
					want.Text(1, 0, 0).Write(s.Lipgloss().Width(width).Align(position).Render(text)).Done()
					got.Text(1, 0, 0).Sized(text, s, width, align).Done()
					assert.Equal(t, renderString(want, 10, 1), renderString(got, 10, 1), "%v %v %q %d", s, align, text, width)
				}
			}
		}
	}
}

func TestTextBuilder_PadDrawsWhatLipglossDrawsForPadding(t *testing.T) {
	for _, s := range []style.Style{
		style.Style{}.Foreground(lipgloss.Color("1")).Background(lipgloss.Color("4")).Italic(true),
		style.Style{}.Foreground(lipgloss.Color("1")).Background(lipgloss.Color("4")).Reverse(true),
	} {
		want, got := NewDisplayContext(), NewDisplayContext()
		want.Text(0, 0, 0).Write(s.Lipgloss().PaddingLeft(2).PaddingRight(1).Render("ab")).Done()
		got.Text(0, 0, 0).Pad(2, s).Styled("ab", s).Pad(1, s).Done()
		assert.Equal(t, renderString(want, 6, 1), renderString(got, 6, 1))
	}
}

func TestTextBuilder_SizedCutsTextWiderThanTheWidth(t *testing.T) {
	dl := NewDisplayContext()
	dl.Text(0, 0, 0).Sized("abcdef", style.Style{}, 4, AlignRight).Write("|").Done()
	assert.Equal(t, "abcd|", renderString(dl, 5, 1))
}

func TestTextBuilder_PreserveBackgroundKeepsTheBackgroundUnderText(t *testing.T) {
	surface := style.Style{}.Background(lipgloss.Color("4"))
	own := style.Style{}.Foreground(lipgloss.Color("1")).Background(lipgloss.Color("2"))
	fg := style.Style{}.Foreground(lipgloss.Color("1"))
	draw := func(preserve bool) *DisplayContext {
		dl := NewDisplayContext()
		dl.AddFill(layout.Rect(0, 0, 6, 1), ' ', surface, 0)
		tb := dl.Text(0, 0, 1)
		if preserve {
			tb.PreserveBackground()
		}
		tb.Write("ab").Styled("cd", fg).Styled("ef", own).Done()
		return dl
	}
	want := NewDisplayContext()
	want.Text(0, 0, 0).Styled("ab", surface).Styled("cd", fg.Inherit(surface)).Styled("ef", own).Done()
	assert.Equal(t, renderString(want, 6, 1), renderString(draw(true), 6, 1))
	assert.NotEqual(t, renderString(want, 6, 1), renderString(draw(false), 6, 1))
}

func TestTextBuilder_OnClickCoversEverythingWrittenUntilCleared(t *testing.T) {
	dl := NewDisplayContext()
	dl.Text(0, 0, 0).Write("a").OnClick("hit").Pad(1, style.Style{}).Styled("b", style.Style{}).Write("c").OnClick(nil).Write("d").Done()
	for x, want := range []any{nil, "hit", "hit", "hit", nil} {
		msg, _ := dl.ProcessMouseEvent(tea.MouseClickMsg{X: x, Y: 0, Button: tea.MouseLeft})
		assert.Equal(t, want, msg, "x=%d", x)
	}
}
