package routes

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// supportWSAuth 浏览器 WebSocket 不能带请求头，令牌放在 Sec-WebSocket-Protocol 的
// "jwt.<token>" 项里（不进 URL 和访问日志），之后复用标准 JWT 校验。
func supportWSAuth(c *gin.Context) {
	for _, p := range strings.Split(c.GetHeader("Sec-WebSocket-Protocol"), ",") {
		if token, ok := strings.CutPrefix(strings.TrimSpace(p), "jwt."); ok && token != "" {
			c.Request.Header.Set("Authorization", "Bearer "+token)
		}
	}
	c.Next()
}

// RegisterSupportRoutes 注册在线反馈与客服路由。
func RegisterSupportRoutes(
	v1 *gin.RouterGroup,
	h *handler.SupportHandler,
	jwtAuth middleware.JWTAuthMiddleware,
	settingService *service.SettingService,
	panelRateLimiter *middleware.PanelRateLimiter,
) {
	v1.GET("/support/files/:token", panelRateLimiter.PublicIP(), h.File)

	ws := v1.Group("/support/ws", supportWSAuth, gin.HandlerFunc(jwtAuth))
	ws.GET("/user", middleware.BackendModeUserGuard(settingService), h.UserWS)
	ws.GET("/staff", h.RequireStaff, h.StaffWS)

	user := v1.Group("/support", gin.HandlerFunc(jwtAuth), middleware.BackendModeUserGuard(settingService), panelRateLimiter.Global())
	user.POST("/feedback", h.CreateFeedback)
	user.GET("/feedback/mine", h.MyFeedback)
	user.GET("/feedback/:id", h.MyFeedbackDetail)
	user.POST("/feedback/:id/read", h.MarkRead)
	user.GET("/agent-status", h.AgentStatus)

	// 上传对用户和坐席都开放
	v1.POST("/support/upload", gin.HandlerFunc(jwtAuth), panelRateLimiter.Global(), h.Upload)

	staff := v1.Group("/support-desk", gin.HandlerFunc(jwtAuth), h.RequireStaff, panelRateLimiter.Global())
	staff.GET("/feedback", h.AdminListFeedback)
	staff.GET("/feedback/:id", h.AdminFeedback)
	staff.POST("/feedback/:id/reply", h.AdminReply)
	staff.PATCH("/feedback/:id", h.AdminPatch)
	staff.GET("/sessions", h.Sessions)
	staff.GET("/sessions/:id", h.Session)
	staff.POST("/sessions/:id/claim", h.Claim)
	staff.POST("/sessions/:id/transfer", h.Transfer)
	staff.POST("/sessions/:id/close", h.CloseSession)
	staff.GET("/staff", h.Staff)
}
