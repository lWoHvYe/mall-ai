package ai

import (
	"context"
	"errors"
	"testing"
	"time"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type countingAgent struct {
	calls  int
	chunks []*contract.Message
	err    error
}

func (a *countingAgent) Stream(context.Context, []*contract.Message) (contract.MessageStream, error) {
	a.calls++
	if a.err != nil {
		return nil, a.err
	}
	return contract.StreamFromSlice(a.chunks), nil
}

type faultSessions struct {
	loadErr error
	loads   int
	appends int
}

func (f *faultSessions) Load(context.Context, SessionScope) ([]*contract.Message, error) {
	f.loads++
	return nil, f.loadErr
}
func (f *faultSessions) Append(_ context.Context, _ SessionScope, _ ...*contract.Message) error {
	f.appends++
	return nil
}

type faultUsage struct {
	loadErr    error
	addErr     error
	loads      int
	adds       int
	globalAdds int
}

func (f *faultUsage) Load(context.Context, int64) (int64, error) {
	f.loads++
	if f.loadErr != nil {
		return 0, f.loadErr
	}
	return 0, nil
}
func (f *faultUsage) Add(context.Context, string, int64, int64, int64, int64) error {
	f.adds++
	return f.addErr
}
func (f *faultUsage) LoadGlobal(context.Context) (int64, error) { return 0, nil }
func (f *faultUsage) AddGlobal(context.Context, string, int64, int64, int64) error {
	f.globalAdds++
	return nil
}

func TestChatFaultInjectionStopsBeforeModelWithoutSideEffects(t *testing.T) {
	sentinel := errors.New("redis unavailable")
	tests := []struct {
		name  string
		setup func(*Service, *faultSessions, *countingAgent)
	}{
		{"limiter", func(svc *Service, _ *faultSessions, _ *countingAgent) {
			svc.limiter = fakeLimiter{err: sentinel}
		}},
		{"usage load", func(svc *Service, _ *faultSessions, _ *countingAgent) {
			svc.usage = &faultUsage{loadErr: sentinel}
		}},
		{"session load", func(svc *Service, sessions *faultSessions, _ *countingAgent) {
			sessions.loadErr = sentinel
		}},
		{"circuit open", func(svc *Service, _ *faultSessions, _ *countingAgent) {
			svc.breaker = newCircuitBreaker(1, time.Minute)
			svc.breaker.Failure()
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			agent := &countingAgent{chunks: []*contract.Message{{Role: contract.RoleAssistant, Content: "must not be used"}}}
			sessions := &faultSessions{}
			svc := newTestService(t, agent, &fakeSessions{}, fakeLimiter{allowed: true})
			svc.sessions = sessions
			tc.setup(svc, sessions, agent)
			stream := &fakeChatStream{ctx: context.Background()}
			err := svc.Chat(&aiv1.AIChatRequest{UserId: 7, SessionId: "fault", Message: "hi"}, stream)
			if status.Code(err) != codes.Unavailable {
				t.Fatalf("error code = %v, want Unavailable", status.Code(err))
			}
			if len(stream.events) != 0 {
				t.Fatalf("failure emitted events: %+v", stream.events)
			}
			if sessions.appends != 0 {
				t.Fatalf("failure appended session messages: %d", sessions.appends)
			}
			if agent.calls != 0 {
				t.Fatalf("model called after fail-closed gate: %d", agent.calls)
			}
		})
	}
}

func TestChatModelFailureEmitsSafeErrorWithoutFakeState(t *testing.T) {
	agent := &countingAgent{err: errors.New("provider down")}
	sessions := &faultSessions{}
	svc := newTestService(t, agent, &fakeSessions{}, fakeLimiter{allowed: true})
	svc.sessions = sessions
	stream := &fakeChatStream{ctx: context.Background()}
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 7, SessionId: "fault", Message: "hi"}, stream); err != nil {
		t.Fatalf("Chat returned transport error for provider failure: %v", err)
	}
	if agent.calls != 1 {
		t.Fatalf("model calls = %d, want 1", agent.calls)
	}
	if len(stream.events) != 1 || stream.events[0].GetType() != "error" {
		t.Fatalf("events = %+v, want one safe error event", stream.events)
	}
	if sessions.appends != 0 {
		t.Fatalf("provider failure appended session messages: %d", sessions.appends)
	}
}

func TestChatUsageWriteFailureDoesNotBreakTurn(t *testing.T) {
	agent := &countingAgent{chunks: []*contract.Message{{
		Role: contract.RoleAssistant, Content: "ok",
		ResponseMeta: &contract.ResponseMeta{Usage: &contract.Usage{PromptTokens: 1, CompletionTokens: 1, TotalTokens: 2}},
	}}}
	sessions := &fakeSessions{}
	svc := newTestService(t, agent, sessions, fakeLimiter{allowed: true})
	usage := &faultUsage{addErr: errors.New("usage write down")}
	svc.usage = usage
	stream := &fakeChatStream{ctx: context.Background()}
	if err := svc.Chat(&aiv1.AIChatRequest{UserId: 7, SessionId: "fault", Message: "hi"}, stream); err != nil {
		t.Fatalf("usage write failure broke chat: %v", err)
	}
	if usage.adds != 1 {
		t.Fatalf("usage add calls = %d, want 1", usage.adds)
	}
	if len(stream.events) < 2 || stream.events[len(stream.events)-1].GetType() != "done" {
		t.Fatalf("events = %+v, want successful answer + done", stream.events)
	}
	if len(sessions.appended) != 2 {
		t.Fatalf("session appended = %d, want 2", len(sessions.appended))
	}
}

func (f *faultUsage) CurrentDay() string { return "" }
