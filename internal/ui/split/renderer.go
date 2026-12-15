package split

import (
	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

// SplitRenderer lays out two immediate-mode models with a draggable separator.
// It handles the low-level rectangle splitting, separator drawing, and drag hitbox.
type SplitRenderer struct {
	state              *SplitState
	vertical           bool
	separatorThickness int
	lastBox            layout.Box
	hasLastBox         bool
	dragging           bool
	dragStartX         int
	dragStartY         int
	dragStartPercent   float64
}

func NewRenderer(state *SplitState) *SplitRenderer {
	return &SplitRenderer{state: state}
}

func (s *SplitRenderer) Render(dl *render.DisplayContext, box layout.Box, primary, secondary common.ImmediateModel, vertical bool) {
	if s == nil {
		primary.ViewRect(dl, box)
		return
	}
	if s.state == nil {
		s.state = NewSplitState(50)
	}
	s.vertical = vertical
	s.lastBox = box
	s.hasLastBox = true

	s.renderBoth(dl, box, primary, secondary)
}

func (s *SplitRenderer) renderBoth(
	dl *render.DisplayContext,
	box layout.Box,
	primary common.ImmediateModel,
	secondary common.ImmediateModel,
) {
	primaryPercent := 100 - s.state.Percent
	thickness := s.separatorThickness
	if thickness <= 0 {
		thickness = 1
	}
	if s.vertical {
		if box.R.Dy() <= 0 {
			return
		}
		if thickness >= box.R.Dy() {
			thickness = 0
		}
		usable := box.R.Dy() - thickness
		splitBox := box
		if thickness > 0 {
			splitBox.R.Max.Y = splitBox.R.Min.Y + usable
		}
		boxes := splitBox.V(layout.Percent(primaryPercent), layout.Fill(1))
		if len(boxes) < 2 {
			return
		}
		if thickness > 0 {
			sepRect := layout.Rect(box.R.Min.X, boxes[0].R.Max.Y, box.R.Dx(), thickness)
			secondaryBox := boxes[1]
			secondaryBox.R.Min.Y += thickness
			secondaryBox.R.Max.Y += thickness
			primary.ViewRect(dl, boxes[0])
			secondary.ViewRect(dl, secondaryBox)
			dl.AddInteractionFn(sepRect, s.dragStartMsg, render.InteractionDrag, 0)
			s.drawSeparator(dl, sepRect)
			return
		}
		primary.ViewRect(dl, boxes[0])
		secondary.ViewRect(dl, boxes[1])
		return
	}

	if box.R.Dx() <= 0 {
		return
	}
	if thickness >= box.R.Dx() {
		thickness = 0
	}
	usable := box.R.Dx() - thickness
	splitBox := box
	if thickness > 0 {
		splitBox.R.Max.X = splitBox.R.Min.X + usable
	}
	boxes := splitBox.H(layout.Percent(primaryPercent), layout.Fill(1))
	if len(boxes) < 2 {
		return
	}
	if thickness > 0 {
		sepRect := layout.Rect(boxes[0].R.Max.X, box.R.Min.Y, thickness, box.R.Dy())
		secondaryBox := boxes[1]
		secondaryBox.R.Min.X += thickness
		secondaryBox.R.Max.X += thickness
		primary.ViewRect(dl, boxes[0])
		secondary.ViewRect(dl, secondaryBox)
		dl.AddInteractionFn(sepRect, s.dragStartMsg, render.InteractionDrag, 0)
		s.drawSeparator(dl, sepRect)
		return
	}
	primary.ViewRect(dl, boxes[0])
	secondary.ViewRect(dl, boxes[1])
}

func (s *SplitRenderer) StartDrag(x, y int) {
	if s == nil || s.state == nil {
		return
	}
	s.dragging = true
	s.dragStartX, s.dragStartY = x, y
	s.dragStartPercent = s.state.Percent
}

func (s *SplitRenderer) DragTo(x, y int) bool {
	if s == nil || s.state == nil || !s.hasLastBox || !s.dragging {
		return false
	}
	thickness := max(s.separatorThickness, 1)
	if s.vertical {
		return s.state.DragFrom(s.dragStartPercent, s.lastBox.R.Dy()-thickness, y-s.dragStartY)
	}
	return s.state.DragFrom(s.dragStartPercent, s.lastBox.R.Dx()-thickness, x-s.dragStartX)
}

func (s *SplitRenderer) EndDrag() {
	if s != nil {
		s.dragging = false
	}
}

type SplitDragMsg struct {
	Renderer *SplitRenderer
	X        int
	Y        int
}

func (s *SplitRenderer) dragStartMsg(msg tea.MouseMsg) tea.Msg {
	mouse := msg.Mouse()
	return SplitDragMsg{Renderer: s, X: mouse.X, Y: mouse.Y}
}

func (s *SplitRenderer) drawSeparator(dl *render.DisplayContext, sepRect layout.Rectangle) {
	lineStyle := style.Style{}
	if s.dragging {
		lineStyle = theme.DefaultPalette.Get("split", "", "", true)
	}
	lineRect, line, gripRect, grip := separatorLine(sepRect, s.vertical)
	dl.AddFill(lineRect, line, lineStyle, common.ZPreview)
	if s.vertical {
		gap := layout.Rect(gripRect.Min.X-1, gripRect.Min.Y, 3, 1).Intersect(lineRect)
		dl.AddFill(gap, ' ', lineStyle, common.ZPreview)
	}
	dl.AddFill(gripRect, grip, lineStyle, common.ZPreview)
}

// separatorLine is a line across the middle of sepRect, along the split,
// with a grip at its midpoint to show where it can be dragged.
func separatorLine(sepRect layout.Rectangle, vertical bool) (layout.Rectangle, rune, layout.Rectangle, rune) {
	if vertical {
		centerY := sepRect.Min.Y + sepRect.Dy()/2
		centerX := sepRect.Min.X + sepRect.Dx()/2
		return layout.Rect(sepRect.Min.X, centerY, sepRect.Dx(), 1), '─', layout.Rect(centerX, centerY, 1, 1), '⋯'
	}
	centerX := sepRect.Min.X + sepRect.Dx()/2
	centerY := sepRect.Min.Y + sepRect.Dy()/2
	return layout.Rect(centerX, sepRect.Min.Y, 1, sepRect.Dy()), '│', layout.Rect(centerX, centerY, 1, 1), '⋮'
}
