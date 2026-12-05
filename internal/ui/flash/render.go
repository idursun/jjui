package flash

import (
	"strings"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

const commandMarkWidth = 3

type CardRenderer struct{}

func NewCardRenderer() CardRenderer {
	return CardRenderer{}
}

// card is a flash card's content, cut into lines that fit, drawn inside a
// border with a column of padding on each side.
type card struct {
	lines  []string
	width  int
	border style.Style
}

// Size is the width and height the card is drawn in.
func (c card) Size() (int, int) {
	return c.width + 4, len(c.lines) + 2
}

// draw draws the card into rect over the background of surface.
func (c card) draw(dl *render.DisplayContext, rect layout.Rectangle, surface style.Style, z int) {
	dl.AddBorder(rect, render.NormalBorder, c.border.Background(surface.GetBackground()), z)
	content := rect.Inset(1)
	tb := dl.Text(content.Min.X+1, content.Min.Y, z).Clip(content).PreserveBackground()
	for i, line := range c.lines {
		if i > 0 {
			tb.NewLine()
		}
		tb.Write(line)
	}
	tb.Done()
}

func (r CardRenderer) RenderMessage(command, text string, commandErr error, maxWidth int) card {
	return r.renderCard(command, text, commandErr, maxWidth, true)
}

func (r CardRenderer) RenderHistoryEntry(entry commandHistoryEntry, maxWidth int, selected bool) card {
	return r.renderCard(entry.Command, entry.Text, entry.Err, maxWidth, selected)
}

func (r CardRenderer) RenderRunningCommand(command, indicator string, maxWidth int) card {
	return r.wrapCard(r.renderCommandLine(command, nil, true, indicator), maxWidth)
}

// renderCard leaves backgrounds to the surface the card is drawn on.
func (r CardRenderer) renderCard(command, text string, commandErr error, maxWidth int, showBody bool) card {
	successStyle := theme.DefaultPalette.Get("flash", "", "success", false)
	errorStyle := theme.DefaultPalette.Get("flash", "", "error", false)

	statusStyle := successStyle
	if commandErr != nil {
		statusStyle = errorStyle
	}

	var parts []string
	if command != "" {
		parts = append(parts, r.renderCommandLine(command, commandErr, false, ""))
	}
	if showBody {
		bodyText := text
		if commandErr != nil {
			bodyText = commandErr.Error()
		}
		if bodyText != "" {
			bodyText = replayTerminalOutput(bodyText)
			parts = append(parts, withoutBackground(statusStyle).Lipgloss().Render(bodyText))
		}
	}

	return r.wrapCard(strings.Join(parts, "\n"), maxWidth, statusStyle)
}

// wrapCard wraps content wider than maxWidth to it. The border takes the
// foreground of borderStyle, or of the flash text without one.
func (r CardRenderer) wrapCard(content string, maxWidth int, borderStyle ...style.Style) card {
	width := render.BlockWidth(content)
	content = strings.ReplaceAll(content, "\t", "    ")
	if width > maxWidth && maxWidth > 0 {
		content, width = render.Wrap(content, maxWidth), maxWidth
	} else {
		width = render.BlockWidth(content)
	}
	border := theme.DefaultPalette.Get("flash", "", "text", false)
	// An unset foreground is NoColor, never nil.
	if len(borderStyle) > 0 {
		if _, unset := borderStyle[0].GetForeground().(lipgloss.NoColor); !unset {
			border = borderStyle[0]
		}
	}
	return card{
		lines:  strings.Split(content, "\n"),
		width:  width,
		border: style.Style{}.Foreground(border.GetForeground()),
	}
}

func (r CardRenderer) renderCommandLine(command string, commandErr error, running bool, indicator string) string {
	if command == "" {
		return ""
	}
	successStyle := withoutBackground(theme.DefaultPalette.Get("flash", "", "success", false)).Lipgloss()
	errorStyle := withoutBackground(theme.DefaultPalette.Get("flash", "", "error", false)).Lipgloss()
	textStyle := withoutBackground(theme.DefaultPalette.Get("flash", "", "text", false)).Lipgloss()
	matchedStyle := withoutBackground(theme.DefaultPalette.Get("flash", "", "matched", false)).Lipgloss()

	mark := successStyle.Width(commandMarkWidth).Render("✓ ")
	if running {
		mark = textStyle.Width(commandMarkWidth).Render(indicator + " ")
	} else if commandErr != nil {
		mark = errorStyle.Width(commandMarkWidth).Render("✗ ")
	}
	return mark + colorizeCommand(command, textStyle, matchedStyle)
}

func withoutBackground(s style.Style) style.Style {
	return s.Background(nil)
}

// replayTerminalOutput replays captured command output through an offscreen
// terminal buffer. Applied to the rendering of flash message and command
// history
func replayTerminalOutput(content string) string {
	width := 1
	for field := range strings.FieldsFuncSeq(content, func(r rune) bool {
		return r == '\r' || r == '\n'
	}) {
		// finds the max width of the content
		width = max(width, render.StringWidth(field))
	}

	height := strings.Count(content, "\n") + 1
	// builds an offscreen terminal and draws the content
	buf := render.NewScreenBuffer(width, height)
	uv.NewStyledString(content).Draw(buf, layout.Rect(0, 0, width, height))
	return buf.Render()
}

func colorizeCommand(cmd string, textStyle, matchedStyle lipgloss.Style) string {
	tokens := strings.Split(strings.ReplaceAll(cmd, "\n", "⏎"), " ")
	var b strings.Builder
	for i, token := range tokens {
		if i > 0 {
			b.WriteByte(' ')
		}
		if strings.HasPrefix(token, "-") {
			b.WriteString(matchedStyle.Render(token))
		} else {
			b.WriteString(textStyle.Render(token))
		}
	}
	return b.String()
}
