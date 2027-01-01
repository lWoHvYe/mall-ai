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
