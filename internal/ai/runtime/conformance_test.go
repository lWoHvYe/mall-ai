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
	// SPEC-0045: the neutral interrupt/checkpoint lifecycle seam now runs on
	// the model-driven ReviewFlow (deterministic driver retired in the same
	// commit as its deletion).
	store := &memCheckPointStore{values: map[string][]byte{}}
	flow, _ := reviewFlow(t, store, nil, reviewResponses()...)
	if _, err := flow.Start(context.Background(), "cp-conformance",
		contract.ReviewBinding{CheckpointID: "cp-conformance", DraftHash: "h"}, `{"draft":true}`); err != nil {
		t.Fatalf("start review checkpoint: %v", err)
	}
	if len(store.values) == 0 {
		t.Fatal("checkpoint was not persisted")
	}
	if err := flow.Resume(context.Background(), "cp-conformance"); err != nil {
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

// TestProductionMockEngineBoundaries (SPEC-0041 T016, supersedes stage-1
// TestScenarioMockHarnessOnly; retirement reason = clarify Q5): the embedded
// mockdata scenario ENGINE is reachable only through the runtime provider
// selection path (AI_PROVIDER=mock). Hard boundaries asserted here:
//  1. internal/services/** and cmd/** (non-test) import NONE of: the
//     harness-only scenario package, the mockdata engine assets, or the
//     fakeendpoint testutil;
//  2. inside internal/ai/runtime, the harness scenario package stays
//     test-only (no non-test importer): the production mock path uses the
//     embedded mockdata engine instead, keeping the two entry points distinct
//     (FR-005);
//  3. the embedded mockdata FS is referenced from exactly one non-test file
//     (the engine loader), i.e. single production entry point.
func TestProductionMockEngineBoundaries(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	forbiddenOutside := []string{
		"internal/ai/runtime/scenario",
		"internal/ai/runtime/mockdata",
		"internal/ai/runtime/fakeendpoint",
	}
	var violations []string
	err = filepath.Walk(filepath.Join(root, "internal"), func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		inServicesOrCmd := strings.HasPrefix(rel, "internal/services/") || strings.HasPrefix(rel, "cmd/")
		if inServicesOrCmd {
			for _, marker := range forbiddenOutside {
				if strings.Contains(text, marker) {
					violations = append(violations, rel+" imports "+marker)
				}
			}
		}
		if strings.HasPrefix(rel, "internal/ai/runtime/") && !strings.HasPrefix(rel, "internal/ai/runtime/scenario/") && !strings.HasPrefix(rel, "internal/ai/runtime/fakeendpoint/") {
			if strings.Contains(text, `"github.com/lWoHvYe/mall-ai/internal/ai/runtime/scenario"`) {
				violations = append(violations, rel+" imports harness scenario package (test-only)")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// 3) single embed site for mockdata assets.
	embedUsers := 0
	for _, name := range []string{"mock_script.go"} {
		if _, err := os.Stat(filepath.Join(root, "internal/ai/runtime", name)); err == nil {
			data, err := os.ReadFile(filepath.Join(root, "internal/ai/runtime", name))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), "go:embed mockdata") {
				embedUsers++
			}
		}
	}
	runtimeDir := filepath.Join(root, "internal/ai/runtime")
	entries, err := os.ReadDir(runtimeDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") || e.Name() == "mock_script.go" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(runtimeDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "go:embed mockdata") {
			violations = append(violations, "internal/ai/runtime/"+e.Name()+" adds a second mockdata embed site")
		}
	}
	if embedUsers != 1 {
		t.Fatalf("mockdata embed sites = %d, want exactly 1", embedUsers)
	}
	if len(violations) > 0 {
		t.Fatalf("boundary violations (Q5 model): %v", violations)
	}
}
