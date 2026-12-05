package render

import (
	"image"
	"sort"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/layout"
)

// DisplayContext holds all rendering operations for a frame.
// Operations are accumulated during the layout/render pass,
// then executed in order by batch and Z-index.
type DisplayContext struct {
	draws        []drawOp
	effects      []effectOp
	interactions []interactionOp
	cursor       frameCursor
	orderCounter int
	ops          []renderOp
	cell         uv.Cell
	// runs are emptied run slices of finished TextBuilders, for the next ones.
	runs [][]placedRun
}

// NewDisplayContext creates a new empty display context.
func NewDisplayContext() *DisplayContext {
	return &DisplayContext{
		draws:        make([]drawOp, 0, 16),
		effects:      make([]effectOp, 0, 8),
		interactions: make([]interactionOp, 0, 8),
	}
}

// Reset empties the context for the next frame, keeping the memory it has
// already grown to.
func (dl *DisplayContext) Reset() {
	clear(dl.draws)
	clear(dl.effects)
	clear(dl.interactions)
	clear(dl.ops)
	*dl = DisplayContext{
		draws:        dl.draws[:0],
		effects:      dl.effects[:0],
		interactions: dl.interactions[:0],
		ops:          dl.ops[:0],
	}
}

func (dl *DisplayContext) nextOrder() int {
	dl.orderCounter++
	return dl.orderCounter
}

// AddBackdrop swallows click/scroll input in a region.
func (dl *DisplayContext) AddBackdrop(rect layout.Rectangle, z int) {
	dl.AddInteraction(rect, nil, InteractionClick|InteractionScroll, z)
}

// AddDraw draws content, an ANSI string, into rect.
func (dl *DisplayContext) AddDraw(rect layout.Rectangle, content string, z int, opts ...DrawOption) {
	var options drawOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	dl.addDraw(rect, content, z, options)
}

func (dl *DisplayContext) addDraw(rect layout.Rectangle, content string, z int, options drawOptions) {
	dl.draws = append(dl.draws, drawOp{
		Rect:    rect,
		Content: content,
		Z:       z,
		Options: options,
		order:   dl.nextOrder(),
	})
}

// addCells draws text, which has no escape sequences or newlines, into rect
// with style, without building and parsing an ANSI string.
func (dl *DisplayContext) addCells(rect layout.Rectangle, text string, style uv.Style, z int, options drawOptions) {
	dl.draws = append(dl.draws, drawOp{
		drawCmd: drawCmd{Rect: rect, Content: text, Z: z, Plain: true, Style: style, Options: options},
		order:   dl.nextOrder(),
	})
}

// AddBuffer draws the cells of buf, from its point from on, into rect.
func (dl *DisplayContext) AddBuffer(rect layout.Rectangle, buf uv.Screen, from image.Point, z int, opts ...DrawOption) {
	var options drawOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	dl.draws = append(dl.draws, drawOp{
		drawCmd: drawCmd{Rect: rect, Z: z, Options: options, Buffer: buf, From: from},
		order:   dl.nextOrder(),
	})
}

// AddFill fills a rectangle with the provided rune and style.
func (dl *DisplayContext) AddFill(rect layout.Rectangle, ch rune, s style.Style, z int) {
	if rect.Dx() <= 0 || rect.Dy() <= 0 {
		return
	}
	dl.addEffect(fillEffect{
		Rect:  rect,
		Char:  ch,
		Style: s.UV(),
		Z:     z,
	})
}

// addEffect adds an effect to the display context.
func (dl *DisplayContext) addEffect(effect cellEffect) {
	dl.effects = append(dl.effects, effectOp{
		effect: effect,
		order:  dl.nextOrder(),
		z:      effect.GetZ(),
	})
}

// AddDim dims the content of rect.
func (dl *DisplayContext) AddDim(rect layout.Rectangle, z int) {
	dl.addEffect(dimEffect{Rect: rect, Z: z})
}

// AddHighlight gives the cells of rect that have no background the background of s.
func (dl *DisplayContext) AddHighlight(rect layout.Rectangle, s style.Style, z int) {
	dl.addEffect(highlightEffect{Rect: rect, Style: s, Z: z})
}

// AddPaint is AddHighlight that also replaces backgrounds the cells already have.
func (dl *DisplayContext) AddPaint(rect layout.Rectangle, s style.Style, z int) {
	dl.addEffect(highlightEffect{Rect: rect, Style: s, Z: z, Force: true})
}

// AddAttributes adds the text attributes of s to the cells of rect.
func (dl *DisplayContext) AddAttributes(rect layout.Rectangle, s style.Style, z int) {
	dl.addEffect(attributesEffect{Rect: rect, Style: s, Z: z})
}

// AddTransform replaces each cell in rect, once everything below z is drawn,
// with what transform returns for it; nil leaves the cell as it is. The
// placeholders behind wide cells are skipped.
func (dl *DisplayContext) AddTransform(rect layout.Rectangle, transform func(*uv.Cell) *uv.Cell, z int) {
	dl.addEffect(transformEffect{Rect: rect, Transform: transform, Z: z})
}

// AddInteraction makes rect send msg on the input typ.
func (dl *DisplayContext) AddInteraction(rect layout.Rectangle, msg tea.Msg, typ InteractionType, z int) {
	dl.interactions = append(dl.interactions, interactionOp{
		Rect:  rect,
		Msg:   msg,
		Type:  typ,
		Z:     z,
		order: dl.nextOrder(),
	})
}

// AddInteractionFn adds an interaction whose message is computed from the mouse event.
func (dl *DisplayContext) AddInteractionFn(rect layout.Rectangle, fn func(tea.MouseMsg) tea.Msg, typ InteractionType, z int) {
	dl.interactions = append(dl.interactions, interactionOp{
		Rect:  rect,
		MsgFn: fn,
		Type:  typ,
		Z:     z,
		order: dl.nextOrder(),
	})
}

// frameCursor is the cursor chosen so far in a frame and what it was drawn with.
type frameCursor struct {
	tea.Cursor
	z       int
	passive bool
	set     bool
}

// SetCursorAt offers a cursor, offset to an absolute position, drawn at z.
// The topmost one wins, and the last one on a tie.
func (dl *DisplayContext) SetCursorAt(cursor *tea.Cursor, x, y, z int) {
	dl.setCursor(cursor, x, y, z, false)
}

// SetPassiveCursorAt offers a cursor that shows only when no SetCursorAt
// cursor is offered, so a navigation cursor never takes over an input's
// cursor. Among passive ones the topmost wins, and the first one on a tie.
func (dl *DisplayContext) SetPassiveCursorAt(cursor *tea.Cursor, x, y, z int) {
	dl.setCursor(cursor, x, y, z, true)
}

func (dl *DisplayContext) setCursor(cursor *tea.Cursor, x, y, z int, passive bool) {
	if cursor == nil {
		return
	}
	if cur := dl.cursor; cur.set {
		if passive && (!cur.passive || z <= cur.z) {
			return
		}
		if !passive && !cur.passive && z < cur.z {
			return
		}
	}
	dl.cursor = frameCursor{Cursor: *cursor, z: z, passive: passive, set: true}
	dl.cursor.Position.X += x
	dl.cursor.Position.Y += y
}

// Cursor returns the real terminal cursor for the current frame.
func (dl *DisplayContext) Cursor() *tea.Cursor {
	if !dl.cursor.set {
		return nil
	}
	cursorCopy := dl.cursor.Cursor
	return &cursorCopy
}

// Render executes all operations in the display context to the given screen.
// Order of execution:
// 1. Draws sorted by Z-index (low to high)
// 2. Effects sorted by Z-index (low to high)
func (dl *DisplayContext) Render(buf uv.Screen) {
	if len(dl.draws) == 0 && len(dl.effects) == 0 {
		return
	}

	ops := dl.ops[:0]
	for i, op := range dl.draws {
		ops = append(ops, renderOp{z: op.Z, order: op.order, index: i, isDraw: true})
	}
	for i, op := range dl.effects {
		ops = append(ops, renderOp{z: op.z, order: op.order, index: i})
	}

	sort.SliceStable(ops, func(i, j int) bool {
		if ops[i].z != ops[j].z {
			return ops[i].z < ops[j].z
		}
		return ops[i].order < ops[j].order
	})
	dl.ops = ops

	for _, op := range ops {
		if !op.isDraw {
			dl.effects[op.index].effect.Apply(buf)
			continue
		}
		draw := &dl.draws[op.index].drawCmd
		switch {
		case draw.Buffer != nil:
			drawBuffer(buf, draw.Buffer, draw.Rect, draw.From, draw.Options.PreserveBackground)
		case draw.Plain:
			drawCells(buf, draw.Rect, draw.Content, &draw.Style, &dl.cell, draw.Options.PreserveBackground)
		case !draw.Options.PreserveBackground:
			uv.NewStyledString(draw.Content).Draw(buf, draw.Rect)
		default:
			tmp := NewScreenBuffer(draw.Rect.Dx(), draw.Rect.Dy())
			uv.NewStyledString(draw.Content).Draw(tmp, layout.Rect(0, 0, draw.Rect.Dx(), draw.Rect.Dy()))
			drawBuffer(buf, tmp, draw.Rect, image.Point{}, true)
		}
	}
}

// RenderToString is a convenience method that renders to a new buffer
// and returns the final string output.
func (dl *DisplayContext) RenderToString(width, height int) string {
	buf := NewScreenBuffer(width, height)
	dl.Render(buf)
	return buf.Render()
}

type drawOp struct {
	drawCmd
	order int
}

type effectOp struct {
	effect cellEffect
	order  int
	z      int
}

type interactionOp struct {
	interactionRegion
	order int
}

// renderOp places a draw or an effect, by its index, in drawing order.
type renderOp struct {
	z, order, index int
	isDraw          bool
}

// ProcessMouseEvent routes a mouse event through the registered interactions.
func (dl *DisplayContext) ProcessMouseEvent(msg tea.MouseMsg) (tea.Msg, bool) {
	switch msg.(type) {
	case tea.MouseClickMsg, tea.MouseWheelMsg:
	default:
		return nil, false
	}

	sorted := make([]interactionOp, len(dl.interactions))
	copy(sorted, dl.interactions)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Z != sorted[j].Z {
			return sorted[i].Z > sorted[j].Z
		}
		return sorted[i].order < sorted[j].order
	})

	return processMouseEvent(sorted, msg)
}

// AddChild draws child, which was drawn at the origin, into rect, showing it
// from its point from on. Its interactions and cursor move with it and are
// kept only where they fall inside rect.
func (dl *DisplayContext) AddChild(child *DisplayContext, rect layout.Rectangle, from image.Point, z int) {
	width, height := rect.Dx(), rect.Dy()
	if width <= 0 || height <= 0 {
		return
	}
	shift := layout.Pos(rect.Min.X-from.X, rect.Min.Y-from.Y)
	for _, op := range child.interactions {
		op.Rect = op.Rect.Add(shift).Intersect(rect)
		if op.Rect.Empty() {
			continue
		}
		op.order = dl.nextOrder()
		dl.interactions = append(dl.interactions, op)
	}
	if c := child.Cursor(); c != nil && image.Pt(c.Position.X+shift.X, c.Position.Y+shift.Y).In(rect) {
		dl.SetPassiveCursorAt(c, shift.X, shift.Y, z)
	}
	buf := NewScreenBuffer(from.X+width, from.Y+height)
	child.Render(buf)
	dl.AddBuffer(rect, buf, from, z)
}
