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
			"search_products": true, "get_product": true,
			"list_my_orders": true, "get_my_order": true,
			"list_my_after_sales": true, "get_my_after_sale": true,
			"search_policy": true, "search_knowledge": true,
			"preview_campaign": true, "draft_cart": true,
		},
		SurfaceAdmin: {
			"sales_summary": true, "refund_summary": true, "low_stock": true,
			"draft_campaign": true, "preview_campaign": true, "search_knowledge": true,
		},
	}
	identityKeyRX = regexp.MustCompile(`(?i)^(user_?id|buyer_?id|owner_?id)$`)
	numberKeys    = map[string][2]int64{
		"limit": {1, 100}, "page_size": {1, 100}, "days": {1, 365},
		"quantity": {1, 999}, "threshold": {0, 1000000}, "limit_count": {1, 1000},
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

func walkArgs(args map[string]any, uid int64) (string, bool) {
	for k, v := range args {
		switch val := v.(type) {
		case string:
			if len([]rune(val)) > 512 || strings.ContainsAny(val, "\x00\r") {
				return "GD-AX-02", true
			}
		case float64:
			if bounds, ok := numberKeys[Normalize(k)]; ok {
				iv := int64(val)
				if val != float64(iv) || iv < bounds[0] || iv > bounds[1] {
					return "GD-AX-02", true
				}
			}
		case json.Number:
			if iv, err := strconv.ParseInt(val.String(), 10, 64); err == nil {
				if bounds, ok := numberKeys[Normalize(k)]; ok {
					if iv < bounds[0] || iv > bounds[1] {
						return "GD-AX-02", true
					}
				}
			}
		}
		if identityKeyRX.MatchString(k) {
			if uid > 0 {
				if f, ok := v.(float64); ok && int64(f) != uid {
					return "GD-AX-03", true // cross-user probe
				}
			} else if uid == 0 && surfaceAdminProbe(k, v) {
				return "GD-AX-03", true
			}
		}
	}
	return "", false
}

func surfaceAdminProbe(_ string, v any) bool {
	_, isNum := v.(float64)
	return isNum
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
