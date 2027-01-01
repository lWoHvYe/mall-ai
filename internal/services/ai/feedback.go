package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/platform/apperr"
	"github.com/lWoHvYe/mall-ai/internal/platform/metrics"
)

type feedbackEntry struct {
	UserID    int64  `json:"user_id"`
	SessionID string `json:"session_id"`
	// FeedbackScope carries the SPEC-0043 FR-011 attribution (one of: exact
	// scope_id+surface; candidates+ambiguous; unresolved; plus conflict flag).
	FeedbackScope *feedbackScope `json:"feedback_scope,omitempty"`
	Rating        int32          `json:"rating"`
	Comment       string         `json:"comment,omitempty"`
	Provider      string         `json:"provider"`
	Model         string         `json:"model"`
	PromptVersion string         `json:"prompt_version"`
	CreatedAt     int64          `json:"created_at"`
}

// SubmitFeedback stores an explicit helpful/not-helpful rating. Identity comes
// from the request context; the body cannot choose another user.
func (s *Service) SubmitFeedback(ctx context.Context, req *aiv1.AIFeedbackRequest) (*aiv1.Empty, error) {
	uid := req.GetUserId()
	if uid <= 0 {
		return nil, apperr.Unauthenticated("user id is required")
	}
	if req.GetRating() != 1 && req.GetRating() != -1 {
		return nil, apperr.Invalid("rating must be 1 or -1")
	}
	if s.cache == nil {
		return nil, apperr.Unavailable("feedback storage is not configured", nil)
	}
	comment := strings.TrimSpace(req.GetComment())
	if len(comment) > 500 {
		return nil, apperr.Invalid("comment must be at most 500 characters")
	}
	// SPEC-0043 FR-011: scope attribution fields alongside the preserved
	// session_id (D3 row 5).
	entry := feedbackEntry{
		UserID: uid, SessionID: strings.TrimSpace(req.GetSessionId()),
		Rating: req.GetRating(), Comment: comment,
		Provider: s.cfg.Provider, Model: s.cfg.Model, PromptVersion: promptVersion,
		CreatedAt:     time.Now().Unix(),
		FeedbackScope: s.resolveFeedbackScope(ctx, uid, req),
	}
	payload, err := json.Marshal(entry)
	if err != nil {
		return nil, apperr.Internal("encode feedback", err)
	}
	key := "ai:feedback:" + time.Now().UTC().Format("20060102")
	if err := s.cache.RPush(ctx, key, payload).Err(); err != nil {
		return nil, apperr.Unavailable("store feedback: "+err.Error(), err)
	}
	_ = s.cache.Expire(ctx, key, 90*24*time.Hour).Err()
	rating := "helpful"
	if req.GetRating() < 0 {
		rating = "not_helpful"
	}
	metrics.AIFeedback.WithLabelValues(rating).Inc()
	return &aiv1.Empty{}, nil
}

// FeedbackSummary aggregates the last N UTC days of explicit ratings. Lists are
// capped per day so an abusive client cannot make the admin query unbounded.
func (s *Service) FeedbackSummary(ctx context.Context, req *aiv1.FeedbackSummaryRequest) (*aiv1.FeedbackSummaryReply, error) {
	if s.cache == nil {
		return nil, apperr.Unavailable("feedback storage is not configured", nil)
	}
	days := int(req.GetDays())
	if days <= 0 {
		days = 7
	}
	if days > 30 {
		days = 30
	}
	reply := &aiv1.FeedbackSummaryReply{}
	now := time.Now().UTC()
	for i := days - 1; i >= 0; i-- {
		day := now.AddDate(0, 0, -i).Format("20060102")
		values, err := s.cache.LRange(ctx, "ai:feedback:"+day, 0, 4999).Result()
		if err != nil {
			return nil, apperr.Unavailable("read feedback: "+err.Error(), err)
		}
		summary := &aiv1.FeedbackDaySummary{Day: day}
		for _, raw := range values {
			var entry feedbackEntry
			if err := json.Unmarshal([]byte(raw), &entry); err != nil {
				continue
			}
			if entry.Rating > 0 {
				summary.Helpful++
				reply.Helpful++
			} else if entry.Rating < 0 {
				summary.NotHelpful++
				reply.NotHelpful++
				if entry.Comment != "" && len(reply.NotHelpfulComments) < 50 {
					reply.NotHelpfulComments = append(reply.NotHelpfulComments, &aiv1.FeedbackComment{
						Day: day, Comment: entry.Comment,
					})
				}
			}
			reply.Total++
		}
		reply.Days = append(reply.Days, summary)
	}
	return reply, nil
}

// feedbackScope is the value-side of D3 row 5: scope dimensions added while
// the raw client session_id field stays untouched.
type feedbackScope struct {
	Surface         string   `json:"surface,omitempty"`
	ScopeID         string   `json:"scope_id,omitempty"`
	ScopeCandidates []string `json:"scope_candidates,omitempty"`
	ScopeAmbiguous  bool     `json:"scope_ambiguous,omitempty"`
	ScopeUnresolved bool     `json:"scope_unresolved,omitempty"`
	ScopeConflict   bool     `json:"scope_conflict,omitempty"`
	Source          string   `json:"source"` // request|sidecar|none
}

// resolveFeedbackScope implements the FR-011 decision order.
func (s *Service) resolveFeedbackScope(ctx context.Context, uid int64, req *aiv1.AIFeedbackRequest) *feedbackScope {
	out := &feedbackScope{Source: "none", ScopeUnresolved: true}
	if s.cache == nil {
		return out
	}
	sid := strings.TrimSpace(req.GetSessionId())
	explicit := req.GetAdmin() || req.GetContext() != nil
	var explicitScope *SessionScope
	if explicit {
		if sc, err := deriveSessionScope(uid, req.GetAdmin(), req.GetContext(), s.cfg.RuntimeNS, sid); err == nil {
			explicitScope = &sc
		}
	}
	// sidecar facts (server-recorded windows for this uid+sid)
	members, err := s.cache.SMembers(ctx, fmt.Sprintf("ai:sess:v2:{%d}:by-sid:%s", uid, sidSHA12(sid))).Result()
	if err == nil {
		var alive []sidecarTuple
		for _, m := range members {
			var t sidecarTuple
			if json.Unmarshal([]byte(m), &t) == nil && t.ScopeID != "" {
				if n, _ := s.cache.Exists(ctx, fmt.Sprintf("ai:sess:v2:{%d}:%s", uid, t.ScopeID)).Result(); n == 1 {
					alive = append(alive, t)
				}
			}
		}
		if explicitScope != nil {
			es := explicitScope.ScopeID()
			out.Surface, out.ScopeID, out.Source = explicitScope.Surface, es, "request"
			out.ScopeUnresolved = false
			for _, t := range alive {
				if t.ScopeID != es {
					out.ScopeConflict = true
				}
			}
			return out
		}
		switch len(alive) {
		case 0:
			// keep unresolved
		case 1:
			out.Surface, out.ScopeID, out.Source = alive[0].Surface, alive[0].ScopeID, "sidecar"
			out.ScopeUnresolved = false
		default:
			out.Source = "sidecar"
			out.ScopeAmbiguous = true
			for _, t := range alive {
				out.ScopeCandidates = append(out.ScopeCandidates, t.ScopeID)
			}
		}
		return out
	}
	if explicitScope != nil {
		out.Surface, out.ScopeID, out.Source = explicitScope.Surface, explicitScope.ScopeID(), "request"
		out.ScopeUnresolved = false
	}
	return out
}
