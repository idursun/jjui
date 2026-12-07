package comment

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFormatCommentsMarkdown(t *testing.T) {
	comments := []Comment{
		{
			ChangeID: "first-change",
			File:     "first.go",
			NewLines: lineRange{Start: 4, End: 5},
			Snippet:  " old\n+new",
			Text:     "Use a clearer name.",
		},
		{
			ChangeID: "second-change",
			File:     "deleted.go",
			OldLines: lineRange{Start: 9, End: 9},
			Snippet:  "-removed",
			Text:     "Was this deletion intended?",
		},
	}

	assert.Equal(t,
		"### @first.go (new 4-5)\n\n"+
			"```diff\n old\n+new\n```\n\n"+
			"Use a clearer name.\n\n"+
			"### @deleted.go (old 9)\n\n"+
			"```diff\n-removed\n```\n\n"+
			"Was this deletion intended?",
		formatCommentsMarkdown(comments),
	)
}

func TestFormatCommentsMarkdownPreservesBothSides(t *testing.T) {
	comment := Comment{
		ChangeID: "mixed-change",
		File:     "example.go",
		OldLines: lineRange{Start: 12, End: 13},
		NewLines: lineRange{Start: 20, End: 21},
		Snippet:  " old\n-new\n+new",
		Text:     "Please keep this behavior aligned.",
	}

	assert.Equal(t,
		"### @example.go (old 12-13, new 20-21)\n\n"+
			"```diff\n old\n-new\n+new\n```\n\n"+
			"Please keep this behavior aligned.",
		formatCommentsMarkdown([]Comment{comment}),
	)
}
