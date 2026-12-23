package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestUser25ContextShouldInjectOnlyOnActualAccountSwitch(t *testing.T) {
	summary := User25ContextSummary{
		OwnerUserID:    User25ContextOwnerID,
		BusinessScope:  "group:9",
		ConversationID: "conversation-a",
		Profile:        "language=zh-CN",
		Session:        "pending=ship",
		ExpiresAt:      time.Now().Add(time.Hour),
	}
	require.True(t, User25ContextShouldInject(25, 7, 8, "conversation-a", summary))
	require.False(t, User25ContextShouldInject(25, 7, 7, "conversation-a", summary))
	require.False(t, User25ContextShouldInject(25, 0, 8, "conversation-a", summary))
	require.False(t, User25ContextShouldInject(26, 7, 8, "conversation-a", summary))
	require.False(t, User25ContextShouldInject(25, 7, 8, "other", summary))
}

func TestParseUser25ContextHeaderRequiresTrustedScopeAndConversation(t *testing.T) {
	_, ok, err := ParseUser25ContextHeader(`{"profile":"lang=zh"}`, "", "conversation-a")
	require.Error(t, err)
	require.False(t, ok)
	_, ok, err = ParseUser25ContextHeader(`{"profile":"lang=zh"}`, "group:9", "conversation-a")
	require.NoError(t, err)
	require.True(t, ok)
}

func TestInjectUser25ContextIntoAnthropicBodyIsIdempotent(t *testing.T) {
	summary := User25ContextSummary{Profile: "lang=zh", Session: "task=ship"}
	body := []byte(`{"model":"claude","system":"be concise","messages":[]}`)
	first, err := InjectUser25ContextIntoAnthropicBody(body, summary)
	require.NoError(t, err)
	second, err := InjectUser25ContextIntoAnthropicBody(first, summary)
	require.NoError(t, err)
	require.Equal(t, string(first), string(second))
	require.Contains(t, string(first), user25ContextMarker)
}

func TestInjectUser25ContextIntoAnthropicBodySupportsSystemBlocks(t *testing.T) {
	summary := User25ContextSummary{Profile: "profile", Session: "session"}
	body := []byte(`{"model":"claude","system":[{"type":"text","text":"base"}],"messages":[]}`)
	out, err := InjectUser25ContextIntoAnthropicBody(body, summary)
	require.NoError(t, err)
	require.Contains(t, string(out), user25ContextMarker)
}

func TestInjectUser25ContextIntoChatBodyPrependsSystemMessage(t *testing.T) {
	summary := User25ContextSummary{Profile: "profile", Session: "session"}
	out, err := InjectUser25ContextIntoChatBody([]byte(`{"model":"m","messages":[{"role":"user","content":"hi"}]}`), summary)
	require.NoError(t, err)
	require.Equal(t, "system", gjson.GetBytes(out, "messages.0.role").String())
	require.Contains(t, string(out), user25ContextMarker)
}

func TestInjectUser25ContextIntoResponsesBodyUsesDeveloperInput(t *testing.T) {
	summary := User25ContextSummary{Profile: "profile", Session: "session"}
	out, err := InjectUser25ContextIntoResponsesBody([]byte(`{"model":"m","instructions":"keep original","input":"hi"}`), summary)
	require.NoError(t, err)
	require.Equal(t, "developer", gjson.GetBytes(out, "input.0.role").String())
	require.Equal(t, "keep original", gjson.GetBytes(out, "instructions").String())
	require.Contains(t, string(out), user25ContextMarker)
}
