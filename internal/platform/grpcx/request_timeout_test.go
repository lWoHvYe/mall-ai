package grpcx

import (
	"testing"
	"time"

	"github.com/lWoHvYe/mall-ai/internal/platform/config"
)

func TestRequestTimeoutDefaults(t *testing.T) {
	if got := requestTimeout(nil); got != config.DefaultGRPCRequestTimeout {
		t.Fatalf("nil cfg = %v, want %v", got, config.DefaultGRPCRequestTimeout)
	}
	if got := requestTimeout(&config.Config{}); got != config.DefaultGRPCRequestTimeout {
		t.Fatalf("zero cfg = %v", got)
	}
	if got := requestTimeout(&config.Config{GRPCRequestTimeout: 7 * time.Second}); got != 7*time.Second {
		t.Fatalf("explicit = %v", got)
	}
}
