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

// SPEC-0043: the (user, sessionID) history key is superseded by the server
// derived scope. These tests pin the NEW canonical window shape and bounds —
// direct rewrite of the stage-1/2 pair, semantics preserved (entry encoding,
// 20-cap keeping newest, TTL window), NOT relaxed. Legacy-format compatibility
// is deliberately out of the model after the cutover (one-time void, FR-004).

func scopeTestUID() int64 { return 620000000 + int64(time.Now().UnixNano()%50000000) }

func cleanupScopeKeys(ctx context.Context, client *redis.Client, uid int64) {
	for _, pat := range []string{
		fmt.Sprintf("ai:sess:v2:{%d}*", uid),
		fmt.Sprintf("ai:prefs:applied:%d:*", uid),
	} {
		if keys, err := client.Keys(ctx, pat).Result(); err == nil && len(keys) > 0 {
			_ = client.Del(ctx, keys...).Err()
		}
	}
}

// TestScopeWindowCanonicalFormat: window list entries encode as
// "role\x00content" under ai:sess:v2:{uid}:<ScopeID>; Load decodes them and
// Append preserves the encoding, TTL and key stability.
func TestScopeWindowCanonicalFormat(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run the v2 window format test")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	uid := scopeTestUID()
	scope, err := deriveSessionScope(uid, false, nil, "", "scope-format")
	if err != nil {
		t.Fatal(err)
	}
	key := scope.windowKey()
	t.Cleanup(func() { cleanupScopeKeys(ctx, client, uid) })
	if err := client.Del(ctx, key).Err(); err != nil {
		t.Fatal(err)
	}
	// seed one entry with the canonical encoding
	if err := client.RPush(ctx, key, "assistant"+entrySep+"seeded-answer").Err(); err != nil {
		t.Fatal(err)
	}
	store := &redisSessionStore{client: client}
	msgs, err := store.Load(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 || msgs[0].Role != contract.RoleAssistant || msgs[0].Content != "seeded-answer" {
		t.Fatalf("seeded load = %+v", msgs)
	}
	if err := store.Append(ctx, scope, &contract.Message{Role: contract.RoleUser, Content: "new-question"}); err != nil {
		t.Fatal(err)
	}
	raw, err := client.LRange(ctx, key, 0, -1).Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 2 || raw[1] != "user"+entrySep+"new-question" {
		t.Fatalf("raw window entries = %q", raw)
	}
	if ttl, err := client.TTL(ctx, key).Result(); err != nil || ttl <= 0 || ttl > sessionTTL {
		t.Fatalf("window TTL = %v err=%v", ttl, err)
	}
	if ok, _ := client.Exists(ctx, scope.idxKey(), scope.smapKey(), scope.bySidKey()).Result(); ok != 3 {
		t.Fatalf("index structures missing (idx/smap/by-sid): exists=%d", ok)
	}
}

// TestScopeWindowCapsToMaxMessages covers SPEC-0007 #1 (20-message cap) on
// the scope store: appending beyond the window keeps exactly the most-recent
// scopeMaxMsgs entries and drops the OLDEST first (non-head coverage); TTL is
// re-armed on every append.
func TestScopeWindowCapsToMaxMessages(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run the scope cap integration test")
	}
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	uid := scopeTestUID()
	scope, err := deriveSessionScope(uid, false, nil, "", "scope-cap")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanupScopeKeys(ctx, client, uid) })

	store := &redisSessionStore{client: client}
	total := scopeMaxMsgs + 10
	for i := 0; i < total; i++ {
		if err := store.Append(ctx, scope, &contract.Message{
			Role: contract.RoleUser, Content: fmt.Sprintf("m-%02d", i),
		}); err != nil {
			t.Fatal(err)
		}
	}
	msgs, err := store.Load(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != scopeMaxMsgs {
		t.Fatalf("loaded = %d, want %d", len(msgs), scopeMaxMsgs)
	}
	if msgs[0].Content != fmt.Sprintf("m-%02d", total-scopeMaxMsgs) {
		t.Fatalf("first retained = %q, want the (total-max)-th item", msgs[0].Content)
	}
	if last := msgs[len(msgs)-1]; last.Content != fmt.Sprintf("m-%02d", total-1) {
		t.Fatalf("last = %q, want newest item", last.Content)
	}
	if ttl, err := client.TTL(ctx, scope.windowKey()).Result(); err != nil || ttl <= 0 || ttl > sessionTTL {
		t.Fatalf("TTL after churn = %v err=%v, want (0, %v]", ttl, err, sessionTTL)
	}
	if !strings.HasPrefix(scope.windowKey(), fmt.Sprintf("ai:sess:v2:{%d}:", uid)) {
		t.Fatal("window key lost its {uid} hash tag")
	}
}
