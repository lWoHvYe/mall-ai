// Package fakeendpoint provides a reusable fake OpenAI-compatible
// chat.completions endpoint built on httptest. It serves scripted SSE chunk
// shapes (delta fragments, tool_call fragments with parallel indexes,
// finish_reason, usage chunks, HTTP error bodies, mid-stream breaks) so
// baseline and conformance tests can measure the real runtime stack without
// live credentials (SPEC-0041 clarify Q1/Q2, §12-4 A).
//
// It is a test utility: production code must not import it. Byte output for a
// given Script is deterministic — ids and created timestamps derive from the
// fixed base time and request/chunk counters, never from the wall clock.
package fakeendpoint

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

// baseCreated is the fixed epoch used for every "created" field so repeated
// runs of the same script produce identical bytes.
const baseCreated = 1735689600 // 2025-01-01T00:00:00Z

// Usage mirrors the OpenAI usage object attached to the final chunk when
// stream_options.include_usage is used (DeepSeek emits it with finish_reason).
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ToolCallDelta is one tool-call SSE fragment in OpenAI chunk shape: the
// fragment carrying ID/Name typically comes first, arguments follow as
// ArgsDelta pieces sharing Index.
type ToolCallDelta struct {
	Index     int
	ID        string
	Type      string
	Name      string
	ArgsDelta string
}

// Chunk is one assistant delta fragment for a streaming response.
type Chunk struct {
	// Delay is slept before the chunk is written, to spread chunks over time
	// for latency measurement.
	Delay time.Duration
	// Role is written into delta.role when non-empty (first chunk normally).
	Role string
	// Content is delta.content.
	Content string
	// ToolCall, when set, is delta.tool_calls[0] for this chunk.
	ToolCall *ToolCallDelta
	// Finish is the finish_reason carried by this chunk ("stop", "tool_calls").
	Finish string
	// Usage attaches a usage object to this chunk.
	Usage *Usage
	// ErrorJSON writes a raw mid-stream `data: {...}` error payload
	// (provider error-event shape) instead of a normal chunk object.
	ErrorJSON string
}

// Response is one scripted /chat/completions reply.
type Response struct {
	// Streaming selects SSE chunk playback; otherwise a single
	// chat.completion JSON body is returned.
	Streaming bool
	// Chunks is the SSE script (streaming only). The [DONE] sentinel is
	// appended automatically unless BreakAfter truncates the stream.
	Chunks []Chunk
	// BreakAfter, when >0 and < len(Chunks), writes that many chunks, flushes,
	// then destroys the connection (no terminating chunk, no [DONE]): the raw
	// "connection closed mid-stream" shape. Use BreakNoChunks to break before
	// any chunk; BreakAfter == 0 means no break.
	BreakAfter int
	// BreakNoChunks, when true, closes the connection before writing anything
	// after the SSE headers.
	BreakNoChunks bool
	// RawData, when set, replays the given SSE data payloads verbatim (one
	// `data: <payload>` frame each, flushed; append "[DONE]" explicitly as
	// recorded). Lets fixture recordings replay byte-exact shapes.
	RawData []string
	// RawBreak, with RawData, destroys the connection after the last recorded
	// frame (replays a broken-stream fixture shape).
	RawBreak bool
	// Non-streaming payload fields (Streaming == false).
	Content   string
	ToolCalls []ToolCallDelta
	Finish    string
	Usage     *Usage
	// HTTPStatus, when non-zero, answers with this status and an OpenAI-style
	// error body (content-type application/json) instead of a completion.
	HTTPStatus int
	// HTTPErrorMessage customizes the error body message.
	HTTPErrorMessage string
	// Headers are extra response headers (for example Retry-After).
	Headers map[string]string
}

// Script is the full fake endpoint program. Responses are consumed in order,
// cyclically, one per request.
type Server struct {
	http *httptest.Server

	mu        sync.Mutex
	model     string
	responses []Response
	requests  []Request
	breaks    []time.Time
}

// Request records one observed HTTP call for assertions on determinism and
// adapter behavior.
type Request struct {
	Path          string
	Method        string
	Authorization string
	Model         string
	Stream        bool
	ChunksWritten int
	// Body is the raw JSON request body (SPEC-0045: framing/observability
	// assertions need the exact model input at the wire boundary).
	Body   string
	Broken bool
}

// New starts a fake endpoint serving script. The caller must Close it.
// Model defaults to "deepseek-chat" when empty.
func New(model string, responses ...Response) *Server {
	if model == "" {
		model = "deepseek-chat"
	}
	s := &Server{model: model, responses: responses}
	s.http = httptest.NewServer(http.HandlerFunc(s.handle))
	return s
}

// URL is the base URL to pass as ProviderConfig.BaseURL.
func (s *Server) URL() string { return s.http.URL }

// Close shuts the test server down.
func (s *Server) Close() { s.http.Close() }

// Requests returns a snapshot of the observed requests.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// LastBreakAt returns the wall-clock time the most recent mid-stream break
// destroyed the connection (client and server run in one process, so this is
// directly comparable with timestamps taken on the receiving side).
func (s *Server) LastBreakAt() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.breaks) == 0 {
		return time.Time{}
	}
	return s.breaks[len(s.breaks)-1]
}

// ResetRequests clears recorded requests/breaks (for a fresh measurement pass
// against the same server).
func (s *Server) ResetRequests() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = nil
	s.breaks = nil
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, "chat/completions") {
		http.NotFound(w, r)
		return
	}
	var in struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
	}
	rawBody, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(rawBody, &in)

	s.mu.Lock()
	if len(s.responses) == 0 {
		s.mu.Unlock()
		http.Error(w, "fakeendpoint: empty script", http.StatusInternalServerError)
		return
	}
	idx := len(s.requests) % len(s.responses)
	resp := s.responses[idx]
	rec := Request{
		Path:          r.URL.Path,
		Body:          string(rawBody),
		Method:        r.Method,
		Authorization: r.Header.Get("Authorization"),
		Model:         in.Model,
		Stream:        in.Stream,
	}
	s.requests = append(s.requests, rec)
	s.mu.Unlock()

	for k, v := range resp.Headers {
		w.Header().Set(k, v)
	}
	if resp.HTTPStatus != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.HTTPStatus)
		msg := resp.HTTPErrorMessage
		if msg == "" {
			msg = fmt.Sprintf("fake endpoint error %d", resp.HTTPStatus)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{"message": msg, "type": "server_error", "code": resp.HTTPStatus},
		})
		return
	}
	if !resp.Streaming || !in.Stream {
		// Non-stream client honesty: aggregate the SSE script into a single
		// chat.completion (SPEC-0045: adk.Runner dispatches Generate when the
		// graph node is non-streaming).
		out := resp
		if resp.Streaming {
			out = aggregateChunks(resp)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.completionBody(idx, out))
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)

	write := func(payload string) error {
		if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
			return err
		}
		if flusher != nil {
			flusher.Flush()
		}
		return nil
	}

	if len(resp.RawData) > 0 {
		for _, line := range resp.RawData {
			if err := write(line); err != nil {
				s.recordBreak(0)
				return
			}
		}
		if resp.RawBreak {
			s.recordBreak(len(resp.RawData))
			s.destroy(w)
		}
		return
	}
	breakAt := -1
	if resp.BreakAfter > 0 && resp.BreakAfter < len(resp.Chunks) {
		breakAt = resp.BreakAfter
	}
	if resp.BreakNoChunks {
		breakAt = 0
	}
	n := len(resp.Chunks)
	if breakAt >= 0 {
		n = breakAt
	}
	written := 0
	for i := 0; i < n; i++ {
		c := resp.Chunks[i]
		if c.Delay > 0 {
			time.Sleep(c.Delay)
		}
		if err := write(s.chunkPayload(idx, i, in.Model, c)); err != nil {
			s.recordBreak(written)
			return
		}
		written++
	}
	if resp.BreakNoChunks || breakAt >= 0 {
		s.recordBreak(written)
		s.destroy(w)
		return
	}
	_ = write("[DONE]")
}

func (s *Server) recordBreak(written int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.requests) > 0 {
		last := &s.requests[len(s.requests)-1]
		last.Broken = true
		last.ChunksWritten = written
	}
	s.breaks = append(s.breaks, time.Now())
}

// destroy force-closes the underlying connection so the client observes an
// abrupt end (no terminating chunk, no [DONE]).
func (s *Server) destroy(w http.ResponseWriter) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		return
	}
	conn, _, err := hj.Hijack()
	if err == nil && conn != nil {
		_ = conn.Close()
	}
}

// aggregateChunks collapses a streaming script into the single-message shape.
func aggregateChunks(resp Response) Response {
	var content strings.Builder
	var order []int
	merged := map[int]ToolCallDelta{}
	var usage *Usage
	finish := ""
	for _, c := range resp.Chunks {
		content.WriteString(c.Content)
		if c.ToolCall != nil {
			cur := ToolCallDelta{Index: c.ToolCall.Index, ID: c.ToolCall.ID, Type: c.ToolCall.Type, Name: c.ToolCall.Name, ArgsDelta: c.ToolCall.ArgsDelta}
			if prev, ok := merged[c.ToolCall.Index]; ok {
				cur.ArgsDelta = prev.ArgsDelta + cur.ArgsDelta
				if cur.ID == "" {
					cur.ID = prev.ID
				}
				if cur.Type == "" {
					cur.Type = prev.Type
				}
				if cur.Name == "" {
					cur.Name = prev.Name
				}
			} else {
				order = append(order, c.ToolCall.Index)
			}
			merged[c.ToolCall.Index] = cur
		}
		if c.Finish != "" {
			finish = c.Finish
		}
		if c.Usage != nil {
			usage = c.Usage
		}
	}
	var calls []ToolCallDelta
	for _, i := range order {
		calls = append(calls, merged[i])
	}
	return Response{ToolCalls: calls, Content: content.String(), Finish: finish, Usage: usage}
}

func (s *Server) completionBody(reqIdx int, resp Response) map[string]any {
	var calls []any
	for _, tc := range resp.ToolCalls {
		calls = append(calls, map[string]any{
			"id":   fallback(tc.ID, fmt.Sprintf("call-fake-%d-0", reqIdx)),
			"type": fallback(tc.Type, "function"),
			"function": map[string]any{
				"name":      tc.Name,
				"arguments": tc.ArgsDelta,
			},
		})
	}
	message := map[string]any{"role": "assistant", "content": resp.Content}
	if len(calls) > 0 {
		message["tool_calls"] = calls
	}
	finish := fallback(resp.Finish, "stop")
	if len(calls) > 0 && resp.Finish == "" {
		finish = "tool_calls"
	}
	body := map[string]any{
		"id":      fmt.Sprintf("chatcmpl-fake-%03d", reqIdx),
		"object":  "chat.completion",
		"created": baseCreated + reqIdx,
		"model":   s.model,
		"choices": []any{map[string]any{
			"index":         0,
			"message":       message,
			"finish_reason": finish,
		}},
	}
	if resp.Usage != nil {
		body["usage"] = resp.Usage
	}
	return body
}

func (s *Server) chunkPayload(reqIdx, chunkIdx int, reqModel string, c Chunk) string {
	if c.ErrorJSON != "" {
		return c.ErrorJSON
	}
	delta := map[string]any{}
	if c.Role != "" {
		delta["role"] = c.Role
	}
	if c.Content != "" {
		delta["content"] = c.Content
	} else if c.ToolCall == nil && c.Finish == "" {
		delta["content"] = ""
	}
	if c.ToolCall != nil {
		fn := map[string]any{"arguments": c.ToolCall.ArgsDelta}
		if c.ToolCall.Name != "" {
			fn["name"] = c.ToolCall.Name
		}
		frag := map[string]any{
			"index":    c.ToolCall.Index,
			"function": fn,
		}
		if c.ToolCall.ID != "" {
			frag["id"] = c.ToolCall.ID
		}
		if c.ToolCall.Type != "" {
			frag["type"] = c.ToolCall.Type
		}
		delta["tool_calls"] = []any{frag}
	}
	chunk := map[string]any{
		"id":      fmt.Sprintf("chatcmpl-fake-%03d-%03d", reqIdx, chunkIdx),
		"object":  "chat.completion.chunk",
		"created": baseCreated + reqIdx,
		"model":   fallbackReqModel(reqModel, s.model),
		"choices": []any{map[string]any{
			"index":         0,
			"delta":         delta,
			"finish_reason": finishOrNull(c.Finish),
		}},
	}
	if c.Usage != nil {
		chunk["usage"] = c.Usage
	}
	raw, err := json.Marshal(chunk)
	if err != nil {
		return `{"error":"fakeendpoint marshal failure"}`
	}
	return string(raw)
}

func fallbackReqModel(reqModel, fallback string) string {
	if reqModel != "" {
		return reqModel
	}
	return fallback
}

func fallback(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func finishOrNull(f string) any {
	if f == "" {
		return nil
	}
	return f
}
