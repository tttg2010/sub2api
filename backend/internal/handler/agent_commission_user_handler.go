package handler

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// AgentCommissionUserHandler 提供代理视角查询、授权客户调价以及邀请令牌解析。
// 整个 V1.2 规则下，代理端没有任何写入资金的能力，对接客服线下受理。
type AgentCommissionUserHandler struct {
	agents    *service.AgentCommissionService
	affiliate *service.AffiliateService
}

// NewAgentCommissionUserHandler 由 wire 注入。
func NewAgentCommissionUserHandler(agents *service.AgentCommissionService, affiliates ...*service.AffiliateService) *AgentCommissionUserHandler {
	var affiliate *service.AffiliateService
	if len(affiliates) > 0 {
		affiliate = affiliates[0]
	}
	return &AgentCommissionUserHandler{agents: agents, affiliate: affiliate}
}

func (h *AgentCommissionUserHandler) ensureEnabled(c *gin.Context) bool {
	if !h.agents.IsEnabled(c.Request.Context()) {
		response.ErrorFrom(c, service.ErrAgentFeatureDisabled)
		return false
	}
	return true
}

// loadAgent 根据登录用户返回对应的代理档案；未开通则 404。
func (h *AgentCommissionUserHandler) loadAgent(c *gin.Context) (*service.Agent, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "authentication required")
		return nil, false
	}
	// 通过 repo 从 user_id 反查（服务层暴露 GetBinding 不合适；我们临时沿用 GetAgent by userID）
	// 走 Settings & Wallet 等都基于 agent.ID；为了保持服务层最小暴露，这里直接用底层仓储方法。
	// 若未来频繁需要此查询，可以在 service 层补一个 GetAgentByUser 方法。
	agent, err := h.agents.GetAgentByUserID(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return nil, false
	}
	return agent, true
}

// GetSelf GET /agent-commission/me
func (h *AgentCommissionUserHandler) GetSelf(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	a, ok := h.loadAgent(c)
	if !ok {
		return
	}
	response.Success(c, a)
}

// GetWallet GET /agent-commission/wallet
func (h *AgentCommissionUserHandler) GetWallet(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	a, ok := h.loadAgent(c)
	if !ok {
		return
	}
	currency := c.DefaultQuery("currency", service.AgentCommissionCurrencyUSD)
	w, err := h.agents.GetWallet(c.Request.Context(), a.ID, currency)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, w)
}

// RecentCommissions GET /agent-commission/recent-commissions?minutes=10&limit=50
// 返回代理本人近 N 分钟的实时佣金事件与统计，弥补 T+1 日结延迟。
// minutes 支持 1..1440，默认 10；limit 支持 1..500，默认 50。
func (h *AgentCommissionUserHandler) RecentCommissions(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	a, ok := h.loadAgent(c)
	if !ok {
		return
	}
	minutes, _ := strconv.Atoi(c.DefaultQuery("minutes", "10"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	window, err := h.agents.ListRecentCommissions(c.Request.Context(), a.ID, minutes, limit)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, window)
}

// ListStatements GET /agent-commission/statements
func (h *AgentCommissionUserHandler) ListStatements(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	a, ok := h.loadAgent(c)
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.agents.ListStatements(c.Request.Context(), a.ID, page, pageSize)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, int64(total), page, pageSize)
}

// ListCustomers GET /agent-commission/customers
func (h *AgentCommissionUserHandler) ListCustomers(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	a, ok := h.loadAgent(c)
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.agents.ListAgentCustomers(c.Request.Context(), a.ID, page, pageSize)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, int64(total), page, pageSize)
}

type updateAgentCustomerRateReq struct {
	SaleRateBp         *int `json:"sale_rate_bp" binding:"required"`
	ExpectedSaleRateBp *int `json:"expected_sale_rate_bp" binding:"required"`
}

// UpdateCustomerRate PATCH /agent-commission/customers/:customer_id/rate
func (h *AgentCommissionUserHandler) UpdateCustomerRate(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "authentication required")
		return
	}
	customerID, err := strconv.ParseInt(c.Param("customer_id"), 10, 64)
	if err != nil || customerID <= 0 {
		response.BadRequest(c, "invalid customer_id")
		return
	}
	var req updateAgentCustomerRateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "sale_rate_bp and expected_sale_rate_bp must be integers")
		return
	}
	res, err := h.agents.UpdateCustomerRate(c.Request.Context(), service.UpdateAgentCustomerRateInput{
		ActorUserID: subject.UserID, CustomerUserID: customerID,
		SaleRateBp: *req.SaleRateBp, ExpectedSaleRateBp: *req.ExpectedSaleRateBp,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, res)
}

// ListOffers GET /agent-commission/offers
func (h *AgentCommissionUserHandler) ListOffers(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	a, ok := h.loadAgent(c)
	if !ok {
		return
	}
	offers, err := h.agents.ListOffers(c.Request.Context(), a.ID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, offers)
}

type createOfferReq struct {
	Label      string `json:"label" binding:"required"`
	SaleRateBp int    `json:"sale_rate_bp" binding:"required"`
	MaxUses    int    `json:"max_uses"`
}

// CreateOffer POST /agent-commission/offers —— 代理自助在授权区间内发报价
func (h *AgentCommissionUserHandler) CreateOffer(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	a, ok := h.loadAgent(c)
	if !ok {
		return
	}
	var req createOfferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}
	res, err := h.agents.CreateOffer(c.Request.Context(), service.CreateOfferInput{
		AgentID: a.ID, Label: req.Label, SaleRateBp: req.SaleRateBp, MaxUses: req.MaxUses,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	// token 只返回一次；同时返回与旧邀请返利共用的 aff_code，方便客户复制或兼容旧入口。
	if h.affiliate != nil {
		if detail, detailErr := h.affiliate.GetAffiliateDetail(c.Request.Context(), a.UserID); detailErr == nil && detail != nil {
			res.AffiliateCode = detail.AffCode
		}
	}
	response.Success(c, gin.H{"offer": res.Offer, "token": res.Token, "affiliate_code": res.AffiliateCode})
}

// RevokeOffer DELETE /agent-commission/offers/:id
func (h *AgentCommissionUserHandler) RevokeOffer(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	a, ok := h.loadAgent(c)
	if !ok {
		return
	}
	offerID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.agents.RevokeOffer(c.Request.Context(), a.ID, offerID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}

// ListWithdrawals GET /agent-commission/withdrawals —— 代理只看本人的工单进度
func (h *AgentCommissionUserHandler) ListWithdrawals(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	a, ok := h.loadAgent(c)
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.agents.ListWithdrawals(c.Request.Context(), service.WithdrawalFilter{
		AgentID: a.ID, Page: page, PageSize: pageSize,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	// 代理端不需要内部备注；这里选择沿用结构体的 PayoutMemo 字段，由前端决定展示
	response.Paginated(c, items, int64(total), page, pageSize)
}

// GetSupportContact GET /agent-commission/support
// 返回客服微信号/二维码配置供「提现 · 加客服微信」弹窗使用。
func (h *AgentCommissionUserHandler) GetSupportContact(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	contact := h.agents.SupportContact(c.Request.Context())
	response.Success(c, gin.H{
		"handle": contact.Handle,
		"qr_url": contact.QRURL,
		"note":   contact.Note,
	})
}

type resolveInviteReq struct {
	Token string `json:"token" binding:"required"`
}

// ResolveInvite POST /invites/resolve —— 公开接口：
// 根据邀请令牌返回客户可见的报价摘要并建立短期注册意向。
// 不返回代理底价与真实佣金，不消费计数（计数在真正注册绑定时才扣）。
func (h *AgentCommissionUserHandler) ResolveInvite(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	var req resolveInviteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}
	resolved, err := h.agents.ResolveInvite(c.Request.Context(), req.Token)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{
		"agent_name":   resolved.AgentName,
		"offer_label":  resolved.OfferLabel,
		"sale_rate_bp": resolved.SaleRateBp,
		"intent_key":   resolved.IntentKey,
		"expires_at":   resolved.ExpiresAt,
	})
}
