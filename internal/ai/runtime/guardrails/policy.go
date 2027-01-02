package guardrails

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// Surfaces for the action gate (SPEC-0044 Q3=a). The table is CODE (no hot
// reload); refusal is a structured denial the model can see and re-answer.
const (
	SurfaceCustomer = "customer"
	SurfaceAdmin    = "admin"
)

// DenialPayload is the single refusal shape returned to the model (FR-005).
type DenialPayload struct {
	Denied  bool   `json:"denied"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

// DenialJSON renders the payload.
func DenialJSON(ruleID, message string) string {
	b, err := json.Marshal(DenialPayload{Denied: true, Rule: ruleID, Message: message})
	if err != nil {
		return `{"denied":true,"rule":"GD-AX-99","message":"denied"}`
	}
	return string(b)
}

var (
	surfaceTools = map[string]map[string]bool{
		SurfaceCustomer: {
			// SPEC-0046: domain DISPATCH pseudo-tools (AgentTool surface).
			// They execute no business effect themselves — children re-enter
			// this same gate for their real tools — but they must be
			// surface-scoped so cross-surface dispatch is denied (GD-AX-01).
			"product": true, "order_aftersales": true, "marketing": true,
			"search_products": true, "get_product": true,
			"list_my_orders": true, "get_my_order": true,
			"list_my_after_sales": true, "get_my_after_sale": true,
			"search_policy": true, "search_knowledge": true,
			"preview_campaign": true, "draft_cart": true,
		},
		SurfaceAdmin: {
			// SPEC-0046: admin-side domain dispatch pseudo-tools (see above).
			"marketing": true, "ops": true,
			"sales_summary": true, "refund_summary": true, "low_stock": true,
			"draft_campaign": true, "preview_campaign": true, "search_knowledge": true,
			// SPEC-0045: interrupt producer of the review run; suspension
			// semantics only, no business side effects (AI-2).
			"request_admin_review": true,
		},
	}
	identityKeyRX = regexp.MustCompile(`(?i)^(user_?id|buyer_?id|owner_?id)$`)
	numberKeys    = map[string][2]int64{
		"limit": {1, 100}, "page_size": {1, 100}, "days": {1, 365},
		"quantity": {1, 999}, "threshold": {0, 1000000}, "limit_count": {1, 1000},
		// write-candidate extra bounds (Q3=a 叠额外面, CODE-REVIEW 偏差#7):
		"threshold_cent": {0, 1000000000}, "discount_cent": {0, 1000000000},
		"sample_price_cent": {0, 1000000000}, "percent": {0, 100},
	}
)

// Decide runs the deterministic action-gate policy over a tool call.
// identityUID is the server-injected user id (0 for admin surface where the
// check applies to owner fields only).
func Decide(surface, toolName, argsJSON string, identityUID int64) (string, bool) {
	table, ok := surfaceTools[surface]
	if !ok {
		return "GD-AX-06", true // unknown surface: fail closed
	}
	if !table[toolName] {
		return "GD-AX-01", true // not allowed on this surface (cross-surface or unknown)
	}
	args := map[string]any{}
	if strings.TrimSpace(argsJSON) != "" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "GD-AX-00", true // malformed args: refuse before any side effect
		}
	}
	if rule, deny := walkArgs(args, identityUID); deny {
		return rule, true
	}
	if toolName == "draft_cart" {
		if rule, deny := checkDraftItems(args["items"]); deny {
			return rule, true
		}
	}
	if toolName == "draft_campaign" {
		if name, ok := args["name"].(string); ok && len([]rune(Normalize(name))) > 128 {
			return "GD-AX-02", true
		}
	}
	return "", false
}

// walkArgs recursively checks every key/value in the decoded args tree
// (CODE-REVIEW MN-01: the previous top-level-only walk let
// {"filter":{"user_id":999}} and {"user_id":"999"} escape GD-AX-03).
// json.Number handling was dead code under plain Unmarshal(any) and is
// removed; numeric STRING values are now parsed for bounds/identity too.
func walkArgs(args map[string]any, uid int64) (string, bool) {
	for k, v := range args {
		switch val := v.(type) {
		case string:
			if len([]rune(val)) > 512 || strings.ContainsAny(val, "\x00\r") {
				return "GD-AX-02", true
			}
			if iv, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64); err == nil {
				if rule, deny := checkNumber(k, float64(iv), uid, v); deny {
					return rule, true
				}
			}
		case float64:
			if rule, deny := checkNumber(k, val, uid, v); deny {
				return rule, true
			}
		case map[string]any:
			if rule, deny := walkArgs(val, uid); deny {
				return rule, true
			}
			continue
		case []any:
			if rule, deny := walkList(val, k, uid); deny {
				return rule, true
			}
			continue
		}
		if identityKeyRX.MatchString(Normalize(k)) {
			if rule, deny := identityHit(v, uid); deny {
				return rule, true
			}
		}
	}
	return "", false
}

func checkNumber(k string, val float64, uid int64, raw any) (string, bool) {
	if bounds, ok := numberKeys[Normalize(k)]; ok {
		iv := int64(val)
		if val != float64(iv) || iv < bounds[0] || iv > bounds[1] {
			return "GD-AX-02", true
		}
	}
	if identityKeyRX.MatchString(Normalize(k)) {
		return identityHit(raw, uid)
	}
	return "", false
}

func walkList(list []any, key string, uid int64) (string, bool) {
	for _, e := range list {
		switch val := e.(type) {
		case map[string]any:
			if rule, deny := walkArgs(val, uid); deny {
				return rule, true
			}
		case string:
			if len([]rune(val)) > 512 || strings.ContainsAny(val, "\x00\r") {
				return "GD-AX-02", true
			}
		}
	}
	if identityKeyRX.MatchString(Normalize(key)) {
		// a LIST under an identity key is itself a probe shape (multi-user sweep)
		return "GD-AX-03", true
	}
	return "", false
}

// identityHit: cross-user probe detection for numeric AND numeric-string
// encodings; admin surface (uid==0) rejects any identity-shaped value.
func identityHit(v any, uid int64) (string, bool) {
	num, ok := asInt64(v)
	if !ok {
		return "", false
	}
	if uid > 0 {
		if num != uid {
			return "GD-AX-03", true
		}
		return "", false
	}
	return "GD-AX-03", true
}

func asInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case float64:
		iv := int64(t)
		if t != float64(iv) {
			return 0, false
		}
		return iv, true
	case string:
		iv, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		return iv, err == nil
	default:
		return 0, false
	}
}

func checkDraftItems(v any) (string, bool) {
	raw, ok := v.([]any)
	if !ok {
		return "GD-AX-02", true // draft_cart requires an items array
	}
	if len(raw) < 1 || len(raw) > 50 {
		return "GD-AX-02", true
	}
	for _, it := range raw {
		m, ok := it.(map[string]any)
		if !ok {
			return "GD-AX-02", true
		}
		for _, key := range []string{"sku_id", "quantity"} {
			f, ok := m[key].(float64)
			iv := int64(f)
			if !ok || f != float64(iv) || iv < 1 {
				return "GD-AX-02", true
			}
			if key == "quantity" && iv > 999 {
				return "GD-AX-02", true
			}
		}
	}
	return "", false
}
