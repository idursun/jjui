package flash

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
)

func TestCardRenderer_InterpretsCarriageReturnsInCommandError(t *testing.T) {
	rendered := NewCardRenderer().RenderMessage(
		"jj git push",
		"",
		errors.New("git: first\rgit: second\r\nfatal: failed"),
		80,
	)
	plain := drawn(rendered)

	assert.NotContains(t, plain, "\r")
	assert.NotContains(t, plain, "git: first")
	assert.Contains(t, plain, "git: second")
	assert.Contains(t, plain, "fatal: failed")

	for line := range strings.SplitSeq(plain, "\n") {
		assert.True(t, strings.HasPrefix(line, "│") || strings.HasPrefix(line, "┌") || strings.HasPrefix(line, "└"))
		assert.True(t, strings.HasSuffix(line, "│") || strings.HasSuffix(line, "┐") || strings.HasSuffix(line, "┘"))
	}
}

func TestCardRenderer_InterpretsCarriageReturnsInHistoryOutput(t *testing.T) {
	rendered := NewCardRenderer().RenderHistoryEntry(commandHistoryEntry{
		Command: "jj git push",
		Text:    "first\rsecond\r\nthird",
	}, 80, true)
	plain := drawn(rendered)

	assert.NotContains(t, plain, "\r")
	assert.NotContains(t, plain, "first")
	assert.Regexp(t, `(?m)^│ second +│$`, plain)
	assert.Regexp(t, `(?m)^│ third +│$`, plain)
}

func TestCardRenderer_RendersGitSidebandOutputLikeTerminal(t *testing.T) {
	output := "git: bad configuration option        \rgit: \n" +
		"git: terminating        \rgit: \n" +
		"remote: failed        \rremote: \n"

	rendered := NewCardRenderer().RenderMessage(
		"jj git push",
		"",
		errors.New(output),
		80,
	)
	plain := drawn(rendered)

	assert.Equal(t, 2, strings.Count(plain, "git:"))
	assert.Equal(t, 1, strings.Count(plain, "remote:"))
	assert.NotRegexp(t, `(?m)^│ git: +│$`, plain)
	assert.NotRegexp(t, `(?m)^│ remote: +│$`, plain)
}

// drawn is the card's text as it is drawn, without trailing blanks.
func drawn(c card) string {
	w, h := c.Size()
	dl := render.NewDisplayContext()
	c.draw(dl, layout.Rect(0, 0, w, h), style.Style{}, 0)
	return trimLinePadding(ansi.Strip(test.RenderDisplay(dl, w, h)))
}

func trimLinePadding(s string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}

func TestReplayTerminalOutput(t *testing.T) {
	output := "git: bad configuration option        \rgit: \n" +
		"git: terminating        \rgit: \n" +
		"remote: failed        \rremote: \n"

	assert.Equal(t,
		"git: bad configuration option\n"+
			"git: terminating\n"+
			"remote: failed\n",
		trimLinePadding(ansi.Strip(replayTerminalOutput(output))),
	)
}

func TestRenderMark_PadsAsLipglossWidth(t *testing.T) {
	for _, s := range []style.Style{
		{},
		style.Style{}.Foreground(ansi.Green),
		style.Style{}.Foreground(ansi.Red).Background(ansi.Blue).Bold(true),
		style.Style{}.Reverse(true).Foreground(ansi.Yellow),
		style.Style{}.Underline(true).UnderlineColor(ansi.Magenta),
	} {
		for _, mark := range []string{"✓ ", "⣾ ", "", "abc"} {
			assert.Equal(t, s.Lipgloss().Width(commandMarkWidth).Render(mark), renderMark(mark, s))
		}
	}
}
