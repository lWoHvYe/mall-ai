package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// legacyEinoImportAllowlist lists pre-existing service files that still import
// Eino during the stage-1 boundary migration. T003-T007 scaffold introduces the
// guard; T018-T020 removes every entry. The final state must have this map empty.
var legacyEinoImportAllowlist = map[string]bool{
	"internal/services/ai/adk_agent.go":                    true,
	"internal/services/ai/adk_hitl.go":                     true,
	"internal/services/ai/adk_hitl_test.go":                true,
	"internal/services/ai/agent.go":                        true,
	"internal/services/ai/agent_test.go":                   true,
	"internal/services/ai/cart_draft_tool.go":              true,
	"internal/services/ai/chat_context_test.go":            true,
	"internal/services/ai/chat_validation_test.go":         true,
	"internal/services/ai/eval_test.go":                    true,
	"internal/services/ai/preferences_integration_test.go": true,
	"internal/services/ai/provider.go":                     true,
	"internal/services/ai/provider_test.go":                true,
	"internal/services/ai/service.go":                      true,
	"internal/services/ai/service_test.go":                 true,
	"internal/services/ai/session.go":                      true,
	"internal/services/ai/tool_stream.go":                  true,
	"internal/services/ai/tools.go":                        true,
	"internal/services/ai/tools_test.go":                   true,
	"internal/services/ai/turn_action_integration_test.go": true,
	"internal/services/ai/turn_integration_test.go":        true,
}

func TestRuntimeBoundary(t *testing.T) {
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
			if info.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !strings.Contains(string(data), "github.com/cloudwego/eino") {
				return nil
			}
			if strings.HasPrefix(rel, "internal/ai/runtime/contract/") {
				violations = append(violations, rel+" (contract package must be Eino-free)")
				return nil
			}
			if strings.HasPrefix(rel, "internal/ai/runtime/") {
				return nil
			}
			if legacyEinoImportAllowlist[rel] {
				return nil
			}
			violations = append(violations, rel)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(violations) > 0 {
		t.Fatalf("Eino/ADK imports outside internal/ai/runtime/** (legacy allowlist remaining): %v", violations)
	}
}
