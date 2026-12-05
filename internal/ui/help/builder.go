package help

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/ui/actionmeta"
	keybindings "github.com/idursun/jjui/internal/ui/bindings"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/dispatch"
)

// Entry is a status-help key entry rendered as "key description".
type Entry struct {
	Action     string
	Label      string
	Desc       string
	Overridden bool
	Disabled   bool
}

// ScopeGroup is a named group of help entries for a single scope.
type ScopeGroup struct {
	Name    string
	Entries []Entry
}

// FlatEntries returns all entries from a slice of groups in order.
func FlatEntries(groups []ScopeGroup) []Entry {
	var entries []Entry
	for _, g := range groups {
		entries = append(entries, g.Entries...)
	}
	return entries
}

func buildFromBindings(
	scope keybindings.ScopeName,
	bindings []config.BindingConfig,
	isAvailable func(config.BindingConfig) bool,
) []Entry {
	entries := make([]Entry, 0)
	seenActions := map[string]struct{}{}

	for i, b := range slices.Backward(bindings) {

		if keybindings.ScopeName(strings.TrimSpace(b.Scope)) != scope {
			continue
		}
		if reboundLater(bindings, i, isAvailable) {
			continue
		}
		action := keybindings.Action(strings.TrimSpace(b.Action))
		if action == "" {
			continue
		}
		identity := string(action)
		if len(b.Args) > 0 {
			if data, err := json.Marshal(b.Args); err == nil {
				identity += "\x00" + string(data)
			}
		}
		if _, seen := seenActions[identity]; seen {
			continue
		}

		label := BindingLabel(b)
		if label == "" {
			continue
		}

		desc := strings.TrimSpace(b.Desc)
		if desc == "" {
			desc = descFromAction(string(action))
		}
		entries = append(entries, Entry{
			Action:   string(action),
			Label:    label,
			Desc:     desc,
			Disabled: isAvailable != nil && !isAvailable(b),
		})
		seenActions[identity] = struct{}{}
	}

	// Reverse to restore original order
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}

	return entries
}

// reboundLater reports whether active later bindings in the same scope take
// every key of bindings[i], which the dispatcher then never resolves to it.
func reboundLater(bindings []config.BindingConfig, i int, isActive func(config.BindingConfig) bool) bool {
	b := bindings[i]
	if len(b.Key) == 0 {
		return false
	}
	scope := strings.TrimSpace(b.Scope)
	for _, key := range b.Key {
		taken := slices.ContainsFunc(bindings[i+1:], func(later config.BindingConfig) bool {
			return strings.TrimSpace(later.Scope) == scope &&
				slices.Contains(later.Key, key) &&
				(isActive == nil || isActive(later))
		})
		if !taken {
			return false
		}
	}
	return true
}

// BuildGroupedFromBindingsWithAvailability preserves currently unavailable
// bindings in the help output and marks them disabled.
func BuildGroupedFromBindingsWithAvailability(
	scopes []keybindings.ScopeName,
	bindings []config.BindingConfig,
	isAvailable func(config.BindingConfig) bool,
) []ScopeGroup {
	return buildGroupedFromBindings(scopes, bindings, isAvailable)
}

func buildGroupedFromBindings(
	scopes []keybindings.ScopeName,
	bindings []config.BindingConfig,
	isAvailable func(config.BindingConfig) bool,
) []ScopeGroup {
	var groups []ScopeGroup
	for _, scope := range scopes {
		entries := buildFromBindings(scope, bindings, isAvailable)
		if len(entries) > 0 {
			groups = append(groups, ScopeGroup{
				Name:    ScopeDisplayName(string(scope)),
				Entries: entries,
			})
		}
	}
	return groups
}

// MarkOverriddenKeys marks entries in outer groups as overridden when an inner
// group binds the same key label.
func MarkOverriddenKeys(groups []ScopeGroup) {
	seenKeys := make(map[string]struct{})
	for i := range groups {
		for j := range groups[i].Entries {
			label := groups[i].Entries[j].Label
			if _, seen := seenKeys[label]; seen {
				groups[i].Entries[j].Overridden = true
			}
		}
		// After processing the group, add all its keys to seenKeys
		for _, e := range groups[i].Entries {
			if !e.Overridden && !e.Disabled {
				seenKeys[e.Label] = struct{}{}
			}
		}
	}
}

// BuildFromContinuations returns sequence continuation entries, sorted for stable display.
func BuildFromContinuations(continuations []dispatch.Continuation) []Entry {
	if len(continuations) == 0 {
		return nil
	}
	entries := make([]Entry, 0, len(continuations))
	for _, continuation := range continuations {
		desc := strings.TrimSpace(continuation.Desc)
		if desc == "" {
			desc = descFromAction(string(continuation.Action))
		}
		if !continuation.IsLeaf {
			desc += " ..."
		}
		entries = append(entries, Entry{
			Label: NormalizeDisplayKey(continuation.Key),
			Desc:  desc,
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Label != entries[j].Label {
			return entries[i].Label < entries[j].Label
		}
		return entries[i].Desc < entries[j].Desc
	})
	return entries
}

func BindingLabel(binding config.BindingConfig) string {
	if len(binding.Key) > 0 {
		keys := make([]string, 0, len(binding.Key))
		for _, k := range binding.Key {
			keys = append(keys, NormalizeDisplayKey(k))
		}
		return strings.Join(keys, "/")
	}
	if len(binding.Seq) > 0 {
		keys := make([]string, 0, len(binding.Seq))
		for _, k := range binding.Seq {
			keys = append(keys, NormalizeDisplayKey(k))
		}
		return strings.Join(keys, " ")
	}
	return ""
}

func NormalizeDisplayKey(key string) string {
	key = strings.TrimSpace(key)
	switch strings.ToLower(key) {
	case " ":
		return "space"
	case "up":
		return "↑"
	case "down":
		return "↓"
	case "left":
		return "←"
	case "right":
		return "→"
	}
	return key
}

// descFromAction derives a human-readable description from the action token
// (last segment after '.'), replacing underscores with spaces.
func descFromAction(action string) string {
	token := action
	if idx := strings.LastIndexByte(action, '.'); idx >= 0 && idx < len(action)-1 {
		token = action[idx+1:]
	}
	if token == "" {
		return ""
	}
	return strings.ReplaceAll(token, "_", " ")
}

// WithCancelBindings adds the cancel key to each scope that has a cancel
// action but binds neither that action nor the cancel key itself, matching
// how the dispatcher routes the cancel key.
func WithCancelBindings(scopes []common.Scope, all []config.BindingConfig) []config.BindingConfig {
	added := CancelBindings(scopes, all)
	if len(added) == 0 {
		return all
	}
	return append(slices.Clone(all), added...)
}

// CancelBindings returns only the bindings WithCancelBindings adds.
func CancelBindings(scopes []common.Scope, all []config.BindingConfig) []config.BindingConfig {
	var cancelKeys config.StringList
	for _, b := range all {
		if strings.TrimSpace(b.Scope) == "ui" && strings.TrimSpace(b.Action) == "ui.cancel" {
			cancelKeys = append(cancelKeys, b.Key...)
		}
	}
	if len(cancelKeys) == 0 {
		return nil
	}
	var out []config.BindingConfig
	for _, s := range scopes {
		scope := string(s.Name)
		action, ok := actionmeta.CancelAction(scope)
		if !ok {
			continue
		}
		covered := slices.ContainsFunc(all, func(b config.BindingConfig) bool {
			if strings.TrimSpace(b.Scope) != scope {
				return false
			}
			return strings.TrimSpace(b.Action) == action || slices.ContainsFunc(b.Key, func(k string) bool { return slices.Contains(cancelKeys, k) })
		})
		if !covered {
			out = append(out, config.BindingConfig{Scope: scope, Action: action, Key: slices.Clone(cancelKeys), Desc: "cancel"})
		}
	}
	return out
}
