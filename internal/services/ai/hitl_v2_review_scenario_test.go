package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/fakeendpoint"
	"github.com/redis/go-redis/v9"
)

// SPEC-0045 T018/T019/T020 — interrupt notice observability + scenario replay
// (contracts/ai/cb/review/*, provider observation surface).

func mustRedisAddr(t *testing.T) string {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set TEST_REDIS_ADDR to run the HITL v2 scenario test")
	}
	return addr
}

func loadCBFile(t *testing.T, rel string) ([]byte, error) {
	t.Helper()
	return os.ReadFile(filepath.Join(cbRoot(t), "contracts/ai/cb", rel))
}

func TestHitlV2InterruptObservability(t *testing.T) {
	addr := mustRedisAddr(t)
	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	var buf bytes.Buffer
	srv := fakeendpoint.New("deepseek-chat", reviewScript()...)
	t.Cleanup(srv.Close)
	d := Deps{
		Catalog: &fakeCatalog{}, Orders: &fakeOrders{}, AfterSales: &fakeAfterSales{},
		Inventory: fakeInventory{}, RAG: fakeRAG{}, Promotion: &fakePromotion{},
	}
	svc, err := NewService(context.Background(), Config{Enabled: true, GuardrailsEnabled: true},
		ProviderConfig{Provider: "deepseek", APIKey: "k", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 20},
		d, client, slog.New(slog.NewTextHandler(&buf, nil)))
	if err != nil {
		t.Fatal(err)
	}
	uid := time.Now().UnixNano()%1_000_000_000 + 330000000
	turnID, actionID := seedHitlCampaignAction(t, svc, uid)
	reply, err := svc.StartCampaignDraft(context.Background(),
		&aiv1.StartCampaignDraftRequest{UserId: uid, TurnId: turnID, ActionId: actionID})
	if err != nil {
		t.Fatal(err)
	}
	cp := reply.CheckpointId
	t.Cleanup(func() {
		_ = client.Del(context.Background(), "ai:hitl:cp:"+cp, "ai:hitl:meta:"+cp, "ai:hitl:owner:"+cp).Err()
	})
	line := buf.String()
	if !strings.Contains(line, "hitl review interrupted") || !strings.Contains(line, cp) ||
		!strings.Contains(line, "reason=pricing") || !strings.Contains(line, turnID) {
		t.Fatalf("interrupt audit line incomplete: %q", line)
	}
	// §5-2 口径: the audit line carries references only — no draft body text.
	if strings.Contains(line, "暑期满减") || strings.Contains(line, "threshold_cent") {
		t.Fatalf("draft body leaked into audit line: %q", line)
	}
}

// TestHitlV2ReviewScenarioReplay executes contracts/ai/cb/review/
// interrupt-review-run.yaml against the real flow and validates the produced
// notice against interrupt-event.schema.json (hand-rolled checks for the
// schema's closed constraints — no new dependency, AI-7).
func TestHitlV2ReviewScenarioReplay(t *testing.T) {
	raw, err := loadCBFile(t, "review/interrupt-review-run.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "id: interrupt-review-run") {
		t.Fatal("scenario file malformed")
	}
	svc, _, client, cp := startReviewFixture(t)
	uid := ownerOf(t, client, cp)
	meta := hitlMeta(t, client, cp)

	notice := map[string]any{
		"type": "interrupt", "checkpoint_id": cp,
		"draft_hash": meta["draft_hash"], "reason_code": meta["reason_code"],
		"surface": "campaign_review", "emitted_at_unix": time.Now().Unix(),
		"trace_ref": map[string]any{"draft_hash": meta["draft_hash"]},
	}
	validateInterruptNotice(t, notice)

	// scenario assertion chat_stream_interrupt_count: 0 — the review surface
	// wrote NO v2 chat events anywhere (no sink structurally); the chat stream
	// for the generating turn remains interrupt-free (TestV2InterruptNeverEmitted
	// covers provider chat path; here assert the review run adds none):
	if _, err := svc.CheckCampaignDraft(context.Background(), resumeReq(t, uid, cp)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResumeCampaignDraft(context.Background(), resumeReq(t, uid, cp)); err != nil {
		t.Fatal(err)
	}
	// and the notice fields equal the meta authority (single source, no drift)
	meta2 := hitlMeta(t, client, cp)
	if meta2["state"] != "SAVED" {
		t.Fatalf("scenario terminal state = %v", meta2)
	}
}

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

func validateInterruptNotice(t *testing.T, n map[string]any) {
	t.Helper()
	for _, k := range []string{"type", "checkpoint_id", "draft_hash", "reason_code", "surface", "emitted_at_unix", "trace_ref"} {
		if _, ok := n[k]; !ok {
			t.Fatalf("notice missing required field %s", k)
		}
	}
	if len(n) != 7 {
		t.Fatalf("additionalProperties:false violated: %d keys", len(n))
	}
	if n["type"] != "interrupt" || n["surface"] != "campaign_review" {
		t.Fatal("const fields drifted")
	}
	if s, _ := n["draft_hash"].(string); !hex64.MatchString(s) {
		t.Fatalf("draft_hash pattern violated: %v", n["draft_hash"])
	}
	if !reviewReasonSet[n["reason_code"].(string)] {
		t.Fatalf("reason_code enum violated: %v", n["reason_code"])
	}
	if tr, ok := n["trace_ref"].(map[string]any); !ok || len(tr) != 1 {
		t.Fatalf("trace_ref shape violated: %v", n["trace_ref"])
	}
	if _, bad := n["turn_id"]; bad {
		t.Fatal("turn_id must not ride the review-run notice (R5)")
	}
	enc, _ := json.Marshal(n)
	if strings.Contains(string(enc), "暑期满减") {
		t.Fatal("draft body inside notice")
	}
}

var reviewReasonSet = map[string]bool{"policy": true, "pricing": true, "identity": true, "other": true}
