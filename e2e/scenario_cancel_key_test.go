//go:build e2e

package main

import (
	"testing"
)

// esc backs out of every view one step at a time. Each case pins what one
// press does, so a single rebound cancel key can be checked against it.

func startCancelKeyRepo(t *testing.T, config string) *Harness {
	t.Helper()
	h := NewHarness(t)
	if config != "" {
		h.WriteConfigTOML(config)
	}
	h.repo.Write("cancel.txt", "cancel-line\n").Commit("cancel key target")
	h.Start("cancel key target")
	h.Key("j")
	h.WaitStableMode("revisions")
	return h
}

func cancelKeyCases(cancel string) map[string]func(h *Harness) {
	return map[string]func(h *Harness){
		"rebase": func(h *Harness) {
			h.Key("r")
			h.WaitMode("rebase")
			h.Key(cancel)
			h.WaitStableMode("revisions")
		},
		"change object": func(h *Harness) {
			h.Key("l")
			h.WaitMode("change")
			h.Key(cancel)
			h.WaitStableMode("revisions")
		},
		"details then filter": func(h *Harness) {
			h.Key("l")
			h.WaitMode("change")
			h.Key("j")
			h.WaitMode("details")
			h.Key("/")
			h.WaitText("enter")
			h.Text("cancel")
			h.Key(cancel)
			h.WaitStableMode("details")
			h.Key(cancel)
			h.WaitStableMode("revisions")
		},
		"revisions quick search": func(h *Harness) {
			h.Key("/")
			h.WaitText("enter")
			h.Text("cancel key")
			h.Key("Enter")
			h.WaitText(`" prev`)
			h.Key(cancel)
			h.WaitNoText(`" prev`)
			h.WaitStableMode("revisions")
		},
		"oplog": func(h *Harness) {
			h.Key("o")
			h.WaitMode("oplog")
			h.Key(cancel)
			h.WaitStableMode("revisions")
		},
		"file view": func(h *Harness) {
			h.Key("ctrl+t")
			h.WaitText("file:")
			h.Key(cancel)
			h.WaitStableMode("revisions")
		},
		"diff": func(h *Harness) {
			h.Key("d")
			h.WaitMode("diff")
			h.Key(cancel)
			h.WaitStableMode("revisions")
		},
		"command history": func(h *Harness) {
			h.Key("W")
			h.WaitMode("command")
			h.Key(cancel)
			h.WaitStableMode("revisions")
		},
		"help": func(h *Harness) {
			h.Key("F1")
			h.WaitText("Revisions")
			h.Key(cancel)
			h.WaitNoText("Navigation")
			h.WaitStableMode("revisions")
		},
	}
}

func Test_CancelKey_EscBacksOutOfEachView(t *testing.T) {
	t.Parallel()
	for name, run := range cancelKeyCases("Escape") {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := startCancelKeyRepo(t, "")
			run(h)
			h.Quit()
		})
	}
}

// One binding moves cancel for every view, and inner scopes still take it.
func Test_CancelKey_ReboundKeyBacksOutOfEachView(t *testing.T) {
	t.Parallel()
	const config = `
[[bindings]]
key = "ctrl+g"
action = "ui.cancel"
scope = "ui"
`
	for name, run := range cancelKeyCases("ctrl+g") {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := startCancelKeyRepo(t, config)
			run(h)
			h.Quit()
		})
	}
}
