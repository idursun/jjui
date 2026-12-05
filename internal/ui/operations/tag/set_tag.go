package tag

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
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

var _ operations.Operation = (*SetTagOperation)(nil)
var _ common.Editable = (*SetTagOperation)(nil)
var _ common.ScopeProvider = (*SetTagOperation)(nil)

type SetTagOperation struct {
	context  *context.MainContext
	revision string
	input    textinput.Model
}

func NewSetTagOperation(context *context.MainContext, changeId string, initialValue string) *SetTagOperation {
	t := textinput.New()
	t.CharLimit = 255
	t.Prompt = ""
	t.Placeholder = "tag name"
	t.SetVirtualCursor(false)
	t.SetValue(initialValue)
	t.CursorEnd()
	t.Focus()

	return &SetTagOperation{
		context:  context,
		revision: changeId,
		input:    t,
	}
}

func (o *SetTagOperation) IsEditing() bool {
	return true
}

func (o *SetTagOperation) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeSetTag,
			Leak:    common.LeakNone,
			Handler: o,
		},
	}
}

func (o *SetTagOperation) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent.(type) {
	case intents.Cancel:
		return common.Close, true
	case intents.Apply:
		value := strings.TrimSpace(o.input.Value())
		if value == "" {
			return common.Close, true
		}
		return o.context.RunCommand(jj.TagSet(o.revision, value), common.CloseApplied, common.Refresh), true
	}
	return nil, false
}

func (o *SetTagOperation) Update(msg tea.Msg) tea.Cmd {
	if intent, ok := msg.(intents.Intent); ok {
		cmd, _ := o.HandleIntent(intent)
		return cmd
	}
	var cmd tea.Cmd
	o.input, cmd = o.input.Update(msg)
	o.input.SetValue(strings.ReplaceAll(o.input.Value(), " ", "-"))
	return cmd
}

func (o *SetTagOperation) Init() tea.Cmd {
	return textinput.Blink
}

func (o *SetTagOperation) RenderInline(tb *render.TextBuilder, commit *jj.Commit, at operations.Anchor) {
	if at != operations.AnchorBeforeCommitId || commit.GetChangeId() != o.revision {
		return
	}
	tb.Cursor(o.input.Cursor()).Write(o.viewContent()).StyledLipgloss(" ", o.input.Styles().Focused.Text)
}

func (o *SetTagOperation) BlockHeight(*jj.Commit, operations.Slot, int) int { return 0 }

func (o *SetTagOperation) RenderBlock(*render.DisplayContext, *jj.Commit, operations.Slot, layout.Rectangle) {
}

func (o *SetTagOperation) Name() string {
	return "set tag"
}

func (o *SetTagOperation) viewContent() string {
	dimmedStyle := theme.DefaultPalette.Get("revisions", "", "dimmed", false).Lipgloss().Inline(true)
	textStyle := theme.DefaultPalette.Get("revisions", "", "text", false).Lipgloss().Inline(true)
	styles := o.input.Styles()
	styles.Focused.Text = textStyle
	styles.Focused.Prompt = textStyle
	styles.Focused.Placeholder = dimmedStyle
	styles.Blurred.Text = textStyle
	styles.Blurred.Prompt = textStyle
	styles.Blurred.Placeholder = dimmedStyle
	o.input.SetStyles(styles)

	// textinput shows only the first placeholder rune when it has no width.
	if o.input.Value() == "" {
		return dimmedStyle.Render(o.input.Placeholder)
	}
	return o.input.View()
}
