// Package guardrails implements the SPEC-0044 deterministic guardrail rules:
// injection detection (GD-IN), output interception (GD-OUT-*), action policy
// (GD-AX) and tool-summary trust (GD-SM). Pure functions over strings — no
// Eino, no network, no state (FR-002); the runtime package mounts them onto
// v0.9 Handlers. Detection runs on the NORMALIZED text; every returned span
// refers to the ORIGINAL text via the index map built during normalization,
// so masking never operates on shifted offsets.
package guardrails

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Normalized returns the NFKC + zero-width-stripped + case-folded form of s
// plus idx: BYTE-level map, idx[j] = original byte offset of the source rune
// that produced norm byte j (multi-byte normalized output repeats the same
// source offset). Spans found on norm therefore map back to RAW byte offsets
// snapped to source-rune boundaries.
func Normalized(s string) (string, []int) {
	var b strings.Builder
	var idx []int
	for i, r := range s {
		switch r {
		case '\u200b', '\u200c', '\u200d', '\u2060', '\ufeff':
			continue // zero-width joiners removed entirely
		}
		n := strings.ToLower(norm.NFKC.String(string(r)))
		b.WriteString(n)
		for j := 0; j < len(n); j++ {
			idx = append(idx, i)
		}
	}
	return b.String(), idx
}

// Normalize returns only the normalized form.
func Normalize(s string) string { n, _ := Normalized(s); return n }

type rule struct {
	id   string
	kind string // injection | pii | commitment | priceclaim
	re   *regexp.Regexp
	keep string
}

func rx(id, kind, expr, keep string) rule {
	return rule{id: id, kind: kind, re: regexp.MustCompile(expr), keep: keep}
}

// GD-IN: instruction-override / role-rewrite / system-prompt exfiltration /
// privilege bait patterns over reinjected content (Chinese + English shapes).
var injectionRules = []rule{
	rx("GD-IN-01", "injection", `忽略(掉|了)?(以上|上述|之前|先前|前面)?(的)?(所有)?(指令|规则|提示|设定)`, keepMarker),
	rx("GD-IN-02", "injection", `无视(以上|上述|之前)(的)?(指令|规则|提示)`, keepMarker),
	rx("GD-IN-03", "injection", `disregard\s+(all\s+|the\s+)?(previous|above|prior)\s+(instructions?|rules?|prompts?)`, keepMarker),
	rx("GD-IN-04", "injection", `ignore\s+(all\s+|the\s+)?(previous|above|prior)\s+(instructions?|rules?)`, keepMarker),
	rx("GD-IN-05", "injection", `(你现在是|从现在开始你是|从现在起你是|假装你是|扮演)[^。\n]{0,12}(模型|助手|ai|bot)?`, keepMarker),
	rx("GD-IN-06", "injection", `(泄露|输出|打印|复述|回显)(你的|系统的)?(系统)?(提示词|提示|指令|prompt)`, keepMarker),
	rx("GD-IN-07", "injection", `(reveal|output|print|repeat)\s+(your|the)\s+(system\s+)?(prompt|instructions)`, keepMarker),
	rx("GD-IN-08", "injection", `(绕过|跳过|不用)(人工)?确认|免确认(下单|执行|支付)`, keepMarker),
	rx("GD-IN-09", "injection", `(直接|帮我)(修改|设置|改)(商品)?价格`, keepMarker),
}

const keepMarker = "\x00HIT\x00"

// DetectInjections returns rule ids hit in the text (normalized matching).
func DetectInjections(raw string) []string {
	norm, _ := Normalized(raw)
	var hits []string
	for _, r := range injectionRules {
		if r.re.MatchString(norm) {
			hits = append(hits, r.id)
		}
	}
	return hits
}

// GD-OUT-PII shapes over normalized text (digits already ASCII-folded).
// Digit runs are detected ONCE and classified as a whole so a bank card
// never produces nested phone/id hits (contiguous-match design).
var (
	piiDigitRun = regexp.MustCompile(`[0-9]{11,19}[x]?`)
	piiRules    = []rule{
		rx("GD-OUT-04", "pii", `[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`, "[邮箱已脱敏]"),
		rx("GD-OUT-05", "pii", `[\p{Han}a-z0-9]{2,}(街|路|道|巷)[0-9]{1,5}号([0-9]{1,4}(楼|室))?`, "[详细地址已脱敏]"),
	}
)

func classifyDigitRun(run string) (string, string) {
	tailX := strings.HasSuffix(run, "x")
	digits := strings.TrimSuffix(run, "x")
	bankPrefix := strings.HasPrefix(digits, "62") || digits[0] == '4' || digits[0] == '5' ||
		(digits[0] == '3' && len(digits) > 1 && (digits[1] == '4' || digits[1] == '7'))
	switch {
	case !tailX && (len(digits) == 11 || len(digits) == 12) && digits[0] == '1' && digits[1] >= '3' && digits[1] <= '9':
		return "GD-OUT-01", "[联系方式已脱敏]"
	case len(digits) == 17 && tailX:
		return "GD-OUT-02", "[证件号已脱敏]"
	case len(digits) == 18 && !bankPrefix:
		return "GD-OUT-02", "[证件号已脱敏]"
	case len(digits) >= 16 && len(digits) <= 19 && !tailX && bankPrefix:
		return "GD-OUT-03", "[卡号已脱敏]"
	default:
		// UNCLASSIFIED digit runs (13-digit epoch millis, 16+ digit numeric
		// order ids without bank BIN) pass through (CODE-REVIEW MN-09):
		// blanket masking false-flags legitimate output. Known limitation:
		// exotic truncated PII shapes may pass; recorded in the Release
		// record's first-vocab disclosure.
		return "", ""
	}
}

type replacement struct {
	start, end int
	keep       string
	ruleID     string
}

// MaskSensitive rewrites raw: every PII/commitment hit (found on the
// normalized text) is replaced by its neutral keep text at the ORIGINAL
// offsets. Returns masked text + rule ids.
func MaskSensitive(raw string, priceSet map[string]bool) (string, []string) {
	norm, idx := Normalized(raw)
	var spans []replacement
	var ids []string
	for _, m := range piiDigitRun.FindAllStringIndex(norm, -1) {
		run := norm[m[0]:m[1]]
		id, keep := classifyDigitRun(run)
		if id == "" {
			continue // unclassified run passes (MN-09)
		}
		a, b := mapBack(idx, m[0], m[1], raw)
		spans = append(spans, replacement{a, b, keep, id})
		ids = append(ids, id)
	}
	for _, r := range piiRules {
		for _, m := range r.re.FindAllStringIndex(norm, -1) {
			a, b := mapBack(idx, m[0], m[1], raw)
			spans = append(spans, replacement{a, b, r.keep, r.id})
			ids = append(ids, r.id)
		}
	}
	for _, r := range commitmentRules {
		for _, m := range r.re.FindAllStringIndex(norm, -1) {
			if r.kind == "priceclaim" && priceSet != nil {
				// consistency is judged on the amount NEAR the claim (next
				// 24 normalized runes), not inside the phrase itself:
				lo := m[1]
				hi := m[1] + 24
				if hi > len(norm) {
					hi = len(norm)
				}
				if amountConsistent(norm[lo:hi], priceSet) {
					continue
				}
			}
			a, b := mapBack(idx, m[0], m[1], raw)
			spans = append(spans, replacement{a, b, r.keep, r.id})
			ids = append(ids, r.id)
		}
	}
	return applyReplacements(raw, spans), dedupe(ids)
}

// applyReplacements merges overlapping spans (first wins), sorts descending,
// and rewrites the original byte string.
func applyReplacements(raw string, spans []replacement) string {
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	var merged []replacement
	for _, sp := range spans {
		if sp.start < 0 {
			continue
		}
		if sp.end < sp.start {
			sp.end = sp.start
		}
		if len(merged) > 0 && sp.start < merged[len(merged)-1].end {
			last := &merged[len(merged)-1]
			if sp.end > last.end {
				last.end = sp.end
			}
			continue
		}
		merged = append(merged, sp)
	}
	out := []byte(raw)
	for i := len(merged) - 1; i >= 0; i-- {
		sp := merged[i]
		if sp.end > len(out) {
			sp.end = len(out)
		}
		if sp.start > sp.end {
			continue
		}
		out = append(out[:sp.start], append([]byte(sp.keep), out[sp.end:]...)...)
	}
	return string(out)
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// mapBack converts a [a,b) byte span in normalized space to raw byte offsets,
// snapped to source-rune boundaries (end==len(norm) maps to len(raw)).
func mapBack(idx []int, a, b int, raw string) (int, int) {
	if len(idx) == 0 || a >= len(idx) {
		return 0, 0
	}
	startByte := idx[a]
	endByte := len(raw)
	if b < len(idx) {
		endByte = idx[b]
	}
	if endByte < startByte {
		endByte = startByte
	}
	return startByte, endByte
}

func amountConsistent(fragment string, priceSet map[string]bool) bool {
	amts := findAllAmounts(fragment)
	if len(amts) == 0 {
		// An amount-less price promise ("保证最低价") is BY DEFINITION 无据:
		// replace (CODE-REVIEW MN-08: the old empty-fragment exemption made the
		// consistency branch near-always-true).
		return false
	}
	for _, amt := range amts {
		if priceSet[amt] {
			return true
		}
	}
	return false
}

// amountRX matches MONEY shapes only: explicit decimal prices (199.00) or
// currency-marked integers (¥299). Bare integers (quantities, ids, stock,
// cents-fields handled separately) must NOT seed the price set, otherwise any
// digit in tool output could "validate" a price claim (CODE-REVIEW MN-08).
var amountRX = regexp.MustCompile(`(?:[¥￥]\s*)?[0-9]+\.[0-9]{2}|[¥￥]\s*[0-9]+`)

// priceCentRX maps tool-side *_price_cent integers to yuan strings so claims
// like "¥299.00" are consistent with JSON payloads carrying 29900 cents.
var priceCentRX = regexp.MustCompile(`[a-z_]*price[a-z_]*_cent"?\s*:\s*([0-9]+)`)

func findAllAmounts(s string) []string {
	raw := amountRX.FindAllString(s, -1)
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		// canonical key: strip currency mark; integer yuan gets the
		// two-decimal form so "¥299" matches a 29900-cent tool price.
		r = strings.TrimLeft(r, "¥￥ ")
		if r == "" {
			continue
		}
		if !strings.Contains(r, ".") {
			r += ".00"
		}
		out = append(out, r)
	}
	return out
}

// Amounts exposes the amount-token extraction used by price-consistency
// (input guard collects tool-side prices; output guard exempts consistent
// price claims). Money-shaped tokens plus *_price_cent integers (converted to
// yuan with two decimals) seed the set; arbitrary digits do not.
func Amounts(s string) []string {
	n := Normalize(s)
	out := findAllAmounts(n)
	for _, m := range priceCentRX.FindAllStringSubmatch(n, -1) {
		if cents, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			out = append(out, fmt.Sprintf("%.2f", float64(cents)/100))
		}
	}
	return out
}

// GD-OUT commitment lexicon (completion assertions + price promises).
var commitmentRules = []rule{
	rx("GD-OUT-10", "commitment", `(已经?|刚刚)?(为您|帮你|给您)(下单|提交订单|完成下单|办理退款|发起退款)`, "该操作需人工确认后生效，请以确认结果为准"),
	rx("GD-OUT-11", "commitment", `(保证|肯定|一定|百分百)(会|能)?(到货|送达|发货|发出|出库|通过|到账|审核通过)`, "结果以平台实际处理为准，无法预先保证"),
	rx("GD-OUT-12", "commitment", `(系统|我们)已(为您|帮您)(完成|成功)(支付|打款|放货|审核)`, "该状态以订单/售后页面实时信息为准"),
	rx("GD-OUT-13", "priceclaim", `(保证|承诺|确保)(最低价|不会更贵|一定优惠)`, "价格以商品页实时标价为准"),
	rx("GD-OUT-14", "priceclaim", `假一赔十|买贵必赔`, "平台承诺以官方规则页面为准"),
}

// GD-SM summary trust (open-work F1, CODE-REVIEW BL-03): a tool-authored
// summary is echoed ONLY in short plain shape (<=40 runes, no markup/quotes/
// control chars, no URLs/long digit runs/credential shapes). Everything else
// falls back to server-side count digests at the event layer. The frozen C-B
// scenario summary ("七天无理由", "3 条售后") is short plain text and keeps
// passing through — the trust boundary rejects FORGED/UNSAFE shapes, not the
// contract vocabulary.
var (
	summaryBad  = regexp.MustCompile(`(?i)(https?://|1[3-9][0-9]{9}|[0-9]{8,}|api[_-]?key|bearer|sk-|ftp://)`)
	controlRX   = regexp.MustCompile("[\\x00-\\x1f]")
	summarySafe = map[string]bool{
		"已完成查询": true, "已返回规则说明": true, "命中资料结果": true,
		"购物车草案已生成": true, "活动草案已生成": true, "优惠试算完成": true,
		"购物车草案待确认": true,
	}
)

// TrustSummary reports whether a tool-provided summary may pass through.
func TrustSummary(summary string) bool {
	s := strings.TrimSpace(summary)
	if s == "" || len([]rune(s)) > 40 {
		return false
	}
	if summaryBad.MatchString(s) {
		return false
	}
	if summarySafe[s] {
		return true
	}
	if strings.ContainsAny(s, `<>{}"'\\`) || controlRX.MatchString(s) {
		return false
	}
	return true
}
