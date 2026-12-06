package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDeprecatedConfigWarnings(t *testing.T) {
	content := `
[keys]
up = ["k"]

[custom_commands]
"x" = { args = ["status"] }

[leader]
"gr" = { send = ["git", "remote"] }
`
	warnings := DeprecatedConfigWarnings(content)
	assert.Len(t, warnings, 2)
	assert.Contains(t, warnings[0], "[custom_commands]")
	assert.Contains(t, warnings[1], "[leader]")
}

func TestDeprecatedConfigWarnings_MovedKeys(t *testing.T) {
	content := `
limit = 10

[revisions]
limit = 20
`
	warnings := DeprecatedConfigWarnings(content)
	assert.Equal(t, []string{"limit has moved to [revisions] limit"}, warnings)
}

func TestDeprecatedConfigWarnings_PreviewSize(t *testing.T) {
	content := `
[preview]
width_percentage = 40.0
width_increment_percentage = 2.0
`
	warnings := DeprecatedConfigWarnings(content)
	assert.Equal(t, []string{
		"preview.width_percentage has been renamed to preview.size",
		"preview.width_increment_percentage has been renamed to preview.size_step",
	}, warnings)
}

func TestDeprecatedConfigWarnings_PreviewObjectNode(t *testing.T) {
	content := `
[preview.object.node]
command = ["show", "-r", "$object.change_id"]
`
	warnings := DeprecatedConfigWarnings(content)
	assert.Equal(t, []string{"[preview.object.node] has been renamed to [preview.object.revision]"}, warnings)
}
