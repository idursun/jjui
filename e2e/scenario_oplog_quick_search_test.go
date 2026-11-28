//go:build e2e

package main

import (
	"testing"
)

func Test_OplogQuickSearch_OpensFromOplog(t *testing.T) {
	t.Parallel()
	h := NewHarness(t)
	h.repo.Write("a.txt", "one\n").Commit("oplog search target")
	h.Start("oplog search target")

	h.Key("o")
	h.WaitMode("oplog")
	h.Key("/")
	h.WaitText("enter apply")
	h.Text("search target")
	h.Key("Enter")
	h.WaitText("esc clear")
	h.Key("Escape")
	h.WaitNoText("esc clear")
	h.WaitStableMode("oplog")
	h.Quit()
}
