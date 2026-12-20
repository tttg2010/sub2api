//go:build unit

package service

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func stableAnchorGateway(enabled bool) *GatewayService {
	cfg := &config.Config{}
	cfg.Gateway.Scheduling.StableConversationAnchorEnabled = enabled
	return &GatewayService{cfg: cfg}
}

func stableAnchorContext(apiKeyID int64) *SessionContext {
	return &SessionContext{ClientIP: "198.51.100.11", UserAgent: "Go-http-client/2.0", APIKeyID: apiKeyID}
}

const stableAnchorPrompt = "Please analyze this production issue in detail, identify the root cause, and propose a safe fix with tests."

func TestGenerateSessionHash_StableAnchorKeepsGrowingConversationSticky(t *testing.T) {
	svc := stableAnchorGateway(true)
	ctx := stableAnchorContext(22)

	round1 := mustParseSessionHashRequest(t, anthropicSessionBody("You are a helpful coding assistant.", []any{
		msg("user", stableAnchorPrompt),
	}, ""), ctx)
	round2 := mustParseSessionHashRequest(t, anthropicSessionBody("You are a helpful coding assistant.", []any{
		msg("user", stableAnchorPrompt),
		msg("assistant", "Let me investigate."),
		msg("user", "Also check the cache behavior."),
	}, ""), ctx)
	round3 := mustParseSessionHashRequest(t, anthropicSessionBody("You are a helpful coding assistant.", []any{
		msg("user", stableAnchorPrompt),
		msg("assistant", "Let me investigate."),
		msg("user", "Also check the cache behavior."),
		msg("assistant", "The cache is missing."),
		msg("user", "Please outline the fix."),
	}, ""), ctx)

	h1 := svc.GenerateSessionHash(round1)
	h2 := svc.GenerateSessionHash(round2)
	h3 := svc.GenerateSessionHash(round3)
	require.NotEmpty(t, h1)
	require.Equal(t, h1, h2, "round 2 must keep the same anchor as round 1")
	require.Equal(t, h1, h3, "round 3 must keep the same anchor as round 1")
	require.Equal(t, h1, svc.GenerateSessionHash(round3), "retry of the same conversation state must be stable")
}

func TestGenerateSessionHash_StableAnchorDiffersByConversationAndContext(t *testing.T) {
	svc := stableAnchorGateway(true)
	ctx := stableAnchorContext(22)
	base := mustParseSessionHashRequest(t, anthropicSessionBody("System A", []any{msg("user", stableAnchorPrompt)}, ""), ctx)
	otherPrompt := mustParseSessionHashRequest(t, anthropicSessionBody("System A", []any{msg("user", stableAnchorPrompt+" Focus on billing.")}, ""), ctx)
	otherSystem := mustParseSessionHashRequest(t, anthropicSessionBody("System B", []any{msg("user", stableAnchorPrompt)}, ""), ctx)
	otherAPIKey := mustParseSessionHashRequest(t, anthropicSessionBody("System A", []any{msg("user", stableAnchorPrompt)}, ""), stableAnchorContext(23))
	otherIP := mustParseSessionHashRequest(t, anthropicSessionBody("System A", []any{msg("user", stableAnchorPrompt)}, ""), &SessionContext{ClientIP: "203.0.113.10", UserAgent: "Go-http-client/2.0", APIKeyID: 22})

	h := svc.GenerateSessionHash(base)
	require.NotEmpty(t, h)
	require.NotEqual(t, h, svc.GenerateSessionHash(otherPrompt))
	require.NotEqual(t, h, svc.GenerateSessionHash(otherSystem))
	require.NotEqual(t, h, svc.GenerateSessionHash(otherAPIKey))
	require.NotEqual(t, h, svc.GenerateSessionHash(otherIP))
}

func TestGenerateSessionHash_StableAnchorDisabledKeepsLegacyBehavior(t *testing.T) {
	svc := stableAnchorGateway(false)
	ctx := stableAnchorContext(22)
	round1 := mustParseSessionHashRequest(t, anthropicSessionBody("System", []any{msg("user", stableAnchorPrompt)}, ""), ctx)
	round2 := mustParseSessionHashRequest(t, anthropicSessionBody("System", []any{
		msg("user", stableAnchorPrompt), msg("assistant", "ok"), msg("user", "next"),
	}, ""), ctx)
	require.NotEqual(t, svc.GenerateSessionHash(round1), svc.GenerateSessionHash(round2))
}

func TestGenerateSessionHash_StableAnchorSkipsShortFirstUserMessage(t *testing.T) {
	svc := stableAnchorGateway(true)
	ctx := stableAnchorContext(22)
	round1 := mustParseSessionHashRequest(t, anthropicSessionBody("System", []any{msg("user", "hello")}, ""), ctx)
	round2 := mustParseSessionHashRequest(t, anthropicSessionBody("System", []any{
		msg("user", "hello"), msg("assistant", "hi"), msg("user", "how are you"),
	}, ""), ctx)
	require.NotEqual(t, svc.GenerateSessionHash(round1), svc.GenerateSessionHash(round2),
		"short generic first messages must keep the legacy full-message digest")
}

func TestGenerateSessionHash_StableAnchorPreservesExplicitPriority(t *testing.T) {
	svc := stableAnchorGateway(true)
	ctx := stableAnchorContext(22)
	metadata := "user_a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2_account__session_123e4567-e89b-12d3-a456-426614174000"
	withMetadata := mustParseSessionHashRequest(t, anthropicSessionBody("System", []any{msg("user", stableAnchorPrompt)}, metadata), ctx)
	require.Equal(t, "123e4567-e89b-12d3-a456-426614174000", svc.GenerateSessionHash(withMetadata))

	cacheable := map[string]any{"type": "text", "text": stableAnchorPrompt, "cache_control": map[string]any{"type": "ephemeral"}}
	withCacheControl := mustParseSessionHashRequest(t, anthropicSessionBody("System", []any{msg("user", []any{cacheable})}, ""), ctx)
	withoutCacheControl := mustParseSessionHashRequest(t, anthropicSessionBody("System", []any{msg("user", stableAnchorPrompt)}, ""), ctx)
	require.NotEqual(t, svc.GenerateSessionHash(withCacheControl), svc.GenerateSessionHash(withoutCacheControl),
		"cache_control content must still take precedence over the stable anchor")
}

func TestGenerateSessionHash_StableAnchorOnlyAppliesToAnthropicMessages(t *testing.T) {
	svc := stableAnchorGateway(true)
	ctx := stableAnchorContext(22)
	first := mustParseGeminiSessionHashRequest(t, geminiSessionBody(nil, []any{geminiMsg("user", stableAnchorPrompt)}), ctx)
	second := mustParseGeminiSessionHashRequest(t, geminiSessionBody(nil, []any{
		geminiMsg("user", stableAnchorPrompt), geminiMsg("assistant", "ok"), geminiMsg("user", "next"),
	}), ctx)
	require.NotEqual(t, svc.GenerateSessionHash(first), svc.GenerateSessionHash(second))

	responsesFirst := mustParseResponsesSessionHashRequest(t, `{"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"`+stableAnchorPrompt+`"}]}]}`, ctx)
	responsesSecond := mustParseResponsesSessionHashRequest(t, `{"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"`+stableAnchorPrompt+`"}]},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]},{"type":"message","role":"user","content":[{"type":"input_text","text":"next"}]}]}`, ctx)
	require.Equal(t, svc.GenerateSessionHash(responsesFirst), svc.GenerateSessionHash(responsesSecond),
		"Responses uses its existing input anchor and must keep its behavior unchanged")
}
