package ui

import (
	"testing"

	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func scopeNames(model *Model) []string {
	var names []string
	for _, s := range model.dispatchScopes() {
		names = append(names, string(s.Name))
	}
	return names
}

func indexOf(names []string, name string) int {
	for i, n := range names {
		if n == name {
			return i
		}
	}
	return -1
}

func newBookmarksModel(t *testing.T) *Model {
	t.Helper()
	commandRunner := test.NewTestCommandRunner(t)
	_, model := newModelWithRevision(t, commandRunner)
	commandRunner.Expect(jj.GitRemoteList()).SetOutput([]byte("origin /tmp/remote.git\n"))
	commandRunner.Expect(jj.NearestBookmark("def456"))
	model.revsetModel.Update(intents.RevsetBookmarks{})
	require.True(t, model.revsetModel.InBookmarksView())
	return model
}

func TestDispatchScopes_BookmarksPlacement(t *testing.T) {
	model := newBookmarksModel(t)
	names := scopeNames(model)
	b, r := indexOf(names, "revset.bookmarks"), indexOf(names, "revisions")
	require.NotEqual(t, -1, b)
	require.NotEqual(t, -1, r)
	assert.Equal(t, r-1, b, "bookmarks sit just before the revisions scope")
	assert.Equal(t, -1, indexOf(names, "revset.bookmarks.remotes"))

	model.revsetModel.Update(intents.RevsetBookmarksFocusRemotes{})
	names = scopeNames(model)
	assert.Equal(t, []string{"revset.bookmarks.remotes", "revset.bookmarks"}, names[:2], "a focused remotes line goes first")
	assert.Less(t, 1, indexOf(names, "revisions"))
}

func TestDispatchScopes_NoBookmarksView(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	_, model := newModelWithRevision(t, commandRunner)
	names := scopeNames(model)
	assert.Equal(t, -1, indexOf(names, "revset.bookmarks"))
	assert.NotEqual(t, -1, indexOf(names, "revisions"))
}

func TestDispatchScopes_BookmarksAbsentUnderAnotherPrimaryView(t *testing.T) {
	model := newBookmarksModel(t)
	model.revsetModel.Update(intents.RevsetBookmarksFocusRemotes{})
	model.Update(intents.OpLogOpen{})

	names := scopeNames(model)
	assert.Equal(t, "oplog", names[0], "the oplog's keys come first")
	assert.Equal(t, -1, indexOf(names, "revset.bookmarks"))
	assert.Equal(t, -1, indexOf(names, "revset.bookmarks.remotes"))
}

func TestDispatchScopes_BookmarksAbsentOutsideNormalMode(t *testing.T) {
	model := newBookmarksModel(t)
	model.Update(intents.OpenRebase{Source: intents.RebaseSourceRevision, Target: intents.ModeTargetDestination})
	require.False(t, model.revisions.InNormalMode())
	assert.Equal(t, -1, indexOf(scopeNames(model), "revset.bookmarks"))

	model.revsetModel.Update(intents.RevsetBookmarksFocusRemotes{})
	assert.Equal(t, -1, indexOf(scopeNames(model), "revset.bookmarks.remotes"))
}

func TestSelection_FocusedRemoteOverridesTheHighlightedObject(t *testing.T) {
	model := newBookmarksModel(t)
	rev, ok := model.Selection().Highlighted.(common.SelectedRevision)
	require.True(t, ok)
	assert.NotEqual(t, "remote_all", rev.ObjectKind)

	model.revsetModel.Update(intents.RevsetBookmarksFocusRemotes{})
	rev, ok = model.Selection().Highlighted.(common.SelectedRevision)
	require.True(t, ok)
	assert.Equal(t, "abc123", rev.ChangeId)
	assert.Equal(t, "remote_all", rev.ObjectKind)
	assert.Empty(t, rev.ObjectRemote)
	assert.Nil(t, rev.ObjectRemotes)
	assert.False(t, rev.ObjectConflicted)
}
