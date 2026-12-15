package status

import (
	"fmt"
	"strings"

	"github.com/idursun/jjui/internal/style"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/ui/actionmeta"
	"github.com/idursun/jjui/internal/ui/actions"
	keybindings "github.com/idursun/jjui/internal/ui/bindings"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/help"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

var _ common.ImmediateModel = (*Model)(nil)

type Model struct {
	context         *context.MainContext
	groups          []help.ScopeGroup
	mode            string
	statusExpanded  bool
	statusTruncated bool
	checkedCount    int
	conditionCache  map[string]actionmeta.Condition
	actionEnabled   func(keybindings.Action) bool
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(tea.Msg) tea.Cmd {
	return nil
}

// ViewRect renders the mode and keybinding help row.
func (m *Model) ViewRect(dl *render.DisplayContext, box layout.Box) {
	shortcutStyle := theme.DefaultPalette.Get("status", "", "shortcut", false)
	dimmedStyle := theme.DefaultPalette.Get("status", "", "dimmed", false)
	text := theme.DefaultPalette.Get("status", "", "text", false)
	titleStyle := theme.DefaultPalette.Get("status", "", "title", false)

	width := box.R.Dx()
	dl.AddFill(box.R, ' ', text, 0)
	tb := dl.Text(box.R.Min.X, box.R.Min.Y, 0).Clip(box.R)
	// without a mode label, indent by the label's left padding to line up with the prompt label above
	prefixWidth := 1
	if m.mode != "" {
		labelWidth := max(10, len(m.mode)+2)
		tb.Pad(1, titleStyle).Sized(m.mode, titleStyle, labelWidth-2, render.AlignLeft).Pad(1, titleStyle)
		prefixWidth += labelWidth
	}
	tb.Styled(" ", text)
	if m.checkedCount > 0 {
		checked := fmt.Sprintf("%d checked", m.checkedCount)
		tb.Styled(checked, shortcutStyle).Styled(" ", text)
		prefixWidth += render.StringWidth(checked) + 1
	}
	if len(m.groups) > 0 && !m.statusExpanded {
		m.statusTruncated = writeGroupedHelp(tb, m.groups, max(0, width-prefixWidth), shortcutStyle, dimmedStyle)
	}
	tb.Done()
	m.renderExpandedStatus(dl, box, width, text, titleStyle, shortcutStyle, dimmedStyle)
}

// renderExpandedStatus draws the expanded help above the status row, below
// a rule, with a 2-column margin on both sides.
func (m *Model) renderExpandedStatus(dl *render.DisplayContext, box layout.Box, width int, text, title, shortcut, dimmed style.Style) {
	if !m.statusExpanded || len(m.groups) == 0 {
		return
	}

	// Keep at least one row of the main view visible above the expanded help.
	// The full keybinding list is available from the dedicated help view.
	maxLines := max(1, box.R.Min.Y-1)
	lines := expandedHelpLines(m.groups, max(0, width-4), maxLines)
	startY := box.R.Min.Y - len(lines)

	background := style.Style{}.Background(text.GetBackground())
	dl.AddFill(layout.Rect(box.R.Min.X, startY, width, len(lines)+1), ' ', background, common.ZExpandedStatus)
	if startY >= 0 {
		dl.Text(box.R.Min.X, startY, common.ZExpandedStatus).PreserveBackground().
			Styled(strings.Repeat("─", max(0, width)), dimmed).
			Done()
	}
	for i, line := range lines {
		y := startY + 1 + i
		if y < 0 {
			continue
		}
		tb := dl.Text(box.R.Min.X+2, y, common.ZExpandedStatus).Clip(layout.Rect(box.R.Min.X, y, width, 1)).PreserveBackground()
		line.write(tb, text, title, shortcut, dimmed)
		tb.Done()
	}
}

// SetActionEnabled sets how the help asks whether an action is available, so
// it hides what a key press would not run.
func (m *Model) SetActionEnabled(enabled func(keybindings.Action) bool) {
	m.actionEnabled = enabled
}

func (m *Model) SetCheckedCount(count int) {
	m.checkedCount = count
}

func (m *Model) Sync(scopes []common.Scope, sequenceHelp []help.Entry) {
	for _, scope := range common.VisibleScopes(scopes) {
		if scope.Name == "" || scope.HideFromHelp {
			continue
		}
		// prompts draw their own mode label next to their input
		if scope.Name == actions.ScopeStatusInput || scope.Name == actions.ScopeQuickSearchInput {
			m.mode = ""
		} else {
			m.mode = strings.ToLower(help.ScopeDisplayName(string(scope.Name)))
		}
		break
	}
	if sequenceHelp != nil {
		m.setHelp(sequenceHelp)
		return
	}
	m.setHelpFromScopes(scopes)
}

func (m *Model) setHelpFromScopes(scopes []common.Scope) {
	var scopeNames []keybindings.ScopeName
	for _, scope := range common.VisibleScopes(scopes) {
		if scope.Name != "" && !scope.HideFromHelp {
			scopeNames = append(scopeNames, scope.Name)
		}
	}
	visible := make(map[string]bool, len(scopeNames))
	for _, scope := range scopeNames {
		visible[string(scope)] = true
	}
	if m.conditionCache == nil {
		m.conditionCache = make(map[string]actionmeta.Condition)
	}
	var visibleBindings []config.BindingConfig
	for _, bindings := range [][]config.BindingConfig{
		config.Current.Bindings,
		help.CancelBindings(common.VisibleScopes(scopes), config.Current.Bindings),
	} {
		for _, binding := range bindings {
			if visible[strings.TrimSpace(binding.Scope)] {
				visibleBindings = append(visibleBindings, binding)
			}
		}
	}
	groups := help.BuildGroupedFromBindingsWithAvailability(scopeNames, visibleBindings, func(binding config.BindingConfig) bool {
		if m.actionEnabled != nil && !m.actionEnabled(keybindings.Action(strings.TrimSpace(binding.Action))) {
			return false
		}
		condition, valid := m.condition(binding.When)
		return valid && condition.Matches(m.context)
	})
	help.MarkOverriddenKeys(groups)
	m.setGroups(groups)
}

func (m *Model) condition(source string) (actionmeta.Condition, bool) {
	condition, ok := m.conditionCache[source]
	if ok {
		return condition, true
	}
	condition, err := actionmeta.ParseCondition(source)
	if err != nil {
		return actionmeta.Condition{}, false
	}
	m.conditionCache[source] = condition
	return condition, true
}

func (m *Model) setHelp(entries []help.Entry) {
	if len(entries) == 0 {
		m.setGroups(nil)
		return
	}
	m.setGroups([]help.ScopeGroup{{Entries: entries}})
}

func (m *Model) setGroups(groups []help.ScopeGroup) {
	if len(m.groups) != len(groups) {
		m.statusExpanded = false
	}
	m.groups = groups
}

// StatusExpanded returns whether the help overlay is currently expanded.
func (m *Model) StatusExpanded() bool {
	return m.statusExpanded
}

// ToggleStatusExpand toggles the expanded footer help view.
func (m *Model) ToggleStatusExpand() {
	if m.statusExpanded || m.statusTruncated {
		m.statusExpanded = !m.statusExpanded
	}
}

// SetStatusExpanded forces expanded help visibility.
func (m *Model) SetStatusExpanded(expanded bool) {
	m.statusExpanded = expanded
}

func (m *Model) Help() []help.ScopeGroup {
	return m.groups
}

func (m *Model) Mode() string {
	return m.mode
}

// helpItem is a key and what it does, drawn as "key desc". An item that is
// off is struck through.
type helpItem struct {
	label, desc string
	off         bool
}

func (e helpItem) width() int {
	return render.StringWidth(e.label) + 1 + render.StringWidth(e.desc)
}

func (e helpItem) write(tb *render.TextBuilder, shortcut, dimmed style.Style) {
	if e.off {
		tb.Styled(e.label+" "+e.desc, dimmed.Strikethrough(true))
		return
	}
	tb.Styled(e.label, shortcut).Pad(1, dimmed).Styled(e.desc, dimmed)
}

// helpLine is a line of the expanded help: a group's title, or its items in
// columns colWidth wide.
type helpLine struct {
	title    string
	items    []helpItem
	colWidth int
}

func (l helpLine) write(tb *render.TextBuilder, text, title, shortcut, dimmed style.Style) {
	if l.title != "" {
		tb.Pad(1, title).Styled(l.title, title).Pad(1, title)
		return
	}
	for i, item := range l.items {
		item.write(tb, shortcut, dimmed)
		if i < len(l.items)-1 {
			tb.Pad(max(0, l.colWidth-item.width()), text)
		}
	}
}

func expandedHelpLines(groups []help.ScopeGroup, maxWidth, maxLines int) []helpLine {
	expandKey := expandStatusKey(groups)
	closeHint := helpLine{items: []helpItem{{label: expandKey + "/esc", desc: "close help"}}}
	fullHelpHint := helpLine{items: []helpItem{{label: fullHelpKey(groups), desc: "full help"}}}

	groupItems := make([][]helpItem, len(groups))
	maxEntryWidth := 0
	for i, group := range groups {
		items, groupMaxEntryWidth := collectGroupEntries(group.Entries)
		groupItems[i] = items
		maxEntryWidth = max(maxEntryWidth, groupMaxEntryWidth)
	}

	var allLines []helpLine
	for i, group := range groups {
		if i > 0 {
			allLines = append(allLines, helpLine{})
		}
		if group.Name != "" {
			allLines = append(allLines, helpLine{title: group.Name})
		}
		allLines = append(allLines, buildHelpGrid(groupItems[i], maxEntryWidth, maxWidth)...)
	}
	allLines = append(allLines, helpLine{}, closeHint)
	if maxLines > 0 && len(allLines) > maxLines {
		// Reserve space for a full-help hint and the close hint when the
		// expanded status cannot fit in the available viewport.
		if maxLines == 1 {
			allLines = []helpLine{closeHint}
		} else {
			const hintLines = 2
			contentLines := maxLines - hintLines
			allLines = append(allLines[:contentLines], fullHelpHint, closeHint)
		}
	}
	return allLines
}

func collectGroupEntries(entries []help.Entry) ([]helpItem, int) {
	var items []helpItem
	maxEntryWidth := 0
	for _, entry := range entries {
		if entry.Label == "" || entry.Desc == "" {
			continue
		}
		item := helpItem{label: entry.Label, desc: entry.Desc, off: entry.Overridden || entry.Disabled}
		items = append(items, item)
		maxEntryWidth = max(maxEntryWidth, item.width())
	}
	return items, maxEntryWidth
}

// buildHelpGrid arranges items, column by column, into a grid that fits
// within maxWidth.
func buildHelpGrid(items []helpItem, maxEntryWidth, maxWidth int) []helpLine {
	colWidth := maxEntryWidth + 2
	numCols := max(maxWidth/colWidth, 1)
	numRows := (len(items) + numCols - 1) / numCols

	var lines []helpLine
	for row := range numRows {
		line := helpLine{colWidth: colWidth}
		for col := range numCols {
			if idx := col*numRows + row; idx < len(items) {
				line.items = append(line.items, items[idx])
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// writeGroupedHelp writes the collapsed help bar, groups separated by │, and
// reports whether it had to leave entries out.
func writeGroupedHelp(tb *render.TextBuilder, groups []help.ScopeGroup, maxWidth int, shortcut, dimmed style.Style) bool {
	const separatorWidth = 3 // " • " and " │ "
	more := helpItem{label: expandStatusKey(groups), desc: "more"}
	moreHintWidth := separatorWidth + more.width()

	currentWidth := 0
	entryCount := 0
	for gi, group := range groups {
		firstInGroup := true
		items := barItems(group.Entries)
		for ii, item := range items {
			addedWidth := item.width()
			if entryCount > 0 {
				addedWidth += separatorWidth
			}

			isLast := gi == len(groups)-1 && ii == len(items)-1
			reservedWidth := 0
			if !isLast {
				reservedWidth = moreHintWidth
			}

			if maxWidth > 0 && currentWidth+addedWidth+reservedWidth > maxWidth {
				tb.Styled(" • ", dimmed)
				more.write(tb, shortcut, dimmed)
				return true
			}

			if entryCount > 0 {
				if firstInGroup {
					tb.Styled(" │ ", dimmed)
				} else {
					tb.Styled(" • ", dimmed)
				}
			}
			item.write(tb, shortcut, dimmed)
			currentWidth += addedWidth
			entryCount++
			firstInGroup = false
		}
	}
	return false
}

// barItems returns a group's active entries for the collapsed bar, folding
// sequences that share a first key into one item ("i bookmark, tag, …").
func barItems(entries []help.Entry) []helpItem {
	var items []helpItem
	folded := map[string]int{}
	descs := map[string][]string{}
	for _, entry := range entries {
		if entry.Label == "" || entry.Desc == "" || entry.Overridden || entry.Disabled {
			continue
		}
		if entry.Prefix == "" {
			items = append(items, helpItem{label: entry.Label, desc: entry.Desc})
			continue
		}
		if _, ok := folded[entry.Prefix]; !ok {
			folded[entry.Prefix] = len(items)
			items = append(items, helpItem{label: entry.Prefix})
		}
		descs[entry.Prefix] = append(descs[entry.Prefix], entry.Desc)
	}
	for prefix, i := range folded {
		d := descs[prefix]
		if len(d) > 2 {
			d = append(d[:2:2], "…")
		}
		items[i].desc = strings.Join(d, ", ")
	}
	return items
}

func expandStatusKey(groups []help.ScopeGroup) string {
	return actionKey(groups, "ui.expand_status", "?")
}

func fullHelpKey(groups []help.ScopeGroup) string {
	return actionKey(groups, "ui.open_help", "f1")
}

// actionKey returns the label of the first active entry bound to action.
func actionKey(groups []help.ScopeGroup, action, fallback string) string {
	for _, entry := range help.FlatEntries(groups) {
		if entry.Action == action && !entry.Overridden && !entry.Disabled {
			return entry.Label
		}
	}
	return fallback
}

func New(context *context.MainContext) *Model {
	return &Model{
		context: context,
	}
}
