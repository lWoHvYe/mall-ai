package ai

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestLimiterWithoutRedisIsNoop(t *testing.T) {
	l := newLimiter(nil, 0, 0)
	ok, err := l.Allow(context.Background(), 7)
	if err != nil || !ok {
		t.Fatalf("allow = %v, %v", ok, err)
	}
	l = newLimiter(nil, 1, time.Minute)
	if ok, err := l.Allow(context.Background(), 7); err != nil || !ok {
		t.Fatalf("allow = %v, %v", ok, err)
	}
}

func TestRedisLimiterWindowLimitAndFailClosed(t *testing.T) {
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run the Redis limiter test")
	}
	client := newTestRedisClient(addr)
	defer func() { _ = client.Close() }()
	ctx := context.Background()
	uid := time.Now().UnixNano()
	key := fmt.Sprintf("ai:rl:%d", uid)
	defer func() { _ = client.Del(context.Background(), key).Err() }()
	_ = client.Del(ctx, key).Err()

	l := newLimiter(client, 2, time.Minute)
	for i := 0; i < 2; i++ {
		ok, err := l.Allow(ctx, uid)
		if err != nil || !ok {
			t.Fatalf("allow[%d] = %v, %v", i, ok, err)
		}
	}
	if ok, err := l.Allow(ctx, uid); err != nil || ok {
		t.Fatalf("third allow = %v, %v; want denied", ok, err)
	}
	ttl, err := client.TTL(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 0 || ttl > time.Minute {
		t.Fatalf("window TTL = %v, want (0, 1m]", ttl)
	}
	if ok, err := l.Allow(ctx, 0); err == nil || ok {
		t.Fatalf("invalid user allow = %v, %v; want error", ok, err)
	}

	// A Redis failure must fail closed, not silently allow the user through.
	broken := newTestRedisClient(addr)
	_ = broken.Close()
	failing := newLimiter(broken, 2, time.Minute)
	if ok, err := failing.Allow(ctx, uid+1); err == nil || ok {
		t.Fatalf("redis failure allow = %v, %v; want error and deny", ok, err)
	}
}
