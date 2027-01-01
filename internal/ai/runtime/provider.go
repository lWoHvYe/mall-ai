package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// ProviderConfig is a package-local alias for the neutral provider config.
type ProviderConfig = contract.ProviderConfig

func newChatModel(ctx context.Context, cfg ProviderConfig) (model.ToolCallingChatModel, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Provider)) {
	case "mock":
		return &mockModel{}, nil
	case "deepseek":
		if strings.TrimSpace(cfg.APIKey) == "" {
			return nil, fmt.Errorf("deepseek api key is required")
		}
		baseURL := strings.TrimSpace(cfg.BaseURL)
		if baseURL == "" {
			baseURL = "https://api.deepseek.com"
		}
		var maxTokens *int
		if cfg.MaxTokens > 0 {
			maxTokens = &cfg.MaxTokens
		}
		temperature := float32(0.2)
		return openai.NewChatModel(ctx, &openai.ChatModelConfig{
			APIKey:      cfg.APIKey,
			BaseURL:     baseURL,
			Model:       cfg.Model,
			MaxTokens:   maxTokens,
			Temperature: &temperature,
			Timeout:     time.Duration(cfg.TimeoutSec) * time.Second,
		})
	default:
		return nil, fmt.Errorf("unsupported ai provider %q", cfg.Provider)
	}
}

// mockModel makes the assistant usable without network access. Per SPEC-0041
// Q5 its default behavior is scenario-file driven (embedded mockdata, the
// production provider entry; distinct from the harness-only scenario model):
// a decision step (tool call(s) or direct answer) followed by an answer step
// expanded over the trailing tool results. The default script keeps the v1
// keyword routing observable-equivalent (AC-AIP-02 replacement text) and adds
// the no-tool direct answer and parallel >=2 tool_call shapes.
type mockModel struct {
	tools []*schema.ToolInfo
}

func (m *mockModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	clone := *m
	clone.tools = tools
	return &clone, nil
}

func (m *mockModel) Generate(_ context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	msgs, err := m.scriptMessages(in, opts...)
	if err != nil {
		return nil, err
	}
	out := &schema.Message{Role: schema.Assistant}
	for _, msg := range msgs {
		out.Content += msg.Content
		if len(msg.ToolCalls) > 0 {
			out.ToolCalls = append(out.ToolCalls, msg.ToolCalls...)
		}
		if msg.ResponseMeta != nil {
			out.ResponseMeta = msg.ResponseMeta
		}
	}
	return out, nil
}

func (m *mockModel) Stream(_ context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	msgs, err := m.scriptMessages(in, opts...)
	if err != nil {
		return nil, err
	}
	return schema.StreamReaderFromArray(msgs), nil
}

// scriptMessages resolves the scripted reply for one model call. Selection is
// stateless: the same (tools, latest user query) inputs always replay the
// same chunk sequence (Q5 determinism).
func (m *mockModel) scriptMessages(in []*schema.Message, opts ...model.Option) ([]*schema.Message, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("mock: empty input")
	}
	scripts, err := loadMockScripts()
	if err != nil {
		return nil, err
	}
	last := in[len(in)-1]
	query := ""
	for i := len(in) - 1; i >= 0; i-- {
		if in[i] != nil && in[i].Role == schema.User {
			query = in[i].Content
			break
		}
	}
	tools := m.tools
	if common := model.GetCommonOptions(&model.Options{}, opts...); len(common.Tools) > 0 {
		// Eino v0.9 ADK passes the tool list through model.WithTools at call
		// time instead of calling ChatModel.WithTools before generation.
		tools = common.Tools
	}
	sc := selectMockScript(scripts, toolSet(tools), query)
	if last != nil && last.Role == schema.Tool {
		// Answer round: expand the scripted template over ALL trailing tool
		// messages (parallel rounds included) with the deterministic
		// formatter, then stream the result as per-line deltas.
		content := ""
		if sc != nil && sc.Answer.Content != "" {
			content, _ = expandToolAnswer(sc.Answer.Content, in)
		} else {
			content = mockAnswer(last.ToolName, last.Content)
		}
		var meta *schema.ResponseMeta
		if sc != nil {
			meta = sc.Usage.meta()
		}
		parts := splitAnswerLines(content)
		out := make([]*schema.Message, 0, len(parts))
		for i, part := range parts {
			msg := &schema.Message{Role: schema.Assistant, Content: part}
			if i == len(parts)-1 {
				msg.ResponseMeta = meta
			}
			out = append(out, msg)
		}
		return out, nil
	}
	if sc != nil && len(sc.Decision.ToolCalls) > 0 {
		return []*schema.Message{decisionCalls(sc, query)}, nil
	}
	if sc != nil && sc.Decision.Content != "" {
		// Direct answer shape (no tool round), streamed per line.
		parts := splitAnswerLines(sc.Decision.Content)
		out := make([]*schema.Message, 0, len(parts))
		for i, part := range parts {
			msg := &schema.Message{Role: schema.Assistant, Content: part}
			if i == len(parts)-1 {
				msg.ResponseMeta = sc.Usage.meta()
			}
			out = append(out, msg)
		}
		return out, nil
	}
	// No script matched (e.g. agent without search_products): the v1 fallback
	// shape so an over-eager model call still lands on the unknown-tool path.
	return []*schema.Message{{
		Role: schema.Assistant,
		ToolCalls: []schema.ToolCall{{ID: "mock-call-1", Type: "function",
			Function: schema.FunctionCall{Name: "search_products",
				Arguments: fmt.Sprintf(`{"query":%q,"page_size":5}`, query)}}},
	}}, nil
}

func decisionCalls(sc *mockScript, query string) *schema.Message {
	msg := &schema.Message{Role: schema.Assistant}
	for _, call := range sc.Decision.ToolCalls {
		idx := call.Index
		typ := call.Type
		if typ == "" {
			typ = "function"
		}
		msg.ToolCalls = append(msg.ToolCalls, schema.ToolCall{
			ID:    call.ID,
			Type:  typ,
			Index: &idx,
			Function: schema.FunctionCall{
				Name:      call.Name,
				Arguments: expandQuery(call.Arguments, query),
			},
		})
	}
	return msg
}

func mockAnswer(toolName, toolResult string) string {
	var out struct {
		Products []struct {
			Name      string `json:"name"`
			PriceCent int64  `json:"min_price_cent"`
		} `json:"products"`
		Orders []struct {
			OrderNo string `json:"order_no"`
			Status  string `json:"status"`
			PayCent int64  `json:"pay_cent"`
		} `json:"orders"`
		AfterSales []struct {
			No     string `json:"after_sale_no"`
			Status string `json:"status"`
		} `json:"after_sales"`
		Stocks []struct {
			SkuID     int64 `json:"sku_id"`
			Available int64 `json:"available"`
		} `json:"stocks"`
		TotalOrders          int64    `json:"total_orders"`
		PaidOrders           int64    `json:"paid_orders"`
		CompletedOrders      int64    `json:"completed_orders"`
		CancelledOrders      int64    `json:"cancelled_orders"`
		PaidCent             int64    `json:"paid_cent"`
		Total                int64    `json:"total"`
		Requested            int64    `json:"requested"`
		Approved             int64    `json:"approved"`
		Refunded             int64    `json:"refunded"`
		RefundedCent         int64    `json:"refunded_cent"`
		DiscountCent         int64    `json:"discount_cent"`
		ShippingDiscountCent int64    `json:"shipping_discount_cent"`
		Applied              []string `json:"applied"`
		Results              []struct {
			Title   string `json:"title"`
			Content string `json:"content"`
			Kind    string `json:"kind"`
		} `json:"results"`
		Campaign struct {
			Code   string `json:"code"`
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"campaign"`
		Rule struct {
			Code          string `json:"code"`
			ConditionExpr string `json:"condition_expr"`
			EffectJSON    string `json:"effect_json"`
		} `json:"rule"`
		Answer string `json:"answer"`
	}
	if err := json.Unmarshal([]byte(toolResult), &out); err != nil {
		return "我暂时无法读取这项信息，请稍后再试或联系人工客服。"
	}
	switch toolName {
	case "search_knowledge":
		if len(out.Results) == 0 {
			return "知识库里没有找到相关内容，可以换个问法或联系人工客服。"
		}
		var b strings.Builder
		for i, r := range out.Results {
			if i >= 3 {
				break
			}
			content := []rune(r.Content)
			if len(content) > 160 {
				content = content[:160]
			}
			fmt.Fprintf(&b, "- %s：%s\n", r.Title, string(content))
		}
		return strings.TrimRight(b.String(), "\n")
	case "search_policy":
		if out.Answer == "" {
			return "没有找到对应的商城规则，建议转人工客服确认。"
		}
		return out.Answer
	case "sales_summary":
		return fmt.Sprintf("最近 30 天共 %d 笔订单，已支付 %d 笔，完成 %d 笔，取消 %d 笔，支付金额 ¥%.2f。",
			out.TotalOrders, out.PaidOrders, out.CompletedOrders, out.CancelledOrders, float64(out.PaidCent)/100)
	case "refund_summary":
		return fmt.Sprintf("最近 30 天售后 %d 条，待处理 %d 条，已通过 %d 条，已退款 %d 条，退款金额 ¥%.2f。",
			out.Total, out.Requested, out.Approved, out.Refunded, float64(out.RefundedCent)/100)
	case "preview_campaign":
		return fmt.Sprintf("试算结果：优惠 %.2f 元，运费优惠 %.2f 元；命中规则 %v。", float64(out.DiscountCent)/100, float64(out.ShippingDiscountCent)/100, out.Applied)
	case "draft_campaign":
		return fmt.Sprintf("已生成活动草案 %s（%s，状态 %s）：规则条件 %s，优惠 %s。草案未保存，需管理员确认。",
			out.Campaign.Code, out.Campaign.Name, out.Campaign.Status, out.Rule.ConditionExpr, out.Rule.EffectJSON)
	case "low_stock":
		var b strings.Builder
		fmt.Fprintf(&b, "库存偏低的 SKU 共 %d 个，例如：\n", out.Total)
		for i, st := range out.Stocks {
			if i >= 5 {
				break
			}
			fmt.Fprintf(&b, "- SKU %d：可用 %d\n", st.SkuID, st.Available)
		}
		return strings.TrimRight(b.String(), "\n")
	case "list_my_orders", "get_my_order":
		if len(out.Orders) == 0 {
			return "没有查到订单记录。"
		}
		var b strings.Builder
		fmt.Fprintf(&b, "最近 %d 笔订单：\n", len(out.Orders))
		for i, o := range out.Orders {
			if i >= 3 {
				break
			}
			fmt.Fprintf(&b, "- %s：%s，¥%.2f\n", o.OrderNo, o.Status, float64(o.PayCent)/100)
		}
		return strings.TrimRight(b.String(), "\n")
	case "list_my_after_sales", "get_my_after_sale":
		if len(out.AfterSales) == 0 {
			return "没有查到售后记录。"
		}
		var b strings.Builder
		fmt.Fprintf(&b, "最近 %d 条售后记录：\n", len(out.AfterSales))
		for i, a := range out.AfterSales {
			if i >= 3 {
				break
			}
			fmt.Fprintf(&b, "- %s：%s\n", a.No, a.Status)
		}
		return strings.TrimRight(b.String(), "\n")
	case "search_products", "get_product":
		if len(out.Products) == 0 {
			return "没有找到匹配的商品，可以换个关键词或预算试试。"
		}
		var b strings.Builder
		fmt.Fprintf(&b, "找到 %d 件商品：\n", len(out.Products))
		for i, p := range out.Products {
			if i >= 3 {
				break
			}
			fmt.Fprintf(&b, "- %s（¥%.2f）\n", p.Name, float64(p.PriceCent)/100)
		}
		b.WriteString("需要我按价格或用途再筛选吗？")
		return b.String()
	default:
		return "没有找到相关记录，可以换个关键词试试。"
	}
}
