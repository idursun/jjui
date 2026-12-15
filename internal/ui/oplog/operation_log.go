package oplog

import (
	"bytes"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/screen"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

type updateOpLogMsg struct {
	Rows []row
}

type opLogParentMsg struct {
	from   string
	parent string
}

type OpLogClickedMsg struct {
	Index int
}

type OpLogScrollMsg struct {
	Delta      int
	Horizontal bool
}

func newOpLogScrollMsg(msg tea.MouseMsg) tea.Msg {
	delta, horizontal := render.WheelDelta(msg)
	return OpLogScrollMsg{Delta: delta, Horizontal: horizontal}
}

var _ common.ImmediateModel = (*Model)(nil)
var _ common.SelectionProvider = (*Model)(nil)

type Model struct {
	context          *context.MainContext
	listRenderer     *render.ListRenderer
	rows             []row
	cursor           int
	ensureCursorView bool
	quickSearch      string
}

func (m *Model) Len() int {
	if m.rows == nil {
		return 0
	}
	return len(m.rows)
}

func (m *Model) SetCursor(index int) {
	if index >= 0 && index < len(m.rows) {
		m.cursor = index
		m.ensureCursorView = true
	}
}

func (m *Model) HasQuickSearch() bool {
	return m.quickSearch != ""
}

func (m *Model) Scopes() []common.Scope {
	var ret []common.Scope
	if m.HasQuickSearch() {
		ret = append(ret, common.Scope{
			Name:    actions.ScopeOplogQuickSearch,
			Leak:    common.LeakNone,
			Handler: m,
		})
	}
	ret = append(ret, common.Scope{
		Name:    actions.ScopeOplog,
		Leak:    common.LeakAll,
		Handler: m,
	})
	return ret
}

func (m *Model) Init() tea.Cmd {
	return func() tea.Msg {
		output, err := m.context.RunCommandImmediate(jj.OpLogLabelled(config.Current.OpLog.Limit))
		if err != nil {
			panic(err)
		}
		return updateOpLogMsg{Rows: parseRows(bytes.NewReader(output))}
	}
}

func (m *Model) Scroll(delta int) tea.Cmd {
	m.ensureCursorView = false
	currentStart := m.listRenderer.ScrollOffset()
	desiredStart := currentStart + delta
	m.listRenderer.SetScrollOffset(desiredStart)
	return nil
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case intents.Intent:
		cmd, _ := m.HandleIntent(msg)
		return cmd
	case common.QuickSearchMsg:
		m.quickSearch = strings.ToLower(string(msg))
		m.SetCursor(m.search(0, false))
		return nil
	case updateOpLogMsg:
		m.rows = msg.Rows
		return nil
	case opLogParentMsg:
		m.moveToParent(msg)
		return nil
	case OpLogClickedMsg:
		if msg.Index >= 0 && msg.Index < len(m.rows) {
			m.cursor = msg.Index
			m.ensureCursorView = true
			return nil
		}
	case OpLogScrollMsg:
		if msg.Horizontal {
			return nil
		}
		return m.Scroll(msg.Delta)
	}
	return nil
}

func (m *Model) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent := intent.(type) {
	case intents.OpLogNavigate:
		return m.navigate(intent.Delta, intent.IsPage), true
	case intents.OpLogClose:
		return m.close(), true
	case intents.OpLogShowDiff:
		return m.showDiff(intent), true
	case intents.OpLogRestore:
		return m.restore(intent), true
	case intents.OpLogRevert:
		return m.revert(intent), true
	case intents.OpLogJumpToParent:
		return m.jumpToParent(), true
	case intents.QuickSearchCycle:
		offset := 1
		if intent.Reverse {
			offset = -1
		}
		m.SetCursor(m.search(m.cursor+offset, intent.Reverse))
		return nil, true
	case intents.OpLogQuickSearchClear:
		m.quickSearch = ""
		return nil, true
	}
	return nil, false
}

func (m *Model) navigate(delta int, page bool) tea.Cmd {
	if len(m.rows) == 0 {
		return nil
	}

	// Calculate step (convert page scroll to item count)
	step := delta
	if page {
		firstRowIndex := m.listRenderer.FirstRowIndex()
		lastRowIndex := m.listRenderer.LastRowIndex()
		span := max(lastRowIndex-firstRowIndex-1, 1)
		if step < 0 {
			step = -span
		} else {
			step = span
		}
	}

	// Calculate new cursor position
	totalItems := len(m.rows)
	newCursor := m.cursor + step
	if newCursor < 0 {
		newCursor = 0
	} else if newCursor >= totalItems {
		newCursor = totalItems - 1
	}

	m.SetCursor(newCursor)
	return nil
}

func (m *Model) jumpToParent() tea.Cmd {
	if len(m.rows) == 0 {
		return nil
	}
	from := m.rows[m.cursor].OperationId
	ctx := m.context
	return func() tea.Msg {
		output, err := ctx.RunCommandImmediate(jj.OpParents(from))
		if err != nil {
			return nil
		}
		parent, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
		return opLogParentMsg{from: from, parent: parent}
	}
}

// moveToParent matches by prefix because rows show ids as the op log template
// shortens them.
func (m *Model) moveToParent(msg opLogParentMsg) {
	if msg.parent == "" || len(m.rows) == 0 || m.rows[m.cursor].OperationId != msg.from {
		return
	}
	for i, r := range m.rows {
		if r.OperationId != "" && strings.HasPrefix(msg.parent, r.OperationId) {
			m.SetCursor(i)
			return
		}
	}
}

func (m *Model) Selection() common.SelectionSnapshot {
	if len(m.rows) == 0 {
		return common.SelectionSnapshot{}
	}
	return common.SelectionSnapshot{
		Highlighted: context.SelectedOperation{OperationId: m.rows[m.cursor].OperationId},
	}
}

func (m *Model) search(startIndex int, backward bool) int {
	items := make([]screen.Searchable, len(m.rows))
	for i := range m.rows {
		items[i] = &m.rows[i]
	}
	return common.CircularSearch(items, m.quickSearch, startIndex, m.cursor, backward)
}

func (m *Model) close() tea.Cmd {
	return tea.Batch(common.Close, common.Refresh)
}

func (m *Model) showDiff(intent intents.OpLogShowDiff) tea.Cmd {
	opId := intent.OperationId
	if opId == "" {
		if len(m.rows) == 0 {
			return nil
		}
		opId = m.rows[m.cursor].OperationId
	}
	return func() tea.Msg {
		output, _ := m.context.RunCommandImmediateWithEnv(jj.OpShow(opId), m.context.DiffEnv())
		return intents.DiffShow{Content: string(output)}
	}
}

func (m *Model) restore(intent intents.OpLogRestore) tea.Cmd {
	opId := intent.OperationId
	if opId == "" {
		if len(m.rows) == 0 {
			return nil
		}
		opId = m.rows[m.cursor].OperationId
	}
	return tea.Batch(common.Close, m.context.RunCommand(jj.OpRestore(opId), common.Refresh))
}

func (m *Model) revert(intent intents.OpLogRevert) tea.Cmd {
	opId := intent.OperationId
	if opId == "" {
		if len(m.rows) == 0 {
			return nil
		}
		opId = m.rows[m.cursor].OperationId
	}
	return tea.Batch(common.Close, m.context.RunCommand(jj.OpRevert(opId), common.Refresh))
}

func (m *Model) ViewRect(dl *render.DisplayContext, box layout.Box) {
	if m.rows == nil {
		r := box.Center(render.StringWidth("loading"), 1).R
		dl.Text(r.Min.X, r.Min.Y, 0).Clip(r).Styled("loading", style.Style{}).Done()
		return
	}

	measure := func(index int) int {
		return len(m.rows[index].Lines)
	}

	textStyle := theme.DefaultPalette.Get("oplog", "", "text", false)
	selectedStyle := theme.DefaultPalette.GetBlended("oplog", "", "", true)
	matchedStyle := theme.DefaultPalette.Get("oplog", "", "matched", false)

	renderItem := func(dl *render.DisplayContext, index int, itemRect layout.Rectangle) {
		row := m.rows[index]
		isSelected := index == m.cursor
		styleOverride := textStyle
		if isSelected {
			styleOverride = selectedStyle
		}
		highlight := matchedStyle.Inherit(styleOverride)

		y := itemRect.Min.Y
		for _, line := range row.Lines {
			var matches [][2]int
			if m.quickSearch != "" {
				var lineText strings.Builder
				for _, segment := range line.Segments {
					lineText.WriteString(segment.Text)
				}
				matches = common.MatchRanges(lineText.String(), m.quickSearch)
			}
			lineRect := layout.Rect(itemRect.Min.X, y, itemRect.Dx(), 1)
			dl.AddFill(lineRect, ' ', styleOverride, 0)
			tb := dl.Text(lineRect.Min.X, y, 0).Clip(lineRect)
			offset := 0
			for _, segment := range line.Segments {
				text := segment.Text
				s := segment.Style.Inherit(styleOverride)
				common.SplitByRanges(text, offset, matches, func(piece string, matched bool) {
					if matched {
						tb.Styled(piece, highlight)
					} else {
						tb.Styled(piece, s)
					}
				})
				offset += len(text)
			}
			tb.Done()
			y++
		}
	}

	clickMsg := func(index int, _ tea.Mouse) tea.Msg {
		return OpLogClickedMsg{Index: index}
	}

	m.listRenderer.Render(
		dl,
		box,
		len(m.rows),
		m.cursor,
		m.ensureCursorView,
		measure,
		renderItem,
		clickMsg,
	)
	m.listRenderer.RegisterScroll(dl, box)

	m.ensureCursorView = false
}

func New(context *context.MainContext) *Model {
	m := &Model{
		context: context,
		rows:    nil,
		cursor:  0,
	}
	m.listRenderer = render.NewListRenderer(newOpLogScrollMsg)
	return m
}
