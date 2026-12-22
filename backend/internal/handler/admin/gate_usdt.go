package admin

import (
	"regexp"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

var gateUSDTTradeNo = regexp.MustCompile(`^gu_[0-9a-f]{32}$`)

// PreviewGateUSDTSettlement checks a transaction against an order without
// changing anything.
// GET /api/v1/admin/payment/gate-usdt/orders/:trade_no/settlement?tx_id=
func (h *PaymentHandler) PreviewGateUSDTSettlement(c *gin.Context) {
	tradeNo := c.Param("trade_no")
	if !gateUSDTTradeNo.MatchString(tradeNo) {
		response.BadRequest(c, "invalid trade number")
		return
	}
	preview, err := h.paymentService.PreviewGateUSDTSettlement(c.Request.Context(), tradeNo, c.Query("tx_id"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, preview)
}

// SettleGateUSDTOrder credits an order from a verified on-chain transaction.
// POST /api/v1/admin/payment/gate-usdt/orders/:trade_no/settle
func (h *PaymentHandler) SettleGateUSDTOrder(c *gin.Context) {
	// The legacy admin API key acts as the first administrator and skips the
	// permission catalog, so require a signed-in session explicitly.
	adminID := getAdminIDFromContext(c)
	if adminID <= 0 || c.GetString("auth_method") != service.AuditAuthMethodJWT {
		response.Forbidden(c, "a signed-in administrator is required")
		return
	}
	tradeNo := c.Param("trade_no")
	if !gateUSDTTradeNo.MatchString(tradeNo) {
		response.BadRequest(c, "invalid trade number")
		return
	}
	var req struct {
		TxID                string `json:"tx_id" binding:"required"`
		CreditAmount        string `json:"credit_amount" binding:"required"`
		ConfirmManualCredit bool   `json:"confirm_manual_credit"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "tx_id and credit_amount are required")
		return
	}
	result, err := h.paymentService.SettleGateUSDTOrder(c.Request.Context(), adminID, tradeNo, req.TxID, req.CreditAmount, req.ConfirmManualCredit)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

// ListGateUSDTOrders returns all USDT orders to an administrator.
// GET /api/v1/admin/payment/gate-usdt/orders
func (h *PaymentHandler) ListGateUSDTOrders(c *gin.Context) {
	page, pageSize := parseGateUSDTAdminPagination(c)
	if page == 0 {
		return
	}
	var userID int64
	if raw := c.Query("user_id"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			response.BadRequest(c, "user_id must be a positive integer")
			return
		}
		userID = parsed
	}
	orders, total, err := h.paymentService.AdminListGateUSDTOrders(c.Request.Context(), userID, page, pageSize, c.Query("status"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, orders, total, page, pageSize)
}

func parseGateUSDTAdminPagination(c *gin.Context) (int, int) {
	page, pageSize := response.ParsePagination(c)
	if raw := c.Query("page_size"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			response.BadRequest(c, "page_size must be between 1 and 100")
			return 0, 0
		}
		pageSize = parsed
	} else if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			response.BadRequest(c, "page_size must be between 1 and 100")
			return 0, 0
		}
		pageSize = parsed
	}
	return page, pageSize
}
