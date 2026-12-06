package autocompletion

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/theme"
)

type AutoCompletionInput struct {
	TextInput          textinput.Model
	CompletionProvider CompletionProvider
	Suggestions        []string
	SignatureHelp      string
	currentCompletions []Completion

	disableCompletions     bool
	tabCompletionActive    bool
	currentSuggestionIndex int
	firstTabPressed        bool
	Styles                 *AutoCompleteStyles
}

type AutoCompleteStyles struct {
	Text   style.Style
	Dimmed style.Style
}

type Completion struct {
	FullText    string
	MatchedPart string
	RestPart    string
}

type Option func(m *AutoCompletionInput)

func WithStyleScope(scope string) Option {
	return func(m *AutoCompletionInput) {
		styles := AutoCompleteStyles{
			Text:   theme.DefaultPalette.Get(scope, "", "text", false),
			Dimmed: theme.DefaultPalette.Get(scope, "", "dimmed", false),
		}
		m.Styles = &styles
	}
}

func WithCompletionsDisabled() Option {
	return func(m *AutoCompletionInput) {
		m.disableCompletions = true
		m.TextInput.ShowSuggestions = false
		m.TextInput.SetSuggestions(nil)
	}
}

func New(provider CompletionProvider, options ...Option) *AutoCompletionInput {
	ti := textinput.New()
	ti.Focus()
	ti.Prompt = ""
	ti.ShowSuggestions = true
	ti.SetVirtualCursor(false)

	m := &AutoCompletionInput{
		TextInput:          ti,
		CompletionProvider: provider,
	}

	for _, option := range options {
		option(m)
	}

	if m.Styles == nil {
		// applies default style
		WithStyleScope("")(m)
	}
	text, dimmed := m.Styles.Text.Lipgloss(), m.Styles.Dimmed.Lipgloss()
	s := m.TextInput.Styles()
	s.Focused.Text = text
	s.Focused.Placeholder = dimmed
	s.Blurred.Text = text
	s.Blurred.Placeholder = dimmed
	m.TextInput.SetStyles(s)
	return m
}

func (ac *AutoCompletionInput) Init() tea.Cmd {
	return textinput.Blink
}

func (ac *AutoCompletionInput) SetValue(value string) {
	ac.TextInput.SetValue(value)
	if ac.disableCompletions {
		ac.updateSignatureHelp()
		return
	}
	ac.updateCompletions()
}

func (ac *AutoCompletionInput) Value() string {
	return ac.TextInput.Value()
}

func (ac *AutoCompletionInput) Focus() {
	ac.TextInput.Focus()
}

func (ac *AutoCompletionInput) Blur() {
	ac.TextInput.Blur()
}

func (ac *AutoCompletionInput) CursorEnd() {
	ac.TextInput.CursorEnd()
}

func (ac *AutoCompletionInput) Update(msg tea.Msg) tea.Cmd {
	prevValue := ac.TextInput.Value()

	var cmd tea.Cmd

	if !ac.disableCompletions {
		if keyMsg, ok := msg.(tea.KeyPressMsg); ok {
			switch keyMsg.String() {
			case "tab":
				ac.tabCompletionActive = true
				ac.cycleCompletion(1)
				return cmd
			case "shift+tab":
				ac.tabCompletionActive = true
				ac.cycleCompletion(-1)
				return cmd
			default:
				ac.tabCompletionActive = false
			}
		}
	}

	ac.TextInput, cmd = ac.TextInput.Update(msg)

	if ac.TextInput.Value() != prevValue && !ac.tabCompletionActive {
		if ac.disableCompletions {
			ac.updateSignatureHelp()
			return cmd
		}
		ac.updateCompletions()
	}

	return cmd
}

func (ac *AutoCompletionInput) cycleCompletion(direction int) {
	if len(ac.currentCompletions) == 0 {
		return
	}

	var newIndex int
	if !ac.firstTabPressed && direction > 0 {
		newIndex = 0
		ac.firstTabPressed = true
	} else {
		currentIndex := ac.currentSuggestionIndex
		newIndex = (currentIndex + direction + len(ac.currentCompletions)) % len(ac.currentCompletions)
	}

	currentValue := ac.TextInput.Value()
	completion := ac.currentCompletions[newIndex].FullText

	lastTokenIndex, _ := ac.CompletionProvider.GetLastToken(currentValue)

	var newValue string
	if lastTokenIndex > 0 {
		newValue = currentValue[:lastTokenIndex] + completion
	} else {
		newValue = completion
	}

	ac.TextInput.SetValue(newValue)
	ac.TextInput.CursorEnd()
	ac.currentSuggestionIndex = newIndex
}

func (ac *AutoCompletionInput) updateCompletions() {
	value := ac.TextInput.Value()

	suggestions := ac.CompletionProvider.GetCompletions(value)
	ac.Suggestions = suggestions
	ac.currentSuggestionIndex = 0
	ac.firstTabPressed = false
	ac.SignatureHelp = ac.CompletionProvider.GetSignatureHelp(value)
	ac.currentCompletions = make([]Completion, 0, len(suggestions))
	var inputSuggestions []string

	for _, suggestion := range suggestions {
		matchedPart := ""
		if strings.HasPrefix(suggestion, value) {
			matchedPart = value
		} else if i := strings.LastIndexAny(value, " ,|&~(.:"); i != -1 && strings.HasPrefix(suggestion, value[i+1:]) {
			matchedPart = value[i+1:]
		}
		restPart := strings.TrimPrefix(suggestion, matchedPart)

		ac.currentCompletions = append(ac.currentCompletions, Completion{
			FullText:    suggestion,
			MatchedPart: matchedPart,
			RestPart:    restPart,
		})

		inputSuggestions = append(inputSuggestions, value+restPart)
	}

	ac.TextInput.SetSuggestions(inputSuggestions)
}

func (ac *AutoCompletionInput) updateSignatureHelp() {
	value := ac.TextInput.Value()
	ac.SignatureHelp = ac.CompletionProvider.GetSignatureHelp(value)
}
