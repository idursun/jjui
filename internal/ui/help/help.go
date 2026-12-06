package help

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/actions"
	keybindings "github.com/idursun/jjui/internal/ui/bindings"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

var (
	_ common.StackedModel = (*Model)(nil)
	_ common.Editable     = (*Model)(nil)
)

var scopeDisplayNames = map[string]string{
	"ui":                             "Global",
	"ui.preview":                     "Preview",
	"revisions":                      "Revisions",
	"revisions.nav":                  "Navigation",
	"revisions.rebase":               "Rebase",
	"revisions.squash":               "Squash",
	"revisions.revert":               "Revert",
	"revisions.duplicate":            "Duplicate",
	"revisions.abandon":              "Abandon",
	"revisions.set_parents":          "Set Parents",
	"revisions.details":              "Details",
	"revisions.details.confirmation": "Details Confirmation",
	"revisions.evolog":               "Evolog",
	"revisions.inline_describe":      "Inline Describe",
	"revisions.set_bookmark":         "Set Bookmark",
	"revisions.rename_workspace":     "Rename Workspace",
	"revisions.set_tag":              "Set Tag",
	"revisions.add_workspace":        "Add Workspace",
	"revisions.remove_workspace":     "Remove Workspace",
	"revisions.target_picker":        "Target Picker",
	"revisions.ace_jump":             "Ace Jump",
	"revisions.quick_search":         "Quick Search",
	"revisions.quick_search.input":   "Quick Search Input",
	"oplog":                          "Oplog",
	"oplog.quick_search":             "Oplog Search",
	"diff":                           "Diff",
	"undo":                           "Undo",
	"redo":                           "Redo",
	"revset":                         "Revset",
	"command_history":                "Command History",
	"file_view":                      "File View",
	"file_view.path":                 "File View Path",
	"status.input":                   "Status Input",
	"input":                          "Input",
	"password":                       "Password",
	"choose":                         "Choose",
	"choose.filter_input":            "Choose Filter",
}

// scopeOrder defines the display order of scopes in the help view.
var scopeOrder = []string{
	"revisions",
	"revisions.nav",
	"revisions.rebase",
	"revisions.squash",
	"revisions.revert",
	"revisions.duplicate",
	"revisions.abandon",
	"revisions.set_parents",
	"revisions.details",
	"revisions.details.confirmation",
	"revisions.evolog",
	"revisions.inline_describe",
	"revisions.set_bookmark",
	"revisions.rename_workspace",
	"revisions.set_tag",
	"revisions.add_workspace",
	"revisions.remove_workspace",
	"revisions.target_picker",
	"revisions.ace_jump",
	"revisions.quick_search",
	"revisions.quick_search.input",
	"oplog",
	"oplog.quick_search",
	"diff",
	"file_view",
	"file_view.path",
	"command_history",
	"undo",
	"redo",
	"revset",
	"status.input",
	"ui",
	"ui.preview",
}

type Model struct {
	groups    []ScopeGroup
	scroll    int
	input     textinput.Model
	filtering bool
	filtered  []ScopeGroup
}

func newHelpScrollMsg(msg tea.MouseMsg) tea.Msg {
	delta, horizontal := render.WheelDelta(msg)
	if horizontal {
		return nil
	}
	return intents.HelpScroll{Delta: delta}
}

func (m *Model) IsEditing() bool {
	return m.filtering
}

func (m *Model) Scopes() []common.Scope {
	if m.IsEditing() {
		return []common.Scope{
			{
				Name:    actions.ScopeHelp + ".filter_input",
				Leak:    common.LeakNone,
				Handler: m,
			},
			{
				Name:    actions.ScopeHelp,
				Leak:    common.LeakNone,
				Handler: m,
			},
		}
	}
	return []common.Scope{
		{
			Name:    actions.ScopeHelp,
			Leak:    common.LeakAll,
			Handler: m,
		},
	}
}

func (m *Model) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch msg := intent.(type) {
	case intents.Cancel:
		if m.filtering {
			m.filtering = false
			m.input.Reset()
			m.input.Blur()
			m.filtered = nil
			m.scroll = 0
			return nil, true
		}
		return common.Close, true
	case intents.Apply:
		if m.filtering {
			m.filtering = false
			m.input.Blur()
			return nil, true
		}
		return nil, false
	case intents.HelpClose:
		return common.Close, true
	case intents.HelpFilter:
		m.filtering = true
		return m.input.Focus(), true
	case intents.HelpScroll:
		if msg.Delta == 0 {
			m.scroll = 0
		} else {
			m.scroll = max(0, m.scroll+msg.Delta)
		}
		return nil, true
	}
	return nil, false
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case intents.Intent:
		cmd, _ := m.HandleIntent(msg)
		return cmd
	case tea.KeyMsg, tea.PasteMsg:
		if m.filtering {
			prev := m.input.Value()
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			if m.input.Value() != prev {
				m.applyFilter()
				m.scroll = 0
			}
			return cmd
		}
	}
	return nil
}

func (m *Model) applyFilter() {
	query := strings.ToLower(strings.TrimSpace(m.input.Value()))
	if query == "" {
		m.filtered = nil
		return
	}
	var result []ScopeGroup
	for _, group := range m.groups {
		var matched []Entry
		for _, e := range group.Entries {
			if strings.Contains(strings.ToLower(e.Desc), query) ||
				strings.Contains(strings.ToLower(e.Label), query) ||
				strings.Contains(strings.ToLower(group.Name), query) {
				matched = append(matched, e)
			}
		}
		if len(matched) > 0 {
			result = append(result, ScopeGroup{Name: group.Name, Entries: matched})
		}
	}
	m.filtered = result
}

func (m *Model) ViewRect(dl *render.DisplayContext, box layout.Box) {
	borderStyle := theme.DefaultPalette.GetBorderStyle("help", "", "border", false)
	titleStyle := theme.DefaultPalette.Get("help", "", "title", false)
	headingStyle := titleStyle
	shortcutStyle := theme.DefaultPalette.Get("help", "", "shortcut", false)
	dimmed := theme.DefaultPalette.Get("help", "", "dimmed", false)
	dimmedStyle := dimmed.Lipgloss()
	descStyle := theme.DefaultPalette.Get("help", "", "desc", false).Inherit(dimmed)

	inputStyles := m.input.Styles()
	inputStyles.Focused.Text = shortcutStyle.Lipgloss()
	inputStyles.Focused.Placeholder = dimmedStyle
	inputStyles.Blurred.Text = shortcutStyle.Lipgloss()
	inputStyles.Blurred.Placeholder = dimmedStyle
	m.input.SetStyles(inputStyles)

	pw, ph := box.R.Dx(), box.R.Dy()
	contentWidth := max(min(pw, 120)-4, 0)
	contentHeight := max(min(ph, 50)-4, 0)
	menuWidth := max(contentWidth+2, 0)
	menuHeight := max(contentHeight+2, 0)
	frame := box.Center(menuWidth, menuHeight)
	if frame.R.Dx() <= 0 || frame.R.Dy() <= 0 {
		return
	}

	dl.AddBackdrop(box.R, common.ZMenuBorder-1)
	contentBox := frame.Inset(1)
	if contentBox.R.Dx() <= 0 || contentBox.R.Dy() <= 0 {
		return
	}
	surfaceRect := contentBox.R
	dl.AddFill(surfaceRect, ' ', dimmed, common.ZMenuContent)

	dl.AddBorder(frame.R, render.NormalBorder, borderStyle, common.ZMenuBorder)

	titleBox, contentBox := contentBox.CutTop(1)
	dl.Text(titleBox.R.Min.X, titleBox.R.Min.Y, common.ZMenuContent).Clip(titleBox.R).PreserveBackground().
		Styled("  Keybindings  ", titleStyle).
		Done()

	filterBox, contentBox := contentBox.CutTop(1)
	dl.Text(filterBox.R.Min.X, filterBox.R.Min.Y, common.ZMenuContent).Clip(filterBox.R).PreserveBackground().
		Write("  ").
		Cursor(m.input.Cursor()).
		Write(m.input.View()).
		Done()

	_, contentBox = contentBox.CutTop(1)

	groups := m.groups
	if m.filtered != nil {
		groups = m.filtered
	}
	var lines []func(tb *render.TextBuilder)
	for i, group := range groups {
		if i > 0 {
			lines = append(lines, func(*render.TextBuilder) {})
		}
		heading := "  " + group.Name + " "
		width := contentBox.R.Dx()
		lines = append(lines, func(tb *render.TextBuilder) { tb.Sized(heading, headingStyle, width, render.AlignLeft) })
		lines = append(lines, m.renderEntries(group.Entries, contentBox.R.Dx(), shortcutStyle, descStyle)...)
	}

	// clamp scroll
	maxScroll := max(0, len(lines)-contentBox.R.Dy())
	m.scroll = min(m.scroll, maxScroll)

	// Enable mouse wheel scrolling in the help content area.
	dl.AddInteractionFn(contentBox.R, newHelpScrollMsg, render.InteractionScroll, common.ZMenuContent)

	visible := lines[m.scroll:]
	if len(visible) > contentBox.R.Dy() {
		visible = visible[:contentBox.R.Dy()]
	}

	for i, line := range visible {
		y := contentBox.R.Min.Y + i
		rect := layout.Rect(contentBox.R.Min.X, y, contentBox.R.Dx(), 1)
		tb := dl.Text(rect.Min.X, rect.Min.Y, common.ZMenuContent).Clip(rect).PreserveBackground()
		line(tb)
		tb.Done()
	}
}

func (m *Model) renderEntries(entries []Entry, width int, shortcutStyle, descStyle style.Style) []func(tb *render.TextBuilder) {
	maxLabelWidth := 0
	for _, e := range entries {
		if w := render.StringWidth(e.Label); w > maxLabelWidth {
			maxLabelWidth = w
		}
	}

	colWidth := maxLabelWidth + 2 + 20 // label + gap + desc estimate
	numCols := min(max(width/colWidth, 1), 3)
	actualColWidth := width / numCols
	numRows := (len(entries) + numCols - 1) / numCols

	var lines []func(tb *render.TextBuilder)
	for row := range numRows {
		lines = append(lines, func(tb *render.TextBuilder) {
			for col := range numCols {
				idx := col*numRows + row
				if idx >= len(entries) {
					continue
				}
				e := entries[idx]
				tb.Write("  ").Sized(e.Label, shortcutStyle, maxLabelWidth+1, render.AlignLeft).Write(" ").Styled(e.Desc, descStyle)
				entryWidth := 2 + maxLabelWidth + 1 + 1 + render.StringWidth(e.Desc)
				if col < numCols-1 {
					tb.Write(strings.Repeat(" ", max(0, actualColWidth-entryWidth)))
				}
			}
		})
	}
	return lines
}

func New() *Model {
	var scopes []common.Scope
	for _, name := range scopeOrder {
		scopes = append(scopes, common.Scope{Name: keybindings.ScopeName(name)})
	}
	groups := buildGroups(WithCancelBindings(scopes, config.Current.Bindings))

	ti := textinput.New()
	ti.Placeholder = "search"
	ti.Prompt = "/ "
	ti.SetWidth(40)
	ti.SetVirtualCursor(false)

	return &Model{
		groups: groups,
		input:  ti,
	}
}

var skipScopes = map[string]bool{
	"help":                true,
	"input":               true,
	"password":            true,
	"choose":              true,
	"choose.filter_input": true,
}

func buildGroups(bindings []config.BindingConfig) []ScopeGroup {
	byScope := make(map[string][]config.BindingConfig)
	for _, b := range bindings {
		scope := strings.TrimSpace(b.Scope)
		if skipScopes[scope] {
			continue
		}
		byScope[scope] = append(byScope[scope], b)
	}

	var groups []ScopeGroup
	seen := make(map[string]bool)

	for _, scope := range scopeOrder {
		scopeBindings, ok := byScope[scope]
		if !ok {
			continue
		}
		seen[scope] = true
		entries := bindingsToEntries(scopeBindings)
		if len(entries) == 0 {
			continue
		}
		name := ScopeDisplayName(scope)
		groups = append(groups, ScopeGroup{Name: name, Entries: entries})
	}

	// Any scopes not in scopeOrder
	for scope, scopeBindings := range byScope {
		if seen[scope] {
			continue
		}
		entries := bindingsToEntries(scopeBindings)
		if len(entries) == 0 {
			continue
		}
		name := ScopeDisplayName(scope)
		groups = append(groups, ScopeGroup{Name: name, Entries: entries})
	}

	return groups
}

func bindingsToEntries(bindings []config.BindingConfig) []Entry {
	var entries []Entry
	seenActions := make(map[string]bool)
	unconditional := func(b config.BindingConfig) bool { return strings.TrimSpace(b.When) == "" }
	for i, b := range bindings {
		action := strings.TrimSpace(b.Action)
		if action == "" || reboundLater(bindings, i, unconditional) {
			continue
		}
		label := BindingLabel(b)
		if label == "" {
			continue
		}
		desc := strings.TrimSpace(b.Desc)
		if desc == "" {
			desc = descFromAction(action)
		}

		key := action + "|" + desc
		if seenActions[key] {
			continue
		}
		seenActions[key] = true

		entries = append(entries, Entry{Label: label, Desc: desc})
	}
	return entries
}

func ScopeDisplayName(scope string) string {
	if name, ok := scopeDisplayNames[scope]; ok {
		return name
	}
	// Derive from scope string
	parts := strings.Split(scope, ".")
	last := parts[len(parts)-1]
	return strings.ReplaceAll(last, "_", " ")
}
