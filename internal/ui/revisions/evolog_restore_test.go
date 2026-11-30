package revisions

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations/evolog"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
)

func TestModel_EvologRestoreLeavesLogClicksToTheLog(t *testing.T) {
	runner := test.NewTestCommandRunner(t)
	runner.Expect(jj.Evolog("a")).SetOutput([]byte(jumpLogRow("a", "") + jumpLogRow("a", "") + jumpLogRow("a", "") + jumpLogRow("a", "")))
	defer runner.Verify()
	model := New(test.NewTestContext(runner))
	model.updateGraphRows(jumpRows(t, jumpLogRow("a", "")+jumpLogRow("b", "")+jumpLogRow("c", "")), "a", true)

	op := evolog.NewOperation(model.context, model.SelectedRevision())
	test.SimulateModel(op, op.Init())
	op.Update(intents.EvologRestore{})
	model.baseOp = op

	dl := render.NewDisplayContext()
	model.ViewRect(dl, layout.NewBox(layout.Rect(0, 0, 80, 10)))

	// The restore line sits above a, so row 2 is b.
	msg, handled := dl.ProcessMouseEvent(tea.MouseClickMsg{X: 4, Y: 2, Button: tea.MouseLeft})
	assert.True(t, handled)
	assert.Equal(t, ItemClickedMsg{Index: 1}, msg)
}
