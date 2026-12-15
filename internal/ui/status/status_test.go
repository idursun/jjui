package status

import (
	"strings"
	"testing"

	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/ui/actions"
	keybindings "github.com/idursun/jjui/internal/ui/bindings"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/dispatch"
	"github.com/idursun/jjui/internal/ui/help"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type statusTestState map[string]any

func (s statusTestState) QueryState(name string) (any, bool) {
	value, ok := s[name]
	return value, ok
}

func (statusTestState) Selection() common.SelectionSnapshot { return common.SelectionSnapshot{} }

func TestSync_KeepsUnavailableBindingsCrossedOutInExpandedHelp(t *testing.T) {
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })
	config.Current = &config.Config{Bindings: []config.BindingConfig{
		{Action: "revisions.diff", Scope: "revisions", Key: config.StringList{"d"}},
		{Action: "revisions.refresh", Scope: "revisions", Key: config.StringList{"r"}},
		{Action: "custom.selection", Scope: "revisions", Key: config.StringList{"x"}, When: "revisions.has_selection"},
	}}

	state := statusTestState{
		"revisions.has_revision":  false,
		"revisions.is_empty":      true,
		"revisions.has_selection": false,
	}
	ctx := &context.MainContext{Histories: config.NewHistories()}
	ctx.SetStateProvider(state)
	m := New(ctx)
	dispatcher, err := dispatch.NewDispatcher(config.BindingsToRuntime(config.Current.Bindings))
	require.NoError(t, err)
	dispatcher.SetStateProvider(state)
	m.SetActionEnabled(dispatcher.ActionEnabled)
	m.Sync([]common.Scope{{Name: actions.ScopeRevisions}}, nil)

	entries := m.Help()[0].Entries
	assert.True(t, entries[0].Disabled, "diff should remain visible but unavailable")
	assert.False(t, entries[1].Disabled, "refresh is always available")
	assert.True(t, entries[2].Disabled, "selection-only binding should remain visible but unavailable")

	state["revisions.has_revision"] = true
	state["revisions.is_empty"] = false
	state["revisions.has_selection"] = true
	m.Sync([]common.Scope{{Name: actions.ScopeRevisions}}, nil)
	for _, entry := range m.Help()[0].Entries {
		assert.False(t, entry.Disabled, "%s became available", entry.Label)
	}
}

func TestBuildHelpGrid_ColumnMajorOrder(t *testing.T) {
	var items []helpItem
	for _, label := range []string{"A", "B", "C", "D", "E", "F"} {
		items = append(items, helpItem{label: label})
	}

	var rows [][]string
	for _, line := range buildHelpGrid(items, 1, 9) {
		var labels []string
		for _, item := range line.items {
			labels = append(labels, item.label)
		}
		rows = append(rows, labels)
	}

	assert.Equal(t, [][]string{{"A", "C", "E"}, {"B", "D", "F"}}, rows)
}

func TestCollectGroupEntriesStrikesDisabledAndOverriddenEntries(t *testing.T) {
	entries := []help.Entry{
		{Label: "x", Desc: "unavailable", Disabled: true},
		{Label: "y", Desc: "overridden", Overridden: true},
		{Label: "z", Desc: "available"},
	}

	items, _ := collectGroupEntries(entries)
	assert.Equal(t, []helpItem{
		{label: "x", desc: "unavailable", off: true},
		{label: "y", desc: "overridden", off: true},
		{label: "z", desc: "available"},
	}, items)
}

func TestModel_ViewRectShowsMode(t *testing.T) {
	ctx := &context.MainContext{Histories: config.NewHistories()}
	m := New(ctx)
	m.mode = "diff"

	dl := render.NewDisplayContext()
	m.ViewRect(dl, layout.NewBox(layout.Rect(0, 0, 40, 1)))
	rendered := test.RenderDisplay(dl, 40, 1)

	assert.Contains(t, rendered, "diff")
}

func TestModel_PromptScopesHideMode(t *testing.T) {
	for _, scope := range []keybindings.ScopeName{actions.ScopeStatusInput, actions.ScopeQuickSearchInput} {
		m := New(&context.MainContext{Histories: config.NewHistories()})
		m.mode = "revisions"
		m.Sync([]common.Scope{{Name: scope, Leak: common.LeakNone}}, nil)
		assert.Empty(t, m.Mode(), scope)

		m.setHelp([]help.Entry{{Label: "esc", Desc: "cancel"}})
		dl := render.NewDisplayContext()
		m.ViewRect(dl, layout.NewBox(layout.Rect(0, 0, 40, 1)))
		assert.True(t, strings.HasPrefix(test.RenderDisplay(dl, 40, 1), " esc cancel"), scope)
	}
}

func TestModel_ViewRectExpandedHelpLeavesMainViewVisible(t *testing.T) {
	ctx := &context.MainContext{Histories: config.NewHistories()}
	m := New(ctx)
	entries := make([]help.Entry, 20)
	for i := range entries {
		entries[i] = help.Entry{Label: "k", Desc: "entry"}
	}
	m.setHelp(entries)
	m.SetStatusExpanded(true)

	dl := render.NewDisplayContext()
	m.ViewRect(dl, layout.NewBox(layout.Rect(0, 4, 20, 1)))
	rendered := test.RenderDisplay(dl, 20, 5)
	lines := strings.Split(rendered, "\n")

	assert.NotContains(t, lines[0], "entry")
	assert.Contains(t, rendered, "full help")
}

func TestModel_HintKeysResolveByAction(t *testing.T) {
	groups := []help.ScopeGroup{{Name: "ui", Entries: []help.Entry{
		{Action: "ui.expand_status", Label: "ctrl+h", Desc: "expand status help"},
		{Action: "ui.open_help", Label: "f2", Desc: "help"},
	}}}
	assert.Equal(t, "ctrl+h", expandStatusKey(groups))
	assert.Equal(t, "f2", fullHelpKey(groups))

	groups[0].Entries[0].Overridden = true
	groups[0].Entries[1].Disabled = true
	assert.Equal(t, "?", expandStatusKey(groups))
	assert.Equal(t, "f1", fullHelpKey(groups))
}

func TestModel_HintKeysFollowReboundBindings(t *testing.T) {
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })
	config.Current = &config.Config{Bindings: []config.BindingConfig{
		{Action: "ui.expand_status", Scope: "ui", Key: config.StringList{"ctrl+h"}, Desc: "expand status help"},
		{Action: "ui.open_help", Scope: "ui", Key: config.StringList{"f2"}, Desc: "help"},
	}}
	groups := help.BuildGroupedFromBindingsWithAvailability([]keybindings.ScopeName{"ui"}, config.Current.Bindings, nil)
	assert.Equal(t, "ctrl+h", expandStatusKey(groups))
	assert.Equal(t, "f2", fullHelpKey(groups))
}

func TestSync_AddsTheCancelKeyToScopesThatDoNotBindIt(t *testing.T) {
	previous := config.Current
	t.Cleanup(func() { config.Current = previous })
	config.Current = &config.Config{Bindings: []config.BindingConfig{
		{Action: "ui.cancel", Scope: "ui", Key: config.StringList{"esc"}},
		{Action: "diff.show", Scope: "diff", Key: config.StringList{"s"}},
		{Action: "revisions.refresh", Scope: "revisions", Key: config.StringList{"r"}},
	}}

	ctx := &context.MainContext{Histories: config.NewHistories()}
	ctx.SetStateProvider(statusTestState{})
	m := New(ctx)
	m.Sync([]common.Scope{{Name: "diff", Leak: common.LeakNone}}, nil)

	var labels []string
	for _, group := range m.Help() {
		for _, entry := range group.Entries {
			labels = append(labels, entry.Label+" "+entry.Desc)
		}
	}
	assert.Equal(t, []string{"s show", "esc cancel"}, labels)
}

func TestBarItems_FoldsSequencesSharingAFirstKey(t *testing.T) {
	items := barItems([]help.Entry{
		{Label: "l", Desc: "next object"},
		{Label: "i b", Desc: "bookmark", Prefix: "i"},
		{Label: "i t", Desc: "tag", Prefix: "i"},
		{Label: "i x", Desc: "conflict", Prefix: "i", Disabled: true},
		{Label: "i a", Desc: "author", Prefix: "i"},
		{Label: "b", Desc: "bookmarks"},
		{Label: "g p", Desc: "push", Prefix: "g"},
	})

	assert.Equal(t, []helpItem{
		{label: "l", desc: "next object"},
		{label: "i", desc: "bookmark, tag, …"},
		{label: "b", desc: "bookmarks"},
		{label: "g", desc: "push"},
	}, items)
}
