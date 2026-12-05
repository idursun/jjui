package diff_range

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

var _ operations.Operation = (*Operation)(nil)
var _ common.ScopeProvider = (*Operation)(nil)
var _ common.ScopeHandler = (*Operation)(nil)

type Operation struct {
	context  *appContext.MainContext
	from     *jj.Commit
	to       *jj.Commit
	toName   string
	fromName string
	swapped  bool
	hasTo    bool
}

func (o *Operation) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeDiffRange,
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
	case target_picker.TargetSelectedMsg:
		switch msg.Payload {
		case intents.DiffArgTargetFrom:
			o.fromName = strings.TrimSpace(msg.Target)
		case intents.DiffArgTargetTo:
			fallthrough
		default:
			o.toName = strings.TrimSpace(msg.Target)
		}
		o.hasTo = true

		cmd, _ := o.HandleIntent(intents.Apply{})
		return cmd
	case common.SelectionChangedMsg:
		selected, ok := msg.Item.(common.SelectedRevision)
		if !ok {
			return nil
		}
		commit := &jj.Commit{ChangeId: selected.ChangeId, CommitId: selected.CommitId}
		if o.swapped {
			if o.from.Equal(commit) {
				return nil
			}
			o.from = commit
		} else {
			if o.to.Equal(commit) {
				return nil
			}
			o.to = commit
		}
		o.hasTo = true
		return nil
	case intents.Intent:
		cmd, _ := o.HandleIntent(msg)
		return cmd
	default:
		return nil
	}
}

func (o *Operation) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent := intent.(type) {
	case intents.Cancel:
		return common.Close, true
	case intents.Apply:
		command := func() tea.Msg {
			from := o.fromName
			if strings.TrimSpace(from) == "" {
				from = o.from.GetChangeId()
			}
			to := ""
			if o.hasTo {
				to = o.toName
				if strings.TrimSpace(to) == "" {
					to = o.to.GetChangeId()
				}
			}
			args := jj.DiffRange(from, to)
			if output, err := o.context.RunCommandImmediateWithEnv(args, o.context.DiffEnv()); err != nil {
				return intents.AddMessage{Text: err.Error()}
			} else {
				return intents.DiffShow{Content: string(output), Args: args}
			}
		}
		return tea.Sequence(common.Close, command), true
	case intents.DiffRangeOpenTargetPicker:
		return common.OpenTargetPickerWithPayload(intent.Target, source.BookmarkSource{}, source.TagSource{}), true
	case intents.DiffRangeSwap:
		if o.from == nil || o.to == nil {
			return nil, true
		}
		o.from, o.to = o.to, o.from
		o.swapped = !o.swapped
		return nil, true
	}
	return nil, false
}

type rangeLine int

const (
	noLine rangeLine = iota
	fromLine
	toLine
)

// lineFor is the line drawn above the commit; a swapped range on one revision shows its target.
func (o *Operation) lineFor(commit *jj.Commit) rangeLine {
	changeId := commit.GetChangeId()
	swappedOnto := o.swapped && o.from.GetChangeId() == o.to.GetChangeId() && changeId == o.from.GetChangeId()
	if !swappedOnto && o.from != nil && changeId == o.from.GetChangeId() {
		return fromLine
	}
	if o.to != nil && changeId == o.to.GetChangeId() {
		return toLine
	}
	return noLine
}

func (o *Operation) RenderInline(*render.TextBuilder, *jj.Commit, operations.Anchor) {}

func (o *Operation) BlockHeight(commit *jj.Commit, slot operations.Slot, _ int) int {
	if slot == operations.SlotBefore && o.lineFor(commit) != noLine {
		return 1
	}
	return 0
}

func (o *Operation) RenderBlock(dl *render.DisplayContext, commit *jj.Commit, _ operations.Slot, rect layout.Rectangle) {
	dimmedStyle := theme.DefaultPalette.Get("diff_range", "", "dimmed", false).Lipgloss()
	tb := dl.Text(rect.Min.X, rect.Min.Y, 0)
	switch o.lineFor(commit) {
	case fromLine:
		tb.Styled("<< from >>", theme.DefaultPalette.Get("diff_range", "", "source_marker", false).Lipgloss()).
			Styled(" excluding this revision", dimmedStyle)
	case toLine:
		changeIdStyle := theme.DefaultPalette.Get("diff_range", "", "change_id", false).Lipgloss()
		tb.Styled("<< to >>", theme.DefaultPalette.Get("diff_range", "", "target_marker", false).Lipgloss().PaddingRight(1)).
			Styled(" jj diff --from ", dimmedStyle).
			Styled(o.from.GetChangeId(), changeIdStyle).
			Styled(" --to ", dimmedStyle).
			Styled(o.to.GetChangeId(), changeIdStyle)
	}
	tb.Done()
}

func (o *Operation) Name() string {
	return "diff.range"
}

func New(context *appContext.MainContext, source *jj.Commit, current *jj.Commit) *Operation {
	return &Operation{context: context, from: source, to: current, hasTo: !source.Equal(current)}
}
