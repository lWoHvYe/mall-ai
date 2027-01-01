package contract

import (
	"context"
	"time"
)

// ProviderConfig is the neutral provider configuration mirrored from service
// config; stage 1 keeps existing providers (mock/deepseek) and defaults.
type ProviderConfig struct {
	Provider   string
	APIKey     string
	BaseURL    string
	Model      string
	MaxTokens  int
	TimeoutSec int
	// Extended policy fields reserved by the vocabulary; existing service
	// behavior uses the fields above. Zero values mean existing defaults.
	Temperature     *float32
	RateLimit       int
	RateWindow      time.Duration
	CircuitFailures int
	CircuitCooldown time.Duration
	Streaming       bool
	// Pricing fields mirror the service's per-1K token prices. UsageHook is
	// reserved for a neutral usage observer; nil means no hook.
	PromptPricePer1K     int64
	CompletionPricePer1K int64
	UsageHook            func(ctx context.Context, usage Usage)
}

// ModelPolicy is the neutral model/provider policy vocabulary. ProviderConfig
// remains the concrete carrier used by existing service wiring.
type ModelPolicy = ProviderConfig

// ModelRequest/ModelStream are neutral model-facing shapes reserved for the
// runtime adapter; service code uses Agent/MessageStream in stage 1.
type ModelRequest struct {
	Messages []*Message
	Tools    []Tool
}

type ModelChunk struct {
	Message *Message
	Err     error
}

type ModelStream interface {
	Recv() (*ModelChunk, error)
	Close() error
}
