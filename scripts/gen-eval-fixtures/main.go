// Command gen-eval-fixtures records endpoint-shape fixtures for SPEC-0041 Q2
// into deploy/eval/fixtures/. Fixtures are recorded from the local fake
// endpoint (internal/ai/runtime/fakeendpoint) — never from live providers
// (§12-4 A), so they carry no credentials and no real user text: request
// messages are omitted, the system prompt is a version placeholder, and tool
// argument payloads use demo seed data only (§5-2 redaction rules; the replay
// test scripts/assert-fixture-redaction.sh enforces them).
//
// Usage: go run ./scripts/gen-eval-fixtures
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/fakeendpoint"
)

type fixture struct {
	Fixture      string         `json:"fixture"`
	RecordedFrom string         `json:"recorded_from"`
	RecordedAt   string         `json:"recorded_at"`
	Endpoint     string         `json:"endpoint"`
	RequestMeta  map[string]any `json:"request_meta"`
	Responses    []respFixture  `json:"responses"`
}

type respFixture struct {
	Stream       bool     `json:"stream"`
	DataLines    []string `json:"data_lines,omitempty"`
	HTTPStatus   int      `json:"http_status,omitempty"`
	Body         string   `json:"body,omitempty"`
	BrokenStream bool     `json:"broken_stream,omitempty"`
}

func record(responses ...fakeendpoint.Response) []respFixture {
	srv := fakeendpoint.New("deepseek-chat", responses...)
	defer srv.Close()
	var out []respFixture
	for range responses {
		req, err := http.NewRequest(http.MethodPost, srv.URL()+"/v1/chat/completions",
			strings.NewReader(`{"model":"deepseek-chat","stream":true,"messages":[{"role":"user","content":"REDACTED_DEMO_SEED"}]}`))
		if err != nil {
			panic(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			panic(err)
		}
		var buf bytes.Buffer
		_, readErr := io.Copy(&buf, resp.Body)
		resp.Body.Close()
		f := respFixture{Stream: true, HTTPStatus: resp.StatusCode}
		if resp.StatusCode == http.StatusOK {
			for _, line := range strings.Split(buf.String(), "\n") {
				if strings.HasPrefix(line, "data: ") {
					f.DataLines = append(f.DataLines, strings.TrimPrefix(line, "data: "))
				}
			}
		} else {
			f.Body = strings.TrimSpace(buf.String())
		}
		if readErr != nil {
			f.BrokenStream = true
		}
		out = append(out, f)
	}
	return out
}

func newFixture(name string, responses ...fakeendpoint.Response) fixture {
	return fixture{
		Fixture:      name,
		RecordedFrom: "internal/ai/runtime/fakeendpoint @ mall-ai SPEC-0041 Q2 (local fake endpoint; no live provider, no credentials)",
		RecordedAt:   "2027-01-01",
		Endpoint:     "/v1/chat/completions",
		RequestMeta: map[string]any{
			"model":                "deepseek-chat",
			"prompt_version":       "{{PROMPT_VERSION}}",
			"messages_omitted":     true,
			"tool_payload":         "demo seed only",
			"temperature":          0.2,
			"stream_options_usage": true,
		},
		Responses: record(responses...),
	}
}

func main() {
	root, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for !fileExists(filepath.Join(root, "go.mod")) && root != "/" {
		root = filepath.Dir(root)
	}
	dir := filepath.Join(root, "deploy/eval/fixtures")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		panic(err)
	}

	fixtures := []fixture{
		// Shape 1: OpenAI-style true-delta SSE with a tool round and a final
		// usage chunk (per-endpoint-shape C1 surface).
		newFixture("deepseek-delta-toolloop",
			fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
				{Role: "assistant", ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "call-1", Type: "function", Name: "search_products", ArgsDelta: `{"query":`}},
				{ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ArgsDelta: `"DEMO_SEED"}`}},
				{Finish: "tool_calls"},
			}},
			fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
				{Role: "assistant", Content: "为你", Delay: 5 * time.Millisecond},
				{Content: "找到 2 件", Delay: 5 * time.Millisecond},
				{Content: "演示商品。", Delay: 5 * time.Millisecond},
				{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 120, CompletionTokens: 45, TotalTokens: 165}},
			}},
		),
		// Shape 2: DeepSeek cumulative-content single-round answer.
		newFixture("deepseek-cumulative-answer",
			fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
				{Role: "assistant", Content: "演示"},
				{Content: "演示回答"},
				{Content: "演示回答完毕"},
				{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 60, CompletionTokens: 20, TotalTokens: 80}},
			}},
		),
		// Shape 3: error + break forms the stream pipeline must classify.
		newFixture("deepseek-error-shapes",
			fakeendpoint.Response{HTTPStatus: http.StatusTooManyRequests, HTTPErrorMessage: "rate limited (demo shape)", Headers: map[string]string{"Retry-After": "2"}},
			fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
				{Role: "assistant", Content: "部分"},
				{Content: "内容"},
			}, BreakAfter: 1},
			fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
				{Role: "assistant", Content: "错误前"},
				{ErrorJSON: `{"error":{"message":"upstream exploded (demo shape)","type":"server_error"}}`},
			}},
		),
	}
	for _, f := range fixtures {
		raw, err := json.MarshalIndent(f, "", "  ")
		if err != nil {
			panic(err)
		}
		path := filepath.Join(dir, f.Fixture+".json")
		if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
			panic(err)
		}
		fmt.Println("wrote", path)
	}
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
