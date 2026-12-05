package input

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

type SelectedMsg struct {
	Value string
}

type CancelledMsg struct{}

var (
	_ common.ImmediateModel = (*Model)(nil)
	_ common.Editable       = (*Model)(nil)
)

type Model struct {
	input  textinput.Model
	title  string
	prompt string
}

func (m *Model) IsEditing() bool {
	return true
}

func NewWithTitle(title string, prompt string, value string) *Model {
	ti := textinput.New()
	ti.SetWidth(40)
	ti.Prompt = prompt
	ti.SetVirtualCursor(false)
	if ti.Prompt == "" {
		ti.Prompt = "> "
	}
	if value != "" {
		ti.SetValue(value)
		ti.CursorEnd()
	}
	ti.Focus()

	return &Model{
		input:  ti,
		title:  title,
		prompt: prompt,
	}
}

func (m *Model) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeInput,
			Leak:    common.LeakNone,
			Handler: m,
		},
	}
}

func (m *Model) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent.(type) {
	case intents.Apply:
		return m.selectCurrent(), true
	case intents.Cancel:
		return newCmd(CancelledMsg{}), true
	}
	return nil, false
}

func (m *Model) Init() tea.Cmd {
	return m.input.Focus()
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case intents.Intent:
		cmd, _ := m.HandleIntent(msg)
		return cmd
	case tea.KeyMsg, tea.PasteMsg:
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return cmd
	case common.CloseViewMsg:
		return newCmd(CancelledMsg{})
	}
	return nil
}

func (m *Model) selectCurrent() tea.Cmd {
	value := m.input.Value()
	return newCmd(SelectedMsg{Value: value})
}

func (m *Model) ViewRect(dl *render.DisplayContext, box layout.Box) {
	borderStyle := theme.DefaultPalette.GetBorderStyle("input", "", "border", false)
	textStyle := theme.DefaultPalette.Get("input", "", "text", false)
	titleStyle := theme.DefaultPalette.Get("input", "", "title", false)
	surfaceStyle := theme.DefaultPalette.Get("input", "", "", false)

	is := m.input.Styles()
	is.Focused.Prompt = textStyle.Lipgloss()
	is.Blurred.Prompt = textStyle.Lipgloss()
	m.input.SetStyles(is)

	m.input.SetWidth(min(box.R.Dx()-2, 40))
	view := m.input.View()
	width, height := render.StringWidth(view), 1
	if m.title != "" {
		width, height = max(width, render.StringWidth(m.title)), 2
	}
	// A border and a column of padding on each side.
	box = box.Center(width+4, height+2)
	dl.AddBackdrop(box.R, common.ZDialogs)
	dl.AddBorder(box.R, render.RoundedBorder, borderStyle, common.ZDialogs)
	content := box.Inset(1)
	dl.AddFill(content.R, ' ', surfaceStyle, common.ZDialogs)
	tb := dl.Text(content.R.Min.X+1, content.R.Min.Y, common.ZDialogs).Clip(content.R).PreserveBackground()
	if m.title != "" {
		tb.Styled(m.title, titleStyle).NewLine()
	}
	tb.Cursor(m.input.Cursor()).Write(view).Done()
}

func newCmd(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}

func ShowWithTitle(title string, prompt string, value string) tea.Cmd {
	return func() tea.Msg {
		return common.ShowInputMsg{Title: title, Prompt: prompt, Value: value}
	}
}
