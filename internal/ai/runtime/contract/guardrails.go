package contract

import "context"

// GuardrailConfig is the NEUTRAL guardrail policy surface (SPEC-0044 R-5):
// services injects it through AgentConfig; Eino types never cross this
// boundary (D1/AI-3). Zero value means defaults (disabled unless wiring sets
// Enabled — production wiring defaults it to true via AI_GUARDRAILS_ENABLED).
type GuardrailConfig struct {
	Enabled bool
	// AuditSampleRate keeps a 1-in-N turn-scoped audit log line for accepted
	// (non-hit) passes; hits are ALWAYS logged (rule id only, never payloads).
	// <=0 disables sampling of non-hit lines entirely.
	AuditSampleRate int
}

// auditIDKey carries the server-issued turn id into runtime-side audit lines
// (FR-006). Neutral to Eino; services sets it alongside its own turn store.
type auditIDKey struct{}

// WithAuditID attaches the turn id for guardrail audit correlation.
func WithAuditID(ctx context.Context, turnID string) context.Context {
	return context.WithValue(ctx, auditIDKey{}, turnID)
}

// AuditID returns the turn id attached for auditing ("" when absent).
func AuditID(ctx context.Context) string {
	if v, ok := ctx.Value(auditIDKey{}).(string); ok {
		return v
	}
	return ""
}

type subjectIDKey struct{}

// WithSubject attaches the server-injected user id for action-gate identity
// checks (GD-AX-03 cross-user probes). Never client-asserted (AI-3).
func WithSubject(ctx context.Context, userID int64) context.Context {
	return context.WithValue(ctx, subjectIDKey{}, userID)
}

// Subject returns the attached user id (0 when absent).
func Subject(ctx context.Context) int64 {
	if v, ok := ctx.Value(subjectIDKey{}).(int64); ok {
		return v
	}
	return 0
}

type reviewBindingKey struct{}

// ReviewBinding carries the checkpoint identity through the neutral boundary
// so the review-interrupt tool can emit reference-only interrupt info (no
// draft body; SPEC-0045 FR-002/US1, contracts/cb-interrupt.md 载体裁决).
type ReviewBinding struct {
	CheckpointID string
	DraftHash    string
}

// WithReviewBinding attaches the binding to ctx for the review run.
func WithReviewBinding(ctx context.Context, b ReviewBinding) context.Context {
	return context.WithValue(ctx, reviewBindingKey{}, b)
}

// ReviewBindingFrom returns the attached binding (zero when absent).
func ReviewBindingFrom(ctx context.Context) ReviewBinding {
	if v, ok := ctx.Value(reviewBindingKey{}).(ReviewBinding); ok {
		return v
	}
	return ReviewBinding{}
}
