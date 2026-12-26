//go:build e2e

package main

import (
	"strings"
	"testing"
)

// older sits between newer and its parent, so jumping differs from moving by a row.
func Test_Revisions_JumpToParentAndChildInsideOperation(t *testing.T) {
	t.Parallel()
	h := NewHarness(t)
	h.repo.
		Append("README.md", "older\n").
		Commit("older").
		New("@--").
		Write("other.txt", "newer\n").
		Commit("newer")

	h.Start("older")
	h.WaitTextInOrder("newer", "older", "initial")

	h.Key("j")
	h.Key("r")
	waitForOntoTarget(h, "newer")
	h.Key("J")
	waitForOntoTarget(h, "initial")
	h.Key("K")
	waitForOntoTarget(h, "newer")

	h.Key("Escape")
	h.WaitNoText("<< onto >>")
	h.Quit()
}

// The onto marker has its own row above the target's header and description.
func waitForOntoTarget(h *Harness, description string) {
	h.t.Helper()
	_, err := h.session.WaitForScreen(h.ctx, func(screen []string) bool {
		row := screenRowIndexContaining(screen, description)
		return row >= 2 && strings.Contains(screen[row-2], "<< onto >>")
	})
	if err != nil {
		h.t.Fatalf("waiting for the onto marker on %q: %v", description, err)
	}
}
