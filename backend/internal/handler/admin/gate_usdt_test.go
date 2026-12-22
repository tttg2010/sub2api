package admin

import (
	"net/http/httptest"
	"testing"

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
