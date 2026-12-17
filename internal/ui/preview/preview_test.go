package preview

import (
	stdcontext "context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"

	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type selectionStateProvider struct{ snapshot common.SelectionSnapshot }

func (p selectionStateProvider) Selection() common.SelectionSnapshot { return p.snapshot }
func (p selectionStateProvider) QueryState(string) (any, bool)       { return nil, false }

func TestModel_Init(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := New(ctx)

	test.SimulateModel(model, model.Init())
}

func TestModel_View(t *testing.T) {
	tests := []struct {
		name     string
		scrollBy layout.Position
		atBottom bool
		width    int
		height   int
		content  string
		expected string
	}{
		{
			name:     "clips",
			scrollBy: layout.Position{},
			width:    5,
			height:   2,
			content: test.Stripped(`
			+++++..
			+abcde.
			+++++..
			`),
			expected: test.Stripped(`
			+++++
			+abcd
			`),
		},
		{
			name:     "clips when at bottom",
			scrollBy: layout.Position{},
			atBottom: true,
			width:    5,
			height:   3,
			content: test.Stripped(`
			+++++..
			+abcde.
			+++++..
			`),
			expected: test.Stripped(`
			+++++
			+abcd
			+++++
			`),
		},
		{
			name:     "Scroll by down and right",
			scrollBy: layout.Position{X: 1, Y: 1},
			width:    5,
			height:   2,
			content: test.Stripped(`
			.......
			.abcde.
			.......
			`),
			expected: test.Stripped(`
			abcde
			.....
			`),
		},
		{
			name:     "Scroll down when at bottom",
			scrollBy: layout.Position{X: 0, Y: 1},
			atBottom: true,
			width:    5,
			height:   3,
			content: test.Stripped(`
			.......
			.abcde.
			.......
			`),
			expected: test.Stripped(`
			.abcd
			.....
			`),
		},
		{
			name:     "Scroll 2 right when at bottom",
			scrollBy: layout.Position{X: 2, Y: 0},
			atBottom: true,
			width:    5,
			height:   3,
			content: test.Stripped(`
			.......
			.abcde.
			.......
			`),
			expected: test.Stripped(`
			.....
			bcde.
			.....
			`),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := test.NewTestContext(test.NewTestCommandRunner(t))

			model := New(ctx)

			model.SetContent(tc.content)
			if tc.scrollBy.X > 0 {
				model.ScrollHorizontal(tc.scrollBy.X)
			}
			if tc.scrollBy.Y > 0 {
				model.Scroll(tc.scrollBy.Y)
			}
			v := test.Stripped(test.RenderImmediate(model, tc.width, tc.height))

			assert.Equal(t, tc.expected, v)
		})
	}
}

func TestUpdate_PreviewShowResetsScroll(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)

	model.SetContent("first line\nsecond line\nthird line")
	model.Scroll(2)
	model.ScrollHorizontal(2)

	cmd := model.Update(intents.PreviewShow{Content: "updated"})
	require.Nil(t, cmd)

	assert.Equal(t, 0, model.view.YOffset())
	assert.Equal(t, 0, model.view.XOffset())
	assert.Equal(t, "updated", model.content)
}

func TestUpdate_PreviewShowDoesNotBreakSelectionRefresh(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	ctx.CurrentRevset = "all()"
	model := New(ctx)
	model.ViewRect(render.NewDisplayContext(), layout.NewBox(layout.Rect(0, 0, 80, 3)))

	selected := common.SelectedRevision{ChangeId: "change", CommitId: "commit"}
	ctx.SetStateProvider(selectionStateProvider{snapshot: common.SelectionSnapshot{Highlighted: selected}})
	args := []string{"show", "--color", "always", "-r", "change"}
	show := commandRunner.Expect(args).SetOutput([]byte("line 1\nline 2\nline 3\nline 4\nline 5"))

	model.Update(intents.PreviewShow{Content: "manual"})
	cmd := model.Update(common.RefreshMsg{})
	require.NotNil(t, cmd)

	test.SimulateModel(model, cmd)

	assert.Equal(t, "line 1\nline 2\nline 3\nline 4\nline 5", model.content)

	model.Scroll(2)
	assert.Equal(t, 2, model.view.YOffset())

	show.SetOutput([]byte("line 1\nline 2\nline 3\nline 4\nline 5 changed"))
	cmd = model.Update(common.RefreshMsg{})
	require.NotNil(t, cmd)

	test.SimulateModel(model, cmd)

	assert.Equal(t, "line 1\nline 2\nline 3\nline 4\nline 5 changed", model.content, "a refresh re-runs the command for the same item")
	assert.Equal(t, 2, model.view.YOffset(), "a refresh of the same item keeps the scroll position")
}

func TestUpdate_SelectionChangedSkipsSameItem(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	list := commandRunner.Expect([]string{"bookmark", "list", "--color", "always", "--remote", "origin"}).SetOutput([]byte("docs"))

	item := common.SelectedRevision{ChangeId: "change", CommitId: "commit", ObjectKind: "remote", ObjectValue: "origin"}
	model := refreshWith(t, commandRunner, item)
	list.SetOutput([]byte("docs changed"))

	cmd := model.Update(common.SelectionChangedMsg{})
	test.SimulateModel(model, cmd)

	assert.Equal(t, "docs", model.content)
}

func TestUpdate_ShowingAgainRunsTheCommandForTheSameItem(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	show := commandRunner.Expect([]string{"show", "--color", "always", "-r", "change"}).SetOutput([]byte("before"))

	model := refreshWith(t, commandRunner, common.SelectedRevision{ChangeId: "change", CommitId: "commit"})
	model.OnHide()
	show.SetOutput([]byte("after"))
	model.OnShow()

	test.SimulateModel(model, model.Update(common.SelectionChangedMsg{}))

	assert.Equal(t, "after", model.content, "a hidden preview misses refreshes")
}

func TestSetContent_ExpandsTabsUsingTabStops(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)

	model.SetContent("+\tfoo")

	rendered := test.Stripped(test.RenderImmediate(model, 12, 1))
	assert.Equal(t, "+   foo", rendered)
}

func TestSetContent_ResetsTabStopsAfterNewlines(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)

	model.SetContent("a\tb\nab\tc")

	rendered := test.Stripped(test.RenderImmediate(model, 12, 2))
	assert.Equal(t, "a   b\nab  c", rendered)
}

func refreshWith(t *testing.T, commandRunner *test.CommandRunner, item common.SelectedItem) *Model {
	t.Helper()
	ctx := test.NewTestContext(commandRunner)
	model := New(ctx)
	model.ViewRect(render.NewDisplayContext(), layout.NewBox(layout.Rect(0, 0, 80, 5)))
	ctx.SetStateProvider(selectionStateProvider{snapshot: common.SelectionSnapshot{Highlighted: item}})
	cmd := model.Update(common.RefreshMsg{})
	require.NotNil(t, cmd)
	test.SimulateModel(model, cmd)
	return model
}

func TestRefresh_BookmarkObjectRunsBookmarkCommand(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	commandRunner.Expect([]string{"log", "--color", "always", "-r", "fork_point(trunk() | main@origin)::main@origin"}).
		SetOutput([]byte("bookmark log"))

	model := refreshWith(t, commandRunner, common.SelectedRevision{
		ChangeId: "change", CommitId: "commit", ObjectKind: "bookmark", ObjectValue: "main@origin",
	})

	assert.Equal(t, "bookmark log", model.content)
	assert.Equal(t, "jj log --color always -r fork_point(trunk() | main@origin)::main@origin", model.commandLine)
}

func TestRefresh_KindWithoutConfigFallsBackToNode(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	commandRunner.Expect([]string{"show", "--color", "always", "-r", "change"}).SetOutput([]byte("node show"))

	model := refreshWith(t, commandRunner, common.SelectedRevision{
		ChangeId: "change", CommitId: "commit", ObjectKind: "author", ObjectValue: "someone",
	})

	assert.Equal(t, "node show", model.content)
}

func TestRefresh_CommandErrorIsShown(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	commandRunner.Expect([]string{"show", "--color", "always", "-r", "change"}).SetError(errors.New("Error: boom\n"))

	model := refreshWith(t, commandRunner, common.SelectedRevision{ChangeId: "change", CommitId: "commit"})

	assert.Equal(t, "Error: boom", model.content)
}

func TestView_CommandLineIsPinnedAboveContent(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.SetContent("one\ntwo\nthree")
	model.commandLine = "jj show -r abcdef"
	model.Scroll(1)

	rendered := test.Stripped(test.RenderImmediate(model, 10, 3))
	assert.Equal(t, "jj show -r\ntwo\nthree", rendered)

	test.RenderImmediate(model, 10, 1)
	test.RenderImmediate(model, 10, 0)
}

func TestUpdate_PreviewShowClearsCommandLine(t *testing.T) {
	model := New(test.NewTestContext(test.NewTestCommandRunner(t)))
	model.commandLine = "jj show"

	model.Update(intents.PreviewShow{Content: "manual"})

	assert.Empty(t, model.commandLine)
}

func TestView_ReusesTheFrameUntilContentScrollOrSizeChanges(t *testing.T) {
	model := New(test.NewTestContext(test.NewTestCommandRunner(t)))
	model.SetContent("one\ntwo\nthree\nfour")

	assert.Equal(t, "one\ntwo", test.Stripped(test.RenderImmediate(model, 10, 2)))
	first := model.frame.buf.RenderBuffer
	assert.Equal(t, "one\ntwo", test.Stripped(test.RenderImmediate(model, 10, 2)))
	assert.Same(t, first, model.frame.buf.RenderBuffer, "an unchanged preview should reuse its frame")

	model.Scroll(1)
	assert.Equal(t, "two\nthree", test.Stripped(test.RenderImmediate(model, 10, 2)))

	model.SetContent("five\nsix")
	assert.Equal(t, "five\nsix", test.Stripped(test.RenderImmediate(model, 10, 2)))

	assert.Equal(t, "five", test.Stripped(test.RenderImmediate(model, 10, 1)))
	assert.Equal(t, "fi\nsi", test.Stripped(test.RenderImmediate(model, 2, 2)))
}

func TestView_DrawsTheSameCellsAsTheViewportString(t *testing.T) {
	model := New(test.NewTestContext(test.NewTestCommandRunner(t)))
	model.SetContent("\x1b[31mred\x1b[0m plain\n\x1b[1;44mbold on blue\x1b[0m\nlast")
	model.Scroll(1)

	box := layout.NewBox(layout.Rect(0, 0, 12, 2))
	test.RenderImmediate(model, 12, 2)
	got := test.RenderImmediate(model, 12, 2) // drawn from the reused frame

	want := render.NewDisplayContext()
	want.AddFill(box.R, ' ', theme.DefaultPalette.Get("preview", "", "", false), common.ZPreview)
	want.AddDraw(box.R, model.view.View(), common.ZPreview, render.PreserveBackground())
	assert.Equal(t, test.RenderDisplay(want, 12, 2), got)
}

// blockingRunner holds each preview command until its context is cancelled.
type blockingRunner struct {
	*test.CommandRunner
	started chan stdcontext.Context
}

func (r blockingRunner) RunCommandImmediateWithContext(ctx stdcontext.Context, _ []string, _ []string) ([]byte, error) {
	r.started <- ctx
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRefresh_NewItemCancelsThePreviousCommand(t *testing.T) {
	runner := blockingRunner{CommandRunner: test.NewTestCommandRunner(t), started: make(chan stdcontext.Context, 1)}
	ctx := test.NewTestContext(runner)
	model := New(ctx)
	model.ViewRect(render.NewDisplayContext(), layout.NewBox(layout.Rect(0, 0, 80, 5)))

	due := model.refreshPreviewForItem(common.SelectedRevision{ChangeId: "a", CommitId: "a"}, true)()
	first := model.Update(due)
	result := make(chan tea.Msg, 1)
	go func() { result <- first() }()
	running := <-runner.started

	model.refreshPreviewForItem(common.SelectedRevision{ChangeId: "b", CommitId: "b"}, true)
	select {
	case <-running.Done():
	case <-time.After(time.Second):
		t.Fatal("the previous preview command kept running")
	}
	assert.Nil(t, <-result, "a cancelled command sends no content")
}

func TestRefresh_ReadsTheWidthOnceTheDebounceHasPassed(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	commandRunner.Expect([]string{"log", "--color", "always", "-r", "change", "--no-graph", "-T", "fill(42, description)"}).SetOutput([]byte("wrapped"))
	ctx := test.NewTestContext(commandRunner)
	model := New(ctx)
	item := common.SelectedRevision{ChangeId: "change", CommitId: "commit", ObjectKind: "description"}

	due := model.refreshPreviewForItem(item, true)()
	model.ViewRect(render.NewDisplayContext(), layout.NewBox(layout.Rect(0, 0, 42, 5)))
	test.SimulateModel(model, model.Update(due))

	assert.Equal(t, "wrapped", model.content)
}
