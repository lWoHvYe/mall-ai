package runtime

import (
	"context"
	"encoding/json"
	"strings"

	einotool "github.com/cloudwego/eino/components/tool"
	toolutils "github.com/cloudwego/eino/components/tool/utils"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// review_tool.go — SPEC-0045 R1/R2: the interrupt PRODUCER of the model-driven
// review run. The model decides, via this tool, that a draft needs human
// approval; first execution suspends the run through the framework interrupt
// (checkpoint persisted), replay after Resume recognizes the prior suspension
// through tool.GetInterruptState and returns a deterministic terminal token —
// no refusal feedback is ever re-fed to the model (R3), and the tool carries
// no business side effects (AI-2).

// ReviewToolName is the fixed tool identity (also gate-allowlisted for the
// admin surface in guardrails/policy.go).
const ReviewToolName = "request_admin_review"

// ReviewConfirmedToken is the deterministic replay result (R2/R3: state
// finality only; the model merely ends its run on it).
const ReviewConfirmedToken = "REVIEW_CONFIRMED"

var reviewReasons = map[string]bool{"policy": true, "pricing": true, "identity": true, "other": true}

// NewReviewInterruptTool builds the neutral contract.Tool wrapping the eino
// inferred tool. Interrupt info is a PRIMITIVE JSON STRING (research R-1/MJ-04
// hardening): checkpoint encoding runs interrupt payloads through gob
// interface encoding — an unregistered map[string]string FAILS the save
// (empirically caught by T003); a plain string is natively encodable, so we
// JSON-encode a map instead of registering types. Reference-only fields, no
// draft body, no custom registered struct type.
func NewReviewInterruptTool() (contract.Tool, error) {
	it, err := toolutils.InferTool(ReviewToolName,
		"Request suspension of this draft for human review. Call when the draft requires admin approval before taking effect; provide the reason code only.",
		func(ctx context.Context, in struct {
			Reason     string `json:"reason" jsonschema:"description=policy or pricing or identity or other"`
			SummaryRef string `json:"summary_ref,omitempty" jsonschema:"description=optional short reference to the draft under review"`
		}) (string, error) {
			if wasInterrupted, _, _ := einotool.GetInterruptState[map[string]any](ctx); wasInterrupted {
				return ReviewConfirmedToken, nil
			}
			reason := strings.ToLower(strings.TrimSpace(in.Reason))
			if !reviewReasons[reason] {
				reason = "other"
			}
			b := contract.ReviewBindingFrom(ctx)
			info := map[string]string{
				"checkpoint_id": b.CheckpointID,
				"draft_hash":    b.DraftHash,
				"reason_code":   reason,
				"surface":       "campaign_review",
			}
			// summary_ref joins the reference surface capped + control-clean
			// (data-model §3; reference only — never draft body).
			if sr := strings.TrimSpace(in.SummaryRef); sr != "" {
				r := []rune(sr)
				if len(r) > 64 {
					r = r[:64]
				}
				info["summary_ref"] = string(r)
			}
			encoded, err := json.Marshal(info)
			if err != nil {
				return "", err
			}
			return "", einotool.Interrupt(ctx, string(encoded))
		})
	if err != nil {
		return nil, err
	}
	return &inferredTool{inner: it, name: ReviewToolName}, nil
}
