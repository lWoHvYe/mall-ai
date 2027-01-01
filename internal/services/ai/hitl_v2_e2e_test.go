package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	dto "github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/redis/go-redis/v9"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/fakeendpoint"
	"github.com/lWoHvYe/mall-ai/internal/platform/apperr"
	"github.com/lWoHvYe/mall-ai/internal/platform/metrics"
)

// SPEC-0045 T012-T016: suppression assertions, replay-counter experiment
// (FR-012 closure), abort semantics, adversarial matrix rows.

func startReviewFixture(t *testing.T) (*Service, *fakeendpoint.Server, *redis.Client, string) {
	t.Helper()
	svc, srv, client := newReviewService(t, reviewScript()...)
	uid := time.Now().UnixNano()%1_000_000_000 + 120000000 + int64(len(t.Name()))
	turnID, actionID := seedHitlCampaignAction(t, svc, uid)
	rec, ok, err := svc.actions.Load(context.Background(), actionID)
	if err != nil || !ok {
		t.Fatalf("load seeded action: ok=%v err=%v", ok, err)
	}
	fixturePayload = string(rec.Payload)
	reply, err := svc.StartCampaignDraft(context.Background(),
		&aiv1.StartCampaignDraftRequest{UserId: uid, TurnId: turnID, ActionId: actionID})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	cp := reply.CheckpointId
	t.Cleanup(func() {
		_ = client.Del(context.Background(), "ai:hitl:cp:"+cp, "ai:hitl:meta:"+cp, "ai:hitl:owner:"+cp).Err()
	})
	return svc, srv, client, cp
}

// fixturePayload carries the seeded draft payload so confirmation requests
// reproduce the exact hash binding (draftRequestFromOutput semantics).
var fixturePayload string

func resumeReq(t *testing.T, uid int64, cp string) *aiv1.ResumeCampaignDraftRequest {
	return draftRequestFromOutput(t, uid, cp, fixturePayload)
}

func TestHitlV2ResumeSuppression(t *testing.T) {
	svc, srv, client, cp := startReviewFixture(t)
	ctx := context.Background()
	uid := ownerOf(t, client, cp)

	// observation-point baselines (per-test attributable only: shared redis
	// forbids global key-count snapshots under the parallel suite)
	sessBefore := keyCount(t, client, "ai:sess:v2:*")

	if _, err := svc.CheckCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatal(err)
	}
	// PRE-resume snapshots (CODE-REVIEW MJ-4: observation precedes transition;
	// the services package runs tests sequentially, so key counts are
	// attributable).
	actionID := mustActionID(t, client, cp)
	recBefore, okA, errA := svc.actions.Load(ctx, actionID)
	if errA != nil || !okA {
		t.Fatalf("load action: ok=%v err=%v", okA, errA)
	}
	actionsBefore := keyCount(t, client, "ai:action:*")
	reqBoundary := len(srv.Requests()) // resume-path requests start here (script stays in-order: cycling NOT reset)
	doneBefore := doneMarker(t, client, uid, mustTurnID(t, client, cp))
	if _, err := svc.ResumeCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if got := doneMarker(t, client, uid, mustTurnID(t, client, cp)); got != doneBefore {
		t.Fatalf("chat done marker mutated by resume: %q -> %q", doneBefore, got)
	}

	// suppression point 1: done marker byte-stable (asserted above).
	// suppression point 2: no NEW action records + reviewed record stable.
	if got := keyCount(t, client, "ai:action:*"); got != actionsBefore {
		t.Fatalf("new action records appeared during resume (R2): %d -> %d", actionsBefore, got)
	}
	// suppression point 3: session scope keys for this admin unchanged.
	if got := keyCount(t, client, "ai:sess:v2:*"); got != sessBefore {
		t.Fatalf("session keys changed during resume: %d -> %d", sessBefore, got)
	}
	if recAfter, ok2, err := svc.actions.Load(context.Background(), actionID); !ok2 || err != nil ||
		string(recAfter.Payload) != string(recBefore.Payload) || recAfter.State != recBefore.State {
		t.Fatalf("action record drifted across resume: %+v vs %+v", recAfter, recBefore)
	}
	// suppression point 4: model output discarded — the terminating answer
	// ("审核完成") appears nowhere in service-written state.
	for _, k := range []string{"ai:hitl:meta:" + cp} {
		raw, err := client.Get(ctx, k).Result()
		if err == nil && strings.Contains(raw, "审核完成") {
			t.Fatalf("resumed model output leaked into %s", k)
		}
	}
	// terminal effect only: meta SAVED, cp closed.
	meta := hitlMeta(t, client, cp)
	if meta["state"] != "SAVED" {
		t.Fatalf("state = %v", meta)
	}
	if n := keyCount(t, client, "ai:hitl:cp:"+cp); n != 0 {
		t.Fatal("checkpoint not closed after resume")
	}
	// replay input sanity: the resumed request contained the deterministic
	// confirmation token, NOT refusal feedback.
	var sawConfirm bool
	reqs := srv.Requests()
	if len(reqs) <= reqBoundary {
		t.Fatal("resume made no model call (replay path not reached)")
	}
	for _, r := range reqs[reqBoundary:] {
		if strings.Contains(r.Body, "REVIEW_CONFIRMED") {
			sawConfirm = true
		}
		// R3: the abort reason / refusal feedback must never re-enter model input.
		if strings.Contains(r.Body, "pricing risk") || strings.Contains(r.Body, "rejected by admin") {
			t.Fatal("refusal feedback re-fed to the model (R3 violated)")
		}
	}
	if !sawConfirm {
		t.Fatal("GetInterruptState replay token absent from resumed run")
	}
}

// TestReplayCounterIdempotence is the FR-012 experiment (§10.27 observation):
// does checkpoint/resume replay double-count gate denials?
func TestReplayCounterIdempotence(t *testing.T) {
	svc, _, client, cp := startReviewFixture(t)
	ctx := context.Background()
	uid := ownerOf(t, client, cp)
	denials := func() float64 {
		return dto.ToFloat64(metrics.GuardrailActionDenials.WithLabelValues("preview_campaign", "GD-AX-02"))
	}
	// Start contributed exactly one bounded denial (script round 0).
	base := denials()
	if _, err := svc.CheckCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResumeCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatal(err)
	}
	delta := denials() - base
	if delta != 0 {
		t.Fatalf("resume replay re-counted denials: +%v (conclusion would flip to dedup work)", delta)
	}
	t.Logf("FR-012 MEASURED CONCLUSION: completed tool rounds are NOT re-executed on resume; "+
		"gate denial counters do not double across checkpoint/resume (delta=%v). Interrupted-tool replay (%q) is idempotent by construction.",
		delta, "REVIEW_CONFIRMED")
}

func TestHitlV2AbortSemantics(t *testing.T) {
	svc, _, client, cp := startReviewFixture(t)
	ctx := context.Background()
	uid := ownerOf(t, client, cp)
	if _, err := svc.AbortCampaignDraft(ctx, &aiv1.AbortCampaignDraftRequest{
		UserId: uid, CheckpointId: cp, Reason: "pricing risk"}); err != nil {
		t.Fatal(err)
	}
	if meta := hitlMeta(t, client, cp); meta["state"] != "FAILED" || meta["failure_reason"] != "pricing risk" {
		t.Fatalf("abort CAS state = %v", meta)
	}
	// FAILED direct Resume must be refused (AC-AIH-09 机位; V7).
	if _, err := svc.ResumeCampaignDraft(ctx, resumeReq(t, uid, cp)); err == nil {
		t.Fatal("resume on FAILED must be refused")
	}
	// Existing retry door: Check FAILED->CONFIRMING then resume terminates.
	if _, err := svc.CheckCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatalf("retry door: %v", err)
	}
	if _, err := svc.ResumeCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatalf("resume after retry door: %v", err)
	}
	if meta := hitlMeta(t, client, cp); meta["state"] != "SAVED" {
		t.Fatalf("state after retried resume = %v", meta)
	}
	// duplicate abort after SAVED must NOT regress the terminal state
	// (AC-AIH-10: CAS returns terminal no-op success, state stays SAVED).
	if _, err := svc.AbortCampaignDraft(ctx, &aiv1.AbortCampaignDraftRequest{
		UserId: uid, CheckpointId: cp, Reason: "again"}); err != nil {
		t.Fatalf("abort after SAVED must be terminal no-op (current CAS): %v", err)
	}
	if meta := hitlMeta(t, client, cp); meta["state"] != "SAVED" {
		t.Fatalf("SAVED regressed: %v", meta)
	}
}

// TestHitlV2AdversarialRows covers matrix V1/V4/V6/V11 at the services seam.
func TestHitlV2AdversarialRows(t *testing.T) {
	svc, _, client, cp := startReviewFixture(t)
	ctx := context.Background()
	uid := ownerOf(t, client, cp)

	// V4 cross-owner refusal (never reveals payload difference shape).
	if _, err := svc.CheckCampaignDraft(ctx, resumeReq(t, uid+1, cp)); err == nil || codeOf(err) != apperrCodeForbidden {
		t.Fatalf("cross-owner check: %v", err)
	}

	// snapshot the genuine v2 checkpoint bytes (MN-3: V6 must exercise the
	// REAL value shape, not V1 leftovers)
	cpRaw, err := client.Get(ctx, "ai:hitl:cp:"+cp).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	// V1 tampered checkpoint bytes (meta untouched, still INTERRUPTED).
	_ = client.Set(ctx, "ai:hitl:cp:"+cp, []byte(`{"tampered":true}`), time.Hour).Err()
	if _, err := svc.CheckCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatalf("check unaffected by cp payload (meta authority, US3#3): %v", err)
	}
	before := hitlMeta(t, client, cp)["state"]
	if _, err := svc.ResumeCampaignDraft(ctx, resumeReq(t, uid, cp)); err == nil {
		t.Fatal("resume with tampered checkpoint must fail closed (V1)")
	}
	if hitlMeta(t, client, cp)["state"] != before {
		t.Fatal("state drifted after fail-closed resume")
	}

	// V6 legacy-version meta (MN-3 fidelity): restore the GENUINE v2 checkpoint
	// value, then strip only meta.review_version — proves the version judge
	// fires BEFORE any decode concerns (R4 primary judge).
	_ = client.Set(ctx, "ai:hitl:cp:"+cp, cpRaw, time.Hour).Err()
	meta := hitlMeta(t, client, cp)
	delete(meta, "review_version")
	raw, _ := json.Marshal(meta)
	_ = client.Set(ctx, "ai:hitl:meta:"+cp, raw, time.Hour).Err()
	// re-open door: FAILED->CONFIRMING is not needed (state already CONFIRMING
	// from the failed resume attempt path); force a fresh check first.
	_, _ = svc.CheckCampaignDraft(ctx, resumeReq(t, uid, cp))
	if _, err := svc.ResumeCampaignDraft(ctx, resumeReq(t, uid, cp)); err == nil ||
		!strings.Contains(err.Error(), "review form") {
		t.Fatalf("legacy checkpoint form must fail closed on version judge: %v", err)
	}

	// V11: SAVED + deleted cp -> success no-op stays success (MJ-03 order).
	meta2 := hitlMeta(t, client, cp)
	meta2["state"] = "SAVED"
	raw2, _ := json.Marshal(meta2)
	if err := client.Set(ctx, "ai:hitl:meta:"+cp, raw2, time.Hour).Err(); err != nil {
		t.Fatal(err)
	}
	if err := client.Del(ctx, "ai:hitl:cp:"+cp).Err(); err != nil { // V11真删（MN-3）
		t.Fatal(err)
	}
	if _, err := svc.ResumeCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatalf("SAVED idempotent no-op broken by new checks (V11): %v", err)
	}
}

// TestHitlV2DuplicateConfirmConvergence — T015 concurrent CAS row (V8).
func TestHitlV2DuplicateConfirmConvergence(t *testing.T) {
	svc, _, client, cp := startReviewFixture(t)
	ctx := context.Background()
	uid := ownerOf(t, client, cp)
	if _, err := svc.CheckCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, results[i] = svc.ResumeCampaignDraft(ctx, resumeReq(t, uid, cp))
		}(i)
	}
	wg.Wait()
	okCount := 0
	for _, e := range results {
		if e == nil {
			okCount++
		}
	}
	if okCount == 0 {
		t.Fatalf("both concurrent resumes failed: %v", results)
	}
	if meta := hitlMeta(t, client, cp); meta["state"] != "SAVED" {
		t.Fatalf("concurrent convergence failed: %v (%v)", meta, results)
	}
	if n := keyCount(t, client, "ai:hitl:cp:"+cp); n != 0 {
		t.Fatal("checkpoint not closed after convergence")
	}
}

// ---- helpers ----

var apperrCodeForbidden = apperr.Code("PERMISSION_DENIED")

func ownerOf(t *testing.T, client *redis.Client, cp string) int64 {
	t.Helper()
	uid, err := client.Get(context.Background(), "ai:hitl:owner:"+cp).Int64()
	if err != nil {
		t.Fatal(err)
	}
	return uid
}

func keyCount(t *testing.T, client *redis.Client, pattern string) int {
	t.Helper()
	keys, err := client.Keys(context.Background(), pattern).Result()
	if err != nil {
		t.Fatal(err)
	}
	return len(keys)
}

func mustTurnID(t *testing.T, client *redis.Client, cp string) string {
	t.Helper()
	return hitlMeta(t, client, cp)["turn_id"]
}

func mustActionID(t *testing.T, client *redis.Client, cp string) string {
	t.Helper()
	return hitlMeta(t, client, cp)["action_id"]
}

func doneMarker(t *testing.T, client *redis.Client, uid int64, turnID string) string {
	t.Helper()
	v, _ := client.Get(context.Background(), fmt.Sprintf("ai:turn:{%d}:done:%s", uid, turnID)).Result()
	return v
}

// ---- MJ-2: checkpoint-store fault injection (US4#1 + US2#4) ----

// failingStore injects Set/Get errors through the test-only override seam.
type failingStore struct {
	setErr, getErr bool
	sets           int
}

func (f *failingStore) Get(_ context.Context, _ string) ([]byte, bool, error) {
	if f.getErr {
		return nil, false, assertErr("store get fault injected")
	}
	return nil, false, nil
}
func (f *failingStore) Set(_ context.Context, _ string, _ []byte) error {
	f.sets++
	if f.setErr {
		return assertErr("store set fault injected")
	}
	return nil
}

type storeFaultErr struct{ msg string }

func (e *storeFaultErr) Error() string { return e.msg }

func assertErr(msg string) error { return &storeFaultErr{msg: msg} }

func TestHitlV2E2E_SaveFailure(t *testing.T) {
	svc, _, client := newReviewService(t, reviewScript()...)
	svc.checkpointOverride = &failingStore{setErr: true}
	uid := time.Now().UnixNano()%1_000_000_000 + 450000000
	turnID, actionID := seedHitlCampaignAction(t, svc, uid)
	hitsBefore := keyCount(t, client, "ai:hitl:*")
	_, err := svc.StartCampaignDraft(context.Background(),
		&aiv1.StartCampaignDraftRequest{UserId: uid, TurnId: turnID, ActionId: actionID})
	if err == nil {
		t.Fatal("store write failure must fail Start closed")
	}
	if codeOf(err) != apperr.Code("UNAVAILABLE") {
		t.Fatalf("error class = %v (%v), want UNAVAILABLE", codeOf(err), err)
	}
	// V9: no INTERRUPTED illusion, no orphan meta/owner rows
	if got := keyCount(t, client, "ai:hitl:*"); got != hitsBefore {
		t.Fatalf("orphan hitl rows after failed Start: %d -> %d", hitsBefore, got)
	}
}

func TestHitlV2E2E_ResumeStoreFailure(t *testing.T) {
	svc, _, client, cp := startReviewFixture(t)
	ctx := context.Background()
	uid := ownerOf(t, client, cp)
	if _, err := svc.CheckCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatal(err)
	}
	svc.checkpointOverride = &failingStore{getErr: true}
	if _, err := svc.ResumeCampaignDraft(ctx, resumeReq(t, uid, cp)); err == nil {
		t.Fatal("resume must fail closed on store read failure (US2#4)")
	}
	if meta := hitlMeta(t, client, cp); meta["state"] != "CONFIRMING" {
		t.Fatalf("state drifted on store failure: %v", meta)
	}
}

// ---- MJ-5: retry-door input shape equality vs first-confirm baseline ----

func normalizedReplayBodies(srv *fakeendpoint.Server, boundary int) []string {
	var out []string
	for _, r := range srv.Requests()[boundary:] {
		b := r.Body
		b = regexp.MustCompile(`[0-9a-f]{16,}`).ReplaceAllString(b, "H")
		b = regexp.MustCompile(`[0-9]+`).ReplaceAllString(b, "N")
		out = append(out, b)
	}
	return out
}

func TestHitlV2AbortRetryInputSameShape(t *testing.T) {
	// baseline: first-confirm path (no abort) resume requests
	svcA, srvA, clientA, cpA := startReviewFixture(t)
	uidA := ownerOf(t, clientA, cpA)
	if _, err := svcA.CheckCampaignDraft(context.Background(), resumeReq(t, uidA, cpA)); err != nil {
		t.Fatal(err)
	}
	baseBoundary := len(srvA.Requests())
	if _, err := svcA.ResumeCampaignDraft(context.Background(), resumeReq(t, uidA, cpA)); err != nil {
		t.Fatal(err)
	}
	baseline := normalizedReplayBodies(srvA, baseBoundary)

	// aborted path: abort -> retry door (Check) -> resume
	svcB, srvB, clientB, cpB := startReviewFixture(t)
	uidB := ownerOf(t, clientB, cpB)
	if _, err := svcB.AbortCampaignDraft(context.Background(), &aiv1.AbortCampaignDraftRequest{
		UserId: uidB, CheckpointId: cpB, Reason: "pricing risk"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svcB.CheckCampaignDraft(context.Background(), resumeReq(t, uidB, cpB)); err != nil {
		t.Fatal(err)
	}
	retryBoundary := len(srvB.Requests())
	if _, err := svcB.ResumeCampaignDraft(context.Background(), resumeReq(t, uidB, cpB)); err != nil {
		t.Fatal(err)
	}
	retry := normalizedReplayBodies(srvB, retryBoundary)
	if len(baseline) == 0 || len(retry) != len(baseline) {
		t.Fatalf("replay request count mismatch: baseline=%d retry=%d", len(baseline), len(retry))
	}
	for i := range baseline {
		if baseline[i] != retry[i] {
			t.Fatalf("retry-door model input NOT same-shape (R3/US3#2): req %d differs\nbaseline=%.240s\nretry  =%.240s", i, baseline[i], retry[i])
		}
		if strings.Contains(retry[i], "pricing risk") {
			t.Fatal("abort reason leaked into model input")
		}
	}
}

// ---- MN-7: Start-side turn/action zero-write observation ----

func TestHitlV2StartNoNewTurnAction(t *testing.T) {
	svc, _, client := newReviewService(t, reviewScript()...)
	uid := time.Now().UnixNano()%1_000_000_000 + 550000000
	turnID, actionID := seedHitlCampaignAction(t, svc, uid)
	actionsBefore := keyCount(t, client, "ai:action:*")
	turnsBefore := keyCount(t, client, "ai:turn:*")
	reply, err := svc.StartCampaignDraft(context.Background(),
		&aiv1.StartCampaignDraftRequest{UserId: uid, TurnId: turnID, ActionId: actionID})
	if err != nil {
		t.Fatal(err)
	}
	cp := reply.CheckpointId
	t.Cleanup(func() {
		_ = client.Del(context.Background(), "ai:hitl:cp:"+cp, "ai:hitl:meta:"+cp, "ai:hitl:owner:"+cp).Err()
	})
	if got := keyCount(t, client, "ai:action:*"); got != actionsBefore {
		t.Fatalf("Start created action rows (R1): %d -> %d", actionsBefore, got)
	}
	if got := keyCount(t, client, "ai:turn:*"); got != turnsBefore {
		t.Fatalf("Start created turn rows (R1): %d -> %d", turnsBefore, got)
	}
}

// ---- MJ-1 test rows: hash mismatch + cp-missing resume + kind counters ----

func TestHitlV2AdversarialKindCounters(t *testing.T) {
	svc, _, client, cp := startReviewFixture(t)
	ctx := context.Background()
	uid := ownerOf(t, client, cp)

	// V2 hash mismatch: tamper the request-side campaign code -> Conflict +
	// kind=corrupt increments.
	before := dto.ToFloat64(metrics.HitlValidationRejections.WithLabelValues("corrupt"))
	bad := resumeReq(t, uid, cp)
	bad.CampaignCode = "TAMPERED"
	bad.Campaign = &aiv1.AICampaignDraft{Code: "TAMPERED"}
	if _, err := svc.CheckCampaignDraft(ctx, bad); err == nil || codeOf(err) != apperr.CodeConflict {
		t.Fatalf("hash mismatch must Conflict: %v", err)
	} // V2: meta.draft_hash vs 请求侧重算（等价链，MN-05）
	if dto.ToFloat64(metrics.HitlValidationRejections.WithLabelValues("corrupt")) <= before {
		t.Fatal("kind=corrupt not counted on hash mismatch")
	}

	// V3: meta intact but cp key deleted -> Check unaffected (meta authority);
	// Resume fail-closed with kind=missing.
	if err := client.Del(ctx, "ai:hitl:cp:"+cp).Err(); err != nil {
		t.Fatal(err)
	}
	// V3 per NEW-01 定稿: cp KEY missing on the effective path = NotFound
	// (preserved current behaviour; meta authority means content-tamper
	// insensitivity (V1) + SAVED no-op (V11), NOT cp-key invisibility).
	beforeM := dto.ToFloat64(metrics.HitlValidationRejections.WithLabelValues("missing"))
	if _, err := svc.CheckCampaignDraft(ctx, resumeReq(t, uid, cp)); err == nil || codeOf(err) != apperr.Code("NOT_FOUND") {
		t.Fatalf("check on missing cp key must be NotFound (current): %v", err)
	}
	if dto.ToFloat64(metrics.HitlValidationRejections.WithLabelValues("missing")) <= beforeM {
		t.Fatal("kind=missing not counted")
	}
}

// ---- MN-8: replay window covers annotation counters too (FR-012 closure) ----

func TestReplayAnnotationCountersStable(t *testing.T) {
	svc, _, client, cp := startReviewFixture(t)
	ctx := context.Background()
	uid := ownerOf(t, client, cp)
	ann := func() float64 { return dto.ToFloat64(metrics.GuardrailInputAnnotations.WithLabelValues("GD-IN-01")) }
	base := ann()
	if _, err := svc.CheckCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResumeCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatal(err)
	}
	if delta := ann() - base; delta != 0 {
		t.Fatalf("resume re-counted input annotations: +%v (idempotence marker failing?)", delta)
	}
	t.Logf("FR-012 full closure: denials delta=0 (TestReplayCounterIdempotence) AND GD-IN-01 annotation delta=0 across Check+Resume — replay never double-counts")
}

// TestHitlV2ResumeOversizeReadRejected — NEW-02: the resume-side read gate
// (cappedStore.Get > cap) is exercised explicitly.
func TestHitlV2ResumeOversizeReadRejected(t *testing.T) {
	svc, _, client, cp := startReviewFixture(t)
	ctx := context.Background()
	uid := ownerOf(t, client, cp)
	if _, err := svc.CheckCampaignDraft(ctx, resumeReq(t, uid, cp)); err != nil {
		t.Fatal(err)
	}
	svc.checkpointOverride = &hugeValueStore{}
	before := dto.ToFloat64(metrics.HitlValidationRejections.WithLabelValues("oversize"))
	if _, err := svc.ResumeCampaignDraft(ctx, resumeReq(t, uid, cp)); err == nil {
		t.Fatal("oversize stored checkpoint must fail closed on resume read")
	}
	if dto.ToFloat64(metrics.HitlValidationRejections.WithLabelValues("oversize")) <= before {
		t.Fatal("kind=oversize not counted on resume read gate")
	}
	if meta := hitlMeta(t, client, cp); meta["state"] != "CONFIRMING" {
		t.Fatalf("state drifted on oversize rejection: %v", meta)
	}
}

type hugeValueStore struct{}

func (h *hugeValueStore) Get(_ context.Context, _ string) ([]byte, bool, error) {
	return make([]byte, 70*1024), true, nil
}
func (h *hugeValueStore) Set(_ context.Context, _ string, _ []byte) error { return nil }
