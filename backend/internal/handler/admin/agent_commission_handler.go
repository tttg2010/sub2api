package admin

import (
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// AgentCommissionHandler 承载 V1.2 代理佣金系统的管理端能力：
// 建立代理、管理报价（代购行为代理）、客服受理提现、推进状态、查看明细。
type AgentCommissionHandler struct {
	agents    *service.AgentCommissionService
	affiliate *service.AffiliateService
}

// NewAgentCommissionHandler 由 wire 注入。
func NewAgentCommissionHandler(agents *service.AgentCommissionService, affiliates ...*service.AffiliateService) *AgentCommissionHandler {
	var affiliate *service.AffiliateService
	if len(affiliates) > 0 {
		affiliate = affiliates[0]
	}
	return &AgentCommissionHandler{agents: agents, affiliate: affiliate}
}

// ensureEnabled 把功能开关统一拦截在最前。
func (h *AgentCommissionHandler) ensureEnabled(c *gin.Context) bool {
	if !h.agents.IsEnabled(c.Request.Context()) {
		response.ErrorFrom(c, service.ErrAgentFeatureDisabled)
		return false
	}
	return true
}

// ----------------------- 代理档案 ------------------------------------------------

type createAgentReq struct {
	UserID            int64  `json:"user_id" binding:"required"`
	Name              string `json:"name" binding:"required"`
	AllowMinRateBp    int    `json:"allow_min_rate_bp" binding:"required"`
	AllowMaxRateBp    int    `json:"allow_max_rate_bp" binding:"required"`
	DefaultSaleRateBp int    `json:"default_sale_rate_bp" binding:"required"`
	Contact           string `json:"contact"`
	Notes             string `json:"notes"`
	ContractVersion   string `json:"contract_version"`
}

// CreateAgent POST /admin/agent-commission/agents
func (h *AgentCommissionHandler) CreateAgent(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	var req createAgentReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}
	agent, err := h.agents.CreateAgent(c.Request.Context(), service.CreateAgentInput{
		UserID:            req.UserID,
		Name:              req.Name,
		ContractVersion:   req.ContractVersion,
		AllowMinRateBp:    req.AllowMinRateBp,
		AllowMaxRateBp:    req.AllowMaxRateBp,
		DefaultSaleRateBp: req.DefaultSaleRateBp,
		Contact:           req.Contact,
		Notes:             req.Notes,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, agent)
}

// ListAgents GET /admin/agent-commission/agents
func (h *AgentCommissionHandler) ListAgents(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	page, pageSize := response.ParsePagination(c)
	status := c.Query("status")
	agents, total, err := h.agents.ListAgents(c.Request.Context(), status, page, pageSize)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, agents, int64(total), page, pageSize)
}

// GetAgent GET /admin/agent-commission/agents/:id
func (h *AgentCommissionHandler) GetAgent(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	a, err := h.agents.GetAgent(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, a)
}

type updateAgentStatusReq struct {
	Status string `json:"status" binding:"required"`
}

// UpdateAgentStatus PATCH /admin/agent-commission/agents/:id/status
func (h *AgentCommissionHandler) UpdateAgentStatus(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req updateAgentStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}
	a, err := h.agents.UpdateAgentStatus(c.Request.Context(), service.UpdateAgentStatusInput{
		AgentID: id, Status: req.Status,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, a)
}

// updateAgentProfileReq 字段全部可选，缺省视为不改；折扣以基点传递。
// 零值 vs 不传的区分：允许前端传 `null` 代表不改，前端 Serializer 不发 key 的也视为不改。
type updateAgentProfileReq struct {
	Name              *string `json:"name"`
	AllowMinRateBp    *int    `json:"allow_min_rate_bp"`
	AllowMaxRateBp    *int    `json:"allow_max_rate_bp"`
	DefaultSaleRateBp *int    `json:"default_sale_rate_bp"`
	Contact           *string `json:"contact"`
	Notes             *string `json:"notes"`
	ContractVersion   *string `json:"contract_version"`
	PayoutAccount     *string `json:"payout_account"`
}

// UpdateAgentProfile PATCH /admin/agent-commission/agents/:id
// 管理员编辑代理档案（最低折扣、最高折扣、默认成交、联系方式、备注、合同版本、打款账号）。
// 终止态代理不允许修改；校验由 service 层完成（min ≤ default ≤ max、不低于平台底价）。
func (h *AgentCommissionHandler) UpdateAgentProfile(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req updateAgentProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}
	a, err := h.agents.UpdateAgentProfile(c.Request.Context(), service.UpdateAgentProfileInput{
		AgentID:           id,
		Name:              req.Name,
		AllowMinRateBp:    req.AllowMinRateBp,
		AllowMaxRateBp:    req.AllowMaxRateBp,
		DefaultSaleRateBp: req.DefaultSaleRateBp,
		Contact:           req.Contact,
		Notes:             req.Notes,
		ContractVersion:   req.ContractVersion,
		PayoutAccount:     req.PayoutAccount,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, a)
}

// ----------------------- 报价方案 ------------------------------------------------

type createOfferReq struct {
	Label      string `json:"label" binding:"required"`
	SaleRateBp int    `json:"sale_rate_bp" binding:"required"`
	MaxUses    int    `json:"max_uses"`
}

// CreateOffer POST /admin/agent-commission/agents/:id/offers
func (h *AgentCommissionHandler) CreateOffer(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req createOfferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}
	res, err := h.agents.CreateOffer(c.Request.Context(), service.CreateOfferInput{
		AgentID: id, Label: req.Label, SaleRateBp: req.SaleRateBp, MaxUses: req.MaxUses,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	affiliateCode := ""
	if h.affiliate != nil {
		if agent, agentErr := h.agents.GetAgent(c.Request.Context(), id); agentErr == nil {
			if detail, detailErr := h.affiliate.GetAffiliateDetail(c.Request.Context(), agent.UserID); detailErr == nil && detail != nil {
				affiliateCode = detail.AffCode
			}
		}
	}
	// token 只在创建时返回一次；aff_code 与旧邀请返利共用，兼容旧客户入口。
	response.Success(c, gin.H{"offer": res.Offer, "token": res.Token, "affiliate_code": affiliateCode})
}

// ListOffers GET /admin/agent-commission/agents/:id/offers
func (h *AgentCommissionHandler) ListOffers(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	offers, err := h.agents.ListOffers(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, offers)
}

// RevokeOffer DELETE /admin/agent-commission/agents/:id/offers/:offer_id
func (h *AgentCommissionHandler) RevokeOffer(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	agentID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	offerID, _ := strconv.ParseInt(c.Param("offer_id"), 10, 64)
	if err := h.agents.RevokeOffer(c.Request.Context(), agentID, offerID); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true})
}

// ----------------------- 代理视角客户/日账 ------------------------------------

// ListAgentCustomers GET /admin/agent-commission/agents/:id/customers
func (h *AgentCommissionHandler) ListAgentCustomers(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.agents.ListAgentCustomers(c.Request.Context(), id, page, pageSize)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, int64(total), page, pageSize)
}

// ListAgentStatements GET /admin/agent-commission/agents/:id/statements
func (h *AgentCommissionHandler) ListAgentStatements(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.agents.ListStatements(c.Request.Context(), id, page, pageSize)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, int64(total), page, pageSize)
}

// RecentCommissions GET /admin/agent-commission/agents/:id/recent-commissions?minutes=10&limit=50
func (h *AgentCommissionHandler) RecentCommissions(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	minutes, _ := strconv.Atoi(c.DefaultQuery("minutes", "10"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	window, err := h.agents.ListRecentCommissions(c.Request.Context(), id, minutes, limit)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, window)
}

// ----------------------- 提现受理 ---------------------------------------------

type registerWithdrawalReq struct {
	Ticket   string  `json:"ticket" binding:"required"`
	AgentID  int64   `json:"agent_id" binding:"required"`
	Amount   float64 `json:"amount" binding:"required"`
	Currency string  `json:"currency"`
	Memo     string  `json:"memo"`
}

// RegisterWithdrawal POST /admin/agent-commission/withdrawals
// 由客服内部登记，不扣款。
func (h *AgentCommissionHandler) RegisterWithdrawal(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	var req registerWithdrawalReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}
	subject, _ := middleware.GetAuthSubjectFromContext(c)
	ticket, err := h.agents.RegisterWithdrawal(c.Request.Context(), service.RegisterWithdrawalInput{
		Ticket:    req.Ticket,
		AgentID:   req.AgentID,
		Currency:  req.Currency,
		Amount:    req.Amount,
		CreatedBy: strconv.FormatInt(subject.UserID, 10),
		Memo:      req.Memo,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, ticket)
}

// ListWithdrawals GET /admin/agent-commission/withdrawals
func (h *AgentCommissionHandler) ListWithdrawals(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	page, pageSize := response.ParsePagination(c)
	agentID, _ := strconv.ParseInt(c.Query("agent_id"), 10, 64)
	state := c.Query("state")
	items, total, err := h.agents.ListWithdrawals(c.Request.Context(), service.WithdrawalFilter{
		AgentID: agentID, State: state, Page: page, PageSize: pageSize,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, int64(total), page, pageSize)
}

// GetWithdrawalEvents GET /admin/agent-commission/withdrawals/:id/events
func (h *AgentCommissionHandler) GetWithdrawalEvents(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	events, err := h.agents.ListWithdrawalEvents(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, events)
}

type transitionReq struct {
	ToState     string `json:"to_state" binding:"required"`
	Memo        string `json:"memo"`
	ExternalRef string `json:"external_ref"`
}

// TransitionWithdrawal POST /admin/agent-commission/withdrawals/:id/transition
// 单一入口驱动所有状态跃迁，强制走服务端校验。
func (h *AgentCommissionHandler) TransitionWithdrawal(c *gin.Context) {
	if !h.ensureEnabled(c) {
		return
	}
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req transitionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request: "+err.Error())
		return
	}
	subject, _ := middleware.GetAuthSubjectFromContext(c)
	role, _ := middleware.GetUserRoleFromContext(c)
	ticket, err := h.agents.TransitionWithdrawal(c.Request.Context(), service.TransitionWithdrawalInput{
		WithdrawalID: id,
		ToState:      strings.TrimSpace(req.ToState),
		Actor:        strconv.FormatInt(subject.UserID, 10),
		ActorRole:    role,
		Memo:         req.Memo,
		ExternalRef:  req.ExternalRef,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, ticket)
}
