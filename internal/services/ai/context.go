package ai

import (
	"context"
	"encoding/json"
	"sync"
)

// userIDKey carries the authenticated user from the gRPC handler into tools.
// Tools must never take a user id from model-generated arguments.
type userIDKey struct{}

func withUserID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, userIDKey{}, id)
}

func userIDFromContext(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userIDKey{}).(int64)
	return id, ok && id > 0
}

// turnIDKey carries the server-issued turn into tool/draft code. It is never
// derived from model arguments.
type turnIDKey struct{}

func withTurnID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, turnIDKey{}, id)
}

func turnIDFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(turnIDKey{}).(string)
	return id, ok && id != ""
}

// turnActionStoreKey gives the campaign tool access to the server-owned action
// record store created for this Chat request.
type turnActionStoreKey struct{}

func withTurnActionStore(ctx context.Context, store turnActionStore) context.Context {
	return context.WithValue(ctx, turnActionStoreKey{}, store)
}

func turnActionStoreFromContext(ctx context.Context) turnActionStore {
	store, _ := ctx.Value(turnActionStoreKey{}).(turnActionStore)
	return store
}

// draftSink collects the action-bearing proposals published during the
// current turn (SPEC-0041 v2: emitted inline on the v2 stream in arrival
// order). publishActionDraft is called only after the proposal record is
// persisted. FR-012: a turn with more than one action is a failed turn — the
// service drains pending drafts, emits at most one draft event ever, and ends
// the stream with a terminal error.
type draftSink struct {
	mu        sync.Mutex
	pending   []pendingDraft
	actionN   int
	actionErr error
}

// pendingDraft is one published action proposal awaiting stream delivery.
// toolName ties the proposal to its tool round so the raw tool_result event
// can be replaced by the identity-bearing draft event (wire-mapping.md).
type pendingDraft struct {
	toolName   string
	data       []byte
	actionID   string
	actionType string
}

type draftSinkKey struct{}

// draftEmitted reports whether the current turn already published any draft
// action (SPEC-0046 S6 double-draft guard for reroute decisions).
func draftEmitted(ctx context.Context) bool {
	s, _ := ctx.Value(draftSinkKey{}).(*draftSink)
	return s != nil && s.actionCount() > 0
}

func withDraftSink(ctx context.Context) (context.Context, *draftSink) {
	s := &draftSink{}
	return context.WithValue(ctx, draftSinkKey{}, s), s
}

func publishActionDraft(ctx context.Context, toolName, actionID, actionType string, v any) {
	s, ok := ctx.Value(draftSinkKey{}).(*draftSink)
	if !ok || s == nil {
		return
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.mu.Lock()
	s.pending = append(s.pending, pendingDraft{toolName: toolName, data: raw, actionID: actionID, actionType: actionType})
	s.actionN++
	s.mu.Unlock()
}

func recordActionError(ctx context.Context, err error) {
	s, ok := ctx.Value(draftSinkKey{}).(*draftSink)
	if !ok || s == nil || err == nil {
		return
	}
	s.mu.Lock()
	s.actionErr = err
	s.mu.Unlock()
}

func actionSinkError(ctx context.Context) error {
	s, ok := ctx.Value(draftSinkKey{}).(*draftSink)
	if !ok || s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.actionErr
}

func actionDraftCount(ctx context.Context) int {
	s, ok := ctx.Value(draftSinkKey{}).(*draftSink)
	if !ok || s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.actionN
}

// drainAll removes and returns every pending draft. The caller must first
// consult actionCount: a turn with more than one action emits no further
// drafts (at-most-one-action-event-per-turn holds even mid-publish races).
func (s *draftSink) drainAll() []pendingDraft {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.pending
	s.pending = nil
	return out
}

// actionCount returns the total number of actions published for this turn.
func (s *draftSink) actionCount() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.actionN
}
