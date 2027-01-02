package ai

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// TestRAGGoldenGenerate (T009a harness, SPEC-0048): captures per-query top-5
// doc ids from the CURRENT (pre-migration) pipeline with the deterministic
// hash embedder + fakeCatalog on the test Redis. Run ONCE with
// RAG_GOLDEN_WRITE=1; the committed golden pins P2 parity for the
// eino-abstracted engine (R-5/C4). Normal suite runs never overwrite the
// gate they measure (explicit env only). Consumed as SET reference only
// (contracts §4 tiering; parity wire test = TestRAGPipelineWireSanity).
func TestRAGGoldenGenerate(t *testing.T) {
	if os.Getenv("RAG_GOLDEN_WRITE") == "" {
		t.Skip("golden capture is an explicit maintenance action (RAG_GOLDEN_WRITE=1)")
	}
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("TEST_REDIS_ADDR required")
	}
	raw, err := os.ReadFile("../../../deploy/eval/rag-pipeline-cases.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []struct {
			ID    string `yaml:"id"`
			Query string `yaml:"query"`
		} `yaml:"cases"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	client := newTestRedisClient(addr)
	ctx := context.Background()
	defer func() { _ = client.Close() }()

	index := "ai_kb_golden_" + time.Now().UTC().Format("20060102150405")
	rag, err := OpenRAG(ctx, RAGConfig{Provider: "hash", Dim: 64, Index: index}, &fakeCatalog{}, client, testLogger())
	if err != nil {
		t.Fatalf("golden build: %v", err)
	}
	defer func() {
		_ = rag.client.Do(ctx, "FT.DROPINDEX", index).Err()
		_ = rag.client.Do(ctx, "FT.DROPINDEX", index+"_current").Err()
		iter := rag.client.Scan(ctx, 0, "ai_kb_golden*", 200).Iterator()
		for iter.Next(ctx) {
			_ = rag.client.Del(ctx, iter.Val()).Err()
		}
		// Scoped cleanup only: the versions registry is a shared set; remove OUR
		// member(s) by prefix match, never the key itself (global state hygiene).
		if members, err := rag.client.SMembers(ctx, "ai:rag:versions").Result(); err == nil {
			for _, m := range members {
				if strings.Contains(m, index) {
					_ = rag.client.SRem(ctx, "ai:rag:versions", m).Err()
				}
			}
		}
		_ = rag.client.Del(ctx, index+":current").Err()
	}()

	type entry struct {
		ID    string   `json:"id"`
		Query string   `json:"query"`
		Top5  []string `json:"top5"`
	}
	out := struct {
		Source    string  `json:"source"`
		Embedder  string  `json:"embedder"`
		Generated string  `json:"generated_at"`
		Entries   []entry `json:"entries"`
	}{
		Source:    "internal/services/ai rag.go pre-migration pipeline (fakeCatalog corpus)",
		Embedder:  "hash/64",
		Generated: time.Now().UTC().Format(time.RFC3339),
	}
	for _, c := range doc.Cases {
		// Deterministic capture requires no cache interference: each query is
		// unique in the corpus; golden runs once.
		docs, err := rag.Search(ctx, c.Query, 5)
		if err != nil {
			t.Fatalf("query %s: %v", c.ID, err)
		}
		e := entry{ID: c.ID, Query: c.Query}
		for _, d := range docs {
			e.Top5 = append(e.Top5, d.ID)
		}
		out.Entries = append(out.Entries, e)
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	p := "../../../specs/0048-rag-pipeline-01/baselines/parity-golden.json"
	if err := os.MkdirAll(path.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("golden written: entries=%d path=%s", len(out.Entries), strings.TrimPrefix(p, "../../../"))
}
