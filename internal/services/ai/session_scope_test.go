package ai

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/redis/go-redis/v9"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/platform/metrics"
)

// SPEC-0043 T002: RED seam tests written BEFORE the scope implementation.
// They compile against the CURRENT service seams (Chat/SetPreferences/
// SubmitFeedback) and observe Redis keys, so they are cleanly RED now (the
// implementation still writes the old `ai:sess:` / `ai:prefs:applied:<sid>`
// keys) and must go GREEN after T005-T015. No not-yet-existing helper is
// referenced. Real-Redis cases skip only when TEST_REDIS_ADDR is unset
// (environment discipline: reuse the existing redis-stack, never a new
// container, never shared FLUSHALL — keys are deleted per-test in Cleanup).

func scopeUID() int64 { return 660000000 + int64(time.Now().UnixNano()%50000000) }

// sidHash mirrors the planned sha12(sid) sidecar naming (test-local so the
// red seam compiles before the helper lands in production code).
func sidHash(sid string) string {
	sum := sha256.Sum256([]byte(sid))
	return fmt.Sprintf("%x", sum[:6])
}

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
	svc.orders = &fakeOrders{}
	svc.afterSales = &fakeAfterSales{}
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
		if strings.HasSuffix(k, ":idx") || strings.HasSuffix(k, ":smap") || strings.Contains(k, ":by-sid:") {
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
	uid := scopeUID()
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
	uid := scopeUID()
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
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	err := svc.Chat(&aiv1.AIChatRequest{UserId: uid, SessionId: "s-fail", Message: "hi",
		Context: &aiv1.AIChatContext{Kind: "bogus_kind", Ref: "X"}}, &fakeChatStream{ctx: context.Background()})
	if err == nil {
		t.Fatal("invalid context must fail closed")
	}
	if !strings.Contains(err.Error(), "invalid chat context") {
		t.Fatalf("error classification not pinned: %v", err)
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
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() {
		delUserScope(t, client, uid)
		for _, k := range mustKeys(client, fmt.Sprintf("ai:sess:v2:{%d}:by-sid:*", uid)) {
			_ = client.Del(context.Background(), k).Err()
		}
	})
	ctx := context.Background()
	sid0Key := fmt.Sprintf("ai:sess:v2:{%d}:by-sid:%s", uid, sidHash(fmt.Sprintf("lru-%d-0", uid)))

	for i := 0; i < 16; i++ {
		sid := fmt.Sprintf("lru-%d-%d", uid, i)
		chatOnce(t, svc, uid, sid, fmt.Sprintf("第 %d 条", i), false, "", "")
	}
	// sidecar must exist by now (first-class index, R-3); capture sid#0's scope member.
	before, err := client.SMembers(ctx, sid0Key).Result()
	if err != nil || len(before) == 0 {
		t.Fatalf("by-sid first-class index absent/empty after 16 writes (sidecar not implemented): %v err=%v", before, err)
	}
	// 17th write evicts the least-recently-used = window #0.
	chatOnce(t, svc, uid, fmt.Sprintf("lru-%d-16", uid), "第 16 条", false, "", "")

	keys := v2ScopeKeys(t, client, uid)
	if len(keys) != 16 {
		t.Fatalf("windows after 17 writes = %d, want 16: %v", len(keys), keys)
	}
	for _, k := range keys {
		vals, _ := client.LRange(ctx, k, 0, -1).Result()
		if len(vals) > 0 && strings.Contains(vals[0], "第 0 条") {
			t.Fatalf("oldest window survived LRU (not least-recently-used): %v", vals)
		}
	}
	if idx, _ := client.ZCard(ctx, fmt.Sprintf("ai:sess:v2:{%d}:idx", uid)).Result(); idx != int64(len(keys)) {
		t.Fatalf("idx card = %d, want %d (ghost index members)", idx, len(keys))
	}
	// co-fate (MJ-3/R-3): the evicted scope tuple must be gone from by-sid,
	// and smap fields must be a subset of surviving window keys.
	after, _ := client.SMembers(ctx, sid0Key).Result()
	for _, m := range after {
		for _, b := range before {
			if m == b {
				t.Fatalf("ghost sidecar member after eviction: %q", m)
			}
		}
	}
	smapFields, _ := client.HKeys(ctx, fmt.Sprintf("ai:sess:v2:{%d}:smap", uid)).Result()
	alive := map[string]bool{}
	for _, k := range keys {
		alive[k] = true
	}
	if len(smapFields) == 0 {
		t.Fatal("smap mapping absent (co-fate mechanism missing)")
	}
	for _, f := range smapFields {
		if !alive[f] {
			t.Fatalf("smap references dead window key %q (ghost mapping)", f)
		}
	}
}

// TestPrefUseRecordIsScoped: recordPreferenceUse keys by ScopeID, not the raw
// client session_id (Q1=a). RED now: current code writes ...:<sessionID>.
func TestPrefUseRecordIsScoped(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := scopeUID()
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
	uid := scopeUID()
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
	uid := scopeUID()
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
	if v, err := client.HGet(ctx, fmt.Sprintf("ai:usage:20270101:%d", uid), "tokens").Result(); err != nil || v != "15" {
		t.Fatalf("turn-start day usage hash missing/incorrect (want tokens=15 on 20270101): %q err=%v", v, err)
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
	uid := scopeUID()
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
	members, err := client.SMembers(context.Background(), sidecar[0]).Result()
	if err != nil {
		t.Fatalf("sidecar must be a set (R-10): %v", err)
	}
	joined := strings.Join(members, "|")
	if !strings.Contains(joined, "surface") || !strings.Contains(joined, "scope_id") {
		t.Fatalf("sidecar members missing scope tuple fields: %v", members)
	}
}

// recordingAgent captures the neutral input turns of every model call, so
// continuity/isolation assertions look at what history the agent was GIVEN,
// not only at which keys exist.
type recordingAgent struct {
	mu     sync.Mutex
	inputs [][]*contract.Message
	reply  string
}

func (a *recordingAgent) Stream(_ context.Context, in []*contract.Message) (contract.MessageStream, error) {
	a.mu.Lock()
	cp := make([]*contract.Message, len(in))
	copy(cp, in)
	a.inputs = append(a.inputs, cp)
	a.mu.Unlock()
	return contract.StreamFromSlice([]*contract.Message{assistantText(a.reply)}), nil
}

func (a *recordingAgent) roundInputs(r int) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r >= len(a.inputs) {
		return ""
	}
	var b strings.Builder
	for _, m := range a.inputs[r] {
		b.WriteString(string(m.Role) + ":" + m.Content + ";")
	}
	return b.String()
}

func (a *recordingAgent) roundCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.inputs)
}

func newScopedServiceWithAgent(t *testing.T, reply string) (*Service, *redis.Client, *recordingAgent) {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: redisScopeAddr(t)})
	t.Cleanup(func() { _ = client.Close() })
	rec := &recordingAgent{reply: reply}
	svc := New(Config{Enabled: true, Timeout: 2 * time.Second, PricePromptPer1K: 20, PriceCompletionPer1K: 20},
		rec, newSessionStore(client), fakeLimiter{allowed: true}, testLogger())
	svc.cache = client
	svc.turns = newMemoryTurnStore()
	svc.actions = newMemoryTurnActionStore()
	svc.orders = &fakeOrders{}
	svc.afterSales = &fakeAfterSales{}
	svc.adminAgent = rec
	return svc, client, rec
}

// TestSessionScopeContinuity (BL-1, US1 P1 core): two turns on the same scope
// must load prior user+assistant content into the second model call, and the
// window must live under ai:sess:v2 (single window). RED now via the v2-key
// clause (and stays green on the history clause by design).
func TestSessionScopeContinuity(t *testing.T) {
	svc, client, rec := newScopedServiceWithAgent(t, "回合回复")
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	chatOnce(t, svc, uid, "s-cont", "第一问", false, "", "")
	chatOnce(t, svc, uid, "s-cont", "第二问", false, "", "")

	if rec.roundCount() < 2 {
		t.Fatalf("rounds = %d", rec.roundCount())
	}
	second := rec.roundInputs(1)
	for _, want := range []string{"第一问", "回合回复", "第二问"} {
		if !strings.Contains(second, want) {
			t.Fatalf("second call input missing %q: %q", want, second)
		}
	}
	if keys := v2ScopeKeys(t, client, uid); len(keys) != 1 {
		t.Fatalf("v2 windows = %v, want exactly 1", keys)
	}
}

// TestSessionScopeNormalization (BL-1, R-2 declared semantics, all observable
// through v2 window identity): control-char-stripped refs are equivalent;
// 64-rune-truncated sids are equivalent (declared); unknown kind is REJECTED
// (CSB-03 preserved) with 0 writes; no \x00 field-shifting collisions.
func TestSessionScopeNormalization(t *testing.T) {
	svc, client, _ := newScopedServiceWithAgent(t, "ok")
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	// (a) control chars stripped -> same window
	chatOnce(t, svc, uid, "n-a", "m", false, "order", "ORD\u0001-1")
	after1 := len(v2ScopeKeys(t, client, uid))
	chatOnce(t, svc, uid, "n-a", "m2", false, "order", "ORD-\x011")
	if keys := v2ScopeKeys(t, client, uid); len(keys) != after1 {
		t.Fatalf("control-char ref variants split windows: %v", keys)
	}
	// (b) 64-rune truncation declared equivalence on session_id
	long1 := strings.Repeat("x", 64)
	long2 := strings.Repeat("x", 70)
	chatOnce(t, svc, uid, long1, "m", false, "", "")
	n1 := len(v2ScopeKeys(t, client, uid))
	chatOnce(t, svc, uid, long2, "m", false, "", "")
	if n2 := len(v2ScopeKeys(t, client, uid)); n2 != n1 {
		t.Fatalf("sid>64 created a second window (declared truncation semantics broken)")
	}
	// (c) unknown kind -> rejected (existing semantics preserved) with 0 writes for it
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: uid, SessionId: "n-c", Message: "m",
		Context: &aiv1.AIChatContext{Kind: "bogus", Ref: "X"}}, &fakeChatStream{ctx: context.Background()}); err == nil {
		t.Fatal("unknown kind must keep being rejected")
	} else if !strings.Contains(err.Error(), "invalid chat context") {
		t.Fatalf("wrong rejection semantics: %v", err)
	}
	if keys := v2ScopeKeys(t, client, uid); len(keys) != n1 {
		t.Fatalf("rejected request wrote windows: %v", keys)
	}
	// (d) determinism: repeat an EXISTING tuple (a's) => window count unchanged
	baseline := len(v2ScopeKeys(t, client, uid))
	chatOnce(t, svc, uid, "n-a", "m3", false, "order", "ORD-\u00011")
	if keys := v2ScopeKeys(t, client, uid); len(keys) != baseline {
		t.Fatalf("determinism broken: repeated tuple opened a new window: %v (baseline %d)", keys, baseline)
	}
}

// TestScopeAdminSpoof (BL-1, AI-3): storefront and admin windows for the same
// (uid, sid) are distinct and mutually invisible in LOADED history; a hostile
// context_ref cannot collide into the admin window.
func TestScopeAdminSpoof(t *testing.T) {
	svc, client, rec := newScopedServiceWithAgent(t, "r")
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	chatOnce(t, svc, uid, "s-spoof", "店面秘密", false, "", "")
	chatOnce(t, svc, uid, "s-spoof", "管理秘密", true, "", "")
	if rec.roundCount() >= 2 {
		last := rec.roundInputs(rec.roundCount() - 1)
		if strings.Contains(last, "店面秘密") {
			t.Fatalf("admin round loaded storefront history: %q", last)
		}
	}
	keys := v2ScopeKeys(t, client, uid)
	if len(keys) < 2 {
		t.Fatalf("storefront/admin share one window: %v", keys)
	}
	// per-window content containment
	leaks := 0
	for _, k := range keys {
		vals, _ := client.LRange(context.Background(), k, 0, -1).Result()
		joined := strings.Join(vals, "|")
		if strings.Contains(joined, "店面秘密") && strings.Contains(joined, "管理秘密") {
			leaks++
		}
	}
	if leaks > 0 {
		t.Fatalf("%d window(s) mix both surfaces' history", leaks)
	}
	// hostile context_ref cannot collide into the admin window: a storefront
	// chat with a ref crafted around the admin marker must stay out of it.
	chatOnce(t, svc, uid, "s-spoof", "恶意探针", false, "order", "admin\x00probe")
	for _, k := range v2ScopeKeys(t, client, uid) {
		vals, _ := client.LRange(context.Background(), k, 0, -1).Result()
		joined := strings.Join(vals, "|")
		if strings.Contains(joined, "管理秘密") && strings.Contains(joined, "恶意探针") {
			t.Fatal("hostile storefront ref merged into the admin window")
		}
	}
}

// TestCutoverOldKeyVoid (BL-1, US3/FR-004 runtime negative): a seeded legacy
// key must NOT be loaded into the model input and must NOT be mutated; the
// new window is created fresh. RED now: v1 loads+appends the legacy key.
func TestCutoverOldKeyVoid(t *testing.T) {
	svc, client, rec := newScopedServiceWithAgent(t, "新答复")
	uid := scopeUID()
	sid := "old-void"
	delUserScope(t, client, uid)
	sum := sha256.Sum256([]byte(sid))
	legacy := fmt.Sprintf("ai:sess:%d:%s", uid, fmt.Sprintf("%x", sum[:12]))
	ctx := context.Background()
	t.Cleanup(func() {
		delUserScope(t, client, uid)
		_ = client.Del(ctx, legacy).Err()
	})
	if err := client.RPush(ctx, legacy, "user\x00旧史绝密内容").Err(); err != nil {
		t.Fatal(err)
	}

	chatOnce(t, svc, uid, sid, "新提问", false, "", "")
	first := rec.roundInputs(0)
	if strings.Contains(first, "旧史绝密内容") {
		t.Fatalf("legacy key history was cross-read into model input: %q", first)
	}
	if n, _ := client.LLen(ctx, legacy).Result(); n != 1 {
		t.Fatalf("legacy key mutated by new code (len=%d, want untouched 1)", n)
	}
	if keys := v2ScopeKeys(t, client, uid); len(keys) != 1 {
		t.Fatalf("fresh v2 window missing: %v", keys)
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
	// MN-5: any production "ai:sess:" literal must be the v2 namespace —
	// re-spellings of the retired form are also banned (no lookahead in Go
	// regexp, do it by counting).
	// legacy prefs form keyed the value by the raw client session variable;
	// the scope form passes scope.ScopeID() instead (Q1=a).
	oldPrefApplied := regexp.MustCompile(`ai:prefs:applied:%d:%s", userID, sessionID`)
	var hits []string
	for _, dir := range []string{"internal/services", "cmd", "internal/platform"} {
		walkGo(dir, root, func(path string, text string) {
			if strings.HasSuffix(path, "_test.go") {
				return
			}
			// quoted string literals only (comments may describe the old form)
			all := strings.Count(text, `"ai:sess:`)
			v2 := strings.Count(text, `"ai:sess:v2:`)
			if all != v2 {
				hits = append(hits, fmt.Sprintf("%s (non-v2 ai:sess: literals: %d vs %d)", path, all, v2))
			}
			if oldPrefApplied.MatchString(text) {
				hits = append(hits, path+" (legacy prefs-applied keyed by sessionID)")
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

// TestScopeRollbackSymmetry (T011 semantic lock): after a scoped turn, the
// LEGACY key derivation finds nothing (rollback to old code = empty history,
// symmetric one-time void — Q5/Release disclosure), and the legacy namespace
// stays untouched.
func TestScopeRollbackSymmetry(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	sid := "rb-sym"
	chatOnce(t, svc, uid, sid, "重构后提问", false, "", "")

	// legacy derivation (sha256(sid)[:12 BYTES = 24 hex]) must be a dead key.
	sum := sha256.Sum256([]byte(strings.TrimSpace(sid)))
	legacy := fmt.Sprintf("ai:sess:%d:%s", uid, fmt.Sprintf("%x", sum[:12]))
	if n, err := client.Exists(context.Background(), legacy).Result(); err != nil || n != 0 {
		t.Fatalf("legacy namespace touched by v2 writer: exists=%d err=%v", n, err)
	}
	if len(v2ScopeKeys(t, client, uid)) != 1 {
		t.Fatal("v2 window missing")
	}
}

// TestScopeInflightTurnFirstEntry (T011, Q5=a): a turn whose scope window does
// not exist yet (e.g. started pre-cutover, history voided) still completes,
// and its done-append BECOMES THE FIRST ENTRY of the fresh window.
func TestScopeInflightTurnFirstEntry(t *testing.T) {
	svc, client, _ := newScopedServiceWithAgent(t, "收尾回复")
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	chatOnce(t, svc, uid, "inflight-1", "切换瞬间的提问", false, "", "")
	keys := v2ScopeKeys(t, client, uid)
	if len(keys) != 1 {
		t.Fatalf("windows = %v", keys)
	}
	vals, err := client.LRange(context.Background(), keys[0], 0, -1).Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(vals) != 2 || !strings.Contains(vals[0], "切换瞬间的提问") || !strings.Contains(vals[1], "收尾回复") {
		t.Fatalf("done-append must be first entry of the new window: %q", vals)
	}
}

// TestPreferenceLoadFailureFailOpen (T013, gap #2 closed contract): a corrupt
// preferences payload must NOT break the turn — chat continues without
// preferences, no attribution event, metric incremented.
func TestPreferenceLoadFailureFailOpen(t *testing.T) {
	addr := redisScopeAddr(t)
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	uid := scopeUID()
	t.Cleanup(func() { _ = client.Del(ctx, preferenceKey(uid)).Err() })
	// a real LOAD error (not corrupt JSON, which loadPreferences tolerates as
	// empty by existing AC-AIC-09 contract): WRONGTYPE forces Get to fail.
	if err := client.RPush(ctx, preferenceKey(uid), "x").Err(); err != nil {
		t.Fatal(err)
	}
	svc, _, stream := newV2Service(t, scriptedAgent{chunks: []*contract.Message{assistantText("无偏好回答")}})
	svc.cache = client
	before := testutil.ToFloat64(metrics.AIPreferenceLoadFailures)
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: uid, SessionId: "fo-1", Message: "推荐"}, stream); err != nil {
		t.Fatalf("fail-open violated: turn failed on preference load error: %v", err)
	}
	views := viewEvents(stream.events)
	for _, v := range views {
		if v.typ == "attribution" {
			t.Fatal("attribution emitted despite failed preference load")
		}
		if v.typ != "done" && v.typ != "delta" {
			t.Fatalf("unexpected event %s", v.typ)
		}
	}
	if after := testutil.ToFloat64(metrics.AIPreferenceLoadFailures); after-before < 1 {
		t.Fatalf("fail-open metric not incremented (before=%v after=%v)", before, after)
	}
}

// TestScopePerfBaseline (T017/SC-005): Load/Append latency percentiles on the
// real Redis seam + per-user window cardinality bound. Percentiles logged on
// every run; JSON evidence written when MALL_AI_SCOPE_EVIDENCE names a dir.
func TestScopePerfBaseline(t *testing.T) {
	addr := redisScopeAddr(t)
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()
	uid := scopeUID()
	t.Cleanup(func() { cleanupScopeKeys(ctx, client, uid) })
	store := &redisSessionStore{client: client}

	var appends, loads []time.Duration
	const rounds = 120
	for i := 0; i < rounds; i++ {
		sc, err := deriveSessionScope(uid, false, nil, "", fmt.Sprintf("perf-%d", i%10))
		if err != nil {
			t.Fatal(err)
		}
		t0 := time.Now()
		if err := store.Append(ctx, sc, &contract.Message{Role: contract.RoleUser, Content: "q"}, &contract.Message{Role: contract.RoleAssistant, Content: "a"}); err != nil {
			t.Fatal(err)
		}
		appends = append(appends, time.Since(t0))
		t1 := time.Now()
		if _, err := store.Load(ctx, sc); err != nil {
			t.Fatal(err)
		}
		loads = append(loads, time.Since(t1))
	}
	keys := v2ScopeKeys(t, client, uid)
	if len(keys) > scopeResidencyMax {
		t.Fatalf("cardinality bound violated: %d > %d", len(keys), scopeResidencyMax)
	}
	a := percentiles(appends)
	l := percentiles(loads)
	t.Logf("SC-005 exit numbers @real-redis: Append p50=%.3fms p95=%.3fms | Load p50=%.3fms p95=%.3fms | windows=%d/16 rounds=%d",
		a[0], a[1], l[0], l[1], len(keys), rounds)
	if dir := os.Getenv("MALL_AI_SCOPE_EVIDENCE"); dir != "" {
		if root, rerr := filepath.Abs(filepath.Join("..", "..", "..")); rerr == nil && !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
		_ = os.MkdirAll(dir, 0o755)
		payload := fmt.Sprintf("{\"append_p50_ms\":%.3f,\"append_p95_ms\":%.3f,\"load_p50_ms\":%.3f,\"load_p95_ms\":%.3f,\"windows\":%d,\"bound\":%d,\"rounds\":%d}\n",
			a[0], a[1], l[0], l[1], len(keys), scopeResidencyMax, rounds)
		if err := os.WriteFile(dir+"/SCOPE-EXIT.json", []byte(payload), 0o644); err != nil {
			t.Log("evidence write failed:", err)
		}
	}
	// sanity bound (generous, anti-regression not anti-noise):
	if a[1] > 50 || l[1] > 50 {
		t.Fatalf("session op p95 > 50ms (loopback redis): append=%.2f load=%.2f", a[1], l[1])
	}
}

func percentiles(ds []time.Duration) [2]float64 {
	vals := make([]float64, len(ds))
	for i, d := range ds {
		vals[i] = float64(d.Microseconds()) / 1000.0
	}
	sort.Float64s(vals)
	at := func(p float64) float64 {
		idx := int(p*float64(len(vals))) - 1
		if idx < 0 {
			idx = 0
		}
		if idx >= len(vals) {
			idx = len(vals) - 1
		}
		return vals[idx]
	}
	return [2]float64{at(0.50), at(0.95)}
}

// --- CODE-REVIEW MJ-1: FR-011 decision-order branch tests ---

func feedbackEntryFor(t *testing.T, client *redis.Client, uid int64, marker string) map[string]any {
	t.Helper()
	ctx := context.Background()
	key := "ai:feedback:" + time.Now().UTC().Format("20060102")
	vals, err := client.LRange(ctx, key, 0, -1).Result()
	if err != nil {
		t.Fatal(err)
	}
	needle := fmt.Sprintf(`"user_id":%d`, uid)
	for _, v := range vals {
		if strings.Contains(v, needle) && strings.Contains(v, marker) {
			t.Cleanup(func() { _ = client.LRem(context.Background(), key, 0, v).Err() })
			var m map[string]any
			if err := json.Unmarshal([]byte(v), &m); err != nil {
				t.Fatal(err)
			}
			return m
		}
	}
	t.Fatalf("feedback entry for uid=%d marker=%q not found", uid, marker)
	return nil
}

func TestFeedbackScopeExplicitAdmin(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })
	ctx := context.Background()

	sid := "fb-explicit"
	chatOnce(t, svc, uid, sid, "店面回合", false, "", "")
	adminScope, err := deriveSessionScope(uid, true, nil, "", sid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitFeedback(ctx, &aiv1.AIFeedbackRequest{
		UserId: uid, SessionId: sid, Rating: 1, Admin: true,
	}); err != nil {
		t.Fatal(err)
	}
	m := feedbackEntryFor(t, client, uid, `"fb-explicit"`)
	fs, _ := m["feedback_scope"].(map[string]any)
	if fs == nil {
		t.Fatalf("no feedback_scope: %v", m)
	}
	if fs["source"] != "request" || fs["surface"] != "admin" || fs["scope_id"] != adminScope.ScopeID() {
		t.Fatalf("explicit path wrong: %v (want admin scope %s)", fs, adminScope.ScopeID())
	}
	// live storefront sidecar differs from the explicit admin claim -> conflict recorded, never silent
	if fs["scope_conflict"] != true {
		t.Fatalf("scope_conflict not recorded against divergent live sidecar: %v", fs)
	}
}

func TestFeedbackScopeAmbiguous(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })
	ctx := context.Background()

	sid := "fb-amb"
	chatOnce(t, svc, uid, sid, "甲上下文", false, "order", "ORD-1")
	chatOnce(t, svc, uid, sid, "乙上下文", false, "order", "ORD-2")
	if _, err := svc.SubmitFeedback(ctx, &aiv1.AIFeedbackRequest{
		UserId: uid, SessionId: sid, Rating: -1, Comment: "amb-marker-77",
	}); err != nil {
		t.Fatal(err)
	}
	m := feedbackEntryFor(t, client, uid, "amb-marker-77")
	fs, _ := m["feedback_scope"].(map[string]any)
	if fs == nil || fs["source"] != "sidecar" || fs["scope_ambiguous"] != true {
		t.Fatalf("ambiguous not recorded: %v", fs)
	}
	cands, _ := fs["scope_candidates"].([]any)
	if len(cands) != 2 || fs["scope_id"] != nil && fs["scope_id"] != "" {
		t.Fatalf("candidates wrong: %v", fs)
	}
}

func TestFeedbackScopeAllDeadUnresolved(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })
	ctx := context.Background()

	sid := "fb-dead"
	chatOnce(t, svc, uid, sid, "将死窗口", false, "", "")
	for _, k := range v2ScopeKeys(t, client, uid) {
		_ = client.Del(ctx, k).Err() // simulate window TTL death leaving sidecar behind
	}
	if _, err := svc.SubmitFeedback(ctx, &aiv1.AIFeedbackRequest{
		UserId: uid, SessionId: sid, Rating: 1, Comment: "dead-marker-77",
	}); err != nil {
		t.Fatal(err)
	}
	m := feedbackEntryFor(t, client, uid, "dead-marker-77")
	fs, _ := m["feedback_scope"].(map[string]any)
	if fs == nil || fs["scope_unresolved"] != true {
		t.Fatalf("dead-only sidecar must resolve to unresolved, got %v", fs)
	}
}

func TestFeedbackScopeExplicitInvalidFallsBack(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })
	ctx := context.Background()

	sid := "fb-fb"
	chatOnce(t, svc, uid, sid, "唯一活窗", false, "", "")
	if _, err := svc.SubmitFeedback(ctx, &aiv1.AIFeedbackRequest{
		UserId: uid, SessionId: sid, Rating: 1, Comment: "invalid-derive-marker-77",
		Context: &aiv1.AIChatContext{Kind: "bogus", Ref: "X"},
	}); err != nil {
		t.Fatal(err)
	}
	m := feedbackEntryFor(t, client, uid, "invalid-derive-marker-77")
	fs, _ := m["feedback_scope"].(map[string]any)
	// pinned semantics (MJ-1): an un-derivable explicit claim is NOT an error
	// surface at feedback time — attribution falls back to the live sidecar.
	if fs == nil || fs["source"] != "sidecar" || fs["scope_unresolved"] == true {
		t.Fatalf("invalid explicit claim should fall back to live sidecar: %v", fs)
	}
}

// --- CODE-REVIEW MJ-2: index ghost counterexample ---

func TestLoadGhostCannotPoisonResidency(t *testing.T) {
	svc, client := newScopedService(t, redisScopeAddr(t))
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })
	ctx := context.Background()
	store := &redisSessionStore{client: client}

	// 16 live windows via Chat (scores identical-ish)
	for i := 0; i < 16; i++ {
		chatOnce(t, svc, uid, fmt.Sprintf("gh-%d", i), fmt.Sprintf("存活 %d", i), false, "", "")
	}
	// 40 Loads on ABSENT scopes must not create index ghosts...
	for j := 0; j < 40; j++ {
		ghost, err := deriveSessionScope(uid, false, nil, "", fmt.Sprintf("ghost-%d", j))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.Load(ctx, ghost); err != nil {
			t.Fatal(err)
		}
	}
	if card, _ := client.ZCard(ctx, SessionScope{UserID: uid}.idxKey()).Result(); card != 16 {
		t.Fatalf("Load ghosts poisoned idx: card=%d want 16", card)
	}
	// ...and the 17th real write evicts exactly the OLDEST live window, no ghost rescue.
	chatOnce(t, svc, uid, "gh-16", "第 16 条", false, "", "")
	keys := v2ScopeKeys(t, client, uid)
	if len(keys) != 16 {
		t.Fatalf("windows=%d want 16", len(keys))
	}
	for _, k := range keys {
		if vals, _ := client.LRange(ctx, k, 0, -1).Result(); len(vals) > 0 && strings.Contains(vals[0], "存活 0") {
			t.Fatal("oldest live window survived because ghosts consumed residency budget")
		}
	}
}

// --- CODE-REVIEW MN-6: new sid starts empty history (explicit) ---

func TestScopeNewSessionEmptyHistory(t *testing.T) {
	svc, client, rec := newScopedServiceWithAgent(t, "回复甲")
	uid := scopeUID()
	delUserScope(t, client, uid)
	t.Cleanup(func() { delUserScope(t, client, uid) })

	chatOnce(t, svc, uid, "hist-A", "A线提问", false, "", "")
	chatOnce(t, svc, uid, "hist-B", "B线提问", false, "", "")
	if n := rec.roundCount(); n < 2 {
		t.Fatalf("rounds=%d", n)
	}
	last := rec.roundInputs(rec.roundCount() - 1)
	if strings.Contains(last, "A线提问") || strings.Contains(last, "回复甲") {
		t.Fatalf("new sid inherited prior sid history: %q", last)
	}
	if !strings.Contains(last, "B线提问") {
		t.Fatalf("current question missing: %q", last)
	}
}
