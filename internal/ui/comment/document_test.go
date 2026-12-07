package comment

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeletedFileFullPresentationUsesOldCoordinates(t *testing.T) {
	file := fileItem{
		Path:    "deleted.go",
		Patch:   &patchFile{OldPath: "deleted.go"},
		Content: []string{"first", "removed"},
	}
	source := reviewSource{file: &file, presentation: filePresentation}

	oldLines, newLines, snippet := source.CommentLocation(1, 1)
	assert.Equal(t, lineRange{Start: 2, End: 2}, oldLines)
	assert.Empty(t, newLines)
	assert.Equal(t, " removed", snippet)

	comment := Comment{OldLines: oldLines}
	assert.True(t, source.Contains(1, comment))
	assert.False(t, source.Contains(1, Comment{NewLines: oldLines}))
	assert.Equal(t, 1, mustAnchor(t, source, comment))

	diffFile := fileItem{
		Path: "deleted.go",
		Patch: &patchFile{
			OldPath: "deleted.go",
			Lines: []patchLine{
				{Kind: lineHunk},
				{Kind: lineRemoved, OldLine: 2},
			},
		},
	}
	diffSource := reviewSource{file: &diffFile, presentation: diffPresentation}
	assert.True(t, diffSource.Contains(1, comment))
	assert.Equal(t, 1, mustAnchor(t, diffSource, comment))
}

func TestFullPresentationKeepsNewCoordinatesForNonDeletedFiles(t *testing.T) {
	file := fileItem{
		Path:    "changed.go",
		Patch:   &patchFile{NewPath: "changed.go"},
		Content: []string{"first", "changed"},
	}
	source := reviewSource{file: &file, presentation: filePresentation}

	oldLines, newLines, _ := source.CommentLocation(1, 1)
	assert.Empty(t, oldLines)
	assert.Equal(t, lineRange{Start: 2, End: 2}, newLines)
	assert.True(t, source.Contains(1, Comment{NewLines: newLines}))
	assert.Equal(t, 1, mustAnchor(t, source, Comment{NewLines: newLines}))
}

func TestDeletedFileCommentRendersInFullPresentation(t *testing.T) {
	file := fileItem{
		Path:    "deleted.go",
		Patch:   &patchFile{OldPath: "deleted.go"},
		Content: []string{"first", "removed"},
	}
	document := reviewDocument{
		revision:     "change",
		files:        []fileItem{file},
		presentation: filePresentation,
	}
	comments := commentStore{}
	comments.Add(Comment{
		ChangeID: "change",
		File:     "deleted.go",
		OldLines: lineRange{Start: 2, End: 2},
		Text:     "review removed line",
	})

	renderer := newCommentRenderer(false)
	lines, _ := renderer.buildFileLines(commentViewState{
		document: &document,
		comments: &comments,
	}, file, 80)

	var rendered string
	for _, line := range lines {
		rendered += ansi.Strip(line.Content) + "\n"
	}
	assert.Contains(t, rendered, "comment: review removed line")
}

func mustAnchor(t *testing.T, source reviewSource, comment Comment) int {
	t.Helper()
	index, ok := source.Anchor(comment)
	require.True(t, ok)
	return index
}
