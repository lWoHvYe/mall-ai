package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

type inferredEchoInput struct {
	Query string `json:"query"`
}

func TestInferredToolSpecAndNeutralResult(t *testing.T) {
	tl, err := InferTool("echo", "echo the query", func(_ context.Context, in inferredEchoInput) (string, error) {
		return in.Query, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	spec, err := tl.Spec(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if spec.Name != "echo" || spec.Description != "echo the query" || len(spec.ParametersSchema) == 0 {
		t.Fatalf("spec = %+v", spec)
	}
	if !json.Valid(spec.ParametersSchema) {
		t.Fatalf("schema is not valid JSON: %s", spec.ParametersSchema)
	}
	var schema map[string]any
	if err := json.Unmarshal(spec.ParametersSchema, &schema); err != nil {
		t.Fatal(err)
	}
	if schema["type"] != "object" {
		t.Fatalf("schema type = %v, want object", schema["type"])
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok || props["query"] == nil {
		t.Fatalf("schema properties = %+v", schema["properties"])
	}

	result, err := tl.Invoke(context.Background(), `{"query":"hello"}`)
	if err != nil {
		t.Fatal(err)
	}
	if result.Content != "hello" || result.ErrorClass != contract.ToolErrorNone {
		t.Fatalf("result = %+v", result)
	}
}

func TestInferredToolClassifiesContextErrors(t *testing.T) {
	for _, tc := range []struct {
		err   error
		class contract.ToolErrorClass
	}{
		{context.Canceled, contract.ToolErrorCanceled},
		{context.DeadlineExceeded, contract.ToolErrorTimeout},
		{errors.New("boom"), contract.ToolErrorInternal},
	} {
		cause := tc.err
		tl, err := InferTool("fail", "fail", func(context.Context, inferredEchoInput) (string, error) {
			return "", cause
		})
		if err != nil {
			t.Fatal(err)
		}
		result, runErr := tl.Invoke(context.Background(), `{"query":"x"}`)
		if !errors.Is(runErr, cause) {
			t.Fatalf("invoke error = %v, want %v", runErr, cause)
		}
		if result.ErrorClass != tc.class {
			t.Fatalf("class = %q, want %q", result.ErrorClass, tc.class)
		}
	}
}
