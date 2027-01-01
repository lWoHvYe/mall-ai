package contract

import (
	"context"
	"encoding/json"
)

// ToolSpec is the neutral tool descriptor. ParametersSchema carries the
// provider-facing JSON schema without exposing Eino's schema types.
type ToolSpec struct {
	Name             string
	Description      string
	ParametersSchema json.RawMessage
	Metadata         map[string]any
}

// ToolErrorClass classifies a tool failure without leaking provider-specific
// error types. The returned error remains the primary failure signal so the
// existing error mapping and fail-closed behavior are preserved.
type ToolErrorClass string

const (
	ToolErrorNone             ToolErrorClass = ""
	ToolErrorInvalidArguments ToolErrorClass = "invalid_arguments"
	ToolErrorTimeout          ToolErrorClass = "timeout"
	ToolErrorCanceled         ToolErrorClass = "canceled"
	ToolErrorInternal         ToolErrorClass = "internal"
)

// ToolResult is the neutral tool result wrapper. Structured and Metadata are
// optional; Content mirrors the existing string result returned to ADK.
type ToolResult struct {
	Content    string
	Structured any
	ErrorClass ToolErrorClass
	Metadata   map[string]any
}

// Tool is a neutral tool descriptor/handler used by service policy code.
// The Eino/ADK adapter is the only implementation that knows tool schema types.
type Tool interface {
	Name() string
	Spec(ctx context.Context) (ToolSpec, error)
	Invoke(ctx context.Context, argumentsJSON string) (ToolResult, error)
}
