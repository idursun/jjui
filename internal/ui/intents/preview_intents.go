package intents

//jjui:bind scope=ui.preview action=toggle
type PreviewToggle struct{}

func (PreviewToggle) isIntent() {}

//jjui:bind scope=ui.preview action=toggle_bottom
type PreviewToggleBottom struct{}

func (PreviewToggleBottom) isIntent() {}

//jjui:bind scope=ui.preview action=expand when="ui.preview.can_expand"
type PreviewExpand struct{}

func (PreviewExpand) isIntent() {}

//jjui:bind scope=ui.preview action=shrink when="ui.preview.can_shrink"
type PreviewShrink struct{}

func (PreviewShrink) isIntent() {}

type PreviewScrollKind int

const (
	PreviewScrollUp PreviewScrollKind = iota
	PreviewScrollDown
	PreviewPageUp
	PreviewPageDown
	PreviewHalfPageUp
	PreviewHalfPageDown
)

//jjui:bind scope=ui.preview action=scroll_up set=Kind:PreviewScrollUp when="ui.preview.visible"
//jjui:bind scope=ui.preview action=scroll_down set=Kind:PreviewScrollDown when="ui.preview.visible"
//jjui:bind scope=ui.preview action=half_page_up set=Kind:PreviewHalfPageUp when="ui.preview.visible"
//jjui:bind scope=ui.preview action=half_page_down set=Kind:PreviewHalfPageDown when="ui.preview.visible"
type PreviewScroll struct {
	Kind PreviewScrollKind
}

func (PreviewScroll) isIntent() {}

//jjui:bind scope=ui.preview action=show set=Content:$string(content)
type PreviewShow struct {
	Content string
}

func (PreviewShow) isIntent() {}

//jjui:bind scope=ui.preview action=set_size set=Percent:$number(percent)
type PreviewSetSize struct {
	Percent float64
}

func (PreviewSetSize) isIntent() {}
