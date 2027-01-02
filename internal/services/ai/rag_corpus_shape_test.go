package ai

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestRAGCorpusShape (SPEC-0048 T002): structural guard for the regression
// corpus (schema per data-model §4 / contracts §1). Shape only — live hit
// measurement runs via cmd/ai-rag-eval -cases in the gate rounds.
func TestRAGCorpusShape(t *testing.T) {
	raw, err := os.ReadFile("../../../deploy/eval/rag-pipeline-cases.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []struct {
			ID          string   `yaml:"id"`
			Tier        string   `yaml:"tier"`
			Surface     string   `yaml:"surface"`
			Query       string   `yaml:"query"`
			ExpectedAny []string `yaml:"expected_any"`
		} `yaml:"cases"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	base := 0
	for _, c := range doc.Cases {
		if c.ID == "" || seen[c.ID] {
			t.Fatalf("bad/duplicate id %q", c.ID)
		}
		seen[c.ID] = true
		if c.Tier == "base" {
			base++
		}
		if strings.TrimSpace(c.Query) == "" || len(c.ExpectedAny) == 0 {
			t.Fatalf("case %s lacks query or expectations", c.ID)
		}
		if c.Surface != "customer" && c.Surface != "admin" {
			t.Fatalf("case %s bad surface %q", c.ID, c.Surface)
		}
	}
	if len(doc.Cases) < 20 || base < 16 {
		t.Fatalf("corpus too small: total=%d base=%d (want >=20/>=16)", len(doc.Cases), base)
	}
	if !strings.Contains(string(raw), "frozen-before-delta") {
		t.Fatal("frozen-before-delta header missing (R-4 immutability contract)")
	}
}
