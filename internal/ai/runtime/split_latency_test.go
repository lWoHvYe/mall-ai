package runtime

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// TestSplitLatencyGate — SPEC-0046 T013: same-script A/B of the pre-split
// agent vs the split topology through identical scripted streaming (no
// network). Isolated numeric gate (MALL_AI_SPLIT_LATENCY=1) against the
// frozen stage-2 Q1 constants (74/76 ms), +10% ceiling for the on-path,
// same convention family as MALL_AI_GUARD_LATENCY (0045).
func TestSplitLatencyGate(t *testing.T) {
	measure := func(build func() (contract.Agent, error)) (ttfb, e2e []float64) {
		ag, err := build()
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 30; i++ {
			t0 := time.Now()
			st, err := ag.Stream(context.Background(), []*contract.Message{contract.UserMessage("找键盘")})
			if err != nil {
				t.Fatal(err)
			}
			var first time.Time
			for {
				m, e := st.Recv()
				if e != nil {
					break
				}
				if m != nil && m.Content != "" && first.IsZero() {
					first = time.Now()
				}
			}
			st.Close()
			ttfb = append(ttfb, float64(first.Sub(t0).Microseconds())/1000.0)
			e2e = append(e2e, float64(time.Since(t0).Microseconds())/1000.0)
		}
		return
	}
	newModel := func(contract.ProviderConfig) (model.ToolCallingChatModel, error) {
		return &scriptModel{rounds: [][]*schema.Message{{assistantText("为你"), assistantText("找到 2 件键盘"), assistantText("，机械键盘 ¥299.00"), assistantText("、静音键盘 ¥199.00。")}}}, nil
	}
	offTTFB, offE2E := measure(func() (contract.Agent, error) {
		cm, _ := newModel(contract.ProviderConfig{})
		return newAgentWithModel(context.Background(), AgentConfig{Name: "off", Instruction: "x", MaxIterations: 3}, cm)
	})
	onTTFB, onE2E := measure(func() (contract.Agent, error) {
		// MN-4: the ON path must include a REAL child hop (entry
		// tool_call -> AgentTool -> child answer -> entry summary), else the
		// gate measures only the wrapper. Same user-visible payload family
		// as the OFF script (two visible assistant texts).
		ag, err := NewSplitAgent(context.Background(), SplitConfig{
			Provider: contract.ProviderConfig{Provider: "mock"}, EntryInstruction: "route",
			Bounds: AgentBounds{MaxIterations: 8, WallClock: 5 * time.Second, TotalWallClock: 9 * time.Second},
			NewModel: func(contract.ProviderConfig) (model.ToolCallingChatModel, error) {
				return &scriptModel{rounds: [][]*schema.Message{
					{assistantToolCall("sl-e", "product", `{"request":"找键盘"}`)},
					{assistantText("已推荐：")},
				}}, nil
			},
			NewChildModel: func(Domain) (model.ToolCallingChatModel, error) {
				return &scriptModel{rounds: [][]*schema.Message{{assistantText("机械键盘 ¥299.00 静音键盘 ¥199.00")}}}, nil
			},
			Domains: []DomainSpec{{Domain: DomainProduct, Description: "d"}},
		})
		return ag, err
	})
	p95 := func(v []float64) float64 { return percentile(v, 0.95) }
	med := func(v []float64) float64 { return percentile(v, 0.50) }
	t.Logf("split-latency OFF: ttfb med=%.2fms p95=%.2fms | e2e med=%.2fms p95=%.2fms", med(offTTFB), p95(offTTFB), med(offE2E), p95(offE2E))
	t.Logf("split-latency ON : ttfb med=%.2fms p95=%.2fms | e2e med=%.2fms p95=%.2fms", med(onTTFB), p95(onTTFB), med(onE2E), p95(onE2E))
	if os.Getenv("MALL_AI_SPLIT_LATENCY") != "" {
		// In-process wrapper-overhead check ONLY (scripted models, no
		// network): frozen stage-2 Q1 E2E p95 baseline = 76.0ms, ceiling
		// +10%. Primary live evidence = ai-eval max_latency 30s untouched
		// on both sides (EVAL-GATE artifact); MN-4 wording aligned.
		const baselineE2Ep95 = 76.0
		if p95(onE2E) > baselineE2Ep95*1.10 {
			t.Fatalf("SPLIT LATENCY GATE: on-path E2E p95 %.1fms exceeds frozen baseline %.1fms +10%%", p95(onE2E), baselineE2Ep95)
		}
	}
}

func percentile(vals []float64, p float64) float64 {
	s := append([]float64(nil), vals...)
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
	idx := int(float64(len(s))*p+0.999999) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s) {
		idx = len(s) - 1
	}
	return s[idx]
}
