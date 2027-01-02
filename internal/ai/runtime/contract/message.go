// Package contract defines the neutral AI runtime vocabulary v0.
// It must never import Eino/ADK types (enforced by the runtime boundary test).
package contract

import (
	"context"
	"io"
)

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

type FunctionCall struct {
	Name      string
	Arguments string
}

type ToolCall struct {
	ID       string
	Type     string
	Function FunctionCall
	Index    *int
}

type Usage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

type ResponseMeta struct {
	Usage *Usage
}

type Message struct {
	Role       Role
	Content    string
	ToolCalls  []ToolCall
	ToolCallID string
	ToolName   string
	// Agent attributes the frame to its originating agent in the split
	// topology (SPEC-0046 Q2=A; empty = entry/unsplitted). OBSERVATION
	// ONLY — never an authorization input (AI-3).
	Agent        string
	ResponseMeta *ResponseMeta
}

type MessageOption func(*Message)

func WithToolName(name string) MessageOption {
	return func(m *Message) { m.ToolName = name }
}

// WithAgent stamps attribution on a neutral message (test builders/services).
func WithAgent(name string) MessageOption {
	return func(m *Message) { m.Agent = name }
}

func UserMessage(content string) *Message {
	return &Message{Role: RoleUser, Content: content}
}

func SystemMessage(content string) *Message {
	return &Message{Role: RoleSystem, Content: content}
}

func AssistantMessage(content string, toolCalls []ToolCall) *Message {
	return &Message{Role: RoleAssistant, Content: content, ToolCalls: toolCalls}
}

func ToolMessage(content, toolCallID string, opts ...MessageOption) *Message {
	m := &Message{Role: RoleTool, Content: content, ToolCallID: toolCallID}
	for _, opt := range opts {
		opt(m)
	}
	return m
}

// MessageStream is the neutral streaming surface consumed by product code.
type MessageStream interface {
	Recv() (*Message, error)
	Close() error
}

// Agent is the neutral streaming agent interface.
type Agent interface {
	Stream(ctx context.Context, input []*Message) (MessageStream, error)
}

type sliceStream struct {
	msgs []*Message
	idx  int
}

func (s *sliceStream) Recv() (*Message, error) {
	if s.idx >= len(s.msgs) {
		return nil, io.EOF
	}
	m := s.msgs[s.idx]
	s.idx++
	return m, nil
}

func (s *sliceStream) Close() error { return nil }

// StreamFromSlice builds a finite in-memory stream for tests/fakes.
func StreamFromSlice(msgs []*Message) MessageStream {
	return &sliceStream{msgs: append([]*Message(nil), msgs...)}
}
