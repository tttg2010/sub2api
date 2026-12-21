// Package supportskel is a drop-in scaffold for the customer support backend.
//
// It is intentionally self-contained and does NOT compile against this project's
// ent/service/middleware wiring — the goal is to give the backend engineer a
// clear starting layout that already implements the HTTP shape expected by the
// frontend (see docs/support/api-contract.md and api-contract-admin.md).
//
// Steps to integrate:
//   1. Split these handlers into their actual homes:
//      - internal/handler/support_handler.go              (User side REST)
//      - internal/handler/admin/support_feedback_handler.go
//      - internal/handler/admin/support_session_handler.go
//      - internal/handler/support_ws.go                   (User WebSocket)
//      - internal/handler/admin/support_staff_ws.go       (Staff WebSocket)
//      - internal/service/support_hub.go                  (Connection hub)
//   2. Replace the TODO repository calls with ent queries.
//   3. Mount the routes as shown in backend-implementation.md § 3.
//   4. Add middleware.RequireSupportStaff() per § 4.
package supportskel

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// =============================================================================
// Shared types
// =============================================================================

type FeedbackType string

const (
	FTBug         FeedbackType = "bug"
	FTFeature     FeedbackType = "feature"
	FTPerformance FeedbackType = "performance"
	FTOther       FeedbackType = "other"
)

type FeedbackStatus string

const (
	FSPending    FeedbackStatus = "pending"
	FSProcessing FeedbackStatus = "processing"
	FSReplied    FeedbackStatus = "replied"
	FSClosed     FeedbackStatus = "closed"
)

type FeedbackMeta struct {
	URL        string `json:"url,omitempty"`
	UA         string `json:"ua,omitempty"`
	Viewport   string `json:"viewport,omitempty"`
	Locale     string `json:"locale,omitempty"`
	AppVersion string `json:"app_version,omitempty"`
}

type FeedbackCreateReq struct {
	Type         FeedbackType `json:"type" binding:"required,oneof=bug feature performance other"`
	Title        string       `json:"title" binding:"required,min=1,max=160"`
	Content      string       `json:"content" binding:"required,min=1,max=2000"`
	Attachments  []string     `json:"attachments"`
	ContactEmail string       `json:"contact_email"`
	Meta         FeedbackMeta `json:"meta"`
}

// =============================================================================
// User-side REST handlers
// =============================================================================

type SupportHandler struct {
	Repo    SupportRepo
	Hub     *Hub
	MaxFree int // anonymous rate limit
}

func (h *SupportHandler) CreateFeedback(c *gin.Context) {
	var req FeedbackCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", err.Error())
		return
	}
	userID, authed := currentUserID(c)
	if !authed && req.ContactEmail == "" {
		writeError(c, http.StatusBadRequest, "CONTACT_EMAIL_REQUIRED", "contact_email is required for anonymous feedback")
		return
	}
	// Rate limit: 5 per 10 min per user (or per IP for anonymous).
	if !h.Hub.rateLimiter.Allow(rateFeedbackKey(userID, c.ClientIP()), 5, 10*time.Minute) {
		writeError(c, http.StatusTooManyRequests, "RATE_LIMITED", "too many feedback submissions")
		return
	}

	id, err := h.Repo.CreateFeedback(c, userID, req)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"id":         id,
		"status":     FSPending,
		"created_at": time.Now().UTC().Format(time.RFC3339),
	})
}

func (h *SupportHandler) ListMyFeedback(c *gin.Context) {
	userID, authed := currentUserID(c)
	if !authed {
		writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "login required")
		return
	}
	page := parseIntDefault(c.Query("page"), 1)
	pageSize := parseIntDefault(c.Query("page_size"), 20)
	items, total, err := h.Repo.ListUserFeedback(c, userID, page, pageSize)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"items": items, "total": total, "page": page, "page_size": pageSize,
	})
}

func (h *SupportHandler) GetMyFeedback(c *gin.Context) {
	userID, _ := currentUserID(c)
	id := parseInt64(c.Param("id"))
	detail, err := h.Repo.GetUserFeedback(c, userID, id)
	if err != nil {
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *SupportHandler) MarkFeedbackRead(c *gin.Context) {
	userID, _ := currentUserID(c)
	id := parseInt64(c.Param("id"))
	if err := h.Repo.MarkUserFeedbackRead(c, userID, id); err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}

func (h *SupportHandler) GetAgentStatus(c *gin.Context) {
	// Cache this in Redis for 30s.
	status, _ := h.Repo.AgentStatusSnapshot(c)
	c.JSON(http.StatusOK, status)
}

func (h *SupportHandler) GetFAQ(c *gin.Context) {
	locale := c.DefaultQuery("locale", "en")
	items := h.Repo.FAQByLocale(c, locale)
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *SupportHandler) Upload(c *gin.Context) {
	// Validate size <= 5MB, mime in {image/*, application/pdf}.
	// Call h.Repo.StoreAttachment() → get CDN URL.
	// Return { url, name, size, mime }.
	c.JSON(http.StatusNotImplemented, gin.H{"todo": "wire to existing CDN uploader"})
}

// =============================================================================
// Admin feedback handlers
// =============================================================================

type AdminSupportHandler struct {
	Repo SupportRepo
	Hub  *Hub
	MD   MarkdownRenderer
}

func (h *AdminSupportHandler) ListFeedback(c *gin.Context) {
	page := parseIntDefault(c.Query("page"), 1)
	size := parseIntDefault(c.Query("page_size"), 20)
	filter := FeedbackListFilter{
		Status:     FeedbackStatus(c.Query("status")),
		Type:       FeedbackType(c.Query("type")),
		Q:          c.Query("q"),
		AssigneeID: c.Query("assignee_id"),
		UnreadOnly: c.Query("unread_only") == "1",
	}
	items, total, counts, err := h.Repo.AdminListFeedback(c, filter, page, size)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"items":             items,
		"total":             total,
		"page":              page,
		"page_size":         size,
		"counts_by_status":  counts,
	})
}

func (h *AdminSupportHandler) GetFeedback(c *gin.Context) {
	id := parseInt64(c.Param("id"))
	detail, err := h.Repo.AdminGetFeedback(c, id)
	if err != nil {
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
		return
	}
	c.JSON(http.StatusOK, detail)
}

type ReplyReq struct {
	ContentMD    string          `json:"content_md" binding:"required,min=1,max=8000"`
	TransitionTo *FeedbackStatus `json:"transition_to,omitempty"`
}

func (h *AdminSupportHandler) Reply(c *gin.Context) {
	id := parseInt64(c.Param("id"))
	staffID, _ := currentUserID(c)
	var req ReplyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", err.Error())
		return
	}
	html := h.MD.Render(req.ContentMD)
	reply, status, err := h.Repo.AdminAddReply(c, id, staffID, req.ContentMD, html, req.TransitionTo)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	// Notify user if they are online.
	h.Hub.NotifyUserFeedbackReply(reply.FeedbackID, reply)
	c.JSON(http.StatusCreated, gin.H{
		"id":     reply.ID,
		"status": status,
		"reply":  reply,
	})
}

type PatchFeedbackReq struct {
	Status         *FeedbackStatus `json:"status,omitempty"`
	AssigneeID     *int64          `json:"assignee_id,omitempty"`
	InternalNotes  *string         `json:"internal_notes,omitempty"`
	Priority       *string         `json:"priority,omitempty"`
}

func (h *AdminSupportHandler) PatchFeedback(c *gin.Context) {
	id := parseInt64(c.Param("id"))
	var req PatchFeedbackReq
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", err.Error())
		return
	}
	detail, err := h.Repo.AdminPatchFeedback(c, id, req)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	c.JSON(http.StatusOK, detail)
}

type BulkReq struct {
	IDs        []int64 `json:"ids" binding:"required,min=1"`
	Action     string  `json:"action" binding:"required,oneof=close assign"`
	AssigneeID int64   `json:"assignee_id"`
}

func (h *AdminSupportHandler) BulkFeedback(c *gin.Context) {
	var req BulkReq
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", err.Error())
		return
	}
	updated, err := h.Repo.AdminBulkFeedback(c, req)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL", err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": updated})
}

// =============================================================================
// Admin session (chat) handlers
// =============================================================================

func (h *AdminSupportHandler) ListSessions(c *gin.Context) {
	state := c.DefaultQuery("state", "all")
	items, err := h.Repo.AdminListSessions(c, state)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL", err.Error()); return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *AdminSupportHandler) GetSession(c *gin.Context) {
	id := c.Param("id")
	limit := parseIntDefault(c.Query("limit"), 100)
	before := c.Query("before_msg_id")
	detail, err := h.Repo.AdminGetSession(c, id, limit, before)
	if err != nil {
		writeError(c, http.StatusNotFound, "NOT_FOUND", err.Error()); return
	}
	c.JSON(http.StatusOK, detail)
}

func (h *AdminSupportHandler) ClaimSession(c *gin.Context) {
	id := c.Param("id")
	staffID, _ := currentUserID(c)
	staffName, _ := currentUserDisplay(c)
	// Use INSERT ... ON DUPLICATE KEY or UPDATE WHERE assignee_id IS NULL for atomicity.
	summary, err := h.Repo.AdminClaimSession(c, id, staffID, staffName)
	if err != nil {
		writeError(c, http.StatusConflict, "ALREADY_CLAIMED", err.Error()); return
	}
	h.Hub.NotifySessionClaimed(id, staffID, staffName)
	c.JSON(http.StatusOK, summary)
}

type TransferReq struct {
	ToStaffID int64 `json:"to_staff_id" binding:"required"`
}

func (h *AdminSupportHandler) TransferSession(c *gin.Context) {
	id := c.Param("id")
	var req TransferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest, "VALIDATION_FAILED", err.Error()); return
	}
	summary, err := h.Repo.AdminTransferSession(c, id, req.ToStaffID)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL", err.Error()); return
	}
	h.Hub.NotifySessionTransferred(id, summary)
	c.JSON(http.StatusOK, summary)
}

type CloseReq struct {
	Reason string `json:"reason"`
}

func (h *AdminSupportHandler) CloseSession(c *gin.Context) {
	id := c.Param("id")
	var req CloseReq
	_ = c.ShouldBindJSON(&req)
	if err := h.Repo.AdminCloseSession(c, id, req.Reason); err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL", err.Error()); return
	}
	h.Hub.NotifySessionClosed(id, req.Reason)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AdminSupportHandler) ListStaff(c *gin.Context) {
	items, err := h.Repo.ListStaff(c)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "INTERNAL", err.Error()); return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// =============================================================================
// Interfaces to implement with ent
// =============================================================================

type SupportRepo interface {
	CreateFeedback(c *gin.Context, userID *int64, req FeedbackCreateReq) (int64, error)
	ListUserFeedback(c *gin.Context, userID int64, page, pageSize int) (interface{}, int, error)
	GetUserFeedback(c *gin.Context, userID, id int64) (interface{}, error)
	MarkUserFeedbackRead(c *gin.Context, userID, id int64) error
	AgentStatusSnapshot(c *gin.Context) (interface{}, error)
	FAQByLocale(c *gin.Context, locale string) []interface{}
	StoreAttachment(c *gin.Context, data []byte, mime string) (string, error)

	AdminListFeedback(c *gin.Context, f FeedbackListFilter, page, size int) (interface{}, int, interface{}, error)
	AdminGetFeedback(c *gin.Context, id int64) (interface{}, error)
	AdminAddReply(c *gin.Context, id, staffID int64, md, html string, transitionTo *FeedbackStatus) (*Reply, FeedbackStatus, error)
	AdminPatchFeedback(c *gin.Context, id int64, req PatchFeedbackReq) (interface{}, error)
	AdminBulkFeedback(c *gin.Context, req BulkReq) (int, error)

	AdminListSessions(c *gin.Context, state string) (interface{}, error)
	AdminGetSession(c *gin.Context, id string, limit int, beforeMsgID string) (interface{}, error)
	AdminClaimSession(c *gin.Context, id string, staffID int64, staffName string) (interface{}, error)
	AdminTransferSession(c *gin.Context, id string, toStaffID int64) (interface{}, error)
	AdminCloseSession(c *gin.Context, id, reason string) error
	ListStaff(c *gin.Context) (interface{}, error)
}

type FeedbackListFilter struct {
	Status     FeedbackStatus
	Type       FeedbackType
	Q          string
	AssigneeID string
	UnreadOnly bool
}

type Reply struct {
	ID          int64          `json:"id"`
	FeedbackID  int64          `json:"-"`
	From        string         `json:"from"`
	StaffID     int64          `json:"staff_id,omitempty"`
	StaffName   string         `json:"staff_name,omitempty"`
	ContentMD   string         `json:"content_md"`
	ContentHTML string         `json:"content_html"`
	CreatedAt   time.Time      `json:"created_at"`
}

// =============================================================================
// Helpers (replace with your project's conventions)
// =============================================================================

func writeError(c *gin.Context, code int, errCode, msg string) {
	c.AbortWithStatusJSON(code, gin.H{
		"error": gin.H{"code": errCode, "message": msg},
	})
}

func currentUserID(c *gin.Context) (int64, bool) {
	v, ok := c.Get("user_id")
	if !ok { return 0, false }
	id, ok := v.(int64)
	return id, ok
}

func currentUserDisplay(c *gin.Context) (string, bool) {
	v, ok := c.Get("user_display")
	if !ok { return "", false }
	s, ok := v.(string)
	return s, ok
}

func parseIntDefault(s string, d int) int {
	// implement
	return d
}

func parseInt64(s string) int64 {
	// implement
	return 0
}

func rateFeedbackKey(userID int64, ip string) string {
	if userID != 0 { return "fb:u:" + i2s(userID) }
	return "fb:ip:" + ip
}

func i2s(int64) string { return "" }

// MarkdownRenderer: goldmark + bluemonday wrapper.
type MarkdownRenderer interface {
	Render(md string) string
}

// Hub is the shared in-process event bus between user WS and staff WS.
// Methods used by handlers above are stubbed; implement them with channels.
type Hub struct {
	rateLimiter interface {
		Allow(key string, n int, window time.Duration) bool
	}
}

func (h *Hub) NotifyUserFeedbackReply(feedbackID int64, reply *Reply)             {}
func (h *Hub) NotifySessionClaimed(sessionID string, staffID int64, name string)  {}
func (h *Hub) NotifySessionTransferred(sessionID string, summary interface{})     {}
func (h *Hub) NotifySessionClosed(sessionID, reason string)                       {}
