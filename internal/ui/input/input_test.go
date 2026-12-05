package input

import (
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewWithTitle(t *testing.T) {
	title := "Enter text"
	prompt := "Text: "
	model := NewWithTitle(title, prompt, "")

	assert.NotEmpty(t, model.title)
	assert.NotEmpty(t, model.prompt)
	assert.Equal(t, title, model.title)
	assert.Equal(t, prompt, model.prompt)
}

func TestNew(t *testing.T) {
	model := NewWithTitle("", "", "")

	assert.Empty(t, model.title)
	assert.Empty(t, model.prompt)
	assert.Equal(t, "> ", model.input.Prompt)
}

func TestModel_View(t *testing.T) {
	title := "Enter text"
	prompt := "Text: "
	model := NewWithTitle(title, prompt, "")
	test.SimulateModel(model, model.Init())
	output := test.RenderImmediate(model, 80, 20)
	require.NotEmpty(t, output)

	assert.Contains(t, output, title)
	assert.Contains(t, output, prompt)
}

func TestModel_View_NoTitle(t *testing.T) {
	prompt := "Text: "
	model := NewWithTitle("", prompt, "")
	test.SimulateModel(model, model.Init())
	output := test.RenderImmediate(model, 80, 20)
	require.NotEmpty(t, output)

	assert.Contains(t, output, prompt)
}

func TestModel_View_OnlyInput(t *testing.T) {
	model := NewWithTitle("", "", "")
	test.SimulateModel(model, model.Init())
	output := test.RenderImmediate(model, 80, 20)
	require.NotEmpty(t, output)

	assert.Contains(t, output, "> ")
}

func TestModel_ViewRect_SetsAbsoluteCursorPosition(t *testing.T) {
	model := NewWithTitle("Enter text", "Text: ", "abc")
	dl := render.NewDisplayContext()
	box := layout.NewBox(layout.Rect(0, 0, 80, 20))

	model.ViewRect(dl, box)

	cursor := dl.Cursor()
	require.NotNil(t, cursor)

	borderStyle := theme.DefaultPalette.GetBorder("input", "", "border", false, lipgloss.RoundedBorder())
	titleStyle := theme.DefaultPalette.Get("input", "", "title", false).Lipgloss()
	rows := []string{titleStyle.Render(model.title), model.input.View()}
	content := lipgloss.JoinVertical(0, rows...)
	content = borderStyle.Padding(0, 1).Render(content)
	centered := box.Center(lipgloss.Size(content))
	relative := model.input.Cursor()
	require.NotNil(t, relative)

	assert.Equal(t, centered.R.Min.X+2+relative.Position.X, cursor.Position.X)
	assert.Equal(t, centered.R.Min.Y+2+relative.Position.Y, cursor.Position.Y)
}

func TestModel_SelectCurrent_WithText(t *testing.T) {
	model := NewWithTitle("", "", "")
	test.SimulateModel(model, model.Init())
	test.SimulateModel(model, test.Type("test message"))
	cmd := model.selectCurrent()
	require.NotNil(t, cmd)

	msg := cmd()
	selectedMsg, ok := msg.(SelectedMsg)
	require.True(t, ok)
	assert.Equal(t, "test message", selectedMsg.Value)
}

func TestModel_SelectCurrent_Empty(t *testing.T) {
	model := NewWithTitle("", "", "")
	cmd := model.selectCurrent()
	require.NotNil(t, cmd)

	msg := cmd()
	selectedMsg, ok := msg.(SelectedMsg)
	require.True(t, ok)
	assert.Equal(t, "", selectedMsg.Value)
}
