package evolog

import (
	"bytes"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/parser"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

type updateEvologMsg struct {
	rows []parser.Row
}

type EvologClickedMsg struct {
	Index int
}

type EvologScrollMsg struct {
	Delta      int
	Horizontal bool
}

func newEvologScrollMsg(msg tea.MouseMsg) tea.Msg {
	delta, horizontal := render.WheelDelta(msg)
	return EvologScrollMsg{Delta: delta, Horizontal: horizontal}
}

type mode int

const (
	selectMode mode = iota
	restoreMode
)

var _ operations.Operation = (*Operation)(nil)
var _ common.Overlay = (*Operation)(nil)
var _ common.ScopeProvider = (*Operation)(nil)
var _ common.SelectionProvider = (*Operation)(nil)
var _ common.StateProvider = (*Operation)(nil)

type Operation struct {
	context          *context.MainContext
	dlRenderer       *render.ListRenderer
	revision         *jj.Commit
	mode             mode
	rows             []parser.Row
	cursor           int
	target           *jj.Commit
	ensureCursorView bool
}

func (o *Operation) Len() int {
	if o.rows == nil {
		return 0
	}
	return len(o.rows)
}

func (o *Operation) SetCursor(index int) {
	if index >= 0 && index < len(o.rows) {
		o.cursor = index
		o.ensureCursorView = true
	}
}

func (o *Operation) StateScope() string {
	return actions.ScopeEvolog
}

func (o *Operation) QueryState(name string) (any, bool) {
	if name == "restoring" {
		return o.mode == restoreMode, true
	}
	return nil, false
}

func (o *Operation) IsOverlay() bool {
	return o.mode == selectMode
}

func (o *Operation) Scopes() []common.Scope {
	leak := common.LeakGlobal
	if o.mode == restoreMode {
		leak = common.LeakAll
	}
	return []common.Scope{
		{
			Name:    actions.ScopeEvolog,
			Leak:    leak,
			Handler: o,
		},
	}
}

func (o *Operation) Init() tea.Cmd {
	return o.load
}

func (o *Operation) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case updateEvologMsg:
		o.rows = msg.rows
		o.cursor = 0
		o.ensureCursorView = true
		return nil
	case EvologClickedMsg:
		if msg.Index >= 0 && msg.Index < len(o.rows) {
			o.cursor = msg.Index
			o.ensureCursorView = true
			return nil
		}
	case EvologScrollMsg:
		if msg.Horizontal {
			return nil
		}
		o.ensureCursorView = false
		o.dlRenderer.SetScrollOffset(o.dlRenderer.ScrollOffset() + msg.Delta)
		return nil
	case common.SelectionChangedMsg:
		selected, ok := msg.Item.(common.SelectedRevision)
		if !ok {
			return nil
		}
		if commit := (&jj.Commit{ChangeId: selected.ChangeId, CommitId: selected.CommitId}); !o.target.Equal(commit) {
			o.target = commit
		}
		return nil
	case intents.Intent:
		cmd, _ := o.HandleIntent(msg)
		return cmd
	}
	return nil
}

func (o *Operation) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent := intent.(type) {
	case intents.Cancel:
		return common.Close, true
	case intents.EvologNavigate:
		if o.mode == restoreMode {
			return intents.Invoke(intents.Navigate{Delta: intent.Delta}), true
		}
		return o.navigate(intent.Delta, intent.IsPage), true
	case intents.EvologDiff:
		if o.mode != selectMode {
			return nil, true
		}
		return func() tea.Msg {
			selectedCommitId := o.getSelectedEvolog().CommitId
			args := jj.Diff(selectedCommitId, jj.FileName{})
			output, _ := o.context.RunCommandImmediateWithEnv(args, o.context.DiffEnv())
			return intents.DiffShow{Content: string(output), Args: args}
		}, true
	case intents.EvologRestore:
		if o.mode != selectMode {
			return nil, true
		}
		o.mode = restoreMode
		return nil, true
	case intents.EvologSplit:
		return o.split(), true
	case intents.Apply:
		if o.mode != restoreMode {
			return nil, true
		}
		from := o.getSelectedEvolog().CommitId
		into := o.target.GetChangeId()
		return o.context.RunCommand(jj.RestoreEvolog(from, into), common.CloseApplied, common.Refresh), true
	}
	return nil, false
}

func evologError(text string) tea.Cmd {
	return intents.Invoke(intents.AddMessage{Text: text, Err: errors.New(text)})
}

// split moves the revision back to the selected hidden evolog commit and puts
// the changes made since into a new child.
func (o *Operation) split() tea.Cmd {
	if len(o.rows) == 0 {
		return evologError("no evolog commit selected")
	}
	// not shortest(): the commit created below can make a shortest prefix ambiguous
	ids, err := o.context.RunCommandImmediate(jj.CommandArgs{"log", "--ignore-working-copy", "--no-graph", "-r", o.getSelectedEvolog().CommitId, "-T", `change_id.short() ++ " " ++ commit_id.short()`})
	if err != nil {
		return evologError(err.Error())
	}
	changeId, historicalCommit, _ := strings.Cut(strings.TrimSpace(string(ids)), " ")
	currentCommit, err := o.context.RunCommandImmediate(jj.CommandArgs{"log", "--ignore-working-copy", "--no-graph", "-r", changeId, "-T", "commit_id.short()"})
	if err != nil {
		return evologError(err.Error())
	}
	if string(currentCommit) == historicalCommit {
		return evologError("select a hidden evolog commit to split at")
	}
	var cmds []tea.Cmd
	for _, args := range []jj.CommandArgs{
		{"duplicate", "-r", changeId, "--insert-after", changeId},
		// duplicate re-applies the changes, which conflicts on a resolved merge; take the files as they are
		{"restore", "--from", changeId, "--into", changeId + "+"},
		{"restore", "--from", historicalCommit, "--into", changeId, "--restore-descendants"},
	} {
		cmds = append(cmds, intents.Invoke(intents.AddMessage{Text: "jj " + strings.Join(args, " ")}))
		if _, err := o.context.RunCommandImmediate(args); err != nil {
			return tea.Sequence(append(cmds, evologError(err.Error()))...)
		}
	}
	return tea.Sequence(append(cmds, common.Close, intents.Invoke(intents.Refresh{}))...)
}

func (o *Operation) navigate(delta int, page bool) tea.Cmd {
	if o.Len() == 0 {
		return nil
	}

	// Calculate step (convert page scroll to item count)
	step := delta
	if page {
		firstRowIndex := o.dlRenderer.FirstRowIndex()
		lastRowIndex := o.dlRenderer.LastRowIndex()
		span := max(lastRowIndex-firstRowIndex-1, 1)
		if step < 0 {
			step = -span
		} else {
			step = span
		}
	}

	// Calculate new cursor position
	totalItems := len(o.rows)
	newCursor := o.cursor + step
	if newCursor < 0 {
		newCursor = 0
	} else if newCursor >= totalItems {
		newCursor = totalItems - 1
	}

	o.SetCursor(newCursor)
	return nil
}

func (o *Operation) getSelectedEvolog() *jj.Commit {
	return o.rows[o.cursor].Commit
}

func (o *Operation) Selection() common.SelectionSnapshot {
	if len(o.rows) == 0 {
		return common.SelectionSnapshot{}
	}

	selected := o.getSelectedEvolog()
	return common.SelectionSnapshot{
		Highlighted: context.SelectedCommit{CommitId: selected.CommitId},
	}
}

func (o *Operation) RenderInline(*render.TextBuilder, *jj.Commit, operations.Anchor) {}

func (o *Operation) BlockHeight(commit *jj.Commit, slot operations.Slot, _ int) int {
	switch {
	case o.mode == restoreMode && slot == operations.SlotBefore && o.target != nil && o.target.GetChangeId() == commit.GetChangeId():
		return 1
	case o.mode == selectMode && slot == operations.SlotAfter && commit.GetChangeId() == o.revision.GetChangeId():
		if len(o.rows) == 0 {
			return 1
		}
		total := 0
		for _, row := range o.rows {
			total += len(row.Lines)
		}
		return total
	}
	return 0
}

func (o *Operation) RenderBlock(dl *render.DisplayContext, _ *jj.Commit, slot operations.Slot, rect layout.Rectangle) {
	if slot == operations.SlotAfter {
		o.renderList(dl, layout.Box{R: rect})
		return
	}
	dl.Text(rect.Min.X, rect.Min.Y, 0).
		Styled("<< restore >>", theme.DefaultPalette.Get("evolog", "", "target_marker", false)).
		Pad(1, theme.DefaultPalette.Get("evolog", "", "dimmed", false)).
		Styled("restore from ", theme.DefaultPalette.Get("evolog", "", "dimmed", false)).
		Styled(o.getSelectedEvolog().CommitId, theme.DefaultPalette.Get("evolog", "", "commit_id", false)).
		Styled(" into ", theme.DefaultPalette.Get("evolog", "", "dimmed", false)).
		Styled(o.target.GetChangeId(), theme.DefaultPalette.Get("evolog", "", "change_id", false)).
		Done()
}

func (o *Operation) load() tea.Msg {
	output, _ := o.context.RunCommandImmediate(jj.Evolog(o.revision.GetChangeId()))
	rows := parser.ParseRows(bytes.NewReader(output))
	return updateEvologMsg{
		rows: rows,
	}
}

func NewOperation(context *context.MainContext, revision *jj.Commit) *Operation {
	o := &Operation{
		context:    context,
		revision:   revision,
		target:     revision,
		rows:       nil,
		cursor:     0,
		dlRenderer: render.NewListRenderer(newEvologScrollMsg),
	}
	return o
}

func (o *Operation) renderList(dl *render.DisplayContext, box layout.Box) {
	rect := box.R
	ensureCursorVisible := o.ensureCursorView

	if len(o.rows) == 0 {
		content := "loading"
		lineRect := layout.Rect(rect.Min.X, rect.Min.Y, rect.Dx(), 1)
		dl.AddFill(lineRect, ' ', theme.DefaultPalette.Get("evolog", "", "text", false), 0)
		dl.AddDraw(lineRect, content, 0, render.PreserveBackground())
		return
	}
	text := theme.DefaultPalette.Get("evolog", "", "text", false)
	selected := theme.DefaultPalette.GetBlended("evolog", "", "", true)

	totalHeight := 0
	for _, row := range o.rows {
		totalHeight += len(row.Lines)
	}
	height := min(rect.Dy(), totalHeight)

	measure := func(index int) int {
		return len(o.rows[index].Lines)
	}

	renderItem := func(dl *render.DisplayContext, index int, itemRect layout.Rectangle) {
		row := o.rows[index]
		isItemSelected := index == o.cursor
		fill := text
		if isItemSelected {
			fill = selected
		}
		// Gutter cells without a background keep the fill's.
		gutterBg := style.Style{}.Background(fill.GetBackground())

		y := itemRect.Min.Y
		for _, line := range row.Lines {
			lineRect := layout.Rect(itemRect.Min.X, y, itemRect.Dx(), 1)
			dl.AddFill(lineRect, ' ', fill, 0)
			tb := dl.Text(lineRect.Min.X, y, 0).Clip(lineRect)
			for _, segment := range line.Gutter.Segments {
				tb.Styled(segment.Text, segment.Style.Inherit(gutterBg))
			}
			for _, segment := range line.Segments {
				tb.Styled(segment.Text, segment.Style.Inherit(fill))
			}
			tb.Done()
			y++
		}
	}

	clickMsg := func(index int, _ tea.Mouse) tea.Msg {
		return EvologClickedMsg{Index: index}
	}

	viewRect := layout.Box{R: layout.Rect(rect.Min.X, rect.Min.Y, rect.Dx(), height)}
	o.dlRenderer.Render(
		dl,
		viewRect,
		len(o.rows),
		o.cursor,
		ensureCursorVisible,
		measure,
		renderItem,
		clickMsg,
	)
	o.dlRenderer.RegisterScroll(dl, viewRect)

}
