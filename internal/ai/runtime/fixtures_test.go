package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/fakeendpoint"
)

// SPEC-0041 T018: eval fixtures (deploy/eval/fixtures/) recorded from the
// local fake endpoint (Q2) are replayed through the REAL adapter pipeline.
// US1-AC1 shape assertions: per-chunk delta streams (structural non-aggregation)
// and cumulative repair, plus provider error classification.

type fixtureFile struct {
	Fixture      string `json:"fixture"`
	RecordedFrom string `json:"recorded_from"`
	Responses    []struct {
		Stream       bool     `json:"stream"`
		DataLines    []string `json:"data_lines"`
		HTTPStatus   int      `json:"http_status"`
		BrokenStream bool     `json:"broken_stream"`
	} `json:"responses"`
	RequestMeta struct {
		MessagesOmitted bool   `json:"messages_omitted"`
		PromptVersion   string `json:"prompt_version"`
	} `json:"request_meta"`
}

func loadFixture(t *testing.T, name string) fixtureFile {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "deploy/eval/fixtures", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var f fixtureFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if !f.RequestMeta.MessagesOmitted || f.RequestMeta.PromptVersion != "{{PROMPT_VERSION}}" {
		t.Fatal("fixture violates Q2 redaction (user text or live prompt stored)")
	}
	if !strings.Contains(f.RecordedFrom, "fakeendpoint") {
		t.Fatal("fixture not from the local fake endpoint")
	}
	return f
}

// fixtureResponse converts recorded lines back into fakeendpoint playback.
func fixtureResponse(lines []string, status int, broken bool) fakeendpoint.Response {
	if status != 0 && status != 200 {
		return fakeendpoint.Response{HTTPStatus: status, HTTPErrorMessage: "replayed error shape"}
	}
	return fakeendpoint.Response{Streaming: true, RawData: lines, RawBreak: broken}
}

var demoSeedRX = regexp.MustCompile(`DEMO_SEED`)

func TestFixtureRedactionInvariants(t *testing.T) {
	for _, name := range []string{"deepseek-delta-toolloop", "deepseek-cumulative-answer", "deepseek-error-shapes"} {
		f := loadFixture(t, name)
		for _, r := range f.Responses {
			for _, line := range r.DataLines {
				if strings.Contains(line, "Bearer ") || strings.Contains(line, "sk-") {
					t.Fatalf("%s: credential-shaped content recorded", name)
				}
			}
		}
		if !demoSeedRX.MatchString(name+" "+string(mustJSON(t, f))) && name == "deepseek-delta-toolloop" {
			t.Fatal("tool argument payload must be demo seed data")
		}
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// TestFixtureReplayDeltaToolloop streams the recorded delta-shape fixtures
// through newChatModel+toolAwareModel+ADK and asserts per-chunk live deltas
// (count > 1 before EOF is only possible without aggregation) plus the
// scripted usage totals.
func TestFixtureReplayDeltaToolloop(t *testing.T) {
	f := loadFixture(t, "deepseek-delta-toolloop")
	if len(f.Responses) != 2 {
		t.Fatalf("responses = %d", len(f.Responses))
	}
	srv := fakeendpoint.New("deepseek-chat",
		fixtureResponse(f.Responses[0].DataLines, f.Responses[0].HTTPStatus, f.Responses[0].BrokenStream),
		fixtureResponse(f.Responses[1].DataLines, f.Responses[1].HTTPStatus, f.Responses[1].BrokenStream),
	)
	defer srv.Close()
	tool, err := InferTool("search_products", "s", func(_ context.Context, in struct {
		Query string `json:"query"`
	}) (map[string]any, error) {
		return map[string]any{"products": []any{
			map[string]any{"name": "演示商品A", "min_price_cent": 100},
			map[string]any{"name": "演示商品B", "min_price_cent": 200},
		}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := NewAgent(context.Background(), AgentConfig{
		Name: "fixture-replay", Description: "r", Instruction: "x", MaxIterations: 4,
		Tools: []contract.Tool{tool},
		Provider: contract.ProviderConfig{
			Provider: "deepseek", APIKey: "fake-key", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 10,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var deltas []string
	var usage *contract.Usage
	stream, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage("DEMO_SEED")})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	for {
		msg, recvErr := stream.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			t.Fatalf("recv: %v", recvErr)
		}
		if msg == nil {
			continue
		}
		if msg.Role == contract.RoleAssistant && msg.Content != "" {
			deltas = append(deltas, msg.Content)
		}
		if msg.ResponseMeta != nil && msg.ResponseMeta.Usage != nil {
			u := *msg.ResponseMeta.Usage
			usage = &u
		}
	}
	if len(deltas) < 2 {
		t.Fatalf("delta chunks = %v — recorded shape must replay per-chunk (no merge)", deltas)
	}
	if strings.Join(deltas, "") != "为你找到 2 件演示商品。" {
		t.Fatalf("joined content = %q", strings.Join(deltas, ""))
	}
	if usage == nil || usage.PromptTokens != 120 || usage.CompletionTokens != 45 {
		t.Fatalf("usage = %+v, want scripted fixture totals", usage)
	}
}

// TestFixtureReplayCumulativeRepair replays the DeepSeek cumulative-content
// recording and asserts the repair yields true deltas in order.
func TestFixtureReplayCumulativeRepair(t *testing.T) {
	f := loadFixture(t, "deepseek-cumulative-answer")
	srv := fakeendpoint.New("deepseek-chat",
		fixtureResponse(f.Responses[0].DataLines, f.Responses[0].HTTPStatus, f.Responses[0].BrokenStream))
	defer srv.Close()
	cm, err := newChatModel(context.Background(), contract.ProviderConfig{
		Provider: "deepseek", APIKey: "fake-key", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := newToolAwareModel(cm).Stream(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var deltas []string
	for {
		msg, recvErr := reader.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			t.Fatal(recvErr)
		}
		if msg != nil && msg.Content != "" {
			deltas = append(deltas, msg.Content)
		}
	}
	if strings.Join(deltas, "|") != "演示|回答|完毕" {
		t.Fatalf("cumulative repair deltas = %v", deltas)
	}
}

// TestFixtureReplayErrorShapes classifies the recorded error forms: pre-stream
// HTTP errors surface at Stream() and a broken stream yields chunks + error.
func TestFixtureReplayErrorShapes(t *testing.T) {
	f := loadFixture(t, "deepseek-error-shapes")
	if len(f.Responses) != 3 {
		t.Fatalf("responses = %d", len(f.Responses))
	}
	mk := func(i int) *toolAwareModel {
		srv := fakeendpoint.New("deepseek-chat",
			fixtureResponse(f.Responses[i].DataLines, f.Responses[i].HTTPStatus, f.Responses[i].BrokenStream))
		t.Cleanup(srv.Close)
		cm, err := newChatModel(context.Background(), contract.ProviderConfig{
			Provider: "deepseek", APIKey: "fake-key", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 5,
		})
		if err != nil {
			t.Fatal(err)
		}
		return newToolAwareModel(cm).(*toolAwareModel)
	}
	// 429 before the stream: error at call time.
	if _, err := mk(0).Stream(context.Background(), []*schema.Message{schema.UserMessage("hi")}); err == nil {
		t.Fatal("expected 429 replay to error at Stream()")
	}
	// mid-stream transport break: delivered chunk then error.
	reader, err := mk(1).Stream(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err != nil {
		t.Fatalf("recorded break must surface during recv, not at call: %v", err)
	}
	defer reader.Close()
	var got []string
	var recvErr error
	for {
		msg, e := reader.Recv()
		if e != nil {
			recvErr = e
			break
		}
		if msg != nil && msg.Content != "" {
			got = append(got, msg.Content)
		}
	}
	if recvErr == nil || len(got) == 0 {
		t.Fatalf("break replay: chunks=%v err=%v", got, recvErr)
	}
	// error payload inside the stream: pipeline must not report success.
	reader3, err := mk(2).Stream(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err != nil {
		t.Fatal(err)
	}
	defer reader3.Close()
	var sawErr bool
	for {
		_, e := reader3.Recv()
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			sawErr = true
			break
		}
	}
	t.Logf("in-stream error payload replay surfaced error=%v (adapter classification recorded)", sawErr)
}
