package admin

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func TestListGateUSDTOrdersRejectsInvalidFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, target := range []string{
		"/api/v1/admin/payment/gate-usdt/orders?user_id=0",
		"/api/v1/admin/payment/gate-usdt/orders?user_id=-1",
		"/api/v1/admin/payment/gate-usdt/orders?user_id=nope",
		"/api/v1/admin/payment/gate-usdt/orders?page_size=101",
	} {
		t.Run(target, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("GET", target, nil)
			(&PaymentHandler{}).ListGateUSDTOrders(c)
			if w.Code != 400 {
				t.Fatalf("status = %d, want 400", w.Code)
			}
		})
	}
}

func TestSettleGateUSDTOrderRequiresSignedInAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for method, want := range map[string]int{
		"":                                 403,
		service.AuditAuthMethodAdminAPIKey: 403,
		service.AuditAuthMethodJWT:         400, // passes the guard, then the empty body is rejected
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/", strings.NewReader("{}"))
		c.Params = gin.Params{{Key: "trade_no", Value: "gu_" + strings.Repeat("a", 32)}}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Set("auth_method", method)
		(&PaymentHandler{}).SettleGateUSDTOrder(c)
		if w.Code != want {
			t.Fatalf("auth_method %q: status = %d, want %d", method, w.Code, want)
		}
	}
}
