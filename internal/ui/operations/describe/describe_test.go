package describe

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/actions"
	keybindings "github.com/idursun/jjui/internal/ui/bindings"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/confirmation"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCancelUnchangedDescriptionClosesImmediately(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte("original"))
	defer commandRunner.Verify()

	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})

	cmd, handled := op.HandleIntent(intents.Cancel{})

	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.IsType(t, common.CloseViewMsg{}, cmd())
	assert.Nil(t, op.confirmation)
}

func TestCancelChangedDescriptionShowsConfirmation(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte("original"))
	defer commandRunner.Verify()

	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})
	op.input.SetValue("changed")

	cmd, handled := op.HandleIntent(intents.Cancel{})

	assert.True(t, handled)
	assert.Nil(t, cmd)
	require.NotNil(t, op.confirmation)
	require.NotEmpty(t, op.Scopes())
	assert.Equal(t, keybindings.ScopeName(actions.ScopeInlineDescribeConfirmation), op.Scopes()[0].Name)
	assert.Equal(t, op.confirmation.Styles.Border.GetBackground(), op.confirmation.Styles.Text.GetBackground())
	assert.Equal(t, op.confirmation.Styles.Border.GetBackground(), op.confirmation.Styles.Dimmed.GetBackground())
	assert.Contains(t, test.Stripped(test.RenderBlock(op, &jj.Commit{}, operations.SlotOverDescription, 60)), "You have unsaved changes. Discard them?")
}

func TestCancelConfirmationKeepsDraft(t *testing.T) {
	for name, original := range map[string]string{"empty description": "", "existing description": "original"} {
		t.Run(name, func(t *testing.T) {
			commandRunner := test.NewTestCommandRunner(t)
			commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte(original))
			defer commandRunner.Verify()

			op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})
			op.input.SetValue("draft")
			_, _ = op.HandleIntent(intents.Cancel{})

			cmd, handled := op.HandleIntent(intents.Cancel{})
			require.True(t, handled)
			require.NotNil(t, cmd)
			msg := cmd()
			assert.IsType(t, confirmation.CloseMsg{}, msg)
			op.Update(msg)

			assert.Nil(t, op.confirmation)
			assert.Equal(t, "draft", op.input.Value())
		})
	}
}

func TestDiscardConfirmationClosesEditor(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte("original"))
	defer commandRunner.Verify()

	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})
	op.input.SetValue("changed")
	_, _ = op.HandleIntent(intents.Cancel{})

	cmd := op.Update(tea.KeyPressMsg{Code: 'y'})

	require.NotNil(t, cmd)
	assert.IsType(t, common.CloseViewMsg{}, cmd())
}

func TestRenderBlock_SyncsInputSizeForWrappedCursorMovement(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte("one two three four five six"))
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	op := NewOperation(ctx, &jj.Commit{ChangeId: "change", CommitId: "commit"})
	op.input.MoveToBegin()

	dl := render.NewDisplayContext()
	op.RenderBlock(dl, &jj.Commit{}, operations.SlotOverDescription, layout.Rect(0, 0, 8, 2))

	assert.Equal(t, 8, op.input.Width())
	assert.Equal(t, 2, op.input.Height())

	op.Update(tea.KeyPressMsg{Code: tea.KeyDown})

	assert.Equal(t, 0, op.input.Line())
	assert.Equal(t, 1, op.input.LineInfo().RowOffset)
}

func TestCtrlUYanksTextWithCtrlY(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte("hello world"))
	defer commandRunner.Verify()

	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})
	op.input.MoveToEnd()

	op.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	assert.Empty(t, op.input.Value())

	op.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	assert.Equal(t, "hello world", op.input.Value())
}

func TestCtrlUYanksNewlineAtLineStart(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte("hello\nworld"))
	defer commandRunner.Verify()

	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})
	op.input.MoveToEnd()
	op.input.CursorStart()
	op.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	assert.Equal(t, "helloworld", op.input.Value())

	op.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	assert.Equal(t, "hello\nworld", op.input.Value())
}

func TestCtrlKYanksTextWithCtrlY(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte("hello world"))
	defer commandRunner.Verify()

	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})
	op.input.SetCursorColumn(6)

	op.Update(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
	assert.Equal(t, "hello ", op.input.Value())

	op.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	assert.Equal(t, "hello world", op.input.Value())
}

func TestCtrlKYanksNewlineAtLineEnd(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte("hello\nworld"))
	defer commandRunner.Verify()

	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})
	op.input.MoveToEnd()
	op.input.CursorUp()
	op.Update(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
	assert.Equal(t, "helloworld", op.input.Value())

	op.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	assert.Equal(t, "hello\nworld", op.input.Value())
}

func TestClearYanksTextWithCtrlY(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte("hello\nworld"))
	defer commandRunner.Verify()

	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})

	op.Update(intents.InlineDescribeClear{})
	assert.Empty(t, op.input.Value())

	op.Update(tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl})
	assert.Equal(t, "hello\nworld", op.input.Value())
}

func TestBlockHeightFollowsTheValueAndWidth(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte("one"))
	defer commandRunner.Verify()
	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})
	commit := &jj.Commit{ChangeId: "change"}

	assert.Equal(t, 1, op.BlockHeight(commit, operations.SlotOverDescription, 20))
	op.input.SetValue("one\ntwo\nthree")
	assert.Equal(t, 3, op.BlockHeight(commit, operations.SlotOverDescription, 20))
	op.input.SetValue("a long line that has to wrap")
	assert.Equal(t, 1, op.BlockHeight(commit, operations.SlotOverDescription, 40))
	assert.Equal(t, 3, op.BlockHeight(commit, operations.SlotOverDescription, 12))
}

func TestFirstLineOverflowPaintsCharactersPastTheLimit(t *testing.T) {
	limit := withFirstLineLimit(t, 50)
	previous := theme.DefaultPalette
	t.Cleanup(func() { theme.DefaultPalette = previous })
	theme.DefaultPalette = theme.NewPalette()
	theme.DefaultPalette.Update(map[string]config.Color{"error": {Fg: "red"}})
	header := strings.Repeat("a", limit) + "bbb"
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte(header + "\n" + strings.Repeat("c", 60)))
	defer commandRunner.Verify()
	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})

	width, height := 80, 3
	dl := render.NewDisplayContext()
	op.RenderBlock(dl, &jj.Commit{}, operations.SlotOverDescription, layout.Rect(0, 0, width, height))
	buf := render.NewScreenBuffer(width, height)
	dl.Render(buf)

	errorFg := theme.DefaultPalette.GetBlended("revisions", "", "error", true).UV().Fg
	require.NotNil(t, errorFg)
	assert.NotEqual(t, errorFg, buf.CellAt(limit-1, 0).Style.Fg)
	for x := limit; x < limit+3; x++ {
		assert.Equal(t, errorFg, buf.CellAt(x, 0).Style.Fg, "column %d", x)
	}
	// the body has no limit
	assert.NotEqual(t, errorFg, buf.CellAt(limit, 1).Style.Fg)
}

func TestFirstLineOverflowFollowsTheConfiguredLimit(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte(""))
	defer commandRunner.Verify()
	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})
	header := strings.Repeat("a", 30)

	_, ok := op.firstLineOverflow(header, 50, 80)
	assert.False(t, ok)

	span, ok := op.firstLineOverflow(header, 20, 80)
	require.True(t, ok)
	assert.Equal(t, overflowSpan{row: 0, col: 20, rows: 1}, span)

	_, ok = op.firstLineOverflow(header, 0, 80)
	assert.False(t, ok, "0 turns it off")
}

func withFirstLineLimit(t *testing.T, limit int) int {
	t.Helper()
	previous := config.Current.Revisions.InlineDescribe.FirstLineLimit
	t.Cleanup(func() { config.Current.Revisions.InlineDescribe.FirstLineLimit = previous })
	config.Current.Revisions.InlineDescribe.FirstLineLimit = limit
	return limit
}

func TestFirstLineOverflowFollowsWrapping(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("change")).SetOutput([]byte(strings.Repeat("word ", 12)))
	defer commandRunner.Verify()
	op := NewOperation(test.NewTestContext(commandRunner), &jj.Commit{ChangeId: "change", CommitId: "commit"})

	span, ok := op.firstLineOverflow(strings.Repeat("word ", 12), 50, 32)

	require.True(t, ok)
	// rows of 32 cells hold six words each, so character 50 is on the second
	// row, 20 cells in
	assert.Equal(t, overflowSpan{row: 1, col: 20, rows: 2}, span)
}
