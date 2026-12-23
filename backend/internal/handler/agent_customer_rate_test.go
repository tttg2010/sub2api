package handler

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http/httptest"
	"strings"
	"testing"
)

type rateHandlerRepo struct {
	service.AgentCommissionRepository
	got   service.UpdateAgentCustomerRateInput
	err   error
	calls int
}

func (r *rateHandlerRepo) UpdateCustomerRate(_ context.Context, in service.UpdateAgentCustomerRateInput) (*service.AgentCustomerRateResult, error) {
	r.calls++
	r.got = in
	return &service.AgentCustomerRateResult{CustomerUserID: in.CustomerUserID, SaleRateBp: in.SaleRateBp}, r.err
}

type rateHandlerSettings struct{}

func (rateHandlerSettings) IsAgentCommissionEnabled(context.Context) bool { return true }
func (rateHandlerSettings) GetAgentDefaultBaseRateBp(context.Context) int { return 3000 }
func (rateHandlerSettings) GetAgentSupportWeChat(context.Context) service.AgentSupportContact {
	return service.AgentSupportContact{}
}
func TestAgentCustomerRateHandler(t *testing.T) {
	for _, tc := range []struct {
		name, body, id string
		user           int64
		err            error
		status, calls  int
	}{
		{"ok", `{"sale_rate_bp":4000,"expected_sale_rate_bp":3500,"agent_id":999,"actor_user_id":999}`, "20", 10, nil, 200, 1},
		{"unauth", `{}`, "20", 0, nil, 401, 0},
		{"bad-id", `{}`, "-1", 10, nil, 400, 0},
		{"missing", `{"sale_rate_bp":4000}`, "20", 10, nil, 400, 0},
		{"null", `{"sale_rate_bp":null,"expected_sale_rate_bp":3500}`, "20", 10, nil, 400, 0},
		{"decimal", `{"sale_rate_bp":4000.1,"expected_sale_rate_bp":3500}`, "20", 10, nil, 400, 0},
		{"string", `{"sale_rate_bp":"4000","expected_sale_rate_bp":3500}`, "20", 10, nil, 400, 0},
		{"conflict", `{"sale_rate_bp":4000,"expected_sale_rate_bp":3500}`, "20", 10, service.ErrAgentRateConflict, 409, 1},
		{"idor", `{"sale_rate_bp":4000,"expected_sale_rate_bp":3500}`, "20", 10, service.ErrAgentBindingNotFound, 404, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &rateHandlerRepo{err: tc.err}
			h := NewAgentCommissionUserHandler(service.NewAgentCommissionService(repo, rateHandlerSettings{}))
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("PATCH", "/", strings.NewReader(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Params = gin.Params{{Key: "customer_id", Value: tc.id}}
			if tc.user > 0 {
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: tc.user})
			}
			h.UpdateCustomerRate(c)
			require.Equal(t, tc.status, w.Code)
			require.Equal(t, tc.calls, repo.calls)
			if tc.calls > 0 {
				require.Equal(t, tc.user, repo.got.ActorUserID)
				require.Equal(t, int64(20), repo.got.CustomerUserID)
			}
		})
	}
}
