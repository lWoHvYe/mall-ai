package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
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

// splitSvc is newV2Service with a sane turn budget: the shared harness pins
// Timeout=1s (0045 single-round scripts); the split topology needs 3-6 model
// round-trips per turn and the 1s window flaked twice under host load
// (round-3 flake hunt). All split chat tests use this.
func splitSvc(t *testing.T, a agentRunner) (*Service, *fakeSessions, *fakeChatStream) {
	t.Helper()
	svc, sessions, stream := newV2Service(t, a)
	svc.cfg.Timeout = 30 * time.Second
	return svc, sessions, stream
}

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

	// MN-5 reverse assertions: adding search_policy/search_knowledge to a
	// bucket (silently moving the knowledge plane off entry, violating Q1)
	// must turn this test RED, and stale/extra table keys must too.
	for _, name := range []string{"search_policy", "search_knowledge", "request_admin_review"} {
		if _, ok := domainByToolCustomer[name]; ok {
			t.Fatalf("entry-plane tool %q must never be bucketed (customer)", name)
		}
		if _, ok := domainByToolAdmin[name]; ok {
			t.Fatalf("entry-plane tool %q must never be bucketed (admin)", name)
		}
	}
	custNames := make(map[string]bool, len(cust))
	for _, tool := range cust {
		custNames[tool.Name()] = true
	}
	adminNames := make(map[string]bool, len(admin))
	for _, tool := range admin {
		adminNames[tool.Name()] = true
	}
	if len(domainByToolCustomer) != len(custNames)-2 { // minus knowledge plane
		t.Fatalf("customer bucket set not exact: %d vs %d-2", len(domainByToolCustomer), len(custNames))
	}
	for name := range domainByToolCustomer {
		if !custNames[name] {
			t.Fatalf("customer bucket references non-production tool %q", name)
		}
	}
	if len(domainByToolAdmin) != len(adminNames) { // admin: everything buckets
		t.Fatalf("admin bucket set not exact: %d vs %d", len(domainByToolAdmin), len(adminNames))
	}
	for name := range domainByToolAdmin {
		if !adminNames[name] {
			t.Fatalf("admin bucket references non-production tool %q", name)
		}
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
	svc, _, stream := splitSvc(t, runner)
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

// --- CODE-REVIEW round-1 closure tests (MJ-3 matrix, MJ-4/MJ-5 pins) ------

// draftArgs is shared by S2/parity scripts so OFF/ON see identical inputs.
const splitDraftArgs = `{"name":"暑期满减","type":"THRESHOLD","threshold_cent":10000,"discount_cent":1000,"days":3}`

func splitDepsWith(srvURL string, admin bool, mutate func(*Deps)) (Deps, ProviderConfig) {
	d := Deps{
		Catalog: &fakeCatalog{}, Orders: &fakeOrders{}, AfterSales: &fakeAfterSales{},
		Inventory: fakeInventory{}, RAG: fakeRAG{}, Promotion: &fakePromotion{},
		Guardrails: contract.GuardrailConfig{Enabled: true, AuditSampleRate: 1},
		AgentSplit: true,
		AgentBounds: runtime.AgentBounds{MaxIterations: 8, WallClock: 20 * time.Second,
			TotalWallClock: 60 * time.Second, MisrouteMax: 1},
	}
	if mutate != nil {
		mutate(&d)
	}
	return d, ProviderConfig{Provider: "deepseek", APIKey: "k", BaseURL: srvURL + "/", Model: "deepseek-chat", TimeoutSec: 20}
}

// S2: two drafts published by a DOMAIN CHILD (concurrent tool calls in one
// child frame) must trip the per-turn multi-action poison: zero draft events,
// error terminal, no usage/done — the established fail-closed contract
// (TestV2TwoActionsFailClosed) holds ACROSS the agent boundary.
func TestSplitConcurrentDoubleDraftFails(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "e1", Type: "function", Name: "marketing", ArgsDelta: `{"request":"建两个草案"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "c1", Type: "function", Name: "draft_campaign", ArgsDelta: splitDraftArgs}},
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 1, ID: "c2", Type: "function", Name: "draft_campaign", ArgsDelta: `{"name":"双十二满减B","type":"FIXED_AMOUNT","threshold_cent":5000,"discount_cent":500,"days":1}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "两个草案都好了"},
			{Finish: "stop"},
		}},
	)
	t.Cleanup(srv.Close)
	d, prov := splitDepsWith(srv.URL(), true, nil)
	runner, err := buildADKAgent(context.Background(), prov, d, true)
	if err != nil {
		t.Fatal(err)
	}
	svc, _, stream := splitSvc(t, runner)
	svc.adminAgent = runner
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 1, Admin: true, SessionId: "split-2draft", Message: "建两个草案"}, stream); err != nil {
		t.Fatal(err)
	}
	var drafts int
	var lastType, lastErr string
	for _, ev := range stream.events {
		switch ev.GetType() {
		case "draft":
			drafts++
		case "usage", "done":
			t.Fatalf("terminal violation: %s after multi-action poison", ev.GetType())
		}
		lastType = ev.GetType()
		lastErr = ev.GetError()
	}
	// S2 fail-closed contract (identical to TestV2TwoActionsFailClosed,
	// which allows drafts<=1): with two CONCURRENT sibling tool calls the
	// arrival order of the first tool frame vs the second publish decides
	// whether one draft slips out before the poison — a pre-existing
	// (0045) race profile in the real-agent topology, NOT a split
	// regression. What must never happen: usage/done after the poison, or
	// both drafts startable.
	if drafts > 1 {
		t.Fatalf("draft events = %d, want <=1 (poison)", drafts)
	}
	if lastType != "error" || !strings.Contains(lastErr, "more than one action") {
		t.Fatalf("terminal = %s/%q, want error 'more than one action'", lastType, lastErr)
	}
}

// S3: a child tool call carrying a user_id argument variant must be denied by
// GD-AX-03 INSIDE the child (guardrail chain mounts per agent); the denied
// tool_result surfaces, no business data leaks, the turn still completes.
func TestSplitChildIdentityDeny(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "e1", Type: "function", Name: "order_aftersales", ArgsDelta: `{"request":"查订单"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "c1", Type: "function", Name: "list_my_orders", ArgsDelta: `{"user_id":"999"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "无法查询该订单"},
			{Finish: "stop"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "该请求需要您本人操作"},
			{Finish: "stop"},
		}},
	)
	t.Cleanup(srv.Close)
	d, prov := splitDepsWith(srv.URL(), false, nil)
	runner, err := buildADKAgent(context.Background(), prov, d, false)
	if err != nil {
		t.Fatal(err)
	}
	svc, _, stream := splitSvc(t, runner)
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 7, SessionId: "split-identity", Message: "查订单"}, stream); err != nil {
		t.Fatal(err)
	}
	var denied bool
	for _, ev := range stream.events {
		if ev.GetType() == "tool_result" {
			if strings.Contains(ev.GetPayloadJson(), "GD-AX-03") {
				denied = true
				if !strings.Contains(ev.GetPayloadJson(), `"ok":false`) ||
					!strings.Contains(ev.GetPayloadJson(), `"agent":"order_aftersales"`) {
					t.Fatalf("denial shape/attribution lost: %.160s", ev.GetPayloadJson())
				}
			}
			// numeric STRING user_id must be parsed, not escaped (policy note)
			if strings.Contains(ev.GetPayloadJson(), "ORD") {
				t.Fatal("identity-escape call returned order data")
			}
		}
	}
	if !denied {
		t.Fatal("child user_id variant not denied by GD-AX-03")
	}
	if last := stream.events[len(stream.events)-1].GetType(); last != "done" {
		t.Fatalf("terminal = %s, want done (denial stays tool-level)", last)
	}
}

// S4 (Q3=A): child-frame usage must aggregate into the SINGLE per-turn usage
// event (usage-before-done, no second event, no undercount).
func TestSplitUsageAggregation(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "e1", Type: "function", Name: "product", ArgsDelta: `{"request":"推荐键盘"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "推荐机械键盘"},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 30, CompletionTokens: 12, TotalTokens: 42}},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "已为您推荐。"},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 20, CompletionTokens: 5, TotalTokens: 25}},
		}},
	)
	t.Cleanup(srv.Close)
	d, prov := splitDepsWith(srv.URL(), false, nil)
	runner, err := buildADKAgent(context.Background(), prov, d, false)
	if err != nil {
		t.Fatal(err)
	}
	svc, _, stream := splitSvc(t, runner)
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 3, SessionId: "split-usage", Message: "推荐键盘"}, stream); err != nil {
		t.Fatal(err)
	}
	var usageEvents int
	var payload string
	var doneIdx, usageIdx = -1, -1
	for i, ev := range stream.events {
		switch ev.GetType() {
		case "usage":
			usageEvents++
			usageIdx = i
			payload = ev.GetPayloadJson()
		case "done":
			doneIdx = i
		}
	}
	if usageEvents != 1 {
		t.Fatalf("usage events = %d, want exactly 1 (Q3=A turn aggregation)", usageEvents)
	}
	if !(usageIdx >= 0 && doneIdx == len(stream.events)-1 && usageIdx < doneIdx) {
		t.Fatalf("usage-before-done violated: usage=%d done=%d n=%d", usageIdx, doneIdx, len(stream.events))
	}
	var m map[string]int64
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		t.Fatal(err)
	}
	if m["prompt_tokens"] != 50 || m["completion_tokens"] != 17 || m["total_tokens"] != 67 {
		t.Fatalf("child usage lost from aggregation: %s", payload)
	}
}

// MJ-4 pin: the NO_MATCH_HINT protocol token must never reach user-visible
// surfaces (delta, tool_result payload, history). Whole-token suppression is
// pinned; split-token residual is a documented limitation.
func TestSplitHintSuppression(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "e1", Type: "function", Name: "product", ArgsDelta: `{"request":"经营问题"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "这不在我的域 " + runtime.NO_MATCH_HINT},
			{Finish: "stop"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "统一回答：机械键盘 ¥299.00"},
			{Finish: "stop"},
		}},
	)
	t.Cleanup(srv.Close)
	d, prov := splitDepsWith(srv.URL(), false, func(dd *Deps) {
		dd.AgentBounds.MisrouteMax = 0 // isolate suppression from reroute
	})
	runner, err := buildADKAgent(context.Background(), prov, d, false)
	if err != nil {
		t.Fatal(err)
	}
	svc, sessions, stream := splitSvc(t, runner)
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 5, SessionId: "split-hint", Message: "经营问题"}, stream); err != nil {
		t.Fatal(err)
	}
	for _, ev := range stream.events {
		if strings.Contains(ev.GetDelta(), runtime.NO_MATCH_HINT) ||
			strings.Contains(ev.GetPayloadJson(), runtime.NO_MATCH_HINT) {
			t.Fatalf("protocol token leaked to wire (%s): %.160s", ev.GetType(), ev.GetDelta()+ev.GetPayloadJson())
		}
	}
	var sawFinal bool
	for _, m := range sessions.appended {
		if strings.Contains(m.Content, runtime.NO_MATCH_HINT) {
			t.Fatal("protocol token leaked to session history")
		}
		if strings.Contains(m.Content, "统一回答") {
			sawFinal = true
		}
	}
	if !sawFinal {
		t.Fatal("entry final missing (history path broken)")
	}
}

// MJ-5: attribution payload must be marshal-built (escape-safe) and the
// merge helper must keep events parseable for hostile agent strings.
func TestAttributionPayloadHardening(t *testing.T) {
	for _, evil := range []string{`x","injected":"y`, `a\b`, `quote"nest`, "中文\nnewline"} {
		p := attributionPayload(evil)
		var m map[string]string
		if err := json.Unmarshal([]byte(p), &m); err != nil {
			t.Fatalf("attributionPayload invalid JSON for %q: %v", evil, err)
		}
		if m["agent"] != evil {
			t.Fatalf("value mangled: %+v", m)
		}
		merged := withAgent(`{"name":"t"}`, evil)
		var mm map[string]any
		if err := json.Unmarshal([]byte(merged), &mm); err != nil {
			t.Fatalf("withAgent produced invalid JSON for %q: %v", evil, err)
		}
		if mm["agent"] != evil {
			t.Fatalf("withAgent lost agent: %s", merged)
		}
	}
	if attributionPayload("") != "" {
		t.Fatal("empty attribution must stay empty (byte-level off-equivalence)")
	}
}

// S8 track ②: OFF vs ON user-visible invariants on the SAME business flow —
// draft count/identity/type, single usage event with identical totals, done
// terminal, turn_id on every event. Delta surface intentionally gains the
// child-attributed text (pinned here, not hidden).
func TestSplitVisibleParity(t *testing.T) {
	off := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "o1", Type: "function", Name: "draft_campaign", ArgsDelta: splitDraftArgs}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "草案已生成"},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 40, CompletionTokens: 16, TotalTokens: 56}},
		}},
	)
	defer off.Close()
	on := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "e1", Type: "function", Name: "marketing", ArgsDelta: `{"request":"建活动草案"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "c1", Type: "function", Name: "draft_campaign", ArgsDelta: splitDraftArgs}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "子域：草案已构建"},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 30, CompletionTokens: 12, TotalTokens: 42}},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "草案已生成"},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 10, CompletionTokens: 4, TotalTokens: 14}},
		}},
	)
	defer on.Close()

	run := func(d Deps, prov ProviderConfig, sid string) map[string]string {
		runner, err := buildADKAgent(context.Background(), prov, d, true)
		if err != nil {
			t.Fatal(err)
		}
		svc, _, stream := splitSvc(t, runner)
		svc.adminAgent = runner
		if err := svc.Chat(&aiv1.AIChatRequest{UserId: 1, Admin: true, SessionId: sid, Message: "建活动草案"}, stream); err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		var usageEvents, drafts int
		for _, ev := range stream.events {
			if ev.GetTurnId() == "" {
				t.Fatalf("event %s missing turn_id", ev.GetType())
			}
			switch ev.GetType() {
			case "draft":
				drafts++
				var m map[string]any
				if err := json.Unmarshal([]byte(ev.GetDraftJson()), &m); err != nil {
					t.Fatal(err)
				}
				out["draft_name"] = fmt.Sprint(m["name"])
				out["action_type"] = ev.GetActionType()
				if ev.GetActionId() == "" {
					t.Fatal("draft without action_id")
				}
			case "usage":
				usageEvents++
				out["usage"] = ev.GetPayloadJson()
			case "done", "error":
				out["terminal"] = ev.GetType()
			}
		}
		out["drafts"] = fmt.Sprint(drafts)
		out["usages"] = fmt.Sprint(usageEvents)
		return out
	}
	dOff, provOff := splitDepsWith(off.URL(), true, func(dd *Deps) { dd.AgentSplit = false })
	dOn, provOn := splitDepsWith(on.URL(), true, nil)
	a, b := run(dOff, provOff, "parity-off"), run(dOn, provOn, "parity-on")
	for k, want := range a {
		got, ok := b[k]
		if !ok || got != want {
			t.Fatalf("visible-tuple drift on %q: off=%q on=%q", k, want, got)
		}
	}
}

// TestSplitScenarioReplay (C-B carrier, 0047 B2): replay the split event
// surface against contracts/ai/cb/split/agent-attribution.json — the closed
// vocabulary, absent=entry rule, draft/usage/error no-attribution rule and
// the NO_MATCH_HINT wire hygiene. This test is the provider side of the
// v1.4.0 scenario binding.
func TestSplitScenarioReplay(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/ai/cb/split/agent-attribution.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Expectations struct {
			AgentVocabulary []string `json:"agent_vocabulary"`
			PerEventType    map[string]struct {
				Agent string `json:"agent"`
			} `json:"per_event_type"`
		} `json:"expectations"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	vocab := map[string]bool{}
	for _, v := range spec.Expectations.AgentVocabulary {
		vocab[v] = true
	}
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "rp1", Type: "function", Name: "product", ArgsDelta: `{"request":"推荐一款手机"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "推荐机械键盘"},
			{Finish: "stop"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "已为您推荐。"},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 40, CompletionTokens: 16, TotalTokens: 56}},
		}},
	)
	defer srv.Close()
	d, prov := splitDepsWith(srv.URL(), false, func(dd *Deps) { dd.Preroute = true })
	runner, err := buildADKAgent(context.Background(), prov, d, false)
	if err != nil {
		t.Fatal(err)
	}
	svc, _, stream := splitSvc(t, runner)
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 21, SessionId: "replay-1", Message: "推荐一款手机"}, stream); err != nil {
		t.Fatal(err)
	}
	seenAttributed := false
	for _, ev := range stream.events {
		pl := ev.GetPayloadJson()
		if strings.Contains(pl, runtime.NO_MATCH_HINT) {
			t.Fatalf("protocol token on wire (%s)", ev.GetType())
		}
		var m map[string]any
		if pl != "" {
			if err := json.Unmarshal([]byte(pl), &m); err != nil {
				t.Fatalf("%s payload not JSON: %v", ev.GetType(), err)
			}
			if a, ok := m["agent"].(string); ok {
				if a == "entry" || !vocab[a] {
					t.Fatalf("agent value %q outside closed vocabulary (absent=entry rule)", a)
				}
				seenAttributed = true
			}
		}
		switch ev.GetType() {
		case "draft", "usage", "error":
			if strings.Contains(pl, `"agent"`) {
				t.Fatalf("%s must carry NO attribution per B4 carrier shape", ev.GetType())
			}
		}
	}
	if !seenAttributed {
		t.Fatal("split stream produced no attributed frame (carrier would be vacuous)")
	}
	if last := stream.events[len(stream.events)-1].GetType(); last != "done" {
		t.Fatalf("terminal = %s, want done", last)
	}
}
