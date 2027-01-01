package ai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/platform/apperr"
	"github.com/lWoHvYe/mall-ai/internal/platform/id"
	"github.com/lWoHvYe/mall-ai/internal/platform/metrics"

	"github.com/redis/go-redis/v9"
)

const hitlTTL = 30 * time.Minute

// redisCheckpointStore persists ADK interrupt state. The agent never holds
// approval state in memory, so a pod restart between start and confirm is safe.
type redisCheckpointStore struct {
	cache redis.UniversalClient
}

func (s *redisCheckpointStore) Get(ctx context.Context, checkpointID string) ([]byte, bool, error) {
	data, err := s.cache.Get(ctx, "ai:hitl:cp:"+checkpointID).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

func (s *redisCheckpointStore) Set(ctx context.Context, checkpointID string, data []byte) error {
	return s.cache.Set(ctx, "ai:hitl:cp:"+checkpointID, data, hitlTTL).Err()
}

// StartCampaignDraft builds a draft, runs it through ADK until the interrupt,
// and returns a checkpoint the admin can confirm later. No database write.
func (s *Service) StartCampaignDraft(ctx context.Context, req *aiv1.StartCampaignDraftRequest) (*aiv1.CampaignDraftReply, error) {
	if !s.cfg.Enabled {
		return nil, apperr.Unavailable("ai assistant is disabled", nil)
	}
	if s.cache == nil {
		return nil, apperr.Unavailable("hitl checkpoint storage is not configured", nil)
	}
	uid := req.GetUserId()
	if uid <= 0 {
		return nil, apperr.Unauthenticated("user id is required")
	}
	turnID := strings.TrimSpace(req.GetTurnId())
	actionID := strings.TrimSpace(req.GetActionId())
	if turnID == "" || actionID == "" {
		return nil, apperr.Invalid("campaign draft must reference an admin chat turn and action")
	}
	if s.turns == nil || s.actions == nil {
		return nil, apperr.Unavailable("turn action state is not configured", nil)
	}
	rec, ok, err := s.actions.Load(ctx, actionID)
	if err != nil {
		if errors.Is(err, errTurnStateCorrupt) {
			return nil, apperr.Conflict("campaign draft action is invalid")
		}
		return nil, apperr.Unavailable("read campaign draft action", err)
	}
	if !ok || rec.OwnerID != uid || !rec.Admin || rec.ActionType != turnActionCampaign {
		return nil, apperr.NotFound("campaign draft action not found")
	}
	if rec.TurnID != turnID {
		return nil, apperr.Conflict("campaign draft action does not belong to this turn")
	}
	marker, ok, err := s.turns.Done(ctx, uid, turnID)
	if err != nil {
		if errors.Is(err, errTurnStateCorrupt) {
			return nil, apperr.Conflict("campaign draft turn state is invalid")
		}
		return nil, apperr.Unavailable("read campaign draft turn", err)
	}
	if !ok {
		return nil, apperr.Conflict("campaign draft turn is not complete")
	}
	if marker.UserID != uid {
		return nil, apperr.NotFound("campaign draft action not found")
	}
	if !marker.Admin {
		return nil, apperr.Conflict("campaign draft turn is not an admin chat turn")
	}
	if rec.State != turnActionProposed {
		return nil, apperr.Conflict("campaign draft action was already used")
	}
	var out campaignDraftOutput
	if len(rec.Payload) == 0 || json.Unmarshal(rec.Payload, &out) != nil || rec.DraftHash == "" || draftOutputHash(&out) != rec.DraftHash {
		return nil, apperr.Conflict("campaign draft payload does not match its reviewed hash")
	}
	// Claim before creating the checkpoint: concurrent Start calls can create
	// at most one checkpoint, and a crash after the claim fails closed.
	claimed, err := s.actions.Claim(ctx, actionID)
	if err != nil {
		if errors.Is(err, errTurnStateCorrupt) {
			return nil, apperr.Conflict("campaign draft action is invalid")
		}
		return nil, apperr.Unavailable("claim campaign draft action", err)
	}
	if !claimed {
		return nil, apperr.Conflict("campaign draft action was already used")
	}
	checkpointID := fmt.Sprintf("%d-%s", uid, id.Event())
	// SPEC-0045 R1: model-driven review run through the retained production
	// assembly (provider + admin allowlist + guardrail settings captured by
	// NewService). Subject/audit ride the context for the gate & observability.
	flow, ferr := s.buildReviewFlow()
	if ferr != nil {
		return nil, apperr.Unavailable("build campaign draft review flow", ferr)
	}
	// The review run may legitimately call scoped READ tools (admin allowlist):
	// its ctx must carry the same server-injected identity the chat entry
	// installs. (Found by the stage-5 gate real-stack run: preview_campaign in
	// a review run failed "authenticated user is required" — the deterministic
	// agent never exercised tool paths, so unit scripts never covered it.)
	rctx := withUserID(contract.WithSubject(contract.WithAuditID(ctx, turnID), uid), uid)
	reason, rerr := flow.Start(rctx, checkpointID,
		contract.ReviewBinding{CheckpointID: checkpointID, DraftHash: rec.DraftHash}, string(rec.Payload))
	if rerr != nil {
		switch {
		case errors.Is(rerr, runtime.ErrNoInterrupt):
			return nil, apperr.Internal("campaign draft did not interrupt", rerr)
		case errors.Is(rerr, runtime.ErrOversizeCheckpoint):
			metrics.HitlValidationRejections.WithLabelValues("oversize").Inc()
			return nil, apperr.Unavailable("campaign draft review state exceeds cap", rerr)
		default:
			s.log.Warn("hitl review run failed", "checkpoint", checkpointID, "error", rerr)
			return nil, apperr.Unavailable("start campaign draft checkpoint state", rerr)
		}
	}
	s.log.Info("hitl review interrupted", "checkpoint", checkpointID, "reason", reason, "turn", turnID)
	if err := s.cache.Set(ctx, "ai:hitl:owner:"+checkpointID, uid, hitlTTL).Err(); err != nil {
		return nil, apperr.Unavailable("store hitl owner", err)
	}
	meta, _ := json.Marshal(map[string]string{
		"campaign_code": out.Campaign.Code, "rule_code": out.Rule.Code, "state": "INTERRUPTED",
		"draft_hash": rec.DraftHash, "turn_id": turnID, "action_id": actionID,
		"review_version": "v2", "reason_code": reason,
	})
	if err := s.cache.Set(ctx, "ai:hitl:meta:"+checkpointID, meta, hitlTTL).Err(); err != nil {
		return nil, apperr.Unavailable("store hitl draft binding", err)
	}
	return &aiv1.CampaignDraftReply{CheckpointId: checkpointID, DraftJson: string(rec.Payload)}, nil
}

func draftOutputHash(out *campaignDraftOutput) string {
	return hashDraftBinding(out.Campaign, out.Rule)
}

func requestDraftHash(c *aiv1.AICampaignDraft, r *aiv1.AIPromotionRuleDraft) string {
	return hashDraftBinding(campaignDraft{
		Code: c.GetCode(), Name: c.GetName(), Type: c.GetType(), Status: c.GetStatus(),
		StartAtUnix: c.GetStartAtUnix(), EndAtUnix: c.GetEndAtUnix(), Priority: c.GetPriority(),
		BudgetCent: c.GetBudgetCent(), PerUserLimit: c.GetPerUserLimit(), StackMode: c.GetStackMode(),
	}, promotionRuleDraft{
		Code: r.GetCode(), Name: r.GetName(), Type: r.GetType(), Status: r.GetStatus(),
		Priority: r.GetPriority(), Exclusive: r.GetExclusive(), StackGroup: r.GetStackGroup(),
		ScopeJSON: r.GetScopeJson(), ConditionExpr: r.GetConditionExpr(), EffectJSON: r.GetEffectJson(),
		MaxDiscountCent: r.GetMaxDiscountCent(), BudgetCent: r.GetBudgetCent(),
		PerUserLimit: r.GetPerUserLimit(), AllowWithCoupon: r.GetAllowWithCoupon(),
		StartAtUnix: r.GetStartAtUnix(), EndAtUnix: r.GetEndAtUnix(),
	})
}

func hashDraftBinding(c campaignDraft, r promotionRuleDraft) string {
	raw, _ := json.Marshal(struct {
		Campaign campaignDraft      `json:"campaign"`
		Rule     promotionRuleDraft `json:"rule"`
	}{c, r})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s *Service) validateDraftCheckpoint(ctx context.Context, uid int64, checkpointID, campaignCode, ruleCode string, draftHash string) error {
	if !strings.HasPrefix(checkpointID, strconv.FormatInt(uid, 10)+"-") {
		metrics.HitlValidationRejections.WithLabelValues("owner").Inc()
		return apperr.Forbidden("checkpoint belongs to another admin")
	}
	owner, err := s.cache.Get(ctx, "ai:hitl:owner:"+checkpointID).Int64()
	if errors.Is(err, redis.Nil) {
		metrics.HitlValidationRejections.WithLabelValues("missing").Inc()
		return apperr.NotFound("checkpoint not found or expired")
	}
	if err != nil {
		return apperr.Unavailable("read hitl owner", err)
	}
	if owner != uid {
		metrics.HitlValidationRejections.WithLabelValues("owner").Inc()
		return apperr.Forbidden("checkpoint belongs to another admin")
	}
	raw, err := s.cache.Get(ctx, "ai:hitl:meta:"+checkpointID).Bytes()
	if errors.Is(err, redis.Nil) {
		metrics.HitlValidationRejections.WithLabelValues("missing").Inc()
		return apperr.NotFound("reviewed draft binding not found or expired")
	}
	if err != nil {
		return apperr.Unavailable("read hitl draft binding", err)
	}
	var binding map[string]string
	if err := json.Unmarshal(raw, &binding); err != nil || binding["draft_hash"] == "" || binding["campaign_code"] == "" || binding["rule_code"] == "" {
		metrics.HitlValidationRejections.WithLabelValues("corrupt").Inc()
		return apperr.Conflict("reviewed draft binding is invalid; restart the draft")
	}
	if campaignCode != binding["campaign_code"] || ruleCode != binding["rule_code"] || draftHash != binding["draft_hash"] {
		metrics.HitlValidationRejections.WithLabelValues("corrupt").Inc()
		return apperr.Conflict("confirm payload does not match the reviewed draft")
	}
	if binding["state"] == "SAVED" {
		return nil
	}
	if binding["turn_id"] == "" || binding["action_id"] == "" {
		return apperr.Conflict("reviewed draft has no turn action binding; restart the draft")
	}
	if exists, err := s.cache.Exists(ctx, "ai:hitl:cp:"+checkpointID).Result(); err != nil {
		return apperr.Unavailable("read hitl checkpoint", err)
	} else if exists == 0 {
		metrics.HitlValidationRejections.WithLabelValues("missing").Inc()
		return apperr.NotFound("checkpoint not found or expired")
	}
	return nil
}

// CheckCampaignDraft validates binding without consuming the checkpoint; the
// BFF calls it before its business write and closes the checkpoint afterwards.
func (s *Service) CheckCampaignDraft(ctx context.Context, req *aiv1.ResumeCampaignDraftRequest) (*aiv1.Empty, error) {
	if s.cache == nil {
		return nil, apperr.Unavailable("hitl checkpoint storage is not configured", nil)
	}
	uid := req.GetUserId()
	checkpointID := strings.TrimSpace(req.GetCheckpointId())
	if uid <= 0 || checkpointID == "" {
		return nil, apperr.Invalid("user_id and checkpoint_id are required")
	}
	if err := s.validateDraftCheckpoint(ctx, uid, checkpointID, req.GetCampaignCode(), req.GetRuleCode(), requestDraftHash(req.GetCampaign(), req.GetRule())); err != nil {
		return nil, err
	}
	if err := s.transitionDraftState(ctx, checkpointID, "INTERRUPTED,FAILED", "CONFIRMING", ""); err != nil {
		return nil, err
	}
	return &aiv1.Empty{}, nil
}

// hitlStateTransitionCAS moves the audit state in one Redis script. A plain
// read/modify/write lets two concurrent confirms lose an update, resurrect a
// SAVED checkpoint, or overwrite a FAILED reason; the script compares the
// current state and writes atomically. Return codes:
//
//	1  transitioned (or already in the target state)
//	0  already SAVED; terminal no-op
//	-1 checkpoint meta is gone
//	-2 meta is corrupt
//	-3 current state is not an allowed source
var hitlStateTransitionCAS = redis.NewScript(`
local raw = redis.call('get', KEYS[1])
if not raw then return -1 end
local decoded, meta = pcall(cjson.decode, raw)
if not decoded or type(meta) ~= 'table' then return -2 end
local from = {}
for state in string.gmatch(ARGV[1], '[^,]+') do from[state] = true end
local to = ARGV[2]
local current = meta['state'] or ''
if current == 'SAVED' then return 0 end
if current == to then return 1 end
if not from[current] then return -3 end
meta['state'] = to
if to == 'FAILED' then
  meta['failure_reason'] = ARGV[3]
else
  meta['failure_reason'] = ''
end
redis.call('set', KEYS[1], cjson.encode(meta), 'keepttl')
return 1
`)

func (s *Service) transitionDraftState(ctx context.Context, checkpointID, from, to, reason string) error {
	result, err := hitlStateTransitionCAS.Run(ctx, s.cache,
		[]string{"ai:hitl:meta:" + checkpointID}, from, to, reason).Int64()
	if err != nil {
		return apperr.Unavailable("transition hitl state", err)
	}
	switch result {
	case 0, 1:
		return nil
	case -1:
		metrics.HitlValidationRejections.WithLabelValues("missing").Inc()
		return apperr.NotFound("reviewed draft binding not found or expired")
	case -2:
		metrics.HitlValidationRejections.WithLabelValues("corrupt").Inc()
		return apperr.Conflict("reviewed draft binding is invalid; restart the draft")
	default:
		metrics.HitlValidationRejections.WithLabelValues("state").Inc()
		return apperr.Conflict("checkpoint is not awaiting confirmation")
	}
}

func (s *Service) readDraftState(ctx context.Context, checkpointID string) (map[string]string, error) {
	raw, err := s.cache.Get(ctx, "ai:hitl:meta:"+checkpointID).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, apperr.NotFound("reviewed draft binding not found or expired")
	}
	if err != nil {
		return nil, apperr.Unavailable("read hitl state", err)
	}
	var meta map[string]string
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, apperr.Conflict("reviewed draft binding is invalid; restart the draft")
	}
	return meta, nil
}

// ResumeCampaignDraft closes a checkpoint after the BFF saved the draft. It
// binds the checkpoint to the admin who started it and is one-shot.
func (s *Service) ResumeCampaignDraft(ctx context.Context, req *aiv1.ResumeCampaignDraftRequest) (*aiv1.Empty, error) {
	if s.cache == nil {
		return nil, apperr.Unavailable("hitl checkpoint storage is not configured", nil)
	}
	uid := req.GetUserId()
	checkpointID := strings.TrimSpace(req.GetCheckpointId())
	if uid <= 0 || checkpointID == "" {
		return nil, apperr.Invalid("user_id and checkpoint_id are required")
	}
	if err := s.validateDraftCheckpoint(ctx, uid, checkpointID, req.GetCampaignCode(), req.GetRuleCode(), requestDraftHash(req.GetCampaign(), req.GetRule())); err != nil {
		return nil, err
	}
	// A repeated confirm after SAVED is a no-op; the BFF returns the existing
	// campaign/rule via its code lookup.
	meta, err := s.readDraftState(ctx, checkpointID)
	if err != nil {
		return nil, err
	}
	if meta["state"] == "SAVED" {
		return &aiv1.Empty{}, s.closeDraftCheckpoint(ctx, checkpointID)
	}
	// CAS guard: FAILED must go through Check (FAILED -> CONFIRMING) before a
	// retry can resume. Duplicate concurrent confirms that both observe
	// CONFIRMING are allowed and converge on SAVED.
	if err := s.transitionDraftState(ctx, checkpointID, "CONFIRMING", "CONFIRMING", ""); err != nil {
		return nil, err
	}
	// R4 cliff primary judge (data-model §1): review_version must be v2 on
	// the effective CONFIRMING path. SAVED short-circuit above is untouched
	// (MJ-03 order: no-op idempotency has priority).
	if meta["review_version"] != "v2" {
		metrics.HitlValidationRejections.WithLabelValues("version").Inc()
		return nil, apperr.Conflict("checkpoint review form is not supported; restart the draft")
	}
	flow, ferr := s.buildReviewFlow()
	if ferr != nil {
		return nil, apperr.Unavailable("build campaign draft review flow", ferr)
	}
	err = flow.Resume(withUserID(contract.WithSubject(contract.WithAuditID(ctx, meta["turn_id"]), uid), uid), checkpointID)
	if err != nil {
		// A concurrent confirm may have closed the checkpoint first; if the
		// state is already SAVED the business write is committed, so report
		// success instead of a misleading resume failure.
		if current, readErr := s.readDraftState(ctx, checkpointID); readErr == nil && current["state"] == "SAVED" {
			return &aiv1.Empty{}, s.closeDraftCheckpoint(ctx, checkpointID)
		}
		if errors.Is(err, runtime.ErrOversizeCheckpoint) {
			metrics.HitlValidationRejections.WithLabelValues("oversize").Inc()
		}
		return nil, apperr.Unavailable("resume campaign draft checkpoint state", err)
	}
	// CAS CONFIRMING -> SAVED. A concurrent request that already saved returns
	// the terminal no-op (0); either way the checkpoint is then closed.
	if err := s.transitionDraftState(ctx, checkpointID, "CONFIRMING", "SAVED", ""); err != nil {
		return nil, err
	}
	return &aiv1.Empty{}, s.closeDraftCheckpoint(ctx, checkpointID)
}

func (s *Service) closeDraftCheckpoint(ctx context.Context, checkpointID string) error {
	if err := s.cache.Del(ctx, "ai:hitl:cp:"+checkpointID).Err(); err != nil {
		return apperr.Unavailable("close hitl checkpoint", err)
	}
	return nil
}

// AbortCampaignDraft records a failed confirmation without deleting the
// review checkpoint. A later Check can move FAILED -> CONFIRMING and retry.
func (s *Service) AbortCampaignDraft(ctx context.Context, req *aiv1.AbortCampaignDraftRequest) (*aiv1.Empty, error) {
	if s.cache == nil {
		return nil, apperr.Unavailable("hitl checkpoint storage is not configured", nil)
	}
	uid, checkpointID := req.GetUserId(), strings.TrimSpace(req.GetCheckpointId())
	if uid <= 0 || checkpointID == "" {
		return nil, apperr.Invalid("user_id and checkpoint_id are required")
	}
	owner, err := s.cache.Get(ctx, "ai:hitl:owner:"+checkpointID).Int64()
	if errors.Is(err, redis.Nil) {
		return nil, apperr.NotFound("checkpoint not found or expired")
	}
	if err != nil {
		return nil, apperr.Unavailable("read hitl owner", err)
	}
	if owner != uid {
		return nil, apperr.Forbidden("checkpoint belongs to another admin")
	}
	// CAS to FAILED keeps the reason atomic with the state change and refuses
	// to regress a checkpoint that a concurrent confirm already saved.
	if err := s.transitionDraftState(ctx, checkpointID, "INTERRUPTED,CONFIRMING", "FAILED", strings.TrimSpace(req.GetReason())); err != nil {
		return nil, err
	}
	return &aiv1.Empty{}, nil
}
