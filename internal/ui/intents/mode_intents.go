package intents

type RebaseSource int

const (
	RebaseSourceRevision RebaseSource = iota
	RebaseSourceBranch
	RebaseSourceDescendants
)

type ModeTarget int

const (
	ModeTargetDestination ModeTarget = iota
	ModeTargetAfter
	ModeTargetBefore
	ModeTargetInsert
)

//jjui:bind scope=revisions.rebase action=set_source set=Source:$enum(source)
type RebaseSetSource struct {
	Source RebaseSource
}

func (RebaseSetSource) isIntent() {}

//jjui:bind scope=revisions.rebase action=set_target set=Target:$enum(target)
type RebaseSetTarget struct {
	Target ModeTarget
}

func (RebaseSetTarget) isIntent() {}

//jjui:bind scope=revisions.rebase action=skip_emptied
type RebaseToggleSkipEmptied struct{}

func (RebaseToggleSkipEmptied) isIntent() {}

//jjui:bind scope=revisions.rebase action=target_picker
type RebaseOpenTargetPicker struct{}

func (RebaseOpenTargetPicker) isIntent() {}

//jjui:bind scope=revisions.revert action=set_target set=Target:$enum(target)
type RevertSetTarget struct {
	Target ModeTarget
}

func (RevertSetTarget) isIntent() {}

//jjui:bind scope=revisions.revert action=target_picker
type RevertOpenTargetPicker struct{}

func (RevertOpenTargetPicker) isIntent() {}

//jjui:bind scope=revisions.duplicate action=set_target set=Target:$enum(target)
type DuplicateSetTarget struct {
	Target ModeTarget
}

func (DuplicateSetTarget) isIntent() {}

//jjui:bind scope=revisions.duplicate action=target_picker
type DuplicateOpenTargetPicker struct{}

func (DuplicateOpenTargetPicker) isIntent() {}

type SquashOption int

const (
	SquashOptionKeepEmptied SquashOption = iota
	SquashOptionUseDestinationMessage
	SquashOptionInteractive
)

//jjui:bind scope=revisions.squash action=keep_emptied set=Option:SquashOptionKeepEmptied
//jjui:bind scope=revisions.squash action=use_destination_message set=Option:SquashOptionUseDestinationMessage
//jjui:bind scope=revisions.squash action=interactive set=Option:SquashOptionInteractive
type SquashToggleOption struct {
	Option SquashOption
}

func (SquashToggleOption) isIntent() {}

//jjui:bind scope=revisions.squash action=target_picker
type SquashOpenTargetPicker struct{}

func (SquashOpenTargetPicker) isIntent() {}

//jjui:bind scope=revisions.inline_describe action=accept set=Force:$bool(force)
//jjui:bind scope=revisions.inline_describe action=force_accept set=Force:true
type InlineDescribeAccept struct {
	Force bool
}

func (InlineDescribeAccept) isIntent() {}

//jjui:bind scope=revisions.inline_describe action=editor
type InlineDescribeEditor struct{}

func (InlineDescribeEditor) isIntent() {}

//jjui:bind scope=revisions.inline_describe action=new_line
type InlineDescribeNewLine struct{}

func (InlineDescribeNewLine) isIntent() {}

//jjui:bind scope=revisions.inline_describe action=clear
type InlineDescribeClear struct{}

func (InlineDescribeClear) isIntent() {}

//jjui:bind scope=revisions.target_picker action=move_up set=Delta:-1
//jjui:bind scope=revisions.target_picker action=move_down set=Delta:1
type TargetPickerNavigate struct {
	Delta int
}

func (TargetPickerNavigate) isIntent() {}

//jjui:bind scope=revisions.target_picker action=apply set=Force:$bool(force)
//jjui:bind scope=revisions.target_picker action=force_apply set=Force:true
type TargetPickerApply struct {
	Force bool
}

func (TargetPickerApply) isIntent() {}

//jjui:bind scope=revisions.target_picker action=cancel
type TargetPickerCancel struct{}

func (TargetPickerCancel) isIntent() {}
