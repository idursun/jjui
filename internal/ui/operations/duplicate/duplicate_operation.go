package duplicate

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/jj/source"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	appContext "github.com/idursun/jjui/internal/ui/context"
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
	context     *appContext.MainContext
	From        jj.SelectedRevisions
	InsertStart *jj.Commit
	To          *jj.Commit
	Target      intents.ModeTarget
	targetName  string
}

func (r *Operation) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeDuplicate,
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
		if commit := (&jj.Commit{ChangeId: selected.ChangeId, CommitId: selected.CommitId}); !r.To.Equal(commit) {
			r.To = commit
		}
		return nil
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
	case intents.DuplicateSetTarget:
		r.Target = intent.Target
		if r.Target == intents.ModeTargetInsert {
			r.InsertStart = r.To
		}
		return nil, true
	case intents.DuplicateOpenTargetPicker:
		return common.OpenTargetPicker(source.BookmarkSource{}, source.TagSource{}), true
	case intents.Apply:
		if r.Target == intents.ModeTargetInsert {
			insertAfter := r.InsertStart.GetChangeId()
			insertBefore := r.targetArg()
			return r.context.RunCommand(jj.DuplicateInsert(r.From, insertAfter, insertBefore), common.RefreshAndSelect(r.From.Last()), common.CloseApplied), true
		}
		target := targetToFlags[r.Target]
		return r.context.RunCommand(jj.Duplicate(r.From, r.targetArg(), target), common.RefreshAndSelect(r.From.Last()), common.CloseApplied), true
	case intents.Cancel:
		return common.Close, true
	}
	return nil, false
}

func (r *Operation) RenderInline(tb *render.TextBuilder, commit *jj.Commit, at operations.Anchor) {
	if at != operations.AnchorBeforeChangeId {
		return
	}
	sourceMarker := theme.DefaultPalette.Get("duplicate", "", "source_marker", false).Lipgloss()
	changeId := commit.GetChangeId()
	switch {
	case r.From.Contains(commit):
		tb.Styled("<< duplicate >>", sourceMarker)
	case r.Target == intents.ModeTargetInsert && r.InsertStart != nil && r.InsertStart.GetChangeId() == changeId:
		tb.Styled("<< after this >>", sourceMarker)
	case r.Target == intents.ModeTargetInsert && r.To != nil && r.To.GetChangeId() == changeId:
		tb.Styled("<< before this >>", sourceMarker)
	}
}

// targetSlot is where the line describing the duplicate goes.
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
	changeIdStyle := theme.DefaultPalette.Get("duplicate", "", "change_id", false).Lipgloss()
	dimmedStyle := theme.DefaultPalette.Get("duplicate", "", "dimmed", false).Lipgloss()
	targetMarkerStyle := theme.DefaultPalette.Get("duplicate", "", "target_marker", false).Lipgloss()

	tb := dl.Text(rect.Min.X, rect.Min.Y, 0)
	if r.Target == intents.ModeTargetInsert {
		tb.Styled("<< insert >>", targetMarkerStyle).
			Write(" ").
			Styled("duplicate ", dimmedStyle).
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
		Styled(" duplicate ", dimmedStyle).
		Styled(strings.Join(r.From.GetIds(), " "), changeIdStyle).
		Styled(" "+verb+" ", dimmedStyle).
		Styled(r.To.GetChangeId(), changeIdStyle).
		Done()
}

func (r *Operation) Name() string {
	return "duplicate"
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

func NewOperation(context *appContext.MainContext, from jj.SelectedRevisions, current *jj.Commit, target intents.ModeTarget) *Operation {
	return &Operation{
		context: context,
		From:    from,
		To:      current,
		Target:  target,
	}
}
