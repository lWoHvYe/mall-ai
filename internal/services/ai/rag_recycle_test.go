package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// SPEC-0048 T012 red group (recycle = NEW behavior => genuinely red:
// RecycleRetiredVersions does not exist yet). Semantics per data-model §3 /
// research R-3 (B1/B2): executor = build Job only; a version is deleted iff
// (retired beyond grace OR unregistered orphan whose name-timestamp is beyond
// grace) AND it is outside the six-set guard {pointer, alias target, registry
// members, just-retired (inside grace), unparseable orphans, in-progress}.

func recycleTestRedis(t *testing.T) context.Context {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR required")
	}
	return context.Background()
}

func TestRAGRecycleRetiredVersions(t *testing.T) {
	ctx := recycleTestRedis(t)
	client := newTestRedisClient(os.Getenv("TEST_REDIS_ADDR"))
	defer func() { _ = client.Close() }()

	base := "ai_kb_rcy_" + fmt.Sprint(time.Now().UnixNano())
	alias := base + "_current"
	pointerKey := base + ":current"
	retiredKey := ragRetiredKey(base)
	now := time.Now()

	mkVersion := func(name string) {
		if err := client.Do(ctx, "FT.CREATE", name, "ON", "HASH", "PREFIX", "1", name+":",
			"SCHEMA", "title", "TEXT").Err(); err != nil {
			t.Fatal(err)
		}
		if err := client.HSet(ctx, name+":product:1", "title", "x").Err(); err != nil {
			t.Fatal(err)
		}
	}
	register := func(name string, ts int64) {
		data, _ := json.Marshal(ragVersion{Index: name, Prefix: name + ":", CreatedAt: ts})
		if err := client.SAdd(ctx, "ai:rag:versions", string(data)).Err(); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		names, _ := client.Do(ctx, "FT._LIST").StringSlice()
		for _, n := range names {
			if strings.HasPrefix(n, base) {
				_ = client.Do(ctx, "FT.DROPINDEX", n).Err()
			}
		}
		keys, _ := client.Keys(ctx, base+"*").Result()
		if len(keys) > 0 {
			_ = client.Del(ctx, keys...).Err()
		}
		members, _ := client.SMembers(ctx, "ai:rag:versions").Result()
		for _, m := range members {
			if strings.Contains(m, base) {
				_ = client.SRem(ctx, "ai:rag:versions", m).Err()
			}
		}
	})

	vOld := fmt.Sprintf("%s_v%d", base, now.Add(-2*time.Hour).UnixNano())     // retired beyond grace -> DELETE
	vJust := fmt.Sprintf("%s_v%d", base, now.Add(-1*time.Hour).UnixNano())    // retired NOW -> inside grace -> keep
	vLive := fmt.Sprintf("%s_v%d", base, now.Add(-time.Minute).UnixNano())    // pointer/alias target -> keep
	vProg := fmt.Sprintf("%s_v%d", base, now.Add(-30*time.Second).UnixNano()) // registered dual-write target -> keep
	vFresh := fmt.Sprintf("%s_v%d", base, now.UnixNano())                     // unregistered orphan, fresh -> keep
	vBad := base + "_vx_old"                                                  // unparseable -> skipped
	for _, v := range []string{vOld, vJust, vLive, vProg, vFresh, vBad} {
		mkVersion(v)
	}
	if err := client.Do(ctx, "FT.ALIASADD", alias, vLive).Err(); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(ragVersion{Index: vLive, Prefix: vLive + ":", CreatedAt: now.Unix()})
	if err := client.Set(ctx, pointerKey, string(data), 0).Err(); err != nil {
		t.Fatal(err)
	}
	register(vLive, now.Unix())
	register(vProg, now.Unix()-30)
	zadd := func(member string, ts time.Time) {
		if err := client.ZAdd(ctx, retiredKey, goredis.Z{Score: float64(ts.Unix()), Member: member}).Err(); err != nil {
			t.Fatal(err)
		}
	}
	zadd(vOld, now.Add(-2*time.Hour))
	zadd(vJust, now) // just retired -> protected by grace

	stats, err := RecycleRetiredVersions(ctx, client, base, now, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Do(ctx, "FT.INFO", vOld).Err(); err == nil {
		t.Fatal("vOld (retired beyond grace, outside guards) must be recycled")
	}
	if keys := client.Keys(ctx, vOld+":*"); len(keys.Val()) != 0 {
		t.Fatalf("vOld keys leaked: %v", keys.Val())
	}
	for _, keep := range []string{vJust, vLive, vProg, vFresh, vBad} {
		if err := client.Do(ctx, "FT.INFO", keep).Err(); err != nil {
			t.Fatalf("%s must survive this sweep", keep)
		}
	}
	if stats.Deleted != 1 || stats.Skipped < 1 {
		t.Fatalf("stats=%+v want Deleted=1 Skipped>=1 (unparseable)", stats)
	}
	members, _ := client.SMembers(ctx, "ai:rag:versions").Result()
	for _, m := range members {
		if strings.Contains(m, vOld) {
			t.Fatal("registry must drop recycled version")
		}
	}
	if zs, _ := client.ZRange(ctx, retiredKey, 0, -1).Result(); len(zs) != 1 || zs[0] != vJust {
		t.Fatalf("retired zset must lose recycled member, keep in-grace one: %v", zs)
	}
}

func TestRAGRecycleEmptyWorld(t *testing.T) {
	ctx := recycleTestRedis(t)
	client := newTestRedisClient(os.Getenv("TEST_REDIS_ADDR"))
	defer func() { _ = client.Close() }()
	base := "ai_kb_rcy_" + fmt.Sprint(time.Now().UnixNano())
	stats, err := RecycleRetiredVersions(ctx, client, base, time.Now(), 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Deleted != 0 || stats.Failed != 0 {
		t.Fatalf("empty world must no-op: %+v", stats)
	}
}

func TestRAGRecycleGraceFormula(t *testing.T) {
	if got := ragRecycleGrace(time.Minute); got != 10*time.Minute {
		t.Fatalf("1m refresh -> %v, want 10m floor", got)
	}
	if got := ragRecycleGrace(8 * time.Minute); got != 16*time.Minute {
		t.Fatalf("8m refresh -> %v, want max(16m,10m)", got)
	}
}
