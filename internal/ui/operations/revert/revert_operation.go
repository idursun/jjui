package revert

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/jj/source"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/operations/target_picker"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

var (
	targetToFlags = map[intents.ModeTarget]string{
		intents.ModeTargetAfter:       "--insert-after",
		intents.ModeTargetBefore:      "--insert-before",
		intents.ModeTargetDestination: "--onto",
	}
)

var _ operations.Operation = (*Operation)(nil)
var _ common.ScopeProvider = (*Operation)(nil)

type Operation struct {
	context        *context.MainContext
	From           jj.SelectedRevisions
	InsertStart    *jj.Commit
	To             *jj.Commit
	Target         intents.ModeTarget
	targetName     string
	highlightedIds []string
}

func (r *Operation) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeRevert,
			Leak:    common.LeakAll,
			Handler: r,
		},
	}
}

func (r *Operation) Init() tea.Cmd {
	return nil
}

func (r *Operation) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case target_picker.TargetSelectedMsg:
		r.targetName = strings.TrimSpace(msg.Target)
		cmd, _ := r.HandleIntent(intents.Apply{Force: msg.Force})
		return cmd
	case common.SelectionChangedMsg:
		selected, ok := msg.Item.(common.SelectedRevision)
		if !ok {
			return nil
		}
		return r.setSelectedRevision(&jj.Commit{ChangeId: selected.ChangeId, CommitId: selected.CommitId})
	case intents.Intent:
		cmd, _ := r.HandleIntent(msg)
		return cmd
	}
	return nil
}

func (r *Operation) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent := intent.(type) {
	case intents.StartAceJump:
		return common.StartAceJump(), true
	case intents.RevertSetTarget:
		r.Target = intent.Target
		if r.Target == intents.ModeTargetInsert {
			r.InsertStart = r.To
		}
		return nil, true
	case intents.RevertOpenTargetPicker:
		return common.OpenTargetPicker(source.BookmarkSource{}, source.TagSource{}), true
	case intents.Apply:
		if r.Target == intents.ModeTargetInsert {
			insertAfter := r.InsertStart.GetChangeId()
			insertBefore := r.targetArg()
			return r.context.RunCommand(jj.RevertInsert(r.From, insertAfter, insertBefore), common.RefreshAndSelect(r.From.Last()), common.CloseApplied), true
		}
		source := "--revisions"
		target := targetToFlags[r.Target]
		return r.context.RunCommand(jj.Revert(r.From, r.targetArg(), source, target), common.RefreshAndSelect(r.From.Last()), common.CloseApplied), true
	case intents.Cancel:
		return common.Close, true
	}
	return nil, false
}

func (r *Operation) setSelectedRevision(commit *jj.Commit) tea.Cmd {
	if r.To.Equal(commit) {
		return nil
	}
	r.highlightedIds = nil
	r.To = commit
	r.highlightedIds = r.From.GetIds()
	return nil
}

func (r *Operation) RenderInline(tb *render.TextBuilder, commit *jj.Commit, at operations.Anchor) {
	if at != operations.AnchorBeforeChangeId {
		return
	}
	sourceMarkerStyle := theme.DefaultPalette.Get("revert", "", "source_marker", false).Lipgloss()
	changeId := commit.GetChangeId()
	switch {
	case slices.Contains(r.highlightedIds, changeId):
		tb.Styled("<< revert >>", sourceMarkerStyle)
	case r.Target == intents.ModeTargetInsert && r.InsertStart.GetChangeId() == changeId:
		tb.Styled("<< after this >>", sourceMarkerStyle)
	case r.Target == intents.ModeTargetInsert && r.To.GetChangeId() == changeId:
		tb.Styled("<< before this >>", sourceMarkerStyle)
	}
}

// targetSlot is where the line describing the revert goes.
func (r *Operation) targetSlot() operations.Slot {
	if r.Target == intents.ModeTargetBefore || r.Target == intents.ModeTargetInsert {
		return operations.SlotAfter
	}
	return operations.SlotBefore
}

func (r *Operation) BlockHeight(commit *jj.Commit, slot operations.Slot, _ int) int {
	if slot == r.targetSlot() && r.To != nil && r.To.GetChangeId() == commit.GetChangeId() {
		return 1
	}
	return 0
}

func (r *Operation) targetVerb() string {
	switch r.Target {
	case intents.ModeTargetDestination:
		return "onto"
	case intents.ModeTargetAfter:
		return "after"
	case intents.ModeTargetBefore:
		return "before"
	case intents.ModeTargetInsert:
		return "insert"
	}
	return ""
}

func (r *Operation) RenderBlock(dl *render.DisplayContext, _ *jj.Commit, _ operations.Slot, rect layout.Rectangle) {
	changeIdStyle := theme.DefaultPalette.Get("revert", "", "change_id", false).Lipgloss()
	dimmedStyle := theme.DefaultPalette.Get("revert", "", "dimmed", false).Lipgloss()
	targetMarkerStyle := theme.DefaultPalette.Get("revert", "", "target_marker", false).Lipgloss()

	source := "revision "
	if len(r.From.Revisions) > 0 {
		source = "revisions "
	}

	tb := dl.Text(rect.Min.X, rect.Min.Y, 0)
	if r.Target == intents.ModeTargetInsert {
		tb.Styled("<< insert >>", targetMarkerStyle).
			Write(" ").
			Styled(source, dimmedStyle).
			Styled(strings.Join(r.From.GetIds(), " "), changeIdStyle).
			Styled(" between ", dimmedStyle).
			Styled(r.InsertStart.GetChangeId(), changeIdStyle).
			Styled(" and ", dimmedStyle).
			Styled(r.To.GetChangeId(), changeIdStyle).
			Done()
		return
	}
	verb := r.targetVerb()
	tb.Styled("<< "+verb+" >>", targetMarkerStyle).
		Styled(" revert ", dimmedStyle).
		Styled(source, dimmedStyle).
		Styled(strings.Join(r.From.GetIds(), " "), changeIdStyle).
		Styled(" "+verb+" ", dimmedStyle).
		Styled(r.To.GetChangeId(), changeIdStyle).
		Done()
}

func (r *Operation) Name() string {
	return "revert"
}

func (r *Operation) targetArg() string {
	if strings.TrimSpace(r.targetName) != "" {
		return r.targetName
	}
	if r.To != nil {
		return r.To.GetChangeId()
	}
	return ""
}

func NewOperation(context *context.MainContext, from jj.SelectedRevisions, current *jj.Commit, target intents.ModeTarget) *Operation {
	op := &Operation{
		context: context,
		From:    from,
		Target:  target,
	}
	op.setSelectedRevision(current)
	return op
}
