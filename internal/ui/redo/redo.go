package redo

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/confirmation"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

var _ common.ImmediateModel = (*Model)(nil)

type Model struct {
	confirmation *confirmation.Model
}

func (m *Model) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeRedo,
			Leak:    common.LeakNone,
			Handler: m,
		},
	}
}

func (m *Model) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent.(type) {
	case intents.Apply:
	case intents.Cancel:
	case intents.OptionSelect:
		return m.confirmation.Update(intent), true
	}
	return nil, false
}

func (m *Model) Init() tea.Cmd {
	return m.confirmation.Init()
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg.(type) {
	case intents.Apply:
	case intents.Cancel:
	case intents.OptionSelect:
		return m.confirmation.Update(msg)
	}
	return m.confirmation.Update(msg)
}

func (m *Model) ViewRect(dl *render.DisplayContext, box layout.Box) {
	m.confirmation.Styles.Border = theme.DefaultPalette.GetBorderStyle("redo", "", "border", false)
	m.confirmation.Styles.Frame = render.NormalBorder
	m.confirmation.Styles.Padding = 1
	dl.AddBackdrop(box.R, common.ZDialogs-1)
	m.confirmation.ViewRect(dl, box.Center(m.confirmation.Size()))
}

func NewModel(context *context.MainContext) *Model {
	output, _ := context.RunCommandImmediate(jj.OpLog(1))
	lastOperation := paddedBelow(string(output))
	model := confirmation.New(
		[]string{lastOperation, "Are you sure you want to redo last change?"},
		confirmation.WithStyleScope("redo"),
		confirmation.WithZIndex(common.ZDialogs),
		confirmation.WithOption("Yes", context.RunCommand(jj.Redo(), common.Refresh, common.Close), key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "yes"))),
		confirmation.WithOption("No", common.Close, key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n/esc", "no"))),
	)
	return &Model{
		confirmation: model,
	}
}

// paddedBelow is output with its lines padded to one width and a blank line of
// that width below it.
func paddedBelow(output string) string {
	output = strings.ReplaceAll(strings.ReplaceAll(output, "\t", "    "), "\r\n", "\n")
	lines := strings.Split(output+"\n", "\n")
	width := 0
	for _, line := range lines {
		width = max(width, ansi.StringWidth(line))
	}
	for i, line := range lines {
		lines[i] = line + strings.Repeat(" ", width-ansi.StringWidth(line))
	}
	return strings.Join(lines, "\n")
}
