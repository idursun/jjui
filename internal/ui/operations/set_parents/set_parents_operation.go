package set_parents

import (
	"log"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

var _ operations.Operation = (*Model)(nil)
var _ common.ScopeProvider = (*Model)(nil)

type Model struct {
	context  *context.MainContext
	target   *jj.Commit
	current  *jj.Commit
	toRemove map[string]bool
	toAdd    []string
	parents  []string
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeSetParents,
			Leak:    common.LeakAll,
			Handler: m,
		},
	}
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case intents.Intent:
		cmd, _ := m.HandleIntent(msg)
		return cmd
	case common.SelectionChangedMsg:
		selected, ok := msg.Item.(common.SelectedRevision)
		if !ok {
			return nil
		}
		if commit := (&jj.Commit{ChangeId: selected.ChangeId, CommitId: selected.CommitId}); !m.current.Equal(commit) {
			m.current = commit
		}
		return nil
	}
	return nil
}

func (m *Model) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent.(type) {
	case intents.StartAceJump:
		return common.StartAceJump(), true
	case intents.SetParentsToggleSelect:
		if m.current.GetChangeId() == m.target.GetChangeId() {
			return nil, true
		}

		if slices.Contains(m.parents, m.current.GetChangeId()) {
			if m.toRemove[m.current.GetChangeId()] {
				delete(m.toRemove, m.current.GetChangeId())
			} else {
				m.toRemove[m.current.GetChangeId()] = true
			}
		} else {
			changeId := m.current.GetChangeId()
			if idx := slices.Index(m.toAdd, changeId); idx >= 0 {
				m.toAdd = append(m.toAdd[:idx], m.toAdd[idx+1:]...)
			} else {
				m.toAdd = append(m.toAdd, changeId)
			}
		}
		return nil, true
	case intents.Apply:
		if len(m.toAdd) == 0 && len(m.toRemove) == 0 {
			return common.Close, true
		}

		var parents []string
		for _, changeId := range m.parents {
			if !m.toRemove[changeId] {
				parents = append(parents, changeId)
			}
		}
		parents = append(parents, m.toAdd...)

		return m.context.RunCommand(jj.SetParents(m.target.GetChangeId(), parents), common.RefreshAndSelect(m.target.GetChangeId()), common.CloseApplied), true
	case intents.Cancel:
		return common.Close, true
	}
	return nil, false
}

func (m *Model) RenderInline(tb *render.TextBuilder, commit *jj.Commit, at operations.Anchor) {
	if at != operations.AnchorBeforeChangeId {
		return
	}
	sourceMarker := theme.DefaultPalette.Get("set_parents", "", "source_marker", false).Lipgloss()
	targetMarker := theme.DefaultPalette.Get("set_parents", "", "target_marker", false).Lipgloss()
	dimmedStyle := theme.DefaultPalette.Get("set_parents", "", "dimmed", false).Lipgloss()

	changeId := commit.GetChangeId()
	switch {
	case slices.Contains(m.toAdd, changeId):
		tb.Styled("<< add >>", sourceMarker)
	case m.toRemove[changeId]:
		tb.Styled("<< remove >>", sourceMarker)
	case slices.Contains(m.parents, changeId):
		tb.Styled("<< parent >>", dimmedStyle)
	case changeId == m.target.GetChangeId():
		tb.Styled("<< to >>", targetMarker)
	}
}

func (m *Model) BlockHeight(*jj.Commit, operations.Slot, int) int { return 0 }

func (m *Model) RenderBlock(*render.DisplayContext, *jj.Commit, operations.Slot, layout.Rectangle) {}

func (m *Model) Name() string {
	return "set parents"
}

func NewModel(ctx *context.MainContext, to *jj.Commit, current *jj.Commit) *Model {
	output, err := ctx.RunCommandImmediate(jj.GetParents(to.GetChangeId()))
	if err != nil {
		log.Println("Failed to get parents for commit", to.GetChangeId())
	}
	parents := strings.Fields(string(output))
	return &Model{
		context:  ctx,
		parents:  parents,
		toRemove: make(map[string]bool),
		toAdd:    []string{},
		target:   to,
		current:  current,
	}
}
