package revisions

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/parser"
	"github.com/idursun/jjui/internal/screen"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/render"
)

// DisplayContextRenderer renders the revisions list using the DisplayContext approach
type DisplayContextRenderer struct {
	listRenderer  *render.ListRenderer
	textStyle     lipgloss.Style
	dimmedStyle   lipgloss.Style
	selectedStyle lipgloss.Style
	matchedStyle  lipgloss.Style
	objectStyle   lipgloss.Style
	checkedStyle  lipgloss.Style
	// The cell styles of textStyle, selectedStyle and matchedStyle.
	textCell       render.CellStyle
	selectedCell   render.CellStyle
	matchedCell    render.CellStyle
	selectionFocus bool
	// focusedObject is drawn as the terminal cursor on the selected row.
	focusedObject *textObject
	checked       []checkedObject
	objects       []textObject
}

// itemRenderer is a helper for rendering individual revision items
type itemRenderer struct {
	renderer        *DisplayContextRenderer
	dl              *render.DisplayContext
	row             parser.Row
	isHighlighted   bool
	op              operations.Operation
	segmentRenderer operations.SegmentRenderer
	SearchText      string
}

// getSegmentStyleForLine returns the style for a segment, considering whether the line is highlightable.
// Only lines with the Highlightable flag should get the selected style when the row is selected.
func (ir *itemRenderer) getSegmentStyleForLine(segment screen.Segment, lineIsHighlightable bool) lipgloss.Style {
	style := segment.Style
	if ir.isHighlighted && lineIsHighlightable {
		style = style.Inherit(ir.renderer.selectedStyle)
	} else {
		style = style.Inherit(ir.renderer.textStyle)
	}
	return style
}

// getSegmentCellForLine is getSegmentStyleForLine as a cell style.
func (ir *itemRenderer) getSegmentCellForLine(segment *screen.Segment, lineIsHighlightable bool) render.CellStyle {
	cell := render.ParsedCellStyle(segment.Cell)
	if ir.isHighlighted && lineIsHighlightable {
		return cell.Inherit(ir.renderer.selectedCell)
	}
	return cell.Inherit(ir.renderer.textCell)
}

// renderSegmentForLine renders a segment considering whether the line is highlightable.
// offset is the segment's byte position within the line that matches refer to.
func (ir *itemRenderer) renderSegmentForLine(tb *render.TextBuilder, segment *screen.Segment, lineIsHighlightable bool, offset int, matches [][2]int) {
	baseCell := ir.getSegmentCellForLine(segment, lineIsHighlightable)
	if len(matches) == 0 {
		writeCells(tb, segment.Text, baseCell, func() lipgloss.Style { return ir.getSegmentStyleForLine(*segment, lineIsHighlightable) })
		return
	}

	matchCell := baseCell.Inherit(ir.renderer.matchedCell)
	common.SplitByRanges(segment.Text, offset, matches, func(piece string, matched bool) {
		if matched {
			writeCells(tb, piece, matchCell, func() lipgloss.Style {
				return ir.getSegmentStyleForLine(*segment, lineIsHighlightable).Inherit(ir.renderer.matchedStyle)
			})
		} else {
			writeCells(tb, piece, baseCell, func() lipgloss.Style { return ir.getSegmentStyleForLine(*segment, lineIsHighlightable) })
		}
	})
}

// writeCells writes text in a cell style, or in the lipgloss style where
// lipgloss would draw it differently.
func writeCells(tb *render.TextBuilder, text string, cell render.CellStyle, style func() lipgloss.Style) {
	if cell.NeedsLipgloss() {
		tb.Styled(text, style())
		return
	}
	tb.StyledCells(text, cell.Style)
}

// NewDisplayContextRenderer creates a new DisplayContext-based renderer
func NewDisplayContextRenderer() *DisplayContextRenderer {
	return &DisplayContextRenderer{
		listRenderer:   render.NewListRenderer(newViewportScrollMsg),
		selectionFocus: true,
	}
}

func (r *DisplayContextRenderer) SetSelectionFocused(focused bool) {
	r.selectionFocus = focused
}

// Render renders the revisions list to a DisplayContext
func (r *DisplayContextRenderer) Render(
	dl *render.DisplayContext,
	items []parser.Row,
	cursor int,
	viewRect layout.Box,
	operation operations.Operation,
	segmentRenderer operations.SegmentRenderer,
	isOverlay bool,
	quickSearch string,
	ensureCursorVisible bool,
) {
	if len(items) == 0 {
		return
	}

	// Measure function - calculates height for each item
	measure := func(index int) int {
		item := items[index]
		isSelected := index == cursor && r.selectionFocus
		return r.calculateItemHeight(item, isSelected, operation, viewRect.R.Dx())
	}

	// Render function - renders each visible item
	renderItem := func(dl *render.DisplayContext, index int, rect layout.Rectangle) {
		item := items[index]
		isSelected := index == cursor && r.selectionFocus

		// Render the item content
		r.renderItemToDisplayContext(dl, index, item, rect, isSelected, operation, segmentRenderer, quickSearch)
	}

	// Click message factory
	clickMsg := func(index int, mouse tea.Mouse) render.ClickMessage {
		return ItemClickedMsg{
			Index: index,
			Ctrl:  mouse.Mod&tea.ModCtrl != 0,
			Alt:   mouse.Mod&tea.ModAlt != 0,
		}
	}

	if operation != nil && cursor >= 0 && cursor < len(items) && viewRect.R.Dy() > 0 {
		item := items[cursor]
		if item.Commit != nil {
			contentWidth := r.itemContentWidth(item, viewRect.R.Dx())
			embeddedHeight := operation.BlockHeight(item.Commit, operations.SlotAfter, contentWidth)
			embeddedOffset := 0
			pinRow := false
			beforeHeight := r.beforeHeight(operation, item, viewRect.R.Dx())

			if embeddedHeight > 0 {
				// Bias the viewport upward so embedded after-views get useful space.
				embeddedOffset = beforeHeight + len(item.Lines)
				for i, line := range item.Lines {
					if line.Flags&parser.Elided == parser.Elided {
						embeddedOffset = beforeHeight + i
						break
					}
				}
			} else if embeddedHeight = operation.BlockHeight(item.Commit, operations.SlotOverDescription, contentWidth); embeddedHeight > 0 {
				// Bias the viewport upward for inline description editors too.
				// Keep the row pinned after wheel scrolling so the embedded view gets the visible height.
				pinRow = true
				embeddedOffset = beforeHeight + len(item.Lines)
				for i, line := range item.Lines {
					if isDescriptionLine(line) {
						embeddedOffset = beforeHeight + i
						break
					}
				}
			}

			if embeddedHeight > 0 {
				cursorStart := 0
				totalLines := 0
				for i := range items {
					if i == cursor {
						cursorStart = totalLines
					}
					totalLines += measure(i)
				}

				viewHeight := viewRect.R.Dy()
				desiredHeight := min(embeddedHeight, max(viewHeight-embeddedOffset, 0))
				if desiredHeight > 0 {
					currentStart := render.ClampStartLine(r.listRenderer.StartLine, viewHeight, totalLines)
					if currentStart <= cursorStart || pinRow {
						embeddedStart := cursorStart + embeddedOffset
						start := max(currentStart, embeddedStart+desiredHeight-viewHeight)
						// Keep the selected revision visible while embedded models scroll internally.
						r.listRenderer.StartLine = render.ClampStartLine(min(start, cursorStart), viewHeight, totalLines)
						ensureCursorVisible = false
					}
				}
			}
		}
	}

	// Scroll the log sideways when the focused object ends past the right edge.
	xOffset := 0
	if cursor >= 0 && cursor < len(items) && r.selectionFocus {
		if start, end, ok := r.focusedObjectColumns(items[cursor], operation, segmentRenderer, quickSearch); ok && end > viewRect.R.Dx() {
			xOffset = min(start, end-viewRect.R.Dx())
		}
	}
	target, targetRect := dl, viewRect
	if xOffset > 0 {
		target = render.NewDisplayContext()
		targetRect = layout.NewBox(layout.Rect(0, 0, viewRect.R.Dx()+xOffset, viewRect.R.Dy()))
	}

	// Use the generic list renderer
	r.listRenderer.Render(
		target,
		targetRect,
		len(items),
		cursor,
		ensureCursorVisible,
		measure,
		renderItem,
		clickMsg,
	)

	// Register scroll only when no overlay operation is active
	if !isOverlay {
		r.listRenderer.RegisterScroll(target, targetRect)
	}
	if xOffset > 0 {
		dl.AddScrolled(target, viewRect.R, xOffset, 0)
	}
}

// focusedObjectColumns reports where the focused object is drawn on the selected row, relative to the row.
func (r *DisplayContextRenderer) focusedObjectColumns(
	item parser.Row,
	operation operations.Operation,
	segmentRenderer operations.SegmentRenderer,
	quickSearch string,
) (int, int, bool) {
	o := r.focusedObject
	if o == nil || o.Kind == textObjectNode || o.line < 0 || o.line >= len(item.Lines) {
		return 0, 0, false
	}
	scratch := render.NewDisplayContext()
	ir := itemRenderer{
		renderer:        r,
		dl:              scratch,
		row:             item,
		isHighlighted:   true,
		op:              operation,
		segmentRenderer: segmentRenderer,
		SearchText:      quickSearch,
	}
	columns := ir.renderLine(scratch.Text(0, 0, 0), item.Lines[o.line])
	start := screenColumn(columns, o.x)
	return start, start + o.width, true
}

// calculateItemHeight calculates the height of an item in lines
func (r *DisplayContextRenderer) calculateItemHeight(
	item parser.Row,
	isSelected bool,
	operation operations.Operation,
	viewWidth int,
) int {
	// Base height from the item's lines
	height := len(item.Lines)

	height += r.beforeHeight(operation, item, viewWidth)

	// Add operation height if item is selected and operation exists
	if isSelected && operation != nil && item.Commit != nil {
		contentWidth := r.itemContentWidth(item, viewWidth)

		overlayHeight := operation.BlockHeight(item.Commit, operations.SlotOverDescription, contentWidth)
		if overlayHeight > 0 {
			descriptionLines := 0
			for _, line := range item.Lines {
				if isDescriptionLine(line) {
					descriptionLines++
				}
			}
			height = height - descriptionLines + overlayHeight
		}

		height += operation.BlockHeight(item.Commit, operations.SlotAfter, contentWidth)
	}

	return height
}

// renderItemToDisplayContext renders a single item to the DisplayContext
func (r *DisplayContextRenderer) renderItemToDisplayContext(
	dl *render.DisplayContext,
	index int,
	item parser.Row,
	rect layout.Rectangle,
	isSelected bool,
	operation operations.Operation,
	segmentRenderer operations.SegmentRenderer,
	quickSearch string,
) {
	y := rect.Min.Y

	// Create an item renderer for this item
	ir := itemRenderer{
		renderer:        r,
		dl:              dl,
		row:             item,
		isHighlighted:   isSelected,
		op:              operation,
		segmentRenderer: segmentRenderer,
		SearchText:      quickSearch,
	}

	if height := r.beforeHeight(operation, item, rect.Dx()); height > 0 {
		y += r.renderBlock(dl, operation, item.Commit, operations.SlotBefore, beforeGutter(item), rect, y, height)
	}

	// If we render an "after" operation (e.g. details) we defer elided markers so
	// the operation can be inserted before elided markers (keeping them "between" commits).
	afterHeight := 0
	if isSelected && operation != nil && item.Commit != nil {
		afterHeight = operation.BlockHeight(item.Commit, operations.SlotAfter, r.itemContentWidth(item, rect.Dx()))
	}
	insertAfterBeforeElided := afterHeight > 0

	renderAfter := func() {
		if afterHeight == 0 || item.Commit.IsRoot() {
			return
		}
		y += r.renderBlock(dl, operation, item.Commit, operations.SlotAfter, item.Extend(), rect, y, afterHeight)
	}

	var objects []textObject
	if item.Commit != nil {
		r.objects = textObjectsForRowInto(r.objects, item)
		objects = r.objects
	}

	// Render main lines
	descriptionRendered := false
	afterRendered := false

	for i := 0; i < len(item.Lines); i++ {
		line := item.Lines[i]

		// If an "after" operation is active, render it before the first elided marker
		// line so that elided markers stay visually between revisions.
		if insertAfterBeforeElided && !afterRendered && line.Flags&parser.Elided == parser.Elided {
			renderAfter()
			afterRendered = true
		}

		// Handle description overlay
		if !descriptionRendered && isDescriptionLine(line) && isSelected && operation != nil {

			// Calculate gutter width using extended gutter for consistency
			// (same approach as RenderPositionAfter)
			contentRect, extended, gutterWidth := r.itemContentRect(item, rect, y)
			if height, rendered := r.renderDescriptionOverlay(dl, operation, item, line.Gutter, contentRect, extended, gutterWidth); rendered {
				dl.AddHighlight(layout.Rect(rect.Min.X, y, rect.Dx(), height), r.selectedStyle, 1)

				// Render gutters for each line
				for j := range height {
					gutter := line.Gutter
					if j > 0 {
						gutter = extended
					}
					gutterContent := r.renderGutter(gutter)
					gutterRect := layout.Rect(rect.Min.X, y+j, gutterWidth, 1)
					dl.AddDraw(gutterRect, gutterContent, 0)
				}
				y += height
				descriptionRendered = true

				// Skip remaining description lines
				for i < len(item.Lines) && isDescriptionLine(item.Lines[i]) {
					i++
				}
				i-- // Adjust because loop will increment
				continue
			}
		}

		// Render normal line
		if y >= rect.Max.Y {
			break
		}

		lineRect := layout.Rect(rect.Min.X, y, rect.Dx(), 1)
		fillStyle := r.textStyle
		if isSelected && line.Flags&parser.Highlightable == parser.Highlightable {
			fillStyle = r.selectedStyle
		}
		dl.AddFill(lineRect, ' ', fillStyle, 0)
		if isSelected && line.Flags&parser.Highlightable == parser.Highlightable {
			dl.AddHighlight(lineRect, r.selectedStyle, 1)
		}
		tb := dl.Text(lineRect.Min.X, lineRect.Min.Y, 0)
		columns := ir.renderLine(tb, line)
		tb.Done()
		for _, o := range objects {
			if o.line == i && o.width > 0 {
				objectRect := layout.Rect(lineRect.Min.X+screenColumn(columns, o.x), lineRect.Min.Y, o.width, 1)
				// A click focuses the object; ctrl and alt clicks keep their meaning for the row.
				dl.AddInteractionFn(objectRect, func(msg tea.MouseMsg) tea.Msg {
					mouse := msg.Mouse()
					if mouse.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
						return ItemClickedMsg{Index: index, Ctrl: mouse.Mod&tea.ModCtrl != 0, Alt: mouse.Mod&tea.ModAlt != 0}
					}
					return ObjectClickedMsg{Index: index, Kind: o.Kind, ObjectIndex: o.Index}
				}, render.InteractionClick, 1)
				if key, ok := checkedObjectFor(o, item.Commit); ok && slices.Contains(r.checked, key) {
					dl.AddPaint(objectRect, r.checkedStyle, 2)
					dl.AddAttributes(objectRect, r.checkedStyle, 2)
				}
			}
		}
		if isSelected && r.focusedObject != nil && r.focusedObject.line == i {
			objectX := lineRect.Min.X + screenColumn(columns, r.focusedObject.x)
			dl.SetPassiveCursorAt(textObjectCursor(), objectX, lineRect.Min.Y)
			if r.focusedObject.Kind != textObjectNode {
				objectRect := layout.Rect(objectX, lineRect.Min.Y, r.focusedObject.width, 1)
				dl.AddAttributes(objectRect, r.objectStyle, 2)
			}
		}
		y++
	}

	// If we have a description overlay but haven't rendered it yet after looping through all commit lines,
	// render it now. This handles the case where description is inline (no separate description line).
	if !descriptionRendered && y < rect.Max.Y && isSelected && operation != nil {
		contentRect, extended, gutterWidth := r.itemContentRect(item, rect, y)
		if height, rendered := r.renderDescriptionOverlay(dl, operation, item, extended, contentRect, extended, gutterWidth); rendered {
			dl.AddHighlight(layout.Rect(rect.Min.X, y, rect.Dx(), height), r.selectedStyle, 1)

			// Render gutters for each line
			for j := range height {
				gutterContent := r.renderGutter(extended)
				gutterRect := layout.Rect(rect.Min.X, y+j, gutterWidth, 1)
				dl.AddDraw(gutterRect, gutterContent, 0)
			}
			y += height
		}
	}

	// Render operation after section if it wasn't already inserted before elided markers.
	if !afterRendered {
		renderAfter()
	}
}

func (r *DisplayContextRenderer) itemContentRect(
	item parser.Row,
	rect layout.Rectangle,
	y int,
) (layout.Rectangle, parser.GraphGutter, int) {
	extended := item.Extend()
	gutterWidth := 0
	for _, segment := range extended.Segments {
		gutterWidth += render.StringWidth(segment.Text)
	}
	return layout.Rect(rect.Min.X+gutterWidth, y, rect.Dx()-gutterWidth, rect.Max.Y-y), extended, gutterWidth
}

func (r *DisplayContextRenderer) itemContentWidth(item parser.Row, width int) int {
	contentRect, _, _ := r.itemContentRect(item, layout.Rect(0, 0, width, 1), 0)
	return contentRect.Dx()
}

// isDescriptionLine is a description line below the revision line; a
// description on the revision line itself is overlaid after the row instead.
func isDescriptionLine(line *parser.GraphRowLine) bool {
	return line.Flags&parser.Description == parser.Description && line.Flags&parser.Revision != parser.Revision
}

// beforeGutter is the graph gutter continuing from the row above, which the
// lines before a row sit under.
func beforeGutter(item parser.Row) parser.GraphGutter {
	if item.Previous == nil {
		return parser.GraphGutter{}
	}
	return item.Previous.Extend()
}

func gutterWidth(gutter parser.GraphGutter) int {
	width := 0
	for _, segment := range gutter.Segments {
		width += render.StringWidth(segment.Text)
	}
	return width
}

func (r *DisplayContextRenderer) beforeHeight(operation operations.Operation, item parser.Row, width int) int {
	if operation == nil || item.Commit == nil {
		return 0
	}
	gutter := 0
	if item.Previous != nil {
		gutter = item.Previous.ExtendWidth()
	}
	return operation.BlockHeight(item.Commit, operations.SlotBefore, width-gutter)
}

// renderBlock draws the gutter and background of a slot's lines from y and lets
// the operation draw beside them, returning the lines used.
func (r *DisplayContextRenderer) renderBlock(
	dl *render.DisplayContext,
	operation operations.Operation,
	commit *jj.Commit,
	slot operations.Slot,
	gutter parser.GraphGutter,
	rect layout.Rectangle,
	y int,
	height int,
) int {
	height = min(height, rect.Max.Y-y)
	if height <= 0 {
		return 0
	}
	width := gutterWidth(gutter)
	gutterContent := r.renderGutter(gutter)
	for i := range height {
		dl.AddFill(layout.Rect(rect.Min.X, y+i, rect.Dx(), 1), ' ', r.textStyle, 0)
		dl.AddDraw(layout.Rect(rect.Min.X, y+i, width, 1), gutterContent, 0)
	}
	operation.RenderBlock(dl, commit, slot, layout.Rect(rect.Min.X+width, y, rect.Dx()-width, height))
	return height
}

func (r *DisplayContextRenderer) renderDescriptionOverlay(
	dl *render.DisplayContext,
	operation operations.Operation,
	item parser.Row,
	firstGutter parser.GraphGutter,
	contentRect layout.Rectangle,
	extended parser.GraphGutter,
	gutterWidth int,
) (int, bool) {
	height := min(operation.BlockHeight(item.Commit, operations.SlotOverDescription, contentRect.Dx()), contentRect.Dy())
	if height <= 0 {
		return 0, false
	}
	operation.RenderBlock(dl, item.Commit, operations.SlotOverDescription, layout.Rect(contentRect.Min.X, contentRect.Min.Y, contentRect.Dx(), height))

	for j := range height {
		gutter := firstGutter
		if j > 0 {
			gutter = extended
		}
		gutterContent := r.renderGutter(gutter)
		gutterRect := layout.Rect(contentRect.Min.X-gutterWidth, contentRect.Min.Y+j, gutterWidth, 1)
		dl.AddDraw(gutterRect, gutterContent, 0)
	}
	return height, true
}

// segmentColumn is where a segment of the line, at column raw of the jj
// output, starts on screen. Operation text inserted into the line moves the segments after them.
type segmentColumn struct {
	raw, screen int
}

// screenColumn maps a column of the jj output to the column it is drawn at.
func screenColumn(columns []segmentColumn, raw int) int {
	screen := raw
	for _, c := range columns {
		if c.raw > raw {
			break
		}
		screen = c.screen + raw - c.raw
	}
	return screen
}

// renderLine writes a line into a TextBuilder (helper for itemRenderer) and
// returns where its segments landed.
func (ir *itemRenderer) renderLine(tb *render.TextBuilder, line *parser.GraphRowLine) []segmentColumn {
	currentX := 0
	rawX := 0
	var columns []segmentColumn
	write := func(content string) {
		tb.Write(content)
		currentX += render.StringWidth(content)
	}
	writeStyled := func(content string, style lipgloss.Style) {
		tb.Styled(content, style)
		currentX += render.StringWidth(content)
	}

	// Only highlight lines with the Highlightable flag
	lineIsHighlightable := line.Flags&parser.Highlightable == parser.Highlightable

	// Render gutter (no tracer support for now)
	for _, segment := range line.Gutter.Segments {
		columns = append(columns, segmentColumn{raw: rawX, screen: currentX})
		rawX += render.StringWidth(segment.Text)
		cell := render.ParsedCellStyle(segment.Cell).Inherit(ir.renderer.textCell)
		writeCells(tb, segment.Text, cell, func() lipgloss.Style { return segment.Style.Inherit(ir.renderer.textStyle) })
		currentX += render.StringWidth(segment.Text)
	}

	// writeWith lets an operation write into the line and keeps currentX in step.
	writeWith := func(draw func()) {
		before, _ := tb.Measure()
		draw()
		after, _ := tb.Measure()
		currentX += after - before
	}
	isRevisionLine := line.Flags&parser.Revision == parser.Revision && ir.op != nil && ir.row.Commit != nil
	if isRevisionLine {
		writeWith(func() { ir.op.RenderInline(tb, ir.row.Commit, operations.AnchorBeforeChangeId) })
	}

	// Render segments
	hasBeforeCommitID := false
	if isRevisionLine {
		// Never drawn: Done is not called, so it can share the frame's context.
		probe := ir.dl.Text(0, 0, 0)
		ir.op.RenderInline(probe, ir.row.Commit, operations.AnchorBeforeCommitId)
		width, _ := probe.Measure()
		hasBeforeCommitID = width > 0
	}
	writeBeforeCommitID := func() {
		writeWith(func() { ir.op.RenderInline(tb, ir.row.Commit, operations.AnchorBeforeCommitId) })
	}

	// A flag to track whether beforeCommitID was successfully inserted
	// it prevents double-rendering of input (bookmark)
	// and enables the fallback: when user's custom jj `template-aliases` has
	// no CommitID, it inserts to the end of the line
	beforeCommitIDRendered := false
	var matches [][2]int
	if ir.SearchText != "" {
		var lineText strings.Builder
		for _, segment := range line.Segments {
			lineText.WriteString(segment.Text)
		}
		matches = common.MatchRanges(lineText.String(), ir.SearchText)
	}
	offset := 0
	for _, segment := range line.Segments {
		segmentOffset := offset
		offset += len(segment.Text)
		if hasBeforeCommitID && !beforeCommitIDRendered && segment.HasLabel("commit_id") {
			writeBeforeCommitID()
			beforeCommitIDRendered = true
		}
		columns = append(columns, segmentColumn{raw: rawX, screen: currentX})
		rawX += render.StringWidth(segment.Text)

		if ir.segmentRenderer != nil {
			style := ir.getSegmentStyleForLine(*segment, lineIsHighlightable)
			rendered := false
			writeWith(func() { rendered = ir.segmentRenderer.RenderSegment(tb, style, segment, ir.row) })
			if rendered {
				continue
			}
		}
		ir.renderSegmentForLine(tb, segment, lineIsHighlightable, segmentOffset, matches)
		currentX += render.StringWidth(segment.Text)
	}
	if hasBeforeCommitID && !beforeCommitIDRendered {
		write(" ")
		writeBeforeCommitID()
	}

	// Add affected marker
	if line.Flags&parser.Revision == parser.Revision && ir.row.IsAffected {
		writeStyled(" (affected by last operation)", ir.renderer.dimmedStyle)
	}
	return columns
}

// renderGutter renders just the gutter portion (for embedded operations)
func (r *DisplayContextRenderer) renderGutter(gutter parser.GraphGutter) string {
	var result strings.Builder
	for _, segment := range gutter.Segments {
		style := segment.Style.Inherit(r.textStyle)
		result.WriteString(style.Render(segment.Text))
	}
	return result.String()
}

// GetScrollOffset returns the current scroll offset
func (r *DisplayContextRenderer) GetScrollOffset() int {
	return r.listRenderer.GetScrollOffset()
}

// SetScrollOffset sets the scroll offset
func (r *DisplayContextRenderer) SetScrollOffset(offset int) {
	r.listRenderer.SetScrollOffset(offset)
}

// GetFirstRowIndex returns the first visible row index.
func (r *DisplayContextRenderer) GetFirstRowIndex() int {
	return r.listRenderer.GetFirstRowIndex()
}

// GetLastRowIndex returns the last visible row index (inclusive).
func (r *DisplayContextRenderer) GetLastRowIndex() int {
	return r.listRenderer.GetLastRowIndex()
}
