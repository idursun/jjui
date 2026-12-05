package abandon

import (
	"github.com/idursun/jjui/internal/style"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/parser"
	"github.com/idursun/jjui/internal/screen"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

var (
	_ operations.Operation       = (*Operation)(nil)
	_ operations.SegmentRenderer = (*Operation)(nil)
	_ common.ScopeProvider       = (*Operation)(nil)
)

type selectionType int

const (
	selectionTypeRevision selectionType = iota
	selectionTypeDescendants
)

type selections struct {
	items map[string]selectionType
}

type Operation struct {
	context           *context.MainContext
	selectedRevisions jj.SelectedRevisions
	selections        selections
	current           *jj.Commit
}

type addSelectionMsg struct {
	jj.SelectedRevisions
}

func (a *Operation) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeAbandon,
			Leak:    common.LeakAll,
			Handler: a,
		},
	}
}

func (a *Operation) Init() tea.Cmd {
	return nil
}

func (a *Operation) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case intents.Intent:
		cmd, _ := a.HandleIntent(msg)
		return cmd
	case common.SelectionChangedMsg:
		selected, ok := msg.Item.(common.SelectedRevision)
		if !ok {
			return nil
		}
		if commit := (&jj.Commit{ChangeId: selected.ChangeId, CommitId: selected.CommitId}); !a.current.Equal(commit) {
			a.current = commit
		}
		return nil
	case addSelectionMsg:
		a.selectedRevisions = msg.SelectedRevisions
	}
	return nil
}

func (a *Operation) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent := intent.(type) {
	case intents.StartAceJump:
		return common.StartAceJump(), true
	case intents.Apply:
		if len(a.selectedRevisions.Revisions) == 0 {
			return nil, true
		}
		return a.context.RunCommand(jj.Abandon(a.selectedRevisions, intent.Force, config.Current.Revisions.Abandon.RetainBookmarks), common.Refresh, common.CloseApplied), true
	case intents.AbandonToggleSelect:
		if a.current == nil {
			return nil, true
		}
		a.selections.toggle(a.current.GetChangeId(), selectionTypeRevision)
		return a.refreshSelectedRevisionsCmd(), true
	case intents.AbandonSelectDescendants:
		if a.current == nil {
			return nil, true
		}
		a.selections.toggle(a.current.GetChangeId(), selectionTypeDescendants)
		return a.refreshSelectedRevisionsCmd(), true
	case intents.Cancel:
		return common.Close, true
	}
	return nil, false
}

func (a *Operation) RenderInline(tb *render.TextBuilder, commit *jj.Commit, at operations.Anchor) {
	if at != operations.AnchorBeforeChangeId {
		return
	}

	sourceMarkerStyle := theme.DefaultPalette.Get("abandon", "", "source_marker", false)
	if a.selections.has(commit.GetChangeId(), selectionTypeDescendants) {
		tb.Styled("<< abandon descendants of >>", sourceMarkerStyle)
	} else if a.selections.has(commit.GetChangeId(), selectionTypeRevision) {
		tb.Styled("<< abandon >>", sourceMarkerStyle)
	}
}

func (a *Operation) BlockHeight(*jj.Commit, operations.Slot, int) int { return 0 }

func (a *Operation) RenderBlock(*render.DisplayContext, *jj.Commit, operations.Slot, layout.Rectangle) {
}

func (a *Operation) RenderSegment(tb *render.TextBuilder, currentStyle style.Style, segment *screen.Segment, row parser.Row) bool {
	if row.Commit == nil || !a.selectedRevisions.Contains(row.Commit) {
		return false
	}
	tb.Styled(segment.Text, currentStyle.Strikethrough(true))
	return true
}

func (a *Operation) refreshSelectedRevisionsCmd() tea.Cmd {
	parts := make([]string, 0, len(a.selections.items))
	for changeId, t := range a.selections.items {
		switch {
		case changeId == "":
		case t == selectionTypeDescendants:
			parts = append(parts, changeId+"::")
		default:
			parts = append(parts, changeId)
		}
	}
	revset := strings.Join(parts, " | ")
	if revset == "" {
		a.selectedRevisions = jj.NewSelectedRevisions()
		return nil
	}
	return func() tea.Msg {
		bytes, err := a.context.RunCommandImmediate(jj.GetIdsFromRevset(revset))
		if err != nil {
			return common.CommandCompletedMsg{Err: err}
		}
		trimmed := strings.TrimSpace(string(bytes))
		if trimmed == "" {
			return addSelectionMsg{jj.NewSelectedRevisions()}
		}
		var revisions []*jj.Commit
		for id := range strings.SplitSeq(trimmed, "\n") {
			revisions = append(revisions, &jj.Commit{ChangeId: id})
		}
		return addSelectionMsg{jj.NewSelectedRevisions(revisions...)}
	}
}

func (a *Operation) Name() string {
	return "abandon"
}

func NewOperation(context *context.MainContext, selectedRevisions jj.SelectedRevisions, current *jj.Commit) *Operation {
	selectionItems := make(map[string]selectionType, len(selectedRevisions.Revisions))
	for _, revision := range selectedRevisions.Revisions {
		if revision == nil {
			continue
		}
		changeId := revision.GetChangeId()
		if changeId == "" {
			continue
		}
		selectionItems[changeId] = selectionTypeRevision
	}
	return &Operation{
		context:           context,
		selectedRevisions: selectedRevisions,
		selections:        selections{items: selectionItems},
		current:           current,
	}
}

func (s *selections) toggle(changeId string, t selectionType) {
	if changeId == "" {
		return
	}
	if s.items == nil {
		s.items = make(map[string]selectionType)
	}
	if existing, ok := s.items[changeId]; ok && existing == t {
		delete(s.items, changeId)
		return
	}
	s.items[changeId] = t
}

func (s *selections) has(changeId string, t selectionType) bool {
	if s.items == nil {
		return false
	}
	selectedType, ok := s.items[changeId]
	return ok && selectedType == t
}
