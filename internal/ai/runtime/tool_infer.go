package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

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

// Spec exposes the inferred tool descriptor through neutral types. The Eino
// parameter schema is converted to a JSON schema only at this boundary.
func (t *inferredTool) Spec(ctx context.Context) (contract.ToolSpec, error) {
	info, err := t.inner.Info(ctx)
	if err != nil {
		return contract.ToolSpec{}, err
	}
	spec := contract.ToolSpec{Name: info.Name, Description: info.Desc, Metadata: info.Extra}
	if info.ParamsOneOf != nil {
		js, err := info.ParamsOneOf.ToJSONSchema()
		if err != nil {
			return contract.ToolSpec{}, fmt.Errorf("tool %q parameters schema: %w", t.name, err)
		}
		raw, err := json.Marshal(js)
		if err != nil {
			return contract.ToolSpec{}, fmt.Errorf("tool %q parameters schema JSON: %w", t.name, err)
		}
		spec.ParametersSchema = json.RawMessage(raw)
	}
	return spec, nil
}

func (t *inferredTool) Invoke(ctx context.Context, argumentsJSON string) (contract.ToolResult, error) {
	raw, err := t.inner.InvokableRun(ctx, argumentsJSON)
	if err != nil {
		class := contract.ToolErrorInternal
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			class = contract.ToolErrorTimeout
		case errors.Is(err, context.Canceled):
			class = contract.ToolErrorCanceled
		}
		return contract.ToolResult{ErrorClass: class}, err
	}
	return contract.ToolResult{Content: raw}, nil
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
