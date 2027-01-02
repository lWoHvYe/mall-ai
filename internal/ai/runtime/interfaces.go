// Package runtime is the single Eino/ADK boundary for mall-ai.
// Stage 1 implementation adapters live here; contract/ is Eino-free.
package runtime

import (
	"context"
	"log/slog"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// AgentConfig is filled by service wiring from neutral policy/tool inputs.
type AgentConfig struct {
	Name          string
	Description   string
	Instruction   string
	MaxIterations int
	Tools         []contract.Tool
	Provider      contract.ProviderConfig
	Admin         bool
	// Split enables the domain-agent topology (SPEC-0046): AgentTool
	// internal-event emission + attribution tagging.
	Split bool
	// Guardrails carries the neutral guardrail policy (SPEC-0044).
	Guardrails contract.GuardrailConfig
	// Logger for guardrail audit lines (nil-safe default applied inside).
	Logger *slog.Logger
}

// Agent is a neutral runtime agent factory surface used by service code.
// Implementations return contract.Agent; no Eino types cross this package API.
type AgentFactory interface {
	BuildAgent(ctx context.Context, cfg AgentConfig) (contract.Agent, error)
}
