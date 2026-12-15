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

func TestDeprecatedConfigWarnings_PreviewCommands(t *testing.T) {
	content := `
[preview]
revision_command = ["show", "--color", "always"]
evolog_command = ["evolog"]
oplog_command = ["op", "show"]
file_command = ["diff"]
`
	warnings := DeprecatedConfigWarnings(content)
	assert.Equal(t, []string{
		"preview.revision_command is no longer supported; use [preview.object.revision] command, with $object.change_id, $object.commit_id or $object.value",
		"preview.evolog_command is no longer supported; use [preview.object.evolog] command, with $object.change_id, $object.commit_id or $object.value",
		"preview.oplog_command is no longer supported; use [preview.object.operation] command, with $object.change_id, $object.commit_id or $object.value",
		"preview.file_command is no longer supported; use [preview.object.file] command, with $object.change_id, $object.commit_id or $object.value",
	}, warnings)
}

func TestDeprecatedConfigWarnings_RemovedKeys(t *testing.T) {
	content := `
[bookmark]
interactive_bookmark_pane = true

[revisions]
log_batching = true
`
	warnings := DeprecatedConfigWarnings(content)
	assert.Equal(t, []string{
		"[bookmark] interactive_bookmark_pane is no longer supported; the bookmark pane has been removed",
		"revisions.log_batching is no longer supported; the log always streams",
	}, warnings)
}
