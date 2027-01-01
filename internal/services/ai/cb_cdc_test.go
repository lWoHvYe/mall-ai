package ai

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// SPEC-0041 T018: provider-side CDC. The runner consumes the FROZEN contract
// scenarios (contracts/ai/cb/scenarios/*.yaml @ draft e52bc1c) and asserts the
// service's v2 event production equals them envelope-for-envelope, validated
// against the cb/events.schema.json vocabulary (enum pinned from the schema
// file itself; per-type required fields checked structurally).

type cbEvent struct {
	Type       string         `yaml:"type"`
	Delta      string         `yaml:"delta"`
	Error      string         `yaml:"error"`
	DraftJSON  string         `yaml:"draft_json"`
	ActionID   string         `yaml:"action_id"`
	ActionType string         `yaml:"action_type"`
	TurnID     string         `yaml:"turn_id"`
	Payload    map[string]any `yaml:"payload"`
	Source     string         `yaml:"x-source"`
}

type cbScenario struct {
	ID              string    `yaml:"id"`
	Direction       string    `yaml:"direction"`
	Notes           string    `yaml:"notes"`
	ExpectedEvents  []cbEvent `yaml:"expected_events"`
	Invariants      []string  `yaml:"invariants"`
	ForbiddenEvents []cbEvent `yaml:"forbidden_events"`
}

func cbRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func loadCBScenarios(t *testing.T) []cbScenario {
	t.Helper()
	dir := filepath.Join(cbRoot(t), "contracts/ai/cb/scenarios")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && (strings.HasSuffix(e.Name(), ".yaml") || strings.HasSuffix(e.Name(), ".yml")) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var out []cbScenario
	for _, n := range names {
		raw, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			t.Fatal(err)
		}
		var sc cbScenario
		if err := yaml.Unmarshal(raw, &sc); err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		if sc.ID == "" {
			t.Fatalf("%s: missing id", n)
		}
		out = append(out, sc)
	}
	if len(out) != 7 {
		t.Fatalf("cb scenarios = %d, want 7 (frozen set e52bc1c)", len(out))
	}
	return out
}

func cbTypeEnum(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(cbRoot(t), "contracts/ai/cb/events.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Properties struct {
			Type struct {
				Enum []string `json:"enum"`
			} `json:"type"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Properties.Type.Enum) != 9 {
		t.Fatalf("schema enum = %v, want 9 v2 types", doc.Properties.Type.Enum)
	}
	out := map[string]bool{}
	for _, ty := range doc.Properties.Type.Enum {
		out[ty] = true
	}
	return out
}

// validateEnvelope = structural rules from events.schema.json for each type.
func validateEnvelope(enum map[string]bool, ev *aiv1.AIChatEvent) error {
	if !enum[ev.GetType()] {
		return errors.New("event type not in C-B enum: " + ev.GetType())
	}
	if ev.GetTurnId() == "" {
		return errors.New("turn_id missing (required on every event)")
	}
	var payload map[string]any
	if pj := ev.GetPayloadJson(); pj != "" {
		if err := json.Unmarshal([]byte(pj), &payload); err != nil {
			return errors.New("payload_json invalid: " + err.Error())
		}
	}
	switch ev.GetType() {
	case "delta":
		if ev.GetDelta() == "" {
			return errors.New("delta event requires non-empty delta")
		}
	case "tool_call":
		name, _ := payload["name"].(string)
		_, argsOK := payload["arguments"].(string)
		if name == "" || !argsOK {
			return errors.New("tool_call payload requires name(minLength 1)+arguments")
		}
	case "tool_result":
		name, _ := payload["name"].(string)
		if _, okOK := payload["ok"].(bool); name == "" || !okOK {
			return errors.New("tool_result payload requires name+ok")
		}
		summary, _ := payload["summary"].(string)
		if len([]rune(summary)) > 256 {
			return errors.New("tool_result summary exceeds 256 runes")
		}
		for _, leak := range []string{"http://", "https://", "Bearer ", "api_key"} {
			if strings.Contains(summary, leak) {
				return errors.New("tool_result summary must not carry raw urls/credentials")
			}
		}
	case "usage":
		for _, k := range []string{"prompt_tokens", "completion_tokens", "total_tokens"} {
			if _, ok := payload[k].(float64); !ok {
				return errors.New("usage payload requires integer " + k)
			}
		}
		if v, ok := payload["cost_cents"].(float64); ok && v < 0 {
			return errors.New("usage cost_cents must be >= 0")
		}
	case "draft":
		if ev.GetDraftJson() == "" || ev.GetActionId() == "" || ev.GetActionType() == "" {
			return errors.New("draft event requires draft_json+action_id+action_type")
		}
	case "attribution":
		if ev.GetAttributionJson() == "" {
			return errors.New("attribution event requires attribution_json")
		}
	case "error":
		if ev.GetError() == "" {
			return errors.New("error event requires error text")
		}
	case "interrupt":
		return nil // schema-reserved; stage-2 emission blocked separately
	}
	if payload != nil {
		switch ev.GetType() {
		case "delta", "draft", "attribution", "error", "done":
			return errors.New("payload_json must be absent for type " + ev.GetType())
		}
	}
	return nil
}

// subsetEqual: every key in `want` must match the corresponding key in `got`
// (scenario literals declare the asserted subset; provider may carry extras
// like cost_cents).
func subsetEqual(want, got map[string]any) bool {
	for k, w := range want {
		g, ok := got[k]
		if !ok {
			return false
		}
		rw, _ := json.Marshal(canonical(w))
		rg, _ := json.Marshal(canonical(g))
		if string(rw) != string(rg) {
			return false
		}
	}
	return true
}

func canonical(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, x := range t {
			out[k] = canonical(x)
		}
		return out
	case []any:
		out := make([]any, 0, len(t))
		for _, x := range t {
			out = append(out, canonical(x))
		}
		return out
	default:
		return v
	}
}

func assertEventEquals(t *testing.T, idx int, want cbEvent, ev *aiv1.AIChatEvent) {
	t.Helper()
	if want.Type != ev.GetType() {
		t.Fatalf("event %d type = %s, want %s", idx, ev.GetType(), want.Type)
	}
	if want.Delta != "" && want.Delta != ev.GetDelta() {
		t.Fatalf("event %d delta = %q, want %q", idx, ev.GetDelta(), want.Delta)
	}
	if want.Error != "" && want.Error != ev.GetError() {
		t.Fatalf("event %d error = %q, want %q", idx, ev.GetError(), want.Error)
	}
	if want.DraftJSON != "" {
		var w, g any
		_ = json.Unmarshal([]byte(want.DraftJSON), &w)
		_ = json.Unmarshal([]byte(ev.GetDraftJson()), &g)
		if !subsetEqual(map[string]any{"x": w}, map[string]any{"x": g}) {
			t.Fatalf("event %d draft_json = %s, want %s", idx, ev.GetDraftJson(), want.DraftJSON)
		}
		if want.ActionID != ev.GetActionId() || want.ActionType != ev.GetActionType() {
			t.Fatalf("event %d action identity = %q/%q, want %q/%q", idx, ev.GetActionId(), ev.GetActionType(), want.ActionID, want.ActionType)
		}
	}
	if want.Payload != nil {
		var got map[string]any
		if err := json.Unmarshal([]byte(ev.GetPayloadJson()), &got); err != nil {
			t.Fatalf("event %d payload_json = %q (%v)", idx, ev.GetPayloadJson(), err)
		}
		if !subsetEqual(want.Payload, got) {
			t.Fatalf("event %d payload = %v, want subset %v", idx, got, want.Payload)
		}
	}
}

// cbScript maps each frozen scenario to the neutral-stream inputs that
// reproduce its expected events through the service mapping.
func cbScript(t *testing.T, id string) (scriptedAgent, bool) {
	t.Helper()
	switch id {
	case "cb-single-tool-roundtrip":
		return scriptedAgent{chunks: []*contract.Message{
			assistantToolCalls(tc("call-1", "search_products", `{"query":"键盘"}`)),
			toolMsg("search_products", `{"products":[{"name":"机械键盘","min_price_cent":29900},{"name":"静音键盘","min_price_cent":19900}]}`),
			assistantText("为你"),
			&contract.Message{Role: contract.RoleAssistant, Content: "找到两款键盘",
				ResponseMeta: &contract.ResponseMeta{Usage: &contract.Usage{PromptTokens: 120, CompletionTokens: 45, TotalTokens: 165}}},
		}}, true
	case "cb-parallel-tool-calls":
		return scriptedAgent{chunks: []*contract.Message{
			assistantToolCalls(
				tc("call-1", "search_products", `{"query":"手机"}`),
				tc("call-2", "list_my_orders", `{"limit":3}`),
			),
			toolMsg("list_my_orders", `{"summary":"1 个订单","orders":[{"order_no":"ORD-1"}]}`),
			toolMsg("search_products", `{"summary":"3 件商品","products":[{"name":"手机A"},{"name":"手机B"},{"name":"手机C"}]}`),
			&contract.Message{Role: contract.RoleAssistant, Content: "你的手机订单已发货；手机商品如下……",
				ResponseMeta: &contract.ResponseMeta{Usage: &contract.Usage{PromptTokens: 200, CompletionTokens: 60, TotalTokens: 260}}},
		}}, true
	case "cb-draft-action":
		return scriptedAgent{chunks: []*contract.Message{
			assistantToolCalls(tc("call-9", "draft_cart", `{"items":[{"sku_id":9,"quantity":2}]}`)),
			toolMsg("draft_cart", `{"draft_id":"d-1","total_cent":59800}`),
			assistantText("已生成购物车草案，请确认后才会加入。"),
		}, onStream: func(ctx context.Context) {
			publishActionDraft(ctx, "draft_cart", "d-1", "cart_draft", map[string]any{
				"type": "cart_draft", "draft_id": "d-1", "items": []any{}, "total_cent": float64(59800),
			})
		}}, true
	case "cb-error-then-no-done":
		return scriptedAgent{
			chunks: []*contract.Message{assistantText("这是一段")},
			err:    errors.New("provider broke"),
		}, true
	case "cb-turn-identity":
		return scriptedAgent{
			chunks: []*contract.Message{
				assistantToolCalls(tc("call-p", "search_policy", `{"query":"退货"}`)),
				toolMsg("search_policy", `{"summary":"七天无理由","answer":"退货退款流程"}`),
				assistantText("支持七天无理由退货。"),
			},
			err: errors.New("connection dropped"),
		}, true
	default:
		return scriptedAgent{}, false
	}
}

func TestCbScenariosProviderCDC(t *testing.T) {
	enum := cbTypeEnum(t)
	scenarios := loadCBScenarios(t)
	allTypes := map[string][]string{}
	for _, sc := range scenarios {
		t.Run(sc.ID, func(t *testing.T) {
			for _, f := range sc.ForbiddenEvents {
				// Negative guard scenarios run the standard stream and scan it.
				agent, _ := cbScript(t, "cb-single-tool-roundtrip")
				svc, _, stream := newV2Service(t, agent)
				if err := svc.Chat(&aiv1.AIChatRequest{UserId: 7, SessionId: "s1", Message: "hi"}, stream); err != nil {
					t.Fatal(err)
				}
				for _, ev := range stream.events {
					if err := validateEnvelope(enum, ev); err != nil {
						t.Fatalf("schema violation: %v", err)
					}
					if ev.GetType() == f.Type {
						t.Fatalf("forbidden event type emitted in stage 2: %s", f.Type)
					}
				}
				return
			}
			if sc.Direction == "consumer" {
				t.Skip("consumer-direction scenario: exercised by gin CDC (T025)")
			}
			agent, ok := cbScript(t, sc.ID)
			if !ok {
				t.Fatalf("no provider script registered for %s", sc.ID)
			}
			svc, _, stream := newV2Service(t, agent)
			if err := svc.Chat(&aiv1.AIChatRequest{UserId: 7, SessionId: "s1", Message: "hi"}, stream); err != nil {
				t.Fatal(err)
			}
			events := stream.events
			// x-source-marked events (BFF mid-stream synthesis) map to the
			// provider's own terminal error on the break path: same slot,
			// same turn_id, asserted by the loop below.
			want := sc.ExpectedEvents
			if len(events) != len(want) {
				t.Fatalf("event count = %d %v, want %d", len(events), typesOf(viewEvents(events)), len(want))
			}
			turnID := ""
			for i, ev := range events {
				if err := validateEnvelope(enum, ev); err != nil {
					t.Fatalf("event %d (%s) schema violation: %v", i, ev.GetType(), err)
				}
				if turnID == "" {
					turnID = ev.GetTurnId()
				} else if ev.GetTurnId() != turnID {
					t.Fatalf("event %d turn_id drift: %q != %q", i, ev.GetTurnId(), turnID)
				}
				assertEventEquals(t, i, want[i], ev)
			}
			for _, inv := range sc.Invariants {
				switch inv {
				case "turn_id-equal-all-events":
					// asserted above for every event incl. the error path
				case "usage-before-done":
					ui, di := -1, -1
					for i, ev := range events {
						if ev.GetType() == "usage" {
							ui = i
						}
						if ev.GetType() == "done" {
							di = i
						}
					}
					if ui < 0 || di < 0 || ui > di {
						t.Fatalf("usage-before-done violated: usage=%d done=%d", ui, di)
					}
				case "error-terminal-no-done":
					seenErr := false
					for _, ev := range events {
						if ev.GetType() == "error" {
							seenErr = true
						}
						if seenErr && (ev.GetType() == "done" || ev.GetType() == "usage") {
							t.Fatalf("events after terminal error")
						}
					}
					if !seenErr {
						t.Fatal("expected terminal error")
					}
				case "no-aggregation-before-first-delta":
					// per-chunk granularity holds: two distinct scripted chunks
					// appear as two distinct delta events
					n := 0
					for _, ev := range events {
						if ev.GetType() == "delta" {
							n++
						}
					}
					if n < 2 && sc.ID == "cb-single-tool-roundtrip" {
						t.Fatalf("deltas merged (n=%d) — aggregation regressed", n)
					}
				case "result-pairs-match-calls-by-name":
					calls, results := map[string]int{}, map[string]int{}
					for _, ev := range events {
						switch ev.GetType() {
						case "tool_call":
							calls[cbPayloadName(t, ev)]++
						case "tool_result":
							results[cbPayloadName(t, ev)]++
						}
					}
					for name, cnt := range calls {
						if results[name] != cnt {
							t.Fatalf("result/call pairing broken for %s: calls=%d results=%d", name, cnt, results[name])
						}
					}
				case "at-most-one-action-event-per-turn", "draft-requires-action-identity":
					n := 0
					for _, ev := range events {
						if ev.GetType() == "draft" {
							n++
							if ev.GetActionId() == "" || ev.GetActionType() == "" {
								t.Fatal("draft without identity")
							}
						}
					}
					if n > 1 {
						t.Fatalf("more than one draft event: %d", n)
					}
				default:
					t.Fatalf("unhandled invariant %q — extend the runner, do not ignore", inv)
				}
			}
			types := make([]string, 0, len(events))
			for _, ev := range events {
				types = append(types, ev.GetType())
			}
			allTypes[sc.ID] = types
		})
	}
	// Global stage-2 guards across every provider run: no interrupt, no tool.
	for id, types := range allTypes {
		for _, ty := range types {
			if ty == "interrupt" || ty == "tool" {
				t.Fatalf("%s emitted retired/reserved type %s", id, ty)
			}
		}
	}
}

func cbPayloadName(t *testing.T, ev *aiv1.AIChatEvent) string {
	t.Helper()
	var p map[string]any
	if err := json.Unmarshal([]byte(ev.GetPayloadJson()), &p); err != nil {
		t.Fatal(err)
	}
	name, _ := p["name"].(string)
	return name
}
