package ai

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// TestRedisSessionStorePreservesLegacyFormat verifies the stage-1 compatibility
// claim that session history keeps its existing key and role\x00content format
// across the Eino upgrade (no scope-key change until stage 3).
func TestRedisSessionStorePreservesLegacyFormat(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run legacy session format compatibility test")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	uid := time.Now().UnixNano()
	sid := "stage1-compat"
	key := sessionKey(uid, sid)
	t.Cleanup(func() { _ = client.Del(context.Background(), key).Err() })
	if err := client.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	// Seed a pre-upgrade-format message exactly as the old implementation stored it.
	if err := client.RPush(ctx, key, "assistant\x00legacy-answer").Err(); err != nil {
		t.Fatal(err)
	}
	store := &redisSessionStore{client: client}
	msgs, err := store.Load(ctx, uid, sid)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Role != contract.RoleAssistant || msgs[0].Content != "legacy-answer" {
		t.Fatalf("legacy load = %+v", msgs)
	}
	if err := store.Append(ctx, uid, sid, &contract.Message{Role: contract.RoleUser, Content: "new-question"}); err != nil {
		t.Fatal(err)
	}
	raw, err := client.LRange(ctx, key, 0, -1).Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 2 || !strings.HasSuffix(raw[1], "\x00new-question") || !strings.HasPrefix(raw[1], "user\x00") {
		t.Fatalf("raw session values = %q", raw)
	}
	if ttl, err := client.TTL(ctx, key).Result(); err != nil || ttl <= 0 || ttl > sessionTTL {
		t.Fatalf("session TTL = %v err=%v", ttl, err)
	}
}

// TestRedisSessionStoreCapsToMaxMessages covers SPEC-0007 #1 (20-message
// history cap) on the real Redis seam: appending beyond the window keeps
// exactly the most-recent sessionMaxMsgs entries, drops the OLDEST first
// (non-head coverage), and (re)sets the 30-minute TTL on every append.
func TestRedisSessionStoreCapsToMaxMessages(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run the session cap integration test")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	uid := time.Now().UnixNano()
	sid := "stage2-cap"
	key := sessionKey(uid, sid)
	t.Cleanup(func() { _ = client.Del(context.Background(), key).Err() })

	store := &redisSessionStore{client: client}
	total := sessionMaxMsgs + 10
	for i := 0; i < total; i++ {
		if err := store.Append(ctx, uid, sid, &contract.Message{
			Role: contract.RoleUser, Content: fmt.Sprintf("m-%02d", i),
		}); err != nil {
			t.Fatal(err)
		}
	}
	msgs, err := store.Load(ctx, uid, sid)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != sessionMaxMsgs {
		t.Fatalf("loaded = %d, want %d", len(msgs), sessionMaxMsgs)
	}
	// oldest dropped, newest retained.
	if msgs[0].Content != fmt.Sprintf("m-%02d", total-sessionMaxMsgs) {
		t.Fatalf("first retained = %q, want the (total-max)-th item", msgs[0].Content)
	}
	if last := msgs[len(msgs)-1]; last.Content != fmt.Sprintf("m-%02d", total-1) {
		t.Fatalf("last = %q, want newest item m-%02d", last.Content, total-1)
	}
	ttl, err := client.TTL(ctx, key).Result()
	if err != nil || ttl <= 0 || ttl > sessionTTL {
		t.Fatalf("TTL after churn = %v err=%v, want (0, %v]", ttl, err, sessionTTL)
	}
}
