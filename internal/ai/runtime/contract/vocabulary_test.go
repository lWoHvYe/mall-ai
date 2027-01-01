package contract

import (
	"testing"
	"time"
)

func TestEventAndCheckpointNeutralVocabulary(t *testing.T) {
	ev := Event{
		Type: "delta", Delta: "hi", Tool: "search_products", Error: "safe",
		DraftJSON: "{}", AttributionJSON: "{}", TurnID: "t-1",
		ActionID: "a-1", ActionType: "cart_draft",
	}
	if ev.Type != "delta" || ev.Delta != "hi" || ev.Tool != "search_products" || ev.Error != "safe" ||
		ev.DraftJSON != "{}" || ev.AttributionJSON != "{}" || ev.TurnID != "t-1" ||
		ev.ActionID != "a-1" || ev.ActionType != "cart_draft" {
		t.Fatalf("event vocabulary fields = %+v", ev)
	}
	binding := &BusinessBinding{
		DraftHash: "hash", TurnID: "t-1", ActionID: "a-1",
		OwnerID: 7, State: "STARTED", TTL: 30 * time.Minute,
	}
	cp := CheckpointHandle{
		ID: "cp-1", OwnerID: 7, State: []byte("runtime-state"),
		TTL: 30 * time.Minute, Binding: binding,
	}
	if cp.ID != "cp-1" || cp.OwnerID != 7 || string(cp.State) != "runtime-state" ||
		cp.TTL != 30*time.Minute || cp.Binding == nil ||
		cp.Binding.DraftHash != "hash" || cp.Binding.TurnID != "t-1" ||
		cp.Binding.ActionID != "a-1" || cp.Binding.OwnerID != 7 ||
		cp.Binding.State != "STARTED" || cp.Binding.TTL != 30*time.Minute {
		t.Fatalf("checkpoint vocabulary = %+v", cp)
	}
	var scope ScopeKey = "ai:sess"
	var state StateKey = "ai:hitl:cp"
	if scope == "" || state == "" {
		t.Fatal("scope/state keys must be typed and non-empty")
	}
}
