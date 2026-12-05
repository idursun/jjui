package preview

import (
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

var _ common.ImmediateModel = (*Model)(nil)

type Model struct {
	view        viewport.Model
	content     string
	commandLine string
	contentItem common.SelectedItem
	context     *context.MainContext
}

const (
	debounceId       = "preview-refresh"
	debounceDuration = 50 * time.Millisecond
)

type previewMsg struct {
	msg tea.Msg
}

type updatePreviewContentMsg struct {
	contentItem common.SelectedItem
	content     string
	command     string
}

type ScrollMsg struct {
	Delta      int
	Horizontal bool
}

func newScrollMsg(msg tea.MouseMsg) tea.Msg {
	delta, horizontal := render.WheelDelta(msg)
	return ScrollMsg{Delta: delta, Horizontal: horizontal}
}

func (m *Model) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeUiPreview,
			Leak:    common.LeakAll,
			Global:  true,
			Handler: m,
		},
	}
}

func (m *Model) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch msg := intent.(type) {
	case intents.PreviewScroll:
		switch msg.Kind {
		case intents.PreviewScrollUp:
			return m.Scroll(-1), true
		case intents.PreviewScrollDown:
			return m.Scroll(1), true
		case intents.PreviewPageUp:
			return m.PageUp(), true
		case intents.PreviewPageDown:
			return m.PageDown(), true
		case intents.PreviewHalfPageUp:
			return m.HalfPageUp(), true
		case intents.PreviewHalfPageDown:
			return m.HalfPageDown(), true
		}
		return nil, true
	}
	return nil, false
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) OnShow() tea.Cmd {
	m.reset()
	return nil
}

func (m *Model) OnHide() {}

func (m *Model) SetFocused(bool) {}

func (m *Model) Scroll(delta int) tea.Cmd {
	if delta > 0 {
		m.view.ScrollDown(delta)
	} else if delta < 0 {
		m.view.ScrollUp(-delta)
	}
	return nil
}

func (m *Model) ScrollHorizontal(delta int) tea.Cmd {
	if delta > 0 {
		m.view.ScrollRight(delta)
	} else if delta < 0 {
		m.view.ScrollLeft(-delta)
	}

	return nil
}

func (m *Model) HalfPageDown() tea.Cmd {
	m.view.HalfPageDown()
	return nil
}

func (m *Model) HalfPageUp() tea.Cmd {
	m.view.HalfPageUp()
	return nil
}

func (m *Model) PageDown() tea.Cmd {
	m.view.PageDown()
	return nil
}

func (m *Model) PageUp() tea.Cmd {
	m.view.PageUp()
	return nil
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(previewMsg); ok {
		msg = k.msg
	}
	switch msg := msg.(type) {
	case ScrollMsg:
		if msg.Horizontal {
			m.ScrollHorizontal(msg.Delta)
		} else {
			m.Scroll(msg.Delta)
		}
	case intents.PreviewShow:
		m.SetContent(msg.Content)
		return nil
	case common.SelectionChangedMsg:
		return m.refreshPreviewForItem(m.context.Selection().Highlighted, false)
	case common.RefreshMsg:
		return m.refreshPreviewForItem(m.context.Selection().Highlighted, true)
	case updatePreviewContentMsg:
		sameItem := m.contentItem != nil && m.contentItem.Equal(msg.contentItem)
		yOffset, xOffset := m.view.YOffset(), m.view.XOffset()
		m.contentItem = msg.contentItem
		m.SetContent(msg.content)
		m.commandLine = msg.command
		if sameItem {
			m.view.SetYOffset(yOffset)
			m.view.SetXOffset(xOffset)
		}
		return nil
	}
	return nil
}

func (m *Model) SetContent(content string) {
	content = strings.ReplaceAll(content, "\r", "")
	if strings.ContainsRune(content, '\t') {
		lines := strings.Split(content, "\n")
		for i, line := range lines {
			lines[i] = render.ExpandTabs(line)
		}
		content = strings.Join(lines, "\n")
	}
	m.reset()
	m.commandLine = ""
	m.content = content
	m.view.SetContent(content)
}

func (m *Model) ViewRect(dl *render.DisplayContext, box layout.Box) {
	surfaceStyle := theme.DefaultPalette.Get("preview", "", "", false).Lipgloss()
	dl.AddFill(box.R, ' ', surfaceStyle, render.ZPreview)

	body := box.R
	if m.commandLine != "" && box.R.Dy() > 1 {
		dimmed := theme.DefaultPalette.Get("preview", "", "dimmed", false).Lipgloss()
		line := ansi.Truncate(m.commandLine, box.R.Dx(), "")
		dl.AddDraw(layout.Rect(box.R.Min.X, box.R.Min.Y, box.R.Dx(), 1), dimmed.Render(line), render.ZPreview, render.PreserveBackground())
		body = layout.Rect(box.R.Min.X, box.R.Min.Y+1, box.R.Dx(), box.R.Dy()-1)
	}
	m.view.SetWidth(body.Dx())
	m.view.SetHeight(body.Dy())
	dl.AddDraw(body, m.view.View(), render.ZPreview, render.PreserveBackground())

	scrollRect := layout.Rect(box.R.Min.X, box.R.Min.Y, box.R.Dx(), box.R.Dy())
	dl.AddInteractionFn(scrollRect, newScrollMsg, render.InteractionScroll, render.ZPreview)
}

func (m *Model) reset() {
	m.view.SetYOffset(0)
	m.view.SetXOffset(0)
}

// A refresh re-runs the command for the same item because the repository may have changed under it.
func (m *Model) refreshPreviewForItem(item common.SelectedItem, force bool) tea.Cmd {
	return common.Debounce(debounceId, debounceDuration, func() tea.Msg {
		kind, value, changeId, commitId := "node", "", "", ""
		switch sel := item.(type) {
		case common.SelectedFile:
			kind, value, changeId, commitId = "file", sel.File.Escaped(), sel.ChangeId, sel.CommitId
		case common.SelectedRevision:
			if sel.ObjectKind != "" {
				kind = sel.ObjectKind
			}
			value, changeId, commitId = sel.ObjectValue, sel.ChangeId, sel.CommitId
		case common.SelectedCommit:
			kind, value, commitId = "evolog", sel.CommitId, sel.CommitId
		case common.SelectedOperation:
			kind, value = "operation", sel.OperationId
		}
		object, ok := config.Current.Preview.Object[kind]
		if !ok {
			object = config.Current.Preview.Object["node"]
		}
		if len(object.Command) == 0 {
			return nil
		}
		args := jj.TemplatedArgs(object.Command, map[string]string{
			jj.RevsetPlaceholder:         m.context.CurrentRevset,
			jj.ObjectValuePlaceholder:    value,
			jj.ObjectChangeIdPlaceholder: changeId,
			jj.ObjectCommitIdPlaceholder: commitId,
			jj.PreviewWidthPlaceholder:   strconv.Itoa(m.view.Width()),
		})

		env := []string{
			// The preview subprocess does not run in a pane-sized PTY, so let
			// width-sensitive tools like `jj diff` see the preview size via the
			// conventional terminal size environment variables.
			"DFT_WIDTH=" + strconv.Itoa(m.view.Width()), // difftastic
			"COLUMNS=" + strconv.Itoa(m.view.Width()),
			"LINES=" + strconv.Itoa(m.view.Height()),
		}
		if !force && m.contentItem != nil && m.contentItem.Equal(item) {
			return nil
		}
		output, err := m.context.RunCommandImmediateWithEnv(args, env)
		content := string(output)
		if err != nil {
			content = err.Error()
		}
		return updatePreviewContentMsg{
			contentItem: item,
			content:     strings.TrimRight(content, " \t\r\n"),
			command:     "jj " + strings.Join(args, " "),
		}
	})
}

func New(context *context.MainContext) *Model {
	return &Model{
		context: context,
	}
}
