// Package scenario provides a YAML-driven scripted model used only by the
// test/eval harness (SPEC-0040 clarify C: no fixture recording/replay). It is
// never wired into production cmd/ai or the default AI_PROVIDER=mock path.
package scenario

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

type Usage struct {
	PromptTokens     int `yaml:"prompt_tokens"`
	CompletionTokens int `yaml:"completion_tokens"`
	TotalTokens      int `yaml:"total_tokens"`
}

type ToolCall struct {
	ID        string `yaml:"id"`
	Type      string `yaml:"type"`
	Name      string `yaml:"name"`
	Arguments string `yaml:"arguments"`
	Index     *int   `yaml:"index"`
}

type Chunk struct {
	Role         string     `yaml:"role"`
	Content      string     `yaml:"content"`
	ToolCalls    []ToolCall `yaml:"tool_calls"`
	ResponseMeta *Usage     `yaml:"response_meta"`
}

type ExpectedMessage struct {
	Role      string     `yaml:"role"`
	Content   string     `yaml:"content"`
	ToolName  string     `yaml:"tool_name"`
	ToolCalls []ToolCall `yaml:"tool_calls"`
}

type Expect struct {
	Messages      []ExpectedMessage `yaml:"messages"`
	ErrorContains string            `yaml:"error_contains"`
}

type Scenario struct {
	Name        string  `yaml:"name"`
	Description string  `yaml:"description"`
	Chunks      []Chunk `yaml:"chunks"`
	StreamError string  `yaml:"stream_error"`
	Expect      Expect  `yaml:"expect"`
}

// LoadDir loads all *.yaml/*.yml scenarios in dir sorted by filename.
func LoadDir(dir string) ([]Scenario, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(e.Name(), ".yaml") || strings.HasSuffix(e.Name(), ".yml") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	out := make([]Scenario, 0, len(names))
	for _, n := range names {
		sc, err := LoadFile(filepath.Join(dir, n))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		out = append(out, sc)
	}
	return out, nil
}

// Model is a scripted Eino model. It is exported only for runtime/test harness
// usage and conforms to the same ChatModel interface used by ADK.
type Model struct {
	sc    Scenario
	tools []*schema.ToolInfo
}

func (s Scenario) NewModel() *Model { return &Model{sc: s} }

func (m *Model) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	clone := *m
	clone.tools = tools
	return &clone, nil
}

func (m *Model) Generate(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	stream, err := m.Stream(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	var last *schema.Message
	for {
		msg, recvErr := stream.Recv()
		if recvErr == io.EOF {
			break
		}
		if recvErr != nil {
			return nil, recvErr
		}
		if msg != nil {
			last = msg
		}
	}
	if last == nil {
		return &schema.Message{Role: schema.Assistant}, nil
	}
	return last, nil
}

func (m *Model) Stream(ctx context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	chunks := make([]*schema.Message, 0, len(m.sc.Chunks))
	for _, c := range m.sc.Chunks {
		msg := &schema.Message{Role: schema.RoleType(c.Role), Content: c.Content}
		if msg.Role == "" {
			msg.Role = schema.Assistant
		}
		for _, tc := range c.ToolCalls {
			msg.ToolCalls = append(msg.ToolCalls, schema.ToolCall{
				ID: tc.ID, Type: tc.Type, Index: tc.Index,
				Function: schema.FunctionCall{Name: tc.Name, Arguments: tc.Arguments},
			})
		}
		if c.ResponseMeta != nil {
			msg.ResponseMeta = &schema.ResponseMeta{Usage: &schema.TokenUsage{
				PromptTokens:     c.ResponseMeta.PromptTokens,
				CompletionTokens: c.ResponseMeta.CompletionTokens,
				TotalTokens:      c.ResponseMeta.TotalTokens,
			}}
		}
		chunks = append(chunks, msg)
	}
	if m.sc.StreamError == "" {
		return schema.StreamReaderFromArray(chunks), nil
	}
	// Simulate a mid-stream error after the scripted chunks: deliver chunks then
	// the error so stream-break handling can be asserted.
	out, writer := schema.Pipe[*schema.Message](len(chunks) + 1)
	go func() {
		defer writer.Close()
		for _, c := range chunks {
			select {
			case <-ctx.Done():
				return
			default:
			}
			if writer.Send(c, nil) {
				return
			}
		}
		writer.Send(nil, fmt.Errorf("%s", m.sc.StreamError))
	}()
	return out, nil
}

// Check compares normalized runtime output (schema messages) and any error with
// the scenario's expectations; it returns a descriptive error on the first
// mismatch. The caller must have applied the runtime's stream normalization.
func (s Scenario) Check(msgs []*schema.Message, gotErr error) error {
	if s.Expect.ErrorContains != "" {
		if gotErr == nil {
			return fmt.Errorf("expected error containing %q, got nil", s.Expect.ErrorContains)
		}
		if !strings.Contains(gotErr.Error(), s.Expect.ErrorContains) {
			return fmt.Errorf("error %q does not contain %q", gotErr.Error(), s.Expect.ErrorContains)
		}
	} else if gotErr != nil {
		return fmt.Errorf("unexpected error: %w", gotErr)
	}
	if len(s.Expect.Messages) != len(msgs) {
		return fmt.Errorf("message count = %d, want %d", len(msgs), len(s.Expect.Messages))
	}
	for i, want := range s.Expect.Messages {
		got := msgs[i]
		if string(got.Role) != want.Role || got.Content != want.Content || got.ToolName != want.ToolName {
			return fmt.Errorf("message %d = role=%q content=%q tool=%q, want role=%q content=%q tool=%q", i, got.Role, got.Content, got.ToolName, want.Role, want.Content, want.ToolName)
		}
		if len(got.ToolCalls) != len(want.ToolCalls) {
			return fmt.Errorf("message %d tool call count = %d, want %d", i, len(got.ToolCalls), len(want.ToolCalls))
		}
		for j, w := range want.ToolCalls {
			g := got.ToolCalls[j]
			idxOK := (g.Index == nil && w.Index == nil) || (g.Index != nil && w.Index != nil && *g.Index == *w.Index)
			if g.ID != w.ID || g.Type != w.Type || g.Function.Name != w.Name || g.Function.Arguments != w.Arguments || !idxOK {
				return fmt.Errorf("message %d tool call %d = %+v, want %+v", i, j, g, w)
			}
		}
	}
	return nil
}
