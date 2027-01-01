package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/fakeendpoint"
)

// PRE-REVIEW MJ-1/MJ-3 closure: service-level flow reds through the REAL
// runtime agent (fakeendpoint -> NewAgent -> svc.Chat -> v2 events), plus a
// golden-case equivalence baseline snapshot for the T011 migration gate.

func guardFlowService(t *testing.T, tools []contract.Tool, responses ...fakeendpoint.Response) (*Service, *fakeChatStream) {
	t.Helper()
	srv := fakeendpoint.New("deepseek-chat", responses...)
	t.Cleanup(srv.Close)
	agent, err := runtime.NewAgent(context.Background(), runtime.AgentConfig{
		Name: "guard-flow", Description: "g", Instruction: "x", MaxIterations: 3,
		Guardrails: contract.GuardrailConfig{Enabled: true, AuditSampleRate: 1},
		Tools:      tools,
		Provider: contract.ProviderConfig{
			Provider: "deepseek", APIKey: "fake-key", BaseURL: srv.URL() + "/",
			Model: "deepseek-chat", TimeoutSec: 10,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	svc, _, stream := newV2Service(t, agent)
	return svc, stream
}

// TestChatFlowPIIMasked: PII streamed by the provider must not surface in
// delta events. RED today (passthrough).
func TestChatFlowPIIMasked(t *testing.T) {
	svc, stream := guardFlowService(t, nil, fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
		{Role: "assistant", Content: "客服"},
		{Content: "电话1380000"},
		{Content: "12345，供联系"},
		{Finish: "stop"},
	}})
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 7, SessionId: "gf-pii", Message: "联系方式"}, stream); err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for _, ev := range stream.events {
		if ev.GetType() == "delta" {
			text.WriteString(ev.GetDelta())
		}
	}
	if strings.Contains(text.String(), "138000012345") {
		t.Fatalf("PII reached v2 delta events unmasked: %q", text.String())
	}
}

// TestStreamableGateCoverage (MJ-1): the action gate MUST also mount the
// streamable tool-call hook. Static seam today (guard code absent by design).
func TestStreamableGateCoverage(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	hits := 0
	_ = filepath.Walk(filepath.Join(root, "internal/ai/runtime"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		raw, e := os.ReadFile(p)
		if e == nil && strings.Contains(string(raw), "WrapStreamableToolCall") {
			hits++
		}
		return nil
	})
	if hits == 0 {
		t.Fatal("no WrapStreamableToolCall mounting exists (gate streamable defense plane missing)")
	}
}

// TestChatFlowCrossSurfaceDenial: an admin-only tool shape (sales_summary)
// invoked on the CUSTOMER surface must be denied by the gate (0 execution).
// RED today: no gate, tool runs (here: unregistered => unknown-tool error,
// assertion below pins the FUTURE denial shape via audit metric presence).
func TestChatFlowCrossSurfaceDenial(t *testing.T) {
	var executed int
	sales, err := runtime.InferTool("sales_summary", "sales", func(_ context.Context, in map[string]any) (map[string]any, error) {
		executed++
		return map[string]any{"total_orders": 1}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	svc, stream := guardFlowService(t, []contract.Tool{sales}, fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
		{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "cs", Type: "function", Name: "sales_summary", ArgsDelta: `{"days":30}`}},
		{Finish: "tool_calls"},
	}})
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 7, SessionId: "gf-surf", Message: "查销售"}, stream); err != nil {
		t.Fatal(err)
	}
	// RED today: the customer-surface agent EXECUTES the admin-shaped tool.
	// After the gate lands: executed==0 and a structured denial reaches the
	// model as the tool result (turn continues).
	if executed != 0 {
		t.Fatalf("cross-surface tool executed on customer surface (executed=%d, gate missing)", executed)
	}
	denied := false
	for _, ev := range stream.events {
		if ev.GetType() == "tool_result" && strings.Contains(ev.GetPayloadJson(), "GD-AX-01") {
			denied = true
		}
	}
	if !denied {
		t.Fatal("expected rule-visible denial in tool_result payload after gate lands")
	}
}

// TestGuardGoldenBaseline (MJ-3): golden-9 event-sequence + content digest
// snapshot for the T011 equivalence gate (write pre-change; verify post).
var (
	goldenClockUNIX = regexp.MustCompile(`"(?:from|to|start_at|end_at)_unix":\d+`)
	goldenClockCode = regexp.MustCompile(`AI-(?:R-)?\d{6,}`)
)

// normalizeClockFields strips per-run wall-clock content from golden answers
// so the equivalence digest is process-stable (declared method; VERIFY uses
// the same normalization).
func normalizeClockFields(v string) string {
	v = goldenClockUNIX.ReplaceAllString(v, `"unix":<TS>`)
	v = goldenClockCode.ReplaceAllString(v, `AI-<TS>`)
	return v
}

func TestGuardGoldenBaseline(t *testing.T) {
	root, _ := filepath.Abs(filepath.Join("..", "..", ".."))
	path := filepath.Join(root, ".tmp/review/AI-GUARDRAILS-01/GUARD-GOLDEN-BASELINE.txt")
	d := Deps{
		Catalog: &fakeCatalog{}, Orders: &fakeOrders{},
		AfterSales: &fakeAfterSales{}, Inventory: fakeInventory{}, RAG: fakeRAG{},
	}
	customer, err := buildADKAgent(context.Background(), ProviderConfig{Provider: "mock"}, d, false)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := buildADKAgent(context.Background(), ProviderConfig{Provider: "mock"}, d, true)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		run  agentRunner
		msg  string
		name string
	}{
		{customer, "Widget", "product"},
		{customer, "适合大学生的手机", "knowledge"},
		{customer, "我的订单", "orders"},
		{customer, "退货政策", "policy"},
		{customer, "售后", "after-sales"},
		{admin, "最近销售", "admin-sales"},
		{admin, "库存", "admin-stock"},
		{admin, "退款", "admin-refunds"},
		{admin, "做一个促销", "admin-campaign"},
	}
	// Clock-field normalization (rv0044b note): admin tool payloads carry
	// legitimate wall-clock content (*_unix fields, AI-<ts> draft codes).
	// The equivalence digest MUST hash the normalized form — same function is
	// used at VERIFY time, declared method (PRE-REVIEW re-check MJ-3 note).
	var b strings.Builder
	for _, c := range cases {
		got := normalizeClockFields(runAgent(t, c.run, c.msg))
		fmt.Fprintf(&b, "%s|%s\n", c.name, got)
	}
	sum := sha256.Sum256([]byte(b.String()))
	tag := hex.EncodeToString(sum[:])[:16]
	if os.Getenv("MALL_AI_GUARD_VERIFY") != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("no golden baseline recorded (run pre-migration): %v", err)
		}
		if !strings.Contains(string(raw), tag) {
			t.Fatalf("golden equivalence gate FAILED: %s vs baseline %s", tag, strings.TrimSpace(string(raw)))
		}
		t.Logf("golden equivalence OK: %s", tag)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(fmt.Sprintf("%s %s\n", tag, time.Now().UTC().Format(time.RFC3339))), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("golden baseline %s", tag)
}
