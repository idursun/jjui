//go:build e2e

package main

import (
	"testing"
)

// p and shift+p toggle and move the preview from every primary view that
// hosts it, and not from views drawn over the primary view.

func startPreviewToggleRepo(t *testing.T) *Harness {
	t.Helper()
	h := NewHarness(t)
	h.repo.Write("toggle.txt", "toggle-line\n").Commit("preview toggle target")
	h.Start("preview toggle target")
	h.Key("j")
	h.WaitStablePreviewAtBottom(false)
	return h
}

func (h *Harness) WaitStablePreviewAtBottom(atBottom bool) []string {
	h.t.Helper()
	screen, err := h.session.WaitForStableScreen(h.ctx, 3, func(screen []string) bool {
		return hasHorizontalPreviewSeparator(screen) == atBottom
	})
	if err != nil {
		h.t.Fatalf("waiting for preview at bottom = %v: %v", atBottom, err)
	}
	return screen
}

func assertPreviewToggles(h *Harness, mode string) {
	h.t.Helper()
	h.Key("P")
	h.WaitStablePreviewAtBottom(true)
	h.WaitStableMode(mode)
	h.Key("p")
	h.WaitStablePreviewAtBottom(false)
	h.WaitStableMode(mode)
}

func Test_PreviewToggle_FromRevisions(t *testing.T) {
	t.Parallel()
	h := startPreviewToggleRepo(t)

	assertPreviewToggles(h, "revisions")
	h.Quit()
}

func Test_PreviewToggle_FromDetails(t *testing.T) {
	t.Parallel()
	h := startPreviewToggleRepo(t)

	h.Key("l")
	h.WaitMode("change")
	h.Key("j")
	h.WaitMode("details")
	assertPreviewToggles(h, "details")
	h.Quit()
}

func Test_PreviewToggle_FromEvolog(t *testing.T) {
	t.Parallel()
	h := startPreviewToggleRepo(t)

	h.Key("v")
	h.WaitMode("evolog")
	assertPreviewToggles(h, "evolog")
	h.Quit()
}

func Test_PreviewToggle_FromOplog(t *testing.T) {
	t.Parallel()
	h := startPreviewToggleRepo(t)

	h.Key("o")
	h.WaitMode("oplog")
	assertPreviewToggles(h, "oplog")
	h.Quit()
}

func Test_PreviewToggle_FromFileView(t *testing.T) {
	t.Parallel()
	h := startPreviewToggleRepo(t)

	h.Key("ctrl+t")
	h.WaitText("file:")
	h.Text("toggle.txt")
	h.WaitTextInOrder("file: toggle.txt", "toggle.txt")
	h.Key("Enter")
	h.WaitText("toggle-line")
	mode := statusMode(h.WaitStablePreviewAtBottom(false))
	assertPreviewToggles(h, mode)
	h.Quit()
}

func Test_PreviewToggle_DoesNotReachPreviewUnderDiff(t *testing.T) {
	t.Parallel()
	h := startPreviewToggleRepo(t)

	h.Key("d")
	h.WaitMode("diff")
	h.Key("P")
	h.WaitStableMode("diff")
	h.Key("Escape")
	h.WaitMode("revisions")
	h.WaitStablePreviewAtBottom(false)
	h.Quit()
}

func Test_PreviewToggle_FromRebase(t *testing.T) {
	t.Parallel()
	h := startPreviewToggleRepo(t)

	h.Key("r")
	h.WaitMode("rebase")
	assertPreviewToggles(h, "rebase")
	h.Key("Escape")
	h.WaitMode("revisions")
	h.Quit()
}
