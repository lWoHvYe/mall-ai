package runtime

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/scenario"
)

// SPEC-0041 T017: C4 prerequisites for unlocking parallel tool execution.
//
// Concurrency timing convention (并发计时口径, finalized):
//   - every tool invocation independently derives its deadline from the turn
//     context (min(tool budget start+5s, turn deadline)); when tools run in
//     parallel their budgets overlap on the same wall clock — wall time is
//     MAX, never SUM;
//   - the Chat-level deadline (service context.WithTimeout) is the hard bound
//     for the whole turn and always wins over a per-tool budget;
//   - FR-012 single-action semantics hold under parallel interleave: the sink
//     counts every publication under its mutex (services-level race test in
//     events_v2_test/turn tests), and the service fails closed with at most
//     one draft event ever delivered.

// twoRoundModel serves one scripted scenario per model call: round 1 (no
// trailing tool message) replays `first`, later rounds replay `second`.
type twoRoundModel struct {
	first  scenario.Scenario
	second scenario.Scenario
	tools  []*schema.ToolInfo
}

func (m *twoRoundModel) pick(in []*schema.Message) scenario.Scenario {
	if len(in) > 0 {
		if last := in[len(in)-1]; last != nil && last.Role == schema.Tool {
			return m.second
		}
	}
	return m.first
}

func (m *twoRoundModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	clone := *m
	clone.tools = tools
	return &clone, nil
}

func (m *twoRoundModel) base(in []*schema.Message) model.ToolCallingChatModel {
	var mm model.ToolCallingChatModel = m.pick(in).NewModel()
	if len(m.tools) > 0 {
		if out, err := mm.WithTools(m.tools); err == nil {
			mm = out
		}
	}
	return mm
}

func (m *twoRoundModel) Generate(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	return m.base(in).Generate(ctx, in, opts...)
}

func (m *twoRoundModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return m.base(in).Stream(ctx, in, opts...)
}

func TestC4ParallelTimingConvention(t *testing.T) {
	var mu sync.Mutex
	var starts, ends []time.Time
	mk := func(name string) contract.Tool {
		n := name
		tool, err := InferTool(n, n, func(ctx context.Context, in map[string]any) (map[string]any, error) {
			mu.Lock()
			starts = append(starts, time.Now())
			mu.Unlock()
			select {
			case <-time.After(250 * time.Millisecond):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			mu.Lock()
			ends = append(ends, time.Now())
			mu.Unlock()
			return map[string]any{"answer": n}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return tool
	}
	first := scenario.Scenario{
		Name: "parallel-round",
		Chunks: []scenario.Chunk{{Role: "assistant", ToolCalls: []scenario.ToolCall{
			{ID: "call-1", Type: "function", Name: "slow_a", Arguments: `{}`, Index: ptr(0)},
			{ID: "call-2", Type: "function", Name: "slow_b", Arguments: `{}`, Index: ptr(1)},
		}}},
	}
	second := scenario.Scenario{
		Name:   "parallel-answer",
		Chunks: []scenario.Chunk{{Role: "assistant", Content: "两个都查完了"}},
	}
	agent, err := newAgentWithModel(context.Background(), AgentConfig{
		Name: "c4", Description: "c4", Instruction: "x", MaxIterations: 4,
		Tools: []contract.Tool{mk("slow_a"), mk("slow_b")},
	}, newToolAwareModel(&twoRoundModel{first: first, second: second}))
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	stream, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage("跑两个慢工具")})
	if err != nil {
		t.Fatal(err)
	}
	var content strings.Builder
	var results []string
	for {
		msg, recvErr := stream.Recv()
		if recvErr == io.EOF {
			break
		}
		if recvErr != nil {
			t.Fatalf("recv: %v", recvErr)
		}
		if msg == nil {
			continue
		}
		if msg.Role == contract.RoleTool {
			results = append(results, msg.ToolName)
		} else {
			content.WriteString(msg.Content)
		}
	}
	stream.Close()
	elapsed := time.Since(t0)
	if len(results) != 2 || !strings.Contains(content.String(), "两个都查完了") {
		t.Fatalf("results=%v content=%q", results, content.String())
	}
	// Sequential execution would need >=500ms of wall time for two 250ms
	// tools; the unlocked pipeline must overlap the windows.
	if elapsed >= 480*time.Millisecond {
		t.Fatalf("wall time %v looks sequential — parallel unlock not effective", elapsed)
	}
	if len(starts) != 2 || len(ends) != 2 {
		t.Fatalf("starts=%d ends=%d", len(starts), len(ends))
	}
	if !starts[0].Before(ends[1]) || !starts[1].Before(ends[0]) {
		t.Fatalf("tool windows not overlapping: starts=%v ends=%v", starts, ends)
	}
}

// TestC4TurnDeadlineWinsOverToolBudget: a hanging tool is cut by the turn
// deadline long before its own (larger) window could complete.
func TestC4TurnDeadlineWinsOverToolBudget(t *testing.T) {
	tool, err := InferTool("hang", "hang", func(ctx context.Context, in map[string]any) (map[string]any, error) {
		select {
		case <-time.After(3 * time.Second):
			return map[string]any{"answer": "late"}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	first := scenario.Scenario{
		Name: "hang-round",
		Chunks: []scenario.Chunk{{Role: "assistant", ToolCalls: []scenario.ToolCall{
			{ID: "h", Type: "function", Name: "hang", Arguments: `{}`, Index: ptr(0)},
		}}},
	}
	second := scenario.Scenario{
		Name:   "hang-answer",
		Chunks: []scenario.Chunk{{Role: "assistant", Content: "不该到达"}},
	}
	agent, err := newAgentWithModel(context.Background(), AgentConfig{
		Name: "c4-deadline", Description: "d", Instruction: "x", MaxIterations: 2,
		Tools: []contract.Tool{tool},
	}, newToolAwareModel(&twoRoundModel{first: first, second: second}))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	stream, err := agent.Stream(ctx, []*contract.Message{contract.UserMessage("挂住")})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, e := stream.Recv()
			if e != nil {
				return
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(1500 * time.Millisecond):
		t.Fatal("turn deadline did not bound the tool window (waited past 1.5s)")
	}
}

func ptr(i int) *int { return &i }
