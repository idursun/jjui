package help

import (
	"testing"

	"github.com/idursun/jjui/internal/config"
	keybindings "github.com/idursun/jjui/internal/ui/bindings"
	"github.com/idursun/jjui/internal/ui/dispatch"
	"github.com/stretchr/testify/assert"
)

func TestBuildFromBindings_FiltersToScope(t *testing.T) {
	bindings := []config.BindingConfig{
		{Action: "revisions.move_down", Scope: "revisions", Key: config.StringList{"J"}},
		{Action: "revisions.apply", Scope: "revisions", Key: config.StringList{"enter"}},
		{Action: "git.next", Scope: "ui", Key: config.StringList{"j"}},
	}

	entries := buildFromBindings("revisions", bindings, nil)
	assert.Equal(t, []Entry{
		{Action: "revisions.move_down", Label: "J", Desc: "move down"},
		{Action: "revisions.apply", Label: "enter", Desc: "apply"},
	}, entries)
}

func TestBuildFromBindings_UsesConfiguredDescription(t *testing.T) {
	bindings := []config.BindingConfig{
		{Action: "revisions.apply", Desc: "run operation", Scope: "revisions", Key: config.StringList{"enter"}},
		{Action: "ui.cancel", Scope: "revisions", Key: config.StringList{"esc"}},
	}

	entries := buildFromBindings("revisions", bindings, nil)
	assert.Equal(t, []Entry{
		{Action: "revisions.apply", Label: "enter", Desc: "run operation"},
		{Action: "ui.cancel", Label: "esc", Desc: "cancel"},
	}, entries)
}

func TestBuildFromBindingsWithAvailability_MarksUnavailableBinding(t *testing.T) {
	entries := buildFromBindings("revisions", []config.BindingConfig{{
		Action: "revisions.diff",
		Scope:  "revisions",
		Key:    config.StringList{"d"},
	}}, func(config.BindingConfig) bool { return false })

	assert.Equal(t, []Entry{{Action: "revisions.diff", Label: "d", Desc: "diff", Disabled: true}}, entries)
}

func TestBuildFromBindings_OmitsActionAndBindingConditions(t *testing.T) {
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })
	config.Current = &config.Config{}

	config.Current.Bindings = []config.BindingConfig{{
		Action: "revisions.diff",
		Scope:  "revisions",
		Key:    config.StringList{"d"},
		When:   "revisions.has_selection",
	}}
	groups := buildGroups(config.Current.Bindings)
	entries := groups[0].Entries

	assert.Equal(t, []Entry{{
		Label: "d",
		Desc:  "diff",
	}}, entries)
}

func TestBuildFromBindings_SameScopeLastBindingWins(t *testing.T) {
	bindings := []config.BindingConfig{
		{Action: "revisions.open_details", Scope: "revisions", Key: config.StringList{"l"}},
		{Action: "revisions.move_down", Scope: "revisions", Key: config.StringList{"j"}},
		{Action: "revisions.open_details", Scope: "revisions", Key: config.StringList{"o"}},
	}

	entries := buildFromBindings("revisions", bindings, nil)
	assert.Equal(t, []Entry{
		{Action: "revisions.move_down", Label: "j", Desc: "move down"},
		{Action: "revisions.open_details", Label: "o", Desc: "open details"},
	}, entries)
}

func TestBuildFromBindings_SameActionDifferentArgsRemainActive(t *testing.T) {
	bindings := []config.BindingConfig{
		{Action: "revisions.rebase.set_source", Scope: "revisions.rebase", Key: config.StringList{"r"}, Desc: "source: revision", Args: map[string]any{"source": "revision"}},
		{Action: "revisions.rebase.set_source", Scope: "revisions.rebase", Key: config.StringList{"shift+b"}, Desc: "source: branch", Args: map[string]any{"source": "branch"}},
		{Action: "revisions.rebase.set_source", Scope: "revisions.rebase", Key: config.StringList{"s"}, Desc: "source: descendants", Args: map[string]any{"source": "descendants"}},
	}

	entries := buildFromBindings("revisions.rebase", bindings, nil)
	assert.Equal(t, []Entry{
		{Action: "revisions.rebase.set_source", Label: "r", Desc: "source: revision"},
		{Action: "revisions.rebase.set_source", Label: "shift+b", Desc: "source: branch"},
		{Action: "revisions.rebase.set_source", Label: "s", Desc: "source: descendants"},
	}, entries)
}

func TestBuildFromBindings_SameScopeDifferentActionsWithSameLeaf(t *testing.T) {
	bindings := []config.BindingConfig{
		{Action: "revset.edit", Scope: "revisions", Key: config.StringList{"shift+l"}, Desc: "revset"},
		{Action: "revisions.edit", Scope: "revisions", Key: config.StringList{"e"}, Desc: "edit"},
	}

	entries := buildFromBindings("revisions", bindings, nil)
	assert.Equal(t, []Entry{
		{Action: "revset.edit", Label: "shift+l", Desc: "revset"},
		{Action: "revisions.edit", Label: "e", Desc: "edit"},
	}, entries)
}

func TestBuildGroupedFromBindings_GroupsByScope(t *testing.T) {
	bindings := []config.BindingConfig{
		{Action: "revisions.move_down", Scope: "revisions", Key: config.StringList{"j"}},
		{Action: "ui.quit", Scope: "ui", Key: config.StringList{"q"}},
	}
	scopes := []keybindings.ScopeName{"revisions", "ui"}

	groups := buildGroupedFromBindings(scopes, bindings, nil)
	assert.Len(t, groups, 2)
	assert.Equal(t, "Revisions", groups[0].Name)
	assert.Equal(t, "Global", groups[1].Name)
}

func TestMarkOverriddenKeys_MarksOuterDuplicates(t *testing.T) {
	groups := []ScopeGroup{
		{Name: "Inner", Entries: []Entry{{Label: "j", Desc: "move down"}}},
		{Name: "Outer", Entries: []Entry{{Label: "j", Desc: "scroll down"}, {Label: "q", Desc: "quit"}}},
	}
	MarkOverriddenKeys(groups)
	assert.False(t, groups[0].Entries[0].Overridden)
	assert.True(t, groups[1].Entries[0].Overridden)
	assert.False(t, groups[1].Entries[1].Overridden)
}

func TestMarkOverriddenKeys_DisabledInnerBindingDoesNotShadowOuterBinding(t *testing.T) {
	groups := []ScopeGroup{
		{Name: "Inner", Entries: []Entry{{Label: "j", Desc: "move down", Disabled: true}}},
		{Name: "Outer", Entries: []Entry{{Label: "j", Desc: "scroll down"}}},
	}

	MarkOverriddenKeys(groups)

	assert.True(t, groups[0].Entries[0].Disabled)
	assert.False(t, groups[0].Entries[0].Overridden)
	assert.False(t, groups[1].Entries[0].Overridden)
}

func TestBuildFromContinuations_KeepsBindingOrderAndAnnotatesNonLeaf(t *testing.T) {
	entries := BuildFromContinuations([]dispatch.Continuation{
		{Key: "g", Action: "ui.open_oplog", IsLeaf: false},
		{Key: "b", Action: "ui.open_bookmarks", IsLeaf: true},
	})

	assert.Equal(t, []Entry{
		{Label: "g", Desc: "open oplog ..."},
		{Label: "b", Desc: "open bookmarks"},
	}, entries)
}

func TestNormalizeDisplayKey_PrettyKeys(t *testing.T) {
	assert.Equal(t, "↑", NormalizeDisplayKey("up"))
	assert.Equal(t, "↓", NormalizeDisplayKey("down"))
	assert.Equal(t, "←", NormalizeDisplayKey("left"))
	assert.Equal(t, "→", NormalizeDisplayKey("right"))
	assert.Equal(t, "esc", NormalizeDisplayKey("esc"))
	assert.Equal(t, "enter", NormalizeDisplayKey("enter"))
}

func TestBuildGroups_HidesBindingWhoseKeyIsReboundInSameScope(t *testing.T) {
	bindings := []config.BindingConfig{
		{Action: "revisions.diff", Scope: "revisions", Key: config.StringList{"d"}},
		{Action: "revisions.refresh", Scope: "revisions", Key: config.StringList{"ctrl+r"}},
		{Action: "nvim_diff", Scope: "revisions", Key: config.StringList{"d"}, Desc: "show diff in nvim"},
	}

	groups := buildGroups(bindings)
	assert.Equal(t, []Entry{
		{Label: "ctrl+r", Desc: "refresh"},
		{Label: "d", Desc: "show diff in nvim"},
	}, groups[0].Entries)
}

func TestBuildFromBindings_HidesBindingWhoseKeyIsReboundInSameScope(t *testing.T) {
	bindings := []config.BindingConfig{
		{Action: "revisions.diff", Scope: "revisions", Key: config.StringList{"d"}},
		{Action: "nvim_diff", Scope: "revisions", Key: config.StringList{"d"}, Desc: "show diff in nvim"},
	}

	entries := buildFromBindings("revisions", bindings, nil)
	assert.Equal(t, []Entry{{Action: "nvim_diff", Label: "d", Desc: "show diff in nvim"}}, entries)
}

func TestBuildFromBindings_ConditionalReboundKeepsEarlierBinding(t *testing.T) {
	bindings := []config.BindingConfig{
		{Action: "revisions.diff", Scope: "revisions", Key: config.StringList{"d"}},
		{Action: "nvim_diff", Scope: "revisions", Key: config.StringList{"d"}, When: "revisions.has_selection"},
	}

	entries := buildFromBindings("revisions", bindings, func(b config.BindingConfig) bool { return b.When == "" })
	assert.Equal(t, []Entry{
		{Action: "revisions.diff", Label: "d", Desc: "diff"},
		{Action: "nvim_diff", Label: "d", Desc: "nvim diff", Disabled: true},
	}, entries)
}

func TestBuildFromBindings_PartiallyReboundKeysKeepBinding(t *testing.T) {
	bindings := []config.BindingConfig{
		{Action: "revisions.move_down", Scope: "revisions", Key: config.StringList{"j", "down"}},
		{Action: "custom", Scope: "revisions", Key: config.StringList{"j"}},
	}

	entries := buildFromBindings("revisions", bindings, nil)
	assert.Len(t, entries, 2)
}
