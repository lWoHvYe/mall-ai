package ai

import (
	"context"
	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"strings"
	"testing"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestChatRejectsTooLongMessage(t *testing.T) {
	svc := newTestService(t, fakeAgent{chunks: []*contract.Message{}}, &fakeSessions{}, fakeLimiter{allowed: true})
	stream := &fakeChatStream{ctx: context.Background()}
	err := svc.Chat(&aiv1.AIChatRequest{UserId: 7, Message: strings.Repeat("a", maxMessageRunes+1)}, stream)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("error = %v, want InvalidArgument", err)
	}
	if len(stream.events) != 0 {
		t.Fatalf("events = %+v, want none", stream.events)
	}
}

func TestSessionKeyIsScopedAndStable(t *testing.T) {
	derive := func(uid int64, sid string) string {
		sc, err := deriveSessionScope(uid, false, nil, "", sid)
		if err != nil {
			t.Fatal(err)
		}
		return sc.windowKey()
	}
	a := derive(7, "s1")
	b := derive(7, "s1")
	c := derive(8, "s1")
	if a != b {
		t.Fatalf("scope key unstable: %q vs %q", a, b)
	}
	if a == c {
		t.Fatal("scope key not user-scoped")
	}
	if !strings.HasPrefix(a, "ai:sess:v2:{7}:") {
		t.Fatalf("window key outside v2 namespace: %q", a)
	}
}
