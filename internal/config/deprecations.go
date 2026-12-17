package config

import "github.com/BurntSushi/toml"

// DeprecatedConfigWarnings reports warnings for legacy config sections and keys that have moved or been renamed.
func DeprecatedConfigWarnings(content string) []string {
	type marker struct{}
	var decoded marker
	md, err := toml.Decode(content, &decoded)
	if err != nil {
		return nil
	}

	var warnings []string
	if md.IsDefined("custom_commands") {
		warnings = append(warnings, "[custom_commands] is no longer supported; define [[actions]] and [[bindings]] instead")
	}
	if md.IsDefined("leader") {
		warnings = append(warnings, "[leader] is no longer supported; use sequence bindings via [[bindings]].seq")
	}
	if md.IsDefined("limit") {
		warnings = append(warnings, "limit has moved to [revisions] limit")
	}
	if md.IsDefined("preview", "width_percentage") {
		warnings = append(warnings, "preview.width_percentage has been renamed to preview.size")
	}
	if md.IsDefined("preview", "width_increment_percentage") {
		warnings = append(warnings, "preview.width_increment_percentage has been renamed to preview.size_step")
	}
	if md.IsDefined("preview", "object", "node") {
		warnings = append(warnings, "[preview.object.node] has been renamed to [preview.object.revision]")
	}
	for _, key := range []struct{ old, replacement string }{
		{"revision_command", "revision"},
		{"evolog_command", "commit"},
		{"oplog_command", "operation"},
		{"file_command", "file"},
	} {
		if md.IsDefined("preview", key.old) {
			warnings = append(warnings, "preview."+key.old+" is no longer supported; use [preview.object."+key.replacement+"] command, with $object.change_id, $object.commit_id or $object.value")
		}
	}
	if md.IsDefined("bookmark", "interactive_bookmark_pane") {
		warnings = append(warnings, "[bookmark] interactive_bookmark_pane is no longer supported; the bookmark pane has been removed")
	}
	if md.IsDefined("revisions", "log_batching") {
		warnings = append(warnings, "revisions.log_batching is no longer supported; the log always streams")
	}
	return warnings
}
