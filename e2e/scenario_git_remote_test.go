//go:build e2e

package main

import (
	"path/filepath"
	"strings"
	"testing"

	ghostty "go.mitchellh.com/libghostty"
)

func Test_Git_GOpensTheRemotesAndPushes(t *testing.T) {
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
	send(ghostty.KeyG, "g")
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "fetch tracked") }); err != nil {
		t.Fatalf("g did not focus the remotes: %v", err)
	}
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

func Test_Git_PushesTrackedAndDeletedToAllRemotes(t *testing.T) {
	t.Parallel()
	repo, origin := newRepoWithFileRemote(t)
	root := filepath.Dir(repo.Path())
	backup := filepath.Join(root, "backup.git")
	runCommand(t, root, repo.Env(), "git", "init", "--bare", backup)
	repo.JJ("git", "remote", "add", "backup", backup)
	repo.JJ("bookmark", "create", "kept", "gone", "-r", "@-")
	repo.JJ("git", "push", "--remote", "*", "--bookmark", "kept", "--bookmark", "gone")
	repo.JJ("bookmark", "set", "kept", "-r", "@", "--allow-backwards")
	repo.JJ("describe", "-m", "moved")
	repo.JJ("bookmark", "delete", "gone")

	session, ctx := startJJUITestWithRepo(t, jjuiBinary(t), repo, "moved")
	if err := session.SendKey(ghostty.KeyG, "g", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := session.WaitForScreen(ctx, func(screen []string) bool { return screenContains(screen, "fetch tracked") }); err != nil {
		t.Fatalf("g did not focus the remotes: %v", err)
	}
	if err := session.SendKey(ghostty.KeyP, "P", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	moved := func(remote string) bool {
		out := runCommand(t, root, repo.Env(), "git", "-C", remote, "log", "-1", "--format=%s", "kept")
		return strings.TrimSpace(out) == "moved"
	}
	waitFor(t, ctx, func() (bool, error) { return moved(origin) && moved(backup), nil })
	if err := session.SendKey(ghostty.KeyD, "D", ghostty.ModShift); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ctx, func() (bool, error) {
		return !remoteHasBranch(t, repo, origin, "gone") && !remoteHasBranch(t, repo, backup, "gone"), nil
	})
}
