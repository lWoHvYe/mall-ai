package runtime

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/fakeendpoint"
)

// SPEC-0041 T012/T013 red seam: the v2 stream pipeline must deliver assistant
// content chunks as they arrive (no full-aggregation first packet) while still
// normalizing cumulative content and merging tool_call fragments by Index.

// q1FakeModel builds the real eino-ext adapter against the fake endpoint.
func q1FakeModel(t *testing.T, srv *fakeendpoint.Server) *toolAwareModel {
	t.Helper()
	cm, err := newChatModel(context.Background(), contract.ProviderConfig{
		Provider: "deepseek", APIKey: "fake-key", BaseURL: srv.URL() + "/",
		Model: "deepseek-chat", TimeoutSec: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	return newToolAwareModel(cm).(*toolAwareModel)
}

func msgSignature(msg *schema.Message) string {
	var b strings.Builder
	b.WriteString("c:" + msg.Content)
	for _, call := range msg.ToolCalls {
		idx := -1
		if call.Index != nil {
			idx = *call.Index
		}
		b.WriteString("|tc:" + call.ID + "," + call.Function.Name + "," + call.Function.Arguments)
		b.WriteString("#" + string(rune('0'+idx)))
	}
	return b.String()
}

// TestV2LiveDeltaDelivery proves deltas surface while the provider stream is
// still producing: first content arrives near the first-chunk delay instead of
// after the whole script (which totals >= 240ms).
func TestV2LiveDeltaDelivery(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat", fakeendpoint.Response{
		Streaming: true,
		Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "为你", Delay: 20 * time.Millisecond},
			{Content: "找到", Delay: 80 * time.Millisecond},
			{Content: "两款", Delay: 80 * time.Millisecond},
			{Content: "键盘", Delay: 80 * time.Millisecond},
			{Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 5, CompletionTokens: 9, TotalTokens: 14}},
		},
	})
	defer srv.Close()
	model := q1FakeModel(t, srv)

	// Timing starts BEFORE Stream(): the v1 wrapper aggregates inside the
	// call itself, so every delta must be measured against the request start.
	start := time.Now()
	reader, err := model.Stream(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err != nil {
		t.Fatal(err)
	}
	var arrivals []time.Duration
	var content strings.Builder
	for {
		msg, recvErr := reader.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			t.Fatalf("recv: %v", recvErr)
		}
		if msg == nil || msg.Content == "" {
			continue
		}
		arrivals = append(arrivals, time.Since(start))
		content.WriteString(msg.Content)
	}
	reader.Close()
	if content.String() != "为你找到两款键盘" {
		t.Fatalf("content = %q", content.String())
	}
	if len(arrivals) != 4 {
		t.Fatalf("delta count = %d, want 4 (per-chunk, not merged)", len(arrivals))
	}
	// Live pipeline: the 2nd delta (scripted at 20+80=100ms) must arrive before
	// the last scripted chunk time (20+80+80+80=260ms) — aggregation would make
	// every arrival >= 260ms.
	if arrivals[1] > 200*time.Millisecond {
		t.Fatalf("second delta arrived at %v >= 200ms: stream was aggregated, not live", arrivals[1])
	}
	if arrivals[0] > 60*time.Millisecond {
		t.Fatalf("first delta at %v > 60ms: TTFB not live", arrivals[0])
	}
	t.Logf("live arrivals: %v (script total %v)", arrivals, time.Since(start))
}

// TestV2CumulativeRepairStaysLive keeps the DeepSeek cumulative normalization
// (each chunk carries the whole prefix) while emitting true deltas per chunk.
func TestV2CumulativeRepairStaysLive(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat", fakeendpoint.Response{
		Streaming: true,
		Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "你", Delay: 15 * time.Millisecond},
			{Content: "你好", Delay: 60 * time.Millisecond},
			{Content: "你好呀", Delay: 60 * time.Millisecond},
			{Finish: "stop", Delay: 60 * time.Millisecond},
		},
	})
	defer srv.Close()
	model := q1FakeModel(t, srv)
	t0 := time.Now()
	reader, err := model.Stream(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err != nil {
		t.Fatal(err)
	}
	var deltas []string
	var lastArrival time.Duration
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
			lastArrival = time.Since(t0)
		}
	}
	eofAt := time.Since(t0)
	reader.Close()
	if strings.Join(deltas, "|") != "你|好|呀" {
		t.Fatalf("deltas = %v, want per-chunk repairs", deltas)
	}
	// The stream ends >=60ms after the last content chunk; aggregation would
	// deliver every delta only at that point, live delivery must not.
	if lastArrival > eofAt-40*time.Millisecond {
		t.Fatalf("cumulative repair still waits for stream end: last delta at %v, EOF at %v", lastArrival, eofAt)
	}
}

// TestV2StreamErrorDeliversPriorDeltas: a provider break must surface the
// chunks already received before the error (delta... then error), never
// silently swallowing them behind a buffering wait.
func TestV2StreamErrorDeliversPriorDeltas(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat", fakeendpoint.Response{
		Streaming:  true,
		BreakAfter: 2,
		Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "这是一段", Delay: 10 * time.Millisecond},
			{Content: "已送达", Delay: 10 * time.Millisecond},
			{Content: "never", Delay: 10 * time.Millisecond},
		},
	})
	defer srv.Close()
	model := q1FakeModel(t, srv)
	reader, err := model.Stream(context.Background(), []*schema.Message{schema.UserMessage("hi")})
	if err != nil {
		t.Fatal(err)
	}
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
	reader.Close()
	if recvErr == nil {
		t.Fatalf("expected break error, got clean EOF with %v", got)
	}
	if len(got) == 0 {
		t.Fatalf("chunks before the break were swallowed: %v err=%v", got, recvErr)
	}
	if got[0] != "这是一段" {
		t.Fatalf("delivered content = %v", got)
	}
}

// TestV2ToolCallFragmentMergeLive: content preamble streams live, parallel
// tool_call fragments (two Index values interleaved with content) merge into a
// final assistant message with reassembled arguments in Index order, and the
// union of assistant text stays correct.
func TestV2ToolCallFragmentMergeLive(t *testing.T) {
	srv := fakeendpoint.New("deepseek-chat",
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "稍等", Delay: 20 * time.Millisecond},
			{ToolCall: &fakeendpoint.ToolCallDelta{Index: 1, ID: "call-b", Type: "function", Name: "list_my_orders", ArgsDelta: `{"limit`}},
			{ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ID: "call-a", Type: "function", Name: "search_products", ArgsDelta: `{"query"`}},
			{Content: "查一下", Delay: 20 * time.Millisecond, ToolCall: &fakeendpoint.ToolCallDelta{Index: 1, ArgsDelta: `":3}`}},
			{ToolCall: &fakeendpoint.ToolCallDelta{Index: 0, ArgsDelta: `:"手机"}`}},
			{Finish: "tool_calls"},
		}},
		fakeendpoint.Response{Streaming: true, Chunks: []fakeendpoint.Chunk{
			{Role: "assistant", Content: "好了", Finish: "stop", Usage: &fakeendpoint.Usage{PromptTokens: 1, CompletionTokens: 2, TotalTokens: 3}},
		}},
	)
	defer srv.Close()
	tool, err := InferTool("search_products", "s", func(_ context.Context, in struct {
		Query string `json:"query"`
	}) (string, error) {
		return `{"products":[]}`, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	orderTool, err := InferTool("list_my_orders", "o", func(_ context.Context, in struct {
		Limit int `json:"limit"`
	}) (string, error) {
		return `{"orders":[]}`, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := NewAgent(context.Background(), AgentConfig{
		Name: "v2-frag", Description: "v2", Instruction: "x", MaxIterations: 4,
		Tools: []contract.Tool{tool, orderTool},
		Provider: contract.ProviderConfig{
			Provider: "deepseek", APIKey: "fake-key", BaseURL: srv.URL() + "/", Model: "deepseek-chat", TimeoutSec: 10,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage("查手机")})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var sawCallA, sawCallB bool
	var sawLivePreamble bool
	t0 := time.Now()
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
		if msg.Role == contract.RoleAssistant && len(msg.ToolCalls) > 0 {
			for _, call := range msg.ToolCalls {
				switch call.Function.Name {
				case "search_products":
					sawCallA = call.Function.Arguments == `{"query":"手机"}`
				case "list_my_orders":
					sawCallB = call.Function.Arguments == `{"limit":3}`
				}
			}
			if !sawCallA || !sawCallB {
				t.Fatalf("merged tool calls wrong: %+v", msg.ToolCalls)
			}
		}
		if msg.Role == contract.RoleAssistant && strings.Contains(msg.Content, "稍等") && time.Since(t0) < 180*time.Millisecond {
			sawLivePreamble = true
		}
	}
	if !sawCallA || !sawCallB {
		t.Fatalf("merged tool calls never delivered (a=%v b=%v)", sawCallA, sawCallB)
	}
	if !sawLivePreamble {
		t.Fatalf("content preamble was not delivered live before the merged tool-call message")
	}
}
