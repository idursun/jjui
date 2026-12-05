package confirmation

import (
	"strings"

	"github.com/idursun/jjui/internal/style"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

type CloseMsg struct{}

type SelectOptionMsg struct {
	Index int
}

type MoveSelectionMsg struct {
	Delta int
}

type ApplySelectionMsg struct {
	Alt bool
}

type CancelMsg struct{}

type option struct {
	label      string
	cmd        tea.Cmd
	keyBinding key.Binding
	altCmd     tea.Cmd
}

type Styles struct {
	Border   lipgloss.Style
	Selected lipgloss.Style
	Dimmed   lipgloss.Style
	Text     lipgloss.Style
}

type Model struct {
	options    []option
	selected   int
	Styles     Styles
	messages   []string
	styleScope string
	zIndex     int
}

// Option is a function that configures a Model
type Option func(*Model)

// WithStyleScope returns an Option that sets the owning scope for palette lookups.
func WithStyleScope(scope string) Option {
	return func(m *Model) {
		m.styleScope = scope
	}
}

// WithOption adds an option to the confirmation dialog
func WithOption(label string, cmd tea.Cmd, keyBinding key.Binding) Option {
	return func(m *Model) {
		m.options = append(m.options, option{label, cmd, keyBinding, cmd})
	}
}

// WithSelected sets the option selected when the dialog opens.
func WithSelected(index int) Option {
	return func(m *Model) {
		m.selected = index
	}
}

// WithZIndex sets the z-index for rendering
func WithZIndex(z int) Option {
	return func(m *Model) {
		m.zIndex = z
	}
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case SelectOptionMsg:
		if msg.Index >= 0 && msg.Index < len(m.options) {
			m.selected = msg.Index
			selectedOption := m.options[m.selected]
			return selectedOption.cmd
		}
		return nil
	case MoveSelectionMsg:
		if len(m.options) == 0 {
			return nil
		}
		next := max(m.selected+msg.Delta, 0)
		if next >= len(m.options) {
			next = len(m.options) - 1
		}
		m.selected = next
		return nil
	case ApplySelectionMsg:
		if len(m.options) == 0 {
			return nil
		}
		selectedOption := m.options[m.selected]
		if msg.Alt {
			return selectedOption.altCmd
		}
		return selectedOption.cmd
	case CancelMsg:
		return m.runOptionForKey("esc", false)
	case intents.Intent:
		switch msg := msg.(type) {
		case intents.Apply:
			return m.Update(ApplySelectionMsg{Alt: msg.Force})
		case intents.Cancel:
			return m.Update(CancelMsg{})
		case intents.OptionSelect:
			if msg.Delta < 0 {
				return m.Update(MoveSelectionMsg{Delta: -1})
			}
			if msg.Delta > 0 {
				return m.Update(MoveSelectionMsg{Delta: 1})
			}
		}
		return nil
	case tea.KeyPressMsg:
		if msg.Code == tea.KeyEnter {
			return m.Update(ApplySelectionMsg{Alt: msg.Mod&tea.ModAlt != 0})
		}
		for _, option := range m.options {
			if key.Matches(msg, option.keyBinding) {
				if msg.Mod&tea.ModAlt != 0 {
					return option.altCmd
				}
				return option.cmd
			}
		}
	}
	return nil
}

func (m *Model) runOptionForKey(bindingKey string, alt bool) tea.Cmd {
	for _, option := range m.options {
		for _, keyName := range option.keyBinding.Keys() {
			if keyName == bindingKey {
				if alt {
					return option.altCmd
				}
				return option.cmd
			}
		}
	}
	return Close
}

// Size is the width and height ViewRect draws in.
func (m *Model) Size() (int, int) {
	w, h := m.contentSize(render.NewDisplayContext())
	return w + m.Styles.Border.GetHorizontalFrameSize(), h + m.Styles.Border.GetVerticalFrameSize()
}

func (m *Model) contentSize(dl *render.DisplayContext) (int, int) {
	measure := dl.Text(0, 0, 0)
	m.buildContent(measure)
	w, h := measure.Measure()
	return max(w, 1), max(h, 1)
}

func (m *Model) ViewRect(dl *render.DisplayContext, box layout.Box) {
	if box.R.Dx() <= 0 || box.R.Dy() <= 0 {
		return
	}

	z := m.zIndex

	contentWidth, contentHeight := m.contentSize(dl)
	base := lipgloss.NewStyle().Width(contentWidth).Height(contentHeight).Render("")
	bordered := m.Styles.Border.Render(base)
	bw, bh := lipgloss.Size(bordered)

	sx := box.R.Min.X
	sy := box.R.Min.Y

	frame := layout.Rect(sx, sy, bw, bh)
	dl.AddBackdrop(box.R, z-1)
	dl.AddDraw(frame, bordered, z)

	mt, mr, mb, ml := m.Styles.Border.GetMargin()
	pt, pr, pb, pl := m.Styles.Border.GetPadding()
	bl := m.Styles.Border.GetBorderLeftSize()
	br := m.Styles.Border.GetBorderRightSize()
	bt := m.Styles.Border.GetBorderTopSize()
	bb := m.Styles.Border.GetBorderBottomSize()

	contentRect := layout.Rect(
		frame.Min.X+ml+bl+pl,
		frame.Min.Y+mt+bt+pt,
		max(frame.Dx()-ml-mr-bl-br-pl-pr, 0),
		max(frame.Dy()-mt-mb-bt-bb-pt-pb, 0),
	)
	if contentRect.Dx() <= 0 || contentRect.Dy() <= 0 {
		return
	}

	background := style.Style{}.Background(m.Styles.Text.GetBackground())
	dl.AddFill(contentRect, ' ', background, z+1)

	tb := dl.Text(contentRect.Min.X, contentRect.Min.Y, z+2)
	m.buildContent(tb)
	tb.Done()
}

func New(messages []string, opts ...Option) *Model {
	m := Model{
		messages: messages,
		options:  []option{},
		selected: 0,
	}

	// Apply options if provided
	for _, opt := range opts {
		opt(&m)
	}
	m.selected = max(min(m.selected, len(m.options)-1), 0)

	scope, component := m.styleScope, "confirmation"
	if scope == "" {
		scope, component = "confirmation", ""
	}

	// Set styles after options are applied so styleScope is considered.
	m.Styles = Styles{
		Border:   theme.DefaultPalette.GetBorder(scope, component, "border", false, lipgloss.RoundedBorder()),
		Text:     theme.DefaultPalette.Get(scope, component, "text", false).Lipgloss().PaddingRight(1),
		Selected: theme.DefaultPalette.GetBlended(scope, component, "", true).Lipgloss().PaddingLeft(2).PaddingRight(2),
		Dimmed:   theme.DefaultPalette.Get(scope, component, "dimmed", false).Lipgloss().PaddingLeft(2).PaddingRight(2),
	}

	return &m
}

func Close() tea.Msg {
	return CloseMsg{}
}

func (m *Model) buildContent(tb *render.TextBuilder) {
	text := m.Styles.Text.PaddingLeft(1)
	for i, message := range m.messages {
		for j, line := range strings.Split(message, "\n") {
			if j > 0 {
				tb.NewLine()
			}
			if line != "" {
				tb.Write(text.Render(line))
			}
		}
		if i < len(m.messages)-1 {
			tb.NewLine()
		}
	}

	for idx, option := range m.options {
		style := m.Styles.Dimmed
		if idx == m.selected {
			style = m.Styles.Selected
		}
		tb.WriteClickable(style.Render(option.label), SelectOptionMsg{Index: idx})
	}
}
