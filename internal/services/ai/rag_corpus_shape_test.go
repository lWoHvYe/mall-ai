package ai

import (
	"crypto/sha256"
	"encoding/hex"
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
	// C6 machine enforcement of the immutability contract: the base tier's id
	// SET is frozen here (22 ids). Additions must use tier=added-<date>.
	frozenBase := map[string]bool{
		"c-noise-commute": true, "c-student-budget": true, "c-flagship-photo": true,
		"c-thin-laptop": true, "c-4k-design": true, "c-sport-watch": true,
		"c-pourover-bean": true, "c-battery-life": true, "c-call-from-watch": true,
		"c-headband-anc": true, "c-lex-note12": true, "c-lex-air3": true,
		"c-usage-charge": true, "c-return-how": true, "c-invoice-fix": true,
		"c-cancel-undisp": true, "c-flashsale-limit": true, "c-delivery-sla": true,
		"c-pay-fail": true, "c-policy-lex": true, "c-address-change": true,
		"c-shengu-two": true,
	}
	gotBase := map[string]bool{}
	for _, c := range doc.Cases {
		if c.Tier == "base" {
			gotBase[c.ID] = true
			if !frozenBase[c.ID] {
				t.Fatalf("base-tier id %q not in frozen set (base entries are immutable; additions must use tier=added-<date>)", c.ID)
			}
		}
	}
	for id := range frozenBase {
		if !gotBase[id] {
			t.Fatalf("frozen base id %q missing (base entries cannot be deleted)", id)
		}
	}
	// D-D content-level pin (delta-review): serialize base entries and pin the
	// digest — editing base query/expectations turns red (full no-edit machinery).
	var sb strings.Builder
	for _, c := range doc.Cases {
		if c.Tier != "base" {
			continue
		}
		sb.WriteString(c.ID + "|" + c.Query + "|" + strings.Join(c.ExpectedAny, ",") + "\n")
	}
	sum := sha256.Sum256([]byte(sb.String()))
	got := hex.EncodeToString(sum[:])
	if os.Getenv("RAG_CORPUS_DIGEST") != "" {
		t.Logf("base digest: %s", got)
	}
	const want = "e846d0524b8ccf7ab658c6a5209373d7b411808a52045fc3cb44ec6874fe2a45"
	if got != want {
		t.Fatalf("base-tier content digest drift: got %s (base entries immutable; additions use tier=added-<date>)", got)
	}
}
