package runtime

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/scenario"
)

func TestConformanceScenarios(t *testing.T) {
	scenarios, err := scenario.LoadDir("scenario/testdata")
	if err != nil {
		t.Fatal(err)
	}
	if len(scenarios) == 0 {
		t.Fatal("no scenario files loaded")
	}
	for _, sc := range scenarios {
		t.Run(sc.Name, func(t *testing.T) {
			cm := newToolAwareModel(sc.NewModel())
			stream, err := cm.Stream(context.Background(), []*schema.Message{{Role: schema.User, Content: "conformance"}})
			var msgs []*schema.Message
			if err == nil {
				for {
					msg, recvErr := stream.Recv()
					if errors.Is(recvErr, io.EOF) {
						break
					}
					if recvErr != nil {
						err = recvErr
						break
					}
					if msg != nil {
						msgs = append(msgs, msg)
					}
				}
				stream.Close()
			}
			if checkErr := sc.Check(msgs, err); checkErr != nil {
				t.Fatalf("scenario %s failed: %v", sc.Name, checkErr)
			}
		})
	}
}

type echoInput struct {
	Query string `json:"query"`
}

// TestConformanceUnknownTool verifies the ADK boundary fails closed on an
// unknown tool name through the scripted model.
func TestConformanceUnknownTool(t *testing.T) {
	sc := scenario.Scenario{
		Name:   "unknown-tool",
		Chunks: []scenario.Chunk{{Role: "assistant", ToolCalls: []scenario.ToolCall{{ID: "call-1", Type: "function", Name: "missing_tool", Arguments: `{}`, Index: intPtr(0)}}}},
	}
	echoTool, err := InferTool("echo", "echo", func(ctx context.Context, in echoInput) (string, error) { return in.Query, nil })
	if err != nil {
		t.Fatal(err)
	}
	agent, err := newAgentWithModel(context.Background(), AgentConfig{
		Name: "conformance", Description: "conformance", Instruction: "test", MaxIterations: 2, Tools: []contract.Tool{echoTool},
	}, sc.NewModel())
	if err != nil {
		t.Fatal(err)
	}
	stream, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage("hi")})
	if err == nil {
		for {
			_, recvErr := stream.Recv()
			if recvErr != nil {
				err = recvErr
				break
			}
		}
		stream.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "unknown tool") {
		t.Fatalf("expected unknown tool failure, got %v", err)
	}
}

// TestConformanceMaxIterations verifies MaxIterations escape is bounded and
// surfaces an error rather than looping indefinitely.
func TestConformanceMaxIterations(t *testing.T) {
	sc := scenario.Scenario{
		Name:   "max-iterations",
		Chunks: []scenario.Chunk{{Role: "assistant", ToolCalls: []scenario.ToolCall{{ID: "call-1", Type: "function", Name: "echo", Arguments: `{"query":"x"}`, Index: intPtr(0)}}}},
	}
	echoTool, err := InferTool("echo", "echo", func(ctx context.Context, in echoInput) (string, error) { return in.Query, nil })
	if err != nil {
		t.Fatal(err)
	}
	agent, err := newAgentWithModel(context.Background(), AgentConfig{
		Name: "conformance", Description: "conformance", Instruction: "test", MaxIterations: 2, Tools: []contract.Tool{echoTool},
	}, sc.NewModel())
	if err != nil {
		t.Fatal(err)
	}
	stream, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage("hi")})
	if err == nil {
		for {
			_, recvErr := stream.Recv()
			if recvErr != nil {
				err = recvErr
				break
			}
		}
		stream.Close()
	}
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "max") {
		t.Fatalf("expected max iterations failure, got %v", err)
	}
}

// TestConformanceInterruptCheckpoint verifies the runtime exposes the existing
// deterministic interrupt/checkpoint lifecycle through the neutral store seam.
func TestConformanceInterruptCheckpoint(t *testing.T) {
	store := &memCheckPointStore{values: map[string][]byte{}}
	if err := StartReviewCheckpoint(context.Background(), "cp-conformance", []byte(`{"draft":true}`), store); err != nil {
		t.Fatalf("start review checkpoint: %v", err)
	}
	if len(store.values) == 0 {
		t.Fatal("checkpoint was not persisted")
	}
	if err := ResumeReviewCheckpoint(context.Background(), "cp-conformance", store); err != nil {
		t.Fatalf("resume review checkpoint: %v", err)
	}
}

func TestConformanceEchoToolCompiles(t *testing.T) {
	// Keep the synthetic tool signature exercised under the same InferTool
	// generic wrapper used by production tools.
	_, err := utils.InferTool("echo", "echo", func(ctx context.Context, in echoInput) (string, error) { return in.Query, nil })
	if err != nil {
		t.Fatal(err)
	}
	_ = schema.UserMessage("noop")
}

func intPtr(i int) *int { return &i }

// TestScenarioMockHarnessOnly ensures the scripted scenario package is not
// imported by production (non-test) code, including cmd/ai and service wiring.
func TestScenarioMockHarnessOnly(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var violations []string
	for _, base := range []string{"internal", "cmd"} {
		err := filepath.Walk(filepath.Join(root, base), func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if strings.Contains(string(data), "internal/ai/runtime/scenario") {
				rel, _ := filepath.Rel(root, path)
				violations = append(violations, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(violations) > 0 {
		t.Fatalf("scenario mock imported by production code: %v", violations)
	}
}
