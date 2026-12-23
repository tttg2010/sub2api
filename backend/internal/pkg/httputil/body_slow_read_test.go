package httputil

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestSlowRequestBodyReadLogFields(t *testing.T) {
	core, logs := observer.New(zap.WarnLevel)
	req := httptest.NewRequest("POST", "/v1/messages?key=secret", nil)
	req.Header.Set("Authorization", "secret")
	req = req.WithContext(logger.IntoContext(req.Context(), zap.New(core).With(zap.String("request_id", "probe-1"))))
	logSlowRequestBodyRead(req, time.Now().Add(-2*time.Second), 123)
	req.Body = NewPrereadBody([]byte("secret"))
	_, err := ReadRequestBodyWithPrealloc(req)
	require.NoError(t, err)
	require.Equal(t, 1, logs.Len())
	entry := logs.All()[0]
	require.Equal(t, "gateway.request_body_read_slow", entry.Message)
	fields := entry.ContextMap()
	require.Len(t, fields, 4)
	require.Equal(t, "probe-1", fields["request_id"])
	require.Equal(t, int64(123), fields["body_bytes"])
	require.GreaterOrEqual(t, fields["read_ms"], int64(2000))
	require.Contains(t, fields, "content_encoding")
}

func TestShouldLogSlowRequestBodyRead(t *testing.T) {
	tests := []struct {
		name    string
		elapsed time.Duration
		want    bool
	}{
		{name: "fast", elapsed: 999 * time.Millisecond, want: false},
		{name: "threshold", elapsed: time.Second, want: true},
		{name: "slow", elapsed: 1500 * time.Millisecond, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldLogSlowRequestBodyRead(tt.elapsed); got != tt.want {
				t.Fatalf("shouldLogSlowRequestBodyRead(%s) = %v, want %v", tt.elapsed, got, tt.want)
			}
		})
	}
}
