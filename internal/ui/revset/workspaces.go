package revset

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/bindings"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/intents"
)

const workspacesRevset = "working_copies()"

var scopeWorkspaces = bindings.ScopeName(actions.ScopeRevset + ".workspaces")

// workspacesView lists the working copies of all workspaces. It lasts until
// another revset is set.
type workspacesView struct {
	restore string
	origin  string // the revision esc returns to
}

// InsertWorkspacesScopes places the workspaces view's keys before the
// revisions scope, so that the cancel key reaches them.
func (m *Model) InsertWorkspacesScopes(content []common.Scope) []common.Scope {
	if m.workspaces == nil {
		return content
	}
	i := max(0, slices.IndexFunc(content, func(s common.Scope) bool { return s.Name == actions.ScopeRevisions }))
	return slices.Insert(slices.Clone(content), i, common.Scope{Name: scopeWorkspaces, Leak: common.LeakAll, Handler: m})
}

func (m *Model) handleWorkspacesIntent(intent intents.Intent) (tea.Cmd, bool) {
	switch intent.(type) {
	case intents.RevsetWorkspaces:
		restore, origin := m.context.CurrentRevset, m.highlighted().ChangeId
		if m.workspaces != nil {
			restore, origin = m.workspaces.restore, m.workspaces.origin
		} else if m.bookmarks != nil {
			restore, origin = m.bookmarks.restore, m.bookmarks.origin
		}
		m.bookmarks = nil
		m.restore = ""
		m.workspaces = &workspacesView{restore: restore, origin: origin}
		return common.UpdateRevSet(workspacesRevset), true
	case intents.RevsetWorkspacesExit:
		if m.workspaces == nil {
			return nil, true
		}
		restore := m.workspaces.restore
		m.workspaces = nil
		return tea.Batch(common.UpdateRevSet(restore), intents.Invoke(intents.RevisionsObjectRevision{})), true
	case intents.RevsetWorkspacesCancel:
		if m.workspaces == nil {
			return nil, true
		}
		v := m.workspaces
		m.workspaces = nil
		return tea.Sequence(intents.Invoke(intents.RevisionsObjectRevision{}), common.UpdateRevSet(v.restore), common.RefreshAndSelect(v.origin)), true
	}
	return nil, false
}
