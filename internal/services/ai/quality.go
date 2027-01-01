package ai

import (
	"context"
	"strings"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/platform/apperr"
)

// ragKnowledgeSearcher adapts the existing RAG result type to the neutral
// runtime vocabulary without changing the retrieval implementation.
type ragKnowledgeSearcher struct {
	inner RAGSearcher
}

func (a ragKnowledgeSearcher) Search(ctx context.Context, query string, limit int) ([]contract.KnowledgeChunk, error) {
	docs, err := a.inner.Search(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	out := make([]contract.KnowledgeChunk, 0, len(docs))
	for _, d := range docs {
		out = append(out, contract.KnowledgeChunk{
			ID: d.ID, Kind: d.Kind, Title: d.Title, Content: d.Content,
			ProductID: d.ProductID, Score: d.Score,
		})
	}
	return out, nil
}

// SearchKnowledge exposes retrieval for the admin quality harness. It is only
// wired through the admin BFF; the model never calls this path directly.
func (s *Service) SearchKnowledge(ctx context.Context, req *aiv1.KnowledgeSearchRequest) (*aiv1.KnowledgeSearchReply, error) {
	if s.rag == nil {
		return nil, apperr.Unavailable("rag is not configured", nil)
	}
	query := strings.TrimSpace(req.GetQuery())
	if query == "" {
		return nil, apperr.Invalid("query is required")
	}
	limit := int(req.GetLimit())
	if limit <= 0 {
		limit = 5
	}
	if limit > 8 {
		limit = 8
	}
	docs, err := contract.SearchKnowledge(ctx, ragKnowledgeSearcher{inner: s.rag}, query, limit)
	if err != nil {
		return nil, apperr.Internal("search knowledge", err)
	}
	reply := &aiv1.KnowledgeSearchReply{Docs: make([]*aiv1.KnowledgeDoc, 0, len(docs))}
	for _, d := range docs {
		reply.Docs = append(reply.Docs, &aiv1.KnowledgeDoc{
			Id: d.ID, Title: d.Title, Content: d.Content, Kind: d.Kind, Score: d.Score,
		})
	}
	return reply, nil
}
