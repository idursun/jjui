package intents

import "github.com/idursun/jjui/internal/jj"

//jjui:bind scope=revisions action=open_comments when="revisions.has_revision && !revisions.is_root && !revisions.is_empty"
type OpenComments struct {
	Selected *jj.Commit
}

func (OpenComments) isIntent() {}

type CommentShow struct {
	ChangeID string
	// From, when set, reviews the changes from it to ChangeID instead.
	From string
}

func (CommentShow) isIntent() {}

//jjui:bind scope=comment action=move_up set=Delta:-1
//jjui:bind scope=comment action=move_down set=Delta:1
//jjui:bind scope=comment action=select_up set=Delta:-1,Select:true
//jjui:bind scope=comment action=select_down set=Delta:1,Select:true
//jjui:bind scope=comment action=page_up set=Delta:-1,Page:true
//jjui:bind scope=comment action=page_down set=Delta:1,Page:true
//jjui:bind scope=comment action=half_page_up set=Delta:-1,HalfPage:true
//jjui:bind scope=comment action=half_page_down set=Delta:1,HalfPage:true
type CommentMove struct {
	Delta    int
	Select   bool
	Page     bool
	HalfPage bool
}

func (CommentMove) isIntent() {}

//jjui:bind scope=comment action=go_to_top set=Last:false
//jjui:bind scope=comment action=go_to_bottom set=Last:true
type CommentMoveBoundary struct {
	Last bool
}

func (CommentMoveBoundary) isIntent() {}

//jjui:bind scope=comment action=prev_file set=Delta:-1
//jjui:bind scope=comment action=next_file set=Delta:1
type CommentFileNavigate struct {
	Delta int
}

func (CommentFileNavigate) isIntent() {}

//jjui:bind scope=comment action=file_picker
type CommentOpenFilePicker struct{}

func (CommentOpenFilePicker) isIntent() {}

//jjui:bind scope=comment action=comment_picker
type CommentOpenCommentPicker struct{}

func (CommentOpenCommentPicker) isIntent() {}

//jjui:bind scope=comment action=jump_to_parent when="comment.can_navigate_revisions"
type CommentNavigateParent struct{}

func (CommentNavigateParent) isIntent() {}

//jjui:bind scope=comment action=jump_to_child when="comment.can_navigate_revisions"
type CommentNavigateChild struct{}

func (CommentNavigateChild) isIntent() {}

//jjui:bind scope=comment action=left set=Delta:-1
//jjui:bind scope=comment action=right set=Delta:1
type CommentScrollHorizontal struct {
	Delta int
}

func (CommentScrollHorizontal) isIntent() {}

//jjui:bind scope=comment action=toggle_presentation
type CommentTogglePresentation struct{}

func (CommentTogglePresentation) isIntent() {}

//jjui:bind scope=comment action=toggle_wrap
type CommentToggleWrap struct{}

func (CommentToggleWrap) isIntent() {}

//jjui:bind scope=comment action=add when="comment.can_comment"
type CommentAdd struct{}

func (CommentAdd) isIntent() {}

//jjui:bind scope=comment action=delete when="comment.has_comment_at_cursor"
type CommentDelete struct{}

func (CommentDelete) isIntent() {}

//jjui:bind scope=comment action=clear when="comment.has_comments"
type CommentClear struct{}

func (CommentClear) isIntent() {}

//jjui:bind scope=comment action=copy when="comment.has_comments"
type CommentCopy struct{}

func (CommentCopy) isIntent() {}

//jjui:bind scope=comment.editor action=save
type CommentEditorSave struct{}

func (CommentEditorSave) isIntent() {}

//jjui:bind scope=comment.editor action=cancel
type CommentEditorCancel struct{}

func (CommentEditorCancel) isIntent() {}
