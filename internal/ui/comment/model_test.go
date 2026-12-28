package comment

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/jj/source"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations/target_picker"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModelLoadsStructuredDiffAndCompleteFile(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	commit := jj.Commit{ChangeId: "change", CommitId: "commit"}
	runner.Expect(jj.GetDescription("change")).SetOutput([]byte("Replace old with new"))
	runner.Expect(jj.CommentDiff("change")).SetOutput([]byte(`diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1 +1 @@
-old
+new`))
	runner.Expect(jj.FileShow("change", "a.go")).SetOutput([]byte("new\nunchanged line"))

	model := New(test.NewTestContext(runner), commit.ChangeId)
	cmd := model.Init()
	require.NotNil(t, cmd)
	require.Nil(t, model.Update(cmd()))

	diffView := test.Stripped(test.RenderImmediate(model, 80, 10))
	assert.NotContains(t, diffView, "ANNOTATE")
	assert.Contains(t, diffView, "change · Replace old with new")
	assert.NotContains(t, diffView, "diff against parent")
	assert.Contains(t, diffView, "a.go")
	assert.Contains(t, diffView, "old")
	assert.Contains(t, diffView, "new")
	assert.Contains(t, diffView, "1")

	cmd, handled := model.HandleIntent(intents.CommentTogglePresentation{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	require.Nil(t, model.Update(cmd()))

	fileView := test.Stripped(ansi.Strip(test.RenderImmediate(model, 80, 10)))
	assert.Contains(t, fileView, "a.go [full]")
	assert.Contains(t, fileView, "unchanged line")
}

func TestFullFileViewLoadsFileWithSpacesInPath(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	runner.Expect(jj.GetDescription("change")).SetOutput([]byte("Update file"))
	runner.Expect(jj.CommentDiff("change")).SetOutput([]byte(`diff --git a/a file.go b/a file.go
--- a/a file.go	
+++ b/a file.go	
@@ -1 +1 @@
-old
+new`))
	runner.Expect(jj.FileShow("change", "a file.go")).SetOutput([]byte("new\nunchanged line"))

	model := New(test.NewTestContext(runner), "change")
	require.Nil(t, model.Update(model.Init()()))

	cmd, handled := model.HandleIntent(intents.CommentTogglePresentation{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	require.Nil(t, model.Update(cmd()))

	assert.Equal(t, "a file.go", model.currentFile().Path)
	assert.Contains(t, model.document.currentFile().Content, "unchanged line")
}

func TestFullFileViewLoadsEmptyFileWithSpacesInPath(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	runner.Expect(jj.GetDescription("change")).SetOutput([]byte("Add file"))
	runner.Expect(jj.CommentDiff("change")).SetOutput([]byte(`diff --git a/hello world.txt b/hello world.txt
new file mode 100644
index 0000000000..e69de29bb2`))
	runner.Expect(jj.FileShow("change", "hello world.txt")).SetOutput([]byte("loaded content"))

	model := New(test.NewTestContext(runner), "change")
	require.Nil(t, model.Update(model.Init()()))

	cmd, handled := model.HandleIntent(intents.CommentTogglePresentation{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	require.Nil(t, model.Update(cmd()))

	assert.Equal(t, "hello world.txt", model.currentFile().Path)
	assert.Equal(t, []string{"loaded content"}, model.document.currentFile().Content)
}

func TestFullFileViewLoadsDeletedFileWithSpacesFromParent(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	runner.Expect(jj.GetDescription("change")).SetOutput([]byte("Delete file"))
	runner.Expect(jj.CommentDiff("change")).SetOutput([]byte(`diff --git a/hello world.txt b/hello world.txt
deleted file mode 100644
index e69de29bb2..0000000000`))
	runner.Expect(jj.FileShow("change-", "hello world.txt")).SetOutput([]byte(""))

	model := New(test.NewTestContext(runner), "change")
	require.Nil(t, model.Update(model.Init()()))

	cmd, handled := model.HandleIntent(intents.CommentTogglePresentation{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	require.Nil(t, model.Update(cmd()))

	assert.Equal(t, "hello world.txt", model.currentFile().Path)
	assert.Equal(t, []string{""}, model.document.currentFile().Content)
}

func TestCommentsRenderOnUnchangedLines(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	commit := jj.Commit{ChangeId: "change", CommitId: "commit"}
	expectRevisionLoad := func() {
		runner.Expect(jj.GetDescription("change")).SetOutput([]byte("Keep unchanged lines visible"))
		runner.Expect(jj.CommentDiff("change")).SetOutput([]byte(`diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1 +1 @@
 unchanged`))
	}
	expectRevisionLoad()
	runner.Expect(jj.FileShow("change", "a.go")).SetOutput([]byte("unchanged\noutside hunk"))

	model := New(test.NewTestContext(runner), commit.ChangeId)
	require.Nil(t, model.Update(model.Init()()))
	cmd, _ := model.HandleIntent(intents.CommentTogglePresentation{})
	require.Nil(t, model.Update(cmd()))
	model.startEditor()
	model.editor.SetValue("review this unchanged line")
	require.Nil(t, model.saveEditor())
	assert.Len(t, model.comments.All(), 1)
	rendered := test.Stripped(ansi.Strip(test.RenderImmediate(model, 70, 12)))
	assert.Contains(t, rendered, "comment: review this unchanged line")
}

func TestNavigateRevisionMovesToSingleDirectChildAndKeepsModelComments(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	first := jj.Commit{ChangeId: "first", CommitId: "111111111111"}
	second := jj.Commit{ChangeId: "second", CommitId: "222222222222"}
	runner.Expect(jj.GetDescription(first.ChangeId)).SetOutput([]byte("First revision"))
	runner.Expect(jj.GetDescription(second.ChangeId)).SetOutput([]byte("Second revision"))
	runner.Expect(jj.CommentDiff(first.ChangeId)).SetOutput([]byte("diff --git a/a.go b/a.go\n"))
	runner.Expect(jj.CommentDiff(second.ChangeId)).SetOutput([]byte("diff --git a/b.go b/b.go\n"))
	runner.Expect(jj.GetRevisionSummariesFromRevset(first.ChangeId + "+")).SetOutput([]byte(
		"second\tSecond revision\n",
	))

	model := New(test.NewTestContext(runner), first.ChangeId)
	model.addComment(Comment{ChangeID: first.ChangeId, File: "a.go", Text: "first note"})
	require.Nil(t, model.Update(model.Init()()))
	beforeLoad := test.RenderImmediate(model, 80, 10)

	cmd, handled := model.HandleIntent(intents.CommentNavigateChild{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	load := model.Update(cmd())
	require.NotNil(t, load)
	assert.Equal(t, first.ChangeId, model.changeID())
	assert.Equal(t, "a.go", model.currentFile().Path)
	assert.Equal(t, beforeLoad, test.RenderImmediate(model, 80, 10))
	require.Nil(t, model.Update(load()))

	assert.Equal(t, second.ChangeId, model.changeID())
	assert.Len(t, model.comments.All(), 1)
	assert.Equal(t, "b.go", model.currentFile().Path)
}

func TestNavigateRevisionOpensPickerForMultipleDirectParents(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	current := jj.Commit{ChangeId: "current", CommitId: "333333333333"}
	first := jj.Commit{ChangeId: "first-parent", CommitId: "111111111111"}
	second := jj.Commit{ChangeId: "second-parent", CommitId: "222222222222"}
	runner.Expect(jj.GetRevisionSummariesFromRevset(current.ChangeId + "-")).SetOutput([]byte(
		"first-parent\tMainline work\nsecond-parent\tFeature work\n",
	))

	model := New(test.NewTestContext(runner), current.ChangeId)
	cmd, handled := model.HandleIntent(intents.CommentNavigateParent{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	openPicker := model.Update(cmd())
	require.NotNil(t, openPicker)
	message, ok := openPicker().(common.OpenTargetPickerMsg)
	require.True(t, ok)
	require.Len(t, message.Sources, 1)
	items, err := message.Sources[0].Fetch(nil)
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, "first-parent · Mainline work", items[0].Name)
	assert.Equal(t, "first-parent", items[0].Value)
	assert.Equal(t, source.KindRevision, items[0].Kind)
	assert.Equal(t, "second-parent · Feature work", items[1].Name)
	assert.Equal(t, "second-parent", items[1].Value)
	assert.Equal(t, source.KindRevision, items[1].Kind)

	load := model.Update(target_picker.TargetSelectedMsg{
		Target:  items[1].Value,
		Payload: message.Payload,
	})
	require.NotNil(t, load)
	assert.Equal(t, current.ChangeId, model.document.revision)
	assert.Equal(t, second.ChangeId, model.document.loadingRevision)
	assert.NotEqual(t, first.ChangeId, model.document.loadingRevision)
}

func TestNavigateRevisionStaysPutWhenThereAreNoDirectTargets(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	current := jj.Commit{ChangeId: "current", CommitId: "333333333333"}
	runner.Expect(jj.GetRevisionSummariesFromRevset(current.ChangeId + "-")).SetOutput(nil)

	model := New(test.NewTestContext(runner), current.ChangeId)
	cmd, handled := model.HandleIntent(intents.CommentNavigateParent{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Nil(t, model.Update(cmd()))
	assert.Equal(t, current.ChangeId, model.document.revision)
}

func TestFailedRevisionLoadKeepsCurrentRevisionVisible(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	runner.Expect(jj.GetDescription("current")).SetOutput([]byte("Current revision"))
	runner.Expect(jj.CommentDiff("current")).SetOutput([]byte("diff --git a/a.go b/a.go\n"))
	runner.Expect(jj.GetDescription("target")).SetOutput([]byte("Target revision"))
	runner.Expect(jj.CommentDiff("target")).SetError(errors.New("target load failed"))

	model := New(test.NewTestContext(runner), "current")
	require.Nil(t, model.Update(model.Init()()))
	beforeLoad := test.RenderImmediate(model, 80, 10)

	load := model.selectRevision("target")
	require.NotNil(t, load)
	showError := model.Update(load())
	require.NotNil(t, showError)

	assert.Equal(t, "current", model.changeID())
	assert.Empty(t, model.document.loadingRevision)
	assert.Equal(t, beforeLoad, test.RenderImmediate(model, 80, 10))
	message, ok := showError().(intents.AddMessage)
	require.True(t, ok)
	assert.Equal(t, "target load failed", message.Text)
}

func TestStaleRevisionTargetResponseCannotOverrideLatestDirection(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	runner.Expect(jj.GetRevisionSummariesFromRevset("current-")).SetOutput([]byte("parent\tParent\n"))
	runner.Expect(jj.GetRevisionSummariesFromRevset("current+")).SetOutput([]byte("first\tFirst\nsecond\tSecond\n"))

	model := New(test.NewTestContext(runner), "current")
	parentCmd := model.navigateRevision(revisionParent)
	childCmd := model.navigateRevision(revisionChild)
	require.NotNil(t, parentCmd)
	require.NotNil(t, childCmd)

	parentResponse, ok := parentCmd().(revisionTargetsLoadedMsg)
	require.True(t, ok)
	childResponse, ok := childCmd().(revisionTargetsLoadedMsg)
	require.True(t, ok)
	assert.NotEqual(t, parentResponse.RequestID, childResponse.RequestID)

	assert.Nil(t, model.Update(parentResponse))
	assert.Equal(t, childResponse.RequestID, model.revisionTargetsRequestID)

	openPicker := model.Update(childResponse)
	require.NotNil(t, openPicker)
	message, ok := openPicker().(common.OpenTargetPickerMsg)
	require.True(t, ok)
	items, err := message.Sources[0].Fetch(nil)
	require.NoError(t, err)
	assert.Equal(t, "second", items[1].Value)
}

func TestRevisionTargetErrorClearsPendingRequest(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	runner.Expect(jj.GetRevisionSummariesFromRevset("current-"))
	runner.Expect(jj.GetRevisionSummariesFromRevset("current+")).SetError(errors.New("target discovery failed"))

	model := New(test.NewTestContext(runner), "current")
	parentCmd := model.navigateRevision(revisionParent)
	childCmd := model.navigateRevision(revisionChild)
	require.NotNil(t, parentCmd)
	require.NotNil(t, childCmd)
	_ = parentCmd()
	response, ok := childCmd().(revisionTargetsLoadedMsg)
	require.True(t, ok)

	showError := model.Update(response)
	require.NotNil(t, showError)
	assert.Zero(t, model.revisionTargetsRequestID)
	message, ok := showError().(intents.AddMessage)
	require.True(t, ok)
	assert.Equal(t, "target discovery failed", message.Text)
}

func TestStaleRevisionLoadResponseCannotReplaceLatestRevision(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	for _, revision := range []string{"first", "second"} {
		runner.Expect(jj.GetDescription(revision)).SetOutput([]byte(revision + " description"))
		runner.Expect(jj.CommentDiff(revision)).SetOutput([]byte("diff --git a/" + revision + ".go b/" + revision + ".go\n"))
	}

	model := New(test.NewTestContext(runner), "current")
	model.document.loading = false
	firstLoad := model.selectRevision("first")
	secondLoad := model.selectRevision("second")
	require.NotNil(t, firstLoad)
	require.NotNil(t, secondLoad)

	firstResponse, ok := firstLoad().(revisionLoadedMsg)
	require.True(t, ok)
	secondResponse, ok := secondLoad().(revisionLoadedMsg)
	require.True(t, ok)
	assert.NotEqual(t, firstResponse.RequestID, secondResponse.RequestID)

	assert.Nil(t, model.Update(firstResponse))
	assert.Equal(t, "current", model.changeID())
	assert.Equal(t, "second", model.document.loadingRevision)

	assert.Nil(t, model.Update(secondResponse))
	assert.Equal(t, "second", model.changeID())
	assert.Empty(t, model.document.loadingRevision)
	assert.Zero(t, model.revisionLoadRequestID)
}

func TestRevisionNavigationDoesNotDiscardEditorDraft(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	runner.Expect(jj.GetDescription("target")).SetOutput([]byte("Target"))
	runner.Expect(jj.CommentDiff("target")).SetOutput([]byte("diff --git a/target.go b/target.go\n"))

	model := commentTestModel()
	model.context = test.NewTestContext(runner)
	model.loader.context = model.context
	model.startEditor()
	model.editor.SetValue("draft comment")

	blocked := model.selectRevision("target")
	require.NotNil(t, blocked)
	message, ok := blocked().(intents.AddMessage)
	require.True(t, ok)
	assert.Contains(t, message.Text, "Finish editing")
	assert.Equal(t, "commit", model.changeID())
	assert.Empty(t, model.document.loadingRevision)
	assert.True(t, model.editing)
	assert.Equal(t, "draft comment", model.editor.Value())

	model.cancelEditor()
	load := model.selectRevision("target")
	require.NotNil(t, load)
	model.startEditor()
	model.editor.SetValue("draft while loading")
	messageCmd := model.Update(load())
	require.NotNil(t, messageCmd)
	message, ok = messageCmd().(intents.AddMessage)
	require.True(t, ok)
	assert.Contains(t, message.Text, "Finish editing")
	assert.Equal(t, "commit", model.changeID())
	assert.Empty(t, model.document.loadingRevision)
	assert.True(t, model.editing)
	assert.Equal(t, "draft while loading", model.editor.Value())
}

func TestHeaderShowsFileCountsCommentsAndRevisionOnOneRow(t *testing.T) {
	current := jj.Commit{ChangeId: "current", CommitId: "222222222222"}
	model := New(nil, current.ChangeId)
	model.document.description = "Current revision description"
	model.document.files = []fileItem{{Path: "a.go"}, {Path: "b.go"}}
	model.document.file = 1
	model.addComment(Comment{ChangeID: current.ChangeId})
	model.addComment(Comment{ChangeID: current.ChangeId})
	rendered := ansi.Strip(test.RenderImmediate(model, 80, 2))
	header := strings.TrimSpace(strings.SplitN(rendered, "\n", 2)[0])
	assert.Equal(
		t,
		"b.go · file 2/2 · 2 comments │ current · Current revision description",
		header,
	)
}

func TestPureRenameRendersJjStylePath(t *testing.T) {
	model := New(nil, "")
	model.document.revision = "change"
	model.document.files = patchFiles(parseGitPatch(`diff --git a/old.go b/new.go
rename from old.go
rename to new.go`))

	rendered := ansi.Strip(test.RenderImmediate(model, 80, 4))

	assert.Contains(t, rendered, "old.go -> new.go")
	assert.NotContains(t, rendered, "rename from")
	assert.NotContains(t, rendered, "rename to")
	assert.NotContains(t, rendered, "(unchanged file")
}

func TestTargetPickerListsChangedFilesAndSelectsOne(t *testing.T) {
	model := &Model{
		document: reviewDocument{
			files: []fileItem{
				{Path: "first.go"},
				{Path: "second.go"},
			},
		},
	}

	cmd, handled := model.HandleIntent(intents.CommentOpenFilePicker{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	message, ok := cmd().(common.OpenTargetPickerMsg)
	require.True(t, ok)
	require.Len(t, message.Sources, 1)
	items, err := message.Sources[0].Fetch(nil)
	require.NoError(t, err)
	assert.Equal(t, []string{"first.go", "second.go"}, []string{items[0].Name, items[1].Name})

	model.Update(target_picker.TargetSelectedMsg{File: jj.NewFileName("second.go"), Payload: targetPickerPayload{}})
	assert.Equal(t, 1, model.document.file)
}

func TestCommentPickerListsModelCommentsWithDistinctTargets(t *testing.T) {
	first := jj.Commit{ChangeId: "first-change", CommitId: "first"}
	second := jj.Commit{ChangeId: "second-change", CommitId: "second"}
	model := New(nil, first.ChangeId)
	model.addComment(Comment{ChangeID: first.ChangeId, File: "a.go", NewLines: lineRange{Start: 3, End: 3}, Text: "same note"})
	model.addComment(Comment{ChangeID: first.ChangeId, File: "a.go", NewLines: lineRange{Start: 3, End: 3}, Text: "same note"})
	model.addComment(Comment{ChangeID: second.ChangeId, File: "a.go", NewLines: lineRange{Start: 3, End: 3}, Text: "same note"})

	cmd, handled := model.HandleIntent(intents.CommentOpenCommentPicker{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	message, ok := cmd().(common.OpenTargetPickerMsg)
	require.True(t, ok)
	require.Len(t, message.Sources, 1)
	items, err := message.Sources[0].Fetch(nil)
	require.NoError(t, err)
	require.Len(t, items, 3)
	assert.Equal(t, source.KindComment, items[0].Kind)
	assert.Contains(t, items[0].Name, "first-change · a.go:3 · same note")
	assert.Contains(t, items[1].Name, "first-change · a.go:3 · same note [2]")
	assert.Contains(t, items[2].Name, "second-chang · a.go:3 · same note")
	assert.Equal(t, "1", items[0].Value)
	assert.Equal(t, "2", items[1].Value)
	assert.Equal(t, "3", items[2].Value)
	assert.NotEqual(t, items[0].Name, items[1].Name)
}

func TestCommentPickerSelectionNavigatesToCommentAnchor(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	first := jj.Commit{ChangeId: "first", CommitId: "first"}
	second := jj.Commit{ChangeId: "second", CommitId: "second"}
	runner.Expect(jj.GetDescription(second.ChangeId)).SetOutput([]byte("Second revision"))
	runner.Expect(jj.CommentDiff(second.ChangeId)).SetOutput([]byte(`diff --git a/b.go b/b.go
--- a/b.go
+++ b/b.go
@@ -1,2 +1,2 @@
 one
 two`))
	model := New(test.NewTestContext(runner), first.ChangeId)
	comment := model.addComment(Comment{
		ChangeID: second.ChangeId,
		File:     "b.go",
		NewLines: lineRange{Start: 2, End: 2},
		Text:     "review second line",
	})
	cmd := model.Update(target_picker.TargetSelectedMsg{
		Target:  strconv.Itoa(comment.ID),
		Payload: commentPickerPayload{},
	})
	require.NotNil(t, cmd)
	require.Nil(t, model.Update(cmd()))

	assert.Equal(t, second.ChangeId, model.changeID())
	assert.Equal(t, diffPresentation, model.document.presentation)
	assert.Equal(t, "b.go", model.currentFile().Path)
	assert.Equal(t, 2, model.cursor)
	assert.Equal(t, comment.ID, model.focusedCommentID)
}

func TestCommentPickerSelectionFallsBackToFullFileOutsideDiff(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	runner.Expect(jj.GetDescription("change")).SetOutput([]byte("Current revision"))
	runner.Expect(jj.CommentDiff("change")).SetOutput([]byte(`diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1 +1 @@
 one`))
	runner.Expect(jj.FileShow("change", "a.go")).SetOutput([]byte("one\noutside the hunk"))

	model := New(test.NewTestContext(runner), "change")
	require.Nil(t, model.Update(model.Init()()))
	comment := model.addComment(Comment{
		ChangeID: "change",
		File:     "a.go",
		NewLines: lineRange{Start: 2, End: 2},
		Text:     "review unchanged line",
	})

	load := model.Update(target_picker.TargetSelectedMsg{
		Target:  strconv.Itoa(comment.ID),
		Payload: commentPickerPayload{},
	})
	require.NotNil(t, load)
	assert.Equal(t, filePresentation, model.document.presentation)
	require.Nil(t, model.Update(load()))

	assert.Equal(t, "a.go", model.currentFile().Path)
	assert.Equal(t, 1, model.cursor)
	assert.Equal(t, comment.ID, model.focusedCommentID)
}

func TestCommentPickerSelectionLoadsFullFileAfterRevisionChange(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	runner.Expect(jj.GetDescription("target")).SetOutput([]byte("Target revision"))
	runner.Expect(jj.CommentDiff("target")).SetOutput([]byte(`diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1 +1 @@
 one`))
	runner.Expect(jj.FileShow("target", "a.go")).SetOutput([]byte("one\noutside the hunk"))

	model := New(test.NewTestContext(runner), "current")
	comment := model.addComment(Comment{
		ChangeID: "target",
		File:     "a.go",
		NewLines: lineRange{Start: 2, End: 2},
		Text:     "review target line",
	})

	loadRevision := model.Update(target_picker.TargetSelectedMsg{
		Target:  strconv.Itoa(comment.ID),
		Payload: commentPickerPayload{},
	})
	require.NotNil(t, loadRevision)
	loadFile := model.Update(loadRevision())
	require.NotNil(t, loadFile)
	assert.Equal(t, "target", model.changeID())
	assert.Equal(t, filePresentation, model.document.presentation)
	require.Nil(t, model.Update(loadFile()))

	assert.Equal(t, "a.go", model.currentFile().Path)
	assert.Equal(t, 1, model.cursor)
	assert.Equal(t, comment.ID, model.focusedCommentID)
}

func TestCommentPickerSelectionReportsInvalidFullFileRange(t *testing.T) {
	file := fileItem{
		Path:          "a.go",
		Content:       []string{"one", "two"},
		ContentLoaded: true,
		Patch:         &patchFile{NewPath: "a.go"},
	}
	model := New(nil, "change")
	model.document.loading = false
	model.document.files = []fileItem{file}
	comment := model.addComment(Comment{
		ChangeID: "change",
		File:     "a.go",
		NewLines: lineRange{Start: 3, End: 3},
		Text:     "invalid range",
	})

	message := model.Update(target_picker.TargetSelectedMsg{
		Target:  strconv.Itoa(comment.ID),
		Payload: commentPickerPayload{},
	})
	require.NotNil(t, message)
	assert.Zero(t, model.focusedCommentID)
	result, ok := message().(intents.AddMessage)
	require.True(t, ok)
	assert.Equal(t, "Comment location is unavailable", result.Text)
}

func TestFocusedCommentCanBeEditedOrDeleted(t *testing.T) {
	model := commentTestModel()
	comment := model.addComment(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 1, End: 1}, Text: "before"})

	_, handled := model.HandleIntent(intents.CommentAdd{})
	assert.True(t, handled)
	assert.True(t, model.editing)
	assert.Equal(t, comment.ID, model.focusedCommentID)
	assert.Equal(t, "before", model.editor.Value())
	model.editor.SetValue("after")
	require.Nil(t, model.saveEditor())
	updated, ok := model.commentByID(comment.ID)
	require.True(t, ok)
	assert.Equal(t, "after", updated.Text)
	assert.Len(t, model.comments.All(), 1)

	_, handled = model.HandleIntent(intents.CommentDelete{})
	assert.True(t, handled)
	assert.Empty(t, model.comments.All())
}

func TestFocusedCommentDoesNotApplyOutsideItsRange(t *testing.T) {
	model := commentTestModel()
	comment := model.addComment(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 1, End: 1}, Text: "before"})
	model.focusedCommentID = comment.ID
	model.cursor = 1

	_, handled := model.HandleIntent(intents.CommentDelete{})
	assert.True(t, handled)
	assert.Len(t, model.comments.All(), 1)
	_, handled = model.HandleIntent(intents.CommentAdd{})
	assert.True(t, handled)
	assert.True(t, model.editing)
	assert.Zero(t, model.focusedCommentID)
}

func TestMovingAwayClearsFocusedComment(t *testing.T) {
	model := commentTestModel()
	comment := model.addComment(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 1, End: 1}, Text: "before"})
	model.focusedCommentID = comment.ID

	model.moveCursor(1, false)

	assert.Zero(t, model.focusedCommentID)
}

func TestFocusedCommentRemainsActiveAcrossItsRange(t *testing.T) {
	model := commentTestModel()
	comment := model.addComment(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 1, End: 2}, Text: "before"})
	model.focusedCommentID = comment.ID

	model.moveCursor(1, false)

	assert.Equal(t, comment.ID, model.focusedCommentID)
	_, handled := model.HandleIntent(intents.CommentDelete{})
	assert.True(t, handled)
	assert.Empty(t, model.comments.All())
}

func TestDeleteFindsSingleCommentAtCursorWithoutPickerFocus(t *testing.T) {
	model := commentTestModel()
	model.addComment(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 1, End: 2}, Text: "before"})
	model.cursor = 1

	_, handled := model.HandleIntent(intents.CommentDelete{})

	assert.True(t, handled)
	assert.Empty(t, model.comments.All())
}

func TestCommentAtCursorDistinguishesMatchCount(t *testing.T) {
	model := commentTestModel()
	model.cursor = 1

	assert.Empty(t, model.commentAtCursor())

	model.addComment(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 1, End: 2}, Text: "first"})
	assert.Len(t, model.commentAtCursor(), 1)

	model.addComment(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 2, End: 2}, Text: "second"})
	assert.Len(t, model.commentAtCursor(), 2)
}

func TestQueryStateTracksCommentActionAvailability(t *testing.T) {
	model := commentTestModel()
	for name, want := range map[string]bool{
		"can_comment":           true,
		"has_comment_at_cursor": false,
		"has_comments":          false,
	} {
		value, ok := model.QueryState(name)
		assert.True(t, ok, name)
		assert.Equal(t, want, value, name)
	}
	model.cursor = 1
	model.addComment(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 1, End: 2}, Text: "note"})
	for name, want := range map[string]bool{
		"can_comment":           true,
		"has_comment_at_cursor": true,
		"has_comments":          true,
	} {
		value, ok := model.QueryState(name)
		assert.True(t, ok, name)
		assert.Equal(t, want, value, name)
	}
}

func TestAmbiguousCommentActionsOpenCommentPicker(t *testing.T) {
	tests := []struct {
		name   string
		intent intents.Intent
	}{
		{name: "add", intent: intents.CommentAdd{}},
		{name: "delete", intent: intents.CommentDelete{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := commentTestModel()
			model.cursor = 1
			model.addComment(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 1, End: 2}, Text: "first"})
			model.addComment(Comment{ChangeID: "commit", File: "a.go", NewLines: lineRange{Start: 2, End: 2}, Text: "second"})
			model.addComment(Comment{ChangeID: "commit", File: "other.go", NewLines: lineRange{Start: 2, End: 2}, Text: "unrelated"})

			cmd, handled := model.HandleIntent(tt.intent)

			require.True(t, handled)
			require.NotNil(t, cmd)
			message, ok := cmd().(common.OpenTargetPickerMsg)
			require.True(t, ok)
			assert.IsType(t, commentPickerPayload{}, message.Payload)
			require.Len(t, message.Sources, 1)
			items, err := message.Sources[0].Fetch(nil)
			require.NoError(t, err)
			assert.Len(t, items, 2)
			assert.Equal(t, []string{"1", "2"}, []string{items[0].Value, items[1].Value})
			assert.Len(t, model.comments.All(), 3)
			assert.False(t, model.editing)
		})
	}
}

func commentTestModel() *Model {
	file := patchFile{NewPath: "a.go", Lines: []patchLine{
		{Kind: lineContext, Raw: " one", Content: "one", OldLine: 1, NewLine: 1},
		{Kind: lineContext, Raw: " two", Content: "two", OldLine: 2, NewLine: 2},
	}}
	return &Model{
		document: reviewDocument{
			revision: "commit",
			files:    []fileItem{{Path: "a.go", Patch: &file}},
		},
	}
}

func TestCommentHalfPageNavigation(t *testing.T) {
	lines := make([]patchLine, 10)
	for i := range lines {
		lines[i] = patchLine{
			Kind:    lineContext,
			Raw:     fmt.Sprintf(" line %d", i+1),
			Content: fmt.Sprintf("line %d", i+1),
			OldLine: i + 1,
			NewLine: i + 1,
		}
	}
	file := patchFile{NewPath: "a.go", Lines: lines}
	model := &Model{
		document: reviewDocument{
			revision: "commit",
			files:    []fileItem{{Path: "a.go", Patch: &file}},
		},
		renderer:       newCommentRenderer(false),
		viewportWidth:  80,
		viewportHeight: 6,
	}

	_, handled := model.HandleIntent(intents.CommentMove{Delta: 1, HalfPage: true})
	assert.True(t, handled)
	assert.Equal(t, 3, model.cursor)

	_, handled = model.HandleIntent(intents.CommentMove{Delta: -1, HalfPage: true})
	assert.True(t, handled)
	assert.Zero(t, model.cursor)
}

func TestClearCommentsOnlyOnExplicitAction(t *testing.T) {
	model := New(nil, "")
	model.addComment(Comment{ChangeID: "one", File: "a.go", Text: "one"})
	model.addComment(Comment{ChangeID: "two", File: "b.go", Text: "two"})

	_, handled := model.HandleIntent(intents.CommentClear{})

	assert.True(t, handled)
	assert.Empty(t, model.comments.All())
}

func TestCopyCommentsCopiesAllCommentsAndShowsConfirmation(t *testing.T) {
	model := New(nil, "")
	var copied string
	model.clipboardWriter = func(text string) error {
		copied = text
		return nil
	}
	model.addComment(Comment{
		File:     "a.go",
		NewLines: lineRange{Start: 2, End: 2},
		Snippet:  "+new",
		Text:     "note",
	})

	cmd, handled := model.HandleIntent(intents.CommentCopy{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	flash, ok := cmd().(intents.AddMessage)
	require.True(t, ok)
	assert.Equal(t, formatCommentsMarkdown(model.comments.All()), copied)
	assert.Equal(t, "Copied 1 comment", flash.Text)
	assert.NoError(t, flash.Err)
}

func TestCopyCommentsReportsClipboardError(t *testing.T) {
	model := New(nil, "")
	expectedErr := errors.New("clipboard unavailable")
	model.clipboardWriter = func(string) error {
		return expectedErr
	}
	model.addComment(Comment{Text: "note"})

	cmd, handled := model.HandleIntent(intents.CommentCopy{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	message, ok := cmd().(intents.AddMessage)
	require.True(t, ok)
	assert.Equal(t, "Failed to copy comment: clipboard unavailable", message.Text)
	assert.ErrorIs(t, message.Err, expectedErr)
}

func TestCopyCommentsReportsNoComments(t *testing.T) {
	model := New(nil, "")

	cmd, handled := model.HandleIntent(intents.CommentCopy{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	message, ok := cmd().(intents.AddMessage)
	require.True(t, ok)
	assert.Equal(t, "No comments to copy", message.Text)
}

func TestFullFileCommentUsesDiffContextSnippet(t *testing.T) {
	model := &Model{
		document: reviewDocument{
			revision:     "commit",
			files:        []fileItem{{Path: "a.go", Content: []string{"one", "two"}}},
			presentation: filePresentation,
		},
		cursor:          1,
		selectionAnchor: 0,
	}

	comment := model.newComment("note")

	assert.Equal(t, " one\n two", comment.Snippet)
}

func TestMouseClickMovesCursorToVisibleSourceLine(t *testing.T) {
	model := mouseTestModel(8)
	display := render.NewDisplayContext()
	model.ViewRect(display, layout.NewBox(layout.Rect(0, 0, 40, 6)))

	message, handled := display.ProcessMouseEvent(tea.MouseClickMsg{
		X:      15,
		Y:      3,
		Button: tea.MouseLeft,
	})
	require.True(t, handled)
	assert.Equal(t, lineClickedMsg{SourceIndex: 2}, message)

	model.Update(message)
	assert.Equal(t, 2, model.cursor)
	assert.Equal(t, -1, model.selectionAnchor)
}

func TestMouseWheelScrollsCommentViewport(t *testing.T) {
	model := mouseTestModel(10)
	display := render.NewDisplayContext()
	model.ViewRect(display, layout.NewBox(layout.Rect(0, 0, 40, 5)))

	message, handled := display.ProcessMouseEvent(tea.MouseWheelMsg{
		X:      15,
		Y:      3,
		Button: tea.MouseWheelDown,
	})
	require.True(t, handled)
	assert.Equal(t, scrollMsg{Delta: 3}, message)

	model.Update(message)
	assert.Equal(t, 3, model.scrollY)

	message, handled = display.ProcessMouseEvent(tea.MouseWheelMsg{
		X:      15,
		Y:      3,
		Button: tea.MouseWheelRight,
	})
	require.True(t, handled)
	assert.Equal(t, scrollMsg{Delta: 3, Horizontal: true}, message)

	model.Update(message)
	assert.Equal(t, 3, model.scrollX)
}

func TestWrappedPatchLinePaintsVisibleRowsDirectly(t *testing.T) {
	model := mouseTestModel(1)
	model.document.files[0].Patch.Lines[0].Content = "abcdefghijklmno"
	model.wrap = true
	model.scrollY = 1

	display := render.NewDisplayContext()
	model.ViewRect(display, layout.NewBox(layout.Rect(0, 0, 17, 3)))
	rendered := test.RenderDisplay(display, 17, 3)
	rows := strings.Split(ansi.Strip(rendered), "\n")
	require.Len(t, rows, 3)
	assert.Equal(t, "          │ fghij", strings.TrimRight(rows[1], " "))
	assert.Equal(t, "          │ klmno", strings.TrimRight(rows[2], " "))

	message, handled := display.ProcessMouseEvent(tea.MouseClickMsg{
		X:      15,
		Y:      1,
		Button: tea.MouseLeft,
	})
	require.True(t, handled)
	assert.Equal(t, lineClickedMsg{SourceIndex: 0}, message)
}

func TestWrappedLinesAndCommentsShowEveryWideCharacter(t *testing.T) {
	model := mouseTestModel(1)
	model.document.files[0].Patch.Lines[0].Content = "一二三四五六"
	model.wrap = true
	model.addComment(Comment{
		ChangeID: "commit",
		File:     "a.go",
		NewLines: lineRange{Start: 1, End: 1},
		Text:     "七八九",
	})

	rendered := ansi.Strip(test.RenderImmediate(model, 17, 8))
	var rows []string
	for row := range strings.SplitSeq(rendered, "\n") {
		rows = append(rows, strings.TrimRight(row, " "))
	}
	assert.Equal(t, []string{
		"   1    1 │ 一二",
		"          │ 三四",
		"          │ 五六",
		"            comme",
		"            nt:",
		"            七八",
		"            九",
	}, rows[1:])
}

func TestWrappedLinesAndCommentsPositionCursorAndScroll(t *testing.T) {
	model := mouseTestModel(2)
	model.renderer = newCommentRenderer(false)
	model.document.files[0].Patch.Lines[0].Content = "abcdefghijk"
	model.document.files[0].Patch.Lines[1].Content = "second"
	model.wrap = true
	model.viewportWidth = 17
	model.viewportHeight = 2
	model.cursor = 1
	model.addComment(Comment{
		ChangeID: "commit",
		File:     "a.go",
		NewLines: lineRange{Start: 1, End: 1},
		Text:     "x",
	})

	model.ensureCursorVisible()

	assert.Equal(t, 4, model.scrollY)
	display := render.NewDisplayContext()
	model.ViewRect(display, layout.NewBox(layout.Rect(0, 0, 17, 3)))
	cursor := display.Cursor()
	require.NotNil(t, cursor)
	assert.Equal(t, 2, cursor.Position.Y)
	assert.False(t, cursor.Blink)

	message, handled := display.ProcessMouseEvent(tea.MouseClickMsg{
		X:      15,
		Y:      2,
		Button: tea.MouseLeft,
	})
	require.True(t, handled)
	assert.Equal(t, lineClickedMsg{SourceIndex: 1}, message)
}

func TestHorizontalScrollOnlySlicesPatchContent(t *testing.T) {
	model := mouseTestModel(1)
	model.document.files[0].Patch.Lines[0].Content = "abcdefghij"
	model.scrollX = 5

	rendered := ansi.Strip(test.RenderImmediate(model, 17, 2))
	rows := strings.Split(rendered, "\n")
	require.Len(t, rows, 2)
	assert.Equal(t, "   1    1 │ fghij", strings.TrimRight(rows[1], " "))
}

func TestViewRectResizesEditorBeforeRendering(t *testing.T) {
	model := commentTestModel()
	model.startEditor()
	model.editor.SetValue("a comment long enough to wrap")
	model.editor.MoveToEnd()

	wideDisplay := render.NewDisplayContext()
	model.ViewRect(wideDisplay, layout.NewBox(layout.Rect(0, 0, 50, 8)))
	wideWidth := model.editor.Width()
	wideCursor := wideDisplay.Cursor()
	require.NotNil(t, wideCursor)

	narrowDisplay := render.NewDisplayContext()
	model.ViewRect(narrowDisplay, layout.NewBox(layout.Rect(0, 0, 30, 8)))
	narrowWidth := model.editor.Width()
	narrowCursor := narrowDisplay.Cursor()
	require.NotNil(t, narrowCursor)

	assert.Less(t, narrowWidth, wideWidth)
	assert.Greater(t, narrowCursor.Position.Y, wideCursor.Position.Y)
}

func mouseTestModel(lineCount int) *Model {
	lines := make([]patchLine, lineCount)
	for index := range lines {
		lines[index] = patchLine{
			Kind:    lineContext,
			Raw:     fmt.Sprintf(" line %d", index+1),
			Content: fmt.Sprintf("line %d", index+1),
			OldLine: index + 1,
			NewLine: index + 1,
		}
	}
	file := patchFile{NewPath: "a.go", Lines: lines}
	return &Model{
		document: reviewDocument{
			revision: "commit",
			files:    []fileItem{{Path: "a.go", Patch: &file}},
		},
		selectionAnchor: -1,
	}
}

func TestDiffSelectionSkipsHeadersAndCreatesSideAwareRange(t *testing.T) {
	file := patchFile{
		NewPath: "a.go",
		Lines: []patchLine{
			{Kind: lineHunk, Raw: "@@ -10,2 +10,2 @@", Content: "@@ -10,2 +10,2 @@"},
			{Kind: lineContext, Raw: " same", Content: "same", OldLine: 10, NewLine: 10},
			{Kind: lineRemoved, Raw: "-old", Content: "old", OldLine: 11},
			{Kind: lineAdded, Raw: "+new", Content: "new", NewLine: 11},
		},
	}
	model := &Model{
		document: reviewDocument{
			revision: "commit",
			files:    []fileItem{{Path: "a.go", Patch: &file}},
		},
		selectionAnchor: -1,
		cursor:          1,
	}

	model.moveCursor(1, true)
	comment := model.newComment("note")

	assert.Equal(t, 2, model.cursor)
	assert.Equal(t, lineRange{Start: 10, End: 11}, comment.OldLines)
	assert.Equal(t, lineRange{Start: 10, End: 10}, comment.NewLines)
	assert.Equal(t, " same\n-old", comment.Snippet)
}

func TestRequestCloseTracksCopyAndChanges(t *testing.T) {
	for _, scenario := range []string{"empty", "uncopied", "copied", "added", "edited", "deleted", "deleted all", "cleared"} {
		t.Run(scenario, func(t *testing.T) {
			model := New(nil, "")
			if scenario != "empty" {
				first := model.addComment(Comment{Text: "first"})
				second := model.addComment(Comment{Text: "second"})
				if scenario != "uncopied" {
					// Invoking copy is the completion boundary; no command result is needed.
					model.HandleIntent(intents.CommentCopy{})
				}
				switch scenario {
				case "added":
					model.addComment(Comment{Text: "third"})
				case "edited":
					model.updateCommentText(first.ID, "updated")
				case "deleted":
					model.removeComment(first.ID)
				case "deleted all":
					model.removeComment(first.ID)
					model.removeComment(second.ID)
				case "cleared":
					model.HandleIntent(intents.CommentClear{})
				}
			}
			_, canClose := model.RequestClose()
			wantClose := scenario == "empty" || scenario == "copied" || scenario == "deleted all" || scenario == "cleared"
			assert.Equal(t, wantClose, canClose)
			assert.Equal(t, !wantClose, model.confirmation != nil)
		})
	}
}

func TestCloseConfirmationKeepsReviewByDefaultAndOnEscape(t *testing.T) {
	for _, intent := range []intents.Intent{intents.Apply{}, intents.Cancel{}} {
		model := New(nil, "")
		model.addComment(Comment{Text: "keep me"})
		_, canClose := model.RequestClose()
		require.False(t, canClose)
		assert.Equal(t, "comment.confirmation", string(model.Scopes()[0].Name))
		assert.Contains(t, test.Stripped(test.RenderImmediate(model, 80, 20)), "Discard uncopied comments?")

		cmd, handled := model.HandleIntent(intent)
		require.True(t, handled)
		require.NotNil(t, cmd)
		model.Update(cmd())
		assert.Nil(t, model.confirmation)
		require.Len(t, model.comments.All(), 1)
		assert.Equal(t, "keep me", model.comments.All()[0].Text)
		_, canClose = model.RequestClose()
		assert.False(t, canClose, "keeping the review must not mark comments as copied")
	}
}

func TestCloseConfirmationDiscardsOnlyWhenSelected(t *testing.T) {
	model := New(nil, "")
	model.addComment(Comment{Text: "note"})
	model.RequestClose()
	for _, intent := range []intents.Intent{intents.CommentClear{}, intents.CommentCopy{}, intents.CommentAdd{}} {
		cmd, handled := model.HandleIntent(intent)
		assert.True(t, handled)
		assert.Nil(t, cmd)
	}
	assert.Len(t, model.comments.All(), 1)
	assert.Zero(t, model.copiedVersion)
	assert.False(t, model.editing)

	model.HandleIntent(intents.OptionSelect{Delta: 1})
	cmd, handled := model.HandleIntent(intents.Apply{})
	require.True(t, handled)
	require.NotNil(t, cmd)
	assert.Equal(t, common.CloseViewMsg{Applied: true}, cmd())
}

func TestRangeReviewsTheChangesBetweenTwoRevisions(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	defer runner.Verify()
	runner.Expect(jj.CommentDiffRange("fork", "feature")).SetOutput([]byte(`diff --git a/gone.go b/gone.go
deleted file mode 100644
--- a/gone.go
+++ /dev/null
@@ -1 +0,0 @@
-old`))
	runner.Expect(jj.FileShow("fork", "gone.go")).SetOutput([]byte("old"))

	model := NewRange(test.NewTestContext(runner), "fork", "feature")
	require.Nil(t, model.Update(model.Init()()))
	assert.Contains(t, test.Stripped(test.RenderImmediate(model, 80, 10)), "feature · fork..feature")

	cmd, _ := model.HandleIntent(intents.CommentTogglePresentation{})
	require.Nil(t, model.Update(cmd()))
	assert.Equal(t, []string{"old"}, model.currentFile().Content, "a deleted file is read where the range starts")

	canNavigate, _ := model.QueryState("can_navigate_revisions")
	assert.Equal(t, false, canNavigate)
	cmd, handled := model.HandleIntent(intents.CommentNavigateParent{})
	assert.True(t, handled)
	assert.Nil(t, cmd, "a range has no parent to move to")
}
