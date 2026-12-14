package revisions

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type messageSink struct{}

func (messageSink) Update(tea.Msg) tea.Cmd { return nil }

// drainMessages runs cmd, sequences and batches included, and returns the
// messages it produces in order.
func drainMessages(cmd tea.Cmd) []tea.Msg {
	var msgs []tea.Msg
	test.SimulateModel(messageSink{}, cmd, func(msg tea.Msg) { msgs = append(msgs, msg) })
	return msgs
}

func flashTexts(msgs []tea.Msg) []string {
	var texts []string
	for _, msg := range msgs {
		if m, ok := msg.(intents.AddMessage); ok {
			texts = append(texts, m.Text)
		}
	}
	return texts
}

func endsWithRefresh(t *testing.T, msgs []tea.Msg) {
	t.Helper()
	require.NotEmpty(t, msgs)
	assert.IsType(t, intents.Refresh{}, msgs[len(msgs)-1])
}

func modelOnBookmark(t *testing.T, commandRunner *test.CommandRunner, index int, remotes []jj.BookmarkRemote) *Model {
	t.Helper()
	model := New(test.NewTestContext(commandRunner))
	model.updateGraphRows(textObjectRows(t), "", true)
	model.focusedObjectKind, model.focusedObjectIndex = textObjectBookmark, index
	if remotes != nil {
		model.trackingState = &refTrackingState{bookmarks: []jj.Bookmark{{Name: "second", Remotes: remotes}}}
	}
	return model
}

var secondPattern = jj.ExactStringPattern("second")

func TestModel_PushBookmark(t *testing.T) {
	for _, tc := range []struct {
		name    string
		index   int
		remotes []jj.BookmarkRemote
		command jj.CommandArgs
	}{
		{name: "local bookmark goes to the remote it tracks", index: 0, remotes: []jj.BookmarkRemote{{Remote: "origin", Tracked: true}}, command: jj.GitPush("--bookmark", secondPattern, "--remote", "origin")},
		{name: "local bookmark without one tracked remote goes to the default", index: 0, remotes: []jj.BookmarkRemote{}, command: jj.GitPush("--bookmark", secondPattern)},
		{name: "remote bookmark goes to its remote", index: 1, remotes: []jj.BookmarkRemote{}, command: jj.GitPush("--bookmark", secondPattern, "--remote", "origin")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			commandRunner := test.NewTestCommandRunner(t)
			commandRunner.Expect(tc.command)
			defer commandRunner.Verify()

			model := modelOnBookmark(t, commandRunner, tc.index, tc.remotes)
			endsWithRefresh(t, drainMessages(model.Update(intents.FocusedBookmarkPush{})))
		})
	}
}

func TestModel_PushBookmarkWaitsForTheTrackingState(t *testing.T) {
	model := modelOnBookmark(t, test.NewTestCommandRunner(t), 0, nil)
	msgs := drainMessages(model.Update(intents.FocusedBookmarkPush{}))
	assert.Equal(t, []string{"Bookmark tracking state is still loading"}, flashTexts(msgs))
}

func TestModel_FetchBookmarkFromItsRemote(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GitFetch("--branch", secondPattern, "--remote", "origin"))
	defer commandRunner.Verify()

	model := modelOnBookmark(t, commandRunner, 1, nil)
	endsWithRefresh(t, drainMessages(model.Update(intents.FocusedBookmarkFetch{})))
}

func TestModel_DeleteBookmark(t *testing.T) {
	for _, tc := range []struct {
		name     string
		remotes  []jj.BookmarkRemote
		commands []jj.CommandArgs
	}{
		{name: "tracked remote bookmark", remotes: []jj.BookmarkRemote{{Remote: "origin", Tracked: true}}, commands: []jj.CommandArgs{{"bookmark", "delete", secondPattern}}},
		{name: "untracked remote bookmark is tracked first", remotes: []jj.BookmarkRemote{{Remote: "origin"}}, commands: []jj.CommandArgs{jj.BookmarkTrack("second", "origin"), {"bookmark", "delete", secondPattern}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			commandRunner := test.NewTestCommandRunner(t)
			for _, command := range tc.commands {
				commandRunner.Expect(command)
			}
			defer commandRunner.Verify()

			model := modelOnBookmark(t, commandRunner, 1, tc.remotes)
			endsWithRefresh(t, drainMessages(model.Update(intents.FocusedBookmarkDelete{})))
		})
	}
}

func TestModel_ForgetTrackedBookmarkIncludesRemotes(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.CommandArgs{"bookmark", "forget", "--include-remotes", secondPattern})
	defer commandRunner.Verify()

	model := modelOnBookmark(t, commandRunner, 0, []jj.BookmarkRemote{{Remote: "origin", Tracked: true}})
	endsWithRefresh(t, drainMessages(model.Update(intents.FocusedBookmarkForget{})))
}

func TestModel_AdvanceOnlyLocalBookmarks(t *testing.T) {
	model := modelOnBookmark(t, test.NewTestCommandRunner(t), 1, nil)
	msgs := drainMessages(model.Update(intents.FocusedBookmarkAdvance{}))
	assert.Equal(t, []string{"Only local bookmarks can be advanced"}, flashTexts(msgs))
}

func TestModel_AdvanceShowsTheError(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.CommandArgs{"bookmark", "advance", secondPattern}).SetError(assert.AnError)
	defer commandRunner.Verify()

	model := modelOnBookmark(t, commandRunner, 0, nil)
	msgs := drainMessages(model.Update(intents.FocusedBookmarkAdvance{}))
	assert.Equal(t, []string{assert.AnError.Error()}, flashTexts(msgs))
	endsWithRefresh(t, msgs)
}

func TestModel_PushChangesOfCheckedRevisions(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GitPush("--change", "a", "--change", "b"))
	defer commandRunner.Verify()

	model := New(test.NewTestContext(commandRunner))
	model.updateGraphRows(jumpRows(t, jumpLogRow("a", "")+jumpLogRow("b", "")+jumpLogRow("c", "")), "", true)
	model.Update(intents.RevisionsToggleSelect{})
	model.cursor = 1
	model.Update(intents.RevisionsToggleSelect{})
	model.cursor = 2
	model.focusedObjectKind = textObjectChangeId

	endsWithRefresh(t, drainMessages(model.Update(intents.FocusedChangeIdPush{})))
}

func TestModel_PushChangeWithOptions(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GitPush("--change", "a", "-o", "ci.skip", "-o", "merge_request.create"))
	defer commandRunner.Verify()

	model := New(test.NewTestContext(commandRunner))
	model.updateGraphRows(jumpRows(t, jumpLogRow("a", "")), "", true)
	model.focusedObjectKind = textObjectChangeId

	endsWithRefresh(t, drainMessages(model.Update(intents.FocusedChangeIdPush{Options: []string{"ci.skip", "merge_request.create"}})))
}

func TestModel_PushBookmarkWithOptions(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GitPush("--bookmark", secondPattern, "-o", "ci.skip", "--remote", "origin"))
	defer commandRunner.Verify()

	model := modelOnBookmark(t, commandRunner, 0, []jj.BookmarkRemote{{Remote: "origin", Tracked: true}})
	endsWithRefresh(t, drainMessages(model.Update(intents.FocusedBookmarkPush{Options: []string{"ci.skip"}})))
}

func TestModel_ResetAuthorOfTheSelectedRevision(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.CommandArgs{"metaedit", "--update-author", "-r", "m"})
	defer commandRunner.Verify()

	model := New(test.NewTestContext(commandRunner))
	model.updateGraphRows(textObjectRows(t), "", true)
	model.focusedObjectKind = textObjectAuthor

	endsWithRefresh(t, drainMessages(model.Update(intents.FocusedAuthorReset{})))
}

func TestModel_ToggleSelectAdvance(t *testing.T) {
	model := New(test.NewTestContext(test.NewTestCommandRunner(t)))
	model.updateGraphRows(jumpRows(t, jumpLogRow("a", "one")+jumpLogRow("b", "")+jumpLogRow("c", "two")), "", true)

	model.Update(intents.RevisionsToggleSelect{Advance: true})
	assert.Equal(t, 1, model.cursor, "a checked revision moves to the next one before the next key")

	model.cursor = 0
	model.focusedObjectKind = textObjectBookmark
	model.Update(intents.RevisionsToggleSelect{Advance: true})
	assert.Equal(t, 2, model.cursor, "a checked object jumps to the next of its kind")
	assert.Len(t, model.checked, 2)
}

func TestModel_ShowWorkspacesNeedsTwo(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.CommandArgs{"workspace", "list", "--ignore-working-copy", "-T", `name ++ "\n"`}).SetOutput([]byte("default\n"))
	defer commandRunner.Verify()

	model := New(test.NewTestContext(commandRunner))
	msgs := drainMessages(model.Update(intents.RevisionsShowWorkspaces{}))
	assert.Equal(t, []string{"Only one workspace"}, flashTexts(msgs))
}

func TestModel_ShowDivergentCopies(t *testing.T) {
	model := New(test.NewTestContext(test.NewTestCommandRunner(t)))
	model.updateGraphRows(textObjectRows(t), "", true)
	model.rows[0].Commit.ChangeId = "m/1"

	msgs := drainMessages(model.Update(intents.FocusedDivergentShowAll{}))
	assert.Equal(t, []tea.Msg{intents.Set{Value: "change_id(m)"}}, msgs)
}
