package ai

// preroute.go — SPEC-0047 (AI-AGENT-SPLIT-01B): deterministic first-hop
// domain classification (spec Q1=E, path A). Pure table judgement: zero model
// calls, zero IO (R-1). The lexicon below is the SINGLE source (R-3/G3):
// cross-checked against the bucket tables and the eval prompts by
// TestPrerouteLexiconCrossCheck (drift turns the suite red).
//
// Anchor provenance rule (R-8 anti-overfit): every anchor is a GENERAL
// vocabulary item of the mall domain — none may be a >=8-char copy of any
// eval/judgement prompt (machine-guarded in the cross-check test).

import (
	"context"
	"regexp"
	"strings"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/platform/metrics"
)

type lexRule struct {
	id  string // stable id for basis/observability
	src string // regex source (audit surface)
	re  *regexp.Regexp
}

func lr(id, src string) lexRule {
	return lexRule{id: id, src: src, re: regexp.MustCompile(src)}
}

// knowledgeBlocklist checked FIRST: rule/policy questions must never lock a
// business domain (0046 Q1 ruling: knowledge plane stays on entry).
var knowledgeBlocklist = []lexRule{
	lr("k-policy", `(政策|条款|规定|规则)`),
	lr("k-warranty", `保修`),
	lr("k-invoice", `(发票|开票|专票|普票)`),
	lr("k-no-reason", `无理由`),
	lr("k-how-written", `(怎么写的|如何规定|是什么)`),
}

// domainLexicon: surface filtering happens in classify (customer cannot hit
// marketing/ops; admin cannot hit product/order — mirrors the 0046 bucket
// tables, asserted by the cross-check).
var domainLexicon = map[runtime.Domain][]lexRule{
	runtime.DomainProduct: {
		lr("p-rec", `(推荐|帮我挑|帮我选|挑选|选哪|值得买|值得入手|入手|性价比|有哪些|哪款|哪个(好|强)|换款)`),
		lr("p-price", `(多少钱|什么价|价格|售价|预算|\d+\s*(元|块)(以内|以下|左右)?|贵吗|卖)`),
		lr("p-noun", `(手机|耳机|笔记本|轻薄本|键盘|智能手表|手表|音箱|显示器|鼠标|平板|相机|充电宝|蓝牙)`),
		lr("p-avail", `(有没有|有货|库存)`),
	},
	runtime.DomainOrder: {
		lr("o-mine", `(我的(订单|退款|售后)|我买(的|过)|上周买|订单|发货|物流|签收|退货|退款|换货|购物车|退了|退掉|要退)`),
		lr("o-progress", `(到哪|哪一步|进度|处理中?|发起(售后|退款|维修)|售后(维修|单)|怎么操作)`),
		lr("o-return-act", `(要退|退掉|去退|申请退|换一个新|((收到|到手|签收)[^。]{0,12}(坏|损|裂|划痕)))`),
	},
	runtime.DomainMarketing: {
		lr("m-promo", `(满减|满\s*\d+\s*减|九折|折扣|优惠券|折扣力度|券|团购)`),
		lr("m-campaign", `(活动草案|草案|试算|做活动|搞活动|投放|预热|活动|满减活动)`),
	},
	runtime.DomainOps: {
		lr("o2-stats", `(销售|营收|销量|卖得|GMV|gmv|经营|走势|业绩)`),
		// 补货 removed (delta-review MJ-N1): sole anchor co-committed with blind
		// b-restock-alert — blind purity restored (b-shipping-status remains the
		// single honest miss; re-freeze rule guards future edits).
		lr("o2-alert", `(低库存|断货|告警|缺货)`),
		lr("o2-ops", `(运营建议|运营|店铺|店里)`),
	},
}

// classify implements FR-001/FR-002: (domain, "hit") only on a decisive
// margin; anything else returns ("", "lowconf") which the assembly leaves
// UNLOCKED — the 0046 model-choice + single-hop net path continues unchanged
// (fail-toward-repair is at the switch level; here fail-open is the design).
//
// Surface legality (R-3, AI-2): candidate set = domains bucketed for this
// surface (customer: product/order; admin: marketing/ops). The result never
// widens any authorization surface — it only chooses among tools the surface
// already has (research R-1 tables).
func classify(surface, text string) (d runtime.Domain, confidence, basis string) {
	defer func() {
		if r := recover(); r != nil {
			// B9/US3#4: total function — degrade to no-lock, never panic out.
			d, confidence, basis = "", "lowconf", "panic-failopen"
		}
	}()
	t := strings.ToLower(strings.TrimSpace(text))
	if t == "" {
		return "", "lowconf", "empty"
	}
	for _, kb := range knowledgeBlocklist {
		if kb.re.MatchString(t) {
			return "", "lowconf", "knowledge:" + kb.id
		}
	}
	score := map[runtime.Domain]int{}
	first := map[runtime.Domain]string{}
	for dom, rules := range domainLexicon {
		if !domainLegalForSurface(surface, dom) {
			continue
		}
		for _, r := range rules {
			if n := len(r.re.FindAllString(t, 3)); n > 0 {
				score[dom] += n
				if first[dom] == "" {
					first[dom] = r.id
				}
			}
		}
	}
	var top, second runtime.Domain
	var tv, sv int
	for dom, v := range score {
		if v > tv || (v == tv && top != "" && dom < top) {
			second, sv = top, tv
			top, tv = dom, v
		} else if v > sv {
			second, sv = dom, v
		}
	}
	if tv == 0 {
		return "", "lowconf", "no-anchor"
	}
	// Decisive: sole anchor source, or a >=2 clear margin (mixed asks stay
	// unlocked for the model+net path — spec US1#3).
	if second == "" || tv-sv >= 2 {
		return top, "hit", first[top]
	}
	return "", "lowconf", "ambiguous"
}

func domainLegalForSurface(surface string, d runtime.Domain) bool {
	switch surface {
	case "admin":
		return d == runtime.DomainMarketing || d == runtime.DomainOps
	default: // customer (and unknown surfaces degrade to customer)
		return d == runtime.DomainProduct || d == runtime.DomainOrder
	}
}

// prerouteRunner decorates the split agent: per-turn classify -> ctx lock +
// hit/lowconf counters. Stream-ctx is the carrier (framework fact verified
// in T010: build-time ctx values do NOT reach the per-run handler chain).
type prerouteRunner struct {
	inner contract.Agent
	admin bool
}

func (r *prerouteRunner) Stream(ctx context.Context, input []*contract.Message) (contract.MessageStream, error) {
	surface := "customer"
	if r.admin {
		surface = "admin"
	}
	text := ""
	for i := len(input) - 1; i >= 0; i-- {
		if input[i] != nil && input[i].Role == contract.RoleUser {
			text = input[i].Content
			break
		}
	}
	d, conf, _ := classify(surface, text)
	if conf == "hit" {
		metrics.AgentPreroute.WithLabelValues("hit").Inc()
		ctx = runtime.WithPrerouteLock(ctx, d)
	} else {
		metrics.AgentPreroute.WithLabelValues("lowconf").Inc()
	}
	return r.inner.Stream(ctx, input)
}

// systemNotesOf extracts the server-injected system messages (preference /
// order context prompts) from the assembled turn input; entry keeps them in
// history, the runtime handler mirrors them into child instructions.
func systemNotesOf(turns []*contract.Message) []string {
	var out []string
	for _, m := range turns {
		if m != nil && m.Role == contract.RoleSystem && m.Content != "" {
			out = append(out, m.Content)
		}
	}
	return out
}
