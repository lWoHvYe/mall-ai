package runtime

import (
	"context"
	"errors"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"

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

// draftReviewAgent is the stage-1 deterministic HITL agent. Stage 4 replaces it
// with the approved model-driven path; Stage 1 must preserve its behavior.
type draftReviewAgent struct {
	payload []byte
}

func (a *draftReviewAgent) Name(context.Context) string { return "campaign_draft_review" }
func (a *draftReviewAgent) Description(context.Context) string {
	return "Admin review checkpoint for a campaign draft"
}

func (a *draftReviewAgent) Run(ctx context.Context, _ *adk.AgentInput, _ ...adk.AgentRunOption) *adk.AsyncIterator[*adk.AgentEvent] {
	iter, gen := adk.NewAsyncIteratorPair[*adk.AgentEvent]()
	gen.Send(adk.Interrupt(ctx, a.payload))
	gen.Close()
	return iter
}

func (a *draftReviewAgent) Resume(ctx context.Context, _ *adk.ResumeInfo, _ ...adk.AgentRunOption) *adk.AsyncIterator[*adk.AgentEvent] {
	iter, gen := adk.NewAsyncIteratorPair[*adk.AgentEvent]()
	gen.Send(&adk.AgentEvent{
		Output: &adk.AgentOutput{
			MessageOutput: &adk.MessageVariant{Message: schema.AssistantMessage("draft approved", nil)},
		},
	})
	gen.Close()
	return iter
}

// StartReviewCheckpoint runs the deterministic review agent until interrupt and
// persists its checkpoint through the neutral store. Error mapping belongs to
// the caller; ErrNoInterrupt distinguishes a missing interrupt.
func StartReviewCheckpoint(ctx context.Context, checkpointID string, payload []byte, store contract.CheckpointStore) error {
	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent: &draftReviewAgent{payload: payload}, CheckPointStore: &reviewCheckpointStore{store: store},
	})
	iter := runner.Run(ctx, []adk.Message{schema.UserMessage("review campaign draft")}, adk.WithCheckPointID(checkpointID))
	interrupted := false
	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event.Err != nil {
			return event.Err
		}
		if event.Action != nil && event.Action.Interrupted != nil {
			interrupted = true
			break
		}
	}
	if !interrupted {
		return ErrNoInterrupt
	}
	return nil
}

// ResumeReviewCheckpoint resumes a deterministic review checkpoint and consumes
// its events. It returns any resume/event error to the caller.
func ResumeReviewCheckpoint(ctx context.Context, checkpointID string, store contract.CheckpointStore) error {
	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent: &draftReviewAgent{}, CheckPointStore: &reviewCheckpointStore{store: store},
	})
	iter, err := runner.Resume(ctx, checkpointID)
	if err != nil {
		return err
	}
	for {
		event, ok := iter.Next()
		if !ok {
			return nil
		}
		if event.Err != nil {
			return event.Err
		}
	}
}
