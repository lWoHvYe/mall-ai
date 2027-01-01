package contract

import "context"

// Tool is a neutral tool descriptor/handler used by service policy code.
// The Eino/ADK adapter is the only implementation that knows tool schema types.
type Tool interface {
	Name() string
	Invoke(ctx context.Context, argumentsJSON string) (string, error)
}
