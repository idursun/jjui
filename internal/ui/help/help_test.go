package help

import (
	"testing"

	"github.com/idursun/jjui/internal/ui/common"
	"github.com/idursun/jjui/internal/ui/intents"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCancel_ClearsFilterBeforeClosing(t *testing.T) {
	m := New()
	m.HandleIntent(intents.HelpFilter{})
	require.True(t, m.filtering)

	cmd, handled := m.HandleIntent(intents.Cancel{})
	assert.True(t, handled)
	assert.Nil(t, cmd)
	assert.False(t, m.filtering)

	cmd, handled = m.HandleIntent(intents.Cancel{})
	assert.True(t, handled)
	require.NotNil(t, cmd)
	assert.IsType(t, common.CloseViewMsg{}, cmd())
}
