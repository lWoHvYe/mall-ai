package runtime

import (
	"context"
	"errors"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// ErrNoInterrupt is returned when a review run finishes without the
// deterministic interrupt required by the existing Start contract.
var ErrNoInterrupt = errors.New("no interrupt event")

type reviewCheckpointStore struct {
	store contract.CheckpointStore
}

func (s *reviewCheckpointStore) Get(ctx context.Context, id string) ([]byte, bool, error) {
	return s.store.Get(ctx, id)
}

func (s *reviewCheckpointStore) Set(ctx context.Context, id string, data []byte) error {
	return s.store.Set(ctx, id, data)
}
