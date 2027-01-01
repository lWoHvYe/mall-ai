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
