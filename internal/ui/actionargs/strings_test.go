package actionargs

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStrings(t *testing.T) {
	v, ok := Strings([]any{"ci.skip", "merge_request.create"})
	assert.True(t, ok)
	assert.Equal(t, []string{"ci.skip", "merge_request.create"}, v)

	v, ok = Strings([]string{"ci.skip"})
	assert.True(t, ok)
	assert.Equal(t, []string{"ci.skip"}, v)

	_, ok = Strings([]any{"ci.skip", 1})
	assert.False(t, ok)

	_, ok = Strings("ci.skip")
	assert.False(t, ok)
}

func TestStringsArg(t *testing.T) {
	assert.Equal(t, []string{"ci.skip"}, StringsArg(map[string]any{"options": []any{"ci.skip"}}, "options"))
	assert.Nil(t, StringsArg(map[string]any{"options": []any{1}}, "options"))
	assert.Nil(t, StringsArg(nil, "options"))
}
