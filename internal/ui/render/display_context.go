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
	cursor       *tea.Cursor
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

// AddDraw adds a Draw to the display context.
func (dl *DisplayContext) AddDraw(rect layout.Rectangle, content string, z int, opts ...DrawOption) {
	var options DrawOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	dl.draws = append(dl.draws, drawOp{
		Rect:    rect,
		Content: content,
		Z:       z,
		Options: options,
		order:   dl.nextOrder(),
	})
}

// AddCells draws text, which has no escape sequences or newlines, into rect
// with style, without building and parsing an ANSI string.
func (dl *DisplayContext) AddCells(rect layout.Rectangle, text string, style uv.Style, z int) {
	dl.draws = append(dl.draws, drawOp{
		Draw:  Draw{Rect: rect, Content: text, Z: z, Plain: true, Style: style},
		order: dl.nextOrder(),
	})
}

// AddBuffer draws the cells of buf, from its point from on, into rect.
func (dl *DisplayContext) AddBuffer(rect layout.Rectangle, buf uv.Screen, from image.Point, z int, opts ...DrawOption) {
	var options DrawOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	dl.draws = append(dl.draws, drawOp{
		Draw:  Draw{Rect: rect, Z: z, Options: options, Buffer: buf, From: from},
		order: dl.nextOrder(),
	})
}

// AddFill fills a rectangle with the provided rune and style.
func (dl *DisplayContext) AddFill(rect layout.Rectangle, ch rune, s style.Style, z int) {
	if rect.Dx() <= 0 || rect.Dy() <= 0 {
		return
	}
	dl.AddEffect(FillEffect{
		Rect:  rect,
		Char:  ch,
		Style: s.UV(),
		Z:     z,
	})
}

// AddEffect adds a custom Effect to the display context.
// This is the generic method that accepts any Effect implementation.
func (dl *DisplayContext) AddEffect(effect Effect) {
	dl.effects = append(dl.effects, effectOp{
		effect: effect,
		order:  dl.nextOrder(),
		z:      effect.GetZ(),
	})
}

// AddDim adds a DimEffect (dims the content).
func (dl *DisplayContext) AddDim(rect layout.Rectangle, z int) {
	dl.AddEffect(DimEffect{Rect: rect, Z: z})
}

// AddHighlight adds a HighlightEffect.
func (dl *DisplayContext) AddHighlight(rect layout.Rectangle, s style.Style, z int) {
	dl.AddEffect(HighlightEffect{Rect: rect, Style: s, Z: z})
}

// AddPaint adds a HighlightEffect with Force enabled, overriding existing background colors.
func (dl *DisplayContext) AddPaint(rect layout.Rectangle, s style.Style, z int) {
	dl.AddEffect(HighlightEffect{Rect: rect, Style: s, Z: z, Force: true})
}

// AddAttributes adds an AttributesEffect.
func (dl *DisplayContext) AddAttributes(rect layout.Rectangle, s style.Style, z int) {
	dl.AddEffect(AttributesEffect{Rect: rect, Style: s, Z: z})
}

// AddInteraction adds an InteractionOp to the display context.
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

// SetCursorAt sets the frame cursor after offsetting it to an absolute position.
func (dl *DisplayContext) SetCursorAt(cursor *tea.Cursor, x, y int) {
	if cursor == nil {
		return
	}
	cursorCopy := *cursor
	cursorCopy.Position.X += x
	cursorCopy.Position.Y += y
	dl.cursor = &cursorCopy
}

// SetPassiveCursorAt sets the frame cursor only when nothing else has set it
// in this frame, so a navigation cursor never takes over an input's cursor.
func (dl *DisplayContext) SetPassiveCursorAt(cursor *tea.Cursor, x, y int) {
	if dl.cursor != nil {
		return
	}
	dl.SetCursorAt(cursor, x, y)
}

// SetCursorInRect sets the frame cursor relative to a rectangle origin plus any local offsets.
func (dl *DisplayContext) SetCursorInRect(cursor *tea.Cursor, rect layout.Rectangle, dx, dy int) {
	dl.SetCursorAt(cursor, rect.Min.X+dx, rect.Min.Y+dy)
}

// Cursor returns the real terminal cursor for the current frame.
func (dl *DisplayContext) Cursor() *tea.Cursor {
	if dl.cursor == nil {
		return nil
	}
	cursorCopy := *dl.cursor
	return &cursorCopy
}

// Render executes all operations in the display context to the given screen.
// Order of execution:
// 1. Draw sorted by Z-index (low to high)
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
		draw := &dl.draws[op.index].Draw
		switch {
		case draw.Buffer != nil:
			drawBuffer(buf, draw.Buffer, draw.Rect, draw.From, draw.Options.PreserveBackground)
		case draw.Plain:
			drawCells(buf, draw.Rect, draw.Content, &draw.Style, &dl.cell)
		case !draw.Options.PreserveBackground:
			uv.NewStyledString(draw.Content).Draw(buf, draw.Rect)
		default:
			tmp := NewScreenBuffer(draw.Rect.Dx(), draw.Rect.Dy())
			uv.NewStyledString(draw.Content).Draw(tmp, layout.Rect(0, 0, draw.Rect.Dx(), draw.Rect.Dy()))
			mergeScreenRegion(buf, tmp, draw.Rect)
		}
	}
}

func mergeScreenRegion(dst uv.Screen, src uv.Screen, dstRect layout.Rectangle) {
	srcBounds := src.Bounds()
	dstBounds := dst.Bounds()
	for y := 0; y < srcBounds.Dy(); y++ {
		for x := 0; x < srcBounds.Dx(); {
			srcCell := src.CellAt(x, y)
			if srcCell == nil {
				x++
				continue
			}
			if srcCell.Width == 0 {
				x++
				continue
			}

			dstX := dstRect.Min.X + x
			dstY := dstRect.Min.Y + y
			if dstX < dstBounds.Min.X || dstX >= dstBounds.Max.X || dstY < dstBounds.Min.Y || dstY >= dstBounds.Max.Y {
				if srcCell.Width > 1 {
					x += srcCell.Width
				} else {
					x++
				}
				continue
			}

			dstCell := dst.CellAt(dstX, dstY)
			merged := srcCell.Clone()
			if dstCell != nil && merged.Style.Bg == nil {
				merged.Style.Bg = dstCell.Style.Bg
			}
			dst.SetCell(dstX, dstY, merged)

			if srcCell.Width > 1 {
				x += srcCell.Width
			} else {
				x++
			}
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
	Draw
	order int
}

type effectOp struct {
	effect Effect
	order  int
	z      int
}

type interactionOp struct {
	InteractionOp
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

// AddScrolled draws child, which was rendered at the origin, into rect with its first
// xOffset columns scrolled out of view. Interactions and the cursor move with the content.
func (dl *DisplayContext) AddScrolled(child *DisplayContext, rect layout.Rectangle, xOffset int, z int) {
	width, height := rect.Dx(), rect.Dy()
	if width <= 0 || height <= 0 {
		return
	}
	shift := layout.Pos(rect.Min.X-xOffset, rect.Min.Y)
	for _, op := range child.interactions {
		op.Rect = op.Rect.Add(shift).Intersect(rect)
		if op.Rect.Empty() {
			continue
		}
		op.order = dl.nextOrder()
		dl.interactions = append(dl.interactions, op)
	}
	if child.cursor != nil {
		dl.SetPassiveCursorAt(child.cursor, shift.X, shift.Y)
	}
	buf := NewScreenBuffer(xOffset+width, height)
	child.Render(buf)
	dl.AddBuffer(rect, buf, image.Pt(xOffset, 0), z)
}
