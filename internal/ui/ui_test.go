package ui

import (
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/jj/source"
	"github.com/idursun/jjui/internal/scripting"
	"github.com/idursun/jjui/internal/ui/actions"
	keybindings "github.com/idursun/jjui/internal/ui/bindings"
	"github.com/idursun/jjui/internal/ui/comment"
	"github.com/idursun/jjui/internal/ui/common"
	appContext "github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/diff"
	"github.com/idursun/jjui/internal/ui/exec_prompt"
	"github.com/idursun/jjui/internal/ui/file_view"
	"github.com/idursun/jjui/internal/ui/help"
	"github.com/idursun/jjui/internal/ui/input"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/operations/details"
	"github.com/idursun/jjui/internal/ui/operations/target_picker"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/revset"
	"github.com/idursun/jjui/internal/ui/theme"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	lua "github.com/yuin/gopher-lua"
)

func TestQueryStateKeepsUnknownPreviewPropertiesUnavailable(t *testing.T) {
	model := Model{}
	if _, ok := model.QueryState("ui.preview.typo"); ok {
		t.Fatal("unknown preview property was reported as available")
	}
	if value, ok := model.QueryState("ui.preview.can_expand"); !ok || value != false {
		t.Fatalf("recognized preview property without an open preview = (%v, %v), want (false, true)", value, ok)
	}
}

func showPreview(t *testing.T, model *Model, content string) {
	t.Helper()
	_, handled := model.HandleIntent(intents.PreviewShow{Content: content})
	require.True(t, handled)
}

type blankImmediateModel struct{}

type selectionDialog struct {
	*input.Model
	snapshot common.SelectionSnapshot
}

func (m *selectionDialog) Selection() common.SelectionSnapshot { return m.snapshot }

func TestLiveSelectionPreservesChangeNotificationsAndCommandReplacements(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := NewUI(ctx)
	dialog := &selectionDialog{Model: input.NewWithTitle("", "", "")}
	pushDialog(model, dialog)
	assert.Nil(t, model.Update(tea.ModeReportMsg{}))
	first := common.SelectedRevision{ChangeId: "first", CommitId: "commit1"}
	dialog.snapshot.Highlighted = first
	assert.Equal(t, first, ctx.Selection().Highlighted, "reads must not wait for synchronization")
	assert.Equal(t, "first", ctx.CreateReplacements()[jj.ChangeIdPlaceholder])
	cmd := model.Update(tea.ModeReportMsg{})
	require.NotNil(t, cmd)
	assert.Equal(t, common.SelectionChangedMsg{Item: first}, cmd())
	assert.Nil(t, model.Update(tea.ModeReportMsg{}), "unchanged highlights should not emit events")
	dialog.snapshot.Checked = []common.SelectedItem{first}
	assert.Equal(t, "commit1", ctx.CreateReplacements()[jj.CheckedCommitIdsPlaceholder])
	assert.Nil(t, model.Update(tea.ModeReportMsg{}), "checking items alone does not change the highlight")
	dialog.snapshot.Highlighted = nil
	cmd = model.Update(tea.ModeReportMsg{})
	require.NotNil(t, cmd)
	assert.Equal(t, common.SelectionChangedMsg{}, cmd())
	assert.Nil(t, model.Update(tea.ModeReportMsg{}))
}

func (blankImmediateModel) Init() tea.Cmd { return nil }

func (blankImmediateModel) Update(tea.Msg) tea.Cmd { return nil }

func (blankImmediateModel) ViewRect(*render.DisplayContext, layout.Box) {}

func splitSeparatorX(t *testing.T, model *Model) int {
	t.Helper()
	dl := render.NewDisplayContext()
	model.displayContext = dl
	box := layout.NewBox(layout.Rect(0, 0, 100, 20))
	model.splitContainer.Render(dl, box, blankImmediateModel{})
	buf := render.NewScreenBuffer(100, 20)
	dl.Render(buf)
	view := strings.ReplaceAll(ansi.Strip(buf.Render()), "\r", "")
	for line := range strings.SplitSeq(view, "\n") {
		for x, r := range []rune(line) {
			if r == '│' && x > 0 && x < 99 {
				return x
			}
		}
	}
	t.Fatalf("split separator not rendered:\n%s", view)
	return -1
}

func renderSplitView(model *Model, width, height int) string {
	dl := render.NewDisplayContext()
	box := layout.NewBox(layout.Rect(0, 0, width, height))
	model.splitContainer.Render(dl, box, blankImmediateModel{})
	buf := render.NewScreenBuffer(width, height)
	dl.Render(buf)
	return test.Stripped(buf.Render())
}

func hasScope(model *Model, name string) bool {
	return slices.ContainsFunc(model.dispatchScopes(), func(scope common.Scope) bool {
		return string(scope.Name) == name
	})
}

func TestSplitFooter(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	ctx.Histories = config.NewHistories()

	tests := []struct {
		name                    string
		height                  int
		wantContent, wantStatus int
	}{
		{name: "empty", height: 0},
		{name: "one row", height: 1, wantStatus: 1},
		{name: "content and status", height: 2, wantContent: 1, wantStatus: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := NewUI(ctx)

			content, status := model.splitFooter(layout.NewBox(layout.Rect(0, 0, 40, tt.height)))

			assert.Equal(t, tt.wantContent, content.R.Dy())
			assert.Equal(t, tt.wantStatus, status.R.Dy())
		})
	}
}

func TestView_ActiveInputUsesRowAboveStatus(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	ctx.Histories = config.NewHistories()
	model := NewUI(ctx)
	model.width = 30
	model.height = 3
	model.openDialog(exec_prompt.New(ctx, common.ExecShell, ""))

	view := model.View()
	lines := strings.Split(view, "\n")

	require.GreaterOrEqual(t, len(lines), 3)
	require.NotNil(t, model.frameCursor)
	assert.Equal(t, 1, model.frameCursor.Position.Y)
	assert.Contains(t, lines[1], "exec sh")
	assert.Contains(t, lines[1], "$ ")
	assert.NotContains(t, lines[2], "exec sh")
	assert.NotContains(t, lines[2], "$ ")
}

func dispatchAction(model *Model, action keybindings.Action, args map[string]any) (tea.Cmd, bool) {
	result := model.resolver.ResolveAction(action, args)
	if result.LuaScript != "" {
		return luaCmd(result.LuaScript), true
	}
	if result.Intent != nil {
		scopes := model.dispatchScopes()
		cmd, handled := common.RouteIntent(scopes, result.Intent)
		return cmd, handled
	}
	return nil, result.Consumed
}

func newModelWithRevision(t *testing.T, commandRunner *test.CommandRunner) (*appContext.MainContext, *Model) {
	t.Helper()

	ctx := test.NewTestContext(commandRunner)
	commandRunner.Expect(jj.Log(ctx.CurrentRevset, config.Current.Revisions.Limit, ctx.JJConfig.Templates.Log)).SetOutput([]byte(testLogOutput))
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagListAll())
	commandRunner.Expect(jj.GitRemoteList())
	model := NewUI(ctx)
	test.SimulateModel(model, model.revisions.Update(common.RefreshMsg{SelectedRevision: "abc123"}))
	require.NotNil(t, model.revisions.SelectedRevision())
	return ctx, model
}

const testLogOutput = "<<log commit node mutable::○>>  <<log commit mutable change_id shortest prefix::abc123>><<log commit mutable:: >><<log commit mutable author email::author>><<log commit mutable:: >><<log commit mutable commit_id shortest prefix::def456>><<log commit mutable::>>\n"

func TestWrapperView_SetsWindowTitleWhenEnabled(t *testing.T) {
	origSetWindowTitle := config.Current.UI.SetWindowTitle
	t.Cleanup(func() { config.Current.UI.SetWindowTitle = origSetWindowTitle })
	config.Current.UI.SetWindowTitle = config.WindowTitleFull

	tests := []struct {
		name     string
		location string
		expected string
	}{
		{"simple", "/tmp/repo", "jjui - /tmp/repo"},
		{"nested", "/tmp/foo/bar/repo", "jjui - /tmp/foo/bar/repo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := test.NewTestContext(test.NewTestCommandRunner(t))
			ctx.Location = tt.location
			w := &wrapper{ui: &Model{context: ctx}, cachedFrame: "frame"}

			view := w.View()

			assert.Equal(t, tt.expected, view.WindowTitle)
		})
	}
}

func TestWrapperView_SetsWindowTitleToBaseNameWhenConfigured(t *testing.T) {
	origSetWindowTitle := config.Current.UI.SetWindowTitle
	t.Cleanup(func() { config.Current.UI.SetWindowTitle = origSetWindowTitle })
	config.Current.UI.SetWindowTitle = config.WindowTitleBase

	tests := []struct {
		name     string
		location string
		expected string
	}{
		{"simple", "/tmp/repo", "jjui - repo"},
		{"nested", "/tmp/foo/bar/repo", "jjui - repo"},
		{"trailing slash", "/tmp/repo/", "jjui - repo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := test.NewTestContext(test.NewTestCommandRunner(t))
			ctx.Location = tt.location
			w := &wrapper{ui: &Model{context: ctx}, cachedFrame: "frame"}

			view := w.View()

			assert.Equal(t, tt.expected, view.WindowTitle)
		})
	}
}

func TestWrapperView_LeavesWindowTitleEmptyWhenDisabled(t *testing.T) {
	origSetWindowTitle := config.Current.UI.SetWindowTitle
	t.Cleanup(func() { config.Current.UI.SetWindowTitle = origSetWindowTitle })
	config.Current.UI.SetWindowTitle = config.WindowTitleOff

	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	ctx.Location = "/tmp/repo"
	w := &wrapper{ui: &Model{context: ctx}, cachedFrame: "frame"}

	view := w.View()

	assert.Empty(t, view.WindowTitle)
}

func TestWrapperView_ForwardsCursorFromRenderedFrame(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)
	model.width = 80
	model.height = 20
	pushDialog(model, input.NewWithTitle("Prompt", "Text: ", ""))

	w := &wrapper{ui: model, render: true}
	view := w.View()

	require.NotNil(t, view.Cursor)
	require.NotNil(t, model.frameCursor)
	assert.Equal(t, model.frameCursor.Position, view.Cursor.Position)
}

func TestWrapperView_ClearsCursorWhenInlineDescribeCloses(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	commandRunner.Expect(jj.Log(ctx.CurrentRevset, config.Current.Revisions.Limit, ctx.JJConfig.Templates.Log)).SetOutput([]byte(testLogOutput))
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagListAll())
	commandRunner.Expect(jj.GitRemoteList())
	commandRunner.Expect(jj.GetDescription("abc123")).SetOutput([]byte("old desc"))
	defer commandRunner.Verify()

	model := NewUI(ctx)
	model.width = 100
	model.height = 20
	test.SimulateModel(model, model.revisions.Update(common.RefreshMsg{SelectedRevision: "abc123"}))
	require.NotNil(t, model.revisions.SelectedRevision())

	model.Update(intents.OpenInlineDescribe{})

	w := &wrapper{ui: model, render: true}
	view := w.View()
	require.NotNil(t, view.Cursor)
	editorCursor := view.Cursor.Position

	model.Update(common.CloseViewMsg{})
	w.render = true
	view = w.View()
	// Only the text object cursor on the revision's node remains.
	require.NotNil(t, view.Cursor)
	assert.NotEqual(t, editorCursor, view.Cursor.Position)
	assert.Equal(t, 0, view.Cursor.Position.X)
}

func TestWrapperUpdate_ExecMsgRefreshesCachedCursorBeforeExec(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)
	model.width = 80
	model.height = 20
	pushDialog(model, input.NewWithTitle("Prompt", "Text: ", ""))

	w := &wrapper{ui: model, render: true}
	view := w.View()
	require.NotNil(t, view.Cursor)

	// Simulate the state after Apply cleared focus but before tea.Exec releases
	// and restores the terminal.
	model.closeDialog()

	updated, cmd := w.Update(common.ExecMsg{Line: "log", Mode: common.ExecJJ})
	require.NotNil(t, cmd)

	view = updated.(*wrapper).View()
	assert.Nil(t, view.Cursor)
}

func Test_Update_PreviewScrollKeysWorkWhenVisible(t *testing.T) {
	tests := []struct {
		name           string
		key            tea.KeyPressMsg
		expectedScroll int // positive = down, negative = up
	}{
		{
			name:           "ctrl+d scrolls half page down",
			key:            tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl},
			expectedScroll: 1,
		},
		{
			name:           "ctrl+u scrolls half page up",
			key:            tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl},
			expectedScroll: -1,
		},
		{
			name:           "ctrl+n scrolls down",
			key:            tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl},
			expectedScroll: 1,
		},
		{
			name:           "ctrl+p scrolls up",
			key:            tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl},
			expectedScroll: -1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			commandRunner := test.NewTestCommandRunner(t)
			ctx := test.NewTestContext(commandRunner)

			model := NewUI(ctx)
			var content strings.Builder
			for i := range 100 {
				fmt.Fprintf(&content, "line %03d\n", i)
			}
			showPreview(t, model, content.String())
			initialView := renderSplitView(model, 100, 50)
			if tc.expectedScroll > 0 {
				model.Update(tc.key)
				assert.NotEqual(t, initialView, renderSplitView(model, 100, 50), "expected scroll down for key %s", tc.name)
			} else {
				model.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
				scrolledView := renderSplitView(model, 100, 50)
				model.Update(tc.key)
				assert.NotEqual(t, scrolledView, renderSplitView(model, 100, 50), "expected scroll up for key %s", tc.name)
			}
		})
	}
}

func Test_Update_PreviewResizeKeysWorkWhenVisible(t *testing.T) {
	origPosition := config.Current.Preview.Position
	origWidth := config.Current.Preview.Size
	config.Current.Preview.Position = "right"
	config.Current.Preview.Size = 50
	t.Cleanup(func() {
		config.Current.Preview.Position = origPosition
		config.Current.Preview.Size = origWidth
	})

	tests := []struct {
		name           string
		key            tea.KeyPressMsg
		expectedResize int // positive = expand, negative = shrink
	}{
		{
			name:           "ctrl+l shrinks preview",
			key:            tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl},
			expectedResize: -1,
		},
		{
			name:           "ctrl+h expands preview",
			key:            tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl},
			expectedResize: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			commandRunner := test.NewTestCommandRunner(t)
			ctx := test.NewTestContext(commandRunner)

			model := NewUI(ctx)
			showPreview(t, model, "preview")

			initialX := splitSeparatorX(t, model)
			model.Update(tc.key)
			newX := splitSeparatorX(t, model)

			if tc.expectedResize > 0 {
				assert.Less(t, newX, initialX, "expected preview to expand for key %s", tc.name)
			} else {
				assert.Greater(t, newX, initialX, "expected preview to shrink for key %s", tc.name)
			}
		})
	}
}

func Test_UpdateStatus_RevsetEditingShowsRevsetHelp(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagList())
	defer commandRunner.Verify()
	ctx := test.NewTestContext(commandRunner)

	model := NewUI(ctx)

	// Activate revset editing
	model.revsetModel.Update(revset.EditRevSetMsg{})
	assert.True(t, model.revsetModel.IsEditing(), "revset should be in editing mode")

	// Trigger status update
	model.updateStatus()
	assert.Equal(t, "revset", model.status.Mode(), "status mode should be 'revset'")
	assert.NotNil(t, model.status.Help(), "status help should be available in revset mode")
}

func Test_UpdateStatus_FlashVisibleShowsHistoryModeAndHelp(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "ui.open_command_history", Scope: "ui", Key: config.StringList{"W"}},
		{Action: "revisions.next", Scope: "revisions", Key: config.StringList{"j"}},
		{Action: "command_history.next", Scope: "command_history", Key: config.StringList{"j"}},
		{Action: "command_history.delete_selected", Scope: "command_history", Key: config.StringList{"d"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.Update(intents.CommandHistoryOpen{})
	model.updateStatus()

	assert.Equal(t, "command history", model.status.Mode())
	entries := help.FlatEntries(model.status.Help())
	require.Len(t, entries, 3)
	assert.Equal(t, "j", entries[0].Label)
	assert.Equal(t, "next", entries[0].Desc)
	assert.Equal(t, "d", entries[1].Label)
	assert.Equal(t, "delete selected", entries[1].Desc)
	assert.Equal(t, "W", entries[2].Label)
	assert.Equal(t, "open command history", entries[2].Desc)
}

func Test_DispatchScopes_UsesCommandHistoryScopeWhenOpen(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.Update(intents.CommandHistoryOpen{})

	scopes := model.dispatchScopes()
	require.NotEmpty(t, scopes)
	assert.Equal(t, keybindings.ScopeName(actions.ScopeCommandHistory), scopes[0].Name)
}

func Test_HandleDispatchedAction_UsesFlashScopeWhenVisible(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.Update(intents.CommandHistoryOpen{})
	scope, ok := model.stackedScope()
	require.True(t, ok)
	assert.Equal(t, keybindings.ScopeName(actions.ScopeCommandHistory), scope)

	cmd, handled := dispatchAction(model, keybindings.Action("command_history.cancel"), nil)
	assert.True(t, handled)
	require.NotNil(t, cmd)
	closeMsg, ok := cmd().(common.CloseViewMsg)
	require.True(t, ok)
	model.Update(closeMsg)
	_, ok = model.stackedScope()
	assert.False(t, ok)
}

func Test_CommandHistoryOpen_WhenOpenLeavesItOpen(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.Update(intents.CommandHistoryOpen{})
	layers := len(model.layers)
	model.Update(intents.CommandHistoryOpen{})

	assert.Len(t, model.layers, layers)
	scope, ok := model.stackedScope()
	require.True(t, ok)
	assert.Equal(t, keybindings.ScopeName(actions.ScopeCommandHistory), scope)
}

func TestUndoDialogRawConfirmationKeysStillWork(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.OpLog(1))
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	test.SimulateModel(model, func() tea.Msg { return intents.Undo{} })
	scope, ok := model.stackedScope()
	require.True(t, ok)
	assert.Equal(t, keybindings.ScopeName(actions.ScopeUndo), scope)

	test.SimulateModel(model, func() tea.Msg {
		return tea.KeyPressMsg{Text: "n", Code: 'n'}
	})

	_, ok = model.stackedScope()
	assert.False(t, ok, "pressing n should close the undo confirmation")
}

func TestRedoDialogRawConfirmationKeysStillWork(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.OpLog(1))
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	test.SimulateModel(model, func() tea.Msg { return intents.Redo{} })
	scope, ok := model.stackedScope()
	require.True(t, ok)
	assert.Equal(t, keybindings.ScopeName(actions.ScopeRedo), scope)

	test.SimulateModel(model, func() tea.Msg {
		return tea.KeyPressMsg{Text: "n", Code: 'n'}
	})

	_, ok = model.stackedScope()
	assert.False(t, ok, "pressing n should close the redo confirmation")
}

func Test_CommentWithExpandedStatus_EscClosesStatusFirst(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.openScreen(comment.New(ctx, "change"))
	model.status.SetStatusExpanded(true)

	cmd, handled := dispatchAction(model, keybindings.Action("ui.cancel"), nil)
	require.True(t, handled)
	test.SimulateModel(model, cmd)

	assert.False(t, model.status.StatusExpanded(), "expanded status should close first")
	assert.NotNil(t, layerOf[*comment.Model](model), "comment view should remain open")

	cmd, handled = dispatchAction(model, keybindings.Action("ui.cancel"), nil)
	require.True(t, handled)
	test.SimulateModel(model, cmd)

	assert.Nil(t, layerOf[*comment.Model](model), "comment view should close after expanded status")
}

func Test_CommentWithExpandedStatus_AppliedCloseStillClosesComment(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.openScreen(comment.New(ctx, "change"))
	model.status.SetStatusExpanded(true)

	model.Update(common.CloseApplied())

	assert.True(t, model.status.StatusExpanded(), "applied close should not collapse expanded status")
	assert.Nil(t, layerOf[*comment.Model](model), "applied close should close comment")
}

func Test_Update_GlobalBindingsFromConfigOverrideLegacyGlobalKeys(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()

	config.Current.Bindings = []config.BindingConfig{
		{
			Action: "ui.cancel",
			Scope:  "ui",
			Key:    config.StringList{"ctrl+x"},
		},
	}

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	ctx.Histories = config.NewHistories()
	model := NewUI(ctx)

	model.flash.Update(intents.AddMessage{Text: "test error", Err: fmt.Errorf("test")})
	model.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	assert.False(t, model.flash.Any(), "ctrl+x should use configured global cancel binding")

	model.flash.Update(intents.AddMessage{Text: "test error", Err: fmt.Errorf("test")})
	model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	assert.True(t, model.flash.Any(), "esc should not act as global cancel when global bindings are configured")
}

func Test_Update_RevisionsEscClearsCheckedSelections_WithDefaultBindings(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	commandRunner.Expect(jj.Log(ctx.CurrentRevset, config.Current.Revisions.Limit, ctx.JJConfig.Templates.Log)).SetOutput([]byte(testLogOutput))
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagListAll())
	commandRunner.Expect(jj.GitRemoteList())
	defer commandRunner.Verify()

	model := NewUI(ctx)
	test.SimulateModel(model, model.revisions.Update(common.RefreshMsg{}))

	test.SimulateModel(model, model.Update(intents.RevisionsToggleSelect{}))
	require.Len(t, ctx.Selection().Checked, 1, "setup should create a checked revision through the root sync path")

	cmd := model.Update(intents.Cancel{})
	test.SimulateModel(model, cmd)
	assert.Empty(t, ctx.Selection().Checked, "esc should clear checked revisions in normal revisions mode")
}

func Test_UpdateStatus_UsesBindingDeclarationOrderForRevisions(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "revisions.next", Scope: "revisions", Key: config.StringList{"j"}},
		{Action: "revisions.prev", Scope: "revisions", Key: config.StringList{"k"}},
		{Action: "revisions.refresh", Scope: "revisions", Key: config.StringList{"r"}},
		{Action: "ui.cancel", Scope: "ui", Key: config.StringList{"esc"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	ctx.Histories = config.NewHistories()
	model := NewUI(ctx)

	model.updateStatus()
	entries := help.FlatEntries(model.status.Help())
	assert.GreaterOrEqual(t, len(entries), 3)
	assert.Equal(t, "j", entries[0].Label)
	assert.Equal(t, "k", entries[1].Label)
	assert.Equal(t, "r", entries[2].Label)
}

func Test_UpdateStatus_IncludesAlwaysOnUiBindings(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "revisions.next", Scope: "revisions", Key: config.StringList{"j"}},
		{Action: "ui.open_command_history", Scope: "ui", Key: config.StringList{"W"}, Desc: "command history"},
	}

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.updateStatus()
	assert.Contains(t, help.FlatEntries(model.status.Help()), help.Entry{Action: "ui.open_command_history", Label: "W", Desc: "command history"})
}

func Test_Update_SequencePrefixBeatsSingleKeyBinding(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "ui.open_oplog", Scope: "revisions", Key: config.StringList{"g"}},
		{Action: "revset.edit", Scope: "revisions", Seq: config.StringList{"g", "r"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagList())
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	// First key only starts pending sequence, should not trigger open_oplog.
	model.Update(tea.KeyPressMsg{Text: "g", Code: 'g'})
	assert.Nil(t, model.dialog())

	// Completing sequence should trigger ui.open_revset.
	model.Update(tea.KeyPressMsg{Text: "r", Code: 'r'})
	assert.True(t, model.revsetModel.IsEditing())
}

func Test_Update_PendingSequenceAutoExpandsStatusWithContinuations(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "ui.open_oplog", Scope: "revisions", Key: config.StringList{"g"}},
		{Action: "revset.edit", Scope: "revisions", Seq: config.StringList{"g", "r"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)
	model.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	_ = model.View()

	model.Update(tea.KeyPressMsg{Text: "g", Code: 'g'})
	assert.True(t, model.status.StatusExpanded(), "pending sequence should auto-expand status")

	model.updateStatus()
	entries := help.FlatEntries(model.status.Help())
	assert.NotEmpty(t, entries)
	assert.Equal(t, "r", entries[0].Label, "pending sequence should show continuation key")
}

func Test_Update_PendingSequenceMismatchClearsAutoExpandedStatus(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "ui.open_oplog", Scope: "revisions", Key: config.StringList{"g"}},
		{Action: "revset.edit", Scope: "revisions", Seq: config.StringList{"g", "r"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)
	model.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	_ = model.View()

	model.Update(tea.KeyPressMsg{Text: "g", Code: 'g'})
	assert.True(t, model.status.StatusExpanded())

	model.Update(tea.KeyPressMsg{Text: "x", Code: 'x'})
	assert.False(t, model.status.StatusExpanded(), "mismatched sequence should clear auto-expanded status")
}

func Test_Update_RevsetEditingInterceptsQuitKey(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "revset.edit", Scope: "revisions", Key: config.StringList{"L"}},
		{Action: "ui.quit", Scope: "ui", Key: config.StringList{"q"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagList())
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.Update(tea.KeyPressMsg{Text: "L", Code: 'L'})
	assert.True(t, model.revsetModel.IsEditing())

	cmd := model.Update(tea.KeyPressMsg{Text: "q", Code: 'q'})
	assert.True(t, model.revsetModel.IsEditing(), "q should be treated as text input while editing revset")
	if cmd != nil {
		msg := cmd()
		_, quit := msg.(tea.QuitMsg)
		assert.False(t, quit, "q in revset editing should not dispatch global quit")
	}
}

func pushDialog(m *Model, dialog common.StackedModel) {
	m.layers = append(m.layers, layer{model: dialog})
}

func layerOf[T common.StackedModel](m *Model) T {
	model, _ := findLayer[T](m)
	return model
}

type scopeOnlyStackedModel struct {
	scope   string
	lastMsg tea.Msg
}

func (m *scopeOnlyStackedModel) Init() tea.Cmd {
	return nil
}

func (m *scopeOnlyStackedModel) Update(msg tea.Msg) tea.Cmd {
	m.lastMsg = msg
	return nil
}

func (m *scopeOnlyStackedModel) ViewRect(_ *render.DisplayContext, _ layout.Box) {}

func (m *scopeOnlyStackedModel) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    keybindings.ScopeName(m.scope),
			Leak:    common.LeakNone,
			Handler: m,
		},
	}
}

func (m *scopeOnlyStackedModel) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	m.lastMsg = intent
	return nil, true
}

func Test_DispatchScopes_UsesStackedScope(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	pushDialog(model, &scopeOnlyStackedModel{scope: actions.ScopeUndo})
	scopes := model.dispatchScopes()
	require.NotEmpty(t, scopes)
	assert.Equal(t, keybindings.ScopeName(actions.ScopeUndo), scopes[0].Name)
}

func Test_HandleDispatchedAction_UsesStackedScope(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	stacked := &scopeOnlyStackedModel{scope: actions.ScopeChoose}
	pushDialog(model, stacked)

	cmd, handled := dispatchAction(model, keybindings.Action("choose.next"), nil)
	assert.True(t, handled)
	assert.Nil(t, cmd)

	intent, ok := stacked.lastMsg.(intents.ChooseNavigate)
	assert.True(t, ok, "stacked model should receive choose intent via scope-based dispatch")
	if ok {
		assert.Equal(t, 1, intent.Delta)
	}
}

func Test_Update_BlockingScopeHandledNilCmdDoesNotReceiveRawKeyAgain(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "choose.cancel", Scope: "choose", Key: config.StringList{"esc"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	stacked := &scopeOnlyStackedModel{scope: actions.ScopeChoose}
	pushDialog(model, stacked)

	cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	assert.Nil(t, cmd, "choose.cancel handler returns nil cmd")

	_, ok := stacked.lastMsg.(intents.ChooseCancel)
	assert.True(t, ok, "blocking scope should keep the handled intent instead of receiving the raw key")
}

func Test_Update_AceJumpBeforeFirstRenderDoesNotPanicOnRawKey(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.Update(intents.StartAceJump{})

	assert.NotPanics(t, func() {
		model.Update(tea.KeyPressMsg{Text: "x", Code: 'x'})
	})
}

func Test_HandleDispatchedAction_RevisionsScopedActionInRebaseMode(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	_, model := newModelWithRevision(t, commandRunner)

	model.Update(intents.OpenRebase{Source: intents.RebaseSourceRevision, Target: intents.ModeTargetDestination})
	assert.False(t, model.revisions.InNormalMode(), "model should be in rebase mode")

	_, handled := dispatchAction(model, "revisions.next", nil)
	assert.True(t, handled, "revisions navigation actions should remain handled in rebase scope")
}

func Test_HandleDispatchedAction_RevisionsScopedActionInSetParentsMode(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetParents("abc123")).SetOutput([]byte("parent1"))
	defer commandRunner.Verify()

	_, model := newModelWithRevision(t, commandRunner)

	model.Update(intents.OpenSetParents{})
	assert.False(t, model.revisions.InNormalMode(), "model should be in set parents mode")

	_, handled := dispatchAction(model, "revisions.next", nil)
	assert.True(t, handled, "revisions navigation actions should remain handled in set parents scope")
}

func Test_HandleIntent_EditEntersRevsetInNormalMode(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagList())
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	cmd, handled := model.HandleIntent(intents.Edit{})
	assert.True(t, handled)
	assert.NotNil(t, cmd)
	assert.True(t, model.revsetModel.IsEditing())
}

func Test_Update_ReloadThemeReadsFileAndKeepsPaletteOnError(t *testing.T) {
	setupThemeTestConfig(t)
	originalPalette := theme.DefaultPalette
	theme.DefaultPalette = theme.NewPalette()
	t.Cleanup(func() { theme.DefaultPalette = originalPalette })
	config.Current.UI.Theme.Dark = "runtime_dark"
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	isolateTerminalAppearance(t)
	theme.DefaultPalette.SetDark(true)
	model := NewUI(ctx)
	themePath := filepath.Join(config.GetConfigDir(), "themes", "runtime_dark.toml")
	for _, foreground := range []string{"#ff0000", "#00ff00"} {
		require.NoError(t, os.WriteFile(themePath, []byte(`title = { fg = "`+foreground+`" }`), 0o644))
		cmd := model.Update(common.ReloadThemeMsg{})
		changed, _, _ := inspectTerminalRefresh(cmd)
		require.True(t, changed)
		assert.Equal(t, lipgloss.Color(foreground), theme.DefaultPalette.Get("", "title", "", false).GetForeground())
	}
	require.NoError(t, os.WriteFile(themePath, []byte(`title = {`), 0o644))
	changed, _, _ := inspectTerminalRefresh(model.Update(common.ReloadThemeMsg{}))
	assert.False(t, changed)
	assert.Equal(t, lipgloss.Color("#00ff00"), theme.DefaultPalette.Get("", "title", "", false).GetForeground())
}

func Test_Update_ReloadThemeEnablesBackgroundBlend(t *testing.T) {
	setupThemeTestConfig(t)
	originalPalette := theme.DefaultPalette
	theme.DefaultPalette = theme.NewPalette()
	t.Cleanup(func() { theme.DefaultPalette = originalPalette })
	originalBlend := config.Current.UI.BackgroundBlend
	config.Current.UI.BackgroundBlend = config.BackgroundBlendConfig{}
	t.Cleanup(func() { config.Current.UI.BackgroundBlend = originalBlend })
	config.Current.UI.Theme.Dark = "runtime_dark"
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	isolateTerminalAppearance(t)
	theme.DefaultPalette.SetDark(true)
	theme.DefaultPalette.SetTerminalBackground("#000000")
	model := NewUI(ctx)
	themePath := filepath.Join(config.GetConfigDir(), "themes", "runtime_dark.toml")
	changed, requested, _ := inspectTerminalRefresh(model.Update(common.ReloadThemeMsg{}))
	require.True(t, changed)
	require.False(t, requested, "disabled blending does not need terminal palette queries")
	require.NoError(t, os.WriteFile(themePath, []byte(`[dark]
background_blend = 0.75
[dark.colors]
"picker badge" = { bg = "green" }
`), 0o644))
	changed, requested, _ = inspectTerminalRefresh(model.Update(common.ReloadThemeMsg{}))
	require.True(t, changed)
	require.True(t, requested, "enabling blending must query terminal ANSI colors")
	changed, requested, _ = inspectTerminalRefresh(model.Update(uv.UnknownOscEvent("\x1b]4;2;rgb:00/aa/00\x07")))
	require.True(t, changed)
	assert.False(t, requested, "palette replies must not trigger more queries")
	assert.Equal(t, lipgloss.Color("#005500"), theme.DefaultPalette.GetBlended("picker", "", "badge", false).GetBackground())
}

func Test_HandleIntent_ChangeThemeUpdatesCurrentMode(t *testing.T) {
	setupThemeTestConfig(t)

	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	isolateTerminalAppearance(t)
	theme.DefaultPalette.SetDark(true)
	model := NewUI(ctx)

	cmd, handled := model.HandleIntent(intents.ChangeTheme{Name: "runtime_dark"})
	require.True(t, handled)
	require.NotNil(t, cmd)
	_, ok := cmd().(common.ThemeChangedMsg)
	require.True(t, ok)

	assert.Equal(t, "runtime_dark", config.Current.UI.Theme.Dark)
	assert.Equal(t, "", config.Current.UI.Theme.Light)
}

func Test_HandleIntent_ChangeThemeUpdatesLightModeWhenActive(t *testing.T) {
	setupThemeTestConfig(t)

	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	isolateTerminalAppearance(t)
	theme.DefaultPalette.SetDark(false)
	model := NewUI(ctx)

	cmd, handled := model.HandleIntent(intents.ChangeTheme{Name: "runtime_light"})
	require.True(t, handled)
	require.NotNil(t, cmd)
	_, ok := cmd().(common.ThemeChangedMsg)
	require.True(t, ok)

	assert.Equal(t, "", config.Current.UI.Theme.Dark)
	assert.Equal(t, "runtime_light", config.Current.UI.Theme.Light)
}

func Test_HandleIntent_ChangeThemeRollsBackOnLoadError(t *testing.T) {
	setupThemeTestConfig(t)
	config.Current.UI.Theme.Dark = "runtime_dark"
	config.Current.UI.Theme.Light = "runtime_light"

	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	isolateTerminalAppearance(t)
	theme.DefaultPalette.SetDark(true)
	model := NewUI(ctx)

	cmd, handled := model.HandleIntent(intents.ChangeTheme{Name: "missing_theme"})
	require.True(t, handled)
	require.NotNil(t, cmd)
	msg := cmd()
	flash, ok := msg.(intents.AddMessage)
	require.True(t, ok)
	assert.Error(t, flash.Err)

	assert.Equal(t, "runtime_dark", config.Current.UI.Theme.Dark)
	assert.Equal(t, "runtime_light", config.Current.UI.Theme.Light)
}

func setupThemeTestConfig(t *testing.T) {
	t.Helper()
	origTheme := config.Current.UI.Theme
	t.Cleanup(func() { config.Current.UI.Theme = origTheme })
	config.Current.UI.Theme = config.ThemeConfig{}

	configDir := t.TempDir()
	t.Setenv("JJUI_CONFIG_DIR", configDir)
	themesDir := filepath.Join(configDir, "themes")
	require.NoError(t, os.MkdirAll(themesDir, 0o755))
	for _, name := range []string{"runtime_dark", "runtime_light", "runtime_both"} {
		themePath := filepath.Join(themesDir, name+".toml")
		require.NoError(t, os.WriteFile(themePath, []byte(`title = { fg = "blue" }
`), 0o644))
	}
}

func Test_Update_RevsetScopedConfiguredActionDispatchesWhileEditing(t *testing.T) {
	origBindings := config.Current.Bindings
	origActions := config.Current.Actions
	defer func() {
		config.Current.Bindings = origBindings
		config.Current.Actions = origActions
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "revset.edit", Scope: "revisions", Key: config.StringList{"L"}},
		{Action: "revset_main_apply", Scope: "revset", Key: config.StringList{"ctrl+t"}},
	}
	config.Current.Actions = []config.ActionConfig{
		{Name: "revset_main_apply", Lua: `revset.set("main")`},
	}

	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagList())
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.Update(tea.KeyPressMsg{Text: "L", Code: 'L'})
	assert.True(t, model.revsetModel.IsEditing())

	cmd := model.Update(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	assert.NotNil(t, cmd, "ctrl+t should dispatch revset-scoped custom action")
	if cmd != nil {
		msg := cmd()
		runLua, ok := msg.(common.RunLuaScriptMsg)
		assert.True(t, ok, "expected RunLuaScriptMsg from custom revset action")
		if ok {
			assert.Contains(t, runLua.Script, `revset.set("main")`)
		}
	}
}

func Test_Update_LuaActionDispatchesBuiltInAction(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagList())
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	require.NoError(t, scripting.InitVM(ctx))
	defer scripting.CloseVM(ctx)
	model := NewUI(ctx)

	cmd := model.Update(common.RunLuaScriptMsg{Script: `jjui.revset.edit()`})
	assert.NotNil(t, cmd)

	test.SimulateModel(model, cmd)
	assert.True(t, model.revsetModel.IsEditing(), "lua-dispatched revset.edit should enter revset editing")
}

func Test_Update_LuaRevsetSetWorksOutsideRevsetScope(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	ctx.CurrentRevset = "old"
	model := NewUI(ctx)

	cmd := model.Update(common.DispatchActionMsg{
		Action: "revset.set",
		Args:   map[string]any{"value": "new"},
	})
	require.NotNil(t, cmd)

	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)

	applied := false
	for _, batchCmd := range batch {
		msg := batchCmd()
		if revsetMsg, ok := msg.(common.UpdateRevSetMsg); ok {
			applied = true
			model.Update(revsetMsg)
		}
	}

	require.True(t, applied, "revset.set should emit an UpdateRevSetMsg")
	assert.Equal(t, "new", ctx.CurrentRevset)
}

func Test_Update_LuaBuiltinActionBypassesConfiguredOverride(t *testing.T) {
	origActions := config.Current.Actions
	defer func() {
		config.Current.Actions = origActions
	}()
	config.Current.Actions = []config.ActionConfig{
		{Name: "revset.edit", Lua: `flash("override")`},
	}

	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagList())
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	require.NoError(t, scripting.InitVM(ctx))
	defer scripting.CloseVM(ctx)
	model := NewUI(ctx)

	cmd := model.Update(common.RunLuaScriptMsg{Script: `jjui.revset.edit()`})
	require.NotNil(t, cmd)
	test.SimulateModel(model, cmd)
	assert.False(t, model.revsetModel.IsEditing(), "override should replace default action behavior")

	cmd = model.Update(common.RunLuaScriptMsg{Script: `jjui.builtin.revset.edit()`})
	require.NotNil(t, cmd)
	test.SimulateModel(model, cmd)
	assert.True(t, model.revsetModel.IsEditing(), "builtin action should bypass override and run default behavior")
}

func Test_Update_OperationScopedConfiguredActionOverridesBuiltInIntent(t *testing.T) {
	origActions := config.Current.Actions
	defer func() {
		config.Current.Actions = origActions
	}()
	config.Current.Actions = []config.ActionConfig{
		{Name: "revisions.details.refresh", Lua: `flash("override")`},
	}

	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.Snapshot())
	commandRunner.Expect(jj.Status("abc123"))
	defer commandRunner.Verify()

	_, model := newModelWithRevision(t, commandRunner)

	model.Update(intents.OpenDetails{})
	require.Equal(t, "details", model.revisions.CurrentOperation().Name(), "details operation should be active")

	cmd := model.Update(common.DispatchActionMsg{Action: "revisions.details.refresh"})
	require.NotNil(t, cmd)
	msg := cmd()
	runLua, ok := msg.(common.RunLuaScriptMsg)
	require.True(t, ok, "configured action should run before operation intent resolution")
	assert.Contains(t, runLua.Script, `flash("override")`)
}

func Test_Update_DispatchedDiffShowOpensAndUpdatesDiff(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	cmd := model.Update(common.DispatchActionMsg{
		Action:  "diff.show",
		Args:    map[string]any{"content": "new"},
		BuiltIn: true,
	})
	require.Nil(t, cmd)
	require.NotNil(t, layerOf[*diff.Model](model))
	assert.Equal(t, "new", test.Stripped(test.RenderImmediate(layerOf[*diff.Model](model), 20, 3)))
}

func Test_Update_DispatchedDiffShowUpdatesExistingDiff(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)
	model.openScreen(diff.NewWithContext(nil, "old", nil))

	cmd := model.Update(common.DispatchActionMsg{
		Action:  "diff.show",
		Args:    map[string]any{"content": "new"},
		BuiltIn: true,
	})
	require.Nil(t, cmd)
	require.NotNil(t, layerOf[*diff.Model](model))
	assert.Equal(t, "new", test.Stripped(test.RenderImmediate(layerOf[*diff.Model](model), 20, 3)))
}

func Test_Update_CommentShowOpensTopLevelCommentView(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := NewUI(ctx)
	commit := jj.Commit{ChangeId: "change", CommitId: "commit"}

	cmd := model.Update(intents.CommentShow{
		ChangeID: commit.ChangeId,
	})

	require.NotNil(t, cmd)
	require.NotNil(t, layerOf[*comment.Model](model))
	firstComment := layerOf[*comment.Model](model)
	model.Update(common.CloseViewMsg{})
	assert.Nil(t, layerOf[*comment.Model](model))

	model.Update(intents.CommentShow{
		ChangeID: commit.ChangeId,
	})
	require.NotNil(t, layerOf[*comment.Model](model))
	assert.NotSame(t, firstComment, layerOf[*comment.Model](model))
}

func Test_Update_DiffEscClosesDiffAndRestoresDetails(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.Snapshot())
	commandRunner.Expect(jj.Status("abc123"))
	defer commandRunner.Verify()

	_, model := newModelWithRevision(t, commandRunner)

	model.Update(intents.OpenDetails{})
	require.Equal(t, "details", model.revisions.CurrentOperation().Name(), "details operation should be active")

	model.Update(intents.DiffShow{Content: "diff content"})
	require.NotNil(t, layerOf[*diff.Model](model), "diff should open over details")

	cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	require.NotNil(t, cmd, "esc in diff should close diff")
	closeMsg, ok := cmd().(common.CloseViewMsg)
	require.True(t, ok, "esc in diff should dispatch close-view")

	model.Update(closeMsg)
	assert.Nil(t, layerOf[*diff.Model](model), "diff should close after esc")
	assert.Equal(t, "details", model.revisions.CurrentOperation().Name(), "details should remain active after closing diff")
}

func Test_Update_OpenTargetPickerWhileDiffActiveCreatesRootOverlay(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)
	model.openScreen(diff.NewWithContext(ctx, "diff content", jj.Diff("abc123", jj.FileName{})))

	cmd := model.Update(common.OpenTargetPickerMsg{
		Sources: []source.Source{source.FileSource{Files: []jj.FileName{jj.NewFileName("a.go")}}},
	})
	require.NotNil(t, cmd)
	test.SimulateModel(model, cmd)

	require.NotNil(t, model.dialog())
	_, ok := model.dialog().(*target_picker.Model)
	require.True(t, ok)

	model.Update(tea.WindowSizeMsg{Width: 40, Height: 8})
	rendered := model.View()
	assert.Contains(t, rendered, "a.go")
}

func Test_Update_DiffTargetPickerClosesOnSelectionAndCancel(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)
	model.openScreen(diff.NewWithContext(ctx, "diff content", jj.Diff("abc123", jj.FileName{})))

	cmd := model.Update(common.OpenTargetPickerMsg{
		Sources: []source.Source{source.FileSource{Files: []jj.FileName{jj.NewFileName("a.go")}}},
	})
	require.NotNil(t, cmd)
	test.SimulateModel(model, cmd)
	require.NotNil(t, model.dialog())

	model.Update(target_picker.TargetSelectedMsg{File: jj.NewFileName("a.go")})
	assert.Nil(t, model.dialog())

	cmd = model.Update(common.OpenTargetPickerMsg{
		Sources: []source.Source{source.FileSource{Files: []jj.FileName{jj.NewFileName("a.go")}}},
	})
	require.NotNil(t, cmd)
	test.SimulateModel(model, cmd)
	require.NotNil(t, model.dialog())

	model.Update(target_picker.TargetPickerCancelMsg{})
	assert.Nil(t, model.dialog())
}

func Test_Update_OpenTargetPickerWhileCommentActiveCreatesRootOverlay(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)
	model.openScreen(comment.New(ctx, ""))

	cmd := model.Update(common.OpenTargetPickerMsg{
		Sources: []source.Source{source.FileSource{Files: []jj.FileName{jj.NewFileName("a.go")}}},
	})
	require.NotNil(t, cmd)
	test.SimulateModel(model, cmd)

	require.NotNil(t, model.dialog())
	_, ok := model.dialog().(*target_picker.Model)
	require.True(t, ok)

	model.Update(target_picker.TargetPickerCancelMsg{})
	assert.Nil(t, model.dialog())
	assert.NotNil(t, layerOf[*comment.Model](model))
}

func Test_Update_DispatchedPreviewShowUpdatesVisiblePreview(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)
	showPreview(t, model, "old")

	cmd := model.Update(common.DispatchActionMsg{
		Action:  "ui.preview.show",
		Args:    map[string]any{"content": "new"},
		BuiltIn: true,
	})
	require.Nil(t, cmd)
	assert.Contains(t, renderSplitView(model, 20, 3), "new")
}

func Test_Update_DispatchedPreviewShowOpensHiddenPreview(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	cmd := model.Update(common.DispatchActionMsg{
		Action:  "ui.preview.show",
		Args:    map[string]any{"content": "new"},
		BuiltIn: true,
	})
	require.Nil(t, cmd)
	assert.True(t, model.splitContainer.ContentVisible())
	assert.Contains(t, renderSplitView(model, 20, 3), "new")
}

func Test_Update_DispatchedPreviewSetSizeOpensPreviewAtGivenPercent(t *testing.T) {
	origPosition := config.Current.Preview.Position
	config.Current.Preview.Position = "right"
	t.Cleanup(func() { config.Current.Preview.Position = origPosition })

	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := NewUI(ctx)

	model.Update(common.DispatchActionMsg{
		Action:  "ui.preview.set_size",
		Args:    map[string]any{"percent": float64(70)},
		BuiltIn: true,
	})
	assert.True(t, model.splitContainer.ContentVisible())
	assert.Equal(t, 29, splitSeparatorX(t, model)) // 30% of the 99 columns left after the separator
	size, ok := model.QueryState("ui.preview.size")
	assert.True(t, ok)
	assert.Equal(t, float64(70), size)
}

func Test_Update_LuaInputEscCancelsAndFinishesScript(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "input.cancel", Scope: "input", Key: config.StringList{"esc"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	require.NoError(t, scripting.InitVM(ctx))
	defer scripting.CloseVM(ctx)
	model := NewUI(ctx)

	cmd := model.Update(common.RunLuaScriptMsg{Script: `local name = input("name")`})
	require.NotNil(t, cmd)
	test.SimulateModel(model, cmd)
	require.NotEmpty(t, model.scriptRunners, "script should wait for input")
	require.NotNil(t, model.dialog(), "input view should be stacked")

	cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	require.NotNil(t, cmd, "esc in input scope should forward cancel to input model")
	test.SimulateModel(model, cmd)

	assert.Nil(t, model.dialog(), "input should close after esc")
	assert.Empty(t, model.scriptRunners, "script should finish after input cancel")
}

func Test_Update_LuaScriptsPressedWhileOneRunsRunInOrder(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "input.cancel", Scope: "input", Key: config.StringList{"esc"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	require.NoError(t, scripting.InitVM(ctx))
	defer scripting.CloseVM(ctx)
	model := NewUI(ctx)

	test.SimulateModel(model, model.Update(common.RunLuaScriptMsg{Script: `order = "first"; input("name")`}))
	require.NotEmpty(t, model.scriptRunners, "script should wait for input")

	test.SimulateModel(model, model.Update(common.RunLuaScriptMsg{Script: `order = order .. ",second"`}))
	test.SimulateModel(model, model.Update(common.RunLuaScriptMsg{Script: `order = order .. ",third"`}))
	assert.Equal(t, lua.LString("first"), ctx.ScriptVM.GetGlobal("order"), "queued scripts should wait")
	assert.False(t, model.flash.Any(), "queued scripts should not be refused")

	test.SimulateModel(model, model.Update(tea.KeyPressMsg{Code: tea.KeyEsc}))

	assert.Equal(t, lua.LString("first,second,third"), ctx.ScriptVM.GetGlobal("order"))
	assert.Empty(t, model.scriptRunners)
	assert.Empty(t, model.queuedScripts)
}

func Test_Update_LuaScriptQueueIsBounded(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	require.NoError(t, scripting.InitVM(ctx))
	defer scripting.CloseVM(ctx)
	model := NewUI(ctx)

	test.SimulateModel(model, model.Update(common.RunLuaScriptMsg{Script: `input("name")`}))
	require.NotEmpty(t, model.scriptRunners, "script should wait for input")

	for range maxQueuedScripts {
		test.SimulateModel(model, model.Update(common.RunLuaScriptMsg{Script: `x = 1`}))
	}
	assert.False(t, model.flash.Any())

	test.SimulateModel(model, model.Update(common.RunLuaScriptMsg{Script: `x = 1`}))
	assert.True(t, model.flash.Any(), "a full queue should refuse the script")
	assert.Len(t, model.queuedScripts, maxQueuedScripts)
}

func Test_Update_LuaChooseEscViaUiCancelFinishesScript(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "ui.cancel", Scope: "ui", Key: config.StringList{"esc"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	require.NoError(t, scripting.InitVM(ctx))
	defer scripting.CloseVM(ctx)
	model := NewUI(ctx)

	cmd := model.Update(common.RunLuaScriptMsg{Script: `local choice = choose({"a", "b"})`})
	require.NotNil(t, cmd)
	test.SimulateModel(model, cmd)
	require.NotEmpty(t, model.scriptRunners, "script should wait for choose")
	require.NotNil(t, model.dialog(), "choose view should be stacked")

	cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	require.NotNil(t, cmd, "esc should dispatch ui.cancel when choose.cancel is not configured")
	test.SimulateModel(model, cmd)

	assert.Nil(t, model.dialog(), "choose should close after esc")
	assert.Empty(t, model.scriptRunners, "script should finish after choose cancel")
}

func Test_Update_LuaActionRejectsInvalidBuiltInArgs(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	require.NoError(t, scripting.InitVM(ctx))
	defer scripting.CloseVM(ctx)
	model := NewUI(ctx)

	cmd := model.Update(common.RunLuaScriptMsg{Script: `jjui.revert.set_target({ target = "bad" })`})
	assert.NotNil(t, cmd)

	test.SimulateModel(model, cmd)
	assert.True(t, model.flash.Any(), "invalid canonical action args should surface an error flash message")
	assert.Empty(t, model.scriptRunners, "script should finish after invalid action args are reported")
}

func Test_Update_ChangeIdKeysWorkTheFileList(t *testing.T) {
	const statusOutput = "<<file status_char::M>><<file:: >><<file display_diff_path::file.txt>>\n"
	const logOutput = "<<log commit node mutable::○>>  <<log commit mutable change_id shortest prefix::child>><<log commit mutable:: >><<log commit mutable commit_id shortest prefix::childcommit>><<log commit mutable::>>\n"

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	commandRunner.Expect(jj.Log(ctx.CurrentRevset, config.Current.Revisions.Limit, ctx.JJConfig.Templates.Log)).SetOutput([]byte(logOutput))
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagListAll())
	commandRunner.Expect(jj.GitRemoteList())
	commandRunner.Expect(jj.Snapshot())
	commandRunner.Expect(jj.Status("child")).SetOutput([]byte(statusOutput))
	defer commandRunner.Verify()

	model := NewUI(ctx)
	test.SimulateModel(model, model.revisions.Update(common.RefreshMsg{SelectedRevision: "child"}))

	test.SimulateModel(model, test.Type("l"))
	require.Equal(t, "details", model.revisions.CurrentOperation().Name(), "focusing the change id opens details")
	assert.True(t, model.revisions.InNormalMode())

	test.SimulateModel(model, test.Type("j "))
	assert.False(t, model.revisions.InNormalMode(), "j enters the file list")
	require.Len(t, ctx.Selection().Checked, 1)

	test.SimulateModel(model, test.Type("k"))
	assert.True(t, model.revisions.InNormalMode(), "k past the first file returns to the change id")
	assert.Empty(t, ctx.Selection().Checked, "leaving the files unchecks them")

	test.SimulateModel(model, test.Type("/"))
	assert.False(t, model.revisions.InNormalMode(), "/ on the change id filters the files")
	test.SimulateModel(model, test.Press(tea.KeyEsc))
	test.SimulateModel(model, test.Type("h"))
	assert.True(t, model.revisions.InNormalMode(), "h leaves the files")

	test.SimulateModel(model, test.Press(tea.KeyEsc))
	assert.Equal(t, "normal", model.revisions.CurrentOperation().Name(), "esc on the change id closes details")
}

func Test_Update_RefreshReloadsTheFilesUnderTheChangeId(t *testing.T) {
	const logOutput = "<<log commit node mutable::○>>  <<log commit mutable change_id shortest prefix::child>><<log commit mutable:: >><<log commit mutable commit_id shortest prefix::childcommit>><<log commit mutable::>>\n"

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	commandRunner.Expect(jj.Log(ctx.CurrentRevset, config.Current.Revisions.Limit, ctx.JJConfig.Templates.Log)).SetOutput([]byte(logOutput))
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagListAll())
	commandRunner.Expect(jj.GitRemoteList())
	commandRunner.Expect(jj.Snapshot())
	status := commandRunner.Expect(jj.Status("child")).SetOutput([]byte("<<file status_char::M>><<file:: >><<file display_diff_path::before.txt>>\n"))
	defer commandRunner.Verify()

	model := NewUI(ctx)
	model.width, model.height = 80, 10
	test.SimulateModel(model, model.revisions.Update(common.RefreshMsg{SelectedRevision: "child"}))
	test.SimulateModel(model, test.Type("l"))
	require.True(t, model.revisions.InNormalMode(), "the change id is focused, not a file")
	require.Contains(t, model.View(), "before.txt")

	status.SetOutput([]byte("<<file status_char::M>><<file:: >><<file display_diff_path::after.txt>>\n"))
	test.SimulateModel(model, func() tea.Msg { return tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl} })
	assert.Contains(t, model.View(), "after.txt", "ctrl+r reloads the files under the change id")
}

func Test_Update_LuaDetailsCloseJumpParentOpenDetailsSequencesActions(t *testing.T) {
	const statusOutput = "<<file status_char::M>><<file:: >><<file display_diff_path::file.txt>>\n"
	const logOutput = "<<log commit node mutable::○>>  <<log commit mutable change_id shortest prefix::child>><<log commit mutable:: >><<log commit mutable commit_id shortest prefix::childcommit>><<log commit mutable::>>\n" +
		"<<log commit node mutable::○>>  <<log commit mutable change_id shortest prefix::parent>><<log commit mutable:: >><<log commit mutable commit_id shortest prefix::parentcommit>><<log commit mutable::>>\n"

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	commandRunner.Expect(jj.Log(ctx.CurrentRevset, config.Current.Revisions.Limit, ctx.JJConfig.Templates.Log)).SetOutput([]byte(logOutput))
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagListAll())
	commandRunner.Expect(jj.GitRemoteList())
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(&jj.Commit{ChangeId: "child", CommitId: "childcommit"}))).SetOutput([]byte("parentcommit"))
	commandRunner.Expect(jj.Status("child")).SetOutput([]byte(statusOutput))
	commandRunner.Expect(jj.Snapshot())
	commandRunner.Expect(jj.Status("parent")).SetOutput([]byte(statusOutput))
	defer commandRunner.Verify()

	require.NoError(t, scripting.InitVM(ctx))
	defer scripting.CloseVM(ctx)
	model := NewUI(ctx)
	test.SimulateModel(model, model.revisions.Update(common.RefreshMsg{SelectedRevision: "child"}))
	require.NotNil(t, model.revisions.SelectedRevision())
	require.Equal(t, "child", model.revisions.SelectedRevision().GetChangeId())

	model.Update(intents.OpenDetails{})
	require.Equal(t, "details", model.revisions.CurrentOperation().Name(), "details operation should be active")

	cmd := model.Update(common.RunLuaScriptMsg{Script: `
		revisions.details.cancel()
		revisions.jump_to_parent()
		selection_after_jump = context.change_id()
		revisions.open_details()
	`})
	require.NotNil(t, cmd)
	test.SimulateModel(model, cmd)

	require.NotNil(t, model.revisions.SelectedRevision())
	assert.Equal(t, "parent", model.revisions.SelectedRevision().GetChangeId())
	assert.Equal(t, lua.LString("parent"), ctx.ScriptVM.GetGlobal("selection_after_jump"))
	assert.Equal(t, "details", model.revisions.CurrentOperation().Name())
	assert.Empty(t, model.scriptRunners)
}

func Test_Update_ExecHistoryUpDownNavigationInStatusInputScope(t *testing.T) {
	origBindings := config.Current.Bindings
	origSuggest := config.Current.Suggest.Exec.Mode
	defer func() {
		config.Current.Bindings = origBindings
		config.Current.Suggest.Exec.Mode = origSuggest
	}()

	config.Current.Suggest.Exec.Mode = "off"
	config.Current.Bindings = []config.BindingConfig{
		{Action: "ui.exec_shell", Scope: "ui", Key: config.StringList{"$"}},
		{Action: "status.input.cancel", Scope: "status.input", Key: config.StringList{"esc"}},
		{Action: "status.input.apply", Scope: "status.input", Key: config.StringList{"enter"}},
		{Action: "status.input.autocomplete", Scope: "status.input", Key: config.StringList{"ctrl+r"}},
		{Action: "status.input.prev", Scope: "status.input", Key: config.StringList{"up", "ctrl+p"}},
		{Action: "status.input.next", Scope: "status.input", Key: config.StringList{"down", "ctrl+n"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	ctx.Histories = config.NewHistories()
	history := ctx.Histories.GetHistory(config.HistoryKey("exec sh"), true)
	history.Append("first-cmd")
	history.Append("second-cmd")

	model := NewUI(ctx)

	model.width = 60
	model.height = 10
	model.Update(tea.KeyPressMsg{Text: "$", Code: '$'})
	_, ok := model.dialog().(*exec_prompt.Model)
	assert.True(t, ok, "exec shell should open the exec prompt")
	assert.True(t, hasScope(model, string(actions.ScopeStatusInput)))

	inputLine := func() string {
		lines := strings.Split(ansi.Strip(model.View()), "\n")
		return strings.TrimSpace(lines[len(lines)-2])
	}
	initial := inputLine()

	model.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	firstNav := inputLine()
	assert.NotEqual(t, initial, firstNav, "up should navigate to a history command")

	model.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	secondNav := inputLine()
	assert.NotEqual(t, initial, secondNav, "down should navigate to a history command")
	assert.NotEqual(t, firstNav, secondNav, "down should move to a different history entry")
}

func Test_UpdateStatus_RevsetEditingUsesDispatcherHelpWhenAvailable(t *testing.T) {
	origBindings := config.Current.Bindings
	origActions := config.Current.Actions
	defer func() {
		config.Current.Bindings = origBindings
		config.Current.Actions = origActions
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "revset_main_apply", Scope: "revset", Key: config.StringList{"ctrl+t"}},
	}
	config.Current.Actions = []config.ActionConfig{
		{Name: "revset_main_apply", Lua: `revset.set("main")`},
	}

	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagList())
	defer commandRunner.Verify()
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.revsetModel.Update(revset.EditRevSetMsg{})
	assert.True(t, model.revsetModel.IsEditing())

	model.updateStatus()
	entries := help.FlatEntries(model.status.Help())
	assert.NotEmpty(t, entries)
	assert.Equal(t, "ctrl+t", entries[0].Label)
}

func Test_UpdateStatus_CustomLuaActionUsesConfiguredDescription(t *testing.T) {
	origBindings := config.Current.Bindings
	origActions := config.Current.Actions
	defer func() {
		config.Current.Bindings = origBindings
		config.Current.Actions = origActions
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "my_quit", Desc: "My quit", Scope: "revisions", Key: config.StringList{"x"}},
	}
	config.Current.Actions = []config.ActionConfig{
		{Name: "my_quit", Lua: `print("quit")`},
	}

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.updateStatus()
	entries := help.FlatEntries(model.status.Help())
	assert.NotEmpty(t, entries)
	assert.Equal(t, "My quit", entries[0].Desc)
}

func Test_Update_InlineDescribeDispatcherKeysWorkWhileEditing(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "revisions.inline_describe.cancel", Scope: "revisions.inline_describe", Key: config.StringList{"esc"}},
		{Action: "revisions.inline_describe.apply", Scope: "revisions.inline_describe", Key: config.StringList{"alt+enter"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetDescription("abc123")).SetOutput([]byte("old desc"))
	defer commandRunner.Verify()

	_, model := newModelWithRevision(t, commandRunner)

	model.Update(intents.OpenInlineDescribe{})
	scopes := model.dispatchScopes()
	require.NotEmpty(t, scopes)
	require.Equal(t, keybindings.ScopeName(actions.ScopeInlineDescribe), scopes[0].Name)
	foundCancel := false
	foundAccept := false
	for _, b := range config.BindingsToRuntime(config.Current.Bindings) {
		if b.Scope != keybindings.ScopeName(actions.ScopeInlineDescribe) {
			continue
		}
		if b.Action == "revisions.inline_describe.cancel" {
			foundCancel = true
		}
		if b.Action == "revisions.inline_describe.apply" {
			foundAccept = true
		}
	}
	require.True(t, foundCancel)
	require.True(t, foundAccept)
	cmd, handled := dispatchAction(model, "revisions.inline_describe.cancel", nil)
	require.True(t, handled)
	require.NotNil(t, cmd)

	// esc should dispatch cancel intent for inline describe.
	cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	assert.NotNil(t, cmd)
	if cmd != nil {
		_, ok := cmd().(common.CloseViewMsg)
		assert.True(t, ok, "esc should close inline describe via dispatcher")
	}

	// Verify alt+enter dispatches inline_describe_accept while editing.
	cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	assert.NotNil(t, cmd, "alt+enter should trigger inline_describe_accept via dispatcher")
}

func Test_Update_DetailsCloseClearsSelectedFiles(t *testing.T) {
	const statusOutput = "<<file status_char::M>><<file:: >><<file display_diff_path::file.txt>>\n<<file status_char::A>><<file:: >><<file display_diff_path::newfile.txt>>\n"

	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.Snapshot())
	commandRunner.Expect(jj.Status("abc123")).SetOutput([]byte(statusOutput))
	defer commandRunner.Verify()

	ctx, model := newModelWithRevision(t, commandRunner)

	test.SimulateModel(model, func() tea.Msg { return intents.OpenDetails{} })
	require.Equal(t, "details", model.revisions.CurrentOperation().Name(), "details operation should be active")

	test.SimulateModel(model, func() tea.Msg { return intents.DetailsNavigate{Delta: 1} })
	test.SimulateModel(model, test.Type("m"))
	require.Len(t, ctx.Selection().Checked, 1, "details selection should be tracked before close")

	test.SimulateModel(model, test.Press(tea.KeyEsc))
	assert.Equal(t, "normal", model.revisions.CurrentOperation().Name(), "esc should close details")
	assert.Empty(t, ctx.Selection().Checked, "closing details should clear selected files from context")
}

func Test_Update_DetailsEscClosesOperation(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "revisions.details.cancel", Scope: "revisions.details", Key: config.StringList{"esc"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	commandRunner.Expect(jj.Snapshot())
	commandRunner.Expect(jj.Status("abc123")).SetOutput([]byte("<<file status_char::M>><<file:: >><<file display_diff_path::file.txt>>\n"))
	_, model := newModelWithRevision(t, commandRunner)

	test.SimulateModel(model, func() tea.Msg { return intents.OpenDetails{} })
	test.SimulateModel(model, func() tea.Msg { return intents.DetailsNavigate{Delta: 1} })
	require.False(t, model.revisions.InNormalMode(), "a focused file puts details in front")

	cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	require.NotNil(t, cmd, "esc should resolve to revisions.details.cancel")

	msg := cmd()
	closeMsg, ok := msg.(common.CloseViewMsg)
	require.True(t, ok, "esc should dispatch a close-view message from details")
	assert.False(t, closeMsg.Applied, "plain esc should close without applied state")

	model.Update(closeMsg)
	assert.Equal(t, "normal", model.revisions.CurrentOperation().Name(), "details esc should close details operation")
}

func Test_Update_DetailsEscClosesOperation_WithDefaultBindings(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	commandRunner.Expect(jj.Snapshot())
	commandRunner.Expect(jj.Status("abc123")).SetOutput([]byte("<<file status_char::M>><<file:: >><<file display_diff_path::file.txt>>\n"))
	_, model := newModelWithRevision(t, commandRunner)

	test.SimulateModel(model, func() tea.Msg { return intents.OpenDetails{} })
	test.SimulateModel(model, func() tea.Msg { return intents.DetailsNavigate{Delta: 1} })
	require.False(t, model.revisions.InNormalMode(), "a focused file puts details in front")

	cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	require.NotNil(t, cmd, "default esc binding should resolve in details scope")

	msg := cmd()
	closeMsg, ok := msg.(common.CloseViewMsg)
	require.True(t, ok, "default details esc should dispatch a close-view message")

	model.Update(closeMsg)
	assert.Equal(t, "normal", model.revisions.CurrentOperation().Name(), "default details esc should close details operation")
}

func Test_Update_DetailsFilterUsesDefaultBindingsAndClearsBeforeClose(t *testing.T) {
	const statusOutput = "<<file status_char::M>><<file:: >><<file display_diff_path::file.txt>>\n<<file status_char::A>><<file:: >><<file display_diff_path::newfile.txt>>\n"

	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.Snapshot())
	commandRunner.Expect(jj.Status("abc123")).SetOutput([]byte(statusOutput))
	defer commandRunner.Verify()

	_, model := newModelWithRevision(t, commandRunner)
	test.SimulateModel(model, func() tea.Msg { return intents.OpenDetails{} })
	op := model.revisions.CurrentOperation().(*details.Operation)
	test.SimulateModel(model, func() tea.Msg { return intents.DetailsNavigate{Delta: 1} })

	model.Update(tea.KeyPressMsg{Text: "/", Code: '/'})
	assert.True(t, op.IsEditing())
	for _, r := range "new" {
		model.Update(tea.KeyPressMsg{Text: string(r), Code: r})
	}
	model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.False(t, op.IsEditing())
	assert.Contains(t, test.Stripped(test.RenderBlock(op, op.Current, operations.SlotAfter, 40)), "/ new")

	cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	assert.Nil(t, cmd, "first esc should clear the applied filter")
	assert.False(t, model.revisions.InNormalMode())
	assert.NotContains(t, test.Stripped(test.RenderBlock(op, op.Current, operations.SlotAfter, 40)), "/ new")

	cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	require.NotNil(t, cmd, "second esc should close details")
	test.SimulateModel(model, cmd)
	assert.Equal(t, "normal", model.revisions.CurrentOperation().Name())
}

func Test_Update_CommandErrorAfterClosingDetailsWithSelectedFiles_AllowsEscToDismissFlash(t *testing.T) {
	const statusOutput = "<<file status_char::M>><<file:: >><<file display_diff_path::file.txt>>\n<<file status_char::A>><<file:: >><<file display_diff_path::newfile.txt>>\n"

	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.Snapshot())
	commandRunner.Expect(jj.Status("abc123")).SetOutput([]byte(statusOutput))
	defer commandRunner.Verify()

	ctx, model := newModelWithRevision(t, commandRunner)

	test.SimulateModel(model, func() tea.Msg { return intents.OpenDetails{} })
	require.Equal(t, "details", model.revisions.CurrentOperation().Name(), "details operation should be active")

	test.SimulateModel(model, func() tea.Msg { return intents.DetailsNavigate{Delta: 1} })
	test.SimulateModel(model, test.Type("m"))
	require.Len(t, ctx.Selection().Checked, 1, "details selection should be tracked before close")

	model.Update(common.CloseViewMsg{})
	model.Update(common.CommandCompletedMsg{Err: errors.New("split failed")})

	assert.Equal(t, "normal", model.revisions.CurrentOperation().Name(), "closing details should return to revisions")
	assert.True(t, model.flash.Any(), "command failure should surface as a flash message")
	assert.Empty(t, ctx.Selection().Checked, "selected files should be cleared when leaving details")

	cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	assert.Nil(t, cmd, "esc should dismiss the flash instead of being consumed by stale checked items")
	assert.False(t, model.flash.Any(), "esc should dismiss the split error flash")
}

func Test_Update_SetBookmarkTypingDoesNotTogglePreview(t *testing.T) {
	origBindings := config.Current.Bindings
	defer func() {
		config.Current.Bindings = origBindings
	}()
	config.Current.Bindings = []config.BindingConfig{
		{Action: "ui.preview.toggle", Scope: "ui", Key: config.StringList{"p"}},
	}

	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.BookmarkListMovable("abc123")).SetOutput([]byte(""))
	defer commandRunner.Verify()

	_, model := newModelWithRevision(t, commandRunner)

	test.SimulateModel(model, func() tea.Msg { return intents.OpenSetBookmark{} })
	showPreview(t, model, "preview")
	require.False(t, model.revisions.InNormalMode(), "set bookmark operation should be active")
	require.True(t, model.revisions.IsEditing(), "set bookmark should be editing")

	test.SimulateModel(model, test.Type("p"))
	assert.True(t, model.splitContainer.ContentVisible(), "typing in set_bookmark should not toggle preview")
}

// withShortColorSchemePoll temporarily shortens the polling interval so
// tests don't have to wait the full default duration for tea.Tick to fire.
func withShortColorSchemePoll(t *testing.T) {
	t.Helper()
	orig := colorSchemePollInterval
	colorSchemePollInterval = time.Millisecond
	t.Cleanup(func() { colorSchemePollInterval = orig })
}

// drainCmds expands a Cmd tree, invoking each leaf Cmd and feeding the
// resulting tea.BatchMsg back through the queue. visit is called once for
// every non-batch leaf Cmd (with the Cmd itself and the message it produced,
// which may be nil). Stop draining by returning false.
func drainCmds(root tea.Cmd, visit func(c tea.Cmd, msg tea.Msg) bool) {
	queue := []tea.Cmd{root}
	for len(queue) > 0 {
		var c tea.Cmd
		c, queue = queue[0], queue[1:]
		if c == nil {
			continue
		}
		msg := c()
		if batch, ok := msg.(tea.BatchMsg); ok {
			queue = append(queue, batch...)
			continue
		}
		if !visit(c, msg) {
			return
		}
	}
}

func inspectTerminalRefresh(cmd tea.Cmd) (themeChanged, paletteRequested, backgroundRequested bool) {
	wantBackgroundRequest := reflect.ValueOf(tea.RequestBackgroundColor).Pointer()
	drainCmds(cmd, func(cmd tea.Cmd, msg tea.Msg) bool {
		if reflect.ValueOf(cmd).Pointer() == wantBackgroundRequest {
			backgroundRequested = true
		}
		if _, ok := msg.(common.ThemeChangedMsg); ok {
			themeChanged = true
		}
		if raw, ok := msg.(tea.RawMsg); ok {
			if rawMsg, ok := raw.Msg.(string); ok && strings.HasPrefix(rawMsg, "\x1b]4;") {
				paletteRequested = true
			}
		}
		return true
	})
	return themeChanged, paletteRequested, backgroundRequested
}

// isolateTerminalAppearance gives the test a fresh DefaultPalette and restores the original afterwards.
func isolateTerminalAppearance(t *testing.T) {
	t.Helper()
	original := theme.DefaultPalette
	theme.DefaultPalette = theme.NewPalette()
	t.Cleanup(func() { theme.DefaultPalette = original })
}

func enableBackgroundBlend(t *testing.T, value float64) {
	isolateTerminalAppearance(t)
	original := config.Current.UI.BackgroundBlend
	t.Cleanup(func() { config.Current.UI.BackgroundBlend = original })
	config.Current.UI.BackgroundBlend = config.BackgroundBlendConfig{Value: &value}
}

func Test_Init_EnablesMode2031AndStartsPolling(t *testing.T) {
	withShortColorSchemePoll(t)

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	w := New(ctx)

	cmd := w.Init()
	require.NotNil(t, cmd)

	var foundEnable2031, foundProbe2031, foundBackgroundRequest, foundPollTick bool
	wantBackgroundRequest := reflect.ValueOf(tea.RequestBackgroundColor).Pointer()

	drainCmds(cmd, func(c tea.Cmd, msg tea.Msg) bool {
		if reflect.ValueOf(c).Pointer() == wantBackgroundRequest {
			foundBackgroundRequest = true
			return true
		}
		switch v := msg.(type) {
		case tea.RawMsg:
			switch v.Msg {
			case ansi.SetModeLightDark:
				foundEnable2031 = true
			case ansi.RequestModeLightDark:
				foundProbe2031 = true
			}
		case colorSchemePollTickMsg:
			foundPollTick = true
		}
		return true
	})

	assert.True(t, foundEnable2031)
	assert.True(t, foundProbe2031)
	assert.True(t, foundBackgroundRequest)
	assert.True(t, foundPollTick)
}

func Test_BackgroundColorMsg_ReloadsThemeWhenColorChangesWithinCurrentScheme(t *testing.T) {
	enableBackgroundBlend(t, 0.4)
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	isolateTerminalAppearance(t)
	theme.DefaultPalette.SetDark(true)
	theme.DefaultPalette.SetBackgroundBlend(0.4)
	model := NewUI(ctx)
	msg := tea.BackgroundColorMsg{Color: color.RGBA{R: 0x20, G: 0x20, B: 0x20, A: 0xff}}

	cmd := model.Update(msg)
	require.NotNil(t, cmd)
	themeChanged, paletteRequested, _ := inspectTerminalRefresh(cmd)
	assert.True(t, themeChanged)
	assert.False(t, paletteRequested, "the initial palette query is already in flight")
	assert.Equal(t, "#202020", theme.DefaultPalette.TerminalBackground())

	assert.Nil(t, model.Update(msg), "an unchanged terminal background should not reload the theme")

	msg = tea.BackgroundColorMsg{Color: color.RGBA{R: 0x30, G: 0x30, B: 0x30, A: 0xff}}
	themeChanged, paletteRequested, _ = inspectTerminalRefresh(model.Update(msg))
	assert.True(t, themeChanged)
	assert.True(t, paletteRequested)
}

func Test_BackgroundColorMsg_WithNoColorIsIgnored(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	assert.NotPanics(t, func() {
		assert.Nil(t, model.Update(tea.BackgroundColorMsg{}))
	})
}

func Test_ColorSchemeEvent_ReloadsThemeAndTerminalPalette(t *testing.T) {
	enableBackgroundBlend(t, 0.4)
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	themeChanged, paletteRequested, backgroundRequested := inspectTerminalRefresh(model.Update(uv.DarkColorSchemeEvent{}))
	assert.True(t, themeChanged)
	assert.True(t, paletteRequested)
	assert.True(t, backgroundRequested)
}

func Test_Init_SkipsTerminalPaletteQueryWhenBackgroundBlendDisabled(t *testing.T) {
	withShortColorSchemePoll(t)

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	w := New(ctx)

	cmd := w.Init()
	require.NotNil(t, cmd)

	_, foundPaletteRequest, _ := inspectTerminalRefresh(cmd)
	assert.False(t, foundPaletteRequest)
}

func Test_PollTick_RequestsBackgroundColorAndRearms(t *testing.T) {
	withShortColorSchemePoll(t)

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	cmd := model.Update(colorSchemePollTickMsg{})
	require.NotNil(t, cmd)

	wantRequestPC := reflect.ValueOf(tea.RequestBackgroundColor).Pointer()

	var foundRequest, foundRearm bool
	drainCmds(cmd, func(c tea.Cmd, msg tea.Msg) bool {
		if reflect.ValueOf(c).Pointer() == wantRequestPC {
			foundRequest = true
			return true
		}
		if _, ok := msg.(colorSchemePollTickMsg); ok {
			foundRearm = true
		}
		return true
	})
	assert.True(t, foundRequest)
	assert.True(t, foundRearm)
}

func Test_PollTick_StopsWhenMode2031Supported(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.Update(tea.ModeReportMsg{Mode: ansi.ModeLightDark, Value: ansi.ModeSet})
	assert.True(t, model.mode2031Supported)

	cmd := model.Update(colorSchemePollTickMsg{})
	assert.Nil(t, cmd)
}

func Test_PollTick_ContinuesWhenMode2031NotRecognized(t *testing.T) {
	withShortColorSchemePoll(t)

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	model.Update(tea.ModeReportMsg{Mode: ansi.ModeLightDark, Value: ansi.ModeNotRecognized})
	assert.False(t, model.mode2031Supported)

	cmd := model.Update(colorSchemePollTickMsg{})
	assert.NotNil(t, cmd, "polling should continue when mode 2031 is not recognized")
}

// pollCmds reports whether cmd asks for the background colour and whether
// it schedules another poll tick.
func pollCmds(cmd tea.Cmd) (request, tick bool) {
	wantRequestPC := reflect.ValueOf(tea.RequestBackgroundColor).Pointer()
	drainCmds(cmd, func(c tea.Cmd, msg tea.Msg) bool {
		if reflect.ValueOf(c).Pointer() == wantRequestPC {
			request = true
			return true
		}
		if _, ok := msg.(colorSchemePollTickMsg); ok {
			tick = true
		}
		return true
	})
	return request, tick
}

func Test_PollTick_StopsWhileBlurredAndRestartsOnFocus(t *testing.T) {
	withShortColorSchemePoll(t)
	model := NewUI(test.NewTestContext(test.NewTestCommandRunner(t)))

	model.Update(tea.BlurMsg{})
	assert.Nil(t, model.Update(colorSchemePollTickMsg{}), "a blurred window should not poll")

	request, tick := pollCmds(model.Update(tea.FocusMsg{}))
	assert.True(t, request, "focus should ask for the background colour at once")
	assert.True(t, tick, "focus should restart the poll")
}

func Test_FocusMsg_DoesNotStartASecondPoll(t *testing.T) {
	withShortColorSchemePoll(t)
	model := NewUI(test.NewTestContext(test.NewTestCommandRunner(t)))

	request, tick := pollCmds(model.Update(tea.FocusMsg{}))
	assert.False(t, request)
	assert.False(t, tick, "the poll is still running")

	model.Update(tea.BlurMsg{})
	request, tick = pollCmds(model.Update(tea.FocusMsg{}))
	assert.False(t, request)
	assert.False(t, tick, "focus came back before the poll stopped")

	request, tick = pollCmds(model.Update(colorSchemePollTickMsg{}))
	assert.True(t, request)
	assert.True(t, tick)
}

func Test_ResumeMsg_ReEnablesMode2031AndQueriesBackground(t *testing.T) {
	withShortColorSchemePoll(t)

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	cmd := model.Update(tea.ResumeMsg{})
	require.NotNil(t, cmd)

	wantRequestPC := reflect.ValueOf(tea.RequestBackgroundColor).Pointer()

	var foundEnable2031, foundProbe2031, foundBgRequest, foundPollTick bool
	drainCmds(cmd, func(c tea.Cmd, msg tea.Msg) bool {
		if reflect.ValueOf(c).Pointer() == wantRequestPC {
			foundBgRequest = true
			return true
		}
		switch v := msg.(type) {
		case tea.RawMsg:
			switch v.Msg {
			case ansi.SetModeLightDark:
				foundEnable2031 = true
			case ansi.RequestModeLightDark:
				foundProbe2031 = true
			}
		case colorSchemePollTickMsg:
			foundPollTick = true
		}
		return true
	})

	assert.True(t, foundEnable2031, "resume should re-enable mode 2031")
	assert.True(t, foundBgRequest, "resume should re-query background color")
	assert.False(t, foundProbe2031, "resume should not re-probe mode 2031 support; the initial probe result still applies")
	assert.False(t, foundPollTick, "resume should not restart polling; the existing poll loop survives suspension")
}

func Test_ResumeMsg_SkipsTerminalPaletteQueryWhenBackgroundBlendDisabled(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	model := NewUI(ctx)

	cmd := model.Update(tea.ResumeMsg{})
	require.NotNil(t, cmd)

	_, foundPaletteRequest, _ := inspectTerminalRefresh(cmd)
	assert.False(t, foundPaletteRequest)
}

func TestUpdate_FailedExecReopensPromptWithLine(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	ctx.Histories = config.NewHistories()
	model := NewUI(ctx)
	model.width = 40
	model.height = 5

	model.Update(common.ExecProcessCompletedMsg{Msg: common.ExecMsg{Line: "status", Mode: common.ExecJJ}})
	assert.Nil(t, model.dialog(), "successful exec should not reopen the prompt")

	model.Update(common.ExecProcessCompletedMsg{
		Err: errors.New("exit status 1"),
		Msg: common.ExecMsg{Line: "bogus-subcommand", Mode: common.ExecShell},
	})
	_, ok := model.dialog().(*exec_prompt.Model)
	require.True(t, ok, "failed exec should reopen the exec prompt")
	assert.True(t, hasScope(model, string(actions.ScopeStatusInput)))
	view := ansi.Strip(model.View())
	assert.Contains(t, view, "exec sh")
	assert.Contains(t, view, "$ bogus-subcommand")
}

// quits reports whether cmd ends in tea.Quit, looking inside sequences.
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); ok {
		return true
	}
	if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice {
		for i := range v.Len() {
			if inner, ok := v.Index(i).Interface().(tea.Cmd); ok && quits(inner) {
				return true
			}
		}
	}
	return false
}

func Test_Update_QuitFromAFocusedFile(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.Snapshot())
	commandRunner.Expect(jj.Status("abc123")).SetOutput([]byte("<<file status_char::M>><<file:: >><<file display_diff_path::file.txt>>\n"))
	defer commandRunner.Verify()
	_, model := newModelWithRevision(t, commandRunner)
	test.SimulateModel(model, func() tea.Msg { return intents.OpenDetails{} })
	test.SimulateModel(model, func() tea.Msg { return intents.DetailsNavigate{Delta: 1} })
	require.False(t, model.revisions.InNormalMode(), "a file is focused")

	assert.True(t, quits(model.Update(tea.KeyPressMsg{Text: "q", Code: 'q'})))
}

func Test_Update_QuitFromEvolog(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.Evolog("abc123"))
	defer commandRunner.Verify()
	_, model := newModelWithRevision(t, commandRunner)
	test.SimulateModel(model, model.Update(tea.KeyPressMsg{Text: "v", Code: 'v'}))
	require.Equal(t, "evolog", model.revisions.CurrentOperation().Name())

	assert.True(t, quits(model.Update(tea.KeyPressMsg{Text: "q", Code: 'q'})))
}

func TestFileView_JumpToChangeSelectsItInTheLog(t *testing.T) {

	runner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(runner)
	const log = "<<log commit node mutable::○>>  <<log commit mutable change_id shortest prefix::abc>><<log commit mutable:: >><<log commit mutable commit_id shortest prefix::def>><<log commit mutable::>>\n" +
		"<<log commit node mutable::○>>  <<log commit mutable change_id shortest prefix::xyz>><<log commit mutable:: >><<log commit mutable commit_id shortest prefix::fed>><<log commit mutable::>>\n"
	runner.Expect(jj.Log(ctx.CurrentRevset, config.Current.Revisions.Limit, ctx.JJConfig.Templates.Log)).SetOutput([]byte(log))
	runner.Expect(jj.BookmarkListAll())
	runner.Expect(jj.TagListAll())
	runner.Expect(jj.GitRemoteList())
	model := NewUI(ctx)
	test.SimulateModel(model, model.revisions.Update(common.RefreshMsg{SelectedRevision: "abc"}))
	require.Equal(t, "def", model.revisions.SelectedRevision().CommitId)

	// a.go's only line comes from xyz, which annotate prints padded to 8 characters
	runner.Expect(jj.FilesInRevision(model.revisions.SelectedRevision())).SetOutput([]byte("a.go\n"))
	runner.Expect(jj.FileAnnotate("def", jj.NewFileName("a.go"))).SetOutput([]byte(
		"<<commit change_id shortest prefix::xyz>><<commit change_id shortest rest::wvuts>> <<line_number::1>>: <<content::package a>>\n"))
	test.SimulateModel(model, func() tea.Msg { return intents.FileViewOpen{} })
	test.SimulateModel(model, test.Type("a.go"))
	test.SimulateModel(model, func() tea.Msg { return intents.FileViewPathAccept{} })
	require.IsType(t, &file_view.Model{}, model.screen())

	runner.Expect(jj.GetIdsFromRevset("(" + ctx.CurrentRevset + ") & xyzwvuts")).SetOutput([]byte("xyz\n"))
	test.SimulateModel(model, func() tea.Msg { return intents.FileViewJumpToChange{} })

	assert.Nil(t, model.screen())
	assert.Equal(t, "fed", model.revisions.SelectedRevision().CommitId)
}

func Test_DispatchScopes_HiddenPreviewKeepsToggleAndPassesScrollKeys(t *testing.T) {
	origBindings := config.Current.Bindings
	t.Cleanup(func() { config.Current.Bindings = origBindings })
	config.Current.Bindings = []config.BindingConfig{
		{Action: "ui.preview.toggle", Scope: "ui.preview", Key: config.StringList{"p"}},
		{Action: "ui.preview.scroll_down", Scope: "ui.preview", Key: config.StringList{"ctrl+n"}},
		{Action: "ui.quit", Scope: "ui", Key: config.StringList{"ctrl+n"}},
	}
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := NewUI(ctx)
	require.False(t, model.splitContainer.ContentVisible())

	result := model.resolver.ResolveKey(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl}, model.dispatchScopes())
	assert.Equal(t, "ui", result.Scope, "a hidden preview must not take its scroll keys")

	model.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
	assert.True(t, model.splitContainer.ContentVisible(), "p shows a hidden preview")

	result = model.resolver.ResolveKey(tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl}, model.dispatchScopes())
	assert.Equal(t, "ui.preview", result.Scope)
	assert.Equal(t, intents.PreviewScroll{Kind: intents.PreviewScrollDown}, result.Intent)
}

// deliverLikeBubbleTea runs cmd the way the Bubble Tea runtime does: a sequence
// finishes each step, including every command of a batch, before the next one
// starts, and each result is delivered to Update before the sequence goes on.
// Commands returned by Update run after the current one has been delivered.
func deliverLikeBubbleTea(model *Model, cmd tea.Cmd, onDeliver func(tea.Msg)) {
	var pending []tea.Cmd
	var run func(tea.Cmd)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		msg := c()
		if msg == nil {
			return
		}
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, b := range batch {
				run(b)
			}
			return
		}
		if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
			for i := range v.Len() {
				run(v.Index(i).Interface().(tea.Cmd))
			}
			return
		}
		onDeliver(msg)
		if next := model.Update(msg); next != nil {
			pending = append(pending, next)
		}
	}
	run(cmd)
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]
		run(next)
	}
}

func Test_Update_DispatchedOpenSquashHasMovedToParentWhenActionCompletes(t *testing.T) {
	const twoRows = "<<log commit node mutable::○>>  <<log commit mutable change_id shortest prefix::abc123>><<log commit mutable:: >><<log commit mutable author email::author>><<log commit mutable:: >><<log commit mutable commit_id shortest prefix::def456>><<log commit mutable::>>\n" +
		"<<log commit node mutable::○>>  <<log commit mutable change_id shortest prefix::bcd234>><<log commit mutable:: >><<log commit mutable author email::author>><<log commit mutable:: >><<log commit mutable commit_id shortest prefix::efa567>><<log commit mutable::>>\n"

	commandRunner := test.NewTestCommandRunner(t)
	ctx := test.NewTestContext(commandRunner)
	commandRunner.Expect(jj.Log(ctx.CurrentRevset, config.Current.Revisions.Limit, ctx.JJConfig.Templates.Log)).SetOutput([]byte(twoRows))
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagListAll())
	commandRunner.Expect(jj.GitRemoteList())
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(&jj.Commit{ChangeId: "abc123", CommitId: "def456"}))).SetOutput([]byte("bcd234"))
	defer commandRunner.Verify()

	model := NewUI(ctx)
	test.SimulateModel(model, model.revisions.Update(common.RefreshMsg{SelectedRevision: "abc123"}))
	require.Equal(t, "abc123", model.revisions.SelectedRevision().GetChangeId())

	cmd := model.Update(common.DispatchActionMsg{
		Action:       "revisions.open_squash",
		BuiltIn:      true,
		CompletionID: "squash-1",
	})
	require.NotNil(t, cmd)

	selectedAtCompletion := ""
	deliverLikeBubbleTea(model, cmd, func(msg tea.Msg) {
		if done, ok := msg.(common.ActionCompletedMsg); ok && done.ID == "squash-1" {
			selectedAtCompletion = model.revisions.SelectedRevision().GetChangeId()
		}
	})
	assert.Equal(t, "bcd234", selectedAtCompletion, "the parent must be selected before the action completes")
}
