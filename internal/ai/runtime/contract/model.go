package contract

import "time"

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
}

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
