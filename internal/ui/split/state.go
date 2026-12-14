package split

type Placement int

const (
	PlacementAuto Placement = iota
	PlacementBottom
	PlacementRight
)

type SplitState struct {
	Percent      float64
	MinPercent   float64
	MaxPercent   float64
	AtBottom     bool
	AutoPosition bool
}

func NewSplitState(percent float64) *SplitState {
	s := &SplitState{
		Percent:    percent,
		MinPercent: 10,
		MaxPercent: 95,
	}
	s.clamp()
	return s
}

func (s *SplitState) SetPlacement(placement Placement) {
	s.AutoPosition = placement == PlacementAuto
	s.AtBottom = placement == PlacementBottom
}

func (s *SplitState) TogglePosition() {
	s.AutoPosition = false
	s.AtBottom = !s.AtBottom
}

func (s *SplitState) clamp() {
	if s.Percent < s.MinPercent {
		s.Percent = s.MinPercent
	}
	if s.Percent > s.MaxPercent {
		s.Percent = s.MaxPercent
	}
}

// DragFrom moves the split by delta cells from where a drag started, so the
// separator stays put until the mouse moves.
func (s *SplitState) DragFrom(startPercent float64, size, delta int) bool {
	if size <= 0 || delta == 0 {
		return false
	}
	old := s.Percent
	s.Percent = startPercent - float64(delta*100)/float64(size)
	s.clamp()
	return s.Percent != old
}

func (s *SplitState) Expand(delta float64) {
	s.Percent += delta
	s.clamp()
}

func (s *SplitState) Shrink(delta float64) {
	s.Percent -= delta
	s.clamp()
}

// SetPercent allows up to 100 so the secondary pane can take the full size,
// unlike expand/drag which stop at MaxPercent.
func (s *SplitState) SetPercent(percent float64) {
	s.Percent = min(max(percent, s.MinPercent), 100)
}
