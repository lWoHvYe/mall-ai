package ai

import (
	"context"
	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"strings"
	"testing"
)

func TestFeedbackValidatesWithoutStorage(t *testing.T) {
	svc := &Service{}
	if _, err := svc.SubmitFeedback(context.Background(), &aiv1.AIFeedbackRequest{}); err == nil {
		t.Fatal("missing user accepted")
	}
	if _, err := svc.SubmitFeedback(context.Background(), &aiv1.AIFeedbackRequest{UserId: 1, Rating: 2}); err == nil {
		t.Fatal("invalid rating accepted")
	}
	if _, err := svc.SubmitFeedback(context.Background(), &aiv1.AIFeedbackRequest{UserId: 1, Rating: 1, Comment: strings.Repeat("x", 501)}); err == nil {
		t.Fatal("overlong comment accepted")
	}
	if _, err := svc.SubmitFeedback(context.Background(), &aiv1.AIFeedbackRequest{UserId: 1, Rating: 1}); err == nil {
		t.Fatal("missing storage accepted")
	}
	if _, err := svc.FeedbackSummary(context.Background(), &aiv1.FeedbackSummaryRequest{}); err == nil {
		t.Fatal("missing storage summary accepted")
	}
}
