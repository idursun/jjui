package revisions

import (
	tea "charm.land/bubbletea/v2"
	"errors"
	"testing"

	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
)

func loadModel(t *testing.T, log string) (*Model, *test.CommandRunner) {
	runner := test.NewTestCommandRunner(t)
	model := New(test.NewTestContext(runner))
	model.updateGraphRows(jumpRows(t, log), "", true)
	return model, runner
}

// reload streams output the way refresh does and drains the resulting messages.
func reload(model *Model, runner *test.CommandRunner, state revisionReloadState, output string, err error) []tea.Msg {
	runner.Expect(jj.Log(model.context.CurrentRevset, config.Current.Revisions.Limit, model.context.JJConfig.Templates.Log)).
		SetOutput([]byte(output)).SetError(err)
	tag := model.tag.Add(1)
	state.tag = tag
	model.pendingReload = state
	model.isLoading = true
	var seen []tea.Msg
	test.SimulateModel(model, model.loadStreaming(model.context.CurrentRevset, tag), func(msg tea.Msg) { seen = append(seen, msg) })
	return seen
}

func TestModel_LoadKeepsTheSelectedRevision(t *testing.T) {
	model, runner := loadModel(t, jumpLogRow("a", "")+jumpLogRow("b", ""))
	model.cursor = 1

	seen := reload(model, runner, revisionReloadState{}, jumpLogRow("c", "")+jumpLogRow("a", "")+jumpLogRow("b", ""), nil)

	assert.Equal(t, 2, model.cursor)
	assert.Equal(t, "b", model.SelectedRevision().GetChangeId())
	assert.True(t, model.ensureCursorView)
	assert.False(t, model.isLoading)
	assert.Contains(t, seen, common.UpdateRevisionsSuccessMsg{})
}

func TestModel_LoadSelectsTheRequestedRevision(t *testing.T) {
	model, runner := loadModel(t, jumpLogRow("a", "")+jumpLogRow("b", ""))

	reload(model, runner, revisionReloadState{selectedRevision: "c"}, jumpLogRow("a", "")+jumpLogRow("b", "")+jumpLogRow("c", ""), nil)

	assert.Equal(t, "c", model.SelectedRevision().GetChangeId())
}

func TestModel_LoadKeepsSelectionsWithoutRecentering(t *testing.T) {
	model, runner := loadModel(t, jumpLogRow("a", "")+jumpLogRow("b", ""))
	model.ensureCursorView = false

	reload(model, runner, revisionReloadState{selectedRevision: "b", keepSelections: true}, jumpLogRow("a", "")+jumpLogRow("b", ""), nil)

	assert.Equal(t, 1, model.cursor)
	assert.False(t, model.ensureCursorView)
}

func TestModel_LoadFailureReportsFailure(t *testing.T) {
	model, runner := loadModel(t, jumpLogRow("a", ""))
	failure := errors.New("boom")

	seen := reload(model, runner, revisionReloadState{}, "out", failure)

	assert.Contains(t, seen, common.UpdateRevisionsFailedMsg{Err: failure, Output: failure.Error()})
	assert.False(t, model.isLoading)
	assert.Equal(t, "a", model.SelectedRevision().GetChangeId(), "the previous log stays")
}
