package handler

import (
	"io"
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// SupportHandler 在线反馈与客服（用户侧 + 坐席侧）。
type SupportHandler struct {
	svc *service.SupportService
	hub *supportHub
}

func NewSupportHandler(svc *service.SupportService) *SupportHandler {
	return &SupportHandler{svc: svc, hub: newSupportHub()}
}

func supportUser(c *gin.Context) int64 {
	subject, _ := middleware2.GetAuthSubjectFromContext(c)
	return subject.UserID
}

// RequireStaff 放行管理员和客服角色。
func (h *SupportHandler) RequireStaff(c *gin.Context) {
	role, _ := middleware2.GetUserRoleFromContext(c)
	if role != service.RoleAdmin && role != service.RoleSupport {
		middleware2.AbortWithError(c, http.StatusForbidden, "FORBIDDEN", "support staff only")
		return
	}
	c.Next()
}

func pathID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "invalid id")
		return 0, false
	}
	return id, true
}

func bindSupport(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	if err := c.ShouldBindJSON(v); err != nil {
		response.BadRequest(c, "invalid request body")
		return false
	}
	return true
}

func reply(c *gin.Context, data any, err error) {
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, data)
}

func (h *SupportHandler) CreateFeedback(c *gin.Context) {
	var in service.SupportFeedbackInput
	if !bindSupport(c, &in) {
		return
	}
	id, created, err := h.svc.CreateFeedback(c.Request.Context(), supportUser(c), in)
	reply(c, gin.H{"id": id, "status": "pending", "created_at": created}, err)
}

func (h *SupportHandler) MyFeedback(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	items, total, err := h.svc.ListFeedback(c.Request.Context(), service.SupportFeedbackFilter{UserID: supportUser(c), Page: page, PageSize: size})
	// 用户侧不返回处理人信息
	for _, it := range items {
		it.AssigneeID, it.AssigneeName = nil, nil
	}
	reply(c, gin.H{"items": items, "total": total, "page": page, "page_size": size}, err)
}

func (h *SupportHandler) MyFeedbackDetail(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	f, replies, _, err := h.svc.Feedback(c.Request.Context(), id, supportUser(c))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	f.AssigneeID, f.AssigneeName = nil, nil
	for i := range replies {
		replies[i].StaffID = 0
	}
	response.Success(c, struct {
		*service.SupportFeedback
		Replies []service.SupportReply `json:"replies"`
	}{f, replies})
}

func (h *SupportHandler) MarkRead(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	reply(c, gin.H{"message": "ok"}, h.svc.MarkFeedbackRead(c.Request.Context(), id, supportUser(c)))
}

func (h *SupportHandler) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.SupportMaxFile+64<<10)
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "file is required (max 5MB)")
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, service.SupportMaxFile+1))
	if err != nil {
		response.BadRequest(c, "failed to read file")
		return
	}
	url, mime, err := h.svc.SaveFile(c.Request.Context(), supportUser(c), data)
	reply(c, gin.H{"url": url, "name": header.Filename, "size": len(data), "mime": mime}, err)
}

// File 用 256 位随机 token 作为访问凭证，<img> 标签无法携带 Authorization。
func (h *SupportHandler) File(c *gin.Context) {
	data, mime, err := h.svc.File(c.Request.Context(), c.Param("token"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, max-age=86400")
	c.Header("Referrer-Policy", "no-referrer")
	c.Data(http.StatusOK, mime, data)
}

func (h *SupportHandler) AgentStatus(c *gin.Context) {
	n := h.hub.onlineStaff()
	response.Success(c, gin.H{"online": n > 0, "online_count": n})
}

// ---- 坐席 ----

func (h *SupportHandler) AdminListFeedback(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	f := service.SupportFeedbackFilter{
		Status: c.Query("status"), Type: c.Query("type"), Query: c.Query("q"),
		UnreadOnly: c.Query("unread_only") == "1", Page: page, PageSize: size,
	}
	if raw := c.Query("assignee_id"); raw == "me" {
		me := supportUser(c)
		f.Assignee = &me
	} else if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
		f.Assignee = &v
	}
	items, total, err := h.svc.ListFeedback(c.Request.Context(), f)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	for _, it := range items {
		it.UnreadReply = false
	}
	counts, err := h.svc.StatusCounts(c.Request.Context())
	reply(c, gin.H{"items": items, "total": total, "page": page, "page_size": size, "counts_by_status": counts}, err)
}

func (h *SupportHandler) adminFeedback(c *gin.Context, id int64) {
	f, replies, notes, err := h.svc.Feedback(c.Request.Context(), id, 0)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, struct {
		*service.SupportFeedback
		Notes   string                 `json:"internal_notes"`
		User    gin.H                  `json:"user"`
		Replies []service.SupportReply `json:"replies"`
	}{f, notes, gin.H{"id": f.UserID, "email": f.UserEmail, "display": f.UserDisplay}, replies})
}

func (h *SupportHandler) AdminFeedback(c *gin.Context) {
	if id, ok := pathID(c); ok {
		h.adminFeedback(c, id)
	}
}

func (h *SupportHandler) AdminReply(c *gin.Context) {
	id, ok := pathID(c)
	var in struct {
		ContentMD    string `json:"content_md"`
		TransitionTo string `json:"transition_to"`
	}
	if !ok || !bindSupport(c, &in) {
		return
	}
	r, status, err := h.svc.Reply(c.Request.Context(), id, supportUser(c), in.ContentMD, in.TransitionTo)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"id": r.ID, "status": status, "reply": r})
}

func (h *SupportHandler) AdminPatch(c *gin.Context) {
	id, ok := pathID(c)
	var in service.SupportPatch
	if !ok || !bindSupport(c, &in) {
		return
	}
	if err := h.svc.Patch(c.Request.Context(), id, in); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	h.adminFeedback(c, id)
}

func (h *SupportHandler) Staff(c *gin.Context) {
	items, err := h.svc.Staff(c.Request.Context())
	reply(c, gin.H{"items": items}, err)
}

func (h *SupportHandler) Sessions(c *gin.Context) {
	items, err := h.svc.Sessions(c.Request.Context(), c.Query("state"))
	reply(c, gin.H{"items": items}, err)
}

func (h *SupportHandler) Session(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	s, err := h.svc.Session(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	msgs, err := h.svc.Messages(c.Request.Context(), id, 200)
	h.svc.MarkSessionRead(c.Request.Context(), id)
	reply(c, gin.H{
		"session_id": s.SessionID, "state": s.State,
		"user":        gin.H{"id": s.UserID, "email": s.UserEmail, "display": s.UserDisplay},
		"assignee_id": s.AssigneeID, "assignee_name": s.AssigneeName, "started_at": s.StartedAt, "messages": msgs,
	}, err)
}

func (h *SupportHandler) Claim(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	s, err := h.svc.Claim(c.Request.Context(), id, supportUser(c))
	if err == nil {
		h.announceAssignee(c.Request.Context(), s)
	}
	reply(c, s, err)
}

func (h *SupportHandler) Transfer(c *gin.Context) {
	id, ok := pathID(c)
	var in struct {
		ToStaffID int64 `json:"to_staff_id"`
	}
	if !ok || !bindSupport(c, &in) {
		return
	}
	s, err := h.svc.Transfer(c.Request.Context(), id, in.ToStaffID)
	if err == nil {
		h.announceAssignee(c.Request.Context(), s)
	}
	reply(c, s, err)
}

func (h *SupportHandler) CloseSession(c *gin.Context) {
	id, ok := pathID(c)
	var in struct {
		Reason string `json:"reason"`
	}
	if !ok || !bindSupport(c, &in) {
		return
	}
	s, err := h.svc.Close(c.Request.Context(), id, in.Reason)
	if err == nil {
		h.hub.toStaff("session.closed", gin.H{"session_id": s.SessionID, "reason": "resolved"})
		h.hub.toUser(s.UserID, "session.closed", gin.H{"reason": "staff_end"})
	}
	reply(c, gin.H{"ok": true}, err)
}
