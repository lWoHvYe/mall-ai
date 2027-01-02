package runtime

import (
	"context"
	"encoding/json"
	"testing"
)

// SPEC-0048 T005 red group A (runtime engine). API pinned here (implementation
// = T008 rag_pipeline.go): RAGDoc neutral doc, NewRAGEngine with closure deps,
// Search (eino retriever composite inside), StoreDocs (indexer-adapter face),
// and the exported mapping helpers used by both sides of the boundary.

func sampleDocs() []RAGDoc {
	return []RAGDoc{
		{ID: "product:1", Kind: "product", Title: "云舟 M3 5G 手机", Content: "大电池 长续航 学生办公", ProductID: 1},
		{ID: "product:2", Kind: "product", Title: "声谷 Max 头戴式降噪耳机", Content: "主动降噪 通勤静音", ProductID: 2},
		{ID: "policy:退货退款流程", Kind: "policy", Title: "退货退款流程", Content: "订单发货后可发起退货退款", ProductID: 0},
	}
}

func TestRAGDocMappingRoundTrip(t *testing.T) {
	docs := sampleDocs()
	for i := range docs {
		docs[i].Score = float64(i) + 0.5
	}
	mapped := RAGDocsToDocuments(docs)
	if len(mapped) != len(docs) {
		t.Fatalf("mapped len %d", len(mapped))
	}
	back := RAGDocumentsToDocs(mapped)
	if len(back) != len(docs) {
		t.Fatalf("roundtrip len %d", len(back))
	}
	for i := range docs {
		a, b := docs[i], back[i]
		if a.ID != b.ID || a.Kind != b.Kind || a.Title != b.Title || a.Content != b.Content ||
			a.ProductID != b.ProductID || a.Score != b.Score {
			t.Fatalf("roundtrip lossy at %d: %+v vs %+v", i, a, b)
		}
	}
	// Meta keys are the closed set (data-model §1).
	for _, d := range mapped {
		for k := range d.MetaData {
			switch k {
			case "kind", "title", "score", "product_id":
			default:
				t.Fatalf("unexpected meta key %q (closed set violated)", k)
			}
		}
	}
}

// engine deps over in-memory lists: vector order, lexical order, deterministic
// embedder (hash of query to tiny vec — engine must not care about contents).
func scriptEngine(knnOrder, lexOrder []RAGDoc) *RAGEngine {
	byID := map[string]RAGDoc{}
	for _, d := range sampleDocs() {
		byID[d.ID] = d
	}
	return NewRAGEngine(RAGEngineDeps{
		Embed: func(_ context.Context, texts []string) ([][]float32, error) {
			out := make([][]float32, len(texts))
			for i := range texts {
				out[i] = []float32{0.1, 0.2, 0.3}
			}
			return out, nil
		},
		VectorSearch: func(_ context.Context, _ []float32, k int) ([]RAGDoc, error) {
			return capList(knnOrder, k), nil
		},
		LexicalSearch: func(_ context.Context, _ []string, k int) ([]RAGDoc, error) {
			return capList(lexOrder, k), nil
		},
	})
}

func capList(docs []RAGDoc, k int) []RAGDoc {
	if len(docs) < k {
		k = len(docs)
	}
	out := make([]RAGDoc, k)
	copy(out, docs[:k])
	return out
}

func ids(docs []RAGDoc) []string {
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.ID)
	}
	return out
}

func TestRAGEngineHybridRRFGolden(t *testing.T) {
	// Hand-computed RRF (k=60) + token-overlap rerank expectations — the engine
	// must reproduce the migrated algorithm bit-for-bit (parity golden covers the
	// full live path; this pins the unit semantics incl. ties determinism).
	d := sampleDocs()
	knn := []RAGDoc{d[0], d[1], d[2]} // score-desc order from vector
	lex := []RAGDoc{d[1], d[0], d[2]} // bm25 order from lexical terms
	eng := scriptEngine(knn, lex)
	got, err := eng.Search(context.Background(), "降噪耳机 通勤", []float32{0.1, 0.2, 0.3}, 3)
	if err != nil {
		t.Fatal(err)
	}
	// both retrievals contribute; rerank boosts docs containing query tokens;
	// "声谷 Max 头戴式降噪耳机" matches 降噪/耳机 -> must lead.
	if len(got) != 3 || got[0].ID != "product:2" {
		t.Fatalf("hybrid order wrong: %v", ids(got))
	}
	// determinism: same inputs -> identical outputs across runs (T010 lock).
	for i := 0; i < 10; i++ {
		again, err := scriptEngine(knn, lex).Search(context.Background(), "降噪耳机 通勤", []float32{0.1, 0.2, 0.3}, 3)
		if err != nil {
			t.Fatal(err)
		}
		if jsonMust(again) != jsonMust(got) {
			t.Fatalf("non-deterministic engine output on run %d", i)
		}
	}
}

func TestRAGEngineLexicalFailureFallback(t *testing.T) {
	// R-2 Δ4 governance: lexical error must fall back to knn-only (reranked),
	// never error the turn; the fallback must be observable via deps counter.
	falls := 0
	d := sampleDocs()
	eng := NewRAGEngine(RAGEngineDeps{
		Embed: func(_ context.Context, texts []string) ([][]float32, error) {
			return [][]float32{{0.1}}, nil
		},
		VectorSearch: func(_ context.Context, _ []float32, k int) ([]RAGDoc, error) {
			return capList(d, k), nil
		},
		LexicalSearch: func(context.Context, []string, int) ([]RAGDoc, error) {
			return nil, context.DeadlineExceeded
		},
		OnFallback: func(kind string) {
			if kind == "lexical" {
				falls++
			}
		},
	})
	got, err := eng.Search(context.Background(), "降噪耳机", []float32{0.1}, 2)
	if err != nil {
		t.Fatalf("fallback must not error: %v", err)
	}
	if len(got) == 0 || falls != 1 {
		t.Fatalf("fallback not applied/observed: docs=%d falls=%d", len(got), falls)
	}
}

func jsonMust(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}
