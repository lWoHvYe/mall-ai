package ai

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// TestAIServiceGRPCEntryChatAndSearchKnowledge exercises the registered gRPC
// service through a real gRPC server/client connection (in-process bufconn),
// not by calling Service methods directly.
func TestAIServiceGRPCEntryChatAndSearchKnowledge(t *testing.T) {
	agent := fakeAgent{chunks: []*contract.Message{{Role: contract.RoleAssistant, Content: "hello over grpc"}}}
	sessions := &fakeSessions{}
	svc := newTestService(t, agent, sessions, fakeLimiter{allowed: true})
	svc.rag = fakeRAG{}

	lis := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	aiv1.RegisterAIServiceServer(server, svc)
	go func() { _ = server.Serve(lis) }()
	t.Cleanup(func() {
		server.Stop()
		_ = lis.Close()
	})

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := aiv1.NewAIServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	reply, err := client.SearchKnowledge(ctx, &aiv1.KnowledgeSearchRequest{Query: "手机", Limit: 2})
	if err != nil {
		t.Fatalf("SearchKnowledge over gRPC: %v", err)
	}
	if len(reply.GetDocs()) != 1 || reply.GetDocs()[0].GetId() != "product:1002" {
		t.Fatalf("SearchKnowledge reply = %+v", reply)
	}

	stream, err := client.Chat(ctx, &aiv1.AIChatRequest{UserId: 7, SessionId: "grpc-entry", Message: "hi"})
	if err != nil {
		t.Fatalf("Chat over gRPC: %v", err)
	}
	var eventTypes []string
	var answer string
	for {
		ev, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Chat stream over gRPC: %v", err)
		}
		eventTypes = append(eventTypes, ev.GetType())
		answer += ev.GetDelta()
	}
	if answer != "hello over grpc" {
		t.Fatalf("answer = %q", answer)
	}
	if len(eventTypes) < 2 || eventTypes[len(eventTypes)-1] != "done" {
		t.Fatalf("event types = %v, want delta(s) then done", eventTypes)
	}
	if len(sessions.appended) != 2 {
		t.Fatalf("session appended = %d, want 2", len(sessions.appended))
	}
}
