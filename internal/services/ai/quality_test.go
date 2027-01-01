package ai

import (
	"context"
	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"testing"
)

func TestSearchKnowledgeValidatesAndCapsLimit(t *testing.T) {
	svc := &Service{}
	if _, err := svc.SearchKnowledge(context.Background(), &aiv1.KnowledgeSearchRequest{Query: "x"}); err == nil {
		t.Fatal("nil rag must fail")
	}
	svc.rag = fakeRAG{}
	if _, err := svc.SearchKnowledge(context.Background(), &aiv1.KnowledgeSearchRequest{}); err == nil {
		t.Fatal("empty query must fail")
	}
	if _, err := svc.SearchKnowledge(context.Background(), &aiv1.KnowledgeSearchRequest{Query: "手机", Limit: 99}); err != nil {
		t.Fatal(err)
	}
}

type captureRAG struct {
	query string
	limit int
}

func (c *captureRAG) Search(_ context.Context, query string, limit int) ([]ragDoc, error) {
	c.query, c.limit = query, limit
	return []ragDoc{{ID: "doc-1", Kind: "policy", Title: "退货", Content: "七天无理由", Score: 0.9}}, nil
}

func TestSearchKnowledgeUsesNeutralSignatureAndPreservesContract(t *testing.T) {
	rag := &captureRAG{}
	svc := &Service{rag: rag}
	reply, err := svc.SearchKnowledge(context.Background(), &aiv1.KnowledgeSearchRequest{Query: "  退货  ", Limit: 99})
	if err != nil {
		t.Fatal(err)
	}
	if rag.query != "退货" || rag.limit != 8 {
		t.Fatalf("query=%q limit=%d, want trimmed query and capped limit 8", rag.query, rag.limit)
	}
	if len(reply.GetDocs()) != 1 || reply.GetDocs()[0].GetId() != "doc-1" || reply.GetDocs()[0].GetContent() != "七天无理由" {
		t.Fatalf("reply = %+v", reply)
	}
}
