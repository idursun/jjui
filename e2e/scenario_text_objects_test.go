package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ghostty "go.mitchellh.com/libghostty"
)

// focusTextOnRow presses l until the terminal cursor sits on the first
// occurrence of text on the screen. The target is looked up again after each
// move because an opened panel can scroll the log.
func focusTextOnRow(t *testing.T, session *ptySession, ctx context.Context, text string) {
	t.Helper()
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, text) }); err != nil {
		t.Fatalf("%q not on screen: %v", text, err)
	}
	var screen []string
	wantY, wantX := -1, -1
	for range 10 {
		var err error
		if screen, err = session.Snapshot(); err != nil {
			t.Fatal(err)
		}
		wantY, wantX = -1, -1
		for y, line := range screen {
			if i := strings.Index(line, text); i >= 0 {
				wantY, wantX = y, len([]rune(line[:i]))
				break
			}
		}
		cursor, err := session.Cursor()
		if err != nil {
			t.Fatal(err)
		}
		if int(cursor.Y) == wantY && int(cursor.X) == wantX {
			return
		}
		if err := session.SendKey(ghostty.KeyL, "l", 0); err != nil {
			t.Fatal(err)
		}
		_, _ = session.WaitForCursor(ctx, func(c cursorPosition) bool { return c != cursor })
	}
	cursor, _ := session.Cursor()
	t.Fatalf("cursor never reached %q at (%d,%d); last at (%d,%d)\n%s", text, wantX, wantY, cursor.X, cursor.Y, strings.Join(screen, "\n"))
}

// moveDown presses j and waits for the cursor to change rows. focusTextOnRow
// would take a late j frame for its own l and stay a frame behind.
func moveDown(t *testing.T, session *ptySession, ctx context.Context) {
	t.Helper()
	before, err := session.Cursor()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.SendKey(ghostty.KeyJ, "j", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForCursor(ctx, func(c cursorPosition) bool { return c.Y != before.Y }); err != nil {
		t.Fatalf("j did not move the cursor: %v", err)
	}
}

func Test_TextObjects_DeletesFocusedBookmark(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("describe", "-m", "bookmarked")
	repo.JJ("bookmark", "create", "focus-me", "-r", "@")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "focus-me")
	focusTextOnRow(t, session, ctx, "focus-me")
	if err := session.SendKey(ghostty.KeyX, "x", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return !bookmarkExists(t, repo.Path(), repo.Env(), "focus-me"), nil
	})
}

func Test_TextObjects_DiffsFocusedBookmarkFromItsForkPoint(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.Write("base.txt", "on the base\n")
	repo.JJ("commit", "-m", "base")
	repo.Write("branch.txt", "on the branch\n")
	repo.JJ("describe", "-m", "bookmarked")
	repo.JJ("bookmark", "create", "focus-me", "-r", "@")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "focus-me")
	focusTextOnRow(t, session, ctx, "focus-me")
	if err := session.SendKey(ghostty.KeyD, "d", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool {
		return screenContains(screen, "diff      ↑/k") && screenContains(screen, "on the branch")
	}); err != nil {
		t.Fatalf("d did not open the bookmark's range diff: %v", err)
	}
	if !bookmarkExists(t, repo.Path(), repo.Env(), "focus-me") {
		t.Fatal("d deleted the focused bookmark")
	}
}

func Test_TextObjects_ResetsFocusedAuthor(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("describe", "-m", "borrowed")
	repo.JJ("metaedit", "--author", "Other <other@example.com>")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "other@example.com")
	focusTextOnRow(t, session, ctx, "other@example.com")
	if err := session.SendKey(ghostty.KeyR, "r", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		author := runCommand(t, repo.Path(), repo.Env(), "jj", "log", "--ignore-working-copy", "-r", "@", "--no-graph", "--color", "never", "-T", "author.email()")
		return strings.TrimSpace(author) == "pty@example.com", nil
	})
}

func bookmarkTarget(t *testing.T, repo *testRepo, name string) string {
	return strings.TrimSpace(runCommand(t, repo.Path(), repo.Env(), "jj", "log", "--ignore-working-copy", "--no-graph", "--color", "never", "-r", name, "-T", "change_id"))
}

func Test_TextObjects_RenamesFocusedBookmark(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("bookmark", "create", "old-name", "-r", "@")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "old-name")
	focusTextOnRow(t, session, ctx, "old-name")
	if err := session.SendKey(ghostty.KeyR, "r", 0); err != nil {
		t.Fatal(err)
	}
	// The name is edited in place: the cursor moves to the end of it.
	screen, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "old-name") })
	if err != nil {
		t.Fatal(err)
	}
	row := screenRowIndexContaining(screen, "old-name")
	end := len([]rune(screen[row][:strings.Index(screen[row], "old-name")])) + len("old-name")
	if _, err := session.WaitForCursor(ctx, func(c cursorPosition) bool { return int(c.Y) == row && int(c.X) == end }); err != nil {
		t.Fatalf("rename did not start editing the name in place: %v", err)
	}
	if err := session.SendKey(ghostty.KeyU, "u", ghostty.ModCtrl); err != nil {
		t.Fatal(err)
	}
	if err := session.SendText("new-name"); err != nil {
		t.Fatal(err)
	}
	if err := session.SendKey(ghostty.KeyEnter, "", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return bookmarkExists(t, repo.Path(), repo.Env(), "new-name") && !bookmarkExists(t, repo.Path(), repo.Env(), "old-name"), nil
	})
}

func Test_TextObjects_MovesFocusedBookmark(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("bookmark", "create", "mover", "-r", "@-")
	workingCopy := bookmarkTarget(t, repo, "@")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "mover")
	moveDown(t, session, ctx)
	focusTextOnRow(t, session, ctx, "mover")
	if err := session.SendKey(ghostty.KeyM, "m", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "<< onto >>") }); err != nil {
		t.Fatalf("move bookmark did not start: %v", err)
	}
	if err := session.SendKey(ghostty.KeyK, "k", 0); err != nil {
		t.Fatal(err)
	}
	// Wait until the target follows the cursor before applying.
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool {
		marker, workingCopy := screenRowIndexContaining(screen, "<< onto >>"), screenRowIndexContaining(screen, "(empty)")
		return marker >= 0 && workingCopy >= 0 && marker < workingCopy
	}); err != nil {
		t.Fatalf("move target did not follow the cursor: %v", err)
	}
	if err := session.SendKey(ghostty.KeyEnter, "", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return bookmarkTarget(t, repo, "mover") == workingCopy, nil
	})
}

// newRepoWithFileRemote returns a repository with a bare Git repository as
// its origin remote.
func newRepoWithFileRemote(t *testing.T) (*testRepo, string) {
	repo := newTestRepo(t)
	root := filepath.Dir(repo.Path())
	remote := filepath.Join(root, "remote.git")
	runCommand(t, root, repo.Env(), "git", "init", "--bare", remote)
	repo.JJ("git", "remote", "add", "origin", remote)
	return repo, remote
}

func remoteHasBranch(t *testing.T, repo *testRepo, remote string, branch string) bool {
	_, err := commandOutput(filepath.Dir(repo.Path()), repo.Env(), "git", "--git-dir", remote, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	return err == nil
}

func Test_TextObjects_DeletesTrackedBookmarkOnRemote(t *testing.T) {
	t.Parallel()
	repo, remote := newRepoWithFileRemote(t)
	repo.JJ("describe", "-m", "to delete")
	repo.JJ("bookmark", "create", "gone", "-r", "@")
	repo.JJ("bookmark", "track", "gone", "--remote", "origin")
	repo.JJ("git", "push", "--bookmark", "gone")
	if !remoteHasBranch(t, repo, remote, "gone") {
		t.Fatal("setup did not push the bookmark")
	}

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "gone")
	focusTextOnRow(t, session, ctx, "gone")
	if err := session.SendKey(ghostty.KeyX, "x", 0); err != nil {
		t.Fatal(err)
	}
	// Deleting the local bookmark leaves the remote one to push.
	focusTextOnRow(t, session, ctx, "gone@origin")
	if err := session.SendKey(ghostty.KeyG, "G", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return !remoteHasBranch(t, repo, remote, "gone"), nil
	})
}

func Test_TextObjects_FetchesFocusedBookmarkOnly(t *testing.T) {
	t.Parallel()
	repo, remote := newRepoWithFileRemote(t)
	repo.JJ("describe", "-m", "first")
	repo.JJ("bookmark", "create", "fetch-me", "-r", "@")
	repo.JJ("new", "-m", "second")
	repo.JJ("bookmark", "create", "leave-me", "-r", "@")
	repo.JJ("bookmark", "track", "fetch-me", "leave-me", "--remote", "origin")
	repo.JJ("git", "push", "--bookmark", "fetch-me", "--bookmark", "leave-me")
	// Swap the bookmarks on the remote so that both have something to fetch.
	root := filepath.Dir(repo.Path())
	first := runCommand(t, root, repo.Env(), "git", "--git-dir", remote, "rev-parse", "refs/heads/fetch-me")
	second := runCommand(t, root, repo.Env(), "git", "--git-dir", remote, "rev-parse", "refs/heads/leave-me")
	runCommand(t, root, repo.Env(), "git", "--git-dir", remote, "update-ref", "refs/heads/fetch-me", strings.TrimSpace(second))
	runCommand(t, root, repo.Env(), "git", "--git-dir", remote, "update-ref", "refs/heads/leave-me", strings.TrimSpace(first))
	remoteDescription := func(bookmark string) string {
		out, _ := commandOutput(repo.Path(), repo.Env(), "jj", "log", "--ignore-working-copy", "--no-graph", "-r", bookmark+"@origin", "-T", "description.first_line()")
		return strings.TrimSpace(out)
	}

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "fetch-me")
	moveDown(t, session, ctx)
	focusTextOnRow(t, session, ctx, "fetch-me")
	if err := session.SendKey(ghostty.KeyF, "F", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return remoteDescription("fetch-me") == "second", nil
	})
	if got := remoteDescription("leave-me"); got != "second" {
		t.Fatalf("leave-me@origin moved to %q; only the focused bookmark should be fetched", got)
	}
}

func Test_TextObjects_DeletesUntrackedRemoteBookmark(t *testing.T) {
	t.Parallel()
	repo, remote := newRepoWithFileRemote(t)
	// On @- so that the working copy is not the commit that turns immutable.
	repo.JJ("bookmark", "create", "other", "-r", "@-")
	repo.JJ("bookmark", "track", "other", "--remote", "origin")
	repo.JJ("git", "push", "--bookmark", "other")
	// Leave only the remote bookmark, untracked.
	repo.JJ("bookmark", "untrack", "other", "--remote", "origin")
	repo.JJ("bookmark", "delete", "other")
	if !remoteHasBranch(t, repo, remote, "other") {
		t.Fatal("setup did not push the bookmark")
	}

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "other@origin")
	moveDown(t, session, ctx)
	focusTextOnRow(t, session, ctx, "other@origin")
	if err := session.SendKey(ghostty.KeyX, "x", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		out := runCommand(t, repo.Path(), repo.Env(), "jj", "bookmark", "list", "--ignore-working-copy", "other")
		return strings.Contains(out, "(deleted)"), nil
	})
	focusTextOnRow(t, session, ctx, "other@origin")
	if err := session.SendKey(ghostty.KeyG, "G", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return !remoteHasBranch(t, repo, remote, "other"), nil
	})
}

func Test_TextObjects_ForceRewritesFocusedChange(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	commitId := func() string {
		return strings.TrimSpace(runCommand(t, repo.Path(), repo.Env(), "jj", "log", "--ignore-working-copy", "-r", "@", "--no-graph", "--color", "never", "-T", "commit_id.short(8)"))
	}
	changeId := strings.TrimSpace(runCommand(t, repo.Path(), repo.Env(), "jj", "log", "--ignore-working-copy", "-r", "@", "--no-graph", "--color", "never", "-T", "change_id.short(8)"))
	before := commitId()

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, changeId)
	focusTextOnRow(t, session, ctx, changeId)
	// SendKey drops alt on letter keys.
	if err := session.SendText("\x1bw"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return commitId() != before, nil
	})
}

func Test_TextObjects_DeletesFocusedTag(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	// Tagged commits are immutable, so tag @- to keep the working copy put.
	repo.JJ("tag", "set", "v1.0", "-r", "@-")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "v1.0")
	moveDown(t, session, ctx)
	focusTextOnRow(t, session, ctx, "v1.0")
	if err := session.SendKey(ghostty.KeyX, "x", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		out := runCommand(t, repo.Path(), repo.Env(), "jj", "tag", "list", "--ignore-working-copy")
		return !strings.Contains(out, "v1.0"), nil
	})
}

func Test_TextObjects_ForgetsFocusedBookmark(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("bookmark", "create", "forget-me", "-r", "@")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "forget-me")
	focusTextOnRow(t, session, ctx, "forget-me")
	if err := session.SendKey(ghostty.KeyX, "X", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return !bookmarkExists(t, repo.Path(), repo.Env(), "forget-me"), nil
	})
}

func Test_TextObjects_ForgetsTrackedBookmarkWithItsRemotes(t *testing.T) {
	t.Parallel()
	repo, _ := newRepoWithFileRemote(t)
	repo.JJ("bookmark", "create", "forget-me", "-r", "@-")
	repo.JJ("bookmark", "track", "forget-me", "--remote", "origin")
	repo.JJ("git", "push", "--bookmark", "forget-me")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "forget-me")
	moveDown(t, session, ctx)
	focusTextOnRow(t, session, ctx, "forget-me")
	if err := session.SendKey(ghostty.KeyX, "X", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		out := runCommand(t, repo.Path(), repo.Env(), "jj", "bookmark", "list", "--all-remotes", "--color", "never")
		return !strings.Contains(out, "forget-me"), nil
	})
}

// waitForCursorOn waits until the terminal cursor sits on the first
// occurrence of text on the screen.
func waitForCursorOn(t *testing.T, session *ptySession, ctx context.Context, text string) {
	t.Helper()
	_, err := session.WaitForCursor(ctx, func(c cursorPosition) bool {
		screen, err := session.Snapshot()
		if err != nil {
			return false
		}
		for y, line := range screen {
			if i := strings.Index(line, text); i >= 0 {
				return int(c.Y) == y && int(c.X) == len([]rune(line[:i]))
			}
		}
		return false
	})
	if err != nil {
		t.Fatalf("cursor did not reach %q: %v", text, err)
	}
}

func Test_TextObjects_JumpsBetweenBookmarks(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("bookmark", "create", "lower-mark", "-r", "@-")
	repo.JJ("describe", "-m", "middle")
	repo.JJ("new", "-m", "upper")
	repo.JJ("bookmark", "create", "upper-mark", "-r", "@")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "upper-mark")
	focusTextOnRow(t, session, ctx, "upper-mark")
	// shift+j skips "middle", which has no bookmark.
	if err := session.SendKey(ghostty.KeyJ, "J", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitForCursorOn(t, session, ctx, "lower-mark")
	if err := session.SendKey(ghostty.KeyK, "K", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitForCursorOn(t, session, ctx, "upper-mark")
}

func Test_TextObjects_ClickFocusesObject(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("bookmark", "create", "click-me", "-r", "@-")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "click-me")
	screen, err := session.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	x, y := -1, -1
	for row, line := range screen {
		if i := strings.Index(line, "click-me"); i >= 0 {
			x, y = len([]rune(line[:i])), row
			break
		}
	}
	if y < 0 {
		t.Fatalf("click-me not on screen:\n%s", strings.Join(screen, "\n"))
	}
	// SGR mouse press and release, 1-based coordinates.
	click := fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x+2, y+1, x+2, y+1)
	if err := session.SendText(click); err != nil {
		t.Fatal(err)
	}
	// The first click on another revision only selects it.
	if _, err := session.WaitForCursor(ctx, func(c cursorPosition) bool { return int(c.Y) == y }); err != nil {
		t.Fatalf("the click did not select the revision: %v", err)
	}
	if err := session.SendText(click); err != nil {
		t.Fatal(err)
	}
	waitForCursorOn(t, session, ctx, "click-me")
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return statusHasEntry(screen, "r", "rename") }); err != nil {
		t.Fatalf("the clicked bookmark's actions are not shown: %v", err)
	}
}

func Test_TextObjects_AdvancesFocusedBookmarkToWorkingCopy(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("bookmark", "create", "advance-me", "-r", "@-")
	repo.JJ("describe", "-m", "working copy")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "advance-me")
	moveDown(t, session, ctx)
	focusTextOnRow(t, session, ctx, "advance-me")
	if err := session.SendKey(ghostty.KeyA, "a", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		out := runCommand(t, repo.Path(), repo.Env(), "jj", "log", "--ignore-working-copy", "--no-graph", "--color", "never", "-r", "@", "-T", "bookmarks")
		return strings.Contains(out, "advance-me"), nil
	})
}

func Test_TextObjects_PushesFocusedChange(t *testing.T) {
	t.Parallel()
	repo, remote := newRepoWithFileRemote(t)
	repo.JJ("describe", "-m", "push me")
	output, err := commandOutput(repo.Path(), repo.Env(), "jj", "log", "--no-graph", "-r", "@", "-T", "change_id.short(12)")
	if err != nil {
		t.Fatal(err)
	}
	changeId := strings.TrimSpace(output)

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "push me")
	if err := session.SendKey(ghostty.KeyL, "l", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool {
		return screenContains(screen, "change id")
	}); err != nil {
		t.Fatalf("details did not open: %v", err)
	}
	if err := session.SendKey(ghostty.KeyG, "G", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return remoteHasBranch(t, repo, remote, "push-"+changeId), nil
	})
}

func Test_TextObjects_MovesConflictedBookmark(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("bookmark", "create", "base", "-r", "@-")
	repo.JJ("new", "base", "-m", "left")
	repo.JJ("bookmark", "create", "split", "-r", "@")
	repo.JJ("new", "base", "-m", "right")
	op := strings.TrimSpace(runCommand(t, repo.Path(), repo.Env(), "jj", "op", "log", "--no-graph", "--limit", "1", "-T", "id"))
	repo.JJ("bookmark", "set", "split", "-r", "@", "--allow-backwards")
	repo.JJ("--at-op", op, "bookmark", "set", "split", "-r", "base", "--allow-backwards")
	repo.JJ("new", "description(exact:'left\n')", "description(exact:'right\n')", "-m", "merge")
	merge := bookmarkTarget(t, repo, "@")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "split??")
	moveDown(t, session, ctx)
	focusTextOnRow(t, session, ctx, "split??")
	if err := session.SendKey(ghostty.KeyM, "m", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "<< onto >>") }); err != nil {
		t.Fatalf("move bookmark did not start: %v", err)
	}
	// Up to the merge of both sides.
	if err := session.SendKey(ghostty.KeyK, "k", 0); err != nil {
		t.Fatal(err)
	}
	// Wait for the frame that moves the target before applying.
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "<< onto >>") }); err != nil {
		t.Fatalf("move target did not follow the cursor: %v", err)
	}
	if err := session.SendKey(ghostty.KeyEnter, "", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		// A conflicted bookmark does not resolve to one revision until it moves.
		output, err := commandOutput(repo.Path(), repo.Env(), "jj", "log", "--ignore-working-copy", "--no-graph", "--color", "never", "-r", "split", "-T", "change_id")
		return err == nil && strings.TrimSpace(output) == merge, nil
	})
}

func Test_TextObjects_ResetsCheckedAuthors(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("describe", "-m", "first")
	repo.JJ("metaedit", "--author", "Other <other@example.com>")
	repo.JJ("new", "-m", "second")
	repo.JJ("metaedit", "--author", "Other <other@example.com>")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "other@example.com")
	focusTextOnRow(t, session, ctx, "other@example.com")
	// space checks the author and moves on to the next one
	for i := range 2 {
		if err := session.SendKey(ghostty.KeySpace, " ", 0); err != nil {
			t.Fatal(err)
		}
		if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, fmt.Sprintf("%d checked", i+1)) }); err != nil {
			t.Fatalf("not checked: %v", err)
		}
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "2 checked") }); err != nil {
		t.Fatalf("authors not checked: %v", err)
	}
	if err := session.SendKey(ghostty.KeyR, "r", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		authors := runCommand(t, repo.Path(), repo.Env(), "jj", "log", "--ignore-working-copy", "-r", "@ | @-", "--no-graph", "--color", "never", "-T", `author.email() ++ "\n"`)
		return authors == "pty@example.com\npty@example.com\n", nil
	})
}

func Test_TextObjects_EditsFocusedDescription(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("describe", "-m", "before")
	editor := filepath.Join(t.TempDir(), "editor")
	if err := os.WriteFile(editor, []byte("#!/bin/sh\nprintf 'after\\n' > \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	repo.JJ("config", "set", "--repo", "ui.editor", editor)

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "before")
	focusTextOnRow(t, session, ctx, "before")
	if err := session.SendKey(ghostty.KeyE, "e", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		description := runCommand(t, repo.Path(), repo.Env(), "jj", "log", "--ignore-working-copy", "-r", "@", "--no-graph", "--color", "never", "-T", "description")
		return description == "after\n", nil
	})
}

// newDivergentRepo describes the working copy differently from two operations.
func newDivergentRepo(t *testing.T) *testRepo {
	t.Helper()
	repo := newTestRepo(t)
	op := strings.TrimSpace(runCommand(t, repo.Path(), repo.Env(), "jj", "op", "log", "-n", "1", "--no-graph", "--color", "never", "-T", "id.short()"))
	repo.JJ("describe", "-m", "experiment one")
	repo.JJ("--at-op", op, "--ignore-working-copy", "describe", "-m", "experiment two")
	return repo
}

func divergentCount(t *testing.T, repo *testRepo) int {
	out := runCommand(t, repo.Path(), repo.Env(), "jj", "log", "--ignore-working-copy", "-r", "divergent()", "--no-graph", "--color", "never", "-T", `"divergent-copy\n"`)
	return strings.Count(out, "divergent-copy")
}

func Test_TextObjects_AbandonsFocusedDivergentCopy(t *testing.T) {
	t.Parallel()
	repo := newDivergentRepo(t)
	if n := divergentCount(t, repo); n != 2 {
		t.Fatalf("want 2 divergent copies, got %d", n)
	}

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "(divergent)")
	focusTextOnRow(t, session, ctx, "(divergent)")
	if err := session.SendKey(ghostty.KeyX, "x", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return divergentCount(t, repo) == 0, nil
	})
}

func Test_TextObjects_GivesFocusedDivergentCopyANewChangeId(t *testing.T) {
	t.Parallel()
	repo := newDivergentRepo(t)
	if n := divergentCount(t, repo); n != 2 {
		t.Fatalf("want 2 divergent copies, got %d", n)
	}

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "(divergent)")
	focusTextOnRow(t, session, ctx, "(divergent)")
	if err := session.SendKey(ghostty.KeyR, "r", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return divergentCount(t, repo) == 0, nil
	})
}

func Test_TextObjects_PushesCheckedRevisions(t *testing.T) {
	t.Parallel()
	repo, remote := newRepoWithFileRemote(t)
	repo.JJ("describe", "-m", "push one")
	repo.JJ("new", "-m", "push two")
	changeId := func(rev string) string {
		return strings.TrimSpace(runCommand(t, repo.Path(), repo.Env(), "jj", "log", "--ignore-working-copy", "--no-graph", "--color", "never", "-r", rev, "-T", "change_id.short(12)"))
	}

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "push two")
	// space checks the revision and moves down
	for i := range 2 {
		if err := session.SendKey(ghostty.KeySpace, " ", 0); err != nil {
			t.Fatal(err)
		}
		if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, fmt.Sprintf("%d checked", i+1)) }); err != nil {
			t.Fatalf("not checked: %v", err)
		}
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "2 checked") }); err != nil {
		t.Fatalf("revisions not checked: %v", err)
	}
	// the focused change id does not matter once revisions are checked
	for _, key := range []string{"i", "i"} {
		if err := session.SendKey(ghostty.KeyI, key, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "force rewrite") }); err != nil {
		t.Fatalf("change id not focused: %v", err)
	}
	if err := session.SendKey(ghostty.KeyG, "G", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return remoteHasBranch(t, repo, remote, "push-"+changeId("@")) && remoteHasBranch(t, repo, remote, "push-"+changeId("@-")), nil
	})
}

func Test_TextObjects_ShowsAllDivergentCopies(t *testing.T) {
	t.Parallel()
	repo := newDivergentRepo(t)

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "(divergent)")
	focusTextOnRow(t, session, ctx, "(divergent)")
	if err := session.SendKey(ghostty.KeyS, "s", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "revset: change_id(") }); err != nil {
		t.Fatalf("revset was not limited to the divergent change: %v", err)
	}
}

func Test_TextObjects_ShowsAllElidedRevisions(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t).
		Append("README.md", "second commit\n").
		Commit("second").
		Bookmark("main", "@-")
	writeJJUIConfig(t, repo.Env(), "[revisions]\nrevset = \"bookmarks() | @ | immutable_heads()\"\n")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "elided revisions")
	if err := session.SendKey(ghostty.KeyJ, "j", 0); err != nil {
		t.Fatal(err)
	}
	if err := session.SendKey(ghostty.KeyI, "i", 0); err != nil {
		t.Fatal(err)
	}
	if err := session.SendKey(ghostty.KeyE, "e", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "show all elided") }); err != nil {
		t.Fatalf("elided marker not focused: %v", err)
	}
	if err := session.SendKey(ghostty.KeyS, "s", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "| connected(") }); err != nil {
		t.Fatalf("revset was not widened to the elided revisions: %v", err)
	}
}

const describeObjectAction = `
[[actions]]
name = "describe-object"
lua = '''
local o = context.object()
local text = o.kind .. "|" .. o.value .. "|" .. tostring(o.all) .. "|" .. tostring(o.local_only) .. "|" .. tostring(o.change_id ~= nil)
for _, r in ipairs(o.remotes or {}) do
  text = text .. "|" .. r.name .. "=" .. tostring(r.tracked)
end
flash(text)
'''

[[bindings]]
action = "describe-object"
key = "Y"
scope = "revisions"

[[bindings]]
action = "describe-object"
key = "Y"
scope = "revset.bookmarks.remotes"
`

func Test_TextObjects_LuaSeesBookmarkRemotes(t *testing.T) {
	t.Parallel()
	repo, _ := newRepoWithFileRemote(t)
	repo.JJ("bookmark", "create", "shipped", "-r", "@-")
	repo.JJ("bookmark", "track", "shipped", "--remote", "origin")
	repo.JJ("git", "push", "--bookmark", "shipped")
	writeJJUIConfig(t, repo.Env(), describeObjectAction)

	h := &Harness{t: t, repo: repo, bin: jjuiBinary(t)}
	h.Start("shipped")
	h.Key("j")
	h.Key("i")
	h.Key("b")
	h.Key("Y")
	h.WaitText("bookmark|shipped|nil|nil|true|origin=true")
	h.Quit()
}

func Test_TextObjects_LuaSeesFocusedRemote(t *testing.T) {
	t.Parallel()
	repo, _ := newRepoWithFileRemote(t)
	repo.JJ("bookmark", "create", "shipped", "-r", "@-")
	repo.JJ("bookmark", "track", "shipped", "--remote", "origin")
	repo.JJ("git", "push", "--bookmark", "shipped")
	writeJJUIConfig(t, repo.Env(), describeObjectAction)

	h := &Harness{t: t, repo: repo, bin: jjuiBinary(t)}
	h.Start("shipped")
	h.Key("g")
	h.WaitText("next remote")
	h.Key("Y")
	h.WaitText("remote|all|true|nil|false")
	h.Key("l")
	h.Key("Y")
	h.WaitText("remote|local|nil|true|false")
	h.Key("l")
	h.Key("Y")
	h.WaitText("remote|origin|nil|nil|false")
	h.Quit()
}

func checkTwoBookmarks(t *testing.T, repo *testRepo) (*ptySession, context.Context) {
	t.Helper()
	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "first-mark")
	focusTextOnRow(t, session, ctx, "second-mark")
	// space checks the bookmark and moves to the next one
	for i := range 2 {
		if err := session.SendKey(ghostty.KeySpace, " ", 0); err != nil {
			t.Fatal(err)
		}
		if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, fmt.Sprintf("%d checked", i+1)) }); err != nil {
			t.Fatalf("bookmark not checked: %v", err)
		}
	}
	return session, ctx
}

func Test_TextObjects_PushesCheckedBookmarks(t *testing.T) {
	t.Parallel()
	repo, remote := newRepoWithFileRemote(t)
	repo.JJ("describe", "-m", "first")
	repo.JJ("bookmark", "create", "first-mark", "-r", "@")
	repo.JJ("new", "-m", "second")
	repo.JJ("bookmark", "create", "second-mark", "-r", "@")
	repo.JJ("bookmark", "track", "first-mark", "second-mark", "--remote", "origin")

	session, ctx := checkTwoBookmarks(t, repo)
	if err := session.SendKey(ghostty.KeyG, "G", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return remoteHasBranch(t, repo, remote, "first-mark") && remoteHasBranch(t, repo, remote, "second-mark"), nil
	})
}

func Test_TextObjects_DeletesCheckedBookmarks(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	repo.JJ("describe", "-m", "first")
	repo.JJ("bookmark", "create", "first-mark", "-r", "@")
	repo.JJ("new", "-m", "second")
	repo.JJ("bookmark", "create", "second-mark", "-r", "@")

	session, ctx := checkTwoBookmarks(t, repo)
	if err := session.SendKey(ghostty.KeyX, "x", 0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return !bookmarkExists(t, repo.Path(), repo.Env(), "first-mark") && !bookmarkExists(t, repo.Path(), repo.Env(), "second-mark"), nil
	})
}

func Test_TextObjects_PushesBookmarkToItsTrackedRemote(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	root := filepath.Dir(repo.Path())
	gh := filepath.Join(root, "gh.git")
	up := filepath.Join(root, "up.git")
	runCommand(t, root, repo.Env(), "git", "init", "--bare", gh)
	runCommand(t, root, repo.Env(), "git", "init", "--bare", up)
	repo.JJ("git", "remote", "add", "gh", gh)
	repo.JJ("git", "remote", "add", "up", up)
	repo.JJ("describe", "-m", "to push")
	repo.JJ("bookmark", "create", "pushme", "-r", "@")
	repo.JJ("bookmark", "track", "pushme", "--remote", "gh")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "pushme")
	focusTextOnRow(t, session, ctx, "pushme")
	if err := session.SendKey(ghostty.KeyG, "G", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return remoteHasBranch(t, repo, gh, "pushme"), nil
	})
	if remoteHasBranch(t, repo, up, "pushme") {
		t.Fatalf("pushed to an untracked remote\n%s", session.RawOutput())
	}
}
