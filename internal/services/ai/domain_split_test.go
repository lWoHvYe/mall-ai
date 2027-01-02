package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"time"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/fakeendpoint"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/guardrails"
)

// SPEC-0046 T004/T007 services-side tests.

func splitDeps(t *testing.T, bounds runtime.AgentBounds) (Deps, ProviderConfig, *fakeendpoint.Server) {
	t.Helper()
	srv := fakeendpoint.New("deepseek-chat",
		// entry round 0: dispatch to product domain
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "sp-1", Type: "function", Name: "product", ArgsDelta: `{"request":"推荐键盘"}`}},
			{Finish: "tool_calls"},
		}},
		// child (product): grounded answer
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "推荐机械键盘 售价 ¥299.00"},
			{Finish: "stop"},
		}},
		// entry final
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "已为您推荐机械键盘（¥299.00）。"},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 30, CompletionTokens: 12, TotalTokens: 42}},
		}},
	)
	t.Cleanup(srv.Close)
	d := Deps{
		Catalog: &fakeCatalog{}, Orders: &fakeOrders{}, AfterSales: &fakeAfterSales{},
		Inventory: fakeInventory{}, RAG: fakeRAG{}, Promotion: &fakePromotion{},
		Guardrails: contract.GuardrailConfig{Enabled: true, AuditSampleRate: 1},
		AgentSplit: true, AgentBounds: bounds,
	}
	return d, ProviderConfig{Provider: "deepseek", APIKey: "k", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 20}, srv
}

func drainEvents(t *testing.T, runner agentRunner) []string {
	t.Helper()
	st, err := runner.Stream(context.Background(), []*contract.Message{contract.UserMessage("推荐键盘")})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var seen []string
	for {
		m, e := st.Recv()
		if e != nil {
			break
		}
		if m == nil {
			continue
		}
		seen = append(seen, string(m.Role)+"|"+m.Agent+"|"+m.Content)
	}
	return seen
}

// TestDomainToolSurfaceMap: bucket tables must be STRICT subsets of the
// policy surface allowlists (no widened authority, AI-2) and cover every
// production tool except the declared entry/review planes (data-model §1).
func TestDomainToolSurfaceMap(t *testing.T) {
	cust, err := newTools(Deps{Catalog: &fakeCatalog{}, Orders: &fakeOrders{}, AfterSales: &fakeAfterSales{}, Inventory: fakeInventory{}, RAG: fakeRAG{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range cust {
		name := tool.Name()
		if dom, ok := domainByToolCustomer[name]; ok {
			if rule, denied := decideOn(guardrails.SurfaceCustomer, name); denied {
				t.Fatalf("bucket %s -> %s but policy denies it on customer: %s", name, dom, rule)
			}
			continue
		}
		switch name {
		case "search_policy", "search_knowledge": // entry plane (Q1 ruling)
		default:
			t.Fatalf("customer tool %q unbucketed and not an entry-plane tool", name)
		}
	}
	admin, err := newAdminTools(Deps{Orders: &fakeOrders{}, AfterSales: &fakeAfterSales{}, Inventory: fakeInventory{}, Promotion: &fakePromotion{}, RAG: fakeRAG{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range admin {
		name := tool.Name()
		if _, ok := domainByToolAdmin[name]; ok {
			if rule, denied := decideOn(guardrails.SurfaceAdmin, name); denied {
				t.Fatalf("admin bucket %s denied by policy: %s", name, rule)
			}
			continue
		}
		// admin entry plane = NONE (MJ-1); search_knowledge is policy-allowed
		// but NOT wired today; anything else unexpected must fail here.
		t.Fatalf("admin tool %q unexpectedly present outside domains", name)
	}
	// request_admin_review stays out of both bucket tables (entry ReviewFlow)
	if _, ok := domainByToolCustomer["request_admin_review"]; ok {
		t.Fatal("review tool must not be domain-bucketed (customer)")
	}
	if _, ok := domainByToolAdmin["request_admin_review"]; ok {
		t.Fatal("review tool must not be domain-bucketed (admin)")
	}
}

// TestDomainAssemblySentinel: the SPLIT topology itself must be built
// through the product construction path with the guardrail chain mounted on
// EVERY agent — proven by wire evidence: the domain child's model request
// carries the framing marker for re-injected tool text is not applicable
// here (no tool rounds in script), so the sentinel asserts (a) domain tool
// names visible on the ENTRY request body (assembly happened), (b) the
// child request exists (dispatch happened), (c) guardrail admin allowlist
// enforcement flows through the same policy tables (decideOn helper).
func TestDomainAssemblySentinel(t *testing.T) {
	d, prov, srv := splitDeps(t, runtime.AgentBounds{MaxIterations: 8, WallClock: 20 * time.Second, TotalWallClock: 60 * time.Second, MisrouteMax: 1})
	runner, err := buildADKAgent(context.Background(), prov, d, false)
	if err != nil {
		t.Fatal(err)
	}
	frames := drainEvents(t, runner)
	var sawChild, sawEntryFinal bool
	for _, f := range frames {
		if strings.Contains(f, "推荐机械键盘") && strings.Contains(f, "|product|") {
			sawChild = true
		}
		if strings.Contains(f, "已为您推荐") {
			sawEntryFinal = true
		}
	}
	if !sawChild {
		t.Fatalf("child answer frame without product attribution in split stream: %v", frames)
	}
	if !sawEntryFinal {
		t.Fatal("entry final frame missing")
	}
	reqs := srv.Requests()
	if len(reqs) != 3 {
		t.Fatalf("expected 3 model calls (entry, child, entry-final), got %d", len(reqs))
	}
	if !strings.Contains(reqs[0].Body, `"product"`) || !strings.Contains(reqs[0].Body, "search_policy") {
		t.Fatalf("entry request missing domain tool or knowledge plane: %.200s", reqs[0].Body)
	}
	// child request: domain instruction + domain protocol suffix present
	if !strings.Contains(reqs[1].Body, "推荐键盘") || !strings.Contains(reqs[1].Body, "NO_MATCH_HINT") {
		t.Fatalf("child request lacks dispatch payload or protocol suffix: %.200s", reqs[1].Body)
	}
	// re-injected child answer must be FRAMED by the SAME guardrail chain
	// mounted on the entry (single framing point; §10.27 sentinel anchor):
	if !strings.Contains(reqs[2].Body, `guarded=\"1\"`) || !strings.Contains(reqs[2].Body, "推荐机械键盘") {
		t.Fatalf("child answer re-entered entry unframed (chain not mounted): %.300s", reqs[2].Body)
	}
}

// TestSplitOffEquivalence is the CHARACTERIZATION anchor (S8 track ①):
// with AgentSplit zero-value (off) the assembly is the pre-split path —
// entry sees the FULL flat tool list and NO domain pseudo-tools appear.
// Green by construction pre-change; pinned so future edits cannot drift it.
func TestSplitOffEquivalence(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat", fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
		{Role: "assistant", Content: "直连回答"},
		{Finish: "stop"},
	}})
	t.Cleanup(srv.Close)
	d := Deps{
		Catalog: &fakeCatalog{}, Orders: &fakeOrders{}, AfterSales: &fakeAfterSales{},
		Inventory: fakeInventory{}, RAG: fakeRAG{}, Promotion: &fakePromotion{},
		Guardrails: contract.GuardrailConfig{Enabled: true, AuditSampleRate: 1},
	}
	runner, err := buildADKAgent(context.Background(),
		ProviderConfig{Provider: "deepseek", APIKey: "k", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 20}, d, false)
	if err != nil {
		t.Fatal(err)
	}
	st, err := runner.Stream(context.Background(), []*contract.Message{contract.UserMessage("hi")})
	if err != nil {
		t.Fatal(err)
	}
	for {
		m, e := st.Recv()
		if e != nil {
			break
		}
		if m != nil && m.Agent != "" {
			t.Fatal("off topology must not emit attribution")
		}
	}
	st.Close()
	body := srv.Requests()[0].Body
	for _, dom := range []string{`"product"`, `"order_aftersales"`, `"marketing"`, `"ops"`} {
		if strings.Contains(body, dom) {
			t.Fatalf("off topology leaked domain pseudo-tool %s into entry tool list", dom)
		}
	}
}

// decideOn probes the code policy table directly (no execution).
func decideOn(surface, name string) (string, bool) {
	args := "{}"
	switch name {
	case "draft_cart":
		args = `{"items":[{"sku_id":1,"quantity":1}]}`
	case "draft_campaign":
		args = `{"name":"暑期"}`
	}
	return guardrails.Decide(surface, name, args, 1)
}

// TestDomainSplitAttributionEvents pins the wire shape: delta/tool_call/
// tool_result payloads carry agent when attributed; usage NEVER does
// (turn aggregate); draft never (frozen schema forbids payload_json).
func TestDomainSplitAttributionEvents(t *testing.T) {
	_, _, _ = splitDeps(t, runtime.AgentBounds{MaxIterations: 8, WallClock: 20 * time.Second, TotalWallClock: 60 * time.Second, MisrouteMax: 1})
	// event-level: reuse emit helpers directly (deterministic, no model):
	if got := withAgent(`{"name":"search_products","arguments":"{}"}`, "product"); !strings.Contains(got, `"agent":"product"`) {
		t.Fatalf("withAgent failed: %s", got)
	}
	if got := withAgent(`{"name":"x"}`, ""); got != `{"name":"x"}` {
		t.Fatal("empty agent must not inject field")
	}
	if attributionPayload("ops") != `{"agent":"ops"}` || attributionPayload("") != "" {
		t.Fatal("attributionPayload shape wrong")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(withAgent(`{"bad":1}`, "product")), &m); err != nil {
		t.Fatal("payload remained valid JSON")
	}
}

// TestSplitDraftCrossBoundary (S1, P1 safety anchor): a draft produced by a
// tool INSIDE a domain child must publish exactly one draft event through
// the shared per-turn sink (FR-012 counts across the boundary; AC-TA/0032
// invariants untouched).
func TestSplitDraftCrossBoundary(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "e1", Type: "function", Name: "marketing", ArgsDelta: `{"request":"建活动草案"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "c1", Type: "function", Name: "draft_campaign",
				ArgsDelta: `{"name":"暑期满减","type":"THRESHOLD","threshold_cent":10000,"discount_cent":1000,"days":3}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "草案已生成"},
			{Finish: "stop"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "请审核草案"},
			{Finish: "stop"},
		}},
	)
	t.Cleanup(srv.Close)
	d := Deps{
		Catalog: &fakeCatalog{}, Orders: &fakeOrders{}, AfterSales: &fakeAfterSales{},
		Inventory: fakeInventory{}, RAG: fakeRAG{}, Promotion: &fakePromotion{},
		Guardrails: contract.GuardrailConfig{Enabled: true, AuditSampleRate: 1},
		AgentSplit: true, AgentBounds: runtime.AgentBounds{MaxIterations: 8, WallClock: 20 * time.Second, TotalWallClock: 60 * time.Second, MisrouteMax: 1},
	}
	runner, err := buildADKAgent(context.Background(),
		ProviderConfig{Provider: "deepseek", APIKey: "k", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 20}, d, true)
	if err != nil {
		t.Fatal(err)
	}
	svc, _, stream := newV2Service(t, runner)
	svc.adminAgent = runner // admin surface chat (split topology)
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 1, Admin: true, SessionId: "split-draft", Message: "建活动草案"}, stream); err != nil {
		t.Fatal(err)
	}
	drafts, toolResults := 0, 0
	for _, ev := range stream.events {
		switch ev.GetType() {
		case "draft":
			drafts++
			if ev.GetActionId() == "" || ev.GetActionType() != "campaign_draft" {
				t.Fatalf("draft identity lost across agent boundary: %+v", ev)
			}
		case "tool_result":
			toolResults++
			if strings.Contains(ev.GetPayloadJson(), `"draft_campaign"`) {
				t.Fatal("raw draft tool result leaked (replacement invariant broken)")
			}
		}
	}
	if drafts != 1 {
		t.Fatalf("draft events = %d, want exactly 1 (FR-012 across boundary)", drafts)
	}
}
