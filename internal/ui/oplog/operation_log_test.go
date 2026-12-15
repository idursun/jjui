package oplog

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/idursun/jjui/internal/jj"
	"github.com/idursun/jjui/internal/screen"
	"github.com/idursun/jjui/internal/ui/actions"
	"github.com/idursun/jjui/internal/ui/bindings"
	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/context"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/idursun/jjui/internal/ui/layout"
	"github.com/idursun/jjui/internal/ui/render"
	"github.com/idursun/jjui/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpLogCloseIntent(t *testing.T) {
	m := &Model{
		context: &context.MainContext{},
		rows: []row{
			{
				OperationId: "op1",
			},
		},
		cursor: 0,
	}

	cmd := m.Update(intents.OpLogClose{})

	require.NotNil(t, cmd)

	msg := cmd()
	msgs := []tea.Msg{}

	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, batchCmd := range batch {
			if batchCmd != nil {
				batchMsg := batchCmd()
				msgs = append(msgs, batchMsg)
			}
		}
	}

	hasClose := false
	hasRefresh := false
	for _, m := range msgs {
		switch m.(type) {
		case common.CloseViewMsg:
			hasClose = true
		case common.RefreshMsg:
			hasRefresh = true
		}
	}

	assert.True(t, hasClose, "expected CloseViewMsg to be sent for OpLogClose intent")
	assert.True(t, hasRefresh, "expected RefreshMsg to be sent for OpLogClose intent")
}

func TestOpLogNavigateIntent(t *testing.T) {
	m := &Model{
		context: &context.MainContext{},
		rows: []row{
			{OperationId: "op1"},
			{OperationId: "op2"},
			{OperationId: "op3"},
		},
		cursor: 0,
	}
	m.listRenderer = render.NewListRenderer(newOpLogScrollMsg)

	cmd := m.Update(intents.OpLogNavigate{Delta: 1, IsPage: false})
	if cmd != nil {
		cmd()
	}

	assert.Equal(t, 1, m.cursor, "expected cursor to move down by 1")

	cmd = m.Update(intents.OpLogNavigate{Delta: -1, IsPage: false})
	if cmd != nil {
		cmd()
	}

	assert.Equal(t, 0, m.cursor, "expected cursor to move back to 0")
}

func TestScopes_ExposeQuickSearchScopeWhenSearchActive(t *testing.T) {
	m := &Model{quickSearch: "match"}

	scopes := m.Scopes()
	require.Len(t, scopes, 2)
	assert.Equal(t, bindings.ScopeName(actions.ScopeOplogQuickSearch), scopes[0].Name)
	assert.Equal(t, bindings.ScopeName(actions.ScopeOplog), scopes[1].Name)
}

func TestViewRect_ClipsLinesToTheBox(t *testing.T) {
	m := New(&context.MainContext{})
	m.rows = []row{{OperationId: "op1", Lines: []*rowLine{{Segments: []*screen.Segment{
		{Text: "abcdef"},
		{Text: "ghijklmnop"},
	}}}}}
	m.quickSearch = "ij"

	dl := render.NewDisplayContext()
	m.ViewRect(dl, layout.NewBox(layout.Rect(0, 0, 10, 1)))
	out := ansi.Strip(test.RenderDisplay(dl, 20, 1))

	assert.Equal(t, "abcdefghij", strings.TrimRight(out, " "))
}

func TestOpLogJumpToParent_MovesToFirstParent(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.OpParents("op1")).SetOutput([]byte("op3aaaa\nop2aaaa\n"))
	defer commandRunner.Verify()

	m := New(test.NewTestContext(commandRunner))
	m.rows = []row{{OperationId: "op1"}, {OperationId: "op2"}, {OperationId: "op3"}}

	test.SimulateModel(m, m.Update(intents.OpLogJumpToParent{}))

	assert.Equal(t, 2, m.cursor)
}

func TestOpLogJumpToParent_StaysWhenParentNotLoaded(t *testing.T) {
	commandRunner := test.NewTestCommandRunner(t)
	commandRunner.Expect(jj.OpParents("op2")).SetOutput([]byte("op9aaaa\n"))
	defer commandRunner.Verify()

	m := New(test.NewTestContext(commandRunner))
	m.rows = []row{{OperationId: "op1"}, {OperationId: "op2"}}
	m.cursor = 1

	test.SimulateModel(m, m.Update(intents.OpLogJumpToParent{}))

	assert.Equal(t, 1, m.cursor)
}
