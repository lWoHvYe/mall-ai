package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRuntimeBoundary enforces SPEC-0040 FR-002: only internal/ai/runtime/**
// may import Eino/ADK; the neutral contract package must stay Eino-free.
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
			violations = append(violations, rel)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(violations) > 0 {
		t.Fatalf("Eino/ADK imports outside internal/ai/runtime/**: %v", violations)
	}
}
