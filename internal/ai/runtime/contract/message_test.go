package contract

import (
	"errors"
	"io"
	"testing"
)

func TestMessageConstructorsAndStream(t *testing.T) {
	u := UserMessage("hi")
	if u.Role != RoleUser || u.Content != "hi" {
		t.Fatalf("user message = %+v", u)
	}
	s := SystemMessage("sys")
	if s.Role != RoleSystem || s.Content != "sys" {
		t.Fatalf("system message = %+v", s)
	}
	a := AssistantMessage("ok", nil)
	if a.Role != RoleAssistant || a.Content != "ok" {
		t.Fatalf("assistant message = %+v", a)
	}
	tm := ToolMessage("result", "id-1", WithToolName("draft_cart"))
	if tm.Role != RoleTool || tm.Content != "result" || tm.ToolCallID != "id-1" || tm.ToolName != "draft_cart" {
		t.Fatalf("tool message = %+v", tm)
	}
	stream := StreamFromSlice([]*Message{u, a})
	for i := 0; i < 2; i++ {
		m, err := stream.Recv()
		if err != nil || m == nil {
			t.Fatalf("recv %d: m=%v err=%v", i, m, err)
		}
	}
	if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("expected EOF, got %v", err)
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
}
