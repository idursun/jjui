//go:build e2e

package main

import (
	"strings"
	"testing"

	ghostty "go.mitchellh.com/libghostty"
)

// jj colours each graph lane by its `graph lineN` label. The lanes keep their
// colours on the lines jjui adds below a revision, here the inline describe
// editor's.
func Test_Revisions_ExtendedGraphKeepsLaneColors(t *testing.T) {
	t.Parallel()
	repo := newTestRepo(t)
	runCommand(t, repo.Path(), repo.Env(), "jj", "config", "set", "--user", `colors."graph line0"`, "#ff0000")
	runCommand(t, repo.Path(), repo.Env(), "jj", "config", "set", "--user", `colors."graph line1"`, "#0000ff")
	repo.JJ("bookmark", "create", "base", "-r", "@-")
	repo.JJ("describe", "-m", "lane a")
	repo.JJ("bookmark", "create", "a", "-r", "@")
	repo.JJ("new", "base", "-m", "lane b\n\nsecond line\nthird line")
	repo.JJ("bookmark", "create", "b", "-r", "@")
	repo.JJ("new", "a", "b", "-m", "merge")
	repo.JJ("new", "a", "-m", "on a")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "lane b")
	// @, the merge, then b: drawn as `│ ○` with lane 0 left of b's lane 1.
	moveDown(t, session, ctx)
	moveDown(t, session, ctx)
	if err := session.SendKey(ghostty.KeyEnter, "", 0); err != nil {
		t.Fatal(err)
	}

	red := ghostty.ColorRGB{R: 0xff}
	blue := ghostty.ColorRGB{B: 0xff}
	lanesKeepColors := func(row []screenCell) bool {
		var lanes []screenCell
		for _, cell := range row {
			if cell.Text == "│" {
				lanes = append(lanes, cell)
			}
		}
		return len(lanes) >= 2 &&
			lanes[0].Style.HasForeground && lanes[0].Style.Foreground == red &&
			lanes[1].Style.HasForeground && lanes[1].Style.Foreground == blue
	}
	var last styledScreen
	_, err := session.WaitForStyledScreen(ctx, func(screen styledScreen) bool {
		last = screen
		// The editor's lines below its first are drawn with the extended gutter.
		extended := 0
		for _, row := range screen {
			text := rowText(row)
			if strings.Contains(text, "second line") || strings.Contains(text, "third line") {
				if !lanesKeepColors(row) {
					return false
				}
				extended++
			}
		}
		return extended == 2
	})
	if err != nil {
		t.Fatalf("extended graph lanes lost their colours: %v\n%s", err, formatStyledScreen(last))
	}
}

func rowText(row []screenCell) string {
	var sb strings.Builder
	for _, cell := range row {
		sb.WriteString(cell.Text)
	}
	return sb.String()
}
