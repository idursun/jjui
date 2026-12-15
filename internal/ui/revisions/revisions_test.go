package revisions

import (
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/parser"
	"github.com/idursun/jjui/internal/screen"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/graph"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/operations/squash"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModel_highlightChanges(t *testing.T) {
	model := Model{
		rows: []parser.Row{
			{Commit: &jj.Commit{ChangeId: "someother"}},
			{Commit: &jj.Commit{ChangeId: "nyqzpsmt"}},
		},
		output: `
Absorbed changes into these revisions:
  nyqzpsmt 8b1e95e3 change third file
Working copy now at: okrwsxvv 5233c94f (empty) (no description set)
Parent commit      : nyqzpsmt 8b1e95e3 change third file
`, err: nil,
	}
	model.highlightChanges()
	assert.False(t, model.rows[0].IsAffected)
	assert.True(t, model.rows[1].IsAffected)
}

var rows = []parser.Row{
	{
		Commit: &jj.Commit{ChangeId: "a", CommitId: "8"},
		Lines: []*parser.GraphRowLine{
			{
				Gutter:   parser.GraphGutter{Segments: []*screen.Segment{{Text: "|"}}},
				Segments: []*screen.Segment{{Text: "a"}},
				Flags:    parser.Revision,
			},
		},
	},
	{
		Commit: &jj.Commit{ChangeId: "b", CommitId: "9"},
		Lines: []*parser.GraphRowLine{
			{
				Gutter:   parser.GraphGutter{Segments: []*screen.Segment{{Text: "|"}}},
				Segments: []*screen.Segment{{Text: "b"}},
				Flags:    parser.Revision,
			},
		},
	},
}

type viewRectTrackingOp struct {
	name             string
	viewRectCalls    int
	viewRectOrder    *[]string
	selectedRevision *jj.Commit
	selectedFile     string
	selectedCommit   string
	state            map[string]any
}

func (o *viewRectTrackingOp) Init() tea.Cmd { return nil }

func (o *viewRectTrackingOp) Update(msg tea.Msg) tea.Cmd {
	if msg, ok := msg.(common.SelectionChangedMsg); ok {
		selected, ok := msg.Item.(common.SelectedRevision)
		if ok {
			o.selectedRevision = &jj.Commit{ChangeId: selected.ChangeId, CommitId: selected.CommitId}
		}
	}
	return nil
}

func (o *viewRectTrackingOp) ViewRect(_ *render.DisplayContext, _ layout.Box) {
	o.viewRectCalls++
	if o.viewRectOrder != nil {
		*o.viewRectOrder = append(*o.viewRectOrder, o.name)
	}
}

func (o *viewRectTrackingOp) RenderInline(*render.TextBuilder, *jj.Commit, operations.Anchor) {}
func (o *viewRectTrackingOp) BlockHeight(*jj.Commit, operations.Slot, int) int                { return 0 }
func (o *viewRectTrackingOp) RenderBlock(*render.DisplayContext, *jj.Commit, operations.Slot, layout.Rectangle) {
}

func (o *viewRectTrackingOp) Name() string { return o.name }

func (o *viewRectTrackingOp) QueryState(name string) (any, bool) {
	value, ok := o.state[name]
	return value, ok
}

func (o *viewRectTrackingOp) Selection() common.SelectionSnapshot {
	if o.selectedCommit != "" {
		return common.SelectionSnapshot{
			Highlighted: common.SelectedCommit{CommitId: o.selectedCommit},
		}
	}
	if o.selectedFile != "" && o.selectedRevision != nil {
		return common.SelectionSnapshot{
			Highlighted: common.SelectedFile{
				ChangeId: o.selectedRevision.GetChangeId(),
				CommitId: o.selectedRevision.CommitId,
				File:     jj.NewFileName(o.selectedFile),
			},
		}
	}
	return common.SelectionSnapshot{}
}

type embeddedClickMsg struct {
	index int
}

type embeddedClickOp struct {
	targetChangeID string
	height         int
}

func (o embeddedClickOp) Init() tea.Cmd { return nil }

func (o embeddedClickOp) Update(tea.Msg) tea.Cmd { return nil }

func (o embeddedClickOp) RenderInline(*render.TextBuilder, *jj.Commit, operations.Anchor) {}

func (o embeddedClickOp) RenderBlock(dl *render.DisplayContext, _ *jj.Commit, _ operations.Slot, rect layout.Rectangle) {
	for i := range o.height {
		index := i
		dl.AddInteractionFn(
			layout.Rect(rect.Min.X, rect.Min.Y+i, rect.Dx(), 1),
			func(tea.MouseMsg) tea.Msg { return embeddedClickMsg{index: index} },
			render.InteractionClick,
			0,
		)
	}
}

func (o embeddedClickOp) Name() string { return "embedded click" }

func (o embeddedClickOp) BlockHeight(commit *jj.Commit, slot operations.Slot, _ int) int {
	if commit == nil || commit.GetChangeId() != o.targetChangeID || slot != operations.SlotAfter {
		return 0
	}
	return o.height
}

func TestModel_Navigate(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.updateGraphRows(rows, "a", true)

	test.SimulateModel(model, model.Update(intents.Navigate{Delta: 1}))
	assert.Equal(t, "b", model.SelectedRevision().ChangeId)
	test.SimulateModel(model, model.Update(intents.Navigate{Delta: -1}))
	assert.Equal(t, "a", model.SelectedRevision().ChangeId)
}

// newStreamingModel returns a model with only rows[0] loaded and more rows pending.
func newStreamingModel(ctx *context.MainContext) *Model {
	model := New(ctx)
	model.updateGraphRows(rows[:1], "a", true)
	model.offScreenRows = slices.Clone(rows[:1]) // the batch handler appends; keep the shared fixture intact
	model.hasMore = true
	model.streamer = &graph.GraphStreamer{}
	return model
}

func TestModel_QuickSearchStreamsUntilMatchIsLoaded(t *testing.T) {
	model := newStreamingModel(test.NewTestContext(test.NewTestCommandRunner(t)))

	cmd := model.Update(common.QuickSearchMsg("b"))
	assert.NotNil(t, cmd, "should request more rows when no loaded row matches")
	assert.Equal(t, 0, model.cursor)

	model.Update(appendRowsBatchMsg{rows: rows[1:], hasMore: false})
	assert.Equal(t, 1, model.cursor, "cursor should land on the match once it is streamed in")

	cmd = model.Update(intents.QuickSearchCycle{})
	assert.Nil(t, cmd)
	assert.Equal(t, 1, model.cursor, "fully loaded search wraps around to the only match")
}

func TestModel_GoToTopAndBottom(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.updateGraphRows(rows, "a", true)

	test.SimulateModel(model, model.Update(intents.GoToBottom{}))
	assert.Equal(t, len(model.rows)-1, model.cursor)

	test.SimulateModel(model, model.Update(intents.GoToTop{}))
	assert.Equal(t, 0, model.cursor)
}

func TestModel_UpdateGraphRows_DoesNotPrefixMatchImplicitCurrentSelection(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.updateGraphRows([]parser.Row{
		{Commit: &jj.Commit{ChangeId: "66d7"}},
		{Commit: &jj.Commit{ChangeId: "66d"}},
	}, "66d7", true)

	model.updateGraphRows([]parser.Row{
		{Commit: &jj.Commit{ChangeId: "other"}},
		{Commit: &jj.Commit{ChangeId: "66d"}},
	}, "", true)

	assert.Equal(t, 0, model.cursor, "removed current revision must not prefix-match a similarly-starting revision")
	assert.Equal(t, "other", model.SelectedRevision().ChangeId)
}

func TestModel_UpdateGraphRows_DoesNotPrefixMatchExplicitSelection(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)

	model.updateGraphRows([]parser.Row{
		{Commit: &jj.Commit{ChangeId: "66d"}},
		{Commit: &jj.Commit{ChangeId: "other"}},
	}, "66d7", true)

	assert.Equal(t, 0, model.cursor, "explicit selection should fall back to the first row when the exact revision is gone")
	assert.Equal(t, "66d", model.SelectedRevision().ChangeId)
}

func TestModel_NavigateTo(t *testing.T) {
	tests := []struct {
		name         string
		initialRows  []parser.Row
		initial      string
		changeID     string
		resolved     []byte
		resolveErr   error
		wantSelected string
	}{
		{
			name:         "uses exact local change id without resolver",
			initialRows:  rows,
			initial:      "a",
			changeID:     "b",
			wantSelected: "b",
		},
		{
			name:         "uses exact local commit id without resolver",
			initialRows:  rows,
			initial:      "a",
			changeID:     "9",
			wantSelected: "b",
		},
		{
			name:         "resolves full commit id through jj",
			initialRows:  rows,
			initial:      "a",
			changeID:     "full-commit",
			resolved:     []byte("b;9"),
			wantSelected: "b",
		},
		{
			name:         "resolves full change id through jj",
			initialRows:  rows,
			initial:      "a",
			changeID:     "full-change",
			resolved:     []byte("b;9"),
			wantSelected: "b",
		},
		{
			name: "does not use prefix matching",
			initialRows: []parser.Row{
				{Commit: &jj.Commit{ChangeId: "66d", CommitId: "111"}},
				{Commit: &jj.Commit{ChangeId: "other", CommitId: "222"}},
			},
			initial:      "other",
			changeID:     "66d7",
			resolved:     []byte("missing;missing"),
			wantSelected: "other",
		},
		{
			name:         "no move when resolved revision not loaded",
			initialRows:  rows,
			initial:      "a",
			changeID:     "full-change",
			resolved:     []byte("missing;missingcommit"),
			wantSelected: "a",
		},
		{
			name:         "no move when resolver errors",
			initialRows:  rows,
			initial:      "a",
			changeID:     "ambiguous",
			resolveErr:   assert.AnError,
			wantSelected: "a",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			commandRunner := test.NewTestCommandRunner(t)
			if tc.resolved != nil || tc.resolveErr != nil {
				expectation := commandRunner.Expect(jj.ResolveRevisionID(tc.changeID))
				if tc.resolved != nil {
					expectation.SetOutput(tc.resolved)
				}
				if tc.resolveErr != nil {
					expectation.SetError(tc.resolveErr)
				}
			}
			defer commandRunner.Verify()

			ctx := test.NewTestContext(commandRunner)
			model := New(ctx)
			model.updateGraphRows(tc.initialRows, tc.initial, true)

			test.SimulateModel(model, model.Update(intents.Navigate{ChangeID: tc.changeID}))

			assert.Equal(t, tc.wantSelected, model.SelectedRevision().ChangeId)
		})
	}
}

func TestModel_OpenSquashSelectsTargetRevision(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(rows[0].Commit))).SetOutput([]byte("9"))
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := New(ctx)
	model.updateGraphRows(rows, "a", true)

	cmd := model.Update(intents.OpenSquash{})
	test.SimulateModel(model, cmd)

	assert.Equal(t, 1, model.cursor, "opening squash should move the cursor to the target revision")
	assert.True(t, model.Selection().Highlighted.Equal(common.SelectedRevision{
		ChangeId: rows[1].Commit.GetChangeId(),
		CommitId: rows[1].Commit.CommitId,
	}), "opening squash should update the revisions selection snapshot")
}

func TestModel_JumpToParentStreamsUntilParentIsLoaded(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(rows[0].Commit))).SetOutput([]byte("9"))
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := newStreamingModel(ctx)

	cmd := model.Update(intents.Navigate{Target: intents.TargetParent})
	assert.NotNil(t, cmd, "should request more rows when the parent is not loaded yet")
	assert.Equal(t, 0, model.cursor)

	model.Update(appendRowsBatchMsg{rows: rows[1:], hasMore: false})
	assert.Equal(t, 1, model.cursor, "cursor should land on the parent once it is streamed in")
	assert.Nil(t, model.pendingSeek)
}

func TestModel_NavigateToChangeIDStreamsUntilLoaded(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.ResolveRevisionID("full-change")).SetOutput([]byte("b;9"))
	defer commandRunner.Verify()

	model := newStreamingModel(test.NewTestContext(commandRunner))

	cmd := model.Update(intents.Navigate{ChangeID: "full-change"})
	assert.NotNil(t, cmd, "should request more rows when the revision is not loaded yet")
	assert.Equal(t, 0, model.cursor)

	model.Update(appendRowsBatchMsg{rows: rows[1:], hasMore: false})
	assert.Equal(t, 1, model.cursor)
}

func TestModel_NavigateToDivergentRevisionFallsBackToCommitID(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.ResolveRevisionID("some-bookmark")).SetOutput([]byte("xyz;c1"))
	defer commandRunner.Verify()

	model := newStreamingModel(test.NewTestContext(commandRunner))

	cmd := model.Update(intents.Navigate{ChangeID: "some-bookmark"})
	assert.NotNil(t, cmd)

	divergent := parser.Row{Commit: &jj.Commit{ChangeId: "xyz/0", CommitId: "c1"}}
	model.Update(appendRowsBatchMsg{rows: []parser.Row{divergent}, hasMore: false})
	assert.Equal(t, 1, model.cursor, "the commit id should match when the change id carries a divergence offset")
}

func TestModel_NavigateToLoadedChangeIDEnsuresCursorView(t *testing.T) {
	model := newStreamingModel(test.NewTestContext(test.NewTestCommandRunner(t)))
	model.ensureCursorView = false

	model.Update(intents.Navigate{ChangeID: "a"})
	assert.True(t, model.ensureCursorView)
}

func TestModel_NavigateWithoutStreamingOnlySearchesLoadedRows(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.ResolveRevisionID("full-change")).SetOutput([]byte("b;9"))
	defer commandRunner.Verify()

	model := newStreamingModel(test.NewTestContext(commandRunner))
	noStream := false

	cmd := model.Update(intents.Navigate{ChangeID: "full-change", AllowStream: &noStream})
	assert.Nil(t, cmd, "should not request more rows when streaming is not allowed")
	assert.Nil(t, model.pendingSeek)
	assert.Equal(t, 0, model.cursor)
}

func TestModel_JumpToParentWithoutParentDoesNotStream(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(rows[0].Commit))).SetOutput([]byte(""))
	defer commandRunner.Verify()

	model := newStreamingModel(test.NewTestContext(commandRunner))

	cmd := model.Update(intents.Navigate{Target: intents.TargetParent})
	assert.Nil(t, cmd)
	assert.Nil(t, model.pendingSeek)
}

func TestModel_JumpToWorkingCopyStreamsUntilLoaded(t *testing.T) {
	model := newStreamingModel(test.NewTestContext(test.NewTestCommandRunner(t)))

	cmd := model.Update(intents.Navigate{Target: intents.TargetWorkingCopy})
	assert.NotNil(t, cmd, "should request more rows when @ is not loaded yet")
	assert.Equal(t, 0, model.cursor)

	workingCopy := parser.Row{Commit: &jj.Commit{ChangeId: "w", CommitId: "7", IsWorkingCopy: true}}
	model.Update(appendRowsBatchMsg{rows: []parser.Row{workingCopy}, hasMore: false})
	assert.Equal(t, 1, model.cursor)
}

func TestModel_UpdateRevisionsPreservesEvologSelection(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.baseOp = &viewRectTrackingOp{name: "evolog", selectedCommit: "9"}
	model.updateGraphRows(rows, "a", true)

	const tag uint64 = 1
	model.tag.Store(tag)
	model.pendingReload = revisionReloadState{tag: tag, selectedRevision: "9"}
	cmd := model.Update(appendRowsBatchMsg{rows: rows, tag: tag})
	test.SimulateModel(model, cmd)

	selected, ok := model.Selection().Highlighted.(common.SelectedCommit)
	assert.True(t, ok, "refresh should preserve the evolog selection type while evolog is active")
	assert.Equal(t, "9", selected.CommitId)
}

func TestModel_UpdateRevisionsRefreshesDetailsSelection(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.baseOp = &viewRectTrackingOp{name: "details", selectedFile: "file.txt"}
	model.updateGraphRows(rows, "a", true)

	newRows := []parser.Row{
		{
			Commit: &jj.Commit{ChangeId: "a", CommitId: "10"},
			Lines:  rows[0].Lines,
		},
		{
			Commit: rows[1].Commit,
			Lines:  rows[1].Lines,
		},
	}

	const tag uint64 = 1
	model.tag.Store(tag)
	model.pendingReload = revisionReloadState{tag: tag, selectedRevision: "a"}
	cmd := model.Update(appendRowsBatchMsg{rows: newRows, tag: tag})
	test.SimulateModel(model, cmd)

	selected, ok := model.Selection().Highlighted.(common.SelectedFile)
	assert.True(t, ok, "refresh should keep details selection type while details is active")
	assert.Equal(t, "a", selected.ChangeId)
	assert.Equal(t, "10", selected.CommitId)
	assert.Equal(t, "file.txt", selected.File.Path())
}

func TestModel_UpdateRevisionsPreservesViewportOnKeepSelectionRefresh(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.updateGraphRows(rows, "a", true)
	model.ensureCursorView = false

	const tag uint64 = 1
	model.tag.Store(tag)
	model.pendingReload = revisionReloadState{tag: tag, selectedRevision: "a", keepSelections: true}
	cmd := model.Update(appendRowsBatchMsg{rows: rows, tag: tag})
	test.SimulateModel(model, cmd)

	assert.Equal(t, 0, model.cursor)
	assert.False(t, model.ensureCursorView, "keep-selection refresh should not request cursor recentering")
}

func TestModel_RenderImmediateInNormalMode(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.updateGraphRows(rows, "a", true)

	assert.NotPanics(t, func() {
		rendered := test.RenderImmediate(model, 100, 20)
		assert.Contains(t, rendered, "a")
	})
}

func TestModel_ViewRectRendersStackedLayersInOrder(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.updateGraphRows(rows, "a", true)

	var order []string
	first := &viewRectTrackingOp{name: "first", viewRectOrder: &order}
	second := &viewRectTrackingOp{name: "second", viewRectOrder: &order}
	model.layers = []common.ImmediateModel{first, second}

	_ = test.RenderImmediate(model, 100, 20)

	assert.Equal(t, []string{"first", "second"}, order)
}

func TestModel_QueryStateFindsRetainedLayerAndLosesPoppedLayer(t *testing.T) {
	model := New(test.NewTestContext(test.NewTestCommandRunner(t)))
	layer := &viewRectTrackingOp{
		name:  "inline_describe",
		state: map[string]any{"content": "draft"},
	}
	model.layers = []common.ImmediateModel{layer}

	value, ok := model.QueryState("inline_describe.content")
	assert.True(t, ok)
	assert.Equal(t, "draft", value)

	model.popLayer()
	_, ok = model.QueryState("inline_describe.content")
	assert.False(t, ok, "popped state owners must no longer be queryable")
}

func TestModel_QueryStateReadsCoveredBaseAndTracksReplacement(t *testing.T) {
	model := New(test.NewTestContext(test.NewTestCommandRunner(t)))
	model.baseOp = &viewRectTrackingOp{name: "inline_describe", state: map[string]any{"content": "draft"}}
	model.layers = []common.ImmediateModel{&viewRectTrackingOp{name: "picker", state: map[string]any{"content": "other"}}}
	value, ok := model.QueryState("inline_describe.content")
	assert.True(t, ok)
	assert.Equal(t, "draft", value)
	model.setBaseOperation(&viewRectTrackingOp{name: "inline_describe", state: map[string]any{"content": "replacement"}})
	value, ok = model.QueryState("inline_describe.content")
	assert.True(t, ok)
	assert.Equal(t, "replacement", value)
	model.resetOperations()
	_, ok = model.QueryState("inline_describe.content")
	assert.False(t, ok)
}

func TestModel_QueryStateReportsParentAndContentState(t *testing.T) {
	model := Model{rows: []parser.Row{{Commit: &jj.Commit{ChangeId: "revision", IsEmpty: true, IsImmutable: true}}}}
	for name, want := range map[string]bool{
		"has_revision": true,
		"has_parent":   true,
		"is_root":      false,
		"is_empty":     true,
		"is_immutable": true,
	} {
		value, ok := model.QueryState(name)
		assert.True(t, ok, name)
		assert.Equal(t, want, value, name)
	}
	model.rows[0].Commit.Root = true
	value, ok := model.QueryState("has_parent")
	assert.True(t, ok)
	assert.False(t, value.(bool))
}

func TestModel_QueryStateReportsWorkingCopyChangesIndependentOfSelection(t *testing.T) {
	model := Model{rows: []parser.Row{
		{Commit: &jj.Commit{ChangeId: "working-copy", IsWorkingCopy: true, IsEmpty: false}},
		{Commit: &jj.Commit{ChangeId: "selected", IsEmpty: true}},
	}, cursor: 1}
	value, ok := model.QueryState("working_copy_has_changes")
	assert.True(t, ok)
	assert.True(t, value.(bool))

	model.rows[0].Commit.IsEmpty = true
	value, ok = model.QueryState("working_copy_has_changes")
	assert.True(t, ok)
	assert.False(t, value.(bool))
}

func TestModel_ViewRectEmbeddedBaseOperationDoesNotRegisterViewportClicks(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.updateGraphRows(rows, "b", true)
	model.baseOp = embeddedClickOp{targetChangeID: "b", height: 4}

	dl := render.NewDisplayContext()
	model.ViewRect(dl, layout.NewBox(layout.Rect(0, 0, 80, 10)))

	msg, handled := dl.ProcessMouseEvent(tea.MouseClickMsg{
		X:      2,
		Y:      2,
		Button: tea.MouseLeft,
	})
	assert.True(t, handled)
	assert.Equal(t, embeddedClickMsg{index: 0}, msg)
}

func TestModel_OperationIntents(t *testing.T) {
	tests := []struct {
		name     string
		intent   intents.Intent
		expected string
	}{
		{
			name:     "abandon",
			intent:   intents.OpenAbandon{},
			expected: "abandon",
		},
		{
			name:     "rebase",
			intent:   intents.OpenRebase{},
			expected: "rebase",
		},
		{
			name:     "duplicate",
			intent:   intents.OpenDuplicate{},
			expected: "duplicate",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := test.NewTestContext(test.NewTestCommandRunner(t))

			model := New(ctx)
			model.updateGraphRows(rows, "a", true)
			test.SimulateModel(model, model.Update(tc.intent))
			assert.False(t, model.InNormalMode())
			rendered := test.RenderImmediate(model, 100, 50)
			assert.Contains(t, rendered, tc.expected)
		})
	}
}

// route sends intent through the model's scopes, as the root UI does for a key.
func route(model *Model, intent intents.Intent) tea.Cmd {
	cmd, _ := common.RouteIntent(model.Scopes(), intent)
	return cmd
}

func TestModel_RoutesOperationIntentToTheOperationScope(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagList())
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := New(ctx)
	model.updateGraphRows(rows, "a", true)

	test.SimulateModel(model, model.Update(intents.OpenRebase{}))
	assert.False(t, model.InNormalMode())
	assert.False(t, model.IsEditing())

	test.SimulateModel(model, route(model, intents.RebaseOpenTargetPicker{}))
	assert.True(t, model.IsEditing(), "rebase target picker should open via the rebase scope")
}

func TestModel_TargetPickerCancelClosesEditing(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.BookmarkListAll())
	commandRunner.Expect(jj.TagList())
	defer commandRunner.Verify()

	ctx := test.NewTestContext(commandRunner)
	model := New(ctx)
	model.updateGraphRows(rows, "a", true)

	test.SimulateModel(model, model.Update(intents.OpenRebase{}))
	test.SimulateModel(model, route(model, intents.RebaseOpenTargetPicker{}))
	assert.True(t, model.IsEditing(), "target picker should be editing before cancel")

	test.SimulateModel(model, route(model, intents.TargetPickerCancel{}))
	assert.False(t, model.IsEditing(), "target picker cancel should exit editing mode")
}

func TestModel_PlainRefreshKeepsTheSelectionOfTheRefreshItSupersedes(t *testing.T) {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.updateGraphRows(rows, "a", true)

	model.refresh(intents.Refresh{SelectedRevision: "b"})
	model.refresh(intents.Refresh{})
	cmd := model.Update(appendRowsBatchMsg{rows: rows, tag: model.tag.Load()})
	test.SimulateModel(model, cmd)

	assert.Equal(t, 1, model.cursor)
}

func (m *Model) updateGraphRows(rows []parser.Row, selectedRevision string, requestCursorView bool) {
	if rows == nil {
		rows = []parser.Row{}
	}

	currentSelectedRevision := selectedRevision
	if cur := m.SelectedRevision(); currentSelectedRevision == "" && cur != nil {
		currentSelectedRevision = cur.GetChangeId()
	}
	m.rows = rows

	if len(m.rows) > 0 {
		idx := m.selectRevisionExact(currentSelectedRevision)
		if idx == -1 {
			idx = m.selectRevisionExact("@")
		}
		if idx == -1 {
			idx = 0
		}
		if requestCursorView {
			m.SetCursor(idx)
		} else {
			m.cursor = idx
		}
	} else {
		m.cursor = 0
	}
}

// runApplyOnBaseOperation applies the active operation and runs its commands.
func runApplyOnBaseOperation(t *testing.T, model *Model) {
	t.Helper()
	op, ok := model.baseOp.(interface {
		HandleIntent(intents.Intent) (tea.Cmd, bool)
	})
	require.True(t, ok)
	cmd, handled := op.HandleIntent(intents.Apply{})
	require.True(t, handled)
	batch, ok := cmd().(tea.BatchMsg)
	require.True(t, ok)
	for _, c := range batch {
		if c != nil {
			c()
		}
	}
}

func TestModel_OpenSquashTargetsParentWhenLoaded(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(rows[0].Commit))).SetOutput([]byte("9"))
	commandRunner.Expect(jj.Squash(jj.NewSelectedRevisions(rows[0].Commit), "b", nil, false, false, false, false))
	defer commandRunner.Verify()

	model := New(test.NewTestContext(commandRunner))
	model.updateGraphRows(rows, "a", true)

	test.SimulateModel(model, model.Update(intents.OpenSquash{}))

	runApplyOnBaseOperation(t, model)
}

func TestModel_OpenSquashTargetsNextRowWhenParentNotLoaded(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(rows[0].Commit))).SetOutput([]byte("missing"))
	commandRunner.Expect(jj.Squash(jj.NewSelectedRevisions(rows[0].Commit), "b", nil, false, false, false, false))
	defer commandRunner.Verify()

	model := New(test.NewTestContext(commandRunner))
	model.updateGraphRows(rows, "a", true)

	test.SimulateModel(model, model.Update(intents.OpenSquash{}))

	assert.Equal(t, 1, model.cursor)
	runApplyOnBaseOperation(t, model)
}

func TestModel_OpenSquashStaysOnLastRowWhenParentNotLoaded(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(rows[1].Commit))).SetOutput([]byte("missing"))
	commandRunner.Expect(jj.Squash(jj.NewSelectedRevisions(rows[1].Commit), "b", nil, false, false, false, false))
	defer commandRunner.Verify()

	model := New(test.NewTestContext(commandRunner))
	model.updateGraphRows(rows, "b", true)

	test.SimulateModel(model, model.Update(intents.OpenSquash{}))

	assert.Equal(t, 1, model.cursor)
	runApplyOnBaseOperation(t, model)
}

func TestModel_NavigateToParentAndChild(t *testing.T) {
	tests := []struct {
		name      string
		start     string
		target    intents.NavigationTarget
		expect    func(*test.CommandRunner)
		output    string
		wantIndex int
	}{
		{
			name:   "parent",
			start:  "a",
			target: intents.TargetParent,
			expect: func(r *test.CommandRunner) {
				r.Expect(jj.GetParent(jj.NewSelectedRevisions(rows[0].Commit))).SetOutput([]byte("9"))
			},
			wantIndex: 1,
		},
		{
			name:   "parent not loaded stays",
			start:  "a",
			target: intents.TargetParent,
			expect: func(r *test.CommandRunner) {
				r.Expect(jj.GetParent(jj.NewSelectedRevisions(rows[0].Commit))).SetOutput([]byte("nope"))
			},
			wantIndex: 0,
		},
		{
			name:   "child",
			start:  "b",
			target: intents.TargetChild,
			expect: func(r *test.CommandRunner) {
				r.Expect(jj.GetFirstChild(rows[1].Commit)).SetOutput([]byte("8"))
			},
			wantIndex: 0,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			commandRunner := test.NewTestCommandRunner(t)
			tc.expect(commandRunner)
			defer commandRunner.Verify()

			model := New(test.NewTestContext(commandRunner))
			model.updateGraphRows(rows, tc.start, true)

			test.SimulateModel(model, model.Update(intents.Navigate{Target: tc.target}))

			assert.Equal(t, tc.wantIndex, model.cursor)
		})
	}
}

func TestModel_OpenSquashStartsOnSelectionAndFollowsParentWhenItArrives(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(rows[0].Commit))).SetOutput([]byte("9"))
	commandRunner.Expect(jj.Squash(jj.NewSelectedRevisions(rows[0].Commit), "b", nil, false, false, false, false))
	defer commandRunner.Verify()

	model := New(test.NewTestContext(commandRunner))
	model.updateGraphRows(rows, "a", true)

	cmd := model.Update(intents.OpenSquash{})
	assert.Equal(t, 0, model.cursor, "the lookup must not block the cursor move")
	_, isSquash := model.baseOp.(*squash.Operation)
	assert.True(t, isSquash, "the operation starts immediately")

	test.SimulateModel(model, cmd)
	assert.Equal(t, 1, model.cursor)
	runApplyOnBaseOperation(t, model)
}

func TestModel_OpenSquashIgnoresParentWhenCursorMovedMeanwhile(t *testing.T) {
	threeRows := append([]parser.Row{{Commit: &jj.Commit{ChangeId: "c", CommitId: "7"}}}, rows...)
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(threeRows[0].Commit))).SetOutput([]byte("9"))
	defer commandRunner.Verify()

	model := New(test.NewTestContext(commandRunner))
	model.updateGraphRows(threeRows, "c", true)

	cmd := model.Update(intents.OpenSquash{})
	model.SetCursor(1)
	test.SimulateModel(model, cmd)
	assert.Equal(t, 1, model.cursor)
}

func TestModel_OpenSquashIgnoresParentAfterReload(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(rows[0].Commit))).SetOutput([]byte("9"))
	defer commandRunner.Verify()

	model := New(test.NewTestContext(commandRunner))
	model.updateGraphRows(rows, "a", true)

	cmd := model.Update(intents.OpenSquash{})
	model.tag.Add(1)
	test.SimulateModel(model, cmd)
	assert.Equal(t, 0, model.cursor)
}

func TestModel_OpenSquashIgnoresParentAfterOperationReplaced(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.GetParent(jj.NewSelectedRevisions(rows[0].Commit))).SetOutput([]byte("9"))
	defer commandRunner.Verify()

	model := New(test.NewTestContext(commandRunner))
	model.updateGraphRows(rows, "a", true)

	cmd := model.Update(intents.OpenSquash{})
	model.resetOperations()
	test.SimulateModel(model, cmd)
	assert.Equal(t, 0, model.cursor)
}

// refreshRecorder records RefreshMsg instead of reloading revisions.
type refreshRecorder struct {
	*Model
	refreshes []common.RefreshMsg
}

func (r *refreshRecorder) Update(msg tea.Msg) tea.Cmd {
	if refresh, ok := msg.(common.RefreshMsg); ok {
		r.refreshes = append(r.refreshes, refresh)
		return nil
	}
	return r.Model.Update(msg)
}

func TestModel_AutoRefreshRefreshesOnlyWhenOperationChanged(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.OpLogId(true)).SetOutput([]byte("op1"))
	defer commandRunner.Verify()

	model := &refreshRecorder{Model: New(test.NewTestContext(commandRunner))}

	test.SimulateModel(model, func() tea.Msg { return common.AutoRefreshMsg{} })
	assert.Equal(t, []common.RefreshMsg{{KeepSelections: true}}, model.refreshes)
	assert.Equal(t, "op1", model.previousOpLogId)

	test.SimulateModel(model, func() tea.Msg { return common.AutoRefreshMsg{} })
	assert.Len(t, model.refreshes, 1, "unchanged operation id must not refresh")
}
