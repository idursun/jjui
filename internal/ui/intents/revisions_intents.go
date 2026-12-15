package intents

import "github.com/idursun/jjui/internal/jj"

//jjui:bind scope=revisions action=open_details when="revisions.has_revision"
type OpenDetails struct{}

func (OpenDetails) isIntent() {}

//jjui:bind scope=revisions action=open_squash when="revisions.has_selection"
type OpenSquash struct {
	Selected jj.SelectedRevisions
	Files    []jj.FileName
}

func (OpenSquash) isIntent() {}

//jjui:bind scope=revisions action=open_rebase when="revisions.has_revision"
type OpenRebase struct {
	Selected jj.SelectedRevisions
	Source   RebaseSource
	Target   ModeTarget
}

func (OpenRebase) isIntent() {}

//jjui:bind scope=revisions action=open_revert when="revisions.has_selection"
type OpenRevert struct {
	Selected jj.SelectedRevisions
	Target   ModeTarget
}

func (OpenRevert) isIntent() {}

//jjui:bind scope=revisions action=describe when="revisions.has_selection"
type Describe struct {
	Selected jj.SelectedRevisions
}

func (Describe) isIntent() {}

//jjui:bind scope=revisions action=open_inline_describe when="revisions.has_revision"
type OpenInlineDescribe struct {
	Selected *jj.Commit
}

func (OpenInlineDescribe) isIntent() {}

//jjui:bind scope=revisions action=open_evolog when="revisions.has_revision"
type OpenEvolog struct {
	Selected *jj.Commit
}

func (OpenEvolog) isIntent() {}

//jjui:bind scope=revisions action=diff when="revisions.has_revision && !revisions.is_empty"
type ShowDiff struct {
	Selected *jj.Commit
}

func (ShowDiff) isIntent() {}

//jjui:bind scope=revisions action=split when="revisions.has_revision && !revisions.is_empty"
//jjui:bind scope=revisions action=split_parallel set=IsParallel:true when="revisions.has_revision && !revisions.is_empty"
type StartSplit struct {
	Selected      *jj.Commit
	IsParallel    bool
	IsInteractive bool
	Files         []jj.FileName
}

func (StartSplit) isIntent() {}

// RevisionsToggleSelect checks or unchecks the focused object. Advance then
// moves to the next revision, or to the next object of the focused kind.
//
//jjui:bind scope=revisions action=toggle_select set=Advance:true when="revisions.has_revision"
type RevisionsToggleSelect struct {
	Advance bool
}

func (RevisionsToggleSelect) isIntent() {}

//jjui:bind scope=revisions.quick_search action=clear
//jjui:bind scope=revisions.quick_search action=cancel
type RevisionsQuickSearchClear struct{}

func (RevisionsQuickSearchClear) isIntent() {}

type NavigationTarget int

const (
	TargetNone NavigationTarget = iota
	TargetParent
	TargetChild
	TargetWorkingCopy
)

//jjui:bind scope=revisions action=go_to_top
type GoToTop struct{}

func (GoToTop) isIntent() {}

//jjui:bind scope=revisions action=go_to_bottom
type GoToBottom struct{}

func (GoToBottom) isIntent() {}

//jjui:bind scope=revisions action=move_up set=Delta:-1
//jjui:bind scope=revisions action=move_down set=Delta:1
//jjui:bind scope=revisions action=page_up set=Delta:-1,IsPage:true
//jjui:bind scope=revisions action=page_down set=Delta:1,IsPage:true
//jjui:bind scope=revisions action=jump_to_parent set=Target:TargetParent when="revisions.has_selection && revisions.has_parent"
//jjui:bind scope=revisions action=jump_to_children set=Target:TargetChild when="revisions.has_revision"
//jjui:bind scope=revisions action=jump_to_working_copy set=Target:TargetWorkingCopy
type Navigate struct {
	Delta       int              // +N down, -N up
	IsPage      bool             // use page-sized step when true
	Target      NavigationTarget // logical destination (parent/child/working)
	ChangeID    string           // explicit change/commit id to select
	FallbackID  string           // optional fallback change/commit id
	EnsureView  *bool            // defaults to true when nil
	AllowStream *bool            // defaults to true when nil
}

func (Navigate) isIntent() {}

//jjui:bind scope=revisions action=new
type StartNew struct {
	Selected jj.SelectedRevisions
}

func (StartNew) isIntent() {}

//jjui:bind scope=revisions action=commit when="revisions.working_copy_has_changes"
type CommitWorkingCopy struct{}

func (CommitWorkingCopy) isIntent() {}

//jjui:bind scope=revisions action=edit when="revisions.has_revision"
//jjui:bind scope=revisions action=force_edit set=IgnoreImmutable:true when="revisions.has_revision"
type StartEdit struct {
	Selected        *jj.Commit
	IgnoreImmutable bool
}

func (StartEdit) isIntent() {}

//jjui:bind scope=revisions action=diff_edit when="revisions.has_revision"
type DiffEdit struct {
	Selected *jj.Commit
}

func (DiffEdit) isIntent() {}

//jjui:bind scope=revisions action=open_absorb when="revisions.has_revision && !revisions.is_empty"
type OpenAbsorb struct {
	Selected *jj.Commit
}

func (OpenAbsorb) isIntent() {}

//jjui:bind scope=revisions.absorb action=toggle_select
type AbsorbToggleSelect struct{}

func (AbsorbToggleSelect) isIntent() {}

//jjui:bind scope=revisions.absorb action=select_descendants
type AbsorbSelectDescendants struct{}

func (AbsorbSelectDescendants) isIntent() {}

//jjui:bind scope=revisions action=open_abandon when="revisions.has_selection"
type OpenAbandon struct {
	Selected jj.SelectedRevisions
}

func (OpenAbandon) isIntent() {}

//jjui:bind scope=revisions.abandon action=toggle_select
type AbandonToggleSelect struct{}

func (AbandonToggleSelect) isIntent() {}

//jjui:bind scope=revisions.abandon action=select_descendants
type AbandonSelectDescendants struct{}

func (AbandonSelectDescendants) isIntent() {}

//jjui:bind scope=revisions action=open_duplicate when="revisions.has_selection"
type OpenDuplicate struct {
	Selected jj.SelectedRevisions
}

func (OpenDuplicate) isIntent() {}

//jjui:bind scope=revisions action=open_set_parents when="revisions.has_revision && !revisions.is_root"
type OpenSetParents struct {
	Selected *jj.Commit
}

func (OpenSetParents) isIntent() {}

//jjui:bind scope=revisions action=open_diff_range
type OpenDiffRange struct{}

func (OpenDiffRange) isIntent() {}

//jjui:bind scope=revisions action=open_new_between
type OpenNewBetween struct{}

func (OpenNewBetween) isIntent() {}

//jjui:bind scope=revisions.diff_range action=swap
type DiffRangeSwap struct{}

func (DiffRangeSwap) isIntent() {}

type DiffArgTarget int

const (
	DiffArgTargetTo DiffArgTarget = iota
	DiffArgTargetFrom
)

//jjui:bind scope=revisions.diff_range action=target_picker set=Target:$enum(target)
type DiffRangeOpenTargetPicker struct {
	Target DiffArgTarget
}

func (DiffRangeOpenTargetPicker) isIntent() {}

//jjui:bind scope=revisions.new_between action=toggle_insert_before
type NewBetweenToggleInsertBefore struct{}

func (NewBetweenToggleInsertBefore) isIntent() {}

//jjui:bind scope=revisions.set_parents action=toggle_select
type SetParentsToggleSelect struct{}

func (SetParentsToggleSelect) isIntent() {}

//jjui:bind scope=revisions action=refresh
//jjui:bind scope=revisions.details action=refresh
type Refresh struct {
	KeepSelections   bool
	SelectedRevision string
}

func (Refresh) isIntent() {}

//jjui:bind scope=revisions action=object_next set=Delta:1 when="revisions.has_revision"
//jjui:bind scope=revisions action=object_prev set=Delta:-1 when="revisions.has_revision"
type RevisionsObjectFocus struct {
	Delta int
}

func (RevisionsObjectFocus) isIntent() {}

//jjui:bind scope=revisions action=object_revision when="revisions.has_revision"
//jjui:bind scope=revisions.change_id action=cancel when="revisions.has_revision"
type RevisionsObjectRevision struct{}

func (RevisionsObjectRevision) isIntent() {}

//jjui:bind scope=revisions.bookmark action=rename
type FocusedBookmarkRename struct{}

func (FocusedBookmarkRename) isIntent() {}

//jjui:bind scope=revisions.bookmark action=move
type FocusedBookmarkMove struct{}

func (FocusedBookmarkMove) isIntent() {}

//jjui:bind scope=revisions.bookmark action=track set=Track:true when="revisions.can_track_bookmark"
//jjui:bind scope=revisions.bookmark action=untrack set=Track:false when="revisions.can_untrack_bookmark"
//jjui:bind scope=revisions.tag action=track set=Track:true when="revisions.can_track_tag"
//jjui:bind scope=revisions.tag action=untrack set=Track:false when="revisions.can_untrack_tag"
type FocusedBookmarkTrack struct {
	Track bool
}

func (FocusedBookmarkTrack) isIntent() {}

//jjui:bind scope=revisions.bookmark action=advance
type FocusedBookmarkAdvance struct{}

func (FocusedBookmarkAdvance) isIntent() {}

//jjui:bind scope=revisions.bookmark action=delete
type FocusedBookmarkDelete struct{}

func (FocusedBookmarkDelete) isIntent() {}

//jjui:bind scope=revisions.bookmark action=forget
type FocusedBookmarkForget struct{}

func (FocusedBookmarkForget) isIntent() {}

//jjui:bind scope=revisions.bookmark action=push set=Options:$strings(options)
type FocusedBookmarkPush struct {
	Options []string
}

func (FocusedBookmarkPush) isIntent() {}

//jjui:bind scope=revisions.bookmark action=fetch
type FocusedBookmarkFetch struct{}

func (FocusedBookmarkFetch) isIntent() {}

//jjui:bind scope=revisions.tag action=delete
type FocusedTagDelete struct{}

func (FocusedTagDelete) isIntent() {}

//jjui:bind scope=revisions.tag action=push set=Options:$strings(options)
type FocusedTagPush struct {
	Options []string
}

func (FocusedTagPush) isIntent() {}

//jjui:bind scope=revisions.change_id action=push set=Options:$strings(options)
type FocusedChangeIdPush struct {
	Options []string
}

func (FocusedChangeIdPush) isIntent() {}

//jjui:bind scope=revisions.change_id action=force_rewrite
type FocusedChangeIdForceRewrite struct{}

func (FocusedChangeIdForceRewrite) isIntent() {}

//jjui:bind scope=revisions.author action=reset
type FocusedAuthorReset struct{}

func (FocusedAuthorReset) isIntent() {}

//jjui:bind scope=revisions.timestamp action=reset
type FocusedTimestampReset struct{}

func (FocusedTimestampReset) isIntent() {}

//jjui:bind scope=revisions.description action=edit
type FocusedDescriptionEdit struct{}

func (FocusedDescriptionEdit) isIntent() {}

//jjui:bind scope=revisions.divergent action=abandon
type FocusedDivergentAbandon struct{}

func (FocusedDivergentAbandon) isIntent() {}

//jjui:bind scope=revisions.divergent action=update_change_id
type FocusedDivergentUpdateChangeId struct{}

func (FocusedDivergentUpdateChangeId) isIntent() {}

//jjui:bind scope=revisions.divergent action=show_all
type FocusedDivergentShowAll struct{}

func (FocusedDivergentShowAll) isIntent() {}

//jjui:bind scope=revisions.elided action=show_all
type FocusedElidedShowAll struct{}

func (FocusedElidedShowAll) isIntent() {}

// RevisionsShowBookmarks shows the bookmarks view and focuses the bookmark
// object, with the remotes line focused when FocusRemotes is set.
//
//jjui:bind scope=revisions action=show_bookmarks
//jjui:bind scope=revisions action=show_remotes set=FocusRemotes:true
type RevisionsShowBookmarks struct {
	FocusRemotes bool
}

func (RevisionsShowBookmarks) isIntent() {}

//jjui:bind scope=revisions action=show_workspaces
type RevisionsShowWorkspaces struct{}

func (RevisionsShowWorkspaces) isIntent() {}

//jjui:bind scope=revisions.workspace action=switch
type FocusedWorkspaceSwitch struct{}

func (FocusedWorkspaceSwitch) isIntent() {}

//jjui:bind scope=revisions.workspace action=forget
type FocusedWorkspaceForget struct{}

func (FocusedWorkspaceForget) isIntent() {}

//jjui:bind scope=revisions.workspace action=update_stale
type FocusedWorkspaceUpdateStale struct{}

func (FocusedWorkspaceUpdateStale) isIntent() {}

//jjui:bind scope=revisions.workspace action=rename
type FocusedWorkspaceRename struct{}

func (FocusedWorkspaceRename) isIntent() {}

//jjui:bind scope=revisions.workspace action=remove
type FocusedWorkspaceRemove struct{}

func (FocusedWorkspaceRemove) isIntent() {}

// RevisionsObjectJump moves to the nearest revision below (Delta 1) or above
// (Delta -1) that has an object of the focused kind.
//
//jjui:bind scope=revisions.object action=jump_next set=Delta:1
//jjui:bind scope=revisions.object action=jump_prev set=Delta:-1
type RevisionsObjectJump struct {
	Delta int
}

func (RevisionsObjectJump) isIntent() {}

//jjui:bind scope=revisions action=object_focus set=Kind:$string(kind)
type RevisionsObjectFocusKind struct {
	Kind string
}

func (RevisionsObjectFocusKind) isIntent() {}

// RevisionsObjectCycleKind focuses the first object of a kind on the row, or the next one when already focused on that kind.
//
//jjui:bind scope=revisions action=object_cycle set=Kind:$string(kind) when="revisions.has_revision"
type RevisionsObjectCycleKind struct {
	Kind string
}

func (RevisionsObjectCycleKind) isIntent() {}

//jjui:bind scope=revisions action=add_to_revset when="revisions.has_revision"
type RevisionsObjectAddToRevset struct{}

func (RevisionsObjectAddToRevset) isIntent() {}
