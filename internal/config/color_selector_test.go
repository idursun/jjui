package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseColorSelector_NormalizesSelectedSyntax(t *testing.T) {
	tests := map[string]string{
		":selected":                         ":selected",
		"revisions:selected":                "revisions:selected",
		"revisions text:selected":           "revisions text:selected",
		"revset completion dimmed:selected": "revset completion dimmed:selected",
		"revisions text":                    "revisions text",
		// "selected" is an ordinary word, not a way to spell the variant.
		"selected":                "selected",
		"revisions selected text": "revisions selected text",
	}

	for input, expected := range tests {
		t.Run(input, func(t *testing.T) {
			assert.Equal(t, expected, ParseColorSelector(input).Key())
		})
	}
}

func TestParseColorSelector_LeavesUnknownStateSuffixUntouched(t *testing.T) {
	selector := ParseColorSelector("revisions text:focused")

	assert.False(t, selector.variant == SelectedVariant)
	assert.Equal(t, "revisions text:focused", selector.Key())
}
