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
	"preview_campaign":    runtime.DomainMarketing,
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
	domainDescriptions  = map[runtime.Domain]string{runtime.DomainProduct: "商品搜索与详情咨询域", runtime.DomainOrder: "订单、售后与购物车草案域", runtime.DomainMarketing: "营销活动与优惠试算域", runtime.DomainOps: "经营数据汇总域"}
	domainInstructionsC = map[runtime.Domain]string{runtime.DomainProduct: "你是商城的商品域助手：只回答商品搜索、参数、价格与库存相关问题。", runtime.DomainOrder: "你是商城的订单与售后域助手：只处理本人订单、售后进度与购物车草案，身份由服务端注入。", runtime.DomainMarketing: "你是商城的营销域助手：只处理优惠试算与活动草案（草案仅 DRAFT，不生效）。"}
	domainInstructionsA = map[runtime.Domain]string{runtime.DomainMarketing: "你是运营侧的营销域助手：生成活动草案（仅 DRAFT 返回，禁写库），可按需试算。", runtime.DomainOps: "你是运营侧的经营汇总助手：只回答销售/退款/库存汇总类问题。"}
)

// entryInstructionCustomer/admin route-only prompts (tool names = domains).
const (
	entryInstructionCustomer = "你是商城助手入口。按问题域选择工具路由：product(商品)、order_aftersales(订单/售后/购物车)、marketing(优惠)。" +
		"政策与知识类问题直接使用 search_policy/search_knowledge 回答。不得自行编造业务数据。"
	entryInstructionAdmin = "你是运营助手入口。按问题域路由：marketing(活动草案/试算)、ops(经营汇总)。" +
		"不得自行编造数据，草案仅 DRAFT。"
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
	})
}

var errNoDomainTools = errors.New("split assembly: no domain tools bucketed")

// Draft attribution note (SPEC-0046): the frozen cb schema forbids
// payload_json on draft events, so drafts carry NO agent field; producers
// are recoverable via the CLOSED action_type mapping
// (campaign_draft -> marketing, cart_draft -> order_aftersales).
