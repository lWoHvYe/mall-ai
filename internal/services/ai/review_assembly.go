package ai

import (
	"errors"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// review_assembly.go — SPEC-0045 T009: THE review-run assembly point on the
// services side. ReviewFlow is only ever built here (from the provider/tools/
// guardrail settings NewService retained), so the production assembly is a
// single path asserted by TestReviewAssemblySentinel (§10.27 rule: a
// security/switch capability must prove its wiring on the product path, not
// only on harness-local constructions).

func (s *Service) buildReviewFlow() (*runtime.ReviewFlow, error) {
	if s.cache == nil {
		return nil, errors.New("hitl checkpoint storage is not configured")
	}
	if s.provider.BaseURL == "" {
		return nil, errors.New("review run requires the retained provider config")
	}
	// fresh slice per call: NewReviewFlow appends the review tool (ownership
	// transfer, review_flow.go note); s.reviewTools must not be mutated.
	tools := append([]contract.Tool(nil), s.reviewTools...)
	if s.checkpointOverride != nil {
		return runtime.NewReviewFlow(runtime.ReviewConfig{
			Provider: s.provider, Tools: tools, Guardrails: s.guardrailsCfg,
			Admin: true, Logger: s.log, Store: s.checkpointOverride,
		})
	}
	return runtime.NewReviewFlow(runtime.ReviewConfig{
		Provider:   s.provider,
		Tools:      tools,
		Guardrails: s.guardrailsCfg,
		Admin:      true,
		Logger:     s.log,
		Store:      &redisCheckpointStore{cache: s.cache},
	})
}
