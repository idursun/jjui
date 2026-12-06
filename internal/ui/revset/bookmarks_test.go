package revset

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBookmarksRevset(t *testing.T) {
	tests := []struct {
		filter, remote, want string
	}{
		{"", remoteAll, `bookmarks() | remote_bookmarks()`},
		{"fix", remoteAll, `bookmarks(substring-i:"fix") | remote_bookmarks(substring-i:"fix")`},
		{"", remoteLocal, `bookmarks()`},
		{"fix", remoteLocal, `bookmarks(substring-i:"fix")`},
		{"", "origin", `remote_bookmarks(remote=exact:"origin")`},
		{"fix", "origin", `remote_bookmarks(substring-i:"fix", remote=exact:"origin")`},
		{`a"b\c`, remoteLocal, `bookmarks(substring-i:"a\"b\\c")`},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, bookmarksRevset(tt.filter, tt.remote), "filter=%q remote=%q", tt.filter, tt.remote)
	}
}

// openBookmarks starts the view with origin and upstream remotes and returns
// every revset the model asked for, in order.
func openBookmarks(t *testing.T) (*Model, *[]string) {
	commandRunner := test.NewTestCommandRunner(t)
	t.Cleanup(commandRunner.Verify)
	commandRunner.Expect(jj.GitRemoteList()).SetOutput([]byte("origin https://a\nupstream https://b\n"))

	ctx := test.NewTestContext(commandRunner)
	ctx.CurrentRevset = "::@"
	model := New(ctx)
	revsets := &[]string{}
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarks{}))
	return model, revsets
}

func simulate(model *Model, revsets *[]string, cmd tea.Cmd) {
	test.SimulateModel(model, cmd, func(msg tea.Msg) {
		if r, ok := msg.(common.UpdateRevSetMsg); ok {
			*revsets = append(*revsets, string(r))
			model.context.CurrentRevset = string(r) // ui does this in the app
		}
	})
}

func TestBookmarks_CyclesThroughRemotes(t *testing.T) {
	model, revsets := openBookmarks(t)
	for range 4 {
		simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 1}))
	}
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: -1}))

	assert.Equal(t, []string{
		`bookmarks() | remote_bookmarks()`,
		`bookmarks()`,
		`remote_bookmarks(remote=exact:"origin")`,
		`remote_bookmarks(remote=exact:"upstream")`,
		`bookmarks() | remote_bookmarks()`,
		`remote_bookmarks(remote=exact:"upstream")`,
	}, *revsets)
	assert.True(t, model.InBookmarksView(), "its own revsets must not end the view")
}

func TestBookmarks_FilterAppliesOnAccept(t *testing.T) {
	model, revsets := openBookmarks(t)
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 2}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilter{}))
	require.True(t, model.IsEditing())
	simulate(model, revsets, test.Type("fi"))
	assert.Len(t, *revsets, 2, "typing does not apply the filter")

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilterAccept{}))
	assert.Equal(t, []string{
		`remote_bookmarks(substring-i:"fi", remote=exact:"origin")`,
	}, (*revsets)[2:])
	assert.True(t, model.IsEditing(), "the filter stays open until the revset loads")

	model.Update(common.UpdateRevisionsSuccessMsg{})
	assert.False(t, model.IsEditing())
	assert.Empty(t, model.History, "generated revsets stay out of the history")
}

func TestBookmarks_FilterStaysOpenWhenRevsetFails(t *testing.T) {
	model, revsets := openBookmarks(t)
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilter{}))
	simulate(model, revsets, test.Type("zz"))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilterAccept{}))
	model.Update(common.UpdateRevisionsFailedMsg{})
	assert.True(t, model.IsEditing())

	simulate(model, revsets, test.Type("x"))
	model.Update(common.UpdateRevisionsSuccessMsg{})
	assert.True(t, model.IsEditing(), "a later load does not close the filter before enter")

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilterAccept{}))
	model.Update(common.UpdateRevisionsSuccessMsg{})
	assert.False(t, model.IsEditing())
	assert.Equal(t, `bookmarks(substring-i:"zzx") | remote_bookmarks(substring-i:"zzx")`, (*revsets)[len(*revsets)-1])
}

func TestBookmarks_FilterCancelAfterFailedAcceptRestores(t *testing.T) {
	model, revsets := openBookmarks(t)
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilter{}))
	simulate(model, revsets, test.Type("zz"))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilterAccept{}))
	model.Update(common.UpdateRevisionsFailedMsg{})
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilterCancel{}))

	assert.False(t, model.IsEditing())
	assert.Equal(t, `bookmarks() | remote_bookmarks()`, (*revsets)[len(*revsets)-1])
}

func TestBookmarks_FilterCancelRestoresPreviousFilter(t *testing.T) {
	model, revsets := openBookmarks(t)
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilter{}))
	simulate(model, revsets, test.Type("a"))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilterAccept{}))
	model.Update(common.UpdateRevisionsSuccessMsg{})
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilter{}))
	simulate(model, revsets, test.Type("b"))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilterCancel{}))

	assert.Equal(t, `bookmarks(substring-i:"a") | remote_bookmarks(substring-i:"a")`, (*revsets)[len(*revsets)-1])
}

func TestBookmarks_ExitRestoresRevset(t *testing.T) {
	model, revsets := openBookmarks(t)
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 1}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksExit{}))

	assert.Equal(t, "::@", (*revsets)[len(*revsets)-1])
	assert.False(t, model.InBookmarksView())
}

func TestBookmarks_OtherRevsetEndsView(t *testing.T) {
	model, _ := openBookmarks(t)
	model.Update(common.UpdateRevSetMsg("trunk()"))
	assert.False(t, model.InBookmarksView())
}

func TestBookmarks_CancelAfterOtherRevsetRestoresRevset(t *testing.T) {
	model, revsets := openBookmarks(t)
	simulate(model, revsets, common.UpdateRevSet("trunk()"))
	require.False(t, model.InBookmarksView())

	simulate(model, revsets, intents.Invoke(intents.Cancel{}))
	assert.Equal(t, "::@", (*revsets)[len(*revsets)-1])

	_, handled := model.HandleIntent(intents.Cancel{})
	assert.False(t, handled, "the revset is restored only once")
}

func TestBookmarks_CancelAfterReturningToRevsetDoesNothing(t *testing.T) {
	model, revsets := openBookmarks(t)
	model.Update(common.UpdateRevSetMsg("trunk()"))
	model.Update(common.UpdateRevSetMsg("::@"))

	_, handled := model.HandleIntent(intents.Cancel{})
	assert.False(t, handled)
	assert.Equal(t, []string{"bookmarks() | remote_bookmarks()"}, *revsets)
}

func TestWorkspaces_CancelAfterOtherRevsetRestoresRevset(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	ctx.CurrentRevset = "::@"
	model := New(ctx)
	revsets := &[]string{}
	simulate(model, revsets, intents.Invoke(intents.RevsetWorkspaces{}))
	simulate(model, revsets, intents.Invoke(intents.Reset{}))

	simulate(model, revsets, intents.Invoke(intents.Cancel{}))
	assert.Equal(t, "::@", (*revsets)[len(*revsets)-1])
}

func TestBookmarks_ViewShowsRemotesAndFilter(t *testing.T) {
	model, revsets := openBookmarks(t)
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilter{}))
	simulate(model, revsets, test.Type("fix"))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFilterAccept{}))

	lines := strings.Split(test.RenderImmediate(model, 160, 2), "\n")
	require.Len(t, lines, 2)
	assert.Contains(t, lines[0], `revset: bookmarks(substring-i:"fix") | remote_bookmarks(substring-i:"fix")`)
	for _, s := range []string{"remote:", "all", "local", "origin", "upstream", "filter: fix"} {
		assert.Contains(t, lines[1], s)
	}
	assert.Equal(t, 2, model.Height())
}

func TestBookmarks_ClickSelectsRemote(t *testing.T) {
	model, revsets := openBookmarks(t)
	simulate(model, revsets, func() tea.Msg { return selectRemoteMsg{index: 3} })
	assert.Equal(t, `remote_bookmarks(remote=exact:"upstream")`, (*revsets)[len(*revsets)-1])
}

func TestBookmarks_FetchFromFocusedRemote(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	commandRunner.Expect(jj.GitRemoteList()).SetOutput([]byte("origin https://a\n"))
	commandRunner.Expect(jj.GitFetch("--all-remotes"))
	commandRunner.Expect(jj.GitFetch("--remote", "origin"))

	model := New(test.NewTestContext(commandRunner))
	revsets := &[]string{}
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarks{}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFocusRemotes{}))

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesFetch{}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 1}))
	canFetch, _ := model.QueryState("bookmarks.can_fetch")
	assert.Equal(t, false, canFetch, "nothing to fetch for local bookmarks")
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesFetch{}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 1}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesFetch{}))
}

func TestBookmarks_FocusedRemoteHoldsTheCursor(t *testing.T) {
	model, revsets := openBookmarks(t)
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 2}))

	dl := render.NewDisplayContext()
	model.ViewRect(dl, layout.NewBox(layout.Rect(0, 0, 120, 2)))
	assert.Nil(t, dl.Cursor(), "no cursor until the remotes line is focused")

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFocusRemotes{}))
	dl = render.NewDisplayContext()
	model.ViewRect(dl, layout.NewBox(layout.Rect(0, 0, 120, 2)))
	require.NotNil(t, dl.Cursor())
	assert.Equal(t, 1, dl.Cursor().Y)
	assert.Equal(t, strings.Index("remote:  all  local  origin ", "origin"), dl.Cursor().X)
	assert.False(t, dl.Cursor().Blink)

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesLeave{}))
	assert.False(t, model.bookmarks.focused)
}

func TestBookmarks_FetchTrackedFromFocusedRemote(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	commandRunner.Expect(jj.GitRemoteList()).SetOutput([]byte("origin https://a\n"))
	commandRunner.Expect(jj.GitFetch("--tracked", "--all-remotes"))
	commandRunner.Expect(jj.GitFetch("--tracked", "--remote", "origin"))

	model := New(test.NewTestContext(commandRunner))
	revsets := &[]string{}
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarks{}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFocusRemotes{}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesFetch{Tracked: true}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 2}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesFetch{Tracked: true}))
}

func TestBookmarks_PushToFocusedRemote(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	commandRunner.Expect(jj.GitRemoteList()).SetOutput([]byte("origin https://a\n"))
	commandRunner.Expect(jj.GitPush("--remote", "origin"))
	commandRunner.Expect(jj.GitPush("--tracked", "--remote", "origin"))
	commandRunner.Expect(jj.GitPush("--deleted", "--remote", "origin"))
	commandRunner.Expect(jj.GitPush("--all", "--deleted", "--remote", "origin"))

	model := New(test.NewTestContext(commandRunner))
	revsets := &[]string{}
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarks{}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFocusRemotes{}))
	for _, remote := range []string{"all", "local"} {
		canPush, _ := model.QueryState("bookmarks.can_push")
		assert.Equal(t, false, canPush, "jj pushes to one remote, so %s offers no push", remote)
		simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesPush{}))
		simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 1}))
	}
	canPush, _ := model.QueryState("bookmarks.can_push")
	assert.Equal(t, true, canPush)
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesPush{}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesPush{Tracked: true}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesPush{Deleted: true}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesPush{All: true, Deleted: true}))
}

func TestBookmarks_FocusedRemoteIdentifiesThePreviewObject(t *testing.T) {
	model, revsets := openBookmarks(t)

	_, _, _, ok := model.FocusedRemote()
	assert.False(t, ok, "the cursor is still on the log")

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFocusRemotes{}))
	kind, _, _, ok := model.FocusedRemote()
	assert.True(t, ok)
	assert.Equal(t, "remote_all", kind)

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 1}))
	kind, _, _, _ = model.FocusedRemote()
	assert.Equal(t, "remote_local", kind)

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 1}))
	kind, value, name, _ := model.FocusedRemote()
	assert.Equal(t, "remote", kind)
	assert.Equal(t, jj.ExactStringPattern("origin"), value)
	assert.Equal(t, "origin", name)
}

func TestBookmarks_OpensWithTheRemotesFocused(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GitRemoteList()).SetOutput([]byte("origin https://a\n"))
	defer commandRunner.Verify()
	model := New(test.NewTestContext(commandRunner))
	revsets := &[]string{}

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarks{FocusRemotes: true}))

	assert.True(t, model.InBookmarksView())
	assert.True(t, model.RemotesFocused())
}

// openOnOrigin opens the view with origin and upstream and focuses origin. The
// returned remote list answers every later reload too.
func openOnOrigin(t *testing.T, commandRunner *test.CommandRunner) (*Model, *[]string, *test.ExpectedCommand) {
	remoteList := commandRunner.Expect(jj.GitRemoteList()).SetOutput([]byte("origin https://a\nupstream https://b\n"))
	model := New(test.NewTestContext(commandRunner))
	revsets := &[]string{}
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarks{FocusRemotes: true}))
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 2}))
	return model, revsets, remoteList
}

func TestBookmarks_RenameFocusedRemote(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	model, revsets, remoteList := openOnOrigin(t, commandRunner)
	commandRunner.Expect(jj.GitRemoteRename("origin", "mine"))

	canEdit, _ := model.QueryState("bookmarks.can_edit_remote")
	assert.Equal(t, true, canEdit)
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesRename{}))
	require.True(t, model.IsEditing())
	assert.Equal(t, scopeRemotesEditor, model.Scopes()[0].Name)
	assert.Nil(t, model.BookmarksScopes(), "the editor holds the keys")

	lines := strings.Split(test.RenderImmediate(model, 160, 2), "\n")
	assert.Contains(t, lines[1], "origin")

	for range len("origin") {
		simulate(model, revsets, test.Press(tea.KeyBackspace))
	}
	simulate(model, revsets, test.Type("mine"))
	remoteList.SetOutput([]byte("mine https://a\nupstream https://b\n"))
	simulate(model, revsets, intents.Invoke(intents.Apply{}))

	assert.False(t, model.IsEditing())
	assert.Equal(t, `remote_bookmarks(remote=exact:"mine")`, (*revsets)[len(*revsets)-1])
	assert.True(t, model.RemotesFocused())
}

func TestBookmarks_RenameCancelRunsNothing(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	model, revsets, _ := openOnOrigin(t, commandRunner)

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesRename{}))
	simulate(model, revsets, test.Type("x"))
	simulate(model, revsets, intents.Invoke(intents.Cancel{}))
	assert.False(t, model.IsEditing())

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesRename{}))
	simulate(model, revsets, intents.Invoke(intents.Apply{}))
	assert.False(t, model.IsEditing(), "an unchanged name runs nothing")
}

func TestBookmarks_RemoveFocusedRemoteAsksFirst(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	defer commandRunner.Verify()
	model, revsets, remoteList := openOnOrigin(t, commandRunner)
	commandRunner.Expect(jj.GitRemoteRemove("origin"))

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesRemove{}))
	require.True(t, model.IsEditing())
	assert.Equal(t, scopeRemotesConfirm, model.Scopes()[0].Name)
	assert.Contains(t, test.RenderImmediate(model, 160, 6), "Remove remote origin")

	simulate(model, revsets, test.Type("n"))
	assert.False(t, model.IsEditing(), "no keeps the remote")

	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesRemove{}))
	remoteList.SetOutput([]byte("upstream https://b\n"))
	simulate(model, revsets, test.Type("y"))

	assert.False(t, model.IsEditing())
	assert.Equal(t, `remote_bookmarks(remote=exact:"upstream")`, (*revsets)[len(*revsets)-1])
}

func TestBookmarks_NoRenameOrRemoveForAllOrLocal(t *testing.T) {
	model, revsets := openBookmarks(t)
	simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksFocusRemotes{}))
	for range 2 {
		canEdit, _ := model.QueryState("bookmarks.can_edit_remote")
		assert.Equal(t, false, canEdit)
		simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesRename{}))
		simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksRemotesRemove{}))
		assert.False(t, model.IsEditing())
		simulate(model, revsets, intents.Invoke(intents.RevsetBookmarksCycleRemote{Delta: 1}))
	}
}
