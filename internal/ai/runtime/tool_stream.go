package runtime

import (
	"context"
	"errors"
	"io"
	"sort"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// toolAwareModel buffers one DeepSeek stream. DeepSeek emits cumulative
// messages, not deltas. SPEC-0041 v2 (T013) replays chunks live: assistant
// content is diffed against the previous cumulative prefix and forwarded per
// chunk (no full-aggregation first packet), while tool_call fragments are
// accumulated by Index and delivered as one merged assistant message at stream
// end so ADK dispatches complete calls. Provider errors surface on the live
// reader after the chunks already received (v2 error-terminal semantics).
type toolAwareModel struct {
	inner model.ToolCallingChatModel
}

func newToolAwareModel(inner model.ToolCallingChatModel) model.ToolCallingChatModel {
	return &toolAwareModel{inner: inner}
}

func (m *toolAwareModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	inner, err := m.inner.WithTools(tools)
	if err != nil {
		return nil, err
	}
	return &toolAwareModel{inner: inner}, nil
}

func (m *toolAwareModel) Generate(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	return m.inner.Generate(ctx, in, opts...)
}

func (m *toolAwareModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	inner, err := m.inner.Stream(ctx, in, opts...)
	if err != nil {
		return nil, err
	}
	out, writer := schema.Pipe[*schema.Message](8)
	go func() {
		defer writer.Close()
		defer inner.Close()
		pipeNormalize(inner, writer)
	}()
	return out, nil
}

// pipeNormalize is the shared cumulative->delta / tool-fragment merge
// pipeline (SPEC-0044 T011: reused by the WrapModel normalize handler so the
// legacy wrapper and the framework mount run ONE implementation).
func pipeNormalize(inner *schema.StreamReader[*schema.Message], writer *schema.StreamWriter[*schema.Message]) {
	previous := ""
	var fragments []*schema.Message
	var lastMeta *schema.ResponseMeta
	var last *schema.Message
	sentAny := false
	for {
		chunk, recvErr := inner.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			// v2: chunks already forwarded stay delivered; the error is the
			// terminal signal on the live reader.
			writer.Send(nil, recvErr)
			return
		}
		if chunk == nil {
			continue
		}
		last = chunk
		if len(chunk.ToolCalls) > 0 {
			fragments = append(fragments, chunk)
		}
		if chunk.ResponseMeta != nil {
			lastMeta = chunk.ResponseMeta
		}
		delta := ""
		if chunk.Content != "" {
			// Repair cumulative adapters (DeepSeek) and pass true deltas.
			delta = chunk.Content
			if strings.HasPrefix(chunk.Content, previous) {
				delta = strings.TrimPrefix(chunk.Content, previous)
			}
			previous = chunk.Content
		}
		if len(fragments) > 0 {
			// Tool round: content deltas stream live; usage/meta and merged
			// calls ride the final assistant message to avoid double counting.
			if delta != "" {
				if closed := writer.Send(&schema.Message{Role: schema.Assistant, Content: delta}, nil); closed {
					return
				}
				sentAny = true
			}
			continue
		}
		if delta != "" || chunk.ResponseMeta != nil {
			if closed := writer.Send(&schema.Message{
				Role: schema.Assistant, Content: delta, ResponseMeta: chunk.ResponseMeta,
			}, nil); closed {
				return
			}
			sentAny = true
		}
	}
	if len(fragments) > 0 {
		merged := mergeCumulativeChunks(fragments)
		// Content already streamed live; carry only calls + meta here.
		merged.Content = ""
		merged.ResponseMeta = lastMeta
		writer.Send(merged, nil)
		return
	}
	if !sentAny && last != nil {
		writer.Send(last, nil)
	}
}

// mergeCumulativeChunks keeps the last cumulative content but merges tool-call
// fragments by Index; DeepSeek sends id/name first and argument fragments later.
func mergeCumulativeChunks(chunks []*schema.Message) *schema.Message {
	last := chunks[len(chunks)-1]
	out := &schema.Message{Role: schema.Assistant, Content: last.Content, ResponseMeta: last.ResponseMeta}
	byIndex := map[int]*schema.ToolCall{}
	for _, chunk := range chunks {
		for i := range chunk.ToolCalls {
			call := chunk.ToolCalls[i]
			key := i
			if call.Index != nil {
				key = *call.Index
			}
			merged := byIndex[key]
			if merged == nil {
				merged = &schema.ToolCall{Index: call.Index}
				byIndex[key] = merged
			}
			if call.ID != "" {
				merged.ID = call.ID
			}
			if call.Type != "" {
				merged.Type = call.Type
			}
			if call.Function.Name != "" {
				merged.Function.Name = call.Function.Name
			}
			merged.Function.Arguments += call.Function.Arguments
		}
	}
	keys := make([]int, 0, len(byIndex))
	for key := range byIndex {
		keys = append(keys, key)
	}
	sort.Ints(keys)
	for _, key := range keys {
		out.ToolCalls = append(out.ToolCalls, *byIndex[key])
	}
	return out
}
