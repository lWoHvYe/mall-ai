package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// adkStreamRunner adapts an ADK ChatModelAgent to the neutral message stream
// consumed by product code. Tool completions become tool messages, matching
// the existing external event/wire behavior.
type adkStreamRunner struct {
	agent adk.Agent
}

func newADKStreamRunner(agent adk.Agent) *adkStreamRunner {
	return &adkStreamRunner{agent: agent}
}

// Stream implements contract.Agent by converting neutral input to Eino messages
// and wrapping the Eino stream back into neutral messages.
func (r *adkStreamRunner) Stream(ctx context.Context, input []*contract.Message) (contract.MessageStream, error) {
	out, err := r.streamEino(ctx, toSchemaMessages(input))
	if err != nil {
		return nil, err
	}
	return &neutralStream{inner: out}, nil
}

func (r *adkStreamRunner) streamEino(ctx context.Context, input []*schema.Message) (*schema.StreamReader[*schema.Message], error) {
	// The model wrapper normalizes cumulative streams into tool-safe messages/
	// deltas; ADK can then stream without the preamble ending the turn.
	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: r.agent, EnableStreaming: true})
	iter := runner.Run(ctx, input)
	out, writer := schema.Pipe[*schema.Message](8)
	go func() {
		defer writer.Close()
		for {
			event, ok := iter.Next()
			if !ok {
				return
			}
			if event.Err != nil {
				writer.Send(nil, event.Err)
				return
			}
			if event.Output == nil || event.Output.MessageOutput == nil {
				continue
			}
			variant := event.Output.MessageOutput
			// SPEC-0046: tag carried messages with the emitting agent name so
			// attribution survives the neutral boundary (split topology;
			// entry-only streams keep the field empty).
			// Attribution is normalized to the CLOSED domain enum; names
			// outside it (entry root, helper agents) carry NO tag —
			// "absent = entry" (contracts cb-agent-attribution), which also
			// keeps non-split streams byte-identical (off-equivalence S8①).
			tag := ""
			if d := DomainFromAgentName(event.AgentName); d != DomainEntry {
				tag = string(d)
			}
			if variant.Role == schema.Tool {
				if variant.ToolName != "" {
					content := ""
					if variant.Message != nil {
						content = variant.Message.Content
					}
					tm := schema.ToolMessage(content, "", schema.WithToolName(variant.ToolName))
					if tag != "" {
						tm.Extra = map[string]any{"agent": tag}
					}
					writer.Send(tm, nil)
				}
				continue
			}
			if variant.IsStreaming && variant.MessageStream != nil {
				for {
					chunk, err := variant.MessageStream.Recv()
					if errors.Is(err, io.EOF) {
						break
					}
					if err != nil {
						writer.Send(nil, err)
						return
					}
					if chunk != nil {
						if tag != "" {
							// Copy before tagging: forwarded chunks are
							// FRAMEWORK-owned (the agent-tool bridge reads
							// them concurrently — mutating in place is a
							// data race, caught by -race here).
							nt := *chunk
							nt.Extra = map[string]any{"agent": tag}
							chunk = &nt
						}
						if closed := writer.Send(chunk, nil); closed {
							return
						}
					}
				}
				continue
			}
			if variant.Message != nil {
				if tag != "" {
					nt := *variant.Message
					nt.Extra = map[string]any{"agent": tag}
					variant = &adk.MessageVariant{Message: &nt}
				}
				if closed := writer.Send(variant.Message, nil); closed {
					return
				}
			}
		}
	}()
	return out, nil
}

// NewAgent builds the Eino ChatModelAgent and returns the neutral Agent surface.
// All Eino types are created and consumed inside this package.
func NewAgent(ctx context.Context, cfg AgentConfig) (contract.Agent, error) {
	cm, err := newChatModel(ctx, cfg.Provider)
	if err != nil {
		return nil, err
	}
	if cfg.Guardrails.Enabled {
		// SPEC-0044: framework-mounted chain replaces the constructor-level
		// toolAwareModel wrap (normalize runs via WrapModel handler). Chain
		// assembly is SINGLE-POINT: newAgentWithModel appends the handlers
		// from cfg (CODE-REVIEW BL-02: the former explicit spread here plus
		// the cfg-driven append inside newAgentWithModel double-mounted the
		// chain, doubling the tail window and denial counts). The legacy
		// path stays intact when guardrails are off.
		return newAgentWithModel(ctx, cfg, cm)
	}
	return newAgentWithModel(ctx, cfg, newToolAwareModel(cm))
}

// newAgentWithModel is the internal seam used by conformance tests to inject a
// scripted model while still exercising the real ADK agent wiring.
func newAgentWithModel(ctx context.Context, cfg AgentConfig, cm model.ToolCallingChatModel, handlers ...adk.ChatModelAgentMiddleware) (contract.Agent, error) {
	agent, err := buildChatModelAgent(ctx, cfg, cm, handlers...)
	if err != nil {
		return nil, err
	}
	return newADKStreamRunner(agent), nil
}

// buildChatModelAgent is the SINGLE agent-assembly point shared by the chat
// surface (newAgentWithModel) and the SPEC-0045 review flow (ReviewFlow):
// guardrail chain mounting, tool conversion and iteration defaults exist
// exactly once (CODE-REVIEW BL-01/BL-02 lesson: one assembly path, no
// second constructor that could silently drop settings).
func buildChatModelAgent(ctx context.Context, cfg AgentConfig, cm model.ToolCallingChatModel, handlers ...adk.ChatModelAgentMiddleware) (*adk.ChatModelAgent, error) {
	if cfg.Guardrails.Enabled {
		// SPEC-0044: guardrail chain mounts at the SAME seam the product
		// builder uses (single assembly point; conformance harnesses opt in
		// via cfg.Guardrails exactly like services wiring).
		handlers = append(handlers, guardrailHandlers(cfg.Guardrails, cfg.Admin, cfg.Logger)...)
	}
	einoTools, err := toEinoTools(cfg.Tools)
	if err != nil {
		return nil, err
	}
	maxIterations := cfg.MaxIterations
	if maxIterations <= 0 {
		maxIterations = 12
	}
	agent, err := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
		Name:        cfg.Name,
		Description: cfg.Description,
		Instruction: cfg.Instruction,
		Model:       cm,
		ToolsConfig: adk.ToolsConfig{
			// SPEC-0046: split topology surfaces child-agent events on the
			// parent generator (attribution + streaming). Off = pre-split
			// byte-level behavior preserved (US5#2).
			EmitInternalEvents: cfg.Split,
			ToolsNodeConfig: compose.ToolsNodeConfig{
				Tools: einoTools,
				// SPEC-0041 T017: C4 prerequisites all green (live merge
				// by Index, sink-count FR-012 interleave conformance,
				// turn-deadline concurrency convention, usage
				// attribution ordering, per-endpoint-shape C1 repair),
				// so parallel tool_calls execute concurrently.
				ExecuteSequentially: false,
				UnknownToolsHandler: func(context.Context, string, string) (string, error) {
					return "", fmt.Errorf("unknown tool")
				},
			},
		},
		MaxIterations: maxIterations,
		Handlers:      handlers,
	})
	if err != nil {
		return nil, fmt.Errorf("build adk agent: %w", err)
	}
	return agent, nil
}

type einoToolProvider interface {
	einoTool() tool.BaseTool
}

func toEinoTools(tools []contract.Tool) ([]tool.BaseTool, error) {
	out := make([]tool.BaseTool, 0, len(tools))
	for _, t := range tools {
		provider, ok := t.(einoToolProvider)
		if !ok {
			name := "unknown"
			if t != nil {
				name = t.Name()
			}
			return nil, fmt.Errorf("tool %q was not created by runtime.InferTool", name)
		}
		out = append(out, provider.einoTool())
	}
	return out, nil
}
