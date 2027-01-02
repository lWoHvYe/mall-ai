package ai

import (
	"encoding/json"
	"fmt"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/guardrails"
)

// SPEC-0041 v2 payload helpers (contracts/ai/cb/wire-mapping.md, frozen draft
// e52bc1c; ADR-0004 decision 4). Structured payloads travel exclusively in
// AIChatEvent.payload_json; no existing v1 field carries a second meaning
// (FR-011).

// toolResultSummary derives a count/shape digest of a tool result. It NEVER
// embeds raw payload content (order numbers, phones, addresses, model-facing
// text stay out of the summary), so the event is PII-redacted by
// construction. A tool MAY carry its own "summary" string, but it is NOT
// trusted blindly (CODE-REVIEW BL-03 / open-work F1 closure): the shape goes
// through guardrails.TrustSummary (short count/kind digests; markup, URLs and
// long digit runs reject); untrusted summaries fall through to the
// server-side count digests below, which never echo tool-authored text.
// truncated marks that the source payload exceeded the budget.
func toolResultSummary(name, raw string) (summary string, truncated bool) {
	truncated = len([]rune(raw)) > 256
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err == nil {
		if s, ok := jsonString(fields, "summary"); ok && guardrails.TrustSummary(s) {
			if r := []rune(s); len(r) > 256 {
				return string(r[:256]), true
			}
			return s, truncated
		}
		if n, ok := jsonArrayOf(fields, "products"); ok {
			return fmt.Sprintf("找到 %d 件商品", n), truncated
		}
		if n, ok := jsonArrayOf(fields, "orders"); ok {
			return fmt.Sprintf("%d 个订单", n), truncated
		}
		if n, ok := jsonArrayOf(fields, "after_sales"); ok {
			return fmt.Sprintf("%d 条售后", n), truncated
		}
		if n, ok := jsonArrayOf(fields, "stocks"); ok {
			return fmt.Sprintf("%d 个 SKU", n), truncated
		}
		if n, ok := jsonArrayOf(fields, "results"); ok {
			return fmt.Sprintf("命中 %d 条资料", n), truncated
		}
		if n, ok := jsonArrayOf(fields, "items"); ok && name == "draft_cart" {
			return fmt.Sprintf("购物车草案含 %d 项", n), truncated
		}
	}
	switch name {
	case "draft_cart":
		return "购物车草案已生成", truncated
	case "draft_campaign":
		return "活动草案已生成", truncated
	case "preview_campaign":
		return "优惠试算完成", truncated
	case "search_policy":
		return "已返回规则说明", truncated
	case "search_knowledge":
		return "命中资料结果", truncated
	default:
		return "已完成查询", truncated
	}
}

func jsonString(fields map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := fields[key]
	if !ok {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

func jsonArrayOf(fields map[string]json.RawMessage, key string) (int, bool) {
	raw, ok := fields[key]
	if !ok {
		return 0, false
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil {
		return 0, false
	}
	return len(arr), true
}

// withAgent adds the observation-only attribution key to a payload object
// (SPEC-0046 Q2=A: payload.agent; absent = entry; never authorization, AI-3).
func withAgent(payloadJSON, agent string) string {
	if agent == "" || payloadJSON == "" {
		return payloadJSON
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payloadJSON), &m); err != nil {
		return payloadJSON
	}
	enc, err := json.Marshal(agent)
	if err != nil {
		return payloadJSON
	}
	m["agent"] = enc
	out, err := json.Marshal(m)
	if err != nil {
		return payloadJSON
	}
	return string(out)
}

// attributionPayload is the minimal payload carrier for event types that
// otherwise have no payload object (delta/draft): {"agent": "..."} only.
func attributionPayload(agent string) string {
	if agent == "" {
		return ""
	}
	// marshal (never concat): producer-side normalization is the closed enum
	// TODAY, but the payload boundary re-validates by construction (MJ-5).
	enc, err := json.Marshal(map[string]string{"agent": agent})
	if err != nil {
		return ""
	}
	return string(enc)
}

// toolCallPayload is the cb tool_call envelope: {"name","arguments"}.
func toolCallPayload(toolName, arguments string) string {
	raw, err := json.Marshal(map[string]string{"name": toolName, "arguments": arguments})
	if err != nil {
		return ""
	}
	return string(raw)
}

// toolResultPayload is the cb tool_result envelope:
// {"name","ok","summary","truncated"}.
// denialNotice recognizes the gate's structured denial payload so the
// tool_result event exposes the rule (audit visibility, SPEC-0044 FR-005/006);
// ok is forced false for denial shapes.
func denialNotice(raw string) (string, bool) {
	var d struct {
		Denied bool   `json:"denied"`
		Rule   string `json:"rule"`
	}
	if err := json.Unmarshal([]byte(raw), &d); err != nil || !d.Denied {
		return "", false
	}
	return d.Rule, true
}

func toolResultPayload(name string, ok bool, raw string) string {
	if rule, denied := denialNotice(raw); denied {
		encoded, err := json.Marshal(map[string]any{
			"name": name, "ok": false,
			"summary": "策略拒绝(" + rule + ")", "truncated": false,
		})
		if err == nil {
			return string(encoded)
		}
	}
	summary, truncated := toolResultSummary(name, raw)
	encoded, err := json.Marshal(map[string]any{
		"name": name, "ok": ok, "summary": summary, "truncated": truncated,
	})
	if err != nil {
		return ""
	}
	return string(encoded)
}

// usagePayload is the cb usage envelope. Values must be the same counters the
// metrics/recordUsage path persists (D2 single source); cost follows the
// recordUsage formula so stream and accounting can never diverge.
func usagePayload(promptTokens, completionTokens, pricePromptPer1K, priceCompletion int64) string {
	cost := (promptTokens*pricePromptPer1K + completionTokens*priceCompletion) / 1000
	if cost < 0 {
		cost = 0
	}
	encoded, err := json.Marshal(map[string]any{
		"prompt_tokens":     promptTokens,
		"completion_tokens": completionTokens,
		"total_tokens":      promptTokens + completionTokens,
		"cost_cents":        cost,
	})
	if err != nil {
		return ""
	}
	return string(encoded)
}
