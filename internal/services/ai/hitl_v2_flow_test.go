package ai

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/redis/go-redis/v9"

	dto "github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/fakeendpoint"
	"github.com/lWoHvYe/mall-ai/internal/platform/apperr"
	"github.com/lWoHvYe/mall-ai/internal/platform/metrics"
)

// SPEC-0045 T004 red group B — services production assembly.
// Red classification (MN-03): TestReviewAssemblySentinel and
// TestHitlV2MetaVersionField are NEW-behavior red-first;
// TestHitlV2StartErrorMappingParity is a CHARACTERIZATION anchor — green on
// the current tree by design, pinned so the migration cannot drift (do NOT
// distort it to force red).

func newReviewService(t *testing.T, responses ...fakeendpoint.Response) (*Service, *fakeendpoint.Server, *redis.Client) {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run the HITL v2 assembly test")
	}
	srv := fakeendpoint.New("deepseek-chat", responses...)
	t.Cleanup(srv.Close)
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	d := Deps{
		Catalog: &fakeCatalog{}, Orders: &fakeOrders{}, AfterSales: &fakeAfterSales{},
		Inventory: fakeInventory{}, RAG: fakeRAG{}, Promotion: &fakePromotion{},
	}
	svc, err := NewService(context.Background(),
		Config{Enabled: true, GuardrailsEnabled: true},
		ProviderConfig{Provider: "deepseek", APIKey: "k", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 20},
		d, client, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	return svc, srv, client
}

func reviewScript() []fakeendpoint.Response {
	return []fakeendpoint.Response{
		// round 1: a REGISTERED admin tool with out-of-bound args — the gate
		// must deny EXACTLY once (chain mounted once; double mount counts 2).
		{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "rv-d", Type: "function", Name: "preview_campaign", ArgsDelta: `{"percent":150}`}},
			{Finish: "tool_calls"},
		}},
		// round 2: suspension through the review tool.
		{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "rv-r", Type: "function", Name: "request_admin_review", ArgsDelta: `{"reason":"pricing"}`}},
			{Finish: "tool_calls"},
		}},
		// round 3 (resume replay path): tool returns REVIEW_CONFIRMED and the
		// model terminates the run — resume must NOT re-suspend (R3).
		{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "审核完成"},
			{Finish: "stop"},
		}},
	}
}

func TestReviewAssemblySentinel(t *testing.T) {
	svc, srv, client := newReviewService(t, reviewScript()...)
	uid := time.Now().UnixNano()%1_000_000_000 + 770000000
	turnID, actionID := seedHitlCampaignAction(t, svc, uid)
	ctx := context.Background()
	cpBefore := dto.ToFloat64(metrics.GuardrailActionDenials.WithLabelValues("preview_campaign", "GD-AX-02"))
	reply, err := svc.StartCampaignDraft(ctx, &aiv1.StartCampaignDraftRequest{UserId: uid, TurnId: turnID, ActionId: actionID})
	if err != nil {
		t.Fatalf("Start via production assembly: %v", err)
	}
	cp := "ai:hitl:cp:" + reply.CheckpointId
	metaKey := "ai:hitl:meta:" + reply.CheckpointId
	ownerKey := "ai:hitl:owner:" + reply.CheckpointId
	t.Cleanup(func() { _ = client.Del(ctx, cp, metaKey, ownerKey).Err() })

	// sentinel 1: guardrail chain actually mounted on the PRODUCTION-built
	// review run — the draft entered the model request framed (fence sentence
	// from the single framing implementation).
	var sawFraming bool
	for _, r := range srv.Requests() {
		if strings.Contains(r.Body, "guarded=\\\"1\\\"") && strings.Contains(r.Body, "untrusted-content") {
			sawFraming = true
		}
	}
	if !sawFraming {
		t.Fatal("production-assembled review run did not frame the draft (chain not mounted — BL-01 shape)")
	}
	// sentinel 2 (CODE-REVIEW MN-1 precision): the denial delta proves the
	// gate is MOUNTED AT ALL (delta=0 would be the BL-01 shape). Single-mount
	// is guaranteed STRUCTURALLY — guardrailHandlers has exactly one call
	// site (buildChatModelAgent) — and behaviorally double-mount would NOT
	// double-count here (outer denial short-circuits the inner), so this
	// assertion is a mount-presence probe, not a count-uniqueness probe.
	// TestGuardrailChainLength covers the handler-count invariant.
	after := dto.ToFloat64(metrics.GuardrailActionDenials.WithLabelValues("preview_campaign", "GD-AX-02"))
	if delta := after - cpBefore; delta != 1 {
		t.Fatalf("denied count delta = %v, want exactly 1 (assembly double-mount?)", delta)
	}
	// external contract fields unchanged (C-A zero-diff surface).
	if reply.CheckpointId == "" || !strings.Contains(reply.DraftJson, "CP-45") && reply.DraftJson == "" {
		t.Fatalf("reply shape drifted: %+v", reply)
	}
}

func TestHitlV2MetaVersionField(t *testing.T) {
	svc, _, client := newReviewService(t, reviewScript()...)
	uid := time.Now().UnixNano()%1_000_000_000 + 880000000
	turnID, actionID := seedHitlCampaignAction(t, svc, uid)
	ctx := context.Background()
	reply, err := svc.StartCampaignDraft(ctx, &aiv1.StartCampaignDraftRequest{UserId: uid, TurnId: turnID, ActionId: actionID})
	if err != nil {
		t.Fatal(err)
	}
	cp := "ai:hitl:cp:" + reply.CheckpointId
	metaKey := "ai:hitl:meta:" + reply.CheckpointId
	ownerKey := "ai:hitl:owner:" + reply.CheckpointId
	t.Cleanup(func() { _ = client.Del(ctx, cp, metaKey, ownerKey).Err() })
	raw, err := client.Get(ctx, metaKey).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]string
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}
	if meta["review_version"] != "v2" {
		t.Fatalf("meta must carry review_version=v2 (cliff primary judge), got %v", meta)
	}
	if meta["state"] != "INTERRUPTED" {
		t.Fatalf("state = %q", meta["state"])
	}
}

// TestHitlV2StartErrorMappingParity — CHARACTERIZATION anchor (green pre- and
// post-migration by design; MN-03 classification). Pins the external error
// classes Start must keep across the model-driven switch (FR-001/SC-003).
func TestHitlV2StartErrorMappingParity(t *testing.T) {
	svc, _, client := newReviewService(t, reviewScript()...)
	ctx := context.Background()
	uid := time.Now().UnixNano()%1_000_000_000 + 990000000
	turnID, actionID := seedHitlCampaignAction(t, svc, uid)

	if _, err := svc.StartCampaignDraft(ctx, &aiv1.StartCampaignDraftRequest{UserId: 0}); err == nil || codeOf(err) != apperr.CodeUnauthenticated {
		t.Fatalf("uid=0 parity broken: %v", err)
	}
	if _, err := svc.StartCampaignDraft(ctx, &aiv1.StartCampaignDraftRequest{UserId: uid, TurnId: turnID, ActionId: "missing-action"}); err == nil || codeOf(err) != apperr.CodeNotFound {
		t.Fatalf("unknown action parity broken: %v", err)
	}
	// valid Start once (consumes claim), then a duplicate Start on the same
	// action must conflict (重复确认面之 Start 侧).
	reply, err := svc.StartCampaignDraft(ctx, &aiv1.StartCampaignDraftRequest{UserId: uid, TurnId: turnID, ActionId: actionID})
	if err != nil {
		t.Fatalf("valid start: %v", err)
	}
	t.Cleanup(func() {
		_ = client.Del(ctx, "ai:hitl:cp:"+reply.CheckpointId, "ai:hitl:meta:"+reply.CheckpointId, "ai:hitl:owner:"+reply.CheckpointId).Err()
	})
	if _, err := svc.StartCampaignDraft(ctx, &aiv1.StartCampaignDraftRequest{UserId: uid, TurnId: turnID, ActionId: actionID}); err == nil || codeOf(err) != apperr.CodeConflict {
		t.Fatalf("duplicate Start must conflict: %v", err)
	}
}

func codeOf(err error) apperr.Code {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return apperr.Code("transport:" + err.Error())
}

// attachReviewAssembly wires a test Service with the SAME review-run assembly
// inputs NewService retains (provider/admin tools/guardrail settings), backed
// by a fakeendpoint script (bounded denial round + suspension). Shared by the
// pre-existing state-machine tests migrated at T017.
func attachReviewAssembly(t *testing.T, svc *Service) {
	t.Helper()
	srv := fakeendpoint.New("deepseek-chat", reviewScript()...)
	t.Cleanup(srv.Close)
	svc.provider = ProviderConfig{Provider: "deepseek", APIKey: "k",
		BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 20}
	d := Deps{
		Catalog: &fakeCatalog{}, Orders: &fakeOrders{}, AfterSales: &fakeAfterSales{},
		Inventory: fakeInventory{}, RAG: fakeRAG{}, Promotion: &fakePromotion{},
	}
	tools, err := newAdminTools(d)
	if err != nil {
		t.Fatal(err)
	}
	svc.reviewTools = tools
	svc.guardrailsCfg = contract.GuardrailConfig{Enabled: true, AuditSampleRate: 1}
}

// TestReviewRunToolAuth is the real-stack regression (stage-5 gate): a review
// run calling a scoped read tool must see the server-injected identity.
func TestReviewRunToolAuth(t *testing.T) {
	if os.Getenv("TEST_REDIS_ADDR") == "" {
		t.Skip("set TEST_REDIS_ADDR to run the review-run auth test")
	}
	// script: percent OK (<=100) preview_campaign call -> gate allows ->
	// endpoint executes against ctx user; then suspension.
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "a-1", Type: "function", Name: "preview_campaign", ArgsDelta: `{"percent":50}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "a-2", Type: "function", Name: "request_admin_review", ArgsDelta: `{"reason":"pricing"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{{Role: "assistant", Content: "done"}, {Finish: "stop"}}},
	)
	t.Cleanup(srv.Close)
	client := redis.NewClient(&redis.Options{Addr: os.Getenv("TEST_REDIS_ADDR")})
	t.Cleanup(func() { _ = client.Close() })
	d := Deps{
		Catalog: &fakeCatalog{}, Orders: &fakeOrders{}, AfterSales: &fakeAfterSales{},
		Inventory: fakeInventory{}, RAG: fakeRAG{}, Promotion: &fakePromotion{},
		Guardrails: contract.GuardrailConfig{Enabled: true, AuditSampleRate: 1},
	}
	svc, err := NewService(context.Background(), Config{Enabled: true, GuardrailsEnabled: true},
		ProviderConfig{Provider: "deepseek", APIKey: "k", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 20},
		d, client, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	uid := time.Now().UnixNano()%1_000_000_000 + 660000000
	turnID, actionID := seedHitlCampaignAction(t, svc, uid)
	_, err = svc.StartCampaignDraft(context.Background(),
		&aiv1.StartCampaignDraftRequest{UserId: uid, TurnId: turnID, ActionId: actionID})
	if err != nil {
		t.Fatalf("review run tool path must carry identity: %v", err)
	}
	for _, r := range srv.Requests() {
		if strings.Contains(r.Body, "authenticated user is required") {
			t.Fatal("identity lost in review-run tool ctx")
		}
	}
}
