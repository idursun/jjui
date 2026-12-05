package operations

import (
	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/parser"
	"github.com/idursun/jjui/internal/screen"
	"github.com/idursun/jjui/internal/style"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
)

// Anchor is a point inside a revision line where an operation writes inline.
type Anchor int

const (
	AnchorBeforeChangeId Anchor = iota
	AnchorBeforeCommitId
)

// Slot is a block of lines the revisions list reserves around a row. Before is
// asked of every row; After and OverDescription only of the selected one.
type Slot int

const (
	SlotBefore Slot = iota
	SlotAfter
	SlotOverDescription
)

// Operation is the mode the revisions list is in. It draws only into the
// places the list gives it; the list owns gutters, heights and scrolling.
type Operation interface {
	Init() tea.Cmd
	Update(msg tea.Msg) tea.Cmd
	Name() string
	// RenderInline writes into the revision line at the anchor; writing nothing skips it.
	RenderInline(tb *render.TextBuilder, commit *jj.Commit, at Anchor)
	// BlockHeight is the number of lines the slot needs; 0 skips the slot.
	BlockHeight(commit *jj.Commit, slot Slot, width int) int
	// RenderBlock draws the slot into rect, which is BlockHeight lines tall at most.
	RenderBlock(dl *render.DisplayContext, commit *jj.Commit, slot Slot, rect layout.Rectangle)
}

// SegmentRenderer rewrites a segment of a revision line; it reports false to
// leave the segment as it is.
type SegmentRenderer interface {
	RenderSegment(tb *render.TextBuilder, s style.Style, segment *screen.Segment, row parser.Row) bool
}
