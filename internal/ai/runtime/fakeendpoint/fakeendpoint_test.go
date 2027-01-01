package fakeendpoint

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// postStream POSTs a chat.completions request and returns the raw response
// body (SSE text or JSON) plus status code.
func postStream(t *testing.T, url string, stream bool, body string) (int, string, error) {
	t.Helper()
	payload := `{"model":"deepseek-chat","stream":` + boolStr(stream) + `,"messages":[{"role":"user","content":"` + body + `"}]}`
	req, err := http.NewRequest(http.MethodPost, url+"/chat/completions", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	_, readErr := io.Copy(&buf, resp.Body) // capture partial data before a mid-stream error
	return resp.StatusCode, buf.String(), readErr
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func dataLines(sse string) []string {
	var out []string
	for _, line := range strings.Split(sse, "\n") {
		if strings.HasPrefix(line, "data: ") {
			out = append(out, strings.TrimPrefix(line, "data: "))
		}
	}
	return out
}

// TestStreamShapesAndDeterminism covers delta fragments, parallel (>=2)
// interleaved tool_call fragments, finish_reason and the [DONE] sentinel, and
// proves two runs of the same script yield byte-identical SSE.
func TestStreamShapesAndDeterminism(t *testing.T) {
	script := []Response{{
		Streaming: true,
		Chunks: []Chunk{
			{Role: "assistant", Content: "你"},
			{Content: "好"},
			{ToolCall: &ToolCallDelta{Index: 0, ID: "call-a", Type: "function", Name: "search_products", ArgsDelta: `{"query":`}},
			{ToolCall: &ToolCallDelta{Index: 1, ID: "call-b", Type: "function", Name: "list_my_orders", ArgsDelta: `{"limit":`}},
			{ToolCall: &ToolCallDelta{Index: 0, ArgsDelta: `"keyboard"}`}},
			{ToolCall: &ToolCallDelta{Index: 1, ArgsDelta: `3}`}},
			{Finish: "tool_calls"},
		},
	}}
	run := func() (int, string) {
		srv := New("", script...)
		defer srv.Close()
		code, body, err := postStream(t, srv.URL(), true, "hi")
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if code != http.StatusOK {
			t.Fatalf("status = %d", code)
		}
		return code, body
	}
	_, first := run()
	_, second := run()
	if first != second {
		t.Fatalf("non-deterministic bytes:\n%s\n---\n%s", first, second)
	}
	lines := dataLines(first)
	if len(lines) != 8 { // 7 chunks + [DONE]
		t.Fatalf("data lines = %d, want 8: %v", len(lines), lines)
	}
	if lines[7] != "[DONE]" {
		t.Fatalf("last line = %q, want [DONE]", lines[7])
	}
	var sawDelta, sawParallel, sawFinish bool
	contentByChunk := map[int]string{}
	for _, line := range lines[:7] {
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
				FinishReason *string `json:"finish_reason"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			t.Fatalf("chunk json: %v", err)
		}
		if len(chunk.Choices) != 1 {
			t.Fatalf("choices len = %d", len(chunk.Choices))
		}
		d := chunk.Choices[0].Delta
		if d.Content != "" {
			sawDelta = true
		}
		for _, tc := range d.ToolCalls {
			contentByChunk[tc.Index] += tc.Function.Arguments
			if tc.ID != "" && tc.Function.Name != "" {
				sawParallel = sawParallel || tc.Index == 1
			}
		}
		if chunk.Choices[0].FinishReason != nil && *chunk.Choices[0].FinishReason == "tool_calls" {
			sawFinish = true
		}
	}
	if !sawDelta || !sawParallel || !sawFinish {
		t.Fatalf("shape coverage delta=%v parallel=%v finish=%v", sawDelta, sawParallel, sawFinish)
	}
	if contentByChunk[0] != `{"query":"keyboard"}` || contentByChunk[1] != `{"limit":3}` {
		t.Fatalf("reassembled args = %v", contentByChunk)
	}
}

// TestUsageChunk verifies the finish chunk can carry a usage object
// (DeepSeek stream_options.include_usage shape).
func TestUsageChunk(t *testing.T) {
	srv := New("", Response{
		Streaming: true,
		Chunks: []Chunk{
			{Role: "assistant", Content: "ok"},
			{Finish: "stop", Usage: &Usage{PromptTokens: 11, CompletionTokens: 7, TotalTokens: 18}},
		},
	})
	defer srv.Close()
	_, body, err := postStream(t, srv.URL(), true, "hi")
	if err != nil {
		t.Fatal(err)
	}
	lines := dataLines(body)
	if len(lines) != 3 {
		t.Fatalf("lines = %d", len(lines))
	}
	var chunk struct {
		Usage *Usage `json:"usage"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &chunk); err != nil {
		t.Fatal(err)
	}
	if chunk.Usage == nil || chunk.Usage.TotalTokens != 18 {
		t.Fatalf("usage = %+v", chunk.Usage)
	}
}

// TestHTTPErrorShape covers the pre-stream error-code shape (status + JSON
// error body + headers).
func TestHTTPErrorShape(t *testing.T) {
	srv := New("", Response{
		HTTPStatus:       http.StatusTooManyRequests,
		HTTPErrorMessage: "rate limited",
		Headers:          map[string]string{"Retry-After": "2"},
	})
	defer srv.Close()
	code, body, err := postStream(t, srv.URL(), true, "hi")
	if err != nil {
		t.Fatal(err)
	}
	if code != http.StatusTooManyRequests {
		t.Fatalf("status = %d", code)
	}
	if !strings.Contains(body, "rate limited") {
		t.Fatalf("body = %s", body)
	}
	var e struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &e); err != nil || e.Error.Type != "server_error" {
		t.Fatalf("error shape = %+v err=%v", e, err)
	}
}

// TestMidStreamErrorPayload covers a raw `data: {"error": ...}` event written
// inside an otherwise streaming response.
func TestMidStreamErrorPayload(t *testing.T) {
	srv := New("", Response{
		Streaming: true,
		Chunks: []Chunk{
			{Role: "assistant", Content: "partial"},
			{ErrorJSON: `{"error":{"message":"upstream exploded"}}`},
		},
	})
	defer srv.Close()
	_, body, err := postStream(t, srv.URL(), true, "hi")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "upstream exploded") || !strings.Contains(body, "[DONE]") {
		t.Fatalf("body = %s", body)
	}
}

// TestBreakClosesConnection verifies BreakAfter destroys the connection so the
// client sees an abrupt end (no [DONE]), the request is recorded as broken,
// and a break timestamp is available for latency measurement.
func TestBreakClosesConnection(t *testing.T) {
	srv := New("", Response{
		Streaming: true,
		Chunks: []Chunk{
			{Role: "assistant", Content: "a"},
			{Content: "b"},
			{Content: "never"},
		},
		BreakAfter: 2,
	})
	defer srv.Close()
	_, body, err := postStream(t, srv.URL(), true, "hi")
	if err == nil {
		t.Fatalf("expected transport error on broken stream, body = %s", body)
	}
	if strings.Contains(body, "[DONE]") || strings.Contains(body, "never") {
		t.Fatalf("break leaked data: %s", body)
	}
	if !strings.Contains(body, "data: ") {
		t.Fatalf("expected partial chunks before break: %q", body)
	}
	if srv.LastBreakAt().IsZero() {
		t.Fatal("break time not recorded")
	}
	reqs := srv.Requests()
	if len(reqs) != 1 || !reqs[0].Broken || reqs[0].ChunksWritten != 2 {
		t.Fatalf("request record = %+v", reqs)
	}
}

// TestBreakNoChunks covers breaking right after the SSE headers.
func TestBreakNoChunks(t *testing.T) {
	srv := New("", Response{
		Streaming:     true,
		Chunks:        []Chunk{{Role: "assistant", Content: "x"}},
		BreakNoChunks: true,
	})
	defer srv.Close()
	_, body, err := postStream(t, srv.URL(), true, "hi")
	if err == nil {
		t.Fatalf("expected transport error, body = %q", body)
	}
}

// TestNonStreamCompletion covers the plain chat.completion JSON path including
// tool_calls and usage.
func TestNonStreamCompletion(t *testing.T) {
	srv := New("", Response{
		Streaming: false,
		ToolCalls: []ToolCallDelta{{Index: 0, ID: "call-1", Type: "function", Name: "search_products", ArgsDelta: `{"query":"k"}`}},
		Usage:     &Usage{PromptTokens: 2, CompletionTokens: 4, TotalTokens: 6},
	})
	defer srv.Close()
	code, body, err := postStream(t, srv.URL(), false, "hi")
	if err != nil {
		t.Fatal(err)
	}
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	var out struct {
		Object  string `json:"object"`
		Choices []struct {
			Message struct {
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name string `json:"name"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatal(err)
	}
	if out.Object != "chat.completion" || out.Choices[0].FinishReason != "tool_calls" ||
		len(out.Choices[0].Message.ToolCalls) != 1 || out.Choices[0].Message.ToolCalls[0].Function.Name != "search_products" {
		t.Fatalf("completion = %s", body)
	}
}

// TestCyclicResponses verifies responses are consumed cyclically per request.
func TestCyclicResponses(t *testing.T) {
	srv := New("",
		Response{Streaming: true, Chunks: []Chunk{{Role: "assistant", Content: "one"}}},
		Response{Streaming: true, Chunks: []Chunk{{Role: "assistant", Content: "two"}}},
	)
	defer srv.Close()
	want := []string{"one", "two", "one"}
	for i, w := range want {
		_, body, err := postStream(t, srv.URL(), true, "hi")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(body, w) {
			t.Fatalf("request %d body = %s, want %q", i, body, w)
		}
	}
	if reqs := srv.Requests(); len(reqs) != 3 {
		t.Fatalf("requests = %d", len(reqs))
	}
}
