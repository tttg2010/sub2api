package handler

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestDecodeGateUSDTAmountStrictObject(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name string
		body string
		want int64
		ok   bool
	}{
		{name: "valid", body: `{"amount":12}`, want: 12, ok: true},
		{name: "reject unknown field", body: `{"amount":12,"foo":1}`},
		{name: "reject duplicate field", body: `{"amount":12,"amount":13}`},
		{name: "reject second value", body: `{"amount":12}{}`},
		{name: "reject decimal", body: `{"amount":12.5}`},
		{name: "reject zero", body: `{"amount":0}`},
		{name: "reject negative", body: `{"amount":-1}`},
		{name: "reject non-object", body: `12`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/", strings.NewReader(tt.body))
			got, ok := decodeGateUSDTAmount(c)
			if ok != tt.ok || (ok && got != tt.want) {
				t.Fatalf("decodeGateUSDTAmount() = (%d, %v), want (%d, %v)", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestDecodeGateUSDTAmountRejectsLongPayload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/", strings.NewReader(`{"amount":1}`+strings.Repeat(" ", gateUSDTMaxPayloadBytes)))
	if _, ok := decodeGateUSDTAmount(c); ok {
		t.Fatal("expected oversized payload to be rejected")
	}
}
