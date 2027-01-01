package runtime

import (
	"context"
)

type memCheckPointStore struct {
	values map[string][]byte
}

func (m *memCheckPointStore) Get(_ context.Context, id string) ([]byte, bool, error) {
	v, ok := m.values[id]
	return v, ok, nil
}
func (m *memCheckPointStore) Set(_ context.Context, id string, v []byte) error {
	m.values[id] = v
	return nil
}

// SPEC-0045 T017 migration note: the two deterministic-agent lifecycle cases
// (interrupt+persist roundtrip; incompatible checkpoint fail-closed) were
// REMOVED WITH the draftReviewAgent deletion and their coverage obligations
// transferred IN THIS SAME COMMIT to review_flow_test.go
// (TestReviewFlowInterruptsAndPersists / TestReviewFlowIncompatibleCheckpointFailsClosed).
