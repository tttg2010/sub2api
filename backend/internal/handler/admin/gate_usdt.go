package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

// ListGateUSDTOrders returns all Gate USDT orders to an administrator.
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
