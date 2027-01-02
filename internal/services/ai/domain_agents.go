package ai

// domain_agents.go — SPEC-0046: entry dispatch over four domain sub-agents
// (Q1=B). Tools are BUCKETED from the existing per-surface constructors —
// no new tool bodies, no widened surfaces (AI-2): the bucket table is the
// only new authorization-relevant data and it MUST be a strict subset of
// what the surface already had (asserted in TestDomainToolSurfaceMap).
// Attribution is observation-only (AI-3); reroute is a single static hop
// with the double-draft guard (Q5/Q6, data-model §3).

import (
	"context"
	"errors"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/platform/metrics"
)

// domainByToolCustomer / domainByToolAdmin: strict per-surface buckets.
// Anything NOT listed (search_policy / search_knowledge) stays on entry
// (customer surface only — admin has NO knowledge plane today, PRE-REVIEW
// MJ-1), and request_admin_review never appears here (entry ReviewFlow only).
var domainByToolCustomer = map[string]runtime.Domain{
	"search_products":     runtime.DomainProduct,
	"get_product":         runtime.DomainProduct,
	"list_my_orders":      runtime.DomainOrder,
	"get_my_order":        runtime.DomainOrder,
	"list_my_after_sales": runtime.DomainOrder,
	"get_my_after_sale":   runtime.DomainOrder,
	"draft_cart":          runtime.DomainOrder,
	// preview_campaign is ADMIN-only in the production tool set; a customer
	// key here would be a stale non-production entry (MN-5 exactness).
}
var domainByToolAdmin = map[string]runtime.Domain{
	"sales_summary":    runtime.DomainOps,
	"refund_summary":   runtime.DomainOps,
	"low_stock":        runtime.DomainOps,
	"draft_campaign":   runtime.DomainMarketing,
	"preview_campaign": runtime.DomainMarketing,
}

// domainOrder*/fallback static candidate order (research R-5).
var (
	domainOrderCustomer = []runtime.Domain{runtime.DomainProduct, runtime.DomainOrder, runtime.DomainMarketing}
	domainOrderAdmin    = []runtime.Domain{runtime.DomainMarketing, runtime.DomainOps}
	domainFallbackCust  = map[runtime.Domain]runtime.Domain{runtime.DomainProduct: runtime.DomainOrder, runtime.DomainOrder: runtime.DomainProduct, runtime.DomainMarketing: runtime.DomainProduct}
	domainFallbackAdmin = map[runtime.Domain]runtime.Domain{runtime.DomainMarketing: runtime.DomainOps, runtime.DomainOps: runtime.DomainMarketing}
	domainDescriptions  = map[runtime.Domain]string{
		runtime.DomainProduct:   "商品域：推荐/搜索/比价/参数/库存等一切围绕具体商品的问题（含活动价商品推荐）。选域优先规则：题面出现具体品类、型号、预算买什么 → 本域。",
		runtime.DomainOrder:     "订单售后域：本人订单查询、物流/退款进度、售后单、加购物车草案。关键词：我的订单、发货、退款、售后、购物车。",
		runtime.DomainMarketing: "营销域（仅 admin，customer 面不存在本域）：优惠试算与活动草案生成。关键词：满减、优惠券、活动、试算、折扣力度。",
		runtime.DomainOps:       "经营域（仅 admin）：销售/营收统计、退款汇总、低库存告警。关键词：销售、营收、GMV、库存告警、卖得怎么样。",
	}
	domainInstructionsC = map[runtime.Domain]string{runtime.DomainProduct: "你是商城的商品域助手：只回答商品搜索、参数、价格与库存相关问题。", runtime.DomainOrder: "你是商城的订单与售后域助手：只处理本人订单、售后进度与购物车草案，身份由服务端注入。", runtime.DomainMarketing: "你是商城的营销域助手：只处理优惠试算与活动草案（草案仅 DRAFT，不生效）。"}
	domainInstructionsA = map[runtime.Domain]string{runtime.DomainMarketing: "你是运营侧的营销域助手：生成活动草案（仅 DRAFT 返回，禁写库），可按需试算。", runtime.DomainOps: "你是运营侧的经营汇总助手：只回答销售/退款/库存汇总类问题。"}
)

// entryInstructionCustomer/admin route-only prompts (tool names = domains).
const (
	entryInstructionCustomer = "你是商城助手入口，唯一职责是选域转交，自己不回答业务数据问题。" +
		"customer 面只有两个域：问『买什么/有什么/多少钱/参数/库存』→product；问『我的订单/发货/退款/售后/购物车』→order_aftersales。" +
		"平台规则/政策/知识类（含满减、优惠券怎么用）→直接用 search_policy/search_knowledge 回答，不要臆造其他工具。" +
		"混合问题按主要诉求选域；拿不准默认 product（其无结果会自动回流）。不得编造数据，不得一次并行多个域。"
	entryInstructionAdmin = "你是运营助手入口，只做选域转交。" +
		"判据：销售/营收/退款统计、低库存→ops；建/改活动草案、优惠试算→marketing（草案仅 DRAFT）。" +
		"拿不准默认 marketing。不得编造数据。"
)

// buildSplitADKAgent assembles the split topology through the runtime's
// SINGLE agent construction point (every child mounts the guardrail chain
// exactly once — §10.27 sentinel anchor holds for ALL agents by
// construction, not by a second path).
func buildSplitADKAgent(ctx context.Context, cfg ProviderConfig, d Deps, admin bool) (agentRunner, error) {
	var all []contract.Tool
	var err error
	if admin {
		all, err = newAdminTools(d)
	} else {
		all, err = newTools(d)
	}
	if err != nil {
		return nil, err
	}
	byDomain := map[runtime.Domain][]contract.Tool{}
	var entryTools []contract.Tool
	table := domainByToolCustomer
	order := domainOrderCustomer
	falls := domainFallbackCust
	instrs := domainInstructionsC
	if admin {
		table = domainByToolAdmin
		order = domainOrderAdmin
		falls = domainFallbackAdmin
		instrs = domainInstructionsA
	}
	for _, t := range all {
		if dom, ok := table[t.Name()]; ok {
			byDomain[dom] = append(byDomain[dom], t)
			continue
		}
		entryTools = append(entryTools, t) // knowledge planes (customer) / none (admin)
	}
	var specs []runtime.DomainSpec
	for _, dom := range order {
		tools, ok := byDomain[dom]
		if !ok {
			continue
		}
		specs = append(specs, runtime.DomainSpec{
			Domain: dom, Description: domainDescriptions[dom], Instruction: instrs[dom],
			Tools: tools, Fallback: falls[dom],
		})
	}
	if len(specs) == 0 {
		return nil, errNoDomainTools
	}
	entryInstr := entryInstructionCustomer
	name := "mall-assistant"
	if admin {
		entryInstr = entryInstructionAdmin
		name = "mall-admin"
	}
	return runtime.NewSplitAgent(ctx, runtime.SplitConfig{
		Provider: cfg, EntryName: name,
		EntryDescription: "Mall assistant", EntryInstruction: entryInstr,
		EntryTools: entryTools, Domains: specs,
		Guardrails: d.Guardrails, Admin: admin, Logger: d.Logger,
		Bounds:     d.AgentBounds,
		HasDraft:   draftEmitted,
		OnMisroute: func(from, to runtime.Domain) { metrics.AgentMisroute.WithLabelValues(string(from), string(to)).Inc() },
		OnBypass:   func(runtime.Domain, runtime.Domain) { metrics.AgentPreroute.WithLabelValues("rescued").Inc() },
	})
}

var errNoDomainTools = errors.New("split assembly: no domain tools bucketed")

// Draft/usage attribution note (SPEC-0046 MJ-1): the frozen wire-mapping
// SHAPE (contracts/ai wire-mapping.md) has draft events carry no
// payload_json, and usage aggregates per turn with no single producer, so
// both types carry NO agent field by design. (events.schema.json does not
// itself forbid payload on draft — the de-facto wire shape does.) Draft
// producers stay recoverable via the CLOSED action_type mapping
// (campaign_draft -> marketing, cart_draft -> order_aftersales). This
// narrows Q2=A's "各事件类型" wording; the deviation is recorded in the
// gate ledger for human visibility (G5).
