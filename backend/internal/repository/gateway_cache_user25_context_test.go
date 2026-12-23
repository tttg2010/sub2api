package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestGatewayCacheUser25ContextVersionedTTLAndLease(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cache := NewGatewayCache(client)
	store, ok := cache.(service.User25ContextArchiveStore)
	require.True(t, ok)
	ctx := context.Background()

	profile := []byte(`{"owner_user_id":25,"profile":"lang=zh"}`)
	require.NoError(t, store.SetUser25ContextProfile(ctx, 25, "group:9", profile, 2, time.Minute))
	// A stale version cannot overwrite a newer summary.
	require.NoError(t, store.SetUser25ContextProfile(ctx, 25, "group:9", []byte(`{"profile":"old"}`), 1, time.Minute))
	got, err := store.GetUser25ContextProfile(ctx, 25, "group:9")
	require.NoError(t, err)
	require.Equal(t, string(profile), string(got))
	require.NoError(t, store.SetUser25ContextLease(ctx, 25, "group:9", "conv-a", 701, time.Minute))
	lease, err := store.GetUser25ContextLease(ctx, 25, "group:9", "conv-a")
	require.NoError(t, err)
	require.Equal(t, int64(701), lease)

	// Different user/scope/session keys do not alias.
	_, err = store.GetUser25ContextProfile(ctx, 26, "group:9")
	require.ErrorIs(t, err, service.ErrUser25ContextNotFound)
	_, err = store.GetUser25ContextSession(ctx, 25, "group:10", "conv-a")
	require.ErrorIs(t, err, service.ErrUser25ContextNotFound)

	key := buildUser25ContextKey("profile", 25, "group:9", "")
	require.Greater(t, mr.TTL(key), 50*time.Second)
}
