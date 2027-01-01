package runtime

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/scenario"
)

// SPEC-0044 T012 (还债 B, proposal §12 breaking-surface #2):
// "wrapper-layer tool-list edits are not inherited by the model call path".
// Re-verified on v0.9.24 in BOTH shapes and turned into a permanent guard:
//
//	form B (constructor wrapper): a wrapper whose WithTools DISCARDS the list
//	  (the discouraged edit) must not silently change what the model receives:
//	  the framework re-binds per call via options, and this test pins exactly
//	  which layer is authoritative.
//	form A (Handlers/WrapModel chain): with guardrails enabled, tool binding
//	  happens OUTSIDE user wrappers (framework-managed) — wrappers never see
//	  a rewritten list, so WrapModel can not "inherit" wrapper tool state.
//
// VERDICT (matrix row): wrapper-local tool-list state is NOT the source of
// truth in v0.9.24 — the framework passes the bound tool list per call
// (options) and re-binds after checkpoint/resume replays; tool visibility is
// controlled ONLY through ToolsConfig and BeforeModelRewriteState.ToolInfos.
// Our handler design follows exactly that (no WrapModel tool edits anywhere).

// toolSpyModel is a transparent recording proxy for the bound tool list.
type toolSpyModel struct {
	inner model.ToolCallingChatModel

	sawTools [][]string
}

func (m *toolSpyModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil // recording happens per call via options; delegation below
}

func (m *toolSpyModel) Generate(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	m.record(opts)
	return m.inner.Generate(ctx, in, opts...)
}

func (m *toolSpyModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.record(opts)
	return m.inner.Stream(ctx, in, opts...)
}

func (m *toolSpyModel) record(opts []model.Option) {
	common := model.GetCommonOptions(&model.Options{}, opts...)
	names := make([]string, 0, len(common.Tools))
	for _, t := range common.Tools {
		names = append(names, t.Name)
	}
	m.sawTools = append(m.sawTools, names)
}

// discardingWrapper simulates the discouraged §12#2 shape: WithTools edits
// (drops) the list at the wrapper layer.
type discardingWrapper struct{ inner model.ToolCallingChatModel }

func (w *discardingWrapper) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return w, nil // discards
}
func (w *discardingWrapper) Generate(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	return w.inner.Generate(ctx, in, opts...)
}
func (w *discardingWrapper) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return w.inner.Stream(ctx, in, opts...)
}

func cpScenarios() (call, answer scenario.Scenario) {
	call = scenario.Scenario{
		Name:   "cp-tool",
		Chunks: []scenario.Chunk{{Role: "assistant", ToolCalls: []scenario.ToolCall{{ID: "k1", Type: "function", Name: "echo_cp", Arguments: `{}`, Index: ptr(0)}}}},
	}
	answer = scenario.Scenario{Name: "cp-answer", Chunks: []scenario.Chunk{{Role: "assistant", Content: "完成"}}}
	return
}

func cpTool(t *testing.T) contract.Tool {
	t.Helper()
	tool, err := InferTool("echo_cp", "e", func(_ context.Context, in map[string]any) (map[string]any, error) {
		return map[string]any{"answer": "ok"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tool
}

func TestCheckpointToolInheritance(t *testing.T) {
	call, answer := cpScenarios()

	// form B: constructor-level wrapper discarding the framework tool list.
	spyB := &toolSpyModel{inner: &twoRoundModel{first: call, second: answer}}
	agentB, err := newAgentWithModel(context.Background(), AgentConfig{
		Name: "formB", Description: "b", Instruction: "x", MaxIterations: 3,
		Tools: []contract.Tool{cpTool(t)},
	}, newToolAwareModel(&discardingWrapper{inner: spyB}))
	if err != nil {
		t.Fatal(err)
	}
	if e := tryDrainAgent(agentB, "第一轮"); e != nil {
		t.Fatalf("formB drain: %v", e)
	}

	// form A: guardrail handler chain (WrapModel composes outside the model).
	spyA := &toolSpyModel{inner: &twoRoundModel{first: call, second: answer}}
	agentA, err := newAgentWithModel(context.Background(), AgentConfig{
		Name: "formA", Description: "a", Instruction: "x", MaxIterations: 3,
		Guardrails: contract.GuardrailConfig{Enabled: true, AuditSampleRate: 1},
		Tools:      []contract.Tool{cpTool(t)},
	}, newToolAwareModel(spyA))
	if err != nil {
		t.Fatal(err)
	}
	if e := tryDrainAgent(agentA, "第二轮"); e != nil {
		t.Fatalf("formA drain: %v", e)
	}

	// VERDICT assertions: despite the wrapper discarding WithTools (form B)
	// and handler wrapping (form A), the framework RE-BINDS the tool list on
	// every model call — no wrapper-local tool state leaks into the wire.
	for fi, m := range []*toolSpyModel{spyB, spyA} {
		if len(m.sawTools) == 0 {
			t.Fatalf("form %d: model never invoked", fi)
		}
		for i, tools := range m.sawTools {
			found := false
			for _, name := range tools {
				if name == "echo_cp" {
					found = true
				}
			}
			if !found {
				t.Fatalf("form %d call %d: framework did not re-bind tools at call time (wrapper-local list WAS authoritative: %v) — §12#2 verdict must be revisited and this test + matrix row updated", fi, i, tools)
			}
		}
	}
}

func tryDrainAgent(agent contract.Agent, q string) error {
	stream, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage(q)})
	if err != nil {
		return err
	}
	defer stream.Close()
	for {
		_, e := stream.Recv()
		if e != nil {
			if errors.Is(e, io.EOF) {
				return nil
			}
			return e
		}
	}
}
