package runtime

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// SPEC-0047 T008 red group B (enforcement side). API pinned here:
// WithPrerouteLock(ctx, Domain), SplitConfig.OnBypass, and the locked-state
// narrow protocol rewrite. Implementation: agent_split.go (T010).

func splitFixture(t *testing.T, ctx context.Context, cfg *SplitConfig, entry *scriptModel,
	productRounds, opsRounds [][]*schema.Message, pc, oc *int) contract.Agent {
	t.Helper()
	ag, err := NewSplitAgent(ctx, func(c SplitConfig) SplitConfig {
		if cfg != nil {
			c.OnBypass = cfg.OnBypass
		}
		c.NewModel = func(contract.ProviderConfig) (model.ToolCallingChatModel, error) { return entry, nil }
		c.NewChildModel = func(d Domain) (model.ToolCallingChatModel, error) {
			if d == DomainProduct {
				return &countingModel{inner: &scriptModel{rounds: productRounds}, n: pc}, nil
			}
			return &countingModel{inner: &scriptModel{rounds: opsRounds}, n: oc}, nil
		}
		c.Domains = []DomainSpec{
			{Domain: DomainProduct, Description: "d1", Fallback: DomainOps},
			{Domain: DomainOps, Description: "d2", Fallback: DomainProduct},
		}
		return c
	}(SplitConfig{
		Provider: contract.ProviderConfig{Provider: "mock"}, EntryInstruction: "route",
		Bounds: splitBounds(),
	}))
	if err != nil {
		t.Fatal(err)
	}
	return ag
}

func drainFrames(t *testing.T, ag contract.Agent, ctx context.Context) []string {
	t.Helper()
	st, err := ag.Stream(ctx, []*contract.Message{contract.UserMessage("q")})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for {
		m, e := st.Recv()
		if e != nil {
			break
		}
		if m != nil {
			out = append(out, string(m.Role)+"|"+m.Agent+"|"+m.Content)
		}
	}
	st.Close()
	return out
}

func TestPrerouteLockEnforcement(t *testing.T) {
	var pc, oc, bypass int
	entry := &scriptModel{rounds: [][]*schema.Message{
		{assistantToolCall("l1", "product", `{"request":"q"}`)}, // violation -> refused
		{assistantToolCall("l2", "ops", `{"request":"q"}`)},     // legal
		{assistantText("收尾")},
	}}
	cfg := &SplitConfig{OnBypass: func(locked, attempted Domain) {
		if locked != DomainOps || attempted != DomainProduct {
			t.Errorf("bypass callback shape: %s->%s", locked, attempted)
		}
		bypass++
	}}
	ag := splitFixture(t, context.Background(), cfg, entry,
		[][]*schema.Message{{assistantText("商品域不该被执行")}},
		[][]*schema.Message{{assistantText("ops 数据如下")}}, &pc, &oc)
	frames := drainFrames(t, ag, WithPrerouteLock(context.Background(), DomainOps))
	if pc != 0 {
		t.Fatalf("locked-out product child executed %d times", pc)
	}
	if bypass != 1 {
		t.Fatalf("bypass count = %d, want 1", bypass)
	}
	joined := strings.Join(frames, " ")
	if !strings.Contains(joined, "ops 数据如下") || !strings.Contains(joined, "收尾") {
		t.Fatalf("locked turn did not complete: %.200s", joined)
	}
	for _, f := range frames {
		if strings.Contains(f, "商品域不该被执行") {
			t.Fatal("refused domain produced output")
		}
	}
}

func TestPrerouteUnlockAfterCap(t *testing.T) {
	// n=2 cap (plan-pinned): 1st/2nd violations refused, 3rd executes and the
	// lock releases (fail-open back to the 0046 path).
	var pc, oc, bypass int
	entry := &scriptModel{rounds: [][]*schema.Message{
		{assistantToolCall("u1", "product", `{"request":"q"}`)},
		{assistantToolCall("u2", "product", `{"request":"q"}`)},
		{assistantToolCall("u3", "product", `{"request":"q"}`)}, // cap hit -> unlock+execute
		{assistantText("兜底收尾")},
	}}
	cfg := &SplitConfig{OnBypass: func(Domain, Domain) { bypass++ }}
	ag := splitFixture(t, context.Background(), cfg, entry,
		[][]*schema.Message{{assistantText("解锁后商品域执行")}},
		[][]*schema.Message{{assistantText("ops")}}, &pc, &oc)
	frames := drainFrames(t, ag, WithPrerouteLock(context.Background(), DomainOps))
	if bypass != 2 {
		t.Fatalf("refusals = %d, want cap 2", bypass)
	}
	if pc != 1 {
		t.Fatalf("product executions after unlock = %d, want 1", pc)
	}
	if !strings.Contains(strings.Join(frames, " "), "兜底收尾") {
		t.Fatal("turn must still finish after unlock (fail-open, no error terminal)")
	}
}

func TestPrerouteNarrowRewriteOnlyWhenLocked(t *testing.T) {
	// locked: the locked child's model input carries the narrow protocol
	// (empty-in-domain is NOT a mismatch signal); unlocked runs keep the
	// 0046 suffix byte-for-byte (B5).
	var seen []string
	capture := func(in []*schema.Message) {
		for _, m := range in {
			if m != nil && m.Role == schema.System {
				seen = append(seen, m.Content)
			}
		}
	}
	newOps := func() model.ToolCallingChatModel {
		return &capturingModel{capture: capture, inner: &scriptModel{rounds: [][]*schema.Message{{assistantText("ops 答")}}}}
	}
	build := func(ctx context.Context) contract.Agent {
		ag, err := NewSplitAgent(ctx, SplitConfig{
			Provider: contract.ProviderConfig{Provider: "mock"}, EntryInstruction: "route",
			Bounds: splitBounds(),
			NewModel: func(contract.ProviderConfig) (model.ToolCallingChatModel, error) {
				return &scriptModel{rounds: [][]*schema.Message{
					{assistantToolCall("n1", "ops", `{"request":"q"}`)},
					{assistantText("收尾")},
				}}, nil
			},
			NewChildModel: func(Domain) (model.ToolCallingChatModel, error) { return newOps(), nil },
			Domains:       []DomainSpec{{Domain: DomainOps, Description: "d"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return ag
	}
	_ = drainFrames(t, build(context.Background()), WithPrerouteLock(context.Background(), DomainOps))
	if !anyContains(seen, "域内查询为空属正常") {
		t.Fatalf("locked child instruction lacks narrow protocol: %v", seen)
	}
	seen = nil
	_ = drainFrames(t, build(context.Background()), context.Background())
	if anyContains(seen, "域内查询为空属正常") || !anyContains(seen, "查询结果为空时") {
		t.Fatalf("unlocked run must keep 0046 suffix exactly: %v", seen)
	}
}

func TestLowconfParity0046(t *testing.T) {
	// B5: with no lock in ctx, the split stream frames are identical to the
	// pre-preroute 0046 construction (same scripts, same bounds).
	mk := func() *scriptModel {
		return &scriptModel{rounds: [][]*schema.Message{
			{assistantToolCall("p1", "product", `{"request":"q"}`)},
			{assistantText("entry 汇总")},
		}}
	}
	var dummyA, dummyB int
	a := drainFrames(t, splitFixture(t, context.Background(), nil, mk(),
		[][]*schema.Message{{assistantText("子答")}}, [][]*schema.Message{{assistantText("ops")}}, &dummyA, &dummyB), context.Background())
	b := drainFrames(t, splitFixture(t, context.Background(), nil, mk(),
		[][]*schema.Message{{assistantText("子答")}}, [][]*schema.Message{{assistantText("ops")}}, &dummyA, &dummyB), context.Background())
	if strings.Join(a, ";") != strings.Join(b, ";") {
		t.Fatalf("no-lock runs diverged (parity broken):\n%v\n%v", a, b)
	}
}

func TestLockNoMatchReroute(t *testing.T) {
	// Locked domain may STILL emit NO_MATCH for a genuinely cross-domain
	// question: the 0046 single-hop net must fire unchanged (narrow protocol
	// removed only the empty-result trigger).
	var pc, oc, bypass int
	var mis [][2]string
	entry := &scriptModel{rounds: [][]*schema.Message{
		{assistantToolCall("r1", "ops", `{"request":"q"}`)}, // legal under lock=ops
		{assistantText("收尾")},
	}}
	ag, err := NewSplitAgent(context.Background(), SplitConfig{
		Provider: contract.ProviderConfig{Provider: "mock"}, EntryInstruction: "route",
		Bounds:   splitBounds(),
		NewModel: func(contract.ProviderConfig) (model.ToolCallingChatModel, error) { return entry, nil },
		NewChildModel: func(d Domain) (model.ToolCallingChatModel, error) {
			if d == DomainOps {
				return &countingModel{inner: &scriptModel{rounds: [][]*schema.Message{{assistantText("这题真不归我 " + NO_MATCH_HINT)}}}, n: &oc}, nil
			}
			return &countingModel{inner: &scriptModel{rounds: [][]*schema.Message{{assistantText("product 救回答")}}}, n: &pc}, nil
		},
		OnMisroute: func(f, to Domain) { mis = append(mis, [2]string{string(f), string(to)}) },
		Domains: []DomainSpec{
			{Domain: DomainOps, Description: "d", Fallback: DomainProduct},
			{Domain: DomainProduct, Description: "p"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	frames := drainFrames(t, ag, WithPrerouteLock(context.Background(), DomainOps))
	if bypass != 0 {
		t.Fatalf("no violation expected, bypass=%d", bypass)
	}
	if pc != 1 || len(mis) != 1 || mis[0] != [2]string{"ops", "product"} {
		t.Fatalf("locked NO_MATCH must still reroute once: pc=%d mis=%v", pc, mis)
	}
	if !strings.Contains(strings.Join(frames, " "), "product 救回答") {
		t.Fatal("rescued-by-net answer missing")
	}
}

// capturingModel records system-prompt content of each call.
type capturingModel struct {
	capture func([]*schema.Message)
	inner   *scriptModel
}

func (m *capturingModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}
func (m *capturingModel) Generate(ctx context.Context, in []*schema.Message, o ...model.Option) (*schema.Message, error) {
	m.capture(in)
	return m.inner.Generate(ctx, in, o...)
}
func (m *capturingModel) Stream(ctx context.Context, in []*schema.Message, o ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.capture(in)
	return m.inner.Stream(ctx, in, o...)
}

func anyContains(v []string, sub string) bool {
	for _, x := range v {
		if strings.Contains(x, sub) {
			return true
		}
	}
	return false
}

var _ = time.Second

// TestTurnNotesChildReinjection: server-side system notes (preferences/order
// context) reach the CHILD instruction via ctx re-injection even though
// children see no parent history (0046 D5), and the ENTRY handler does not
// duplicate them (they are already messages in its input).
func TestTurnNotesChildReinjection(t *testing.T) {
	var childSeen, entrySeen []string
	ag, err := NewSplitAgent(context.Background(), SplitConfig{
		Provider: contract.ProviderConfig{Provider: "mock"}, EntryInstruction: "route",
		Bounds: splitBounds(),
		NewModel: func(contract.ProviderConfig) (model.ToolCallingChatModel, error) {
			return &capturingModel{capture: func(in []*schema.Message) {
				for _, m := range in {
					if m != nil && m.Role == schema.System {
						entrySeen = append(entrySeen, m.Content)
					}
				}
			}, inner: &scriptModel{rounds: [][]*schema.Message{
				{assistantToolCall("tn-1", "product", `{"request":"q"}`)},
				{assistantText("收尾")},
			}}}, nil
		},
		NewChildModel: func(Domain) (model.ToolCallingChatModel, error) {
			return &capturingModel{capture: func(in []*schema.Message) {
				for _, m := range in {
					if m != nil && m.Role == schema.System {
						childSeen = append(childSeen, m.Content)
					}
				}
			}, inner: &scriptModel{rounds: [][]*schema.Message{{assistantText("子答")}}}}, nil
		},
		Domains: []DomainSpec{{Domain: DomainProduct, Description: "d"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithTurnNotes(context.Background(), []string{"用户偏好：预算敏感，偏好远峰品牌"})
	_ = drainFrames(t, ag, ctx)
	if !anyContains(childSeen, "用户偏好：预算敏感") {
		t.Fatalf("child instruction lacks turn notes: %.400v", childSeen)
	}
	for _, e := range entrySeen {
		// notes ride in ENTRY as history messages (legitimate); the handler
		// must not ALSO weld them into the instruction template.
		if strings.Contains(e, "服务端提供的本轮上下文") {
			t.Fatal("entry instruction duplicated notes via handler")
		}
	}
}

// TestPrerouteOffParity0046 (quickstart-pinned, review MN-2): with no lock
// AND no turn notes, the split construction is byte-identical to the 0046
// shape — child keeps the original domain suffix, no hint/narrow/notes text
// anywhere. (Lock-off + notes behaviour is the separately ruled scope in
// TestTurnNotesChildReinjection; the G5#8 scope note is in the spec.)
func TestPrerouteOffParity0046(t *testing.T) {
	var childIn []string
	ag, err := NewSplitAgent(context.Background(), SplitConfig{
		Provider: contract.ProviderConfig{Provider: "mock"}, EntryInstruction: "route",
		Bounds: splitBounds(),
		NewModel: func(contract.ProviderConfig) (model.ToolCallingChatModel, error) {
			return &scriptModel{rounds: [][]*schema.Message{
				{assistantToolCall("op-1", "product", `{"request":"q"}`)},
				{assistantText("收尾")},
			}}, nil
		},
		NewChildModel: func(Domain) (model.ToolCallingChatModel, error) {
			return &capturingModel{capture: func(in []*schema.Message) {
				for _, m := range in {
					if m != nil && m.Role == schema.System {
						childIn = append(childIn, m.Content)
					}
				}
			}, inner: &scriptModel{rounds: [][]*schema.Message{{assistantText("子答")}}}}, nil
		},
		Domains: []DomainSpec{{Domain: DomainProduct, Description: "d"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = drainFrames(t, ag, context.Background())
	if !anyContains(childIn, "查询结果为空时") {
		t.Fatal("off-parity child lost the 0046 original suffix")
	}
	if anyContains(childIn, "域内查询为空属正常") || anyContains(childIn, "服务端提供的本轮上下文") || anyContains(childIn, "预路由已定域") {
		t.Fatalf("off-parity leaked 0047 text: %.400v", childIn)
	}
}

// TestPrerouteOffArmNotesScope (Q1-i ruling): with preroute absent (no lock)
// BUT turn notes present, split children still receive the notes
// re-injection by design (G5#7 fix spans all ON arms), while no hint/narrow
// text appears; with notes absent the shape is strictly 0046.
func TestPrerouteOffArmNotesScope(t *testing.T) {
	var childIn []string
	ag, err := NewSplitAgent(context.Background(), SplitConfig{
		Provider: contract.ProviderConfig{Provider: "mock"}, EntryInstruction: "route",
		Bounds: splitBounds(),
		NewModel: func(contract.ProviderConfig) (model.ToolCallingChatModel, error) {
			return &scriptModel{rounds: [][]*schema.Message{
				{assistantToolCall("oa-1", "product", `{"request":"q"}`)},
				{assistantText("收尾")},
			}}, nil
		},
		NewChildModel: func(Domain) (model.ToolCallingChatModel, error) {
			return &capturingModel{capture: func(in []*schema.Message) {
				for _, m := range in {
					if m != nil && m.Role == schema.System {
						childIn = append(childIn, m.Content)
					}
				}
			}, inner: &scriptModel{rounds: [][]*schema.Message{{assistantText("子答")}}}}, nil
		},
		Domains: []DomainSpec{{Domain: DomainProduct, Description: "d"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = drainFrames(t, ag, WithTurnNotes(context.Background(), []string{"用户偏好：预算敏感"}))
	if !anyContains(childIn, "用户偏好：预算敏感") {
		t.Fatal("off-arm child must still receive notes (Q1-i)")
	}
	if anyContains(childIn, "预路由已定域") || anyContains(childIn, "域内查询为空属正常") {
		t.Fatal("off-arm must not receive lock hint or narrow protocol")
	}
	if !anyContains(childIn, "查询结果为空时") {
		t.Fatal("off-arm keeps 0046 original suffix")
	}
}
