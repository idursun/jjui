package revisions

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/parser"
	"github.com/idursun/jjui/internal/screen"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
)

// blockOp draws height lines "E0", "E1", ... into slot of the target revision.
type blockOp struct {
	target string
	slot   operations.Slot
	height int
}

func (o blockOp) Init() tea.Cmd                                                   { return nil }
func (o blockOp) Update(tea.Msg) tea.Cmd                                          { return nil }
func (o blockOp) RenderInline(*render.TextBuilder, *jj.Commit, operations.Anchor) {}
func (o blockOp) Name() string                                                    { return "block" }

func (o blockOp) BlockHeight(commit *jj.Commit, slot operations.Slot, _ int) int {
	if commit == nil || commit.GetChangeId() != o.target || slot != o.slot {
		return 0
	}
	return o.height
}

func (o blockOp) RenderBlock(dl *render.DisplayContext, _ *jj.Commit, _ operations.Slot, rect layout.Rectangle) {
	for i := range min(o.height, rect.Dy()) {
		dl.Text(rect.Min.X, rect.Min.Y+i, 0).Write(fmt.Sprintf("E%d", i)).Done()
	}
}

// describedRows are count revisions "r0", "r1", ..., each with a description line "d0", "d1", ...
func describedRows(count int) []parser.Row {
	rows := make([]parser.Row, count)
	for i := range rows {
		rows[i] = parser.Row{
			Commit: &jj.Commit{ChangeId: fmt.Sprintf("r%d", i), CommitId: fmt.Sprintf("c%d", i)},
			Lines: []*parser.GraphRowLine{
				{Segments: []*screen.Segment{{Text: fmt.Sprintf("r%d", i)}}, Flags: parser.Revision},
				{Segments: []*screen.Segment{{Text: fmt.Sprintf("d%d", i)}}, Flags: parser.Description},
			},
		}
	}
	return rows
}

func embeddedScrollModel(t *testing.T, op blockOp) *Model {
	ctx := test.NewTestContext(test.NewTestCommandRunner(t))
	model := New(ctx)
	model.updateGraphRows(describedRows(20), "r5", true)
	model.baseOp = op
	return model
}

func screenLines(model *Model) []string {
	lines := strings.Split(test.Stripped(test.RenderImmediate(model, 20, 10)), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return lines
}

func TestEmbeddedScroll_ScrollsTheBlockBelowTheRevisionIntoView(t *testing.T) {
	model := embeddedScrollModel(t, blockOp{target: "r5", slot: operations.SlotAfter, height: 3})
	assert.Equal(t, []string{"d2", "r3", "d3", "r4", "d4", "r5", "d5", "E0", "E1", "E2"}, screenLines(model))
}

func TestEmbeddedScroll_KeepsTheRevisionOnTopOfABlockTallerThanTheView(t *testing.T) {
	model := embeddedScrollModel(t, blockOp{target: "r5", slot: operations.SlotAfter, height: 30})
	assert.Equal(t, []string{"r5", "d5", "E0", "E1", "E2", "E3", "E4", "E5", "E6", "E7"}, screenLines(model))
}

func TestEmbeddedScroll_LeavesAScrollPastTheRevisionAlone(t *testing.T) {
	model := embeddedScrollModel(t, blockOp{target: "r5", slot: operations.SlotAfter, height: 30})
	screenLines(model)
	model.Scroll(4)
	assert.Equal(t, []string{"E2", "E3", "E4", "E5", "E6", "E7", "E8", "E9", "E10", "E11"}, screenLines(model))
}

func TestEmbeddedScroll_PinsTheDescriptionEditorAfterAScroll(t *testing.T) {
	model := embeddedScrollModel(t, blockOp{target: "r5", slot: operations.SlotOverDescription, height: 30})
	screenLines(model)
	model.Scroll(4)
	assert.Equal(t, []string{"r5", "E0", "E1", "E2", "E3", "E4", "E5", "E6", "E7", "E8"}, screenLines(model))
}
