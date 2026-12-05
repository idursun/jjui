package workspace

import (
	"github.com/idursun/jjui/internal/style"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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
)

var _ operations.Operation = (*RenameWorkspaceOperation)(nil)
var _ common.Editable = (*RenameWorkspaceOperation)(nil)
var _ common.ScopeProvider = (*RenameWorkspaceOperation)(nil)
var _ operations.SegmentRenderer = (*RenameWorkspaceOperation)(nil)

// RenameWorkspaceOperation edits a workspace's name in place on its
// working-copy commit.
type RenameWorkspaceOperation struct {
	context  *context.MainContext
	revision string
	root     string
	oldName  string
	name     textinput.Model
}

func NewRenameWorkspaceOperation(context *context.MainContext, changeId string, root string, oldName string) *RenameWorkspaceOperation {
	t := textinput.New()
	t.CharLimit = 120
	t.Prompt = ""
	t.SetVirtualCursor(false)
	t.SetValue(oldName)
	t.CursorEnd()
	t.Focus()

	return &RenameWorkspaceOperation{
		context:  context,
		revision: changeId,
		root:     root,
		oldName:  oldName,
		name:     t,
	}
}

func (r *RenameWorkspaceOperation) IsEditing() bool {
	return true
}

func (r *RenameWorkspaceOperation) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeRenameWorkspace,
			Leak:    common.LeakNone,
			Handler: r,
		},
	}
}

func (r *RenameWorkspaceOperation) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent.(type) {
	case intents.Cancel:
		return common.Close, true
	case intents.Apply:
		newName := strings.TrimSpace(r.name.Value())
		if newName == "" || newName == r.oldName {
			return common.Close, true
		}
		return r.context.RunCommand(jj.WorkspaceRename(r.root, newName), common.CloseApplied, common.Refresh), true
	}
	return nil, false
}

func (r *RenameWorkspaceOperation) Update(msg tea.Msg) tea.Cmd {
	if intent, ok := msg.(intents.Intent); ok {
		cmd, _ := r.HandleIntent(intent)
		return cmd
	}
	var cmd tea.Cmd
	r.name, cmd = r.name.Update(msg)
	r.name.SetValue(strings.ReplaceAll(r.name.Value(), " ", "-"))
	return cmd
}

func (r *RenameWorkspaceOperation) Init() tea.Cmd {
	return textinput.Blink
}

func (r *RenameWorkspaceOperation) RenderInline(*render.TextBuilder, *jj.Commit, operations.Anchor) {}

func (r *RenameWorkspaceOperation) BlockHeight(*jj.Commit, operations.Slot, int) int { return 0 }

func (r *RenameWorkspaceOperation) RenderBlock(*render.DisplayContext, *jj.Commit, operations.Slot, layout.Rectangle) {
}

// RenderSegment replaces the old name in the segment listing the workspaces
// of the working-copy commit, which reads "a@ b@".
func (r *RenameWorkspaceOperation) RenderSegment(tb *render.TextBuilder, s style.Style, segment *screen.Segment, row parser.Row) bool {
	if row.Commit == nil || row.Commit.GetChangeId() != r.revision || !segment.HasLabel("working_copies") {
		return false
	}
	names := strings.Split(segment.Text, " ")
	i := 0
	for i < len(names) && names[i] != r.oldName+"@" {
		i++
	}
	if i == len(names) {
		return false
	}
	before := strings.Join(names[:i], " ")
	after := strings.Join(names[i+1:], " ")
	if before != "" {
		before += " "
	}
	if after != "" {
		after = " " + after
	}
	tb.Styled(before, s).Cursor(r.name.Cursor()).Write(r.styledContent(s.Lipgloss())).Styled("@"+after, s)
	return true
}

func (r *RenameWorkspaceOperation) Name() string {
	return "rename workspace"
}

// styledContent renders the name with the style of the text it replaces. The
// terminal cursor marks the edit position, so only the value is drawn and the
// @ that follows stays next to it.
func (r *RenameWorkspaceOperation) styledContent(style lipgloss.Style) string {
	value := r.name.Value()
	if value == "" {
		value = " "
	}
	return style.Inline(true).Render(value)
}
