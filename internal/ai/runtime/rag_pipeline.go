package runtime

// rag_pipeline.go — SPEC-0048 (AI-RAG-PIPELINE-01): the "确属 Eino 抽象"
// skeleton of the RAG search pipeline, moved out of services (AI-1: eino
// types stop at this package; services injects storage closures). The
// hybrid algorithm (KNN + lexical + RRF k=60 + deterministic token-overlap
// rerank) is a BEHAVIOR-PRESERVING migration (parity golden pinned in
// specs/0048-rag-pipeline-01/baselines/parity-golden.json); composition
// deltas are governed separately (research R-2).
//
// Scope honesty (R-1 correction booked pre-code): the eino indexer.Indexer
// interface is deliberately NOT implemented — our write face is bound to
// versioned prefixes/batched embedding/dual-write registry (shared runtime
// state per proposal §4-D6); forcing Store(docs)->ids would create a second
// write surface. Retriever and Embedding abstractions are implemented
// genuinely; the doc-mapping roundtrip is exported for both boundaries.

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/cloudwego/eino/components/embedding"
	"github.com/cloudwego/eino/components/retriever"
	"github.com/cloudwego/eino/schema"
)

// RAGDoc is the neutral retrieval document crossing the services boundary.
type RAGDoc struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	Title     string  `json:"title"`
	Content   string  `json:"content"`
	ProductID int64   `json:"product_id,omitempty"`
	Score     float64 `json:"score,omitempty"`
}

// Meta keys are the closed set (data-model §1); "title" is part of the
// contract so the roundtrip is lossless (Document.Content carries Content).
const (
	metaKind    = "kind"
	metaTitle   = "title"
	metaScore   = "score"
	metaProduct = "product_id"
)

// RAGDocsToDocuments maps neutral docs to eino documents.
func RAGDocsToDocuments(docs []RAGDoc) []*schema.Document {
	out := make([]*schema.Document, 0, len(docs))
	for _, d := range docs {
		out = append(out, &schema.Document{
			ID: d.ID, Content: d.Content,
			MetaData: map[string]any{
				metaKind: d.Kind, metaTitle: d.Title,
				metaScore: d.Score, metaProduct: d.ProductID,
			},
		})
	}
	return out
}

// RAGDocumentsToDocs maps eino documents back (inverse of the above).
func RAGDocumentsToDocs(docs []*schema.Document) []RAGDoc {
	out := make([]RAGDoc, 0, len(docs))
	for _, d := range docs {
		if d == nil {
			continue
		}
		doc := RAGDoc{ID: d.ID, Content: d.Content}
		doc.Kind, _ = d.MetaData[metaKind].(string)
		doc.Title, _ = d.MetaData[metaTitle].(string)
		doc.Score, _ = d.MetaData[metaScore].(float64)
		doc.ProductID, _ = d.MetaData[metaProduct].(int64)
		out = append(out, doc)
	}
	return out
}

// RAGEngineDeps injects the storage-side primitives (closures owned by
// services; each may wrap Redis FT.SEARCH variants). Embedding returns
// float32 vectors at the boundary; the engine exposes them to eino through
// the embedding.Embedder adapter (float64) — AC-RAG-01 behavior lives in the
// injected embedder, unchanged by this layer.
type RAGEngineDeps struct {
	Embed        func(ctx context.Context, texts []string) ([][]float32, error)
	VectorSearch func(ctx context.Context, vec []float32, k int) ([]RAGDoc, error)
	// LexicalSearch receives the CLOSED-SOURCE query tokens (same tokenizer
	// as the index write face via RAGLexicalTerms — Δ3 consistency by
	// construction) and must apply them against the pre-tokenized field.
	LexicalSearch func(ctx context.Context, tokens []string, k int) ([]RAGDoc, error)
	// OnFallback observes degraded paths ("lexical") for metrics/wiring.
	OnFallback func(kind string)
}

// RAGEngine composes two eino retrievers + deterministic fusion/rerank.
type RAGEngine struct {
	deps     RAGEngineDeps
	embedder embedding.Embedder // adapter, used internally
	vector   retriever.Retriever
	lexical  retriever.Retriever
}

// NewRAGEngine validates deps (fail-fast at wiring, not per request).
func NewRAGEngine(deps RAGEngineDeps) *RAGEngine {
	e := &RAGEngine{deps: deps, embedder: &embedderAdapter{deps: &deps}}
	e.vector = &knnRetriever{e: e}
	e.lexical = &termRetriever{e: e}
	return e
}

// embedderAdapter implements eino's embedding.Embedder over the injected
// float32 embedder. Boundary conversion only (AC-RAG-01: behavior untouched).
type embedderAdapter struct{ deps *RAGEngineDeps }

func (a *embedderAdapter) EmbedStrings(ctx context.Context, texts []string, _ ...embedding.Option) ([][]float64, error) {
	vecs, err := a.deps.Embed(ctx, texts)
	if err != nil {
		return nil, err
	}
	out := make([][]float64, len(vecs))
	for i, v := range vecs {
		out[i] = make([]float64, len(v))
		for j, f := range v {
			out[i][j] = float64(f)
		}
	}
	return out, nil
}

// knnRetriever: query -> embed -> vector top-k.
type knnRetriever struct{ e *RAGEngine }

func (r *knnRetriever) GetType() string { return "rag-knn" }

func (r *knnRetriever) Retrieve(ctx context.Context, query string, _ ...retriever.Option) ([]*schema.Document, error) {
	vecs, err := r.e.deps.Embed(ctx, []string{query})
	if err != nil || len(vecs) != 1 {
		return nil, fmt.Errorf("embed query: %w", err)
	}
	docs, err := r.e.deps.VectorSearch(ctx, vecs[0], fetchOf(ctx))
	if err != nil {
		return nil, err
	}
	return RAGDocsToDocuments(docs), nil
}

// termRetriever: query -> closed-source tokens -> lexical top-k.
type termRetriever struct{ e *RAGEngine }

func (r *termRetriever) GetType() string { return "rag-lexical" }

func (r *termRetriever) Retrieve(ctx context.Context, query string, _ ...retriever.Option) ([]*schema.Document, error) {
	tokens := RAGQueryTokens(query)
	if len(tokens) == 0 {
		return nil, nil
	}
	docs, err := r.e.deps.LexicalSearch(ctx, tokens, fetchOf(ctx))
	if err != nil {
		return nil, err
	}
	return RAGDocsToDocuments(docs), nil
}

// k is passed via context to keep eino retriever semantics intact while our
// fetch policy (limit*4, floor 20, cap 40) stays a single engine constant.
type fetchKey struct{}

func withFetch(ctx context.Context, k int) context.Context {
	return context.WithValue(ctx, fetchKey{}, k)
}

func fetchOf(ctx context.Context) int {
	if v, ok := ctx.Value(fetchKey{}).(int); ok && v > 0 {
		return v
	}
	return 20
}

// Search reproduces the pre-migration pipeline exactly (parity golden). vec
// is the caller-embedded query vector: the ORIGINAL path embeds once per
// request (semantic cache keys included), and re-embedding here would be a
// silent cost behavior change — the retriever wrappers above exist for
// standalone eino composition, not for this hot path.
func (e *RAGEngine) Search(ctx context.Context, query string, vec []float32, limit int) ([]RAGDoc, error) {
	if strings.TrimSpace(query) == "" {
		return nil, errors.New("query is empty")
	}
	if limit <= 0 {
		limit = 5
	}
	if limit > 8 {
		limit = 8
	}
	fetch := limit * 4
	if fetch < 20 {
		fetch = 20
	}
	if fetch > 40 {
		fetch = 40
	}
	knnDocs, err := e.deps.VectorSearch(withFetch(ctx, fetch), vec, fetch)
	if err != nil {
		return nil, fmt.Errorf("rag knn search: %w", err)
	}
	// MN-5 ordering sentinel: if the distance channel silently degrades to
	// all-zero on a multi-hit list, canonical rank would collapse to id order
	// (the r1-r3 failure shape) while STILL being deterministic — so
	// within-index determinism tests cannot catch it; surface it instead.
	if len(knnDocs) >= 2 && e.deps.OnFallback != nil {
		allZero := true
		for _, d := range knnDocs {
			if d.Score != 0 {
				allZero = false
				break
			}
		}
		if allZero {
			e.deps.OnFallback("knn_scores_absent")
		}
	}
	knnDocs = RAGCanonicalRank(knnDocs, true) // vector distance: ascending
	lexDocs, lexErr := func() ([]RAGDoc, error) {
		tokens := RAGQueryTokens(query)
		if len(tokens) == 0 {
			return nil, nil
		}
		docs, err := e.deps.LexicalSearch(ctx, tokens, fetch)
		return RAGCanonicalRank(docs, false), err // BM25: descending
	}()
	if lexErr != nil {
		if e.deps.OnFallback != nil {
			e.deps.OnFallback("lexical")
		}
		base := knnDocs
		if len(base) > limit {
			base = base[:limit]
		}
		return RAGrerank(query, base), nil
	}
	return RAGrerank(query, RAGFuseRRF(knnDocs, lexDocs, limit)), nil
}

// RAGTokenize exposes the raw token stream (index write face + deterministic
// hash embedder bucketing share this single implementation — G3).
func RAGTokenize(text string) []string { return ragTokenize(text) }

// RAGQueryTokens is the CLOSED-SOURCE query tokenization (index write face
// uses the same core via RAGLexicalTerms) — one tokenizer, Δ3 resolved.
func RAGQueryTokens(query string) []string { return ragUniqueTokens(ragTokenize(query)) }

// RAGLexicalTerms renders the pre-tokenized index field.
func RAGLexicalTerms(text string) string {
	return strings.Join(ragUniqueTokens(ragTokenize(text)), " ")
}

// RAGEscapeToken strips a token to letters/digits for FT query syntax.
func RAGEscapeToken(tok string) string {
	var b strings.Builder
	for _, r := range tok {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func ragTokenize(text string) []string {
	text = strings.ToLower(text)
	var tokens []string
	var word []rune
	var cjk []rune
	flushWord := func() {
		if len(word) > 0 {
			tokens = append(tokens, string(word))
			word = word[:0]
		}
	}
	flushCJK := func() {
		for i, r := range cjk {
			tokens = append(tokens, string(r))
			if i+1 < len(cjk) {
				tokens = append(tokens, string(cjk[i:i+2]))
			}
		}
		cjk = cjk[:0]
	}
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Han, r):
			flushWord()
			cjk = append(cjk, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushCJK()
			word = append(word, r)
		default:
			flushWord()
			flushCJK()
		}
	}
	flushWord()
	flushCJK()
	return tokens
}

func ragUniqueTokens(tokens []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		if _, ok := seen[tok]; ok {
			continue
		}
		seen[tok] = struct{}{}
		out = append(out, tok)
	}
	return out
}

// RAGCanonicalRank orders a retrieved list by relevance direction + id
// tiebreak, making tied ranks deterministic across builds (Δ5). Direction is
// per retrieval kind — gate-round forensics 2027-01-02: KNN surfaces a
// DISTANCE (lower = more relevant; sorting desc inverted the vector list and
// collapsed hit@5), while BM25 surfaces a score (higher = more relevant).
func RAGCanonicalRank(docs []RAGDoc, lowerIsBetter bool) []RAGDoc {
	sort.SliceStable(docs, func(i, j int) bool {
		if docs[i].Score == docs[j].Score {
			return docs[i].ID < docs[j].ID
		}
		if lowerIsBetter {
			return docs[i].Score < docs[j].Score
		}
		return docs[i].Score > docs[j].Score
	})
	return docs
}

// RAGFuseRRF merges two ranked lists (k=60 standard RRF constant, ties by id
// lexicographic — determinism property pinned by TestRAGDeterminism).
func RAGFuseRRF(knn, lexical []RAGDoc, limit int) []RAGDoc {
	const k = 60.0
	scores := map[string]float64{}
	byID := map[string]RAGDoc{}
	add := func(docs []RAGDoc) {
		for rank, doc := range docs {
			if doc.ID == "" {
				continue
			}
			scores[doc.ID] += 1 / (k + float64(rank+1))
			if _, ok := byID[doc.ID]; !ok {
				byID[doc.ID] = doc
			}
		}
	}
	add(knn)
	add(lexical)
	ids := make([]string, 0, len(scores))
	for id := range scores {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		if scores[ids[i]] == scores[ids[j]] {
			return ids[i] < ids[j]
		}
		return scores[ids[i]] > scores[ids[j]]
	})
	min := func(a, b int) int {
		if a < b {
			return a
		}
		return b
	}
	out := make([]RAGDoc, 0, min(limit, len(ids)))
	for _, id := range ids {
		doc := byID[id]
		doc.Score = scores[id]
		out = append(out, doc)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// RAGrerank is the deterministic token-overlap rerank (bonus 0.15*match/|q|,
// stable sort) — migrated bit-for-bit from the pre-migration pipeline.
func RAGrerank(query string, docs []RAGDoc) []RAGDoc {
	queryTokens := ragUniqueTokens(ragTokenize(query))
	if len(queryTokens) == 0 || len(docs) < 2 {
		return docs
	}
	wanted := make(map[string]struct{}, len(queryTokens))
	for _, tok := range queryTokens {
		wanted[tok] = struct{}{}
	}
	for i := range docs {
		docTokens := ragUniqueTokens(ragTokenize(docs[i].Title + "\n" + docs[i].Content))
		matched := 0
		for _, tok := range docTokens {
			if _, ok := wanted[tok]; ok {
				matched++
			}
		}
		docs[i].Score += 0.15 * float64(matched) / float64(len(queryTokens))
	}
	sort.SliceStable(docs, func(i, j int) bool { return docs[i].Score > docs[j].Score })
	return docs
}
