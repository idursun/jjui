//go:build e2e

package main

import (
	"context"
	"strings"
	"testing"

	ghostty "go.mitchellh.com/libghostty"
)

func Test_BookmarksView_FiltersAndLeaves(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("describe", "-m", "alpha work")
	repo.JJ("bookmark", "create", "alpha-feature", "-r", "@")
	repo.JJ("new", "-m", "beta work")
	repo.JJ("bookmark", "create", "beta-feature", "-r", "@")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "beta work")
	if err := session.SendKey(ghostty.KeyB, "b", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool {
		return screenContains(screen, "alpha-feature") && screenContains(screen, "beta-feature")
	}); err != nil {
		t.Fatalf("bookmarks view did not list both bookmarks: %v", err)
	}

	if err := session.SendKey(ghostty.KeySlash, "/", 0); err != nil {
		t.Fatal(err)
	}
	if err := session.SendText("alpha"); err != nil {
		t.Fatal(err)
	}
	if err := session.SendKey(ghostty.KeyEnter, "\r", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool {
		return screenContains(screen, "alpha-feature") && !screenContains(screen, "beta-feature")
	}); err != nil {
		t.Fatalf("filter did not narrow the bookmarks: %v\nraw output:\n%s", err, session.RawOutput())
	}

	// With only the local bookmarks in play, tab cycles all -> local and keeps the filter.
	if err := session.SendKey(ghostty.KeyTab, "\t", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool {
		return screenContains(screen, "alpha-feature") && !screenContains(screen, "beta-feature")
	}); err != nil {
		t.Fatalf("local remote lost the filter: %v", err)
	}

	if err := session.SendKey(ghostty.KeyEscape, "\x1b", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool {
		return screenContains(screen, "beta work")
	}); err != nil {
		t.Fatalf("esc did not restore the previous revset: %v", err)
	}
}

func startBookmarksView(t *testing.T) *Harness {
	t.Helper()
	h := NewHarness(t)
	h.repo.Write("a.txt", "bookmarks view\n").Commit("bookmarks view target")
	h.repo.JJ("bookmark", "create", "esc-feature", "-r", "@-")
	h.WriteConfigLua(`
function setup(config)
  config.action("bookmarks-view-flash", function()
    flash({text = "bookmarks-view-flash-message", error = true})
  end, { key = "Y", scope = "revisions" })
end
`)
	h.Start("bookmarks view target")
	h.Key("b")
	h.WaitText("filter:")
	// The rows have loaded once the bookmark object is focused.
	h.WaitMode("bookmark")
	return h
}

// Esc closes what is drawn on top of the bookmarks view before the view itself.
func Test_BookmarksView_EscClosesFlashFirst(t *testing.T) {
	t.Parallel()
	h := startBookmarksView(t)

	h.Key("Y")
	h.WaitText("bookmarks-view-flash-message")
	h.Key("Escape")
	h.WaitNoText("bookmarks-view-flash-message")
	h.WaitText("filter:")

	h.Key("Escape")
	h.WaitNoText("filter:")
	h.Quit()
}

func Test_BookmarksView_EscClosesExpandedHelpFirst(t *testing.T) {
	t.Parallel()
	h := startBookmarksView(t)

	h.Text("?")
	h.WaitText("Revisions")
	h.Key("Escape")
	h.WaitNoText("Revisions")
	h.WaitText("filter:")

	h.Key("Escape")
	h.WaitNoText("filter:")
	h.Quit()
}

// Esc leaves the bookmarks view with the revision focused, not a bookmark.
func Test_BookmarksView_EscFocusesTheRevision(t *testing.T) {
	t.Parallel()
	h := startBookmarksView(t)

	h.Key("Escape")
	h.WaitNoText("filter:")
	h.WaitStableMode("revisions")
	h.Quit()
}

// A revset set from the bookmarks view closes it; esc then returns to the
// revset from before the view opened.
func Test_BookmarksView_EscAfterOtherRevsetRestoresRevset(t *testing.T) {
	t.Parallel()
	h := startBookmarksView(t)

	h.Key("L")
	h.WaitText("revset:")
	h.Text("root()")
	h.Key("Enter")
	h.WaitNoText("filter:")
	h.WaitNoText("bookmarks view target")

	h.Key("Escape")
	h.WaitText("bookmarks view target")
	h.Quit()
}

// The focused object's actions lead the status bar; the bookmarks view's keys
// follow and still work.
func Test_BookmarksView_StatusLeadsWithFocusedObject(t *testing.T) {
	t.Parallel()
	h := startBookmarksView(t)

	screen := h.WaitText("rename")
	if !statusHasEntry(screen[len(screen)-1:], "r", "rename") {
		t.Fatalf("status bar did not lead with the bookmark actions:\n%s", formatScreen(screen))
	}

	if err := h.session.SendKey(ghostty.KeyTab, "\t", 0); err != nil {
		t.Fatal(err)
	}
	h.WaitNoText("remote_bookmarks()")
	h.WaitText("revset: bookmarks()")

	h.Key("k")
	h.WaitMode("remotes")
	h.Quit()
}

// Move started from the bookmarks view picks its target from the revset the
// view replaced.
func Test_BookmarksView_MoveTargetsThePreviousRevset(t *testing.T) {
	t.Parallel()
	h := startBookmarksView(t)
	h.WaitNoText("(empty)")

	h.Key("m")
	h.WaitNoText("filter:")
	h.WaitText("(empty)")
	h.WaitText("<< onto >>")
	h.Key("k")
	// The target follows the cursor onto the working copy.
	h.WaitTextInOrder("<< onto >>", "(empty)")
	h.Key("Enter")
	h.WaitText("Moved 1 bookmarks")
	h.Quit()
}

func Test_BookmarksView_PushesDeletionsToTheFocusedRemote(t *testing.T) {
	t.Parallel()
	repo, remote := newRepoWithFileRemote(t)
	repo.JJ("bookmark", "create", "gone", "-r", "@-")
	repo.JJ("bookmark", "track", "gone", "--remote", "origin")
	repo.JJ("git", "push", "--bookmark", "gone")
	repo.JJ("bookmark", "delete", "gone")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "initial")
	send := func(key ghostty.Key, text string) {
		t.Helper()
		if err := session.SendKey(key, text, 0); err != nil {
			t.Fatal(err)
		}
	}
	send(ghostty.KeyB, "b")
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "gone@origin") }); err != nil {
		t.Fatalf("the bookmarks view did not open: %v", err)
	}
	// k on the top revision focuses the remotes; l moves from all to local
	// to origin.
	send(ghostty.KeyK, "k")
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "fetch tracked") }); err != nil {
		t.Fatalf("k did not focus the remotes: %v", err)
	}
	// Two quick presses: the log must follow the second one.
	send(ghostty.KeyL, "l")
	send(ghostty.KeyL, "l")
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, `remote=exact:"origin"`) }); err != nil {
		t.Fatalf("l did not move to origin: %v", err)
	}
	if err := session.SendKey(ghostty.KeyD, "D", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return !remoteHasBranch(t, repo, remote, "gone"), nil
	})
}

// The view opens on the bookmark nearest to the revision it was opened from,
// not on the newest one.
func Test_BookmarksView_FocusesTheNearestBookmark(t *testing.T) {
	t.Parallel()
	repo, session, ctx := openBookmarksViewAwayFromBookmarks(t)
	if err := session.SendKey(ghostty.KeyX, "x", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return !bookmarkExists(t, repo.Path(), repo.Env(), "nearest"), nil
	})
	if !bookmarkExists(t, repo.Path(), repo.Env(), "newest") {
		t.Fatalf("deleted the newest bookmark instead of the nearest one")
	}
}

// Esc returns to the revision the view was opened from, even after moving to
// another bookmark.
func Test_BookmarksView_EscReturnsToTheOrigin(t *testing.T) {
	t.Parallel()
	repo, session, ctx := openBookmarksViewAwayFromBookmarks(t)
	if err := session.SendKey(ghostty.KeyK, "k", 0); err != nil {
		t.Fatal(err)
	}
	if err := session.SendKey(ghostty.KeyEscape, "\x1b", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool {
		return !screenContains(screen, "filter:") && screenContains(screen, "current work")
	}); err != nil {
		t.Fatalf("bookmarks view did not close: %v", err)
	}
	if err := session.SendKey(ghostty.KeyB, "B", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	if err := session.SendText("here"); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "here") }); err != nil {
		t.Fatal(err)
	}
	if err := session.SendKey(ghostty.KeyEnter, "\r", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return bookmarkExists(t, repo.Path(), repo.Env(), "here"), nil
	})
	out := runCommand(t, repo.Path(), repo.Env(), "jj", "log", "-r", "here", "--no-graph", "-T", "description")
	if !strings.Contains(out, "current work") {
		t.Fatalf("esc left the cursor on %q, want the revision the view was opened from", out)
	}
}

// openBookmarksViewAwayFromBookmarks opens the view from a revision whose
// nearest bookmark is two revisions below it, with a newer one elsewhere.
func openBookmarksViewAwayFromBookmarks(t *testing.T) (*testRepo, *ptySession, context.Context) {
	t.Helper()
	repo := newTestRepo(t)
	repo.JJ("describe", "-m", "base work")
	repo.JJ("bookmark", "create", "nearest", "-r", "@")
	repo.JJ("new", "root()", "-m", "unrelated work")
	repo.JJ("bookmark", "create", "newest", "-r", "@")
	repo.JJ("new", "nearest", "-m", "middle work")
	repo.JJ("new", "-m", "current work")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "current work")
	if err := session.SendKey(ghostty.KeyB, "b", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool {
		return screenContains(screen, "filter:") && !screenContains(screen, "current work") && screenContains(screen, "rename")
	}); err != nil {
		t.Fatalf("bookmarks view did not open on a bookmark: %v\n%s", err, session.RawOutput())
	}
	return repo, session, ctx
}
