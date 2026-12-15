package revisions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/config"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/parser"
	"github.com/idursun/jjui/internal/screen"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/bindings"
	"github.com/idursun/jjui/internal/ui/common"
	appContext "github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/graph"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/operations/abandon"
	"github.com/idursun/jjui/internal/ui/operations/absorb"
	"github.com/idursun/jjui/internal/ui/operations/ace_jump"
	"github.com/idursun/jjui/internal/ui/operations/bookmark"
	"github.com/idursun/jjui/internal/ui/operations/describe"
	"github.com/idursun/jjui/internal/ui/operations/details"
	"github.com/idursun/jjui/internal/ui/operations/diff_range"
	"github.com/idursun/jjui/internal/ui/operations/duplicate"
	"github.com/idursun/jjui/internal/ui/operations/evolog"
	"github.com/idursun/jjui/internal/ui/operations/new_between"
	"github.com/idursun/jjui/internal/ui/operations/rebase"
	"github.com/idursun/jjui/internal/ui/operations/revert"
	"github.com/idursun/jjui/internal/ui/operations/set_parents"
	"github.com/idursun/jjui/internal/ui/operations/squash"
	"github.com/idursun/jjui/internal/ui/operations/tag"
	"github.com/idursun/jjui/internal/ui/operations/target_picker"
	"github.com/idursun/jjui/internal/ui/operations/workspace"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

var (
	_ common.Editable          = (*Model)(nil)
	_ common.ImmediateModel    = (*Model)(nil)
	_ common.ScopeProvider     = (*Model)(nil)
	_ common.SelectionProvider = (*Model)(nil)
	_ common.StateProvider     = (*Model)(nil)
)

type Model struct {
	rows                   []parser.Row
	tag                    atomic.Uint64
	pendingReload          revisionReloadState
	offScreenRows          []parser.Row
	streamer               *graph.GraphStreamer
	hasMore                bool
	baseOp                 operations.Operation
	layers                 []common.ImmediateModel
	cursor                 int
	context                *appContext.MainContext
	output                 string
	err                    error
	quickSearch            string
	previousOpLogId        string
	isLoading              bool
	displayContextRenderer *DisplayContextRenderer
	ensureCursorView       bool
	requestInFlight        bool
	// pendingSeek is a cursor move that ran past the loaded rows; it runs
	// again after each batch.
	pendingSeek func(more bool) (tea.Cmd, bool)
	checked     []checkedObject // in the order they were checked
	focused     bool
	// focusedObjectKind and focusedObjectIndex are the text object the user
	// moved to; rows without such an object fall back to the node.
	focusedObjectKind  string
	focusedObjectIndex int
	// trackingState lets bindings offer only the applicable track action; nil
	// until the first listing arrives.
	trackingState *refTrackingState
}

type revisionReloadState struct {
	tag              uint64
	selectedRevision string
	keepSelections   bool
	// focusedBookmark is followed to wherever it points after the reload.
	focusedBookmark *textObject
}

type revisionsMsg struct {
	msg tea.Msg
}

func RevisionsCmd(msg tea.Msg) tea.Cmd {
	return func() tea.Msg {
		return revisionsMsg{msg: msg}
	}
}

type ItemClickedMsg struct {
	Index int
	Ctrl  bool
	Alt   bool
}

// ObjectClickedMsg is a click on a text object of the row at Index.
type ObjectClickedMsg struct {
	Index       int
	Kind        string
	ObjectIndex int
}

type PaneClickedMsg struct{}

type ViewportScrollMsg struct {
	Delta      int
	Horizontal bool
}

func newViewportScrollMsg(msg tea.MouseMsg) tea.Msg {
	delta, horizontal := render.WheelDelta(msg)
	return ViewportScrollMsg{Delta: delta, Horizontal: horizontal}
}

type streamingReadyMsg struct {
	streamer *graph.GraphStreamer
	tag      uint64
	err      error
	output   string
}

type opLogIdMsg struct{ id string }

type squashParentMsg struct {
	tag    uint64
	op     *squash.Operation
	anchor *jj.Commit
	parent string
}

type appendRowsBatchMsg struct {
	rows    []parser.Row
	hasMore bool
	tag     uint64
}

func (m *Model) SetCursor(index int) {
	if index >= 0 && index < len(m.rows) {
		// Unlike other kinds, elided focus does not follow the cursor to other rows.
		if index != m.cursor && m.focusedObjectKind == textObjectElided {
			m.focusedObjectKind, m.focusedObjectIndex = textObjectNode, 0
		}
		m.cursor = index
		m.ensureCursorView = true
	}
}

// selectClickedRevision moves to another revision and focuses the revision itself, not the sticky kind.
func (m *Model) selectClickedRevision(index int) {
	if index != m.cursor {
		m.focusedObjectKind, m.focusedObjectIndex = textObjectNode, 0
	}
	m.SetCursor(index)
}

func (m *Model) Scroll(delta int) tea.Cmd {
	m.ensureCursorView = false
	currentStart := m.displayContextRenderer.ScrollOffset()
	desiredStart := currentStart + delta
	m.displayContextRenderer.SetScrollOffset(desiredStart)

	// Request more rows if scrolling down and near the end
	if m.hasMore && delta > 0 {
		lastRowIndex := m.displayContextRenderer.LastRowIndex()
		if lastRowIndex >= len(m.rows)-1 {
			return m.requestMoreRows(m.tag.Load())
		}
	}
	return nil
}

func (m *Model) Len() int {
	return len(m.rows)
}

func (m *Model) activeModel() interface{ Update(tea.Msg) tea.Cmd } {
	if len(m.layers) > 0 {
		return m.layers[len(m.layers)-1]
	}
	return m.baseOperation()
}

// QueryState searches every retained revision operation from the newest layer
// back to the base operation. It deliberately ignores focus and visibility;
// a state owner remains queryable until its layer is popped or replaced.
func (m *Model) QueryState(name string) (any, bool) {
	selected := m.SelectedRevision()
	switch name {
	case "has_revision":
		return selected != nil, true
	case "at_top":
		return m.cursor == 0, true
	case "has_selection":
		return len(m.SelectedRevisions().Revisions) > 0, true
	case "has_checked":
		return slices.ContainsFunc(m.checked, func(c checkedObject) bool { return c.kind != textObjectFile }), true
	case "is_root":
		return selected != nil && selected.IsRoot(), true
	case "has_parent":
		selectedRevisions := m.SelectedRevisions().Revisions
		if len(selectedRevisions) == 0 {
			return false, true
		}
		for _, revision := range selectedRevisions {
			if revision.IsRoot() {
				return false, true
			}
		}
		return true, true
	case "is_empty":
		return selected != nil && selected.IsEmpty, true
	case "is_immutable":
		return selected != nil && selected.IsImmutable, true
	case "is_working_copy":
		return selected != nil && selected.IsWorkingCopy, true
	case "working_copy_has_changes":
		for _, row := range m.rows {
			if row.Commit != nil && row.Commit.IsWorkingCopy {
				return !row.Commit.IsEmpty, true
			}
		}
		return false, true
	case "has_bookmarks":
		return selected != nil && selected.HasBookmarks, true
	case "has_local_bookmarks":
		return selected != nil && selected.HasLocalBookmarks, true
	case "has_workspace":
		return selected != nil && (selected.HasWorkspace || selected.IsWorkingCopy), true
	case "can_track_bookmark":
		return m.canChangeTracking(textObjectBookmark, true), true
	case "can_untrack_bookmark":
		return m.canChangeTracking(textObjectBookmark, false), true
	case "can_track_tag":
		return m.canChangeTracking(textObjectTag, true), true
	case "can_untrack_tag":
		return m.canChangeTracking(textObjectTag, false), true
	}

	module, property, ok := strings.Cut(name, ".")
	if !ok {
		return nil, false
	}
	query := func(model any) (any, bool) {
		owner, ok := model.(interface{ StateScope() string })
		if !ok || owner.StateScope() != "revisions."+module {
			return nil, false
		}
		provider, ok := model.(common.StateProvider)
		if !ok {
			return nil, false
		}
		return provider.QueryState(property)
	}
	for _, v := range slices.Backward(m.layers) {
		if value, found := query(v); found {
			return value, true
		}
	}
	return query(m.baseOperation())
}

func (m *Model) pushLayer(layer common.ImmediateModel) tea.Cmd {
	m.layers = append(m.layers, layer)
	return layer.Init()
}

func (m *Model) popLayer() tea.Cmd {
	if len(m.layers) > 0 {
		m.layers = m.layers[:len(m.layers)-1]
	}
	return nil
}

func (m *Model) resetOperations() {
	m.setBase(operations.NewDefault())
	m.layers = nil
}

// setBase is the only place that replaces baseOp; file checks live only as long as details.
func (m *Model) setBase(op operations.Operation) {
	if _, ok := op.(*details.Operation); !ok {
		m.checked = slices.DeleteFunc(m.checked, func(c checkedObject) bool { return c.kind == textObjectFile })
		// The change id stays focused only while its details are shown.
		if m.focusedObjectKind == textObjectChangeId {
			m.focusedObjectKind, m.focusedObjectIndex = textObjectNode, 0
		}
	}
	m.baseOp = op
}

func (m *Model) setBaseOperation(op operations.Operation) tea.Cmd {
	m.setBase(op)
	m.layers = nil

	return op.Init()
}

func (m *Model) baseOperation() operations.Operation {
	if m.baseOp == nil {
		m.baseOp = operations.NewDefault()
	}
	return m.baseOp
}

func (m *Model) topLayer() common.ImmediateModel {
	if len(m.layers) == 0 {
		return nil
	}
	return m.layers[len(m.layers)-1]
}

func (m *Model) IsEditing() bool {
	if layer := m.topLayer(); layer != nil {
		if editable, ok := layer.(common.Editable); ok {
			return editable.IsEditing()
		}
	}
	if editable, ok := m.baseOperation().(common.Editable); ok {
		return editable.IsEditing()
	}
	return false
}

func (m *Model) IsOverlay() bool {
	if layer := m.topLayer(); layer != nil {
		if overlay, ok := layer.(common.Overlay); ok {
			return overlay.IsOverlay()
		}
	}
	if overlay, ok := m.baseOperation().(common.Overlay); ok {
		return overlay.IsOverlay()
	}
	return false
}

func (m *Model) SetFocused(focused bool) {
	m.focused = focused
}

// InNormalMode includes details while the change id rather than a file is focused.
func (m *Model) InNormalMode() bool {
	if len(m.layers) > 0 {
		return false
	}
	switch op := m.baseOperation().(type) {
	case *operations.Default:
		return true
	case *details.Operation:
		return !op.FileFocused() && !op.IsEditing()
	}
	return false
}

func (m *Model) Scopes() []common.Scope {
	var ret []common.Scope
	for _, v := range slices.Backward(m.layers) {
		if lp, ok := v.(common.ScopeProvider); ok {
			ret = append(ret, lp.Scopes()...)
		}
	}
	if lp, ok := m.baseOperation().(common.ScopeProvider); ok {
		ret = append(ret, lp.Scopes()...)
	}

	leak := common.LeakAll
	if m.IsEditing() {
		leak = common.LeakNone
	}

	if m.quickSearch != "" {
		ret = append(ret, common.Scope{
			Name:    actions.ScopeQuickSearch,
			Leak:    leak,
			Handler: m,
		})
	}

	if m.InNormalMode() {
		if obj := m.focusedTextObject(); obj != nil && obj.Kind != textObjectNode {
			ret = append(ret, common.Scope{
				Name:    bindings.ScopeName(actions.ScopeRevisions + "." + obj.Kind),
				Leak:    leak,
				Handler: m,
			}, common.Scope{
				Name:    scopeObject,
				Leak:    leak,
				Handler: m,
			})
		}
	}

	if m.InNormalMode() {
		ret = append(ret, common.Scope{
			Name:    actions.ScopeRevisions,
			Leak:    leak,
			Handler: m,
		})
	}
	ret = append(ret, common.Scope{
		Name:    scopeNav,
		Leak:    leak,
		Handler: m,
	})
	return ret
}

func (m *Model) SelectedRevision() *jj.Commit {
	if m.cursor >= len(m.rows) || m.cursor < 0 {
		return nil
	}
	return m.rows[m.cursor].Commit
}

func (m *Model) SelectedRevisions() jj.SelectedRevisions {
	selected := m.checkedTargetCommits()
	if len(selected) == 0 {
		return jj.NewSelectedRevisions(m.SelectedRevision())
	}
	return jj.NewSelectedRevisions(selected...)
}

func (m *Model) Selection() common.SelectionSnapshot {
	var snapshot common.SelectionSnapshot

	if provider, ok := m.activeModel().(common.SelectionProvider); ok {
		child := provider.Selection()
		snapshot.Highlighted = child.Highlighted
		snapshot.Checked = append(snapshot.Checked, child.Checked...)
	}

	if snapshot.Highlighted == nil {
		if rev := m.SelectedRevision(); rev != nil {
			selected := appContext.SelectedRevision{
				ChangeId: rev.GetChangeId(),
				CommitId: rev.CommitId,
			}
			if m.InNormalMode() {
				if obj := m.focusedTextObject(); obj != nil {
					selected.ObjectKind, selected.ObjectValue = previewObject(obj)
					selected.ObjectText, selected.ObjectRemote, selected.ObjectConflicted = obj.Value, obj.Remote, obj.Conflicted
					if obj.Kind == textObjectBookmark || obj.Kind == textObjectTag {
						selected.ObjectRemotes = m.refRemotes(obj.Kind, obj.Value)
					}
				}
			}
			snapshot.Highlighted = selected
		}
	}

	snapshot.Checked = append(snapshot.Checked, m.checkedRevisionItems()...)
	snapshot.CheckedObjects = m.checkedObjectItems()
	return snapshot
}

// previewObject returns the kind and the jj argument that identify obj for the preview.
func previewObject(obj *textObject) (string, string) {
	if obj.Kind == textObjectNode {
		return "revision", obj.Value
	}
	if obj.Kind != textObjectBookmark {
		return obj.Kind, obj.Value
	}
	if obj.Conflicted {
		return "conflicted_bookmark", jj.ExactStringPattern(obj.Value)
	}
	value := revsetSymbol(obj.Value)
	if obj.Remote != "" {
		value += "@" + revsetSymbol(obj.Remote)
	}
	return obj.Kind, value
}

func revsetSymbol(name string) string {
	for i, r := range name {
		safe := r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !safe && (i == 0 || !strings.ContainsRune("-./+", r)) {
			return strconv.Quote(name)
		}
	}
	if name == "" {
		return `""`
	}
	return name
}

// checkedTargetCommits resolves the checked objects to their revisions in the
// order they were checked; `jj new` uses it as the parent order.
func (m *Model) checkedTargetCommits() []*jj.Commit {
	if len(m.checked) == 0 {
		return nil
	}
	loaded := make(map[string]*jj.Commit, len(m.rows))
	for _, row := range m.rows {
		if row.Commit != nil {
			loaded[row.Commit.CommitId] = row.Commit
		}
	}
	refs := m.checkedRefRows()
	var commits []*jj.Commit
	add := func(commit *jj.Commit) {
		if commit != nil && !slices.ContainsFunc(commits, func(c *jj.Commit) bool { return c.CommitId == commit.CommitId }) {
			commits = append(commits, commit)
		}
	}
	for _, object := range m.checked {
		if object.kind == textObjectFile {
			continue
		}
		if object.kind != textObjectBookmark && object.kind != textObjectTag {
			add(loaded[object.commitId])
			continue
		}
		for _, ref := range refs[object] {
			add(ref.commit)
		}
	}
	return commits
}

func (m *Model) checkedRevisionItems() []common.SelectedItem {
	commits := m.checkedTargetCommits()
	items := make([]common.SelectedItem, 0, len(commits))
	for _, commit := range commits {
		items = append(items, appContext.SelectedRevision{ChangeId: commit.GetChangeId(), CommitId: commit.CommitId})
	}
	return items
}

// checkedObjectItems describes the checked objects in the order they were
// checked. A bookmark or tag is listed once per loaded row it sits on.
func (m *Model) checkedObjectItems() []common.SelectedRevision {
	var items []common.SelectedRevision
	for _, object := range m.checked {
		item := common.SelectedRevision{ChangeId: object.changeId, CommitId: object.commitId, ObjectKind: object.kind, ObjectText: object.name, ObjectRemote: object.remote}
		isRef := object.kind == textObjectBookmark || object.kind == textObjectTag
		if isRef {
			item.ObjectRemotes = m.refRemotes(object.kind, object.name)
		}
		found := false
		for _, row := range m.rows {
			commit := row.Commit
			switch {
			case commit == nil:
				continue
			case object.kind == textObjectFile:
				if commit.GetChangeId() != object.changeId {
					continue
				}
			case isRef:
				if object.kind == textObjectBookmark && !commit.HasBookmarks || !slices.ContainsFunc(textObjectsForRow(row), func(o textObject) bool {
					return o.Kind == object.kind && o.Value == object.name && o.Remote == object.remote
				}) {
					continue
				}
			case commit.CommitId != object.commitId:
				continue
			case object.kind == textObjectNode:
				item.ObjectText = commit.GetChangeId()
			default:
				objects := textObjectsForRow(row)
				if i := slices.IndexFunc(objects, func(o textObject) bool { return o.Kind == object.kind }); i >= 0 {
					item.ObjectText = objects[i].Value
				}
			}
			item.ChangeId, item.CommitId = commit.GetChangeId(), commit.CommitId
			items = append(items, item)
			found = true
			if !isRef {
				break
			}
		}
		if !found {
			items = append(items, item)
		}
	}
	return items
}

func (m *Model) toggleChecked(object checkedObject) {
	if i := slices.Index(m.checked, object); i >= 0 {
		m.checked = slices.Delete(m.checked, i, i+1)
		return
	}
	m.checked = append(m.checked, object)
}

func (m *Model) fileChecks() details.FileChecks {
	return details.FileChecks{
		IsChecked: func(changeId string, file jj.FileName) bool {
			return slices.Contains(m.checked, checkedFile(changeId, file.Path()))
		},
		Toggle: func(changeId string, file jj.FileName) {
			m.toggleChecked(checkedFile(changeId, file.Path()))
		},
	}
}

// CheckedCount is the number of checked objects, including files checked in
// the active operation. File entries in m.checked are counted through the
// operation's selection, which only lists files that still exist.
func (m *Model) CheckedCount() int {
	count := 0
	for _, object := range m.checked {
		if object.kind != textObjectFile {
			count++
		}
	}
	if provider, ok := m.activeModel().(common.SelectionProvider); ok {
		count += len(provider.Selection().Checked)
	}
	return count
}

func (m *Model) Init() tea.Cmd {
	return common.RefreshAndSelect("@")
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(revisionsMsg); ok {
		msg = k.msg
	}

	switch msg := msg.(type) {
	case intents.Intent:
		cmd, _ := m.HandleIntent(msg)
		return cmd
	case common.SelectionChangedMsg:
		return m.updateOperations(msg)
	case ItemClickedMsg:
		// Don't allow changing selection if the operation is editing (e.g. describe)
		if m.IsEditing() {
			return nil
		}
		// Don't allow changing selection if the operation is an overlay (e.g. details)
		if m.IsOverlay() {
			return nil
		}
		switch {
		case msg.Alt:
			for i := min(m.cursor, msg.Index); i <= max(m.cursor, msg.Index); i++ {
				if i >= 0 && i < len(m.rows) {
					if commit := m.rows[i].Commit; commit != nil {
						m.toggleChecked(checkedRevision(commit))
					}
				}
			}
			m.SetCursor(msg.Index)
		case msg.Ctrl:
			m.SetCursor(msg.Index)
			if commit := m.rows[msg.Index].Commit; commit != nil {
				m.toggleChecked(checkedRevision(commit))
			}
		default:
			m.selectClickedRevision(msg.Index)
		}
		return nil
	case ObjectClickedMsg:
		if m.IsEditing() || (m.IsOverlay() && !m.detailsOpen()) || msg.Index < 0 || msg.Index >= len(m.rows) {
			return nil
		}
		// Only a click on the selected revision reaches its objects.
		if msg.Index != m.cursor {
			// Details show the revision they were opened for.
			if m.detailsOpen() {
				m.setBase(operations.NewDefault())
			}
			m.selectClickedRevision(msg.Index)
			return nil
		}
		m.focusedObjectKind, m.focusedObjectIndex = msg.Kind, msg.ObjectIndex
		return m.syncDetails()
	case ViewportScrollMsg:
		if msg.Horizontal {
			return nil
		}
		return m.Scroll(msg.Delta)

	case common.CloseViewMsg:
		if len(m.layers) > 0 {
			return m.popLayer()
		}
		m.resetOperations()
		return nil
	case common.StartAceJumpMsg:
		cmd, _ := m.HandleIntent(intents.StartAceJump{})
		return cmd
	case common.OpenTargetPickerMsg:
		return m.pushLayer(target_picker.NewModel(m.context, msg.Payload, msg.Sources...))
	case target_picker.TargetSelectedMsg:
		m.popLayer()
		return m.baseOperation().Update(msg)
	case target_picker.TargetPickerCancelMsg:
		return m.popLayer()
	case common.QuickSearchMsg:
		m.quickSearch = strings.ToLower(string(msg))
		cmd := m.quickSearchFrom(0, false)
		m.resetOperations()
		return cmd
	case common.CommandCompletedMsg:
		m.output = msg.Output
		m.err = msg.Err
		return nil
	case common.AutoRefreshMsg:
		return func() tea.Msg {
			id, _ := m.context.RunCommandImmediate(jj.OpLogId(true))
			return opLogIdMsg{id: string(id)}
		}
	case opLogIdMsg:
		log.Println("Previous operation ID:", m.previousOpLogId, "Current operation ID:", msg.id)
		if msg.id != m.previousOpLogId {
			m.previousOpLogId = msg.id
			return common.RefreshAndKeepSelections
		}
		return nil
	case squashParentMsg:
		return m.moveSquashToParent(msg)
	case common.UpdateRevisionsFailedMsg:
		m.isLoading = false
		return nil
	case refTrackingStateMsg:
		if msg.tag == m.tag.Load() {
			m.trackingState = msg.state
		}
		return nil
	case common.RefreshMsg:
		return tea.Batch(m.refresh(intents.Refresh{
			KeepSelections:   msg.KeepSelections,
			SelectedRevision: msg.SelectedRevision,
		}), m.activeModel().Update(msg))
	case streamingReadyMsg:
		if msg.tag != m.tag.Load() {
			if msg.streamer != nil {
				msg.streamer.Close()
			}
			return nil
		}

		if m.streamer != nil {
			m.streamer.Close()
			m.streamer = nil
		}

		if msg.err != nil && msg.streamer == nil {
			m.hasMore = false
			m.isLoading = false
			m.requestInFlight = false
			return func() tea.Msg {
				return common.UpdateRevisionsFailedMsg{
					Err:    msg.err,
					Output: msg.output,
				}
			}
		}

		m.streamer = msg.streamer
		m.offScreenRows = nil
		m.pendingSeek = nil
		m.hasMore = true
		m.requestInFlight = false

		// If the revision to select is not set, use the currently selected item
		if m.pendingReload.tag == msg.tag && m.pendingReload.selectedRevision == "" {
			switch selected := m.context.Selection().Highlighted.(type) {
			case appContext.SelectedRevision:
				m.pendingReload.selectedRevision = selected.ChangeId
			case appContext.SelectedFile:
				m.pendingReload.selectedRevision = selected.CommitId
			case appContext.SelectedCommit:
				m.pendingReload.selectedRevision = selected.CommitId
			}
		}
		log.Println("Starting streaming revisions with tag:", msg.tag)

		cmds := []tea.Cmd{m.requestMoreRows(msg.tag)}
		if msg.err != nil {
			output := msg.output
			if output == "" {
				output = msg.err.Error()
			}
			cmds = append(cmds, intents.Invoke(intents.AddMessage{Text: output, Err: msg.err}))
		}
		return tea.Batch(cmds...)
	case appendRowsBatchMsg:
		m.requestInFlight = false

		if msg.tag != m.tag.Load() {
			return nil
		}
		m.offScreenRows = append(m.offScreenRows, msg.rows...)
		m.hasMore = msg.hasMore
		m.isLoading = m.hasMore && len(m.offScreenRows) > 0

		if m.hasMore {
			// keep requesting rows until we reach the initial load count or the current cursor position
			lastRowIndex := m.displayContextRenderer.LastRowIndex()
			if len(m.offScreenRows) < m.cursor+1 || len(m.offScreenRows) < lastRowIndex+1 {
				return m.requestMoreRows(msg.tag)
			}
		} else if m.streamer != nil {
			m.streamer.Close()
		}

		reloadState := revisionReloadState{}
		isReload := m.pendingReload.tag == msg.tag
		if isReload {
			reloadState = m.pendingReload
			m.pendingReload = revisionReloadState{}
		}
		currentSelectedRevision := m.SelectedRevision()
		m.rows = m.offScreenRows
		targetCursor := -1
		bookmark := reloadState.focusedBookmark
		if commitId, ok := m.followBookmark(m.rows, bookmark); ok {
			targetCursor = m.selectRevisionExact(commitId)
			bookmark = nil
		}
		if targetCursor == -1 && reloadState.selectedRevision != "" {
			if idx := m.selectRevisionExact(reloadState.selectedRevision); idx != -1 {
				targetCursor = idx
			} else if m.hasMore {
				m.pendingSeek = m.seekRevisions([]string{reloadState.selectedRevision})
			}
		}
		if bookmark != nil && m.hasMore {
			m.pendingSeek = m.seekBookmark(bookmark, m.pendingSeek)
		}

		if targetCursor == -1 && currentSelectedRevision != nil {
			if idx := m.selectRevisionExact(currentSelectedRevision.GetChangeId()); idx != -1 {
				targetCursor = idx
			}
		}

		if targetCursor == -1 && len(m.rows) > 0 {
			if m.cursor < 0 || m.cursor >= len(m.rows) {
				targetCursor = 0
			}
		}

		if targetCursor != -1 {
			switch {
			case reloadState.keepSelections:
				m.cursor = targetCursor
			case !isReload && targetCursor == m.cursor:
				// A later batch only appends rows; recentering would undo the user's scrolling.
			default:
				m.SetCursor(targetCursor)
			}
		}

		m.highlightChanges()
		var cmds []tea.Cmd
		if len(m.offScreenRows) > 0 {
			cmds = append(cmds, func() tea.Msg {
				return common.UpdateRevisionsSuccessMsg{}
			})
		}
		if cmd := m.operationSelectionChanged(currentSelectedRevision); cmd != nil {
			cmds = append(cmds, cmd)
		}
		if m.pendingSeek != nil {
			cmds = append(cmds, m.seekRow(m.pendingSeek))
		}
		return tea.Batch(cmds...)
	}

	// Non-input messages are broadcast to the current operation
	if !common.IsInputMessage(msg) {
		return m.activeModel().Update(msg)
	}

	if len(m.rows) == 0 {
		return nil
	}

	if m.IsEditing() {
		return m.activeModel().Update(msg)
	}

	if m.IsOverlay() {
		return m.activeModel().Update(msg)
	}

	return nil
}

func (m *Model) updateOperations(msg tea.Msg) tea.Cmd {
	cmds := []tea.Cmd{m.baseOperation().Update(msg)}
	for _, layer := range m.layers {
		cmds = append(cmds, layer.Update(msg))
	}
	return tea.Batch(cmds...)
}

func (m *Model) operationSelectionChanged(previous *jj.Commit) tea.Cmd {
	current := m.SelectedRevision()
	if current == nil {
		return nil
	}
	if previous.Equal(current) {
		return nil
	}
	return m.updateOperations(common.SelectionChangedMsg{
		Item: common.SelectedRevision{
			ChangeId: current.GetChangeId(),
			CommitId: current.CommitId,
		},
	})
}

func (m *Model) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	if _, ok := intent.(intents.Cancel); ok {
		// Clear checked items and reset to default operation
		if len(m.checked) > 0 || !m.InNormalMode() {
			m.checked = nil
			m.resetOperations()
			return nil, true
		}
		return nil, false // nothing to cancel, leak to ui
	}

	// QuickSearch: swallow when an operation is active to preserve current behavior
	if _, ok := intent.(intents.QuickSearch); ok {
		if !m.InNormalMode() {
			return nil, true
		}
		return nil, false
	}

	// StartAceJump is a revisions-level concern (pushes onto the operation stack).
	// Handle before the operation to avoid delegation loops.
	if _, ok := intent.(intents.StartAceJump); ok {
		op := ace_jump.NewOperation(m.SetCursor, func(index int) parser.Row {
			return m.rows[index]
		}, m.displayContextRenderer.FirstRowIndex(), m.displayContextRenderer.LastRowIndex())
		return m.pushLayer(op), true
	}

	switch intent := intent.(type) {
	case intents.OpenDetails:
		return m.openDetails(intent), true
	case intents.OpenSquash:
		return m.startSquash(intent), true
	case intents.OpenInlineDescribe:
		return m.startInlineDescribe(intent), true
	case intents.OpenAbsorb:
		return m.startAbsorb(intent), true
	case intents.OpenAbandon:
		return m.startAbandon(intent), true
	case intents.StartNew:
		return m.startNew(intent), true
	case intents.CommitWorkingCopy:
		return m.commitWorkingCopy(), true
	case intents.StartEdit:
		return m.startEdit(intent), true
	case intents.DiffEdit:
		return m.startDiffEdit(intent), true
	case intents.OpenRevert:
		return m.startRevert(intent), true
	case intents.OpenDuplicate:
		return m.startDuplicate(intent), true
	case intents.OpenSetParents:
		return m.startSetParents(intent), true
	case intents.OpenSetBookmark:
		return m.startBookmarkSet(intent), true
	case intents.OpenSetTag:
		return m.startTagSet(intent), true
	case intents.OpenAddWorkspace:
		return m.startWorkspaceAdd(intent), true
	case intents.RevisionsToggleSelect:
		commit := m.SelectedRevision()
		if commit == nil {
			return nil, true
		}
		obj := m.focusedTextObject()
		object, ok := checkedRevision(commit), false
		if obj != nil {
			object, ok = checkedObjectFor(*obj, commit)
			if !ok {
				object = checkedRevision(commit)
			}
		}
		m.toggleChecked(object)
		if !intent.Advance {
			return nil, true
		}
		// Move now, so that a key pressed right after acts on the next item.
		if obj == nil || obj.Kind == textObjectNode {
			return m.HandleIntent(intents.Navigate{Delta: 1})
		}
		return m.HandleIntent(intents.RevisionsObjectJump{Delta: 1})
	case intents.Navigate:
		return m.navigate(intent), true
	case intents.RevisionsObjectFocus:
		m.moveObjectFocus(intent.Delta)
		return m.syncDetails(), true
	case intents.RevisionsObjectJump:
		obj := m.focusedTextObject()
		if obj == nil {
			return nil, true
		}
		return m.jumpToObjectKind(obj.Kind, intent.Delta), true
	case intents.RevisionsObjectAddToRevset:
		obj, commit := m.focusedTextObject(), m.SelectedRevision()
		if obj == nil || commit == nil {
			return nil, true
		}
		if obj.Kind == textObjectElided {
			return m.showElidedBelow(commit), true
		}
		condition, reason := revsetCondition(obj, commit)
		if reason != "" {
			return intents.Invoke(intents.AddMessage{Text: reason}), true
		}
		return common.UpdateRevSet(m.context.NarrowedRevset(condition)), true
	case intents.DetailsNavigate, intents.DetailsOpenFilter:
		// The change id's keys work the file list, which details owns.
		if op, ok := m.baseOperation().(*details.Operation); ok {
			return op.HandleIntent(intent)
		}
		return nil, true
	case intents.RevisionsObjectRevision:
		m.focusedObjectKind, m.focusedObjectIndex = textObjectNode, 0
		return m.syncDetails(), true
	case intents.FocusedWorkspaceRename:
		return m.renameFocusedWorkspace(), true
	case intents.FocusedWorkspaceRemove:
		return m.removeFocusedWorkspace(), true
	case intents.RevisionsObjectFocusKind:
		m.focusedObjectKind, m.focusedObjectIndex = intent.Kind, 0
		return m.syncDetails(), true
	case intents.RevisionsObjectCycleKind:
		return m.cycleObjectKind(intent.Kind), true
	case intents.FocusedBookmarkAdvance:
		return m.advanceBookmarks(), true
	case intents.FocusedBookmarkDelete:
		return m.deleteBookmarks(), true
	case intents.FocusedBookmarkForget:
		return m.forgetBookmarks(), true
	case intents.FocusedBookmarkPush:
		return m.pushRefs(textObjectBookmark, intent.Options), true
	case intents.FocusedBookmarkFetch:
		return m.fetchBookmarks(), true
	case intents.FocusedTagDelete:
		return m.deleteTag(), true
	case intents.FocusedTagPush:
		return m.pushRefs(textObjectTag, intent.Options), true
	case intents.FocusedChangeIdPush:
		return m.pushChanges(intent.Options), true
	case intents.FocusedChangeIdForceRewrite:
		return m.selectedCommitThenRefresh(func(commitId string) jj.CommandArgs {
			return jj.CommandArgs{"metaedit", "--force-rewrite", "-r", commitId}
		}), true
	case intents.FocusedAuthorReset:
		return m.resetAuthors(), true
	case intents.FocusedTimestampReset:
		return m.resetTimestamps(), true
	case intents.FocusedDescriptionEdit:
		return m.editDescriptions(), true
	case intents.FocusedDivergentAbandon:
		return m.selectedCommitThenRefresh(func(commitId string) jj.CommandArgs {
			return jj.CommandArgs{"abandon", commitId}
		}), true
	case intents.FocusedDivergentUpdateChangeId:
		return m.selectedCommitThenRefresh(func(commitId string) jj.CommandArgs {
			return jj.CommandArgs{"metaedit", "--update-change-id", "-r", commitId}
		}), true
	case intents.FocusedDivergentShowAll:
		return m.showDivergentCopies(), true
	case intents.FocusedElidedShowAll:
		return m.showElided(), true
	case intents.RevisionsShowBookmarks:
		return m.showBookmarks(intent.FocusRemotes), true
	case intents.RevisionsShowWorkspaces:
		return m.showWorkspaces(), true
	case intents.FocusedWorkspaceSwitch:
		return m.switchWorkspace(), true
	case intents.FocusedWorkspaceForget:
		return m.forgetWorkspace(), true
	case intents.FocusedWorkspaceUpdateStale:
		return m.updateStaleWorkspace(), true
	case intents.FocusedBookmarkRename:
		return m.renameFocusedBookmark(), true
	case intents.FocusedBookmarkMove:
		return m.moveBookmarks(), true
	case intents.FocusedBookmarkTrack:
		obj := m.focusedTextObject()
		if obj == nil || obj.Kind != textObjectBookmark && obj.Kind != textObjectTag {
			return nil, true
		}
		return m.trackRefs(obj.Kind, intent.Track), true
	case intents.GoToTop:
		return m.goToTop(), true
	case intents.GoToBottom:
		return m.goToBottom(), true
	case intents.Describe:
		return m.startDescribe(intent), true
	case intents.OpenEvolog:
		return m.startEvolog(intent), true
	case intents.ShowDiff:
		return m.showDiff(intent), true
	case intents.OpenComments:
		return m.openComments(intent), true
	case intents.StartSplit:
		return m.startSplit(intent), true
	case intents.OpenRebase:
		return m.startRebase(intent), true
	case intents.OpenDiffRange:
		return m.setBaseOperation(diff_range.New(m.context, m.SelectedRevision(), m.SelectedRevision())), true
	case intents.OpenNewBetween:
		return m.setBaseOperation(new_between.New(m.context, m.SelectedRevisions(), m.SelectedRevision())), true
	case intents.Refresh:
		return tea.Batch(m.refresh(intent), m.activeModel().Update(common.RefreshMsg{
			KeepSelections:   intent.KeepSelections,
			SelectedRevision: intent.SelectedRevision,
		})), true
	case intents.QuickSearchCycle:
		offset := 1
		if intent.Reverse {
			offset = -1
		}
		return m.quickSearchFrom(m.cursor+offset, intent.Reverse), true
	case intents.RevisionsQuickSearchClear:
		m.quickSearch = ""
		return nil, true
	}
	return nil, false
}

func (m *Model) startBookmarkSet(intent intents.OpenSetBookmark) tea.Cmd {
	revision := intent.Revision
	if revision == "" {
		rev := m.SelectedRevision()
		if rev == nil {
			return nil
		}
		revision = rev.GetChangeId()
	}
	logOrder := make([]*jj.Commit, 0, len(m.rows))
	for _, row := range m.rows {
		logOrder = append(logOrder, row.Commit)
	}
	return m.setBaseOperation(bookmark.NewSetBookmarkOperation(m.context, revision, intent.Value, logOrder))
}

func (m *Model) startTagSet(intent intents.OpenSetTag) tea.Cmd {
	revision := intent.Revision
	if revision == "" {
		rev := m.SelectedRevision()
		if rev == nil {
			return nil
		}
		revision = rev.GetChangeId()
	}
	return m.setBaseOperation(tag.NewSetTagOperation(m.context, revision, intent.Value))
}

func (m *Model) startWorkspaceAdd(intent intents.OpenAddWorkspace) tea.Cmd {
	revision := intent.Revision
	if revision == "" {
		rev := m.SelectedRevision()
		if rev == nil {
			return nil
		}
		revision = rev.GetChangeId()
	}
	value := intent.Value
	if value == "" {
		value = config.Current.Revisions.Workspace.PathPrefix
	}
	return m.setBaseOperation(workspace.NewAddWorkspaceOperation(m.context, revision, value))
}

func (m *Model) refresh(intent intents.Refresh) tea.Cmd {
	if !intent.KeepSelections {
		detailsOpen := m.detailsOpen()
		m.checked = slices.DeleteFunc(m.checked, func(c checkedObject) bool { return c.kind != textObjectFile || !detailsOpen })
	}
	m.isLoading = true
	m.pendingSeek = nil
	currentTag := m.tag.Add(1)
	selected := intent.SelectedRevision
	if selected == "" {
		// A plain refresh must not drop the selection of one it supersedes.
		selected = m.pendingReload.selectedRevision
	}
	m.pendingReload = revisionReloadState{
		tag:              currentTag,
		selectedRevision: selected,
		keepSelections:   intent.KeepSelections,
	}
	if obj := m.focusedTextObject(); intent.SelectedRevision == "" && obj != nil && obj.Kind == textObjectBookmark {
		m.pendingReload.focusedBookmark = obj
	}
	return tea.Batch(m.loadStreaming(m.context.CurrentRevset, currentTag), m.loadTrackingState(currentTag))
}

func (m *Model) openDetails(_ intents.OpenDetails) tea.Cmd {
	if m.SelectedRevision() == nil {
		return nil
	}
	m.focusedObjectKind, m.focusedObjectIndex = textObjectChangeId, 0
	return m.syncDetails()
}

func (m *Model) startSquash(intent intents.OpenSquash) tea.Cmd {
	selected := intent.Selected
	if len(selected.Revisions) == 0 {
		selected = m.SelectedRevisions()
	}
	if len(selected.Revisions) == 0 {
		return nil
	}

	op := squash.NewOperation(m.context, selected, m.SelectedRevision(), squash.WithFiles(intent.Files))
	anchor, tag, ctx := m.SelectedRevision(), m.tag.Load(), m.context
	lookup := func() tea.Msg {
		parent, _ := ctx.RunCommandImmediate(jj.GetParent(selected))
		return squashParentMsg{tag: tag, op: op, anchor: anchor, parent: string(parent)}
	}
	return tea.Batch(m.setBaseOperation(op), lookup)
}

// moveSquashToParent moves the cursor, and so the squash target, once the parent is known.
func (m *Model) moveSquashToParent(msg squashParentMsg) tea.Cmd {
	if msg.tag != m.tag.Load() || m.baseOp != operations.Operation(msg.op) || !m.SelectedRevision().Equal(msg.anchor) {
		return nil
	}
	previous := m.SelectedRevision()
	if parentIdx := m.selectRevisionExact(msg.parent); parentIdx != -1 {
		m.SetCursor(parentIdx)
	} else if m.cursor < len(m.rows)-1 {
		m.SetCursor(m.cursor + 1)
	}
	return m.operationSelectionChanged(previous)
}

func (m *Model) startRebase(intent intents.OpenRebase) tea.Cmd {
	selected := intent.Selected
	if len(selected.Revisions) == 0 {
		selected = m.SelectedRevisions()
	}
	if len(selected.Revisions) == 0 {
		return nil
	}

	source := rebase.SourceRevision
	switch intent.Source {
	case intents.RebaseSourceBranch:
		source = rebase.SourceBranch
	case intents.RebaseSourceDescendants:
		source = rebase.SourceDescendants
	}
	return m.setBaseOperation(rebase.NewOperation(m.context, selected, m.SelectedRevision(), source, intent.Target))
}

func (m *Model) startRevert(intent intents.OpenRevert) tea.Cmd {
	selected := intent.Selected
	if len(selected.Revisions) == 0 {
		selected = m.SelectedRevisions()
	}
	if len(selected.Revisions) == 0 {
		return nil
	}

	return m.setBaseOperation(revert.NewOperation(m.context, selected, m.SelectedRevision(), intent.Target))
}

func (m *Model) startDuplicate(intent intents.OpenDuplicate) tea.Cmd {
	selected := intent.Selected
	if len(selected.Revisions) == 0 {
		selected = m.SelectedRevisions()
	}
	if len(selected.Revisions) == 0 {
		return nil
	}

	return m.setBaseOperation(duplicate.NewOperation(m.context, selected, m.SelectedRevision(), intents.ModeTargetDestination))
}

func (m *Model) startSetParents(intent intents.OpenSetParents) tea.Cmd {
	commit := intent.Selected
	if commit == nil {
		commit = m.SelectedRevision()
	}
	if commit == nil {
		return nil
	}

	return m.setBaseOperation(set_parents.NewModel(m.context, commit, m.SelectedRevision()))
}

func (m *Model) startNew(intent intents.StartNew) tea.Cmd {
	selected := intent.Selected
	if len(selected.Revisions) == 0 {
		selected = m.SelectedRevisions()
	}
	return m.context.RunCommand(jj.New(selected), common.RefreshAndSelect("@"))
}

func (m *Model) commitWorkingCopy() tea.Cmd {
	return m.context.RunInteractiveCommand(jj.CommitWorkingCopy(), common.Refresh)
}

func (m *Model) startEdit(intent intents.StartEdit) tea.Cmd {
	commit := intent.Selected
	if commit == nil {
		commit = m.SelectedRevision()
	}
	if commit == nil {
		return nil
	}
	return m.context.RunCommand(jj.Edit(commit.GetChangeId(), intent.IgnoreImmutable), common.Refresh)
}

func (m *Model) startDiffEdit(intent intents.DiffEdit) tea.Cmd {
	commit := intent.Selected
	if commit == nil {
		commit = m.SelectedRevision()
	}
	if commit == nil {
		return nil
	}
	return m.context.RunInteractiveCommand(jj.DiffEdit(commit.GetChangeId()), common.Refresh)
}

func (m *Model) startAbsorb(intent intents.OpenAbsorb) tea.Cmd {
	commit := intent.Selected
	if commit == nil {
		commit = m.SelectedRevision()
	}
	if commit == nil {
		return nil
	}
	return m.setBaseOperation(absorb.NewOperation(m.context, commit, m.SelectedRevision()))
}

func (m *Model) startAbandon(intent intents.OpenAbandon) tea.Cmd {
	selected := intent.Selected
	if len(selected.Revisions) == 0 {
		selected = m.SelectedRevisions()
	}
	if len(selected.Revisions) == 0 {
		return nil
	}
	return m.setBaseOperation(abandon.NewOperation(m.context, selected, m.SelectedRevision()))
}

func (m *Model) goToTop() tea.Cmd {
	if len(m.rows) == 0 {
		return nil
	}
	m.SetCursor(0)
	m.ensureCursorView = true
	return nil
}

func (m *Model) goToBottom() tea.Cmd {
	if len(m.rows) == 0 {
		return nil
	}
	return m.seekRow(func(more bool) (tea.Cmd, bool) {
		m.SetCursor(len(m.rows) - 1)
		return nil, !more
	})
}

func (m *Model) navigate(intent intents.Navigate) tea.Cmd {
	m.pendingSeek = nil
	if len(m.rows) == 0 {
		return nil
	}

	ensureView := true
	if intent.EnsureView != nil {
		ensureView = *intent.EnsureView
	}
	allowStream := true
	if intent.AllowStream != nil {
		allowStream = *intent.AllowStream
	}

	if intent.ChangeID != "" {
		m.ensureCursorView = ensureView
		idx := m.selectRevisionExact(intent.ChangeID)
		if idx != -1 {
			m.SetCursor(idx)
			return nil
		}

		revisions := []string{intent.ChangeID}

		if output, err := m.context.RunCommandImmediate(jj.ResolveRevisionID(intent.ChangeID)); err == nil {
			for _, candidate := range strings.SplitN(string(output), ";", 2) {
				revisions = append(revisions, strings.TrimSpace(candidate))
			}
		}

		return m.selectOrSeek(revisions, allowStream)
	}

	switch intent.Target {
	case intents.TargetParent:
		immediate, _ := m.context.RunCommandImmediate(jj.GetParent(m.SelectedRevisions()))
		m.ensureCursorView = ensureView
		return m.selectOrSeek([]string{string(immediate)}, allowStream)
	case intents.TargetWorkingCopy:
		m.ensureCursorView = ensureView
		return m.selectOrSeek([]string{"@"}, allowStream)
	case intents.TargetChild:
		immediate, _ := m.context.RunCommandImmediate(jj.GetFirstChild(m.SelectedRevision()))
		if idx := m.selectRevisionExact(string(immediate)); idx != -1 {
			m.SetCursor(idx)
		}
		m.ensureCursorView = ensureView
		return nil
	}

	delta := intent.Delta
	if delta == 0 {
		delta = 1
	}

	// Calculate step (convert page scroll to item count)
	step := delta
	if intent.IsPage {
		firstRowIndex := m.displayContextRenderer.FirstRowIndex()
		lastRowIndex := m.displayContextRenderer.LastRowIndex()
		span := max(lastRowIndex-firstRowIndex-1, 1)
		if step < 0 {
			step = -span
		} else {
			step = span
		}
	}

	target := max(m.cursor+step, 0)
	moveTo := func(more bool) (tea.Cmd, bool) {
		if target < len(m.rows) || !more || !allowStream {
			m.SetCursor(min(target, len(m.rows)-1))
			m.ensureCursorView = ensureView
			return nil, true
		}
		return nil, false
	}
	return m.seekRow(moveTo)
}

// resolveNavigationRevision asks jj for the change id behind a revset expression.
// It returns "" when the revset does not resolve.
func (m *Model) resolveNavigationRevision(revision string) string {
	output, err := m.context.RunCommandImmediate(jj.ResolveRevisionID(revision))
	if err != nil {
		return ""
	}
	changeID, _, _ := strings.Cut(string(output), ";")
	return strings.TrimSpace(changeID)
}

func (m *Model) startDescribe(intent intents.Describe) tea.Cmd {
	selected := intent.Selected
	if len(selected.Revisions) == 0 {
		selected = m.SelectedRevisions()
	}
	if len(selected.Revisions) == 0 {
		return nil
	}
	return m.context.RunInteractiveCommand(jj.Describe(selected), common.Refresh)
}

func (m *Model) startEvolog(intent intents.OpenEvolog) tea.Cmd {
	commit := intent.Selected
	if commit == nil {
		commit = m.SelectedRevision()
	}
	if commit == nil {
		return nil
	}
	model := evolog.NewOperation(m.context, commit)
	return m.setBaseOperation(model)
}

func (m *Model) startInlineDescribe(intent intents.OpenInlineDescribe) tea.Cmd {
	commit := intent.Selected
	if commit == nil {
		commit = m.SelectedRevision()
	}
	if commit == nil {
		return nil
	}
	return m.setBaseOperation(describe.NewOperation(m.context, commit))
}

func (m *Model) showDiff(intent intents.ShowDiff) tea.Cmd {
	commit := intent.Selected
	if commit == nil {
		commit = m.SelectedRevision()
	}
	if commit == nil {
		return nil
	}
	args := jj.Diff(commit.GetChangeId(), jj.FileName{})
	if bookmark, ok := m.focusedBookmark(); intent.Selected == nil && ok {
		args = jj.DiffRange(jj.BookmarkForkPoint(bookmark), bookmark)
	}
	return func() tea.Msg {
		output, _ := m.context.RunCommandImmediateWithEnv(args, m.context.DiffEnv())
		return intents.DiffShow{Content: string(output), Args: args}
	}
}

func (m *Model) openComments(intent intents.OpenComments) tea.Cmd {
	commit := intent.Selected
	if commit == nil {
		commit = m.SelectedRevision()
	}
	if commit == nil || commit.IsRoot() {
		return nil
	}
	show := intents.CommentShow{ChangeID: commit.GetChangeId()}
	if bookmark, ok := m.focusedBookmark(); intent.Selected == nil && ok {
		show = intents.CommentShow{ChangeID: bookmark, From: jj.BookmarkForkPoint(bookmark)}
	}
	return func() tea.Msg { return show }
}

// focusedBookmark returns the revset of the focused bookmark, whose branch the
// diff and comment views show in place of the revision. Conflicted
// bookmarks have no single target, so they are left out.
func (m *Model) focusedBookmark() (string, bool) {
	obj := m.focusedTextObject()
	if obj == nil || obj.Kind != textObjectBookmark {
		return "", false
	}
	kind, value := previewObject(obj)
	return value, kind == textObjectBookmark
}

func (m *Model) startSplit(intent intents.StartSplit) tea.Cmd {
	commit := intent.Selected
	if commit == nil {
		commit = m.SelectedRevision()
	}
	if commit == nil {
		return nil
	}
	return m.context.RunInteractiveCommand(jj.Split(commit.GetChangeId(), intent.Files, intent.IsParallel, intent.IsInteractive), common.Refresh)
}

// highlightChanges marks the rows the last command's output reports as changed.
func (m *Model) highlightChanges() {
	if m.err != nil || m.output == "" {
		return
	}
	for change := range strings.SplitSeq(m.output, "\n") {
		if !strings.HasPrefix(change, " ") {
			continue
		}
		line := strings.Trim(change, "\n ")
		if line == "" {
			continue
		}
		prefix := strings.Split(line, " ")[0]
		for i := range m.rows {
			if strings.HasPrefix(prefix, m.rows[i].Commit.GetChangeId()) {
				m.rows[i].IsAffected = true
				break
			}
		}
	}
}

func (m *Model) ViewRect(dl *render.DisplayContext, box layout.Box) {
	textStyle := theme.DefaultPalette.Get("revisions", "", "text", false)
	dimmedStyle := theme.DefaultPalette.Get("revisions", "", "dimmed", false)
	selectedStyle := theme.DefaultPalette.GetBlended("revisions", "", "", true)
	matchedStyle := theme.DefaultPalette.Get("revisions", "", "matched", false)

	m.displayContextRenderer.textStyle = textStyle
	m.displayContextRenderer.dimmedStyle = dimmedStyle
	m.displayContextRenderer.selectedStyle = selectedStyle
	m.displayContextRenderer.matchedStyle = matchedStyle
	m.displayContextRenderer.objectStyle = theme.DefaultPalette.Get("revisions", "", "object", true)
	m.displayContextRenderer.checkedStyle = theme.DefaultPalette.Get("revisions", "", "checked", false)

	dl.AddInteraction(box.R, PaneClickedMsg{}, render.InteractionClick, -1)

	if len(m.rows) == 0 {
		content := "(no matching revisions)"
		if m.isLoading {
			content = "loading"
		}
		r := box.Center(render.StringWidth(content), 1).R
		dl.Text(r.Min.X, r.Min.Y, 0).Clip(r).Styled(content, style.Style{}).Done()
		return
	}

	m.displayContextRenderer.checked = m.checked
	m.displayContextRenderer.SetSelectionFocused(m.focused)

	renderOp := m.baseOperation()

	// Find SegmentRenderer from the top of the stack (e.g. ace_jump)
	var segRenderer operations.SegmentRenderer
	if sr, ok := m.activeModel().(operations.SegmentRenderer); ok {
		segRenderer = sr
	}

	// Render to DisplayContext
	m.displayContextRenderer.focusedObject = nil
	if m.InNormalMode() {
		m.displayContextRenderer.focusedObject = m.focusedTextObject()
	}
	m.displayContextRenderer.Render(
		dl,
		m.rows,
		m.cursor,
		box,
		renderOp,
		segRenderer,
		m.IsOverlay(),
		m.quickSearch,
		m.ensureCursorView,
	)

	// Render transient layers over the base operation.
	for _, layer := range m.layers {
		layer.ViewRect(dl, box)
	}

	// Reset the flag after ensuring cursor is visible
	m.ensureCursorView = false
}

func (m *Model) loadStreaming(revset string, tag uint64) tea.Cmd {
	return func() tea.Msg {
		if m.tag.Load() != tag {
			return nil
		}

		streamer, err := graph.NewGraphStreamer(context.Background(), m.context, revset, m.context.JJConfig.Templates.Log)
		var errMsg string
		if err != nil {
			if err == io.EOF {
				errMsg = fmt.Sprintf("No revisions found for revset `%s`", revset)
				err = errors.New(errMsg)
			} else {
				errMsg = fmt.Sprintf("%v", err)
			}
		}

		return streamingReadyMsg{
			streamer: streamer,
			tag:      tag,
			err:      err,
			output:   errMsg,
		}
	}
}

func (m *Model) requestMoreRows(tag uint64) tea.Cmd {
	if m.requestInFlight || m.streamer == nil || !m.hasMore || tag != m.tag.Load() {
		return nil
	}

	m.requestInFlight = true
	streamer := m.streamer
	return func() tea.Msg {
		batch := streamer.RequestMore()
		return appendRowsBatchMsg{
			rows:    batch.Rows,
			hasMore: batch.HasMore,
			tag:     tag,
		}
	}
}

// followBookmark finds the row the bookmark now sits on, focuses it there and
// returns that row's commit id.
func (m *Model) followBookmark(rows []parser.Row, bookmark *textObject) (string, bool) {
	if bookmark == nil {
		return "", false
	}
	for _, row := range rows {
		if row.Commit == nil {
			continue
		}
		for _, o := range textObjectsForRow(row) {
			if o.Kind == textObjectBookmark && o.Value == bookmark.Value && o.Remote == bookmark.Remote {
				m.focusedObjectKind, m.focusedObjectIndex = textObjectBookmark, o.Index
				return row.Commit.CommitId, true
			}
		}
	}
	return "", false
}

func (m *Model) selectRevisionExact(revision string) int {
	eqFold := func(other string) bool {
		return strings.EqualFold(other, revision)
	}

	return slices.IndexFunc(m.rows, func(row parser.Row) bool {
		if revision == "@" {
			return row.Commit.IsWorkingCopy
		}
		return eqFold(row.Commit.GetChangeId()) || eqFold(row.Commit.ChangeId) || eqFold(row.Commit.CommitId)
	})
}

// quickSearchFrom moves the cursor to the next row matching the quick search,
// wrapping around only once every row is loaded.
func (m *Model) quickSearchFrom(start int, backward bool) tea.Cmd {
	return m.seekRow(func(more bool) (tea.Cmd, bool) {
		if !more {
			items := make([]screen.Searchable, len(m.rows))
			for i := range m.rows {
				items[i] = &m.rows[i]
			}
			m.SetCursor(common.CircularSearch(items, m.quickSearch, start, m.cursor, backward))
			return nil, true
		}
		delta := 1
		if backward {
			delta = -1
		}
		for i := start; i >= 0 && i < len(m.rows); i += delta {
			if common.MatchesQuery(&m.rows[i], m.quickSearch) {
				m.SetCursor(i)
				return nil, true
			}
		}
		return nil, false
	})
}

// seekBookmark loads rows until the bookmark shows up, which is the whole log
// when it is gone; only then does fallback get its turn.
func (m *Model) seekBookmark(bookmark *textObject, fallback func(more bool) (tea.Cmd, bool)) func(more bool) (tea.Cmd, bool) {
	return func(more bool) (tea.Cmd, bool) {
		if commitId, ok := m.followBookmark(m.rows, bookmark); ok {
			m.SetCursor(m.selectRevisionExact(commitId))
			return nil, true
		}
		if more {
			return nil, false
		}
		if fallback != nil {
			return fallback(more)
		}
		return nil, true
	}
}

// selectOrSeek moves the cursor to revision, or keeps streaming rows until it shows up.
func (m *Model) selectOrSeek(revisions []string, allowStream bool) tea.Cmd {
	revisions = slices.DeleteFunc(slices.Clone(revisions), func(r string) bool { return r == "" })
	if len(revisions) == 0 {
		return nil
	}

	seek := m.seekRevisions(revisions)
	if allowStream {
		return m.seekRow(seek)
	}
	cmd, _ := seek(false)
	return cmd
}

func (m *Model) seekRevisions(revisions []string) func(more bool) (tea.Cmd, bool) {
	return func(more bool) (tea.Cmd, bool) {
		for _, revision := range revisions {
			if idx := m.selectRevisionExact(revision); idx != -1 {
				m.SetCursor(idx)
				return nil, true
			}
		}
		return nil, !more
	}
}

// seekRow runs step on the loaded rows and again after each batch until it
// reports done; step must be done once more is false.
func (m *Model) seekRow(step func(more bool) (tea.Cmd, bool)) tea.Cmd {
	m.pendingSeek = nil
	cmd, done := step(m.hasMore)
	if done {
		return cmd
	}
	m.pendingSeek = step
	return tea.Batch(cmd, m.requestMoreRows(m.tag.Load()))
}

// CurrentOperation is the operation under the layers.
func (m *Model) CurrentOperation() operations.Operation {
	return m.baseOperation()
}

func New(c *appContext.MainContext) *Model {
	m := Model{
		context:       c,
		rows:          nil,
		offScreenRows: nil,
		baseOp:        operations.NewDefault(),
		layers:        nil,
		cursor:        0,
		focused:       true,
	}
	m.displayContextRenderer = NewDisplayContextRenderer()
	return &m
}

func (m *Model) focusedTextObject() *textObject {
	if m.cursor < 0 || m.cursor >= len(m.rows) || m.rows[m.cursor].Commit == nil {
		return nil
	}
	return resolveTextObject(textObjectsForRow(m.rows[m.cursor]), m.focusedObjectKind, m.focusedObjectIndex)
}

// scopeNav holds the cursor keys, which stay active inside operations.
const scopeNav bindings.ScopeName = actions.ScopeRevisions + ".nav"

// scopeObject holds the keys shared by every non-node object kind; it sits
// before the plain revisions scope so that it beats jump_to_parent.
const scopeObject bindings.ScopeName = actions.ScopeRevisions + ".object"

func (m *Model) detailsOpen() bool {
	_, ok := m.baseOperation().(*details.Operation)
	return ok
}

// syncDetails shows details while the change id is focused and closes them
// once the focus moves on.
func (m *Model) syncDetails() tea.Cmd {
	obj := m.focusedTextObject()
	revision := m.SelectedRevision()
	if obj != nil && revision != nil && obj.Kind == textObjectChangeId {
		if op, ok := m.baseOperation().(*details.Operation); ok {
			op.LeaveFiles()
			return nil
		}
		return m.setBaseOperation(details.NewOperation(m.context, revision, m.fileChecks()))
	}
	if m.detailsOpen() {
		m.setBase(operations.NewDefault())
	}
	return nil
}

// jumpToObjectKind moves the cursor to the nearest revision in the delta
// direction that has an object of the kind, using the rows already parsed.
// Going down past the loaded rows loads the next batch and tries again.
func (m *Model) jumpToObjectKind(kind string, delta int) tea.Cmd {
	next := m.cursor + delta
	return m.seekRow(func(more bool) (tea.Cmd, bool) {
		for ; next >= 0 && next < len(m.rows); next += delta {
			if m.rows[next].Commit == nil {
				continue
			}
			for _, o := range textObjectsForRow(m.rows[next]) {
				if o.Kind == kind {
					m.SetCursor(next)
					m.focusedObjectKind, m.focusedObjectIndex = kind, o.Index
					return m.syncDetails(), true
				}
			}
		}
		if delta > 0 && more {
			return nil, false
		}
		return m.noMoreObjects(kind, delta), true
	})
}

func (m *Model) noMoreObjects(kind string, delta int) tea.Cmd {
	direction := "below"
	if delta < 0 {
		direction = "above"
	}
	names := map[string]string{
		textObjectDivergent: "divergent revisions",
		textObjectCommitId:  "commit ids",
		textObjectChangeId:  "change ids",
		textObjectElided:    "elided revisions",
	}
	name, ok := names[kind]
	if !ok {
		name = kind + "s"
	}
	return intents.Invoke(intents.AddMessage{Text: "No more " + name + " " + direction})
}

// cycleObjectKind focuses the first object of the kind on the current row, or
// the next one when that kind is already focused.
func (m *Model) cycleObjectKind(kind string) tea.Cmd {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return nil
	}
	var matches []textObject
	for _, o := range textObjectsForRow(m.rows[m.cursor]) {
		if o.Kind == kind {
			matches = append(matches, o)
		}
	}
	if len(matches) == 0 {
		names := map[string]string{
			textObjectChangeId: "change id", textObjectCommitId: "commit id",
			textObjectDivergent: "divergent change", textObjectConflict: "conflict",
		}
		name, ok := names[kind]
		if !ok {
			name = kind
		}
		return intents.Invoke(intents.AddMessage{Text: "No " + name + " on this revision"})
	}
	next := 0
	if obj := m.focusedTextObject(); obj != nil && obj.Kind == kind {
		next = (obj.Index + 1) % len(matches)
	}
	m.focusedObjectKind, m.focusedObjectIndex = kind, matches[next].Index
	return m.syncDetails()
}

func (m *Model) moveObjectFocus(delta int) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return
	}
	objects := textObjectsForRow(m.rows[m.cursor])
	if len(objects) == 0 {
		return
	}
	current := 0
	if obj := resolveTextObject(objects, m.focusedObjectKind, m.focusedObjectIndex); obj != nil {
		for i := range objects {
			if &objects[i] == obj {
				current = i
			}
		}
	}
	next := ((current+delta)%len(objects) + len(objects)) % len(objects)
	m.focusedObjectKind, m.focusedObjectIndex = objects[next].Kind, objects[next].Index
}
