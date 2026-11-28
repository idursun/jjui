package dispatch

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/ui/bindings"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/stretchr/testify/require"
)

func createScopes(scopeNames ...bindings.ScopeName) []common.Scope {
	scopes := make([]common.Scope, 0, len(scopeNames))
	for _, scope := range scopeNames {
		scopes = append(scopes, common.Scope{Name: scope, Leak: common.LeakAll})
	}
	return scopes
}

func TestValidateBindings_KeyAndSeqExclusive(t *testing.T) {
	err := bindings.ValidateBindings([]bindings.Binding{{
		Action: "open_git",
		Scope:  "revisions",
		Key:    []string{"g"},
		Seq:    []string{"g", "p"},
	}})
	require.Error(t, err)
}

func TestDispatcher_ResolvesSingleKeyByScopePrecedence(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "global_action", Scope: "ui", Key: []string{"x"}},
		{Action: "inner_action", Scope: "revisions", Key: []string{"x"}},
	})
	require.NoError(t, err)

	result := d.Resolve(runeKey('x'), createScopes("revisions", "ui"))
	require.True(t, result.Consumed)
	require.False(t, result.Pending)
	require.Equal(t, bindings.Action("inner_action"), result.Action)
}

func TestDispatcher_SequencePrefixWinsOverSingleKey(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "open_git", Scope: "revisions", Key: []string{"g"}},
		{Action: "git_push", Scope: "revisions", Seq: []string{"g", "p"}},
	})
	require.NoError(t, err)

	first := d.Resolve(runeKey('g'), createScopes("revisions"))
	require.True(t, first.Consumed)
	require.True(t, first.Pending)
	require.Empty(t, first.Action)
	require.Len(t, first.Continuations, 1)
	require.Equal(t, "p", first.Continuations[0].Key)

	second := d.Resolve(runeKey('p'), createScopes("revisions"))
	require.True(t, second.Consumed)
	require.False(t, second.Pending)
	require.Equal(t, bindings.Action("git_push"), second.Action)
}

func TestDispatcher_SwallowsMismatchedContinuationAndResets(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "git_push", Scope: "revisions", Seq: []string{"g", "p"}},
		{Action: "open_git", Scope: "revisions", Key: []string{"g"}},
	})
	require.NoError(t, err)

	first := d.Resolve(runeKey('g'), createScopes("revisions"))
	require.True(t, first.Pending)

	mismatch := d.Resolve(runeKey('x'), createScopes("revisions"))
	require.True(t, mismatch.Consumed)
	require.False(t, mismatch.Pending)
	require.Empty(t, mismatch.Action)

	// Sequence state is reset; g starts sequence mode again.
	again := d.Resolve(runeKey('g'), createScopes("revisions"))
	require.True(t, again.Pending)
}

func TestDispatcher_CancelSequenceWithEsc(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{{Action: "git_push", Scope: "revisions", Seq: []string{"g", "p"}}})
	require.NoError(t, err)

	first := d.Resolve(runeKey('g'), createScopes("revisions"))
	require.True(t, first.Pending)

	cancel := d.Resolve(tea.KeyPressMsg{Code: tea.KeyEsc}, createScopes("revisions"))
	require.True(t, cancel.Consumed)
	require.False(t, cancel.Pending)
	require.Empty(t, cancel.Action)
}

func TestDispatcher_ResolvesSpaceAliasForSingleKey(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "toggle_select", Scope: "revisions", Key: []string{"space"}},
	})
	require.NoError(t, err)

	result := d.Resolve(runeKey(' '), createScopes("revisions"))
	require.True(t, result.Consumed)
	require.False(t, result.Pending)
	require.Equal(t, bindings.Action("toggle_select"), result.Action)
}

func TestDispatcher_ResolvesSpaceAliasInSequence(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "do_thing", Scope: "ui", Seq: []string{"w", "space"}},
	})
	require.NoError(t, err)

	first := d.Resolve(runeKey('w'), createScopes("ui"))
	require.True(t, first.Consumed)
	require.True(t, first.Pending)

	second := d.Resolve(runeKey(' '), createScopes("ui"))
	require.True(t, second.Consumed)
	require.False(t, second.Pending)
	require.Equal(t, bindings.Action("do_thing"), second.Action)
}

func TestDispatcher_ResolvesBindingArgs(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "apply", Scope: "revisions.squash", Key: []string{"enter"}, Args: map[string]any{"force": true}},
	})
	require.NoError(t, err)

	result := d.Resolve(tea.KeyPressMsg{Code: tea.KeyEnter}, createScopes("revisions.squash"))
	require.True(t, result.Consumed)
	require.False(t, result.Pending)
	require.Equal(t, bindings.Action("apply"), result.Action)
	require.Equal(t, true, result.Args["force"])
}

func TestDispatcher_ResolvesThreeKeySequence(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "open_bookmarks", Scope: "ui", Seq: []string{"g", "p", "f"}},
	})
	require.NoError(t, err)

	first := d.Resolve(runeKey('g'), createScopes("ui"))
	require.True(t, first.Consumed)
	require.True(t, first.Pending)
	require.Len(t, first.Continuations, 1)
	require.Equal(t, "p", first.Continuations[0].Key)

	second := d.Resolve(runeKey('p'), createScopes("ui"))
	require.True(t, second.Consumed)
	require.True(t, second.Pending)
	require.Len(t, second.Continuations, 1)
	require.Equal(t, "f", second.Continuations[0].Key)

	third := d.Resolve(runeKey('f'), createScopes("ui"))
	require.True(t, third.Consumed)
	require.False(t, third.Pending)
	require.Equal(t, bindings.Action("open_bookmarks"), third.Action)
}

func TestDispatcher_ResolvesFromDeepScopeChainByPrecedence(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "global_action", Scope: "ui", Key: []string{"x"}},
		{Action: "preview_action", Scope: "preview", Key: []string{"x"}},
		{Action: "quick_search_action", Scope: "quick_search", Key: []string{"x"}},
		{Action: "operation_action", Scope: "revisions.rebase", Key: []string{"x"}},
	})
	require.NoError(t, err)

	result := d.Resolve(runeKey('x'), createScopes("revisions.rebase", "quick_search", "preview", "ui"))
	require.True(t, result.Consumed)
	require.False(t, result.Pending)
	require.Equal(t, bindings.Action("operation_action"), result.Action)
}

func TestDispatcher_SequencePrefixCollisionAcrossScopes_InnerScopeWins(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "global_git_push", Scope: "ui", Seq: []string{"g", "p"}},
		{Action: "revisions_git_push", Scope: "revisions", Seq: []string{"g", "p"}},
	})
	require.NoError(t, err)

	first := d.Resolve(runeKey('g'), createScopes("revisions", "ui"))
	require.True(t, first.Consumed)
	require.True(t, first.Pending)

	second := d.Resolve(runeKey('p'), createScopes("revisions", "ui"))
	require.True(t, second.Consumed)
	require.False(t, second.Pending)
	require.Equal(t, bindings.Action("revisions_git_push"), second.Action)
}

func TestDispatcher_DuplicateKeySameScope_LastBindingWins(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "first_action", Scope: "revisions", Key: []string{"x"}},
		{Action: "second_action", Scope: "revisions", Key: []string{"x"}},
	})
	require.NoError(t, err)

	result := d.Resolve(runeKey('x'), createScopes("revisions"))
	require.True(t, result.Consumed)
	require.False(t, result.Pending)
	require.Equal(t, bindings.Action("second_action"), result.Action)
}

func runeKey(r rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Text: string(r), Code: r}
}

type conditionState map[string]any

func (s conditionState) QueryState(name string) (any, bool) { value, ok := s[name]; return value, ok }

func TestDispatcher_DisabledBindingFallsThroughByScopeAndBindingOrder(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "outer", Scope: "ui", Key: []string{"x"}},
		{Action: "fallback", Scope: "revisions", Key: []string{"x"}},
		{Action: "conditional", Scope: "revisions", Key: []string{"x"}, When: "revisions.has_bookmark"},
	})
	require.NoError(t, err)
	d.SetStateProvider(conditionState{"revisions.has_bookmark": false})
	got := d.Resolve(runeKey('x'), createScopes("revisions", "ui"))
	require.Equal(t, bindings.Action("fallback"), got.Action)
	d.SetStateProvider(conditionState{"revisions.has_bookmark": true})
	got = d.Resolve(runeKey('x'), createScopes("revisions", "ui"))
	require.Equal(t, bindings.Action("conditional"), got.Action)
}

func TestDispatcher_ConditionsFilterSequenceCandidatesAndContinuations(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "conditional", Scope: "revisions", Seq: []string{"g", "x"}, When: "revisions.enabled"},
		{Action: "fallback", Scope: "revisions", Seq: []string{"g", "p"}},
	})
	require.NoError(t, err)
	d.SetStateProvider(conditionState{"revisions.enabled": true})
	first := d.Resolve(runeKey('g'), createScopes("revisions"))
	require.Len(t, first.Continuations, 2)
	d.SetStateProvider(conditionState{"revisions.enabled": false})
	require.Len(t, d.Continuations(createScopes("revisions")), 1)
	d.SetStateProvider(conditionState{"revisions.enabled": true})
	require.Len(t, d.Continuations(createScopes("revisions")), 2)
	result := d.Resolve(runeKey('x'), createScopes("revisions"))
	require.Equal(t, bindings.Action("conditional"), result.Action)
	require.True(t, result.Consumed)
}

func TestDispatcher_CancelKeyRunsTheNearestScopeCancelAction(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "ui.cancel", Scope: "ui", Key: []string{"ctrl+g"}},
		{Action: "revisions.rebase.set_target", Scope: "revisions.rebase", Key: []string{"o"}},
	})
	require.NoError(t, err)
	ctrlG := tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl}

	got := d.Resolve(ctrlG, createScopes("revisions.rebase", "revisions.nav", "revisions", "ui"))
	require.Equal(t, bindings.Action("revisions.rebase.cancel"), got.Action)
	require.Equal(t, bindings.ScopeName("revisions.rebase"), got.Scope)

	// a blocking scope runs its own cancel action
	blocking := []common.Scope{{Name: "help.filter_input", Leak: common.LeakNone}, {Name: "help", Leak: common.LeakNone}}
	got = d.Resolve(ctrlG, blocking)
	require.Equal(t, bindings.Action("help.filter_input.cancel"), got.Action)

	// a scope without its own cancel action leaves the key to outer scopes
	got = d.Resolve(ctrlG, createScopes("revisions.bookmark", "revset.bookmarks", "revisions", "ui"))
	require.Equal(t, bindings.Action("revset.bookmarks.cancel"), got.Action)

	// scopes with no cancel action anywhere pass the key outward
	got = d.Resolve(ctrlG, createScopes("ui.preview", "ui"))
	require.Equal(t, bindings.Action("ui.cancel"), got.Action)

	// the old default key no longer cancels
	got = d.Resolve(tea.KeyPressMsg{Code: tea.KeyEsc}, createScopes("revisions.rebase", "ui"))
	require.Empty(t, got.Action)
}

func TestDispatcher_ScopeBindingForTheCancelKeyWins(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "ui.cancel", Scope: "ui", Key: []string{"esc"}},
		{Action: "oplog.diff", Scope: "oplog", Key: []string{"esc"}},
	})
	require.NoError(t, err)

	got := d.Resolve(tea.KeyPressMsg{Code: tea.KeyEsc}, createScopes("oplog", "ui"))
	require.Equal(t, bindings.Action("oplog.diff"), got.Action)
}

func TestDispatcher_CancelKeyAbortsPendingSequence(t *testing.T) {
	d, err := NewDispatcher([]bindings.Binding{
		{Action: "ui.cancel", Scope: "ui", Key: []string{"ctrl+g"}},
		{Action: "do_thing", Scope: "ui", Seq: []string{"w", "x"}},
	})
	require.NoError(t, err)

	require.True(t, d.Resolve(runeKey('w'), createScopes("ui")).Pending)
	got := d.Resolve(tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl}, createScopes("ui"))
	require.True(t, got.Consumed)
	require.False(t, got.Pending)
	require.Empty(t, got.Action)
}
