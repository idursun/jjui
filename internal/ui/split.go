package ui

import (
	"log"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/preview"
	"github.com/idursun/jjui/internal/ui/revisions"
	"github.com/idursun/jjui/internal/ui/split"
)

const previewContentID = "preview"

// hiddenPreviewScope stands in for the preview's scope while it is hidden, so
// the keys that show it still reach it.
type hiddenPreviewScope struct{ m *Model }

func (s hiddenPreviewScope) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	return s.m.handleSplitIntent(intent)
}

func (s hiddenPreviewScope) Update(tea.Msg) tea.Cmd { return nil }

func (m *Model) initSplitContainer() {
	state := split.NewSplitState(config.Current.Preview.WidthPercentage)
	position, err := config.GetPreviewPosition(config.Current)
	if err != nil {
		log.Fatal(err)
	}
	switch position {
	case config.PreviewPositionBottom:
		state.SetPlacement(split.PlacementBottom)
	case config.PreviewPositionRight:
		state.SetPlacement(split.PlacementRight)
	default:
		state.SetPlacement(split.PlacementAuto)
	}

	m.splitContainer = split.NewSplitContainer(state)
	m.splitContainer.OnPrimaryFocus = m.revisions.SetFocused
	m.splitContainer.RegisterContent(previewContentID, preview.New(m.context))
	if config.Current.Preview.ShowAtStart {
		_, _ = m.splitContainer.ShowContent(previewContentID)
	}
}

func (m *Model) selectionChanged() tea.Cmd {
	return common.SelectionChanged(m.context.Selection().Highlighted)
}

func (m *Model) handleSplitMsg(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case common.ShowPreview:
		cmd, shown := m.splitContainer.ShowContent(previewContentID)
		m.splitContainer.FocusPrimary()
		if shown {
			return tea.Batch(cmd, m.selectionChanged()), true
		}
		return cmd, true
	case revisions.ItemClickedMsg, revisions.PaneClickedMsg:
		m.splitContainer.FocusPrimary()
	case split.SplitDragMsg:
		m.splitContainer.StartDrag(msg)
	}
	return nil, false
}

func (m *Model) handleSplitIntent(intent intents.Intent) (tea.Cmd, bool) {
	if m.splitContainer.ContentFocused() {
		if cmd, handled := common.RouteIntent(m.splitContainer.Scopes(nil), intent); handled {
			return cmd, true
		}
	}

	switch msg := intent.(type) {
	case intents.PreviewToggle:
		cmd, _ := m.splitContainer.ToggleContent(previewContentID)
		m.splitContainer.FocusPrimary()
		return tea.Batch(cmd, m.selectionChanged()), true
	case intents.PreviewToggleBottom:
		cmd, shown := m.splitContainer.ShowContent(previewContentID)
		m.splitContainer.FocusPrimary()
		m.splitContainer.TogglePosition()
		if shown {
			return tea.Batch(cmd, m.selectionChanged()), true
		}
		return cmd, true
	case intents.PreviewExpand:
		m.splitContainer.Resize(config.Current.Preview.WidthIncrementPercentage)
		return nil, true
	case intents.PreviewShrink:
		m.splitContainer.Resize(-config.Current.Preview.WidthIncrementPercentage)
		return nil, true
	case intents.PreviewSetSize:
		m.splitContainer.SetSize(msg.Percent)
		cmd, shown := m.splitContainer.ShowContent(previewContentID)
		m.splitContainer.FocusPrimary()
		if shown {
			return tea.Batch(cmd, m.selectionChanged()), true
		}
		return cmd, true
	case intents.PreviewShow:
		cmd, _ := m.splitContainer.ShowContent(previewContentID)
		m.splitContainer.FocusPrimary()
		return tea.Batch(cmd, m.splitContainer.Update(msg)), true
	}
	return nil, false
}

func (m *Model) updateSplit(msg tea.Msg) tea.Cmd {
	return m.splitContainer.Update(msg)
}

func (m *Model) splitScopes(primary []common.Scope) []common.Scope {
	scopes := m.splitContainer.Scopes(primary)
	if m.splitContainer.ContentFocused() || slices.ContainsFunc(scopes, func(s common.Scope) bool { return s.Name == actions.ScopeUiPreview }) {
		return scopes
	}
	return append(scopes, common.Scope{
		Name:    actions.ScopeUiPreview,
		Leak:    common.LeakAll,
		Global:  true,
		Handler: hiddenPreviewScope{m},
	})
}

func (m *Model) renderSplit(primary common.ImmediateModel, box layout.Box) {
	m.splitContainer.Render(m.displayContext, box, primary)
}

func (m *Model) updateSplitAutoPosition() {
	m.splitContainer.SetAutoPosition(m.height >= m.width/2)
}

func (m *Model) handleSplitMouseMsg(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.MouseReleaseMsg:
		m.splitContainer.EndDrag()
	case tea.MouseMotionMsg:
		mouse := msg.Mouse()
		m.splitContainer.DragTo(mouse.X, mouse.Y)
	}
}
