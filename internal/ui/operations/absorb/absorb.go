package absorb

import (
	"fmt"
	"log"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/operations"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/internal/ui/theme"
)

var (
	_ operations.Operation = (*Operation)(nil)
	_ common.ScopeProvider = (*Operation)(nil)
)

type Operation struct {
	context  *context.MainContext
	source   *jj.Commit
	current  *jj.Commit
	defaults map[string]bool
	targets  map[string]bool
}

type setTargetsMsg struct {
	targets []string
}

func (o *Operation) Init() tea.Cmd {
	return nil
}

func (o *Operation) Scopes() []common.Scope {
	return []common.Scope{
		{
			Name:    actions.ScopeAbsorb,
			Leak:    common.LeakAll,
			Handler: o,
		},
	}
}

func (o *Operation) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case intents.Intent:
		cmd, _ := o.HandleIntent(msg)
		return cmd
	case common.SelectionChangedMsg:
		selected, ok := msg.Item.(common.SelectedRevision)
		if !ok {
			return nil
		}
		if commit := (&jj.Commit{ChangeId: selected.ChangeId, CommitId: selected.CommitId}); !o.current.Equal(commit) {
			o.current = commit
		}
		return nil
	case setTargetsMsg:
		targets := make(map[string]bool, len(msg.targets))
		for _, id := range msg.targets {
			targets[id] = true
		}
		o.targets = targets
	}
	return nil
}

func (o *Operation) HandleIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent.(type) {
	case intents.StartAceJump:
		return common.StartAceJump(), true
	case intents.AbsorbToggleSelect:
		if o.current == nil {
			return nil, true
		}
		changeId := o.current.GetChangeId()
		if changeId == "" || changeId == o.source.GetChangeId() {
			return nil, true
		}
		if o.targets[changeId] {
			delete(o.targets, changeId)
		} else {
			o.targets[changeId] = true
		}
		return nil, true
	case intents.AbsorbSelectDescendants:
		if o.current == nil {
			return nil, true
		}
		changeId, sourceId := o.current.GetChangeId(), o.source.GetChangeId()
		if changeId == "" || sourceId == "" {
			return nil, true
		}
		revset := fmt.Sprintf("mutable() & (%s:: & ::%s)", changeId, sourceId)
		return func() tea.Msg {
			output, err := o.context.RunCommandImmediate(jj.GetIdsFromRevset(revset))
			if err != nil {
				return common.CommandCompletedMsg{Err: err}
			}
			return setTargetsMsg{targets: targetIdsFromOutput(output, sourceId)}
		}, true
	case intents.Apply:
		var into []string
		unchanged := len(o.targets) == len(o.defaults)
		for k := range o.targets {
			unchanged = unchanged && o.defaults[k]
		}
		if !unchanged {
			if len(o.targets) == 0 {
				return common.Close, true
			}
			into = make([]string, 0, len(o.targets))
			for changeId := range o.targets {
				into = append(into, changeId)
			}
			slices.Sort(into)
		}
		return o.context.RunCommand(
			jj.Absorb(o.source.GetChangeId(), into),
			common.RefreshAndSelect(o.source.GetChangeId()),
			common.CloseApplied,
		), true
	case intents.Cancel:
		return common.Close, true
	}
	return nil, false
}

func (o *Operation) RenderInline(tb *render.TextBuilder, commit *jj.Commit, at operations.Anchor) {
	if at != operations.AnchorBeforeChangeId {
		return
	}
	sourceMarkerStyle := theme.DefaultPalette.Get("absorb", "", "source_marker", false).Lipgloss()
	targetMarkerStyle := theme.DefaultPalette.Get("absorb", "", "target_marker", false).Lipgloss()

	changeId := commit.GetChangeId()
	if changeId == o.source.GetChangeId() {
		tb.Styled("<< absorb >>", sourceMarkerStyle)
	} else if o.targets[changeId] {
		tb.Styled("<< into >>", targetMarkerStyle)
	}
}

func (o *Operation) BlockHeight(*jj.Commit, operations.Slot, int) int { return 0 }

func (o *Operation) RenderBlock(*render.DisplayContext, *jj.Commit, operations.Slot, layout.Rectangle) {
}

func (o *Operation) Name() string {
	return "absorb"
}

func NewOperation(ctx *context.MainContext, source *jj.Commit, current *jj.Commit) *Operation {
	output, err := ctx.RunCommandImmediate(jj.AbsorbDefaultTargets(source.GetChangeId()))
	var defaultIds []string
	if err != nil {
		log.Println("Failed to load default absorb targets for", source.GetChangeId(), err)
	} else {
		defaultIds = targetIdsFromOutput(output, source.GetChangeId())
	}
	defaults := make(map[string]bool, len(defaultIds))
	targets := make(map[string]bool, len(defaultIds))
	for _, changeId := range defaultIds {
		defaults[changeId] = true
		targets[changeId] = true
	}
	return &Operation{
		context:  ctx,
		source:   source,
		current:  current,
		defaults: defaults,
		targets:  targets,
	}
}

func targetIdsFromOutput(output []byte, sourceId string) []string {
	trimmed := strings.TrimSpace(string(output))
	if trimmed == "" {
		return nil
	}
	ids := strings.Split(trimmed, "\n")
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || id == sourceId {
			continue
		}
		out = append(out, id)
	}
	return out
}
