package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGateUSDTAdminPermissionIsIndependent(t *testing.T) {
	policy := adminaccess.Policy{GlobalPermissions: []string{"payment.read"}}
	require.False(t, adminaccess.RouteAllowed(policy, "GET", "/api/v1/admin/payment/gate-usdt/orders"), "legacy payment.read must not grant Gate USDT access")
	policy.GlobalPermissions = []string{"payment.gate_usdt.read"}
	require.True(t, adminaccess.RouteAllowed(policy, "GET", "/api/v1/admin/payment/gate-usdt/orders"))
	require.False(t, adminaccess.RouteAllowed(policy, "POST", "/api/v1/admin/payment/gate-usdt/orders"))
	// No access key may credit balances, whatever it has been granted.
	for _, p := range adminaccess.PermissionCatalog() {
		policy.GlobalPermissions = append(policy.GlobalPermissions, p.ID)
	}
	require.False(t, adminaccess.RouteAllowed(policy, "POST", "/api/v1/admin/payment/gate-usdt/orders/:trade_no/settle"))
	require.False(t, adminaccess.RouteAllowed(policy, "GET", "/api/v1/admin/payment/gate-usdt/orders/:trade_no/settlement"))
}

func TestGateUSDTNoPublicOrMutationFallback(t *testing.T) {
	r := gin.New()
	RegisterPaymentRoutes(r.Group("/api/v1"), &handler.PaymentHandler{}, &handler.PaymentWebhookHandler{}, &admin.PaymentHandler{},
		func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) },
		func(c *gin.Context) { c.AbortWithStatus(http.StatusForbidden) },
		func(c *gin.Context) { c.Next() }, nil, nil, nil)
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"POST", "/payment/gate-usdt/orders", 401},
		{"GET", "/payment/gate-usdt/orders", 401},
		{"GET", "/payment/gate-usdt/orders/gu_123", 401},
		{"GET", "/admin/payment/gate-usdt/orders", 403},
		{"POST", "/admin/payment/gate-usdt/orders", 404},
		{"POST", "/admin/payment/gate-usdt/orders/gu_123/settle", 403},
		{"GET", "/admin/payment/gate-usdt/orders/gu_123/settlement", 403},
		{"POST", "/payment/gate-usdt/orders/gu_123/settle", 404},
		{"POST", "/payment/webhook/gate-usdt", 404},
		{"POST", "/admin/payment/gate-usdt/orders/gu_123/retry", 404},
		{"POST", "/admin/payment/gate-usdt/orders/gu_123/refund", 404},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, "/api/v1"+tc.path, nil))
		require.Equal(t, tc.status, w.Code, tc.path)
	}
}
