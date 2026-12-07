package comment

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

const (
	contentColumn                       = 12
	diffLineBackgroundBlendRatio        = 0.9
	diffChangedWordBackgroundBlendRatio = 0.7
)

type displayLine struct {
	Prefix         string
	Gutter         string
	GutterX        int
	Content        string
	ContentX       int
	SourceIndex    int
	Editor         bool
	BackgroundRole string
}

type lineClickedMsg struct {
	SourceIndex int
}

type scrollMsg struct {
	Delta      int
	Horizontal bool
}

func newScrollMsg(msg tea.MouseMsg) tea.Msg {
	delta, horizontal := render.WheelDelta(msg)
	return scrollMsg{Delta: delta, Horizontal: horizontal}
}

type commentRenderer struct {
	highlighter              *sourceHighlighter
	highlighterDark          bool
	highlighterSourceVersion uint64
	highlighterSourceSet     bool
	displayCache             displayLineCache
}

type displayLineCache struct {
	valid       bool
	key         displayLineCacheKey
	lines       []displayLine
	editorStart int
}

type displayLineCacheKey struct {
	document       *reviewDocument
	file           *fileItem
	comments       *commentStore
	sourceVersion  uint64
	commentVersion uint64
	presentation   presentation
	loading        bool
	width          int
	scrollX        int
	wrap           bool
}

func newCommentRenderer(dark bool, terminalPalettes ...map[int]string) commentRenderer {
	return commentRenderer{
		highlighter:     newSourceHighlighter(dark, terminalPalettes...),
		highlighterDark: dark,
	}
}

type commentViewState struct {
	document           *reviewDocument
	comments           *commentStore
	cursor             int
	selectionAnchor    int
	scrollY            int
	scrollX            int
	wrap               bool
	editing            bool
	editor             *textarea.Model
	sourceVersion      uint64
	terminalBackground string
	terminalPalette    map[int]string
}

func (s commentViewState) selectedRange() (int, int) {
	if s.selectionAnchor < 0 {
		return s.cursor, s.cursor
	}
	return min(s.selectionAnchor, s.cursor), max(s.selectionAnchor, s.cursor)
}

type commentRenderResult struct {
	viewportWidth  int
	viewportHeight int
	scrollY        int
}

func (r *commentRenderer) Render(
	dl *render.DisplayContext,
	box layout.Box,
	state commentViewState,
	dark bool,
) commentRenderResult {
	if box.R.Dx() <= 0 || box.R.Dy() <= 0 {
		return commentRenderResult{}
	}
	if r.highlighter == nil || dark != r.highlighterDark {
		r.highlighter = newSourceHighlighter(dark)
		r.highlighterDark = dark
		r.highlighterSourceSet = false
		r.displayCache.valid = false
	}

	surface := theme.DefaultPalette.Get("comment", "", "", false)
	changeIDStyle := theme.DefaultPalette.Get("comment", "", "change_id", false)
	textStyle := theme.DefaultPalette.Get("comment", "", "text", false)
	dimmedStyle := theme.DefaultPalette.Get("comment", "", "dimmed", false)
	dl.AddFill(box.R, ' ', surface, 0)

	headerHeight := min(1, box.R.Dy())
	rows := box.V(layout.Fixed(headerHeight), layout.Fill(1))
	headerBox := rows[0]
	bodyBox := rows[1]
	result := commentRenderResult{
		viewportWidth:  bodyBox.R.Dx(),
		viewportHeight: bodyBox.R.Dy(),
	}

	r.renderHeader(dl, headerBox, state, changeIDStyle, textStyle, dimmedStyle)

	lines, editorStart := r.buildDisplayLines(state, bodyBox.R.Dx())
	result.scrollY = max(0, min(state.scrollY, max(0, len(lines)-bodyBox.R.Dy())))

	selectedStyle := theme.DefaultPalette.GetBlended("comment", "", "", true)
	contrast := NewHighlightContrast(surface.GetBackground(), state.terminalBackground, state.terminalPalette, dark)
	selectedStart, selectedEnd := state.selectedRange()
	cursorY := -1
	cursorX := contentColumn
	source := state.document.source()
	for y := 0; y < bodyBox.R.Dy(); y++ {
		index := result.scrollY + y
		if index >= len(lines) {
			break
		}
		line := lines[index]
		rowRect := layout.Rect(bodyBox.R.Min.X, bodyBox.R.Min.Y+y, bodyBox.R.Dx(), 1)
		drawRowSegment(dl, rowRect, 0, line.Prefix)
		drawRowSegment(dl, rowRect, line.GutterX, line.Gutter)
		drawRowSegment(dl, rowRect, line.ContentX, line.Content)
		if line.BackgroundRole != "" {
			background := diffBackgroundStyle(
				line.BackgroundRole,
				diffLineBackgroundBlendRatio,
			)
			backgroundX := min(max(line.ContentX, 0), bodyBox.R.Dx())
			dl.AddHighlight(
				layout.Rect(rowRect.Min.X+backgroundX, rowRect.Min.Y, rowRect.Dx()-backgroundX, 1),
				background,
				1,
			)
		}
		selected := line.SourceIndex >= selectedStart &&
			line.SourceIndex <= selectedEnd && source.Commentable(line.SourceIndex)
		if selected {
			dl.AddPaint(rowRect, selectedStyle, 2)
		}
		if line.BackgroundRole != "" || selected {
			contrast.Add(dl, rowRect, 3)
		}
		if !state.editing && line.SourceIndex >= 0 && source.Commentable(line.SourceIndex) {
			dl.AddInteraction(
				rowRect,
				lineClickedMsg{SourceIndex: line.SourceIndex},
				render.InteractionClick,
				0,
			)
		}
		if line.SourceIndex == state.cursor && cursorY < 0 {
			cursorY = y
			cursorX = line.ContentX
		}
	}
	dl.AddInteractionFn(bodyBox.R, newScrollMsg, render.InteractionScroll, 0)

	if state.editing &&
		editorStart >= result.scrollY &&
		editorStart < result.scrollY+bodyBox.R.Dy() {
		dl.SetCursorAt(state.editor.Cursor(), bodyBox.R.Min.X+contentColumn, bodyBox.R.Min.Y+editorStart-result.scrollY, 0)
	} else if cursorY >= 0 {
		cursor := tea.NewCursor(cursorX, 0)
		cursor.Blink = false
		dl.SetCursorAt(cursor, bodyBox.R.Min.X, bodyBox.R.Min.Y+cursorY, 0)
	}
	return result
}

func (r *commentRenderer) renderHeader(
	dl *render.DisplayContext,
	box layout.Box,
	state commentViewState,
	changeIDStyle, textStyle, dimmedStyle style.Style,
) {
	if box.R.Dx() <= 0 || box.R.Dy() <= 0 {
		return
	}
	fileNumber := 0
	path := "(no files)"
	if file := state.document.currentFile(); file != nil {
		fileNumber = state.document.file + 1
		path = file.Path
	}
	if state.document.presentation == filePresentation {
		path += " [full]"
	}
	description := "loading description…"
	if state.document.description != "" {
		description = state.document.description
	}

	changeID := state.document.changeID()
	dl.Text(box.R.Min.X, box.R.Min.Y, 0).
		Styled(path, dimmedStyle).
		Styled(" · ", dimmedStyle).
		Styled(fmt.Sprintf("file %d/%d", fileNumber, len(state.document.files)), dimmedStyle).
		Styled(" · ", dimmedStyle).
		Styled(fmt.Sprintf("%d comments", state.comments.countRevision(changeID)), dimmedStyle).
		Styled(" │ ", dimmedStyle).
		Styled(shortRevision(changeID), changeIDStyle).
		Styled(" · ", dimmedStyle).
		Styled(description, textStyle).
		Done()
}

func (r *commentRenderer) buildDisplayLines(
	state commentViewState,
	width int,
) ([]displayLine, int) {
	if !r.highlighterSourceSet || r.highlighterSourceVersion != state.sourceVersion {
		r.highlighter.resetSource()
		r.highlighterSourceVersion = state.sourceVersion
		r.highlighterSourceSet = true
		r.displayCache.valid = false
	}
	if state.editing {
		// Textarea contents and wrapping can change on every key press. Keeping the
		// short-lived editor path uncached avoids mirroring its internal state here.
		return r.buildDisplayLinesUncached(state, width)
	}
	key := displayLineCacheKey{
		document:       state.document,
		file:           state.document.currentFile(),
		comments:       state.comments,
		sourceVersion:  state.sourceVersion,
		commentVersion: state.comments.version,
		presentation:   state.document.presentation,
		loading:        state.document.loading,
		width:          width,
		scrollX:        state.scrollX,
		wrap:           state.wrap,
	}
	if r.displayCache.valid && r.displayCache.key == key {
		return r.displayCache.lines, r.displayCache.editorStart
	}
	lines, editorStart := r.buildDisplayLinesUncached(state, width)
	r.displayCache = displayLineCache{
		valid:       true,
		key:         key,
		lines:       lines,
		editorStart: editorStart,
	}
	return lines, editorStart
}

func (r *commentRenderer) buildDisplayLinesUncached(
	state commentViewState,
	width int,
) ([]displayLine, int) {
	if state.document.loading {
		return []displayLine{{Content: "Loading comment view...", SourceIndex: -1}}, -1
	}
	if state.document.err != nil {
		style := theme.DefaultPalette.Get("comment", "", "error", false)
		return []displayLine{{Content: style.Render(state.document.err.Error()), SourceIndex: -1}}, -1
	}
	file := state.document.currentFile()
	if file == nil {
		return []displayLine{{Content: "(no files)", SourceIndex: -1}}, -1
	}
	if state.document.presentation == filePresentation {
		if file.ContentErr != nil {
			style := theme.DefaultPalette.Get("comment", "", "error", false)
			return []displayLine{{Content: style.Render(file.ContentErr.Error()), SourceIndex: -1}}, -1
		}
		if !file.ContentLoaded {
			return []displayLine{{Content: "Loading complete file...", SourceIndex: -1}}, -1
		}
		return r.buildFileLines(state, *file, width)
	}
	return r.buildDiffLines(state, *file, width)
}

func (r *commentRenderer) buildDiffLines(
	state commentViewState,
	file fileItem,
	width int,
) ([]displayLine, int) {
	if file.Patch == nil || len(file.Patch.Lines) == 0 {
		text := theme.DefaultPalette.Get("comment", "", "dimmed", false).
			Render("(unchanged file; press v to view the complete file)")
		return []displayLine{{Content: text, SourceIndex: -1}}, -1
	}

	var lines []displayLine
	editorStart := -1
	_, selectedEnd := state.selectedRange()
	comments := state.comments.ForFile(state.document.changeID(), file.Path)
	for index, line := range file.Patch.Lines {
		backgroundRole := ""
		switch line.Kind {
		case lineAdded:
			backgroundRole = "added"
		case lineRemoved:
			backgroundRole = "deleted"
		}
		for _, rendered := range r.renderPatchLine(state, file.Path, line, width) {
			rendered.SourceIndex = index
			rendered.BackgroundRole = backgroundRole
			lines = append(lines, rendered)
		}
		for _, comment := range comments {
			if comment.NewLines.End > 0 && comment.NewLines.End == line.NewLine ||
				comment.NewLines.End == 0 && comment.OldLines.End == line.OldLine {
				lines = append(lines, r.renderComment(comment, width)...)
			}
		}
		if state.editing && index == selectedEnd {
			editorStart = len(lines)
			lines = append(lines, r.renderEditor(state.editor, width)...)
		}
	}
	return lines, editorStart
}

func (r *commentRenderer) buildFileLines(
	state commentViewState,
	file fileItem,
	width int,
) ([]displayLine, int) {
	var lines []displayLine
	editorStart := -1
	_, selectedEnd := state.selectedRange()
	comments := state.comments.ForFile(state.document.changeID(), file.Path)
	numberWidth := max(4, len(strconv.Itoa(len(file.Content))))
	prefixWidth := numberWidth + 3
	source := state.document.source()
	for index, content := range file.Content {
		highlighted := render.ExpandTabs(r.highlighter.render(file.Path, content))
		for row, content := range r.contentSegments(state, highlighted, width, prefixWidth) {
			leading := strings.Repeat(" ", numberWidth+1)
			if row == 0 {
				leading = fmt.Sprintf("%*d ", numberWidth, index+1)
			}
			lines = append(lines, displayLine{
				Prefix:      leading,
				Gutter:      "│",
				GutterX:     prefixWidth - 2,
				Content:     content,
				ContentX:    prefixWidth,
				SourceIndex: index,
			})
		}
		for _, comment := range comments {
			if source.commentLines(comment).End == index+1 {
				lines = append(lines, r.renderComment(comment, width)...)
			}
		}
		if state.editing && index == selectedEnd {
			editorStart = len(lines)
			lines = append(lines, r.renderEditor(state.editor, width)...)
		}
	}
	return lines, editorStart
}

func (r *commentRenderer) renderPatchLine(
	state commentViewState,
	path string,
	line patchLine,
	width int,
) []displayLine {
	lineNumber := theme.DefaultPalette.Get("comment", "", "dimmed", false)
	hunkStyle := theme.DefaultPalette.Get("comment", "", "title", false)
	metadataStyle := theme.DefaultPalette.Get("comment", "", "dimmed", false)
	addedStyle := theme.DefaultPalette.Get("", "", "added", false)
	deletedStyle := theme.DefaultPalette.Get("", "", "deleted", false)
	addedWord := diffBackgroundStyle(
		"added",
		diffChangedWordBackgroundBlendRatio,
	)
	deletedWord := diffBackgroundStyle(
		"deleted",
		diffChangedWordBackgroundBlendRatio,
	)

	oldNumber := ""
	newNumber := ""
	if line.OldLine > 0 {
		oldNumber = strconv.Itoa(line.OldLine)
	}
	if line.NewLine > 0 {
		newNumber = strconv.Itoa(line.NewLine)
	}
	gutterStyle := lineNumber
	switch line.Kind {
	case lineAdded:
		gutterStyle = lineNumber.Foreground(addedStyle.GetForeground())
	case lineRemoved:
		gutterStyle = lineNumber.Foreground(deletedStyle.GetForeground())
	}

	content := line.Content
	switch line.Kind {
	case lineHunk:
		content = hunkStyle.Render(content)
	case lineMetadata:
		content = metadataStyle.Render(content)
	case lineAdded:
		if line.PairContent != "" {
			content = r.highlighter.renderChanged(path, content, line.PairContent, addedWord)
		} else {
			content = r.highlighter.render(path, content)
		}
	case lineRemoved:
		if line.PairContent != "" {
			content = r.highlighter.renderChanged(path, content, line.PairContent, deletedWord)
		} else {
			content = r.highlighter.render(path, content)
		}
	default:
		content = r.highlighter.render(path, content)
	}
	content = render.ExpandTabs(content)

	segments := r.contentSegments(state, content, width, contentColumn)
	lines := make([]displayLine, 0, len(segments))
	for row, segment := range segments {
		numberPrefix := strings.Repeat(" ", contentColumn-2)
		if row == 0 {
			numberPrefix = fmt.Sprintf("%4s %4s ", oldNumber, newNumber)
		}
		lines = append(lines, displayLine{
			Prefix:      lineNumber.Render(numberPrefix),
			Gutter:      gutterStyle.Render("│"),
			GutterX:     contentColumn - 2,
			Content:     segment,
			ContentX:    contentColumn,
			SourceIndex: -1,
		})
	}
	return lines
}

func diffBackgroundStyle(role string, blendRatio float64) style.Style {
	foreground := theme.DefaultPalette.Get("", "", role, false).GetForeground()
	background := style.Style{}.Background(foreground)
	return theme.DefaultPalette.BlendBackgroundCustom(
		background,
		"comment",
		"",
		blendRatio,
	)
}

func (r *commentRenderer) contentSegments(
	state commentViewState,
	content string,
	width, prefixWidth int,
) []string {
	available := max(width-prefixWidth, 1)
	contentWidth := ansi.StringWidth(content)
	if !state.wrap {
		return []string{ansi.Cut(content, state.scrollX, state.scrollX+available)}
	}
	if contentWidth <= available {
		return []string{content}
	}
	var result []string
	for start := 0; start < contentWidth; start += available {
		result = append(result, ansi.Cut(content, start, min(start+available, contentWidth)))
	}
	return result
}

func drawRowSegment(
	dl *render.DisplayContext,
	rect layout.Rectangle,
	offset int,
	content string,
) {
	if content == "" || rect.Dx() <= 0 || offset < 0 || offset >= rect.Dx() {
		return
	}
	dl.AddDraw(
		layout.Rect(rect.Min.X+offset, rect.Min.Y, rect.Dx()-offset, 1),
		content,
		0,
		render.PreserveBackground(),
	)
}

func (r *commentRenderer) renderComment(
	comment Comment,
	width int,
) []displayLine {
	style := theme.DefaultPalette.Get("comment", "", "text", false)
	commentLines := strings.Split(comment.Text, "\n")
	result := make([]displayLine, 0, len(commentLines))
	for index, line := range commentLines {
		label := "comment: "
		if index > 0 {
			label = "         "
		}
		text := style.Render(label + line)
		available := max(width-contentColumn, 1)
		textWidth := ansi.StringWidth(text)
		if textWidth == 0 {
			result = append(result, displayLine{ContentX: contentColumn, SourceIndex: -1})
			continue
		}
		for start := 0; start < textWidth; start += available {
			result = append(result, displayLine{
				Content:     ansi.Cut(text, start, min(start+available, textWidth)),
				ContentX:    contentColumn,
				SourceIndex: -1,
			})
		}
	}
	return result
}

func (r *commentRenderer) renderEditor(
	editor *textarea.Model,
	_ int,
) []displayLine {
	view := strings.Split(strings.TrimRight(editor.View(), "\n"), "\n")
	result := make([]displayLine, 0, len(view))
	for _, line := range view {
		result = append(result, displayLine{
			Content:     line,
			ContentX:    contentColumn,
			SourceIndex: -1,
			Editor:      true,
		})
	}
	return result
}
