package contract

import (
	"context"
	"testing"
)

func TestModelPolicyVocabulary(t *testing.T) {
	var policy ModelPolicy
	policy.Streaming = true
	policy.PromptPricePer1K = 3
	policy.CompletionPricePer1K = 5
	policy.UsageHook = func(context.Context, Usage) {}
	if policy.Streaming != true || policy.PromptPricePer1K != 3 || policy.CompletionPricePer1K != 5 || policy.UsageHook == nil {
		t.Fatalf("model policy = %+v", policy)
	}
}
