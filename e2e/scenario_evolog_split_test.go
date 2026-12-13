//go:build e2e

package main

import (
	"strings"
	"testing"
)

func splitQuery(t *testing.T, h *Harness, revset, template string) string {
	t.Helper()
	return runCommand(t, h.Repo(), h.Env(), "jj", "log", "--ignore-working-copy", "--no-graph", "--color", "never", "-r", revset, "-T", template)
}

// splitAtPrevious splits the working copy at the evolog entry below the current one.
func splitAtPrevious(t *testing.T, h *Harness) {
	t.Helper()
	h.Start("@")
	h.Key("v")
	h.WaitText("(hidden)")
	h.Key("j")
	h.Key("s")
	h.WaitNoText("(hidden)")
}

// duplicate re-applies the merge's own changes, which undoes the resolution in
// the split off commit unless its files are taken from the merge.
func TestScenarioEvologSplitResolvedMerge(t *testing.T) {
	t.Parallel()
	h := NewHarness(t)
	h.repo.Write("f.txt", "base\n").Commit("base").
		Write("f.txt", "left\n").JJ("describe", "-m", "left").Bookmark("left", "@").
		New("@-").Write("f.txt", "right\n").JJ("describe", "-m", "right").Bookmark("right", "@").
		New("left", "right").JJ("describe", "-m", "merge\n\nresolved by hand").
		Write("f.txt", "resolved\n").JJ("bookmark", "create", "merge", "-r", "@").
		New().Write("child.txt", "child\n").JJ("describe", "-m", "child").JJ("edit", "merge")
	h.repo.Write("accidental.txt", "oops\n").JJ("status")
	before := splitQuery(t, h, "@", "commit_id")
	childBefore := splitQuery(t, h, "@+", "commit_id")

	splitAtPrevious(t, h)

	if got := splitQuery(t, h, "conflicts()", `description.first_line() ++ "\n"`); got != "" {
		t.Fatalf("split created conflicts in: %q", got)
	}
	if got := runCommand(t, h.Repo(), h.Env(), "jj", "diff", "--summary", "-r", "@+"); got != "A accidental.txt\n" {
		t.Fatalf("split off commit should only hold the accidental change, got:\n%s", got)
	}
	if got := runCommand(t, h.Repo(), h.Env(), "jj", "diff", "--summary", "--from", before, "--to", "@+"); got != "" {
		t.Fatalf("split off commit should have the content from before the split, got:\n%s", got)
	}
	if got := runCommand(t, h.Repo(), h.Env(), "jj", "file", "show", "-r", "merge", "f.txt"); got != "resolved\n" {
		t.Fatalf("merge lost its resolution: %q", got)
	}
	if got := runCommand(t, h.Repo(), h.Env(), "jj", "diff", "--summary", "--from", childBefore, "--to", "@++"); got != "" {
		t.Fatalf("split changed the content of the merge's child:\n%s", got)
	}
	if got := splitQuery(t, h, "@+", "description"); strings.TrimSpace(got) != "merge\n\nresolved by hand" {
		t.Fatalf("split off commit should keep the description, got %q", got)
	}
}
