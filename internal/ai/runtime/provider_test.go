package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// TestDeepSeekAdapterContract verifies the real adapter against an
// OpenAI-compatible server: auth, path, model and message parsing.
func TestDeepSeekAdapterContract(t *testing.T) {
	var sawAuth, sawPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		sawPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":      "chatcmpl-test",
			"object":  "chat.completion",
			"created": 1,
			"model":   "deepseek-chat",
			"choices": []any{map[string]any{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": "你好，我是助手"},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 3, "completion_tokens": 5, "total_tokens": 8},
		})
	}))
	defer srv.Close()

	cm, err := newChatModel(context.Background(), ProviderConfig{
		Provider: "deepseek", APIKey: "test-key", BaseURL: srv.URL + "/",
		Model: "deepseek-chat", MaxTokens: 64, TimeoutSec: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	msg, err := cm.Generate(context.Background(), []*schema.Message{
		{Role: schema.System, Content: "be brief"},
		{Role: schema.User, Content: "hi"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sawPath, "chat/completions") {
		t.Fatalf("path = %q", sawPath)
	}
	if sawAuth != "Bearer test-key" {
		t.Fatalf("auth = %q", sawAuth)
	}
	if msg.Content != "你好，我是助手" {
		t.Fatalf("content = %q", msg.Content)
	}
	if msg.ResponseMeta == nil || msg.ResponseMeta.Usage == nil || msg.ResponseMeta.Usage.CompletionTokens != 5 {
		t.Fatalf("usage = %+v", msg.ResponseMeta)
	}
}

func TestDeepSeekAdapterMissingKey(t *testing.T) {
	if _, err := newChatModel(context.Background(), ProviderConfig{Provider: "deepseek", Model: "deepseek-chat"}); err == nil {
		t.Fatal("expected missing key error")
	}
}

// TestDeepSeekAdapterToolOptionContract verifies the v0.1.13 eino-ext adapter
// still receives tools through Eino v0.9's call-time model.WithTools option and
// returns tool_calls through the neutral runtime boundary's underlying schema.
func TestDeepSeekAdapterToolOptionContract(t *testing.T) {
	var sawToolName string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Tools []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.Tools) > 0 {
			sawToolName = req.Tools[0].Function.Name
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "chatcmpl-tool", "object": "chat.completion", "created": 1, "model": "deepseek-chat",
			"choices": []any{map[string]any{
				"index": 0,
				"message": map[string]any{
					"role": "assistant", "content": "",
					"tool_calls": []any{map[string]any{
						"id": "call-1", "type": "function",
						"function": map[string]any{"name": "search_products", "arguments": `{"query":"keyboard"}`},
					}},
				},
				"finish_reason": "tool_calls",
			}},
			"usage": map[string]any{"prompt_tokens": 2, "completion_tokens": 4, "total_tokens": 6},
		})
	}))
	defer srv.Close()
	cm, err := newChatModel(context.Background(), ProviderConfig{
		Provider: "deepseek", APIKey: "test-key", BaseURL: srv.URL + "/", Model: "deepseek-chat", TimeoutSec: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	tools := []*schema.ToolInfo{{
		Name: "search_products", Desc: "search products",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"query": {Type: schema.String, Desc: "query", Required: true},
		}),
	}}
	msg, err := cm.Generate(context.Background(), []*schema.Message{{Role: schema.User, Content: "find keyboard"}}, model.WithTools(tools))
	if err != nil {
		t.Fatal(err)
	}
	if sawToolName != "search_products" {
		t.Fatalf("request tools name = %q", sawToolName)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "search_products" || msg.ToolCalls[0].ID != "call-1" {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
}

// TestMockModelReadsCallTimeTools locks the v0.9 ADK tool-handoff regression:
// the tool list arrives through model.WithTools rather than WithTools().
func TestMockModelReadsCallTimeTools(t *testing.T) {
	m := &mockModel{}
	msg, err := m.Generate(context.Background(), []*schema.Message{{Role: schema.User, Content: "我的订单"}}, model.WithTools([]*schema.ToolInfo{{Name: "list_my_orders"}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Function.Name != "list_my_orders" {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
}

// TestDeepSeekAdapterStreamContract verifies the eino-ext adapter's streaming
// path under eino v0.9.24 (SSE chunks to schema messages).
func TestDeepSeekAdapterStreamContract(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"id":"chatcmpl-s","object":"chat.completion.chunk","created":1,"model":"deepseek-chat","choices":[{"index":0,"delta":{"role":"assistant","content":"hi"},"finish_reason":null}]}`)
		fmt.Fprintln(w)
		fmt.Fprintln(w, `data: {"id":"chatcmpl-s","object":"chat.completion.chunk","created":1,"model":"deepseek-chat","choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
		fmt.Fprintln(w)
		fmt.Fprintln(w, "data: [DONE]")
		fmt.Fprintln(w)
	}))
	defer srv.Close()
	cm, err := newChatModel(context.Background(), ProviderConfig{
		Provider: "deepseek", APIKey: "test-key", BaseURL: srv.URL + "/", Model: "deepseek-chat", TimeoutSec: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := cm.Stream(context.Background(), []*schema.Message{{Role: schema.User, Content: "hi"}})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var content string
	for {
		chunk, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			t.Fatal(recvErr)
		}
		if chunk != nil {
			content += chunk.Content
		}
	}
	if content != "hi" {
		t.Fatalf("stream content = %q, want hi", content)
	}
}

// TestDeepSeekAdapterStreamError verifies provider errors propagate through
// the eino-ext adapter rather than being swallowed.
func TestDeepSeekAdapterStreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"provider down"}}`, http.StatusInternalServerError)
	}))
	defer srv.Close()
	cm, err := newChatModel(context.Background(), ProviderConfig{
		Provider: "deepseek", APIKey: "test-key", BaseURL: srv.URL + "/", Model: "deepseek-chat", TimeoutSec: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cm.Stream(context.Background(), []*schema.Message{{Role: schema.User, Content: "hi"}}); err == nil {
		t.Fatal("expected stream error from provider 500")
	}
}
