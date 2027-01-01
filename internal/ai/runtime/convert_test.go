package runtime

import (
	"testing"

	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

func TestNeutralSchemaConversionRoundTrip(t *testing.T) {
	idx := 2
	in := []*contract.Message{{
		Role: contract.RoleAssistant, Content: "c", ToolName: "t",
		ToolCalls:    []contract.ToolCall{{ID: "id1", Type: "function", Index: &idx, Function: contract.FunctionCall{Name: "search", Arguments: `{"q":"x"}`}}},
		ResponseMeta: &contract.ResponseMeta{Usage: &contract.Usage{PromptTokens: 1, CompletionTokens: 2, TotalTokens: 3}},
	}}
	out := toSchemaMessages(in)
	if len(out) != 1 || out[0].Role != schema.Assistant || out[0].Content != "c" || out[0].ToolName != "t" {
		t.Fatalf("schema message = %+v", out)
	}
	if len(out[0].ToolCalls) != 1 || out[0].ToolCalls[0].Function.Name != "search" || out[0].ToolCalls[0].Index == nil || *out[0].ToolCalls[0].Index != 2 {
		t.Fatalf("tool calls = %+v", out[0].ToolCalls)
	}
	if out[0].ResponseMeta == nil || out[0].ResponseMeta.Usage == nil || out[0].ResponseMeta.Usage.TotalTokens != 3 {
		t.Fatalf("usage = %+v", out[0].ResponseMeta)
	}
	back := fromSchemaMessage(out[0])
	if back.Role != contract.RoleAssistant || back.Content != "c" || back.ToolName != "t" || len(back.ToolCalls) != 1 || back.ToolCalls[0].Function.Arguments != `{"q":"x"}` {
		t.Fatalf("neutral message = %+v", back)
	}
	if back.ResponseMeta == nil || back.ResponseMeta.Usage == nil || back.ResponseMeta.Usage.CompletionTokens != 2 {
		t.Fatalf("neutral usage = %+v", back.ResponseMeta)
	}
}

func TestToolCallIDConversionRoundTrip(t *testing.T) {
	in := []*contract.Message{contract.ToolMessage("legacy-result", "call-42", contract.WithToolName("list_my_orders"))}
	schemaMsgs := toSchemaMessages(in)
	if len(schemaMsgs) != 1 || schemaMsgs[0].ToolCallID != "call-42" || schemaMsgs[0].ToolName != "list_my_orders" {
		t.Fatalf("schema tool message = %+v", schemaMsgs)
	}
	back := fromSchemaMessage(schemaMsgs[0])
	if back == nil || back.ToolCallID != "call-42" || back.ToolName != "list_my_orders" || back.Content != "legacy-result" {
		t.Fatalf("neutral tool message = %+v", back)
	}
}
