package revset

import (
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/common/autocompletion"
	appContext "github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

type EditRevSetMsg struct{}

var (
	_ common.ImmediateModel = (*Model)(nil)
	_ common.Editable       = (*Model)(nil)
)

type revsetMsg struct {
	msg tea.Msg
}

const (
	maxCompletionItems = 10
	pillWidth          = 10
)

type completionScrollMsg struct {
	Delta      int
	Horizontal bool
}

func newCompletionScrollMsg(msg tea.MouseMsg) tea.Msg {
	delta, horizontal := render.WheelDelta(msg)
	return completionScrollMsg{Delta: delta, Horizontal: horizontal}
}

type completionClickMsg struct {
	index int
}

type Model struct {
	editing            bool
	autoComplete       *autocompletion.AutoCompletionInput
	completionProvider *CompletionProvider
	History            []string
	MaxHistoryItems    int
	context            *appContext.MainContext
	listRenderer       *render.ListRenderer
	completionItems    []CompletionItem
	selectedIndex      int
	userInput          string // tracks what the user actually typed (separate from preview)
	bookmarks          *bookmarksView
	workspaces         *workspacesView
	restore            string // set when another revset ended the bookmarks or workspaces view; esc returns to it
}

func (m *Model) IsEditing() bool {
	if m.bookmarks != nil {
		if _, ok := m.bookmarks.inputScope(); ok {
			return true
		}
	}
	return m.editing
}

func (m *Model) Scopes() []common.Scope {
	if m.bookmarks != nil {
		if scope, ok := m.bookmarks.inputScope(); ok {
			return []common.Scope{{Name: scope, Leak: common.LeakNone, Handler: m}}
		}
	}
	if !m.editing {
		return []common.Scope{
			{
				Name:         actions.ScopeRevset,
				Leak:         common.LeakAll,
				HideFromHelp: true,
				Handler:      m,
			},
		}
	}
	return []common.Scope{
		{
			Name:    actions.ScopeRevset,
			Leak:    common.LeakNone,
			Handler: m,
		},
	}
}

// Height is the number of lines the revset needs under the tabs.
func (m *Model) Height() int {
	if m.bookmarks != nil && !m.editing {
		return 2
	}
	return 1
}

func New(context *appContext.MainContext) *Model {
	revsetAliases := context.JJConfig.RevsetAliases
	completionProvider := NewCompletionProvider(revsetAliases)
	autoComplete := autocompletion.New(
		completionProvider,
		autocompletion.WithStyleScope("revset"),
		autocompletion.WithCompletionsDisabled(),
	)

	autoComplete.SetValue(context.DefaultRevset)
	autoComplete.Focus()

	return &Model{
		context:            context,
		editing:            false,
		autoComplete:       autoComplete,
		completionProvider: completionProvider,
		History:            []string{},
		MaxHistoryItems:    50,
		listRenderer:       render.NewListRenderer(newCompletionScrollMsg),
		selectedIndex:      -1, // no selection initially
	}
}

func (m *Model) Init() tea.Cmd {
	// Ensure CurrentRevset is initialized
	if m.context.CurrentRevset == "" {
		m.context.CurrentRevset = m.context.DefaultRevset
	}
	return nil
}

func (m *Model) AddToHistory(input string) {
	if input == "" || (m.bookmarks != nil && m.bookmarks.issued[input]) || (m.workspaces != nil && input == workspacesRevset) {
		return
	}

	for i, item := range m.History {
		if item == input {
			m.History = append(m.History[:i], m.History[i+1:]...)
			break
		}
	}

	m.History = append([]string{input}, m.History...)

	if len(m.History) > m.MaxHistoryItems && m.MaxHistoryItems > 0 {
		m.History = m.History[:m.MaxHistoryItems]
	}

	m.selectedIndex = -1
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(revsetMsg); ok {
		msg = k.msg
	}
	if m.bookmarks != nil {
		if cmd, handled := m.updateBookmarks(msg); handled {
			return cmd
		}
	}

	switch msg := msg.(type) {
	case intents.Intent:
		cmd, _ := m.HandleIntent(msg)
		return cmd
	case remotesChangedMsg:
		// The bookmarks view closed before the command finished.
		return common.Refresh
	case completionScrollMsg:
		if msg.Horizontal {
			return nil
		}
		m.listRenderer.SetScrollOffset(max(m.listRenderer.ScrollOffset()+msg.Delta, 0))
		return nil
	case completionClickMsg:
		if msg.index >= 0 && msg.index < len(m.completionItems) {
			m.selectedIndex = msg.index
			item := m.completionItems[msg.index]
			m.selectCompletionItem(item)
		}
		return nil
	case tea.KeyMsg:
		if !m.editing {
			return nil
		}
	case common.UpdateRevSetMsg:
		if m.workspaces != nil && string(msg) != workspacesRevset {
			m.restore = m.workspaces.restore
			m.workspaces = nil
		}
		if string(msg) == m.restore {
			m.restore = ""
		}
		if m.editing {
			m.editing = false
		}
		m.autoComplete.SetValue(string(msg))
		m.userInput = string(msg)
		return nil
	case EditRevSetMsg:
		cmd, _ := m.HandleIntent(intents.Edit{})
		return cmd
	}

	prevValue := m.autoComplete.Value()
	cmd := m.autoComplete.Update(msg)

	// If the value changed due to user typing (not tab cycling),
	// update userInput, reset selection, and re-filter completions
	newValue := m.autoComplete.Value()
	if newValue != prevValue {
		m.userInput = newValue
		m.selectedIndex = -1 // reset to no selection
		m.updateCompletionItems()
	}

	return cmd
}

func (m *Model) selectCompletionItem(item CompletionItem) {
	newValue := m.applyCompletion(m.userInput, item)

	m.autoComplete.SetValue(newValue)
	m.autoComplete.CursorEnd()
	// Commit the completion: update userInput and re-filter
	m.userInput = newValue
	m.selectedIndex = -1
	m.updateCompletionItems()
}

func (m *Model) updateCompletionItems() {
	// Use userInput for filtering, not the preview value in the text input
	m.completionItems = m.completionProvider.GetCompletionItems(m.userInput, m.History)
	// Reset scroll position when items change
	m.listRenderer.SetScrollOffset(0)
}

// updatePreview updates the text input to show a preview of the selected item
// without changing the userInput (what the user actually typed)
func (m *Model) updatePreview() {
	if m.selectedIndex < 0 || m.selectedIndex >= len(m.completionItems) {
		return
	}

	item := m.completionItems[m.selectedIndex]
	if item.Kind == KindArgument {
		m.selectCompletionItem(item)
		return
	}
	previewValue := m.applyCompletion(m.userInput, item)

	m.autoComplete.SetValue(previewValue)
	m.autoComplete.CursorEnd()
}

func (m *Model) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	if cmd, handled := m.handleWorkspacesIntent(intent); handled {
		return cmd, true
	}
	if cmd, handled := m.handleBookmarksIntent(intent); handled {
		return cmd, true
	}
	switch intent := intent.(type) {
	case intents.Set:
		m.editing = false
		m.autoComplete.Blur()
		value := intent.Value
		if strings.TrimSpace(value) == "" {
			value = m.context.DefaultRevset
		}
		return tea.Batch(common.Close, common.UpdateRevSet(value)), true
	case intents.Reset:
		m.editing = false
		m.autoComplete.Blur()
		return tea.Batch(common.Close, common.UpdateRevSet(m.context.DefaultRevset)), true
	case intents.Edit:
		m.editing = true
		m.autoComplete.Focus()
		m.completionProvider.Load(m.context.RunCommandImmediate)
		if intent.Clear {
			m.autoComplete.SetValue("")
			m.userInput = ""
		} else {
			m.userInput = m.autoComplete.Value()
		}
		m.selectedIndex = -1 // no selection initially
		m.updateCompletionItems()
		return m.autoComplete.Init(), true
	case intents.Cancel:
		if !m.editing {
			if m.restore == "" {
				return nil, false
			}
			return common.UpdateRevSet(m.restore), true
		}
		m.editing = false
		m.autoComplete.Blur()
		return nil, true
	case intents.Apply:
		if !m.editing {
			return nil, false
		}
		value := intent.Value
		if value == "" {
			value = m.autoComplete.Value()
		}
		if strings.TrimSpace(value) == "" {
			value = m.context.DefaultRevset
		}

		// Validate the revset before applying
		_, err := m.context.RunCommandImmediate(jj.RevsetValidate(value))
		if err != nil {
			return intents.Invoke(intents.AddMessage{Text: err.Error(), Err: err}), true
		}

		m.editing = false
		m.autoComplete.Blur()
		return tea.Batch(common.Close, common.UpdateRevSet(value)), true
	case intents.CompletionCycle:
		if !m.editing {
			return nil, false
		}
		if len(m.completionItems) == 0 {
			return nil, true
		}
		if intent.Reverse {
			if m.selectedIndex <= 0 {
				m.selectedIndex = len(m.completionItems) - 1
			} else {
				m.selectedIndex--
			}
		} else {
			m.selectedIndex++
			if m.selectedIndex >= len(m.completionItems) {
				m.selectedIndex = 0
			}
		}
		m.updatePreview()
		return nil, true
	case intents.CompletionMove:
		if !m.editing {
			return nil, false
		}
		if len(m.completionItems) == 0 {
			return nil, true
		}
		if intent.Delta < 0 {
			if m.selectedIndex < 0 {
				m.selectedIndex = len(m.completionItems) - 1
			} else {
				m.selectedIndex--
				if m.selectedIndex < 0 {
					m.selectedIndex = len(m.completionItems) - 1
				}
			}
			m.updatePreview()
			return nil, true
		}
		if intent.Delta > 0 {
			if m.selectedIndex < 0 {
				m.selectedIndex = 0
			} else {
				m.selectedIndex++
				if m.selectedIndex >= len(m.completionItems) {
					m.selectedIndex = 0
				}
			}
			m.updatePreview()
		}
		return nil, true
	}
	return nil, false
}

// drawHint writes text in s on a blanked row below the input.
func (m *Model) drawHint(dl *render.DisplayContext, rect layout.Rectangle, text string, s style.Style) {
	dl.AddFill(rect, ' ', style.Style{}, common.ZRevsetOverlay)
	dl.Text(rect.Min.X, rect.Min.Y, common.ZRevsetOverlay).Clip(rect).Styled(text, s).Done()
}

func (m *Model) ViewRect(dl *render.DisplayContext, box layout.Box) {

	titleStyle := theme.DefaultPalette.Get("revset", "", "title", false)
	textStyle := theme.DefaultPalette.Get("revset", "", "text", false)
	completionDimmed := theme.DefaultPalette.Get("revset", "completion", "dimmed", false)

	tb := dl.Text(box.R.Min.X, box.R.Min.Y, common.ZFuzzyInput)
	tb.Styled("revset: ", titleStyle)
	if m.editing {
		// Only render the text input part, not the completions from autoComplete.View()
		tb.Cursor(m.autoComplete.TextInput.Cursor()).Write(m.autoComplete.TextInput.View())
	} else {
		tb.Styled(m.context.CurrentRevset, textStyle)
	}
	revsetWidth, _ := tb.Measure()
	tb.Done()
	// Right-align the repository path. A revset too long to leave room for
	// all of it hides its start.
	locationPath := m.context.Location
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rel, err := filepath.Rel(home, locationPath); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			locationPath = filepath.Join("~", rel)
		}
	}
	locationRect := layout.Rect(box.R.Min.X+revsetWidth+1, box.R.Min.Y, box.R.Dx()-revsetWidth-1, 1)
	location := []rune(locationPath)
	for len(location) > 0 && render.StringWidth(string(location)) > locationRect.Dx() {
		location = location[1:]
	}
	if len(location) > 0 {
		width := render.StringWidth(string(location))
		dimmed := theme.DefaultPalette.Get("revset", "", "dimmed", false)
		dl.Text(locationRect.Max.X-width, locationRect.Min.Y, common.ZFuzzyInput).Styled(string(location), dimmed).Done()
	}

	if !m.editing {
		if m.bookmarks != nil && box.R.Dy() > 1 {
			m.viewBookmarks(dl, layout.NewBox(layout.Rect(box.R.Min.X, box.R.Min.Y+1, box.R.Dx(), 1)))
		}
		return
	}

	// Check if we have completions to show or signature help
	items := m.completionItems
	signatureHelp := m.autoComplete.SignatureHelp

	if len(items) == 0 && signatureHelp == "" {
		// Show "No suggestions" when there's input but no matches
		if m.autoComplete.Value() != "" {
			m.drawHint(dl, layout.Rect(box.R.Min.X, box.R.Max.Y, box.R.Dx(), 1), "No suggestions", completionDimmed)
		}
		return
	}

	// If no items but we have signature help, show it
	if len(items) == 0 && signatureHelp != "" {
		m.drawHint(dl, layout.Rect(box.R.Min.X, box.R.Max.Y, box.R.Dx(), 1), signatureHelp, completionDimmed)
		return
	}

	// Render the completion list as a multi-line overlay
	overlayHeight := min(len(items), maxCompletionItems)
	overlayWidth := box.R.Dx()
	outerBox := layout.NewBox(layout.Rect(box.R.Min.X, box.R.Max.Y, overlayWidth, overlayHeight))
	// Fill the background to prevent underlying content from showing through
	dl.AddFill(outerBox.R, ' ', theme.DefaultPalette.Get("revset", "completion", "", false), common.ZRevsetOverlay-1)
	completionSelected := theme.DefaultPalette.GetBlended("revset", "completion", "", true)
	m.listRenderer.Render(
		dl,
		outerBox,
		len(items),
		m.selectedIndex,
		true, // ensureCursorVisible
		func(_ int) int { return 1 },
		func(dl *render.DisplayContext, index int, rect layout.Rectangle) {
			if index < 0 || index >= len(items) {
				return
			}
			isSelected := index == m.selectedIndex
			getStyle := theme.DefaultPalette.Get
			if isSelected {
				getStyle = theme.DefaultPalette.GetBlended
			}

			item := items[index]

			ts := getStyle("revset", "completion", "text", isSelected)
			ms := getStyle("revset", "completion", "matched", isSelected)
			ds := getStyle("revset", "completion", "dimmed", isSelected)

			if isSelected {
				dl.AddFill(rect, ' ', completionSelected, common.ZRevsetOverlay-1)
			}

			tb := dl.Text(rect.Min.X, rect.Min.Y, common.ZRevsetOverlay).PreserveBackground()
			tb.Sized(pillLabel(item.Kind), ds, pillWidth, render.AlignRight)
			tb.Styled(" ", ts)
			tb.Styled(item.MatchedPart, ms)
			tb.Styled(item.RestPart, ts)
			tb.Styled(" ", ts)

			if item.SignatureHelp != "" && item.Kind != KindHistory {
				sigDisplay := item.SignatureHelp
				if _, after, ok := strings.Cut(sigDisplay, "):"); ok {
					sigDisplay = strings.TrimSpace(after)
				} else if _, after, ok := strings.Cut(sigDisplay, ":"); ok {
					sigDisplay = strings.TrimSpace(after)
				}
				tb.Styled(sigDisplay, ds)
			}
			tb.Done()
		},
		func(index int, _ tea.Mouse) tea.Msg { return completionClickMsg{index: index} },
	)
	m.listRenderer.RegisterScroll(dl, outerBox)
}

func pillLabel(kind CompletionKind) string {
	switch kind {
	case KindFunction:
		return "function"
	case KindAlias:
		return "alias"
	case KindHistory:
		return "history"
	case KindBookmark:
		return "bookmark"
	case KindTag:
		return "tag"
	case KindRemote:
		return "remote"
	case KindArgument:
		return "argument"
	default:
		return ""
	}
}

func (m *Model) applyCompletion(input string, item CompletionItem) string {
	if item.Kind == KindHistory {
		return item.Name
	}

	insertText := item.InsertText
	if insertText == "" {
		insertText = item.Name
		if item.Kind == KindFunction {
			if item.HasParameters {
				insertText += "("
			} else {
				insertText += "()"
			}
		}
		item.ReplaceStart, _ = m.completionProvider.GetLastToken(input)
	}
	if item.ReplaceStart < 0 || item.ReplaceStart > len(input) {
		item.ReplaceStart = len(input)
	}
	return input[:item.ReplaceStart] + insertText
}

// highlighted is the revision under the cursor, empty when it is not on one.
func (m *Model) highlighted() common.SelectedRevision {
	selected, _ := m.context.Selection().Highlighted.(common.SelectedRevision)
	return selected
}
