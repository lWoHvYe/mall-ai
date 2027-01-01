package runtime

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// SPEC-0041 T015: production default mock path (AI_PROVIDER=mock) is driven by
// the embedded scenario files. These tests pin the three decision shapes from
// the AC-AIP-02 replacement text and their determinism; the harness-injection
// path (newAgentWithModel + scenario package) is exercised separately in
// conformance_test.go and stays distinct (guard: T016).

func mockAgentTools(t *testing.T, defs ...string) []contract.Tool {
	t.Helper()
	out := make([]contract.Tool, 0, len(defs))
	for _, name := range defs {
		n := name
		tool, err := InferTool(n, n, func(_ context.Context, in map[string]any) (map[string]any, error) {
			switch n {
			case "search_products":
				return map[string]any{"products": []any{map[string]any{"name": "键盘A", "min_price_cent": 100}, map[string]any{"name": "键盘B", "min_price_cent": 200}}}, nil
			case "list_my_orders":
				return map[string]any{"orders": []any{map[string]any{"order_no": "ORD-1", "status": "PAID", "pay_cent": 1}}}, nil
			case "low_stock":
				return map[string]any{"stocks": []any{map[string]any{"sku_id": 9, "available": 6}}, "total": 1}, nil
			case "sales_summary", "refund_summary":
				return map[string]any{"total_orders": 4, "paid_orders": 3, "completed_orders": 2, "cancelled_orders": 1, "paid_cent": 12345}, nil
			case "search_knowledge":
				return map[string]any{"results": []any{map[string]any{"title": "云舟 M3", "content": "适合学生", "kind": "guide"}}}, nil
			case "search_policy":
				return map[string]any{"answer": "退货退款流程"}, nil
			case "draft_cart":
				return map[string]any{"draft_id": "d-1", "total_cent": 29900, "items": []any{}}, nil
			default:
				return map[string]any{"answer": "ok"}, nil
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, tool)
	}
	return out
}

func mockCustomerAgent(t *testing.T) contract.Agent {
	t.Helper()
	agent, err := NewAgent(context.Background(), AgentConfig{
		Name: "mock-uat", Description: "mock", Instruction: "x", MaxIterations: 4,
		Tools:    mockAgentTools(t, "search_products", "list_my_orders", "search_policy", "search_knowledge", "draft_cart"),
		Provider: contract.ProviderConfig{Provider: "mock"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return agent
}

func collect(t *testing.T, agent contract.Agent, query string) (content string, toolCalls []string, toolResults []string, usage *contract.Usage, err error) {
	t.Helper()
	stream, streamErr := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage(query)})
	if streamErr != nil {
		return "", nil, nil, nil, streamErr
	}
	defer stream.Close()
	var b strings.Builder
	for {
		msg, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			return "", nil, nil, nil, recvErr
		}
		if msg == nil {
			continue
		}
		switch {
		case msg.Role == contract.RoleTool:
			toolResults = append(toolResults, msg.ToolName)
		case len(msg.ToolCalls) > 0:
			for _, call := range msg.ToolCalls {
				toolCalls = append(toolCalls, call.Function.Name+"|"+call.Function.Arguments)
			}
		default:
			b.WriteString(msg.Content)
			if msg.ResponseMeta != nil && msg.ResponseMeta.Usage != nil {
				u := *msg.ResponseMeta.Usage
				usage = &u
			}
		}
	}
	return b.String(), toolCalls, toolResults, usage, nil
}

// TestMockShapeDirectAnswer: shape (1) — greeting queries answer without a
// tool round (new vs v1 fixed single-line script).
func TestMockShapeDirectAnswer(t *testing.T) {
	content, calls, results, usage, err := collect(t, mockCustomerAgent(t), "你好，在吗")
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 || len(results) != 0 {
		t.Fatalf("direct answer shape performed tools: calls=%v results=%v", calls, results)
	}
	if !strings.Contains(content, "商城助手") {
		t.Fatalf("content = %q", content)
	}
	if usage == nil || usage.TotalTokens != 58 {
		t.Fatalf("usage = %+v, want scripted totals", usage)
	}
}

// TestMockShapeSingleToolRoundtrip maps 1:1 onto the v1 golden route (query ->
// list_my_orders -> tool result -> answer) with the scripted usage attached.
func TestMockShapeSingleToolRoundtrip(t *testing.T) {
	content, calls, results, usage, err := collect(t, mockCustomerAgent(t), "我的订单到哪了")
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "list_my_orders|") {
		t.Fatalf("calls = %v", calls)
	}
	if len(results) != 1 || results[0] != "list_my_orders" {
		t.Fatalf("results = %v", results)
	}
	if !strings.Contains(content, "ORD-1") {
		t.Fatalf("answer must derive from the tool result: %q", content)
	}
	if usage == nil || usage.TotalTokens != 150 {
		t.Fatalf("usage = %+v", usage)
	}
}

// TestMockShapeParallelToolCalls: shape (3) — parallel >=2 tool_calls with
// {{query}} expansion, Index ordering, and one answer covering both results.
func TestMockShapeParallelToolCalls(t *testing.T) {
	content, calls, results, usage, err := collect(t, mockCustomerAgent(t), "帮我看看订单里的商品")
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 {
		t.Fatalf("parallel shape expected 2 calls, got %v", calls)
	}
	if !strings.HasPrefix(calls[0], "search_products|") || !strings.Contains(calls[0], "帮我看看订单里的商品") {
		t.Fatalf("first call must be search_products with {{query}} expanded: %q", calls[0])
	}
	if !strings.HasPrefix(calls[1], "list_my_orders|") {
		t.Fatalf("second call = %q", calls[1])
	}
	if len(results) != 2 {
		t.Fatalf("results = %v", results)
	}
	if !strings.Contains(content, "ORD-1") || !strings.Contains(content, "键盘A") {
		t.Fatalf("parallel answer must cover both results: %q", content)
	}
	if usage == nil || usage.TotalTokens != 296 {
		t.Fatalf("usage = %+v", usage)
	}
}

// TestMockDeterminism: same input -> identical decision/answer sequences
// across runs (Q5 replacement text clause).
func TestMockDeterminism(t *testing.T) {
	agent := mockCustomerAgent(t)
	q := "退货政策是什么"
	c1, calls1, res1, u1, err := collect(t, agent, q)
	if err != nil {
		t.Fatal(err)
	}
	c2, calls2, res2, u2, err := collect(t, agent, q)
	if err != nil {
		t.Fatal(err)
	}
	if c1 != c2 || strings.Join(calls1, ";") != strings.Join(calls2, ";") || strings.Join(res1, ";") != strings.Join(res2, ";") {
		t.Fatalf("non-deterministic mock output:\n%q %v %v\n%q %v %v", c1, calls1, res1, c2, calls2, res2)
	}
	if u1 == nil || u2 == nil || *u1 != *u2 {
		t.Fatalf("usage differs: %+v vs %+v", u1, u2)
	}
}

// TestMockCartDraftShape pins the draft_cart decision route (HITL payload
// still flows through the existing action schema, SPEC-0038 semantics).
func TestMockCartDraftShape(t *testing.T) {
	_, calls, _, _, err := collect(t, mockCustomerAgent(t), "把这个加入购物车草案")
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "draft_cart|") {
		t.Fatalf("cart draft route = %v", calls)
	}
	if !strings.Contains(calls[0], `"sku_id":10171`) {
		t.Fatalf("cart draft args drifted from v1 golden: %q", calls[0])
	}
}
