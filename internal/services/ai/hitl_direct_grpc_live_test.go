//go:build live

package ai

// Direct mall-ai gRPC live-stack proof (stage-5 gate 2). Guards the SERVER
// chain independently of the admin BFF 1s default-timeout wall (cross-repo
// brief: specs/0045-hitl-v2/cross-repo/bff-ai-timeout.md).
//
// Usage:
//   TEST_AI_DIRECT=1 go test -tags live -count=1 -run TestDirectGRPCHITL ./internal/services/ai/

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/encoding/protojson"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
)

func TestDirectGRPCHITL(t *testing.T) {
	if os.Getenv("TEST_AI_DIRECT") == "" {
		t.Skip("set TEST_AI_DIRECT=1")
	}
	conn, err := grpc.NewClient("127.0.0.1:9011", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := aiv1.NewAIServiceClient(conn)
	uid := int64(1)
	sess := "direct-" + time.Now().Format("150405")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// admin chat -> campaign draft action (direct, 120s budget)
	stream, err := c.Chat(ctx, &aiv1.AIChatRequest{UserId: uid, Admin: true, SessionId: sess, Message: "建草案：编码 AI-DIR-1，名称 直连测试满减，门槛 100 元，立减 10 元，3 天，只创建草案"})
	if err != nil {
		t.Fatal(err)
	}
	var turn, action, draftJSON string
	for {
		ev, e := stream.Recv()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		if ev.GetType() == "draft" {
			turn, action, draftJSON = ev.GetTurnId(), ev.GetActionId(), ev.GetDraftJson()
		}
	}
	if turn == "" || action == "" {
		t.Fatal("no draft action from live chat")
	}
	var out struct {
		Campaign json.RawMessage `json:"campaign"`
		Rule     json.RawMessage `json:"rule"`
	}
	_ = json.Unmarshal([]byte(draftJSON), &out)

	rep, err := c.StartCampaignDraft(ctx, &aiv1.StartCampaignDraftRequest{UserId: uid, TurnId: turn, ActionId: action})
	if err != nil {
		t.Fatalf("live start: %v", err)
	}
	cp := rep.GetCheckpointId()
	client := redis.NewClient(&redis.Options{Addr: os.Getenv("AI_STACK_REDIS")})
	defer client.Close()
	raw, err := client.Get(ctx, "ai:hitl:meta:"+cp).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]string
	_ = json.Unmarshal(raw, &meta)
	if meta["state"] != "INTERRUPTED" || meta["review_version"] != "v2" {
		t.Fatalf("meta=%v", meta)
	}
	t.Logf("LIVE checkpoint: cp=%s reason=%s", cp, meta["reason_code"])
	_ = out
	// check + resume via direct client with same draft payload
	campaign := &aiv1.AICampaignDraft{}
	rule := &aiv1.AIPromotionRuleDraft{}
	if err := protojson.Unmarshal(out.Campaign, campaign); err != nil {
		t.Fatalf("decode campaign: %v", err)
	}
	if err := protojson.Unmarshal(out.Rule, rule); err != nil {
		t.Fatalf("decode rule: %v", err)
	}
	// diagnostic diff (gate-2): request-side rehash vs reviewed draft
	reqHash := requestDraftHash(campaign, rule)
	t.Logf("recomputed=%s meta=%s", reqHash, meta["draft_hash"])
	if reqHash != meta["draft_hash"] {
		prettyReq, _ := protojson.MarshalOptions{Multiline: false}.Marshal(campaign)
		t.Logf("campaign-side=%s\nraw-draft=%s", prettyReq, string(out.Campaign))
		prettyR, _ := protojson.Marshal(rule)
		t.Logf("rule-side=%s\nraw-rule=%s", prettyR, string(out.Rule))
	}
	if _, err := c.CheckCampaignDraft(ctx, &aiv1.ResumeCampaignDraftRequest{UserId: uid, CheckpointId: cp, CampaignCode: campaign.GetCode(), RuleCode: rule.GetCode(), Campaign: campaign, Rule: rule}); err != nil {
		t.Fatalf("live check: %v", err)
	}
	if _, err := c.ResumeCampaignDraft(ctx, &aiv1.ResumeCampaignDraftRequest{UserId: uid, CheckpointId: cp, CampaignCode: campaign.GetCode(), RuleCode: rule.GetCode(), Campaign: campaign, Rule: rule}); err != nil {
		t.Fatalf("live resume: %v", err)
	}
	raw2, _ := client.Get(ctx, "ai:hitl:meta:"+cp).Bytes()
	var meta2 map[string]string
	_ = json.Unmarshal(raw2, &meta2)
	if meta2["state"] != "SAVED" {
		t.Fatalf("post resume meta=%v", meta2)
	}
	t.Log("DIRECT-GRPC HITL LIVE CHAIN: OK (chat -> suspend -> checkpoint agent-state -> check -> resume -> SAVED)")
}
