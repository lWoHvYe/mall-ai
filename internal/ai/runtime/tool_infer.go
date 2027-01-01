package runtime

import (
	"context"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// inferredTool wraps an Eino inferred tool behind the neutral contract.Tool
// surface. The Eino tool stays unexported inside the runtime boundary.
type inferredTool struct {
	inner tool.InvokableTool
	name  string
}

func (t *inferredTool) Name() string { return t.name }

func (t *inferredTool) Invoke(ctx context.Context, argumentsJSON string) (string, error) {
	return t.inner.InvokableRun(ctx, argumentsJSON)
}

func (t *inferredTool) einoTool() tool.BaseTool { return t.inner }

// InferTool mirrors Eino's schema inference while returning a neutral Tool.
func InferTool[T, D any](name, description string, fn utils.InvokeFunc[T, D]) (contract.Tool, error) {
	it, err := utils.InferTool(name, description, fn)
	if err != nil {
		return nil, err
	}
	return &inferredTool{inner: it, name: name}, nil
}
