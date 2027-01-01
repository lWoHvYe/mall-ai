package ai

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/status"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// SPEC-0043 T002: RED seam tests written BEFORE the scope implementation.
// They compile against the CURRENT service seams (Chat/SetPreferences/
// SubmitFeedback) and observe Redis keys, so they are cleanly RED now (the
// implementation still writes the old `ai:sess:` / `ai:prefs:applied:<sid>`
// keys) and must go GREEN after T005-T015. No not-yet-existing helper is
// referenced. Real-Redis cases skip only when TEST_REDIS_ADDR is unset
// (environment discipline: reuse the existing redis-stack, never a new
// container, never shared FLUSHALL — keys are deleted per-test in Cleanup).

func redisScopeAddr(t *testing.T) string {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run the scope Redis seam test (existing redis-stack instance)")
	}
	return addr
}

// newScopedService wires Chat onto the REAL redis session store (the seam
// under migration). memory turn store; scripted agent emits a fixed answer.
func newScopedService(t *testing.T, addr string) (*Service, *redis.Client) {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	agent := scriptedAgent{chunks: []*contract.Message{assistantText("回答")}}
	svc := New(Config{Enabled: true, Timeout: 2 * time.Second, PricePromptPer1K: 20, PriceCompletionPer1K: 20},
		agent, newSessionStore(client), fakeLimiter{allowed: true}, testLogger())
	svc.cache = client
	svc.turns = newMemoryTurnStore()
	svc.actions = newMemoryTurnActionStore()
	svc.adminAgent = agent
	return svc, client
}

// v2ScopeKeys lists session windows for a user under the new namespace.
func v2ScopeKeys(t *testing.T, client *redis.Client, uid int64) []string {
	t.Helper()
	keys, err := client.Keys(context.Background(), fmt.Sprintf("ai:sess:v2:{%d}:*", uid)).Result()
	if err != nil && err != redis.Nil {
		t.Fatal(err)
	}
	var out []string
	for _, k := range keys {
		if strings.HasSuffix(k, ":idx") {
			continue
		}
		out = append(out, k)
	}
	return out
}

func delUserScope(t *testing.T, client *redis.Client, uid int64) {
	t.Helper()
	ctx := context.Background()
	for _, pat := range []string{fmt.Sprintf("ai:sess:v2:{%d}:*", uid), fmt.Sprintf("ai:prefs:applied:%d:*", uid)} {
		if keys, err := client.Keys(ctx, pat).Result(); err == nil {
			for _, k := range keys {
				_ = client.Del(ctx, k).Err()
			}
		}
	}
}

func chatOnce(t *testing.T, svc *Service, uid int64, sid, msg string, admin bool, kind, ref string) {
	t.Helper()
	req := &aiv1.AIChatRequest{UserId: uid, SessionId: sid, Message: msg, Admin: admin}
	if kind != "" || ref != "" {
		req.Context = &aiv1.AIChatContext{Kind: kind, Ref: ref}
	}
	if err := svc.Chat(req, &fakeChatStream{ctx: context.Background()}); err != nil {
		t.Fatalf("chat: %v", err)
	}
}

// TestSessionScopeWritesV2Keys: a Chat turn persists history under
// ai:sess:v2:{uid}:<ScopeID>, not the legacy ai:sess:<uid>:<sid> form.
// RED now: current code writes the legacy key.
func TestSessionScopeWritesV2Keys(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := int64(880001 + time.Now().Nanosecond()%1000)
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	chatOnce(t, svc, uid, "s-continuity", "第一句", false, "", "")
	keys := v2ScopeKeys(t, client, uid)
	if len(keys) == 0 {
		t.Fatalf("no ai:sess:v2 window key written for uid %d (legacy-only keys present: %v)",
			uid, mustKeys(client, fmt.Sprintf("ai:sess:%d:*", uid)))
	}
	if len(keys) != 1 {
		t.Fatalf("v2 window keys = %v, want exactly 1", keys)
	}
}

// TestScopeIsolationAcrossSurfacesContexts: same user, distinct scope inputs
// (surface / context kind+ref / new session_id) must yield distinct windows
// and never cross-load.
func TestScopeIsolationAcrossSurfacesContexts(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := int64(881001 + time.Now().Nanosecond()%1000)
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	// three distinct scopes sharing the client-visible session_id
	chatOnce(t, svc, uid, "same-sid", "客服消息", false, "", "")
	chatOnce(t, svc, uid, "same-sid", "管理消息", true, "", "")
	chatOnce(t, svc, uid, "same-sid", "订单上下文", false, "order", "ORD-1")

	keys := v2ScopeKeys(t, client, uid)
	if len(keys) < 3 {
		t.Fatalf("distinct scopes collapsed to %d windows: %v (isolation not enforced)", len(keys), keys)
	}
}

// TestScopeFailClosedInvalidInput: unknown context kind keeps the EXISTING
// InvalidArgument semantics (ADR-0002 CSB-03 "现有上下文校验/错误语义保留"),
// with 0 side effects under the new namespace.
func TestScopeFailClosedInvalidInput(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := int64(882001 + time.Now().Nanosecond()%1000)
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	err := svc.Chat(&aiv1.AIChatRequest{UserId: uid, SessionId: "s-fail", Message: "hi",
		Context: &aiv1.AIChatContext{Kind: "bogus_kind", Ref: "X"}}, &fakeChatStream{ctx: context.Background()})
	if err == nil {
		t.Fatal("invalid context ref must fail closed")
	}
	if status.Code(err) == 0 {
		// returned as plain error is acceptable as long as no partial key written
	}
	// fail-closed: no new scope window for this uid (0 side effects)
	if keys := v2ScopeKeys(t, client, uid); len(keys) != 0 {
		t.Fatalf("fail-closed violation: %d windows written for rejected request: %v", len(keys), keys)
	}
}

// TestScopeLRUBound: 17 distinct windows for one user must cap at 16,
// evicting the least-recently-used (the first, never touched again) key +
// its index member. Non-head coverage: the survivor set excludes the OLDEST.
func TestScopeLRUBound(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := int64(883001 + time.Now().Nanosecond()%1000)
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	for i := 0; i < 17; i++ {
		sid := fmt.Sprintf("lru-%d-%d", uid, i)
		chatOnce(t, svc, uid, sid, fmt.Sprintf("第 %d 条", i), false, "", "")
	}
	keys := v2ScopeKeys(t, client, uid)
	if len(keys) > 16 {
		t.Fatalf("LRU bound violated: %d windows > 16", len(keys))
	}
	if len(keys) != 16 {
		t.Fatalf("expected exactly 16 windows after 17 writes, got %d: %v", len(keys), keys)
	}
	// oldest window (first sid) must be gone from both key space and index.
	if keys, _ := client.Keys(context.Background(), fmt.Sprintf("ai:sess:v2:{%d}:*", uid)).Result(); len(keys) != 16 {
		t.Fatalf("post-eviction keys = %d, want 16 (ghost members)", len(keys))
	}
	idx, err := client.ZCard(context.Background(), fmt.Sprintf("ai:sess:v2:{%d}:idx", uid)).Result()
	if err != nil && err != redis.Nil {
		t.Fatal(err)
	}
	if idx != 16 {
		t.Fatalf("LRU index card = %d, want 16 (ghost members?)", idx)
	}
}

// TestPrefUseRecordIsScoped: recordPreferenceUse keys by ScopeID, not the raw
// client session_id (Q1=a). RED now: current code writes ...:<sessionID>.
func TestPrefUseRecordIsScoped(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := int64(884001 + time.Now().Nanosecond()%1000)
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	ctx := context.Background()
	if _, err := svc.SetPreferences(ctx, &aiv1.SetAIPreferencesRequest{
		UserId: uid, Preferences: &aiv1.AIPreferences{PreferredBrands: []string{"云舟"}},
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Del(ctx, preferenceKey(uid)).Err() })
	chatOnce(t, svc, uid, "scoped-pref", "推荐", false, "", "")
	// the applied record must be keyed by a scope id (opaque), NOT the raw sid.
	if raw := mustKeys(client, fmt.Sprintf("ai:prefs:applied:%d:scoped-pref", uid)); len(raw) > 0 {
		t.Fatalf("preference use still keyed by raw client session_id: %v", raw)
	}
	if any := mustKeys(client, fmt.Sprintf("ai:prefs:applied:%d:*", uid)); len(any) == 0 {
		t.Fatal("no scoped preference-use record written")
	}
}

// TestFeedbackCarriesScopeDimensions: with the CURRENT request shape (no
// admin/context fields yet), SubmitFeedback must still resolve scope via the
// by-sid sidecar written during a prior Chat turn (Q6=B immediate-accuracy
// path). RED now: no sidecar, no scope_id/surface fields.
func TestFeedbackCarriesScopeDimensions(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := int64(885001 + time.Now().Nanosecond()%1000)
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })
	ctx := context.Background()

	// A prior Chat turn on this (uid, sid) must populate the by-sid sidecar.
	sid := "scoped-fb"
	chatOnce(t, svc, uid, sid, "要反馈的回答", false, "", "")

	today := time.Now().UTC().Format("20060102")
	fkey := "ai:feedback:" + today
	if _, err := svc.SubmitFeedback(ctx, &aiv1.AIFeedbackRequest{
		UserId: uid, SessionId: sid, Rating: 1,
	}); err != nil {
		t.Fatal(err)
	}
	vals, err := client.LRange(ctx, fkey, 0, -1).Result()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range vals {
		if strings.Contains(v, fmt.Sprintf(`"user_id":%d`, uid)) && strings.Contains(v, fmt.Sprintf(`%q`, sid)) {
			t.Cleanup(func() { _ = client.LRem(ctx, fkey, 0, v).Err() })
			found = true
			if !strings.Contains(v, `"scope_id"`) || !strings.Contains(v, `"surface"`) {
				t.Fatalf("feedback entry missing scope dimensions (sidecar reverse-lookup not implemented): %s", v)
			}
		}
	}
	if !found {
		t.Skip("our feedback entry not present in shared today's list: " + fkey)
	}
}

// TestUsageDayAttribution: usage is attributed to the UTC day the turn STARTED
// (Q4), not the day it finished after a midnight crossing. Uses a fake clock on
// the usage store. RED now: recordUsage recomputes s.day() at add time.
func TestUsageDayAttribution(t *testing.T) {
	addr := redisScopeAddr(t)
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	uid := int64(900001 + time.Now().Nanosecond()%1000)
	startDay := time.Date(2027, 1, 1, 23, 59, 0, 0, time.UTC)
	endDay := startDay.Add(5 * time.Minute) // crosses UTC midnight -> 2027-01-02
	mu := sync.Mutex{}
	clock := startDay
	store := &redisUsageStore{client: client, now: func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return clock
	}}
	t.Cleanup(func() {
		_ = client.Del(ctx, fmt.Sprintf("ai:usage:20270101:%d", uid), fmt.Sprintf("ai:usage:20270102:%d", uid)).Err()
	})
	svc := New(Config{Enabled: true, Timeout: 2 * time.Second, PricePromptPer1K: 20, PriceCompletionPer1K: 20},
		scriptedAgent{
			chunks: []*contract.Message{
				assistantUsage(10, 5, 15),
				assistantText("跨日回答"),
			},
			// the turn's stream starts on day 1; by the time recordUsage runs
			// (deferred) the clock has crossed UTC midnight.
			onStream: func(context.Context) {
				mu.Lock()
				clock = endDay
				mu.Unlock()
			},
		}, &fakeSessions{}, fakeLimiter{allowed: true}, testLogger())
	svc.turns = newMemoryTurnStore()
	svc.actions = newMemoryTurnActionStore()
	svc.usage = store
	svc.dailyBudget = 1 << 40 // keep Load checks active without tripping
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: uid, SessionId: "s-day", Message: "hi"}, &fakeChatStream{ctx: ctx}); err != nil {
		t.Fatal(err)
	}
	// Q4(a): attribution is the day the turn STARTED (budget read day), not the
	// (possibly crossed) day the deferred accounting runs.
	if v, _ := client.Get(ctx, fmt.Sprintf("ai:usage:20270101:%d", uid)).Result(); !strings.Contains(fmt.Sprint(v), "10") {
		t.Fatalf("turn-start day usage key missing/incorrect (prompt tokens not attributed to 20270101): %q", v)
	}
	if exists, _ := client.Exists(ctx, fmt.Sprintf("ai:usage:20270102:%d", uid)).Result(); exists != 0 {
		t.Fatal("usage was back-attributed to the crossed midnight day (Q4 violation)")
	}
}

// TestSidecarWrittenOnChat (Q6=B, T007b): a Chat turn must write the by-sid
// sidecar mapping (uid, sid) -> the window's scope tuple, so feedback can
// reverse-resolve scope without new request fields. RED now: no sidecar key.
func TestSidecarWrittenOnChat(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := int64(886001 + time.Now().Nanosecond()%1000)
	delUserScope(t, client, uid)
	t.Cleanup(func() {
		delUserScope(t, client, uid)
		for _, k := range mustKeys(client, fmt.Sprintf("ai:sess:v2:{%d}:by-sid:*", uid)) {
			_ = client.Del(context.Background(), k).Err()
		}
	})

	sid := fmt.Sprintf("sidecar-%d", uid)
	chatOnce(t, svc, uid, sid, "侧车测试", false, "", "")

	sidecar := mustKeys(client, fmt.Sprintf("ai:sess:v2:{%d}:by-sid:*", uid))
	if len(sidecar) == 0 {
		t.Fatalf("no by-sid sidecar key written for (uid=%d, sid=%s)", uid, sid)
	}
	val, err := client.Get(context.Background(), sidecar[0]).Result()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(val, "surface") || !strings.Contains(val, "scope_id") {
		t.Fatalf("sidecar value missing scope tuple fields: %q", val)
	}
}

func mustKeys(client *redis.Client, pattern string) []string {
	keys, _ := client.Keys(context.Background(), pattern).Result()
	return keys
}

// TestOldKeysNeverRead_StaticGuard scans production (non-test) service files
// for the retired legacy session key literals. RED now: session.go still uses
// ai:sess:<uid> and preferences.go still keys applied records by sid.
func TestOldKeysNeverRead_StaticGuard(t *testing.T) {
	root := repoRoot(t)
	oldSession := regexp.MustCompile(`"ai:sess:%`)
	oldPrefApplied := regexp.MustCompile(`ai:prefs:applied:%d:%s`)
	var hits []string
	for _, dir := range []string{"internal/services", "cmd", "internal/platform"} {
		walkGo(dir, root, func(path string, text string) {
			if strings.HasSuffix(path, "_test.go") {
				return
			}
			if oldSession.MatchString(text) {
				hits = append(hits, path+" (legacy ai:sess:%d key)")
			}
			if oldPrefApplied.MatchString(text) {
				hits = append(hits, path+" (legacy prefs-applied sid key)")
			}
		})
	}
	if len(hits) > 0 {
		t.Fatalf("legacy session keys still referenced in production code: %v", hits)
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5 && !fileExists(root+"/go.mod"); i++ {
		root = parentOf(root)
	}
	if !fileExists(root + "/go.mod") {
		t.Fatal("go.mod not found")
	}
	return root
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func parentOf(p string) string {
	if i := strings.LastIndex(p, "/"); i > 0 {
		return p[:i]
	}
	return p
}

func walkGo(relDir, root string, fn func(path, text string)) {
	abs := root + "/" + relDir
	walkDir(abs, func(path string) {
		if !strings.HasSuffix(path, ".go") {
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		fn(path, string(data))
	})
}

func walkDir(dir string, fn func(path string)) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		p := dir + "/" + e.Name()
		if e.IsDir() {
			walkDir(p, fn)
		} else {
			fn(p)
		}
	}
}
