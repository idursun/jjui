package squash

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/jj/source"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/operations/target_picker"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

var (
	_ operations.Operation = (*Operation)(nil)
	_ common.ScopeProvider = (*Operation)(nil)
)

type Operation struct {
	context               *context.MainContext
	from                  jj.SelectedRevisions
	files                 []jj.FileName
	current               *jj.Commit
	targetName            string
	keepEmptied           bool
	useDestinationMessage bool
	interactive           bool
}

func (s *Operation) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeSquash,
			Leak:    common.LeakAll,
			Handler: s,
		},
	}
}

func (s *Operation) Init() tea.Cmd {
	return nil
}

func (s *Operation) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case target_picker.TargetSelectedMsg:
		s.targetName = strings.TrimSpace(msg.Target)
		cmd, _ := s.HandleIntent(intents.Apply{Force: msg.Force})
		return cmd
	case common.SelectionChangedMsg:
		selected, ok := msg.Item.(common.SelectedRevision)
		if !ok {
			return nil
		}
		if commit := (&jj.Commit{ChangeId: selected.ChangeId, CommitId: selected.CommitId}); !s.current.Equal(commit) {
			s.current = commit
		}
		return nil
	case intents.Intent:
		cmd, _ := s.HandleIntent(msg)
		return cmd
	}
	return nil
}

func (s *Operation) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent := intent.(type) {
	case intents.StartAceJump:
		return common.StartAceJump(), true
	case intents.Apply:
		target := ""
		if strings.TrimSpace(s.targetName) != "" {
			target = s.targetName
		} else if s.current != nil {
			target = s.current.GetChangeId()
		}
		args := jj.Squash(s.from, target, s.files, s.keepEmptied, s.useDestinationMessage, s.interactive, intent.Force)
		continuation := common.RefreshAndSelect(s.current.GetChangeId())
		if s.interactive || !s.useDestinationMessage {
			return tea.Batch(common.CloseApplied, s.context.RunInteractiveCommand(args, continuation)), true
		}
		return tea.Batch(common.CloseApplied, s.context.RunCommand(args, continuation)), true
	case intents.SquashOpenTargetPicker:
		return common.OpenTargetPicker(source.BookmarkSource{}, source.TagSource{}), true
	case intents.Cancel:
		return common.Close, true
	case intents.SquashToggleOption:
		switch intent.Option {
		case intents.SquashOptionKeepEmptied:
			s.keepEmptied = !s.keepEmptied
		case intents.SquashOptionUseDestinationMessage:
			s.useDestinationMessage = !s.useDestinationMessage
		case intents.SquashOptionInteractive:
			s.interactive = !s.interactive
		}
		return nil, true
	}
	return nil, false
}

func (s *Operation) RenderInline(tb *render.TextBuilder, commit *jj.Commit, at operations.Anchor) {
	if at != operations.AnchorBeforeChangeId {
		return
	}
	sourceMarkerStyle := theme.DefaultPalette.Get("squash", "", "source_marker", false).Lipgloss()
	targetMarkerStyle := theme.DefaultPalette.Get("squash", "", "target_marker", false).Lipgloss()

	isSelected := s.current != nil && s.current.GetChangeId() == commit.GetChangeId()
	if isSelected {
		marker := "<< into >>"
		if s.useDestinationMessage {
			marker = "<< use this message >>"
		}
		tb.Styled(marker, targetMarkerStyle)
		return
	}
	sourceIds := s.from.GetIds()
	if slices.Contains(sourceIds, commit.ChangeId) {
		marker := "<< from >>"
		if s.keepEmptied {
			marker = "<< keep empty >>"
		}
		if s.interactive {
			marker += " (interactive)"
		}
		tb.Styled(marker, sourceMarkerStyle)
	}
}

func (s *Operation) BlockHeight(*jj.Commit, operations.Slot, int) int { return 0 }

func (s *Operation) RenderBlock(*render.DisplayContext, *jj.Commit, operations.Slot, layout.Rectangle) {
}

func (s *Operation) Name() string {
	return "squash"
}

type Option func(*Operation)

func WithFiles(files []jj.FileName) Option {
	return func(op *Operation) {
		op.files = files
	}
}

func NewOperation(context *context.MainContext, from jj.SelectedRevisions, current *jj.Commit, opts ...Option) *Operation {
	o := &Operation{
		context: context,
		from:    from,
		current: current,
	}
	for _, opt := range opts {
		opt(o)
	}
	return o
}
