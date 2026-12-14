package revisions

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/operations/bookmark"
	"github.com/idursun/jjui/internal/ui/operations/workspace"
)

func (m *Model) renameFocusedBookmark() tea.Cmd {
	obj := m.focusedTextObject()
	if obj == nil || obj.Kind != textObjectBookmark {
		return nil
	}
	if obj.Remote != "" {
		return intents.Invoke(intents.AddMessage{Text: "Only local bookmarks can be renamed"})
	}
	return m.setBaseOperation(bookmark.NewRenameBookmarkOperation(m.context, m.SelectedRevision().GetChangeId(), obj.Value))
}

// localBookmarkNames lists the local bookmarks among targets, or returns a
// message when there are none.
func localBookmarkNames(targets []textObject, action string) ([]string, tea.Cmd) {
	var names []string
	for _, target := range targets {
		if target.Remote == "" && !slices.Contains(names, target.Value) {
			names = append(names, target.Value)
		}
	}
	if len(names) == 0 {
		return nil, intents.Invoke(intents.AddMessage{Text: "Only local bookmarks can be " + action})
	}
	return names, nil
}

func (m *Model) moveBookmarks() tea.Cmd {
	targets := m.refTargets(textObjectBookmark)
	if len(targets) == 0 {
		return nil
	}
	names, cmd := localBookmarkNames(targets, "moved")
	if cmd != nil {
		return cmd
	}
	// Leaving the bookmarks view brings back the revset to pick a target from.
	return tea.Batch(
		m.setBaseOperation(bookmark.NewMoveBookmarkOperation(m.context, names, m.SelectedRevision())),
		intents.Invoke(intents.RevsetBookmarksExit{}),
	)
}

type loadedRef struct {
	textObject
	commit *jj.Commit
}

// checkedRefRows finds the checked bookmarks and tags on loaded rows. A
// conflicted ref has one entry per revision.
func (m *Model) checkedRefRows() map[checkedObject][]loadedRef {
	found := make(map[checkedObject][]loadedRef)
	isRef := func(kind string) bool { return kind == textObjectBookmark || kind == textObjectTag }
	if !slices.ContainsFunc(m.checked, func(c checkedObject) bool { return isRef(c.kind) }) {
		return found
	}
	// Commits record only whether they have bookmarks, so rows are always parsed for tags.
	tagsChecked := slices.ContainsFunc(m.checked, func(c checkedObject) bool { return c.kind == textObjectTag })
	for _, row := range m.rows {
		// Bindings query this on every render, so skip parsing rows without bookmarks.
		if row.Commit == nil || !row.Commit.HasBookmarks && !tagsChecked {
			continue
		}
		for _, o := range textObjectsForRow(row) {
			if !isRef(o.Kind) {
				continue
			}
			if key := checkedRef(o.Kind, o.Value, o.Remote); slices.Contains(m.checked, key) {
				found[key] = append(found[key], loadedRef{o, row.Commit})
			}
		}
	}
	return found
}

// refTargets returns what an action on bookmarks or tags of the given kind
// applies to: the checked ones, or the focused one when none are checked.
func (m *Model) refTargets(kind string) []textObject {
	obj := m.focusedTextObject()
	if obj == nil || obj.Kind != kind {
		return nil
	}
	var targets []textObject
	found := m.checkedRefRows()
	for _, object := range m.checked {
		if rows := found[object]; len(rows) > 0 {
			targets = append(targets, rows[0].textObject)
		}
	}
	if len(targets) == 0 {
		return []textObject{*obj}
	}
	return targets
}

func (m *Model) runRefCommands(commands []jj.CommandArgs) tea.Cmd {
	next := tea.Cmd(common.Refresh)
	for _, command := range slices.Backward(commands) {
		next = m.context.RunCommand(command, next)
	}
	return next
}

func (m *Model) listAllRefs(kind string) ([]jj.Bookmark, tea.Cmd) {
	list := jj.BookmarkListAll()
	if kind == textObjectTag {
		list = jj.TagListAll()
	}
	output, err := m.context.RunCommandImmediate(list)
	if err != nil {
		return nil, intents.Invoke(intents.AddMessage{Text: "Could not list " + kind + "s", Err: err})
	}
	return jj.ParseBookmarkListOutput(string(output)), nil
}

// trackRefs tracks or untracks remote bookmarks or tags, or local ones against
// the default remote. Refs already in that state are skipped.
func (m *Model) trackRefs(kind string, track bool) tea.Cmd {
	targets := m.refTargets(kind)
	if len(targets) == 0 {
		return nil
	}
	defaultRemote := ""
	if slices.ContainsFunc(targets, func(o textObject) bool { return o.Remote == "" }) {
		// The remote list puts git.default_remote first.
		if output, err := m.context.RunCommandImmediate(jj.GitRemoteList()); err == nil {
			if remotes := jj.ParseRemoteListOutput(string(output)); len(remotes) > 0 {
				defaultRemote = remotes[0]
			}
		}
		if defaultRemote == "" {
			return intents.Invoke(intents.AddMessage{Text: "There is no git remote to track " + targets[0].Value + " on"})
		}
	}
	listing, cmd := m.listAllRefs(kind)
	if cmd != nil {
		return cmd
	}
	trackCommand, untrackCommand := jj.BookmarkTrack, jj.BookmarkUntrack
	if kind == textObjectTag {
		trackCommand, untrackCommand = jj.TagTrack, jj.TagUntrack
	}
	var commands []jj.CommandArgs
	skipped := ""
	for _, target := range targets {
		remote := target.Remote
		if remote == "" {
			remote = defaultRemote
		}
		switch tracked := isRemoteTracked(listing, target.Value, remote); {
		case track && !tracked:
			commands = append(commands, trackCommand(target.Value, remote))
		case !track && tracked:
			commands = append(commands, untrackCommand(target.Value, remote))
		case track:
			skipped = target.Value + "@" + remote + " is already tracked"
		default:
			skipped = target.Value + "@" + remote + " is not tracked"
		}
	}
	if len(commands) == 0 {
		return intents.Invoke(intents.AddMessage{Text: skipped})
	}
	return m.runRefCommands(commands)
}

type refTrackingState struct {
	bookmarks     []jj.Bookmark
	tags          []jj.Bookmark
	defaultRemote string
}

// listing returns the tracking listing of the given kind.
func (s *refTrackingState) listing(kind string) []jj.Bookmark {
	if kind == textObjectTag {
		return s.tags
	}
	return s.bookmarks
}

type refTrackingStateMsg struct {
	state *refTrackingState
	tag   uint64
}

// loadTrackingState lists bookmarks and tags alongside the log because the log output
// does not show the tracking state. A failed listing keeps the previous state.
func (m *Model) loadTrackingState(tag uint64) tea.Cmd {
	return func() tea.Msg {
		output, err := m.context.RunCommandImmediate(jj.BookmarkListAll())
		if err != nil {
			return nil
		}
		tagOutput, err := m.context.RunCommandImmediate(jj.TagListAll())
		if err != nil {
			return nil
		}
		state := &refTrackingState{
			bookmarks: jj.ParseBookmarkListOutput(string(output)),
			tags:      jj.ParseBookmarkListOutput(string(tagOutput)),
		}
		// The remote list puts git.default_remote first.
		if output, err := m.context.RunCommandImmediate(jj.GitRemoteList()); err == nil {
			if remotes := jj.ParseRemoteListOutput(string(output)); len(remotes) > 0 {
				state.defaultRemote = remotes[0]
			}
		}
		return refTrackingStateMsg{state: state, tag: tag}
	}
}

// canChangeTracking reports whether tracking (or untracking) applies to any
// target of the given kind. Both apply until the state is known; neither
// applies to a local ref when there is no remote.
func (m *Model) canChangeTracking(kind string, track bool) bool {
	targets := m.refTargets(kind)
	if len(targets) == 0 {
		return false
	}
	state := m.trackingState
	if state == nil {
		return true
	}
	return slices.ContainsFunc(targets, func(target textObject) bool {
		remote := target.Remote
		if remote == "" {
			remote = state.defaultRemote
		}
		return remote != "" && isRemoteTracked(state.listing(kind), target.Value, remote) != track
	})
}

// refRemotes returns the remotes of the named bookmark or tag, or nil while
// the tracking state is unknown.
func (m *Model) refRemotes(kind, name string) []jj.BookmarkRemote {
	if m.trackingState == nil {
		return nil
	}
	for _, b := range m.trackingState.listing(kind) {
		if b.Name == name {
			return append([]jj.BookmarkRemote{}, b.Remotes...)
		}
	}
	return []jj.BookmarkRemote{}
}

// isRemoteTracked reads a `jj bookmark list` or `jj tag list` listing because
// the log output does not show the tracking state.
func isRemoteTracked(listing []jj.Bookmark, name string, remote string) bool {
	for _, b := range listing {
		if b.Name != name {
			continue
		}
		for _, r := range b.Remotes {
			if r.Remote == remote {
				return r.Tracked
			}
		}
	}
	return false
}

// widenedRevset unions the current revset with extra, or explains why it
// cannot.
func (m *Model) widenedRevset(extra func(current string) string) tea.Cmd {
	current := strings.TrimSpace(m.context.CurrentRevset)
	if current == "" {
		return intents.Invoke(intents.AddMessage{Text: "The revset cannot be widened without an explicit revset"})
	}
	current = "(" + current + ")"
	return common.UpdateRevSet(current + " | " + extra(current))
}

// showElidedBelow adds the revisions hidden between revision and its nearest
// shown ancestors.
func (m *Model) showElidedBelow(revision *jj.Commit) tea.Cmd {
	return m.widenedRevset(func(current string) string {
		return "heads(" + current + " & ::" + revision.CommitId + "-)::" + revision.CommitId
	})
}

// focusedWorkspaceRoot returns the focused workspace and its root directory.
func (m *Model) focusedWorkspaceRoot() (*textObject, string, tea.Cmd) {
	obj := m.focusedTextObject()
	if obj == nil || obj.Kind != textObjectWorkspace {
		return nil, "", nil
	}
	output, err := m.context.RunCommandImmediate(jj.WorkspaceRoot(obj.Value))
	if err != nil {
		return nil, "", intents.Invoke(intents.AddMessage{Text: "Could not find workspace " + obj.Value, Err: err})
	}
	return obj, filepath.Clean(strings.TrimSpace(string(output))), nil
}

func (m *Model) renameFocusedWorkspace() tea.Cmd {
	obj, root, cmd := m.focusedWorkspaceRoot()
	if obj == nil {
		return cmd
	}
	if _, err := os.Stat(root); err != nil {
		return intents.Invoke(intents.AddMessage{Text: "Workspace " + obj.Value + " is missing on disk", Err: err})
	}
	return m.setBaseOperation(workspace.NewRenameWorkspaceOperation(m.context, m.SelectedRevision().GetChangeId(), root, obj.Value))
}

func (m *Model) removeFocusedWorkspace() tea.Cmd {
	obj, root, cmd := m.focusedWorkspaceRoot()
	if obj == nil {
		return cmd
	}
	current, err := m.context.RunCommandImmediate(jj.CurrentWorkspaceRoot())
	if err != nil {
		return intents.Invoke(intents.AddMessage{Text: "Could not find the current workspace", Err: err})
	}
	if root == filepath.Clean(strings.TrimSpace(string(current))) {
		return intents.Invoke(intents.AddMessage{Text: "Switch to another workspace before removing " + obj.Value})
	}
	return m.setBaseOperation(workspace.NewRemoveWorkspaceOperation(m.context, m.SelectedRevision().GetChangeId(), root, obj.Value))
}

func flashText(text string) tea.Cmd {
	return intents.Invoke(intents.AddMessage{Text: text})
}

func flashError(text string) tea.Cmd {
	return intents.Invoke(intents.AddMessage{Text: text, Err: errors.New(text)})
}

// runThenRefresh runs the commands one after another, whether or not they
// succeed, then refreshes.
func (m *Model) runThenRefresh(commands ...jj.CommandArgs) tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(commands)+1)
	for _, command := range commands {
		cmds = append(cmds, m.context.RunCommand(command))
	}
	return tea.Sequence(append(cmds, intents.Invoke(intents.Refresh{}))...)
}

// runNowThenRefresh runs a command synchronously, shows its error, and refreshes.
func (m *Model) runNowThenRefresh(command jj.CommandArgs) tea.Cmd {
	if _, err := m.context.RunCommandImmediate(command); err != nil {
		return tea.Sequence(flashError(err.Error()), intents.Invoke(intents.Refresh{}))
	}
	return intents.Invoke(intents.Refresh{})
}

// revisionFlagsForKind passes the revisions of the checked objects of the
// given kind with -r, or the selected revision when none are checked.
func (m *Model) revisionFlagsForKind(kind string) []string {
	var flags []string
	for _, object := range m.checkedObjectItems() {
		if object.ObjectKind == kind && object.ChangeId != "" {
			flags = append(flags, "-r", object.ChangeId)
		}
	}
	if len(flags) == 0 {
		if rev := m.SelectedRevision(); rev != nil {
			flags = append(flags, "-r", rev.GetChangeId())
		}
	}
	return flags
}

func (m *Model) resetAuthors() tea.Cmd {
	return m.runThenRefresh(append(jj.CommandArgs{"metaedit", "--update-author"}, m.revisionFlagsForKind(textObjectAuthor)...))
}

func (m *Model) resetTimestamps() tea.Cmd {
	return m.runThenRefresh(append(jj.CommandArgs{"metaedit", "--update-author-timestamp"}, m.revisionFlagsForKind(textObjectTimestamp)...))
}

func (m *Model) editDescriptions() tea.Cmd {
	args := append(jj.CommandArgs{"describe", "--editor"}, m.revisionFlagsForKind(textObjectDescription)...)
	return tea.Sequence(m.context.RunInteractiveCommand(args, nil), intents.Invoke(intents.Refresh{}))
}

// pushChanges pushes the revisions of the checked objects other than files,
// or the selected revision when none are checked.
func (m *Model) pushChanges(options []string) tea.Cmd {
	var changeIds []string
	for _, object := range m.checkedObjectItems() {
		if object.ObjectKind != textObjectFile && object.ChangeId != "" && !slices.Contains(changeIds, object.ChangeId) {
			changeIds = append(changeIds, object.ChangeId)
		}
	}
	if len(changeIds) == 0 {
		if rev := m.SelectedRevision(); rev != nil {
			changeIds = append(changeIds, rev.GetChangeId())
		}
	}
	args := jj.GitPush()
	for _, changeId := range changeIds {
		args = append(args, "--change", changeId)
	}
	return m.runThenRefresh(append(args, pushOptions(options)...))
}

// selectedCommitThenRefresh runs a command on the selected commit.
func (m *Model) selectedCommitThenRefresh(command func(commitId string) jj.CommandArgs) tea.Cmd {
	rev := m.SelectedRevision()
	if rev == nil {
		return nil
	}
	return m.runThenRefresh(command(rev.CommitId))
}

func (m *Model) showDivergentCopies() tea.Cmd {
	rev := m.SelectedRevision()
	if rev == nil {
		return nil
	}
	changeId, _, _ := strings.Cut(rev.GetChangeId(), "/")
	return intents.Invoke(intents.Set{Value: "change_id(" + changeId + ")"})
}

func (m *Model) showElided() tea.Cmd {
	return m.widenedRevset(func(current string) string { return "connected" + current })
}

func (m *Model) deleteTag() tea.Cmd {
	obj := m.focusedTextObject()
	if obj == nil || obj.Kind != textObjectTag {
		return nil
	}
	if obj.Remote != "" {
		return flashText("Only local tags can be deleted")
	}
	return m.runThenRefresh(jj.CommandArgs{"tag", "delete", jj.ExactStringPattern(obj.Value)})
}

func trackingStateLoading(kind string) tea.Cmd {
	if kind == textObjectTag {
		return flashText("Tag tracking state is still loading")
	}
	return flashText("Bookmark tracking state is still loading")
}

// pushRefs pushes bookmarks or tags with one push per remote, since a push
// takes a single remote. A local ref goes to the one remote it tracks,
// otherwise to jj's default push remote.
func (m *Model) pushRefs(kind string, options []string) tea.Cmd {
	targets := m.refTargets(kind)
	if len(targets) == 0 {
		return nil
	}
	flag := "--bookmark"
	if kind == textObjectTag {
		flag = "--tag"
	}
	var remotes []string
	byRemote := make(map[string]jj.CommandArgs)
	for _, target := range targets {
		remote := target.Remote
		if remote == "" {
			known := m.refRemotes(kind, target.Value)
			if known == nil {
				return trackingStateLoading(kind)
			}
			var tracked []string
			for _, r := range known {
				if r.Tracked {
					tracked = append(tracked, r.Remote)
				}
			}
			if len(tracked) == 1 {
				remote = tracked[0]
			}
		}
		if _, ok := byRemote[remote]; !ok {
			byRemote[remote] = jj.GitPush()
			remotes = append(remotes, remote)
		}
		byRemote[remote] = append(byRemote[remote], flag, jj.ExactStringPattern(target.Value))
	}
	for _, remote := range remotes {
		byRemote[remote] = append(byRemote[remote], pushOptions(options)...)
	}
	return m.runThenRefresh(commandsByRemote(remotes, byRemote)...)
}

// pushOptions turns git push options into -o flags.
func pushOptions(options []string) []string {
	var args []string
	for _, option := range options {
		args = append(args, "-o", option)
	}
	return args
}

// fetchBookmarks fetches with one fetch per remote, since a fetch takes a
// single remote. A local bookmark comes from jj's default fetch remotes.
func (m *Model) fetchBookmarks() tea.Cmd {
	targets := m.refTargets(textObjectBookmark)
	if len(targets) == 0 {
		return nil
	}
	var remotes []string
	byRemote := make(map[string]jj.CommandArgs)
	for _, target := range targets {
		if _, ok := byRemote[target.Remote]; !ok {
			byRemote[target.Remote] = jj.GitFetch()
			remotes = append(remotes, target.Remote)
		}
		byRemote[target.Remote] = append(byRemote[target.Remote], "--branch", jj.ExactStringPattern(target.Value))
	}
	return m.runThenRefresh(commandsByRemote(remotes, byRemote)...)
}

func commandsByRemote(remotes []string, byRemote map[string]jj.CommandArgs) []jj.CommandArgs {
	commands := make([]jj.CommandArgs, 0, len(remotes))
	for _, remote := range remotes {
		command := byRemote[remote]
		if remote != "" {
			command = append(command, "--remote", remote)
		}
		commands = append(commands, command)
	}
	return commands
}

func (m *Model) advanceBookmarks() tea.Cmd {
	targets := m.refTargets(textObjectBookmark)
	if len(targets) == 0 {
		return nil
	}
	names, cmd := localBookmarkNames(targets, "advanced")
	if cmd != nil {
		return cmd
	}
	return m.runNowThenRefresh(append(jj.CommandArgs{"bookmark", "advance"}, exactPatterns(names)...))
}

// deleteBookmarks deletes the bookmarks. A remote bookmark is deleted through
// its local bookmark, which an untracked one does not have until it is tracked.
func (m *Model) deleteBookmarks() tea.Cmd {
	targets := m.refTargets(textObjectBookmark)
	if len(targets) == 0 {
		return nil
	}
	var names []string
	for _, target := range targets {
		if target.Remote != "" {
			known := m.refRemotes(textObjectBookmark, target.Value)
			if known == nil {
				return trackingStateLoading(textObjectBookmark)
			}
			tracked := slices.ContainsFunc(known, func(r jj.BookmarkRemote) bool { return r.Remote == target.Remote && r.Tracked })
			if !tracked {
				if _, err := m.context.RunCommandImmediate(jj.BookmarkTrack(target.Value, target.Remote)); err != nil {
					return tea.Sequence(flashError(err.Error()), intents.Invoke(intents.Refresh{}))
				}
			}
		}
		if !slices.Contains(names, target.Value) {
			names = append(names, target.Value)
		}
	}
	return m.runNowThenRefresh(append(jj.CommandArgs{"bookmark", "delete"}, exactPatterns(names)...))
}

// forgetBookmarks forgets the bookmarks. Remote and tracked bookmarks need
// --include-remotes, otherwise their remote bookmarks stay behind.
func (m *Model) forgetBookmarks() tea.Cmd {
	targets := m.refTargets(textObjectBookmark)
	if len(targets) == 0 {
		return nil
	}
	include := make(map[string]bool)
	for _, target := range targets {
		tracked := target.Remote != ""
		if !tracked {
			known := m.refRemotes(textObjectBookmark, target.Value)
			if known == nil {
				return trackingStateLoading(textObjectBookmark)
			}
			tracked = slices.ContainsFunc(known, func(r jj.BookmarkRemote) bool { return r.Tracked })
		}
		include[target.Value] = include[target.Value] || tracked
	}
	var plain, withRemotes []string
	for _, target := range targets {
		if slices.Contains(plain, target.Value) || slices.Contains(withRemotes, target.Value) {
			continue
		}
		if include[target.Value] {
			withRemotes = append(withRemotes, target.Value)
		} else {
			plain = append(plain, target.Value)
		}
	}
	var err error
	if len(plain) > 0 {
		_, err = m.context.RunCommandImmediate(append(jj.CommandArgs{"bookmark", "forget"}, exactPatterns(plain)...))
	}
	if err == nil && len(withRemotes) > 0 {
		_, err = m.context.RunCommandImmediate(append(jj.CommandArgs{"bookmark", "forget", "--include-remotes"}, exactPatterns(withRemotes)...))
	}
	if err != nil {
		return tea.Sequence(flashError(err.Error()), intents.Invoke(intents.Refresh{}))
	}
	return intents.Invoke(intents.Refresh{})
}

func exactPatterns(names []string) []string {
	patterns := make([]string, len(names))
	for i, name := range names {
		patterns[i] = jj.ExactStringPattern(name)
	}
	return patterns
}

func (m *Model) showBookmarks(focusRemotes bool) tea.Cmd {
	focus, _ := m.HandleIntent(intents.RevisionsObjectFocusKind{Kind: textObjectBookmark})
	return tea.Sequence(intents.Invoke(intents.RevsetBookmarks{FocusRemotes: focusRemotes}), focus)
}

func (m *Model) showWorkspaces() tea.Cmd {
	names, err := m.context.RunCommandImmediate(jj.CommandArgs{"workspace", "list", "--ignore-working-copy", "-T", `name ++ "\n"`})
	if err != nil {
		return flashError("Could not list workspaces: " + err.Error())
	}
	count := 0
	for line := range strings.SplitSeq(string(names), "\n") {
		if line != "" {
			count++
		}
	}
	if count < 2 {
		return flashText("Only one workspace")
	}
	focus, _ := m.HandleIntent(intents.RevisionsObjectFocusKind{Kind: textObjectWorkspace})
	return tea.Sequence(intents.Invoke(intents.RevsetWorkspaces{}), focus)
}

// workspaceRoot returns the focused workspace's name and root, or a message
// when its root cannot be found.
func (m *Model) workspaceRoot() (string, string, tea.Cmd) {
	obj := m.focusedTextObject()
	if obj == nil || obj.Kind != textObjectWorkspace {
		return "", "", nil
	}
	output, err := m.context.RunCommandImmediate(jj.WorkspaceRoot(obj.Value))
	if err != nil {
		return "", "", flashError("Could not find workspace " + obj.Value + ": " + err.Error())
	}
	return obj.Value, strings.TrimRightFunc(string(output), unicode.IsSpace), nil
}

func (m *Model) currentRoot() string {
	output, _ := m.context.RunCommandImmediate(jj.CommandArgs{"root", "--ignore-working-copy"})
	return strings.TrimRightFunc(string(output), unicode.IsSpace)
}

func (m *Model) switchWorkspace() tea.Cmd {
	name, root, cmd := m.workspaceRoot()
	if root == "" {
		return cmd
	}
	if root == m.currentRoot() {
		return flashText("Already in workspace " + name)
	}
	previous := m.context.Location
	m.context.ChangeWorkspace(root)
	output, err := m.context.RunCommandImmediate(jj.CommandArgs{"root"})
	if err != nil {
		m.context.ChangeWorkspace(previous)
		return flashError("Workspace " + name + " is missing on disk")
	}
	m.context.ChangeWorkspace(strings.TrimSpace(string(output)))
	return tea.Sequence(
		intents.Invoke(intents.RevsetWorkspacesExit{}),
		intents.Invoke(intents.Refresh{SelectedRevision: "@"}),
	)
}

func (m *Model) forgetWorkspace() tea.Cmd {
	name, root, cmd := m.workspaceRoot()
	if root == "" {
		return cmd
	}
	if root == m.currentRoot() {
		return flashText("Switch to another workspace before forgetting " + name)
	}
	return m.runThenRefresh(jj.CommandArgs{"workspace", "forget", name})
}

func (m *Model) updateStaleWorkspace() tea.Cmd {
	_, root, cmd := m.workspaceRoot()
	if root == "" {
		return cmd
	}
	return m.runThenRefresh(jj.CommandArgs{"--repository", root, "workspace", "update-stale"})
}
