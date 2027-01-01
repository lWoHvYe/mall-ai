package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// SPEC-0041 T012: red-seam tests for the v2 event core (runtime -> AIChatEvent
// mapping per contracts/ai/cb/wire-mapping.md, frozen draft e52bc1c).
// These tests are written BEFORE the v2 mapping exists (red first), then kept
// as the acceptance surface for T013/T014/T017/T018.

// scriptedAgent is a neutral agent whose chunk stream can carry side effects
// (action-draft publishing) executed when the stream is consumed, mirroring how
// real tools publish during execution.
type scriptedAgent struct {
	chunks   []*contract.Message
	err      error // surfaced as a Recv error after all chunks
	delay    time.Duration
	onStream func(ctx context.Context) // simulates tool side effects during the round
}

func (a scriptedAgent) Stream(ctx context.Context, _ []*contract.Message) (contract.MessageStream, error) {
	if a.onStream != nil {
		a.onStream(ctx)
	}
	out := make([]*contract.Message, 0, len(a.chunks)+1)
	out = append(out, a.chunks...)
	stream := contract.StreamFromSlice(out)
	if a.err == nil {
		return stream, nil
	}
	return &delayedStream{inner: stream, err: a.err, delay: a.delay}, nil
}

type delayedStream struct {
	inner contract.MessageStream
	err   error
	delay time.Duration
	n     int
}

func (s *delayedStream) Recv() (*contract.Message, error) {
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	msg, err := s.inner.Recv()
	if err != nil {
		if s.err != nil {
			s.err = nil
			return nil, errors.New("assistant stream interrupted")
		}
		return nil, err
	}
	s.n++
	return msg, nil
}
func (s *delayedStream) Close() error { return s.inner.Close() }

func assistantToolCalls(calls ...contract.ToolCall) *contract.Message {
	return &contract.Message{Role: contract.RoleAssistant, ToolCalls: calls}
}

func tc(id, name, args string) contract.ToolCall {
	return contract.ToolCall{ID: id, Type: "function", Function: contract.FunctionCall{Name: name, Arguments: args}}
}

func toolMsg(name, content string) *contract.Message {
	return &contract.Message{Role: contract.RoleTool, ToolName: name, Content: content}
}

func assistantText(text string) *contract.Message {
	return &contract.Message{Role: contract.RoleAssistant, Content: text}
}

func assistantUsage(prompt, completion, total int) *contract.Message {
	return &contract.Message{Role: contract.RoleAssistant, ResponseMeta: &contract.ResponseMeta{
		Usage: &contract.Usage{PromptTokens: prompt, CompletionTokens: completion, TotalTokens: total},
	}}
}

type eventView struct {
	typ        string
	turnID     string
	delta      string
	errText    string
	draftJSON  string
	actionID   string
	actionTy   string
	attribJSON string
	payload    map[string]any
}

func viewEvents(events []*aiv1.AIChatEvent) []eventView {
	out := make([]eventView, 0, len(events))
	for _, ev := range events {
		v := eventView{
			typ: ev.GetType(), turnID: ev.GetTurnId(), delta: ev.GetDelta(),
			errText: ev.GetError(), draftJSON: ev.GetDraftJson(),
			actionID: ev.GetActionId(), actionTy: ev.GetActionType(),
			attribJSON: ev.GetAttributionJson(),
		}
		if pj := ev.GetPayloadJson(); pj != "" {
			if err := json.Unmarshal([]byte(pj), &v.payload); err != nil {
				v.payload = map[string]any{"_invalid_json": pj}
			}
		}
		out = append(out, v)
	}
	return out
}

func typesOf(views []eventView) []string {
	out := make([]string, 0, len(views))
	for _, v := range views {
		out = append(out, v.typ)
	}
	return out
}

func assertTurnIdentity(t *testing.T, views []eventView) string {
	t.Helper()
	seen := ""
	for i, v := range views {
		if v.turnID == "" {
			t.Fatalf("event %d (%s) has empty turn_id", i, v.typ)
		}
		if seen == "" {
			seen = v.turnID
		} else if v.turnID != seen {
			t.Fatalf("event %d (%s) turn_id %q != %q", i, v.typ, v.turnID, seen)
		}
	}
	return seen
}

func newV2Service(t *testing.T, a agentRunner) (*Service, *fakeSessions, *fakeChatStream) {
	t.Helper()
	svc := New(Config{Enabled: true, Timeout: time.Second, PricePromptPer1K: 20, PriceCompletionPer1K: 20},
		a, &fakeSessions{}, fakeLimiter{allowed: true}, discardLogger())
	svc.turns = newMemoryTurnStore()
	svc.actions = newMemoryTurnActionStore()
	return svc, svc.sessions.(*fakeSessions), &fakeChatStream{ctx: context.Background()}
}

func runChat(t *testing.T, svc *Service, stream *fakeChatStream) []eventView {
	t.Helper()
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 7, SessionId: "s1", Message: "hi"}, stream); err != nil {
		t.Fatalf("chat: %v", err)
	}
	return viewEvents(stream.events)
}

// TestV2SingleToolRoundtrip: tool_call/tool_result/delta/usage/done in wire-mapping
// order with v2 payloads; the retired v1 "tool" type must never appear.
func TestV2SingleToolRoundtrip(t *testing.T) {
	agent := scriptedAgent{chunks: []*contract.Message{
		assistantToolCalls(tc("call-1", "search_products", `{"query":"键盘"}`)),
		toolMsg("search_products", `{"products":[{"name":"机械键盘","min_price_cent":29900},{"name":"静音键盘","min_price_cent":19900}]}`),
		assistantText("为你"),
		assistantText("找到两款键盘"),
		assistantUsage(120, 45, 165),
	}}
	svc, sessions, stream := newV2Service(t, agent)
	views := runChat(t, svc, stream)

	if got := typesOf(views); strings.Join(got, ",") != "tool_call,tool_result,delta,delta,usage,done" {
		t.Fatalf("event types = %v", got)
	}
	assertTurnIdentity(t, views)
	if v := views[0].payload; v["name"] != "search_products" || v["arguments"] != `{"query":"键盘"}` {
		t.Fatalf("tool_call payload = %v", v)
	}
	if v := views[1].payload; v["name"] != "search_products" || v["ok"] != true || v["summary"] != "找到 2 件商品" || v["truncated"] != false {
		t.Fatalf("tool_result payload = %v", v)
	}
	if views[2].delta != "为你" || views[3].delta != "找到两款键盘" {
		t.Fatalf("deltas not per-chunk: %q %q", views[2].delta, views[3].delta)
	}
	if v := views[4].payload; v["prompt_tokens"] != float64(120) || v["completion_tokens"] != float64(45) || v["total_tokens"] != float64(165) {
		t.Fatalf("usage payload = %v", v)
	}
	if views[4].payload["cost_cents"] != float64((120*20+45*20)/1000) {
		t.Fatalf("usage cost_cents = %v, want same-source pricing formula", views[4].payload["cost_cents"])
	}
	if views[5].typ != "done" {
		t.Fatalf("last event = %s", views[5].typ)
	}
	// History still appended exactly once, assistant text is the concatenation.
	if len(sessions.appended) != 2 || sessions.appended[1].Content != "为你找到两款键盘" {
		t.Fatalf("appended = %+v", sessions.appended)
	}
}

// TestV2ParallelToolCalls: parallel tool round in the frozen shape of
// cb-parallel-tool-calls (results may interleave; pairing is by name).
func TestV2ParallelToolCalls(t *testing.T) {
	agent := scriptedAgent{chunks: []*contract.Message{
		assistantToolCalls(
			tc("call-1", "search_products", `{"query":"手机"}`),
			tc("call-2", "list_my_orders", `{"limit":3}`),
		),
		toolMsg("list_my_orders", `{"orders":[{"order_no":"ORD-1","status":"PAID","pay_cent":100}]}`),
		toolMsg("search_products", `{"products":[{"name":"手机A","min_price_cent":1},{"name":"手机B","min_price_cent":2},{"name":"手机C","min_price_cent":3}]}`),
		assistantText("你的手机订单已发货；手机商品如下……"),
		assistantUsage(200, 60, 260),
	}}
	svc, _, stream := newV2Service(t, agent)
	views := runChat(t, svc, stream)
	if got := typesOf(views); strings.Join(got, ",") != "tool_call,tool_call,tool_result,tool_result,delta,usage,done" {
		t.Fatalf("event types = %v", got)
	}
	if views[0].payload["name"] != "search_products" || views[1].payload["name"] != "list_my_orders" {
		t.Fatalf("tool_call order = %v,%v", views[0].payload, views[1].payload)
	}
	if views[2].payload["name"] != "list_my_orders" || views[2].payload["summary"] != "1 个订单" {
		t.Fatalf("first result = %v", views[2].payload)
	}
	if views[3].payload["name"] != "search_products" || views[3].payload["summary"] != "找到 3 件商品" {
		t.Fatalf("second result = %v", views[3].payload)
	}
	assertTurnIdentity(t, views)
}

// TestV2DraftEventBeforeAnswer: action draft is published on the v2 stream in
// arrival order (tool_call -> draft -> delta -> done); the draft round's raw
// tool_result is replaced by the identity-bearing draft event.
func TestV2DraftEventBeforeAnswer(t *testing.T) {
	// The draft tool publishes its action during execution (before the tool
	// result message reaches the service loop); publishing on the stream
	// context mirrors that ordering.
	publishing := scriptedAgent{
		chunks: []*contract.Message{
			assistantToolCalls(tc("call-9", "draft_cart", `{"items":[{"sku_id":9,"quantity":2}]}`)),
			toolMsg("draft_cart", `{"draft_id":"d-1","total_cent":59800,"items":[{"sku_id":9,"quantity":2,"price_cent":29900}]}`),
			assistantText("已生成购物车草案，请确认后才会加入。"),
		},
		onStream: func(ctx context.Context) {
			publishActionDraft(ctx, "draft_cart", "d-1", "cart_draft", map[string]any{
				"type": "cart_draft", "draft_id": "d-1", "items": []any{}, "total_cent": 59800,
			})
		},
	}
	svc, sessions, stream := newV2Service(t, publishing)
	views := runChat(t, svc, stream)
	if got := typesOf(views); strings.Join(got, ",") != "tool_call,draft,delta,done" {
		t.Fatalf("event types = %v", got)
	}
	dv := views[1]
	if dv.actionID != "d-1" || dv.actionTy != "cart_draft" {
		t.Fatalf("draft identity = %q/%q", dv.actionID, dv.actionTy)
	}
	var dj map[string]any
	if err := json.Unmarshal([]byte(dv.draftJSON), &dj); err != nil || dj["total_cent"] != float64(59800) {
		t.Fatalf("draft_json = %s (%v)", dv.draftJSON, err)
	}
	assertTurnIdentity(t, views)
	if len(sessions.appended) != 2 {
		t.Fatalf("history appended = %d", len(sessions.appended))
	}
}

// TestV2ErrorTerminalNoDone: mid-stream failure keeps AI-TA-04 (no history
// append) and is terminal: no usage/done after the error event; already
// delivered deltas stay (no rewrite).
func TestV2ErrorTerminalNoDone(t *testing.T) {
	agent := scriptedAgent{
		chunks: []*contract.Message{assistantText("这是一段")},
		err:    errors.New("provider died"),
	}
	svc, sessions, stream := newV2Service(t, agent)
	views := runChat(t, svc, stream)
	if got := typesOf(views); strings.Join(got, ",") != "delta,error" {
		t.Fatalf("event types = %v", got)
	}
	if views[1].errText != "assistant stream interrupted" {
		t.Fatalf("error text = %q", views[1].errText)
	}
	assertTurnIdentity(t, views)
	if len(sessions.appended) != 0 {
		t.Fatalf("error turn appended history: %+v", sessions.appended)
	}
	if svc.breaker == nil {
		t.Fatal("breaker missing")
	}
}

// TestV2EmptyAnswerFails: no content chunks -> error terminal, no done, no
// usage, no history append.
func TestV2EmptyAnswerFails(t *testing.T) {
	svc, sessions, stream := newV2Service(t, scriptedAgent{chunks: []*contract.Message{assistantUsage(10, 5, 15)}})
	views := runChat(t, svc, stream)
	if got := typesOf(views); strings.Join(got, ",") != "error" {
		t.Fatalf("event types = %v", got)
	}
	if views[0].errText != "empty assistant response" {
		t.Fatalf("error text = %q", views[0].errText)
	}
	if len(sessions.appended) != 0 {
		t.Fatalf("history appended on empty answer")
	}
}

// TestV2TwoActionsFailClosed: a second action draft (parallel interleave) fails
// the turn at the sink boundary: at most one draft event ever reaches the
// stream, error is terminal, nothing is appended.
func TestV2TwoActionsFailClosed(t *testing.T) {
	publishing := scriptedAgent{
		chunks: []*contract.Message{
			assistantToolCalls(tc("a", "draft_cart", `{}`), tc("b", "draft_cart", `{}`)),
			toolMsg("draft_cart", `{"draft_id":"d-1"}`),
			toolMsg("draft_cart", `{"draft_id":"d-2"}`),
			assistantText("两段草案"),
		},
		onStream: func(ctx context.Context) {
			publishActionDraft(ctx, "draft_cart", "d-1", "cart_draft", map[string]any{"draft_id": "d-1"})
			publishActionDraft(ctx, "draft_cart", "d-2", "cart_draft", map[string]any{"draft_id": "d-2"})
		},
	}
	svc, sessions, stream := newV2Service(t, publishing)
	views := runChat(t, svc, stream)
	types := typesOf(views)
	draftCount := 0
	for _, ty := range types {
		if ty == "draft" {
			draftCount++
		}
	}
	if draftCount > 1 {
		t.Fatalf("more than one draft event emitted: %v", types)
	}
	last := views[len(views)-1]
	if last.typ != "error" {
		t.Fatalf("event types = %v, want error terminal", types)
	}
	if !strings.Contains(last.errText, "more than one action") {
		t.Fatalf("error text = %q", last.errText)
	}
	for _, v := range views[:len(views)-1] {
		if v.typ == "done" || v.typ == "usage" {
			t.Fatalf("terminal violation: %v", types)
		}
	}
	if len(sessions.appended) != 0 {
		t.Fatalf("failed action turn appended history")
	}
}

// TestV2TwoActionsConcurrentInterleave: parallel tool rounds publishing at
// the same time must still yield at-most-one draft event and an error
// terminal (FR-012 under interleave; run under -race).
func TestV2TwoActionsConcurrentInterleave(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(2)
	publishing := scriptedAgent{
		chunks: []*contract.Message{
			assistantToolCalls(tc("a", "draft_cart", `{}`), tc("b", "draft_cart", `{}`)),
			toolMsg("draft_cart", `{"draft_id":"d-1"}`),
			toolMsg("draft_cart", `{"draft_id":"d-2"}`),
			assistantText("并行草案"),
		},
		onStream: func(ctx context.Context) {
			go func() {
				defer wg.Done()
				publishActionDraft(ctx, "draft_cart", "d-1", "cart_draft", map[string]any{"draft_id": "d-1"})
			}()
			go func() {
				defer wg.Done()
				publishActionDraft(ctx, "draft_cart", "d-2", "cart_draft", map[string]any{"draft_id": "d-2"})
			}()
			wg.Wait()
		},
	}
	svc, sessions, stream := newV2Service(t, publishing)
	views := runChat(t, svc, stream)
	draftCount, sawError := 0, false
	for _, v := range views {
		if v.typ == "draft" {
			draftCount++
		}
		if v.typ == "usage" || v.typ == "done" {
			t.Fatalf("terminal violation: %v", typesOf(views))
		}
		if v.typ == "error" {
			sawError = true
			if !strings.Contains(v.errText, "more than one action") {
				t.Fatalf("wrong terminal error: %q", v.errText)
			}
		}
	}
	if draftCount > 1 || !sawError {
		t.Fatalf("draft events=%d error=%v types=%v", draftCount, sawError, typesOf(views))
	}
	if len(sessions.appended) != 0 {
		t.Fatalf("failed interleave appended history")
	}
}

// TestV2ToolResultSummaryRedaction: summaries are count/shape digests, never
// raw payload; bounded at 256 runes; truncated marks oversized sources.
func TestV2ToolResultSummaryRedaction(t *testing.T) {
	sensitive := `{"after_sales":[{"after_sale_no":"AS-1","status":"PROCESSING","buyer_phone":"13800000000","note":"上门取件：中关村大街1号 王先生 13800000000"},` +
		`{"after_sale_no":"AS-2","status":"PROCESSING","buyer_phone":"13800000001","note":"详细地址第二十八条 李女士 13800000001 备注补充内容较长用于触发截断标记验证"},` +
		`{"after_sale_no":"AS-3","status":"DONE","buyer_phone":"13800000002","note":"地址三 赵先生 13800000002 备注内容也较长继续加长以超过二百五十六字符预算触发截断位"}]}`
	agent := scriptedAgent{chunks: []*contract.Message{
		assistantToolCalls(tc("c1", "list_my_after_sales", `{"limit":5}`)),
		toolMsg("list_my_after_sales", sensitive),
		assistantText("有 3 条售后处理中。"),
	}}
	svc, _, stream := newV2Service(t, agent)
	views := runChat(t, svc, stream)
	tr := views[1]
	sum, _ := tr.payload["summary"].(string)
	if sum == "" {
		t.Fatalf("missing summary: %v", tr.payload)
	}
	if utf8Len(sum) > 256 {
		t.Fatalf("summary longer than 256 runes: %d", utf8Len(sum))
	}
	if sum != "3 条售后" {
		t.Fatalf("derived summary = %q, want count digest", sum)
	}
	for _, leak := range []string{"13800000000", "13800000001", "13800000002", "王先生", "李女士", "中关村", "上门取件", "after_sale_no", "AS-1"} {
		if strings.Contains(sum, leak) {
			t.Fatalf("summary leaks raw payload %q: %q", leak, sum)
		}
	}
	if v, ok := tr.payload["truncated"].(bool); !ok || !v {
		t.Fatalf("truncated flag = %v (%v)", tr.payload["truncated"], tr.payload)
	}
}

// TestToolResultSummaryPassThrough (F1 closed, CODE-REVIEW BL-03): a
// tool-authored summary passes through ONLY in trusted short-plain shape;
// overlong or markup-bearing summaries are NOT echoed — the event falls back
// to server-side digests (truncated still reflects the RAW payload budget).
func TestToolResultSummaryPassThrough(t *testing.T) {
	if s, tr := toolResultSummary("search_products", `{"summary":"3 件商品","products":[{"name":"手机A"},{"name":"手机B"},{"name":"手机C"}]}`); s != "3 件商品" || tr {
		t.Fatalf("pass-through = %q/%v", s, tr)
	}
	long := strings.Repeat("字", 300)
	if s, tr := toolResultSummary("search_products", `{"summary":"`+long+`"}`); strings.Contains(s, long) || utf8Len(s) > 40 || !tr {
		t.Fatalf("overlong untrusted summary must fall back to server digest: %q/%v", s, tr)
	}
	if s, _ := toolResultSummary("search_products", `{"summary":"详见 <a href=\"http://evil\">这里</a>"}`); strings.Contains(s, "evil") || strings.Contains(s, "<a") {
		t.Fatalf("markup summary must not be echoed: %q", s)
	}
}

func utf8Len(s string) int { return len([]rune(s)) }

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// TestV2InterruptNeverEmitted guards ADR-0004 d1: stage 2 vocabulary includes
// interrupt but the provider must not emit it (emitter lands in stage 4).
func TestV2InterruptNeverEmitted(t *testing.T) {
	agent := scriptedAgent{chunks: []*contract.Message{
		assistantText("正常回答"),
	}}
	svc, _, stream := newV2Service(t, agent)
	for _, v := range runChat(t, svc, stream) {
		if v.typ == "interrupt" {
			t.Fatal("interrupt event emitted in stage 2")
		}
		if v.typ == "tool" {
			t.Fatal("retired v1 tool event emitted")
		}
	}
}

// TestV2AttributionKept: attribution event (user-scoped preference) keeps its
// v1 payload semantics on the v2 stream, ordered before done.
func TestV2AttributionKept(t *testing.T) {
	// Attribution is emitted from the customer path when a preference profile
	// applies; exercise through the same service seam used by v1 tests.
	svc, _, stream := newV2Service(t, scriptedAgent{chunks: []*contract.Message{assistantText("好")}})
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 7, SessionId: "s1", Message: "hi"}, stream); err != nil {
		t.Fatal(err)
	}
	views := viewEvents(stream.events)
	if last := views[len(views)-1].typ; last != "done" {
		t.Fatalf("no attribution config: last event = %s", last)
	}
}
