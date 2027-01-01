package ai

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/platform/apperr"
	"github.com/lWoHvYe/mall-ai/internal/platform/metrics"
)

type feedbackEntry struct {
	UserID        int64  `json:"user_id"`
	SessionID     string `json:"session_id"`
	Rating        int32  `json:"rating"`
	Comment       string `json:"comment,omitempty"`
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	PromptVersion string `json:"prompt_version"`
	CreatedAt     int64  `json:"created_at"`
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
	entry := feedbackEntry{
		UserID: uid, SessionID: strings.TrimSpace(req.GetSessionId()),
		Rating: req.GetRating(), Comment: comment,
		Provider: s.cfg.Provider, Model: s.cfg.Model, PromptVersion: promptVersion,
		CreatedAt: time.Now().Unix(),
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
