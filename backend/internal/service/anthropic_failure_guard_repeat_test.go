//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAnthropicFailureGuardRepeatedKnownAccountKeepsHandling(t *testing.T) {
	var guard anthropicFailureGuard
	key := anthropicFaultKey{group: 17, status: 401}
	now := time.Now()
	for id := int64(1); id <= anthropicFailureBudget; id++ {
		require.True(t, guard.record(key, id, now))
	}
	for round := 1; round <= 10; round++ {
		for id := int64(1); id <= anthropicFailureBudget; id++ {
			require.True(t, guard.record(key, id, now.Add(time.Duration(round)*time.Second)), "already-counted account still needs credential handling")
		}
		require.False(t, guard.record(key, 99, now.Add(time.Duration(round)*time.Second)), "the distinct-account budget must remain enforced")
	}
	require.Equal(t, anthropicFailureBudget, guard.windows[key].n)
	require.Equal(t, [anthropicFailureBudget]int64{1, 2, 3}, guard.windows[key].accounts)
}
