package runtime

import (
	"io"

	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// toSchemaMessages converts neutral service messages into the Eino schema used
// inside the adapter boundary.
func toSchemaMessages(in []*contract.Message) []*schema.Message {
	out := make([]*schema.Message, 0, len(in))
	for _, m := range in {
		if m == nil {
			continue
		}
		sm := &schema.Message{
			Role: schema.RoleType(m.Role), Content: m.Content,
			ToolCallID: m.ToolCallID, ToolName: m.ToolName,
		}
		if len(m.ToolCalls) > 0 {
			sm.ToolCalls = make([]schema.ToolCall, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				sm.ToolCalls = append(sm.ToolCalls, schema.ToolCall{
					ID: tc.ID, Type: tc.Type, Index: tc.Index,
					Function: schema.FunctionCall{Name: tc.Function.Name, Arguments: tc.Function.Arguments},
				})
			}
		}
		if m.ResponseMeta != nil {
			sm.ResponseMeta = &schema.ResponseMeta{}
			if m.ResponseMeta.Usage != nil {
				sm.ResponseMeta.Usage = &schema.TokenUsage{
					PromptTokens:     m.ResponseMeta.Usage.PromptTokens,
					CompletionTokens: m.ResponseMeta.Usage.CompletionTokens,
					TotalTokens:      m.ResponseMeta.Usage.TotalTokens,
				}
			}
		}
		out = append(out, sm)
	}
	return out
}

func fromSchemaMessage(m *schema.Message) *contract.Message {
	if m == nil {
		return nil
	}
	out := &contract.Message{
		Role: contract.Role(m.Role), Content: m.Content,
		ToolCallID: m.ToolCallID, ToolName: m.ToolName,
	}
	// Attribution rides schema.Message.Extra (framework-internal carrier,
	// never the wire); unknown keys are ignored.
	if v, ok := m.Extra["agent"].(string); ok {
		out.Agent = v
	}
	if len(m.ToolCalls) > 0 {
		out.ToolCalls = make([]contract.ToolCall, 0, len(m.ToolCalls))
		for _, tc := range m.ToolCalls {
			out.ToolCalls = append(out.ToolCalls, contract.ToolCall{
				ID: tc.ID, Type: tc.Type, Index: tc.Index,
				Function: contract.FunctionCall{Name: tc.Function.Name, Arguments: tc.Function.Arguments},
			})
		}
	}
	if m.ResponseMeta != nil {
		out.ResponseMeta = &contract.ResponseMeta{}
		if m.ResponseMeta.Usage != nil {
			out.ResponseMeta.Usage = &contract.Usage{
				PromptTokens:     m.ResponseMeta.Usage.PromptTokens,
				CompletionTokens: m.ResponseMeta.Usage.CompletionTokens,
				TotalTokens:      m.ResponseMeta.Usage.TotalTokens,
			}
		}
	}
	return out
}

type neutralStream struct {
	inner *schema.StreamReader[*schema.Message]
}

func (s *neutralStream) Recv() (*contract.Message, error) {
	m, err := s.inner.Recv()
	if err != nil {
		if err == io.EOF {
			return nil, io.EOF
		}
		return nil, err
	}
	return fromSchemaMessage(m), nil
}

func (s *neutralStream) Close() error {
	s.inner.Close()
	return nil
}
