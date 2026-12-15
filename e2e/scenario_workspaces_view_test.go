//go:build e2e

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func startWorkspacesView(t *testing.T) *Harness {
	t.Helper()
	h := NewHarness(t)
	h.repo.JJ("describe", "-m", "main work")
	h.repo.JJ("bookmark", "create", "feature", "-r", "@")
	h.repo.JJ("new", "-m", "default top")
	h.repo.JJ("workspace", "add", "--name", "side", "-r", "root()", filepath.Join(t.TempDir(), "side"))
	h.Start("main work")
	h.Key("w")
	h.WaitNoText("main work")
	h.WaitText("default@")
	h.WaitText("side@")
	return h
}

func Test_WorkspacesView_EscRestoresThePreviousRevset(t *testing.T) {
	t.Parallel()
	h := startWorkspacesView(t)
	h.Key("w")
	h.WaitText("working_copies()")
	h.Key("Escape")
	h.WaitText("main work")
	h.WaitNoText("working_copies()")
	h.Quit()
}

// Esc leaves the workspaces view with the revision focused, not a workspace.
func Test_WorkspacesView_EscFocusesTheRevision(t *testing.T) {
	t.Parallel()
	h := startWorkspacesView(t)
	h.WaitMode("workspace")
	h.Key("Escape")
	h.WaitText("main work")
	h.WaitStableMode("revisions")
	h.Quit()
}

// Going between the two views keeps the revset from before the first one.
func Test_WorkspacesView_EscAfterBookmarksRestoresTheLog(t *testing.T) {
	t.Parallel()
	h := startWorkspacesView(t)
	h.Key("b")
	h.WaitText("filter:")
	h.WaitNoText("working_copies()")
	h.Key("w")
	h.WaitNoText("filter:")
	h.WaitText("working_copies()")
	h.Key("Escape")
	h.WaitText("default top")
	h.WaitText("main work")
	h.Quit()
}

func Test_WorkspacesView_SwitchReturnsToTheLogOnTheNewWorkingCopy(t *testing.T) {
	t.Parallel()
	h := startWorkspacesView(t)
	screen := h.WaitText("side@")
	if screenRowIndexContaining(screen, "side@") > screenRowIndexContaining(screen, "default@") {
		h.Key("j")
	}
	h.WaitText("switch")
	h.Key("s")
	h.WaitText("main work")
	if _, err := h.session.WaitForScreen(h.ctx, func(screen []string) bool {
		row := screenRowIndexContaining(screen, "side@")
		return row >= 0 && strings.HasPrefix(strings.TrimSpace(screen[row]), "@")
	}); err != nil {
		t.Fatalf("the log did not switch to the side workspace: %v", err)
	}
	// Describing edits the selected revision, so it shows where the cursor is.
	h.Key("Enter")
	h.Text("typed here")
	h.Key("ctrl+s")
	waitFor(t, h.ctx, func() (bool, error) {
		out := runCommand(t, h.Repo(), h.Env(), "jj", "log", "--ignore-working-copy", "--no-graph", "-r", "side@", "-T", "description")
		return strings.Contains(out, "typed here"), nil
	})
}

func Test_WorkspacesView_SingleWorkspaceKeepsTheLog(t *testing.T) {
	t.Parallel()
	h := NewHarness(t)
	h.repo.JJ("describe", "-m", "main work")
	h.Start("main work")
	h.Key("w")
	h.WaitText("Only one workspace")
	h.WaitText("main work")
	h.WaitNoText("working_copies()")
}

// Esc returns to the revision the view was opened from, even after moving to
// another workspace.
func Test_WorkspacesView_EscReturnsToTheOrigin(t *testing.T) {
	t.Parallel()
	h := NewHarness(t)
	h.repo.JJ("describe", "-m", "main work")
	h.repo.JJ("new", "-m", "default top")
	h.repo.JJ("workspace", "add", "--name", "side", "-r", "root()", filepath.Join(t.TempDir(), "side"))
	h.Start("main work")
	h.Key("j")
	h.Key("w")
	h.WaitNoText("main work")
	h.WaitText("side@")
	h.Key("j")
	h.Key("Escape")
	h.WaitText("main work")
	h.WaitNoText("working_copies()")
	h.Key("B")
	h.Text("here")
	h.WaitText("here")
	h.Key("Enter")
	waitFor(t, h.ctx, func() (bool, error) {
		return bookmarkExists(t, h.Repo(), h.Env(), "here"), nil
	})
	out := runCommand(t, h.Repo(), h.Env(), "jj", "log", "-r", "here", "--no-graph", "-T", "description")
	if !strings.Contains(out, "main work") {
		t.Fatalf("esc left the cursor on %q, want the revision the view was opened from", out)
	}
	h.Quit()
}
