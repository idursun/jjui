package new_between

import (
	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	appContext "github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

var _ operations.Operation = (*Operation)(nil)
var _ common.ScopeProvider = (*Operation)(nil)
var _ common.ScopeHandler = (*Operation)(nil)

type Operation struct {
	context      *appContext.MainContext
	insertAfter  jj.SelectedRevisions
	insertBefore jj.SelectedRevisions
	current      *jj.Commit
}

func (o *Operation) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeNewBetween,
			Leak:    common.LeakAll,
			Handler: o,
		},
	}
}

func (o *Operation) Init() tea.Cmd {
	return nil
}

func (o *Operation) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case common.SelectionChangedMsg:
		selected, ok := msg.Item.(common.SelectedRevision)
		if !ok {
			return nil
		}
		o.current = &jj.Commit{ChangeId: selected.ChangeId, CommitId: selected.CommitId}
		return nil
	case intents.Intent:
		cmd, _ := o.HandleIntent(msg)
		return cmd
	default:
		return nil
	}
}

func (o *Operation) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent.(type) {
	case intents.Cancel:
		return common.Close, true
	case intents.Apply:
		insertBefore := o.insertBefore
		if len(insertBefore.Revisions) == 0 {
			insertBefore = jj.NewSelectedRevisions(o.current)
		}
		if len(o.insertAfter.Revisions) == 0 && len(insertBefore.Revisions) == 0 {
			return nil, true
		}
		args := jj.NewInsert(o.insertAfter, insertBefore)
		// jj rejects inserting both after and before the same commit; fall back to a normal child commit.
		if len(o.insertAfter.Revisions) == 1 && len(insertBefore.Revisions) == 1 && o.insertAfter.Revisions[0].Equal(insertBefore.Revisions[0]) {
			args = jj.New(o.insertAfter)
		}
		return tea.Sequence(
			common.Close,
			o.context.RunCommand(args, common.RefreshAndSelect("@")),
		), true
	case intents.NewBetweenToggleInsertBefore:
		o.insertBefore = o.insertBefore.Toggle(o.current)
		return nil, true
	}
	return nil, false
}

func (o *Operation) RenderInline(tb *render.TextBuilder, commit *jj.Commit, at operations.Anchor) {
	if at != operations.AnchorBeforeChangeId {
		return
	}

	sourceMarkerStyle := theme.DefaultPalette.Get("new", "", "source_marker", false).Lipgloss()
	targetMarkerStyle := theme.DefaultPalette.Get("new", "", "target_marker", false).Lipgloss()
	isInsertBefore := false
	if len(o.insertBefore.Revisions) > 0 {
		isInsertBefore = o.insertBefore.Contains(commit)
	} else {
		isInsertBefore = o.current != nil && o.current.GetChangeId() == commit.GetChangeId()
	}

	if o.insertAfter.Contains(commit) {
		tb.Styled("<< after this >>", sourceMarkerStyle)
	} else if isInsertBefore {
		tb.Styled("<< before this >>", targetMarkerStyle)
	}
}

func (o *Operation) BlockHeight(*jj.Commit, operations.Slot, int) int { return 0 }

func (o *Operation) RenderBlock(*render.DisplayContext, *jj.Commit, operations.Slot, layout.Rectangle) {
}

func (o *Operation) Name() string {
	return "new.between"
}

func New(context *appContext.MainContext, insertAfter jj.SelectedRevisions, current *jj.Commit) *Operation {
	return &Operation{context: context, insertAfter: insertAfter, current: current}
}
