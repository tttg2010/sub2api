package handler

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAnthropicFailoverBudget(t *testing.T) {
	for _, budget := range []int{0, 1, 2, 10, 100} {
		fs := NewFailoverState(budget, false)
		for i, status := range []int{429, 503, 403} {
			action := fs.HandleFailoverError(context.Background(), &mockTempUnscheduler{}, int64(i+1), service.PlatformAnthropic, 0, &service.UpstreamFailoverError{StatusCode: status})
			if i == min(budget, 2) {
				require.Equal(t, FailoverExhausted, action)
				break
			}
			require.Equal(t, FailoverContinue, action)
		}
	}
}
