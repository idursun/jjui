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
	return warnings
}
