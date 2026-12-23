package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type user25ContextRequestState struct {
	scope          string
	conversationID string
	lastAccountID  int64
	incoming       service.User25ContextSummary
	hasIncoming    bool
}

func (h *GatewayHandler) prepareUser25ContextState(c *gin.Context, userID int64, groupID *int64) (user25ContextRequestState, error) {
	state := user25ContextRequestState{
		scope:          service.User25ContextBusinessScope(groupID),
		conversationID: service.ExtractClientSessionID(c),
	}
	// This is an internal control header. Never forward it to any upstream,
	// including requests from users outside the opt-in account.
	if c != nil && c.Request != nil {
		defer c.Request.Header.Del(service.User25ContextHeaderName())
	}
	if userID != service.User25ContextOwnerID || state.scope == "" || state.conversationID == "" {
		return state, nil
	}
	// This header is accepted only after the authentication middleware has
	// established user_id=25. It is treated as untrusted data, stripped before
	// forwarding, and inserted as a non-instructional history block only after a
	// real account switch. It provides the controlled seed/update path for the
	// user-level and session handoff summaries.
	if raw := c.GetHeader(service.User25ContextHeaderName()); raw != "" {
		summary, present, err := service.ParseUser25ContextHeader(raw, state.scope, state.conversationID)
		if err != nil {
			return state, err
		}
		state.incoming, state.hasIncoming = summary, present
		c.Request.Header.Del(service.User25ContextHeaderName())
	}
	lastAccountID, err := h.gatewayService.GetUser25ContextLease(c.Request.Context(), userID, state.scope, state.conversationID)
	if err != nil && !errors.Is(err, service.ErrUser25ContextNotFound) {
		// A cache outage must not block ordinary forwarding. It only disables the
		// optional handoff for this request; the failure is observable in logs.
		requestLogger(c, "handler.gateway.messages", zap.Error(err)).Warn("user25_context.lease_read_failed")
	} else {
		state.lastAccountID = lastAccountID
	}
	return state, nil
}

func (h *GatewayHandler) maybeInjectUser25Context(c *gin.Context, userID int64, state user25ContextRequestState, selectedAccountID int64, body []byte) ([]byte, bool, error) {
	if userID != service.User25ContextOwnerID || state.lastAccountID <= 0 || selectedAccountID <= 0 ||
		selectedAccountID == state.lastAccountID || state.scope == "" || state.conversationID == "" {
		return body, false, nil
	}
	summary, err := h.gatewayService.LoadUser25ContextSummary(c.Request.Context(), userID, state.scope, state.conversationID)
	if err != nil {
		if !state.hasIncoming {
			return nil, false, fmt.Errorf("context handoff unavailable: %w", err)
		}
		summary = state.incoming
	}
	if !service.User25ContextShouldInject(userID, state.lastAccountID, selectedAccountID, state.conversationID, summary) {
		return body, false, nil
	}
	injected, err := service.InjectUser25ContextIntoAnthropicBody(body, summary)
	if err != nil {
		return nil, false, err
	}
	return injected, true, nil
}

func (h *GatewayHandler) maybeInjectUser25ContextChat(c *gin.Context, userID int64, state user25ContextRequestState, selectedAccountID int64, body []byte) ([]byte, bool, error) {
	if userID != service.User25ContextOwnerID || state.lastAccountID <= 0 || selectedAccountID <= 0 ||
		selectedAccountID == state.lastAccountID || state.scope == "" || state.conversationID == "" {
		return body, false, nil
	}
	summary, err := h.gatewayService.LoadUser25ContextSummary(c.Request.Context(), userID, state.scope, state.conversationID)
	if err != nil {
		if !state.hasIncoming {
			return nil, false, fmt.Errorf("context handoff unavailable: %w", err)
		}
		summary = state.incoming
	}
	if !service.User25ContextShouldInject(userID, state.lastAccountID, selectedAccountID, state.conversationID, summary) {
		return body, false, nil
	}
	injected, err := service.InjectUser25ContextIntoChatBody(body, summary)
	if err != nil {
		return nil, false, err
	}
	return injected, true, nil
}

func (h *GatewayHandler) maybeInjectUser25ContextResponses(c *gin.Context, userID int64, state user25ContextRequestState, selectedAccountID int64, body []byte) ([]byte, bool, error) {
	if userID != service.User25ContextOwnerID || state.lastAccountID <= 0 || selectedAccountID <= 0 ||
		selectedAccountID == state.lastAccountID || state.scope == "" || state.conversationID == "" {
		return body, false, nil
	}
	summary, err := h.gatewayService.LoadUser25ContextSummary(c.Request.Context(), userID, state.scope, state.conversationID)
	if err != nil {
		if !state.hasIncoming {
			return nil, false, fmt.Errorf("context handoff unavailable: %w", err)
		}
		summary = state.incoming
	}
	if !service.User25ContextShouldInject(userID, state.lastAccountID, selectedAccountID, state.conversationID, summary) {
		return body, false, nil
	}
	injected, err := service.InjectUser25ContextIntoResponsesBody(body, summary)
	if err != nil {
		return nil, false, err
	}
	return injected, true, nil
}

func (h *GatewayHandler) commitUser25ContextAfterSuccess(c *gin.Context, userID int64, state user25ContextRequestState, accountID int64) {
	if userID != service.User25ContextOwnerID || state.scope == "" || state.conversationID == "" || accountID <= 0 {
		return
	}
	commitCtx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 2*time.Second)
	defer cancel()
	var err error
	if state.hasIncoming {
		state.incoming.OwnerUserID = userID
		state.incoming.BusinessScope = state.scope
		state.incoming.ConversationID = state.conversationID
		err = h.gatewayService.SaveUser25Context(commitCtx, state.incoming, accountID)
	} else {
		err = h.gatewayService.CommitUser25ContextLease(commitCtx, userID, state.scope, state.conversationID, accountID)
	}
	if err != nil {
		requestLogger(c, "handler.gateway.messages", zap.Error(err), zap.Int64("account_id", accountID)).Warn("user25_context.commit_failed")
	}
}

func writeUser25ContextHandoffError(h *GatewayHandler, c *gin.Context, err error, streamStarted bool) {
	if h == nil || c == nil {
		return
	}
	h.handleStreamingAwareError(c, http.StatusConflict, "context_handoff_unavailable", err.Error(), streamStarted)
}
