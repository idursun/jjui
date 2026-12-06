package details

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestDetailsList(checked ...string) *DetailsList {
	set := map[string]bool{}
	for _, c := range checked {
		set[c] = true
	}
	return NewDetailsList(
		func(f jj.FileName) bool { return set[f.Path()] },
		func(f jj.FileName) { set[f.Path()] = !set[f.Path()] },
	)
}

func TestDetailsList_RenderFileListShowsCheckedAndUncheckedHints(t *testing.T) {
	list := newTestDetailsList("checked.txt")
	list.files = []*item{
		{status: Modified, name: "checked.txt", fileName: jj.NewFileName("checked.txt")},
		{status: Added, name: "unchecked.txt", fileName: jj.NewFileName("unchecked.txt")},
	}
	list.cursor = 1
	list.selectedHint = "stays as is"
	list.unselectedHint = "moves to the new revision"

	dl := render.NewDisplayContext()
	list.RenderFileList(dl, layout.NewBox(layout.Rect(0, 0, 80, 2)))
	lines := strings.Split(test.RenderDisplay(dl, 80, 2), "\n")

	assert.Contains(t, lines[0], "checked.txt")
	assert.Contains(t, lines[0], "stays as is")
	assert.Contains(t, lines[1], "unchecked.txt")
	assert.Contains(t, lines[1], "moves to the new revision")
}

func TestDetailsList_SelectedDeletedKeepsStatusForeground(t *testing.T) {
	originalPalette := theme.DefaultPalette
	t.Cleanup(func() { theme.DefaultPalette = originalPalette })
	palette := theme.NewPalette()
	palette.Update(map[string]config.Color{
		"revisions details deleted":  {Fg: "#ff5555"},
		"revisions details:selected": {Bg: "#220044"},
	})
	theme.DefaultPalette = palette

	style := newTestDetailsList().getStatusStyle(Deleted, true)

	assert.Equal(t, lipgloss.Color("#ff5555"), style.GetForeground())
	assert.Equal(t, lipgloss.Color("#220044"), style.GetBackground())
}

func TestDetailsList_FilterUsesMatchesAsVisibleRows(t *testing.T) {
	list := newTestDetailsList("internal/ui/details.go")
	list.setItems([]*item{
		{status: Modified, name: "cmd/jjui/main.go", fileName: jj.NewFileName("cmd/jjui/main.go")},
		{status: Modified, name: "internal/ui/details.go", fileName: jj.NewFileName("internal/ui/details.go")},
		{status: Modified, name: "docs/configuration.md", fileName: jj.NewFileName("docs/configuration.md")},
	})
	list.setCursor(1)

	list.setFilter("DETAILS", true)

	assert.Equal(t, 1, list.VisibleLen())
	require.NotNil(t, list.current())
	assert.Equal(t, "internal/ui/details.go", list.current().fileName.Path())
	assert.True(t, list.isChecked(list.files[1].fileName), "filtering must preserve checked state on source items")
}

func TestDetailsList_FilterRequiresContiguousSubstringAndPreservesOrder(t *testing.T) {
	list := newTestDetailsList()
	list.setItems([]*item{
		{status: Modified, name: "internal/ui/ui_test.go", fileName: jj.NewFileName("internal/ui/ui_test.go")},
		{status: Modified, name: "internal/ui/intents/details_intents.go", fileName: jj.NewFileName("internal/ui/intents/details_intents.go")},
		{status: Modified, name: "internal/ui/intents/other.go", fileName: jj.NewFileName("internal/ui/intents/other.go")},
	})
	list.setCursor(2)

	list.setFilter("intents", true)

	assert.Equal(t, 2, list.VisibleLen())
	assert.Equal(t, "internal/ui/intents/details_intents.go", list.itemAt(0).fileName.Path())
	assert.Equal(t, "internal/ui/intents/other.go", list.itemAt(1).fileName.Path())
	require.NotNil(t, list.current())
	assert.Equal(t, "internal/ui/intents/other.go", list.current().fileName.Path())
}

func TestDetailsList_FilterMapsSelectionToSourceItem(t *testing.T) {
	list := newTestDetailsList()
	list.setItems([]*item{
		{status: Modified, name: "one.txt", fileName: jj.NewFileName("one.txt")},
		{status: Modified, name: "two.txt", fileName: jj.NewFileName("two.txt")},
	})
	list.setFilter("two", true)

	list.rangeSelect(0, 0)

	assert.False(t, list.isChecked(list.files[0].fileName))
	assert.True(t, list.isChecked(list.files[1].fileName))
}

func TestDetailsList_FilterWithNoMatchesHasNoCurrentItem(t *testing.T) {
	list := newTestDetailsList()
	list.setItems([]*item{{status: Modified, name: "file.txt", fileName: jj.NewFileName("file.txt")}})

	list.setFilter("missing", true)

	assert.Zero(t, list.VisibleLen())
	assert.Nil(t, list.current())
}
