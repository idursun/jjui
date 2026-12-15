package comment

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/idursun/jjui/internal/ui/theme"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/jj/source"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/confirmation"
	appContext "github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations/target_picker"
	"github.com/idursun/jjui/internal/ui/render"
)

type revisionDirection int

const (
	revisionParent revisionDirection = iota
	revisionChild
)

type targetPickerPayload struct{}

type commentPickerPayload struct{}

type revisionPickerPayload struct{}

type pickerSource struct {
	items []source.Item
}

func (s pickerSource) Fetch(_ source.Runner) ([]source.Item, error) {
	return slices.Clone(s.items), nil
}

type Model struct {
	context         *appContext.MainContext
	document        reviewDocument
	comments        commentStore
	loader          commentLoader
	clipboardWriter func(string) error
	copiedVersion   uint64
	confirmation    *confirmation.Model

	nextRequestID            uint64
	revisionLoadRequestID    uint64
	revisionTargetsRequestID uint64

	cursor          int
	selectionAnchor int
	scrollY         int
	scrollX         int
	wrap            bool

	editing bool
	editor  textarea.Model

	// editorLayoutWidth is the width last applied during the layout transition.
	// Keeping it separately avoids calling SetWidth for every render at the same
	// size.
	editorLayoutWidth int

	focusedCommentID int

	viewportWidth  int
	viewportHeight int
	// sourceVersion scopes renderer and syntax-highlight caches to the current
	// revision, file, presentation, and loaded content.
	sourceVersion uint64

	renderer commentRenderer
}

var _ common.ImmediateModel = (*Model)(nil)

func New(ctx *appContext.MainContext, revision string) *Model {
	dark := theme.DefaultPalette.IsDark()
	terminalPalette := theme.DefaultPalette.TerminalPalette()
	return &Model{
		context: ctx,
		document: reviewDocument{
			revision: revision,
			loading:  revision != "",
		},
		selectionAnchor: -1,
		loader:          commentLoader{context: ctx},
		clipboardWriter: clipboard.WriteAll,
		renderer:        newCommentRenderer(dark, terminalPalette),
	}
}

// NewRange reviews the changes from from to revision, or revision alone when
// from is empty.
func NewRange(ctx *appContext.MainContext, from, revision string) *Model {
	m := New(ctx, revision)
	m.document.from = from
	return m
}

func (m *Model) Init() tea.Cmd {
	return m.loadRevision(m.changeID())
}

// RequestClose returns whether the view can close, opening a confirmation otherwise.
func (m *Model) RequestClose() (tea.Cmd, bool) {
	if len(m.comments.All()) == 0 || m.comments.version == m.copiedVersion {
		return nil, true
	}
	if m.confirmation == nil {
		m.confirmation = confirmation.New(
			[]string{"Discard uncopied comments?"},
			confirmation.WithStyleScope("comment"),
			confirmation.WithZIndex(10),
			confirmation.WithOption("Keep reviewing", confirmation.Close,
				key.NewBinding(key.WithKeys("esc"))),
			confirmation.WithOption("Discard", common.CloseApplied, key.NewBinding()),
		)
	}
	return m.confirmation.Init(), false
}

func (m *Model) IsEditing() bool {
	return m.editing
}

func (m *Model) Scopes() []common.Scope {
	if m.confirmation != nil {
		return []common.Scope{{
			Name:    actions.ScopeCommentConfirmation,
			Leak:    common.LeakNone,
			Handler: m,
		}}
	}
	if m.editing {
		return []common.Scope{{
			Name:    actions.ScopeCommentEditor,
			Leak:    common.LeakNone,
			Handler: m,
		}}
	}
	return []common.Scope{{
		Name:    actions.ScopeComment,
		Leak:    common.LeakGlobal,
		Handler: m,
	}}
}

func (m *Model) QueryState(name string) (any, bool) {
	switch name {
	case "can_comment":
		return len(m.commentAtCursor()) > 0 || m.currentCommentable(), true
	case "has_comment_at_cursor":
		return len(m.commentAtCursor()) > 0, true
	case "has_comments":
		return len(m.comments.All()) > 0, true
	case "can_navigate_revisions":
		return m.document.from == "", true
	}
	return nil, false
}

func (m *Model) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	if m.confirmation != nil {
		return m.confirmation.Update(intent), true
	}
	switch intent := intent.(type) {
	case intents.Cancel:
		if m.editing {
			m.cancelEditor()
			return nil, true
		}
		return common.Close, true
	case intents.CommentEditorCancel:
		m.cancelEditor()
		return nil, true
	case intents.CommentEditorSave:
		return m.saveEditor(), true
	case intents.CommentMove:
		delta := intent.Delta
		switch {
		case intent.Page:
			delta *= max(m.viewportHeight, 1)
		case intent.HalfPage:
			delta *= max(m.viewportHeight/2, 1)
		}
		m.moveCursor(delta, intent.Select)
		return nil, true
	case intents.CommentMoveBoundary:
		m.moveBoundary(intent.Last)
		return nil, true
	case intents.CommentFileNavigate:
		return m.navigateFile(intent.Delta), true
	case intents.CommentOpenFilePicker:
		return m.openTargetPicker(), true
	case intents.CommentOpenCommentPicker:
		return m.openCommentPicker(), true
	case intents.CommentNavigateParent:
		return m.navigateRevision(revisionParent), true
	case intents.CommentNavigateChild:
		return m.navigateRevision(revisionChild), true
	case intents.CommentScrollHorizontal:
		if !m.wrap {
			m.scrollX = max(0, m.scrollX+intent.Delta)
		}
		return nil, true
	case intents.CommentTogglePresentation:
		if m.document.presentation == diffPresentation {
			m.document.presentation = filePresentation
			m.clearFocusedComment()
			m.resetPosition()
			return m.loadCurrentFile(), true
		}
		m.document.presentation = diffPresentation
		m.clearFocusedComment()
		m.resetPosition()
		return nil, true
	case intents.CommentToggleWrap:
		m.wrap = !m.wrap
		m.scrollX = 0
		m.ensureCursorVisible()
		return nil, true
	case intents.CommentAdd:
		comments := m.commentAtCursor()
		switch len(comments) {
		case 1:
			m.focusedCommentID = comments[0].ID
			m.startEditorFor(comments[0])
		case 0:
			if m.currentCommentable() {
				m.startEditor()
			}
		default:
			return m.openCommentPickerFor(comments), true
		}
		return nil, true
	case intents.CommentDelete:
		comments := m.commentAtCursor()
		switch len(comments) {
		case 1:
			m.removeComment(comments[0].ID)
			m.focusedCommentID = 0
			m.ensureCursorVisible()
		case 0:
			return nil, true
		default:
			return m.openCommentPickerFor(comments), true
		}
		return nil, true
	case intents.CommentClear:
		count := m.comments.Clear()
		m.focusedCommentID = 0
		return intents.Invoke(intents.AddMessage{Text: fmt.Sprintf("Cleared %d comments", count)}), true
	case intents.CommentCopy:
		comments := m.comments.All()
		if len(comments) == 0 {
			return intents.Invoke(intents.AddMessage{Text: "No comments to copy"}), true
		}
		label := "comments"
		if len(comments) == 1 {
			label = "comment"
		}
		m.copiedVersion = m.comments.version
		text := formatCommentsMarkdown(comments)
		return func() tea.Msg {
			if err := m.clipboardWriter(text); err != nil {
				return intents.AddMessage{
					Text: fmt.Sprintf("Failed to copy %s: %v", label, err),
					Err:  err,
				}
			}
			return intents.AddMessage{Text: fmt.Sprintf("Copied %d %s", len(comments), label)}
		}, true
	}
	return nil, false
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case common.ThemeChangedMsg:
		dark := theme.DefaultPalette.IsDark()
		m.renderer = newCommentRenderer(dark)
		m.renderer.highlighter = newSourceHighlighter(dark, theme.DefaultPalette.TerminalPalette())
		return nil
	case intents.Intent:
		cmd, _ := m.HandleIntent(msg)
		return cmd
	case confirmation.CloseMsg:
		m.confirmation = nil
		return nil
	case confirmation.SelectOptionMsg:
		if m.confirmation != nil {
			return m.confirmation.Update(msg)
		}
		return nil
	case revisionLoadedMsg:
		if msg.RequestID == 0 || msg.RequestID != m.revisionLoadRequestID {
			return nil
		}
		initialLoad := m.document.loading && m.document.loadingRevision == ""
		pendingLoad := m.document.loadingRevision != ""
		expectedChangeID := m.changeID()
		if pendingLoad {
			expectedChangeID = m.document.loadingRevision
		}
		if msg.ChangeID != expectedChangeID || (!initialLoad && !pendingLoad) {
			return nil
		}
		m.revisionLoadRequestID = 0
		if pendingLoad {
			m.document.loadingRevision = ""
		}
		m.document.loading = false
		if pendingLoad && m.editing {
			return revisionNavigationBlockedMessage()
		}
		if msg.Err != nil && pendingLoad {
			m.clearFocusedComment()
			return intents.Invoke(intents.AddMessage{Text: msg.Err.Error()})
		}
		if pendingLoad {
			m.document.revision = msg.ChangeID
		}
		m.document.description = msg.Description
		m.document.err = msg.Err
		if msg.Err != nil {
			m.document.files = nil
			m.sourceVersion++
			return nil
		}
		m.document.files = msg.Files
		m.document.file = 0
		m.resetPosition()
		if m.focusedCommentID != 0 {
			return m.jumpToFocusedComment()
		}
		if m.document.presentation == filePresentation {
			return m.loadCurrentFile()
		}
		return nil
	case revisionTargetsLoadedMsg:
		if msg.RequestID == 0 || msg.RequestID != m.revisionTargetsRequestID || msg.ChangeID != m.changeID() {
			return nil
		}
		m.revisionTargetsRequestID = 0
		if msg.Err != nil {
			return intents.Invoke(intents.AddMessage{Text: msg.Err.Error()})
		}
		targets := slices.DeleteFunc(msg.Targets, func(target revisionTarget) bool {
			return target.ChangeID == jj.RootChangeId
		})
		switch len(targets) {
		case 0:
			return nil
		case 1:
			m.clearFocusedComment()
			return m.selectRevision(targets[0].ChangeID)
		default:
			items := make([]source.Item, 0, len(targets))
			for _, revision := range targets {
				items = append(items, source.Item{
					Name:  fmt.Sprintf("%s · %s", revision.ChangeID, revision.Description),
					Value: revision.ChangeID,
					Kind:  source.KindRevision,
				})
			}
			return common.OpenTargetPickerWithPayload(revisionPickerPayload{}, pickerSource{items: items})
		}
	case fileLoadedMsg:
		if msg.ChangeID != m.changeID() {
			return nil
		}
		index := slices.IndexFunc(m.document.files, func(file fileItem) bool { return file.Path == msg.Path })
		if index < 0 {
			return nil
		}
		m.document.files[index].ContentErr = msg.Err
		m.document.files[index].ContentLoaded = msg.Err == nil
		if msg.Err == nil {
			m.document.files[index].Content = splitFileLines(msg.Content)
		}
		m.sourceVersion++
		if m.focusedCommentID != 0 && m.document.presentation == filePresentation {
			comment, ok := m.commentByID(m.focusedCommentID)
			if ok && comment.File == msg.Path {
				return m.jumpToFocusedComment()
			}
		}
		return nil
	case target_picker.TargetSelectedMsg:
		switch payload := msg.Payload.(type) {
		case targetPickerPayload:
			path := msg.Target
			if !msg.File.IsEmpty() {
				path = msg.File.Path()
			}
			index := slices.IndexFunc(m.document.files, func(file fileItem) bool {
				return file.Path == path
			})
			if index < 0 {
				return nil
			}
			m.document.file = index
			m.clearFocusedComment()
			m.resetPosition()
			if m.document.presentation == filePresentation {
				return m.loadCurrentFile()
			}
			return nil
		case commentPickerPayload:
			return m.selectCommentPickerTarget(payload, msg.Target)
		case revisionPickerPayload:
			return m.selectRevisionPickerTarget(payload, msg.Target)
		}
		return nil
	case lineClickedMsg:
		if m.confirmation != nil {
			return nil
		}
		if !m.editing && m.commentable(msg.SourceIndex) {
			m.cursor = msg.SourceIndex
			m.selectionAnchor = -1
			if _, ok := m.focusedCommentAtCursor(); !ok {
				m.clearFocusedComment()
			}
		}
		return nil
	case scrollMsg:
		if m.confirmation != nil {
			return nil
		}
		if msg.Horizontal {
			if !m.wrap {
				m.scrollX = max(0, m.scrollX+msg.Delta)
			}
			return nil
		}
		m.scrollY += msg.Delta
		lines, _ := m.buildDisplayLines(m.viewportWidth)
		m.clampScroll(len(lines))
		return nil
	case tea.KeyMsg, tea.PasteMsg:
		if !m.editing {
			return nil
		}
		var cmd tea.Cmd
		m.editor, cmd = m.editor.Update(msg)
		return cmd
	}
	return nil
}

func (m *Model) ViewRect(dl *render.DisplayContext, box layout.Box) {
	if box.R.Dx() <= 0 || box.R.Dy() <= 0 {
		return
	}
	headerHeight := min(1, box.R.Dy())
	viewportChanged := m.viewportWidth != box.R.Dx() ||
		m.viewportHeight != max(box.R.Dy()-headerHeight, 0)
	m.viewportWidth = box.R.Dx()
	m.viewportHeight = max(box.R.Dy()-headerHeight, 0)
	dark := theme.DefaultPalette.IsDark()
	if m.renderer.highlighter == nil || dark != m.renderer.highlighterDark {
		m.renderer = newCommentRenderer(dark)
		m.renderer.highlighter = newSourceHighlighter(dark, theme.DefaultPalette.TerminalPalette())
	}
	if m.editing {
		m.resizeEditor(m.viewportWidth)
		if viewportChanged {
			m.ensureCursorVisible()
		}
	}
	result := m.renderer.Render(dl, box, m.viewState(), dark)
	m.scrollY = result.scrollY
	if m.confirmation != nil {
		m.confirmation.ViewRect(dl, box.Center(m.confirmation.Size()))
	}
}

func (m *Model) buildDisplayLines(width int) ([]displayLine, int) {
	return m.renderer.buildDisplayLines(m.viewState(), width)
}

func (m *Model) viewState() commentViewState {
	state := commentViewState{
		document:        &m.document,
		comments:        &m.comments,
		cursor:          m.cursor,
		selectionAnchor: m.selectionAnchor,
		scrollY:         m.scrollY,
		scrollX:         m.scrollX,
		wrap:            m.wrap,
		editing:         m.editing,
		editor:          &m.editor,
		sourceVersion:   m.sourceVersion,
	}
	state.terminalBackground = theme.DefaultPalette.TerminalBackground()
	state.terminalPalette = theme.DefaultPalette.TerminalPalette()
	return state
}

func (m *Model) addComment(comment Comment) Comment {
	return m.comments.Add(comment)
}

func (m *Model) commentByID(id int) (Comment, bool) {
	return m.comments.Find(id)
}

func (m *Model) updateCommentText(id int, comment string) bool {
	return m.comments.UpdateComment(id, comment)
}

func (m *Model) removeComment(id int) bool {
	return m.comments.Remove(id)
}

func (m *Model) startEditor() {
	m.clearFocusedComment()
	m.startEditorFor(Comment{})
}

func (m *Model) startEditorFor(comment Comment) {
	editor := textarea.New()
	editor.Placeholder = "Add review comment"
	editor.ShowLineNumbers = false
	editor.EndOfBufferCharacter = ' '
	editor.SetVirtualCursor(false)
	editor.SetHeight(4)
	if comment.ID != 0 {
		editor.SetValue(comment.Text)
	}
	editor.Focus()
	m.editor = editor
	m.editing = true
	m.editorLayoutWidth = 0
	m.resizeEditor(m.viewportWidth)
	m.ensureCursorVisible()
}

func (m *Model) resizeEditor(viewportWidth int) {
	width := max(viewportWidth-contentColumn-1, 1)
	if m.editorLayoutWidth == width {
		return
	}
	m.editor.SetWidth(width)
	m.editorLayoutWidth = width
}

func (m *Model) cancelEditor() {
	m.editing = false
	m.selectionAnchor = -1
}

func (m *Model) saveEditor() tea.Cmd {
	if !m.editing {
		return nil
	}
	comment := strings.TrimSpace(m.editor.Value())
	if m.focusedCommentID != 0 {
		if comment != "" {
			m.updateCommentText(m.focusedCommentID, comment)
		}
	} else if comment != "" {
		m.addComment(m.newComment(comment))
	}
	m.editing = false
	m.selectionAnchor = -1
	m.ensureCursorVisible()
	return nil
}

func (m *Model) newComment(text string) Comment {
	start, end := m.cursor, m.cursor
	if m.selectionAnchor >= 0 {
		start, end = min(m.selectionAnchor, m.cursor), max(m.selectionAnchor, m.cursor)
	}
	oldLines, newLines, snippet := m.document.source().CommentLocation(start, end)
	comment := Comment{
		ChangeID: m.changeID(),
		File:     m.currentFile().Path,
		OldLines: oldLines,
		NewLines: newLines,
		Snippet:  snippet,
		Text:     text,
	}
	return comment
}

func (m *Model) moveCursor(delta int, selecting bool) {
	if delta == 0 || m.sourceLength() == 0 {
		return
	}
	direction := 1
	if delta < 0 {
		direction = -1
		delta = -delta
	}
	origin := m.cursor
	for range delta {
		next := m.nextCommentable(m.cursor, direction)
		if next == m.cursor {
			break
		}
		m.cursor = next
	}
	if selecting && m.cursor != origin {
		if m.selectionAnchor < 0 {
			m.selectionAnchor = origin
		}
	} else if !selecting {
		m.selectionAnchor = -1
	}
	if m.cursor != origin {
		if _, ok := m.focusedCommentAtCursor(); !ok {
			m.clearFocusedComment()
		}
	}
	m.ensureCursorVisible()
}

func (m *Model) moveBoundary(last bool) {
	length := m.sourceLength()
	if length == 0 {
		return
	}
	start := -1
	step := 1
	if last {
		start = length
		step = -1
	}
	m.cursor = m.nextCommentable(start, step)
	m.selectionAnchor = -1
	if _, ok := m.focusedCommentAtCursor(); !ok {
		m.clearFocusedComment()
	}
	m.ensureCursorVisible()
}

func (m *Model) nextCommentable(from, direction int) int {
	length := m.sourceLength()
	for index := from + direction; index >= 0 && index < length; index += direction {
		if m.commentable(index) {
			return index
		}
	}
	return max(0, min(from, length-1))
}

func (m *Model) sourceLength() int {
	return m.document.source().Len()
}

func (m *Model) commentable(index int) bool {
	return m.document.source().Commentable(index)
}

func (m *Model) currentCommentable() bool {
	return m.commentable(m.cursor)
}

func (m *Model) clearFocusedComment() {
	m.focusedCommentID = 0
}

func (m *Model) focusedCommentAtCursor() (Comment, bool) {
	if m.focusedCommentID == 0 {
		return Comment{}, false
	}
	comment, ok := m.commentByID(m.focusedCommentID)
	if !ok {
		m.clearFocusedComment()
		return Comment{}, false
	}
	if !m.commentContainsCursor(comment) {
		return Comment{}, false
	}
	return comment, true
}

func (m *Model) commentAtCursor() []Comment {
	if comment, ok := m.focusedCommentAtCursor(); ok {
		return []Comment{comment}
	}

	path := ""
	if file := m.currentFile(); file != nil {
		path = file.Path
	}
	var matches []Comment
	for _, comment := range m.comments.ForFile(m.changeID(), path) {
		if !m.commentContainsCursor(comment) {
			continue
		}
		matches = append(matches, comment)
	}
	return matches
}

func (m *Model) commentContainsCursor(comment Comment) bool {
	file := m.currentFile()
	if file == nil || comment.ChangeID != m.changeID() || comment.File != file.Path {
		return false
	}
	return m.document.source().Contains(m.cursor, comment)
}

func (m *Model) navigateFile(delta int) tea.Cmd {
	if len(m.document.files) == 0 || delta == 0 {
		return nil
	}
	m.document.file = (m.document.file + delta) % len(m.document.files)
	if m.document.file < 0 {
		m.document.file += len(m.document.files)
	}
	m.clearFocusedComment()
	m.resetPosition()
	if m.document.presentation == filePresentation {
		return m.loadCurrentFile()
	}
	return nil
}

func (m *Model) openTargetPicker() tea.Cmd {
	if m.document.loading {
		return intents.Invoke(intents.AddMessage{Text: "File picker is still loading"})
	}
	if len(m.document.files) == 0 {
		return intents.Invoke(intents.AddMessage{Text: "No changed files found"})
	}
	files := make([]jj.FileName, 0, len(m.document.files))
	for _, file := range m.document.files {
		files = append(files, jj.NewFileName(file.Path))
	}
	return common.OpenTargetPickerWithPayload(targetPickerPayload{}, source.FileSource{Files: files})
}

func (m *Model) openCommentPicker() tea.Cmd {
	return m.openCommentPickerFor(m.comments.All())
}

func (m *Model) openCommentPickerFor(comments []Comment) tea.Cmd {
	payload := commentPickerPayload{}
	items := make([]source.Item, 0, len(comments))
	labels := make(map[string]struct{}, len(comments))
	for _, comment := range comments {
		preview := ansi.Truncate(strings.Join(strings.Fields(comment.Text), " "), 48, "…")
		lineRange := comment.OldLines
		if comment.NewLines.Start != 0 {
			lineRange = comment.NewLines
		}
		label := fmt.Sprintf("%s · %s:%s · %s", shortRevision(comment.ChangeID), comment.File, formatLineRange(lineRange), preview)
		if _, exists := labels[label]; exists {
			label = fmt.Sprintf("%s [%d]", label, comment.ID)
		}
		labels[label] = struct{}{}
		items = append(items, source.Item{
			Name:  label,
			Value: strconv.Itoa(comment.ID),
			Kind:  source.KindComment,
		})
	}
	if len(items) == 0 {
		return intents.Invoke(intents.AddMessage{Text: "No comments"})
	}
	return common.OpenTargetPickerWithPayload(payload, pickerSource{items: items})
}

func (m *Model) selectCommentPickerTarget(_ commentPickerPayload, target string) tea.Cmd {
	id, err := strconv.Atoi(target)
	if err != nil {
		return intents.Invoke(intents.AddMessage{Text: "Comment not found"})
	}
	comment, ok := m.commentByID(id)
	if !ok {
		return intents.Invoke(intents.AddMessage{Text: "Comment not found"})
	}
	if comment.ChangeID != m.changeID() && m.editing {
		return revisionNavigationBlockedMessage()
	}
	m.document.presentation = diffPresentation
	m.sourceVersion++
	m.focusedCommentID = comment.ID
	if comment.ChangeID == m.changeID() && !m.document.loading {
		return m.jumpToFocusedComment()
	}
	return m.selectRevision(comment.ChangeID)
}

func (m *Model) jumpToFocusedComment() tea.Cmd {
	comment, ok := m.commentByID(m.focusedCommentID)
	if !ok || comment.ChangeID != m.changeID() {
		m.clearFocusedComment()
		return nil
	}
	file := slices.IndexFunc(m.document.files, func(candidate fileItem) bool {
		return candidate.Path == comment.File
	})
	if file < 0 {
		m.clearFocusedComment()
		return intents.Invoke(intents.AddMessage{Text: "Comment file is unavailable"})
	}
	m.document.file = file
	m.sourceVersion++
	index, ok := 0, false
	if current := m.currentFile(); current != nil && comment.ChangeID == m.changeID() && comment.File == current.Path {
		index, ok = m.document.source().Anchor(comment)
	}
	if !ok {
		if m.document.presentation == diffPresentation {
			m.document.presentation = filePresentation
			m.resetPosition()
			if m.currentFile().ContentLoaded {
				return m.jumpToFocusedComment()
			}
			if cmd := m.loadCurrentFile(); cmd != nil {
				return cmd
			}
		}
		m.clearFocusedComment()
		if current := m.currentFile(); current != nil && current.ContentErr != nil {
			return intents.Invoke(intents.AddMessage{
				Text: fmt.Sprintf("Comment file could not be loaded: %v", current.ContentErr),
			})
		}
		return intents.Invoke(intents.AddMessage{Text: "Comment location is unavailable"})
	}
	m.cursor = index
	m.selectionAnchor = -1
	m.scrollX = 0
	m.ensureCursorVisible()
	return nil
}

func (m *Model) navigateRevision(direction revisionDirection) tea.Cmd {
	if m.document.from != "" {
		return nil
	}
	if m.editing {
		return revisionNavigationBlockedMessage()
	}
	if m.document.loadingRevision != "" {
		return nil
	}
	requestID := m.nextRequest()
	cmd := m.loader.LoadRevisionTargets(m.changeID(), direction, requestID)
	if cmd != nil {
		m.revisionTargetsRequestID = requestID
	}
	return cmd
}

func (m *Model) selectRevisionPickerTarget(_ revisionPickerPayload, target string) tea.Cmd {
	if target == "" {
		return intents.Invoke(intents.AddMessage{Text: "Revision not found"})
	}
	if target != m.changeID() && m.editing {
		return revisionNavigationBlockedMessage()
	}
	m.clearFocusedComment()
	return m.selectRevision(target)
}

func (m *Model) selectRevision(revision string) tea.Cmd {
	if revision != m.changeID() && m.editing {
		return revisionNavigationBlockedMessage()
	}
	if revision == "" || revision == m.changeID() || revision == m.document.loadingRevision {
		return nil
	}
	m.revisionTargetsRequestID = 0
	cmd := m.loadRevision(revision)
	if cmd == nil {
		return nil
	}
	m.document.loadingRevision = revision
	return cmd
}

func (m *Model) resetPosition() {
	m.sourceVersion++
	m.cursor = 0
	m.selectionAnchor = -1
	m.scrollY = 0
	m.scrollX = 0
	m.editing = false
	if length := m.sourceLength(); length > 0 && !m.commentable(0) {
		m.cursor = m.nextCommentable(-1, 1)
	}
}

func (m *Model) ensureCursorVisible() {
	if m.viewportHeight <= 0 {
		return
	}
	lines, editorStart := m.buildDisplayLines(m.viewportWidth)
	position := slices.IndexFunc(lines, func(line displayLine) bool {
		return line.SourceIndex == m.cursor
	})
	if position < 0 {
		return
	}
	if position < m.scrollY {
		m.scrollY = position
	}
	if position >= m.scrollY+m.viewportHeight {
		m.scrollY = position - m.viewportHeight + 1
	}
	if m.editing && editorStart >= 0 {
		editorEnd := editorStart
		for editorEnd+1 < len(lines) && lines[editorEnd+1].Editor {
			editorEnd++
		}
		if editorEnd >= m.scrollY+m.viewportHeight {
			m.scrollY = editorEnd - m.viewportHeight + 1
		}
	}
	m.clampScroll(len(lines))
}

func (m *Model) clampScroll(total int) {
	m.scrollY = max(0, min(m.scrollY, max(0, total-m.viewportHeight)))
}

func (m *Model) loadRevision(changeID string) tea.Cmd {
	m.revisionTargetsRequestID = 0
	requestID := m.nextRequest()
	cmd := m.loader.LoadRevision(m.document.from, changeID, m.document.presentation == filePresentation, requestID)
	if cmd != nil {
		m.revisionLoadRequestID = requestID
	}
	return cmd
}

func (m *Model) nextRequest() uint64 {
	m.nextRequestID++
	return m.nextRequestID
}

func revisionNavigationBlockedMessage() tea.Cmd {
	return intents.Invoke(intents.AddMessage{Text: "Finish editing the comment before navigating revisions"})
}

func (m *Model) loadCurrentFile() tea.Cmd {
	return m.loader.LoadFile(m.document.from, m.changeID(), m.currentFile())
}

func (m *Model) changeID() string {
	return m.document.changeID()
}

func shortRevision(changeID string) string {
	if len(changeID) > 12 {
		return changeID[:12]
	}
	return changeID
}

func (m *Model) currentFile() *fileItem {
	return m.document.currentFile()
}
