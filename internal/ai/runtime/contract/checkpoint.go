package contract

import (
	"context"
	"time"
)

type CheckpointStore interface {
	Get(ctx context.Context, checkPointID string) ([]byte, bool, error)
	Set(ctx context.Context, checkPointID string, checkPoint []byte) error
}

type CheckpointHandle struct {
	ID      string
	OwnerID int64
	State   []byte
	TTL     time.Duration
	Binding *BusinessBinding
}

type BusinessBinding struct {
	DraftHash string
	TurnID    string
	ActionID  string
	OwnerID   int64
	State     string
	TTL       time.Duration
}

// ReviewRunner runs the deterministic/model-driven review checkpoint lifecycle.
// Stage 1 keeps the existing deterministic behavior; stage 4 changes semantics
// under its own approved spec.
type ReviewRunner interface {
	StartReview(ctx context.Context, checkpointID string, payload []byte, store CheckpointStore) error
	ResumeReview(ctx context.Context, checkpointID string, store CheckpointStore) error
}
