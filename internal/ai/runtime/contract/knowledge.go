package contract

import (
	"context"
	"errors"
)

// KnowledgeChunk is the neutral retrieval result shape. The service maps it to
// the existing C-A protobuf response; the external contract does not change.
type KnowledgeChunk struct {
	ID        string
	Kind      string
	Title     string
	Content   string
	ProductID int64
	Score     float64
}

// KnowledgeSearcher is the neutral runtime-facing signature for knowledge
// retrieval. Service adapters convert their existing RAG result type to it.
type KnowledgeSearcher interface {
	Search(ctx context.Context, query string, limit int) ([]KnowledgeChunk, error)
}

// SearchKnowledge is the neutral function signature for knowledge search.
// Input validation and gRPC error mapping stay in the service caller.
func SearchKnowledge(ctx context.Context, searcher KnowledgeSearcher, query string, limit int) ([]KnowledgeChunk, error) {
	if searcher == nil {
		return nil, errors.New("knowledge searcher is nil")
	}
	return searcher.Search(ctx, query, limit)
}
