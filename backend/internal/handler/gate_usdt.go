package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

const gateUSDTMaxPayloadBytes = 16 << 10

var gateUSDTTradeNoPattern = regexp.MustCompile(`^gu_[0-9a-f]{32}$`)

// CreateGateUSDTOrder creates a direct Gate USDT balance recharge order.
// POST /api/v1/payment/gate-usdt/orders
func (h *PaymentHandler) CreateGateUSDTOrder(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}

	amount, ok := decodeGateUSDTAmount(c)
	if !ok {
		return
	}
	order, err := h.paymentService.CreateGateUSDTOrder(c.Request.Context(), subject.UserID, amount)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, order)
}

// GetGateUSDTOrder returns one Gate USDT order owned by the authenticated user.
// GET /api/v1/payment/gate-usdt/orders/:trade_no
func (h *PaymentHandler) GetGateUSDTOrder(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	tradeNo := c.Param("trade_no")
	if !gateUSDTTradeNoPattern.MatchString(tradeNo) {
		response.BadRequest(c, "Invalid Gate USDT trade number")
		return
	}
	order, err := h.paymentService.GetGateUSDTOrder(c.Request.Context(), subject.UserID, tradeNo)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if order == nil {
		response.NotFound(c, "Gate USDT order not found")
		return
	}
	response.Success(c, order)
}

// ListGateUSDTOrders returns the authenticated user's Gate USDT orders.
// GET /api/v1/payment/gate-usdt/orders
func (h *PaymentHandler) ListGateUSDTOrders(c *gin.Context) {
	subject, ok := requireAuth(c)
	if !ok {
		return
	}
	page, pageSize, ok := parseGateUSDTPage(c)
	if !ok {
		return
	}
	orders, total, err := h.paymentService.ListGateUSDTOrders(c.Request.Context(), subject.UserID, page, pageSize, c.Query("status"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, orders, total, page, pageSize)
}

// decodeGateUSDTAmount accepts exactly {"amount": positive integer}. It rejects
// unknown or duplicate fields, multiple JSON values, and oversized payloads.
func decodeGateUSDTAmount(c *gin.Context) (int64, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, gateUSDTMaxPayloadBytes)
	dec := json.NewDecoder(c.Request.Body)

	tok, err := dec.Token()
	if err != nil {
		response.BadRequest(c, "Invalid request payload")
		return 0, false
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		response.BadRequest(c, "Invalid request: body must be a JSON object")
		return 0, false
	}

	tok, err = dec.Token()
	if err != nil {
		response.BadRequest(c, "Invalid request payload")
		return 0, false
	}
	key, ok := tok.(string)
	if !ok || key != "amount" {
		response.BadRequest(c, "Invalid request: expected amount")
		return 0, false
	}

	var amount int64
	if err := dec.Decode(&amount); err != nil {
		response.BadRequest(c, "Invalid request: amount must be an integer")
		return 0, false
	}

	tok, err = dec.Token()
	if err != nil {
		response.BadRequest(c, "Invalid request payload")
		return 0, false
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '}' {
		response.BadRequest(c, "Invalid request: only amount is allowed")
		return 0, false
	}
	if err := requireJSONEOF(dec); err != nil {
		response.BadRequest(c, "Invalid request: multiple JSON values")
		return 0, false
	}
	if amount <= 0 {
		response.BadRequest(c, "amount must be a positive integer")
		return 0, false
	}
	return amount, true
}

func requireJSONEOF(dec *json.Decoder) error {
	var extra any
	err := dec.Decode(&extra)
	if err == io.EOF {
		return nil
	}
	if err == nil {
		return errors.New("multiple JSON values")
	}
	return err
}

func parseGateUSDTPage(c *gin.Context) (int, int, bool) {
	page, pageSize := response.ParsePagination(c)
	if raw := c.Query("page_size"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			response.BadRequest(c, "page_size must be between 1 and 100")
			return 0, 0, false
		}
		pageSize = value
	} else if raw := c.Query("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			response.BadRequest(c, "page_size must be between 1 and 100")
			return 0, 0, false
		}
		pageSize = value
	}
	return page, pageSize, true
}
