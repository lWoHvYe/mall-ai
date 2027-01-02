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

// SPEC-0046 T003 red group A (runtime seam) — new-behavior red-first.
// The API surface below (contract Message.Agent, Domain*, NewSplitAgent,
// NO_MATCH_HINT) is the intended contract; tests fail BEFORE implementation.

// scriptModel replays pre-built assistant messages per call (Stream path).
type scriptModel struct {
	rounds [][]*schema.Message
	i      int
	calls  int
}

func (m *scriptModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}
func (m *scriptModel) Generate(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	return schema.AssistantMessage("gen", nil), nil
}
func (m *scriptModel) Stream(_ context.Context, _ []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.calls++
	idx := m.i
	if idx >= len(m.rounds) {
		idx = len(m.rounds) - 1
	} else {
		m.i++
	}
	return schema.StreamReaderFromArray(m.rounds[idx]), nil
}

func assistantToolCall(id, name, args string) *schema.Message {
	i := 0
	return &schema.Message{Role: schema.Assistant, ToolCalls: []schema.ToolCall{
		{ID: id, Type: "function", Function: schema.FunctionCall{Name: name, Arguments: args}, Index: &i},
	}}
}

func assistantText(s string) *schema.Message { return schema.AssistantMessage(s, nil) }

func splitBounds() AgentBounds {
	return AgentBounds{MaxIterations: 8, WallClock: 5 * time.Second, TotalWallClock: 9 * time.Second, MisrouteMax: 1}
}

func TestNeutralMessageAgentField(t *testing.T) {
	m := fromSchemaMessage(&schema.Message{Role: schema.Assistant, Content: "x",
		Extra: map[string]any{"agent": "product"}})
	if m.Agent != "product" {
		t.Fatalf("Agent = %q, want product", m.Agent)
	}
	msg := &contract.Message{Role: contract.RoleAssistant, Content: "y"}
	contract.WithAgent("ops")(msg)
	if msg.Agent != "ops" {
		t.Fatalf("WithAgent option failed: %q", msg.Agent)
	}
	if (fromSchemaMessage(&schema.Message{Role: schema.Assistant, Content: "z"})).Agent != "" {
		t.Fatal("absent Extra must map to empty agent")
	}
}

func TestDomainFromAgentName(t *testing.T) {
	for in, want := range map[string]string{"product": "product", "order_aftersales": "order_aftersales",
		"marketing": "marketing", "ops": "ops", "mall-assistant": "entry", "anything-else": "entry"} {
		if got := DomainFromAgentName(in); string(got) != want {
			t.Fatalf("DomainFromAgentName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSplitAttribution(t *testing.T) {
	// entry: round0 calls domain tool product; round1 final summary.
	entry := &scriptModel{rounds: [][]*schema.Message{
		{assistantToolCall("t1", "product", `{"request":"找键盘"}`)},
		{assistantText("汇总：已找到")},
	}}
	child := &scriptModel{rounds: [][]*schema.Message{{assistantText("子答：机械键盘")}}}
	noop := func() *scriptModel { return &scriptModel{rounds: [][]*schema.Message{{assistantText("noop")}}} }

	kt, err := InferTool("search_policy", "k", func(_ context.Context, _ map[string]any) (map[string]any, error) {
		return map[string]any{"hit": true}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := NewSplitAgent(context.Background(), SplitConfig{
		Provider:         contract.ProviderConfig{Provider: "mock"},
		EntryInstruction: "route",
		EntryTools:       []contract.Tool{kt},
		Bounds:           splitBounds(),
		NewModel:         func(contract.ProviderConfig) (model.ToolCallingChatModel, error) { return entry, nil },
		NewChildModel:    func(Domain) (model.ToolCallingChatModel, error) { return child, nil },
		Domains: []DomainSpec{
			{Domain: DomainProduct, Description: "商品", Instruction: "只答商品题", Tools: nil, Fallback: DomainOps},
			{Domain: DomainOps, Description: "经营", Instruction: "只答经营题", Tools: nil},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = noop
	st, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage("找键盘")})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var sawChild, sawEntry bool
	for {
		m, e := st.Recv()
		if e != nil {
			break
		}
		if m == nil {
			continue
		}
		if testing.Verbose() {
			t.Logf("frame role=%s agent=%q content=%.40s tools=%d", m.Role, m.Agent, m.Content, len(m.ToolCalls))
		}
		if strings.Contains(m.Content, "子答") && m.Agent == "product" {
			sawChild = true
		}
		if strings.Contains(m.Content, "汇总") && (m.Agent == "entry" || m.Agent == "") {
			sawEntry = true
		}
	}
	if !sawChild {
		t.Fatal("child answer frame missing agent attribution")
	}
	if !sawEntry {
		t.Fatal("entry final frame missing")
	}
}

// (TestRerouteOnceAndDraftGuard removed @ round-2 MN-a: its second pass
// shared the entry scriptModel and replayed a text-only round — vacuous.
// TestMisrouteRerouteOnce / TestNoRerouteWhenDraftEmitted / TestSubWallClock-
// FallbackDone supersede S5/S6/S7 with fresh models and real branch hits.)

type countingModel struct {
	inner *scriptModel
	n     *int
}

func (c *countingModel) WithTools(tl []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return c, nil
}
func (c *countingModel) Generate(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	return c.inner.Generate(ctx, in, opts...)
}
func (c *countingModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	*c.n++
	return c.inner.Stream(ctx, in, opts...)
}

func TestSubBoundsEnforced(t *testing.T) {
	// child burns iterations without concluding: entry must still complete
	// (tool-level error/fallback semantics, never a turn error).
	entry := &scriptModel{rounds: [][]*schema.Message{
		{assistantToolCall("t1", "product", `{"request":"死循环"}`)},
		{assistantText("entry 收尾")},
	}}
	loop := &scriptModel{rounds: [][]*schema.Message{
		{assistantToolCall("c1", "nonexistent_tool", `{}`)},
	}}
	agent, err := NewSplitAgent(context.Background(), SplitConfig{
		Provider:      contract.ProviderConfig{Provider: "mock"},
		Bounds:        AgentBounds{MaxIterations: 2, WallClock: 3 * time.Second, TotalWallClock: 9 * time.Second, MisrouteMax: 0},
		NewModel:      func(contract.ProviderConfig) (model.ToolCallingChatModel, error) { return entry, nil },
		NewChildModel: func(Domain) (model.ToolCallingChatModel, error) { return loop, nil },
		Domains:       []DomainSpec{{Domain: DomainProduct, Description: "d"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage("q")})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var done bool
	for {
		m, e := st.Recv()
		if e != nil {
			break
		}
		if m != nil && strings.Contains(m.Content, "entry 收尾") {
			done = true
		}
	}
	if !done {
		t.Fatal("sub-agent overflow must not break the entry turn (Q6 tool-level semantics)")
	}
}

// --- SPEC-0046 quickstart-pinned names (CODE-REVIEW MJ-3) -----------------
// Fresh model instances per test: the combined TestRerouteOnceAndDraftGuard
// shared its entry scriptModel across passes, so its guard pass replayed the
// final text-only round (child never fired) — vacuous. These named tests are
// non-vacuous by construction (each rebuilds entry/child scripts).

func TestMisrouteRerouteOnce(t *testing.T) {
	var mis [][2]string
	var productCalls, opsCalls int
	agent, err := NewSplitAgent(context.Background(), SplitConfig{
		Provider: contract.ProviderConfig{Provider: "mock"}, EntryInstruction: "route",
		Bounds: splitBounds(),
		NewModel: func(contract.ProviderConfig) (model.ToolCallingChatModel, error) {
			return &scriptModel{rounds: [][]*schema.Message{
				{assistantToolCall("ro-1", "product", `{"request":"q"}`)},
				{assistantText("entry 收尾")},
			}}, nil
		},
		NewChildModel: func(d Domain) (model.ToolCallingChatModel, error) {
			if d == DomainProduct {
				return &countingModel{inner: &scriptModel{rounds: [][]*schema.Message{{assistantText("商品域做不了 " + NO_MATCH_HINT)}}}, n: &productCalls}, nil
			}
			// fallback ALSO mismatches: proves the direct-inner hop cannot
			// chain (its own reroute arm is bypassed).
			return &countingModel{inner: &scriptModel{rounds: [][]*schema.Message{{assistantText("经营域也做不了 " + NO_MATCH_HINT)}}}, n: &opsCalls}, nil
		},
		OnMisroute: func(from, to Domain) { mis = append(mis, [2]string{string(from), string(to)}) },
		Domains: []DomainSpec{
			{Domain: DomainProduct, Description: "d1", Fallback: DomainOps},
			{Domain: DomainOps, Description: "d2", Fallback: DomainProduct}, // hop-back bait
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage("q")})
	if err != nil {
		t.Fatal(err)
	}
	var sawFallback bool
	for {
		m, e := st.Recv()
		if e != nil {
			break
		}
		if m != nil && strings.Contains(m.Content, "经营域也做不了") {
			sawFallback = true
		}
	}
	st.Close()
	if !sawFallback {
		t.Fatal("single-hop fallback answer did not surface")
	}
	if len(mis) != 1 || mis[0] != [2]string{"product", "ops"} {
		t.Fatalf("misroute must fire exactly once, got %v", mis)
	}
	if productCalls != 1 || opsCalls != 1 {
		t.Fatalf("hop-back bait executed: productCalls=%d opsCalls=%d", productCalls, opsCalls)
	}
}

func TestNoRerouteWhenDraftEmitted(t *testing.T) {
	var mis [][2]string
	var opsCalls int
	agent, err := NewSplitAgent(context.Background(), SplitConfig{
		Provider: contract.ProviderConfig{Provider: "mock"}, EntryInstruction: "route",
		Bounds: splitBounds(),
		NewModel: func(contract.ProviderConfig) (model.ToolCallingChatModel, error) {
			return &scriptModel{rounds: [][]*schema.Message{
				{assistantToolCall("dg-1", "product", `{"request":"q"}`)},
				{assistantText("entry 收尾")},
			}}, nil
		},
		NewChildModel: func(d Domain) (model.ToolCallingChatModel, error) {
			if d == DomainProduct {
				return &scriptModel{rounds: [][]*schema.Message{
					{assistantText("商品域做不了 " + NO_MATCH_HINT)},
				}}, nil
			}
			return &countingModel{inner: &scriptModel{rounds: [][]*schema.Message{{assistantText("经营域答案")}}}, n: &opsCalls}, nil
		},
		HasDraft:   func(context.Context) bool { return true }, // S6 guard armed
		OnMisroute: func(from, to Domain) { mis = append(mis, [2]string{string(from), string(to)}) },
		Domains: []DomainSpec{
			{Domain: DomainProduct, Description: "d1", Fallback: DomainOps},
			{Domain: DomainOps, Description: "d2"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage("q")})
	if err != nil {
		t.Fatal(err)
	}
	var sawFirst bool
	for {
		m, e := st.Recv()
		if e != nil {
			break
		}
		if m != nil && strings.Contains(m.Content, "商品域做不了") {
			sawFirst = true
		}
	}
	st.Close()
	if len(mis) != 0 || opsCalls != 0 {
		t.Fatalf("reroute fired despite existing draft (S6): mis=%v opsCalls=%d", mis, opsCalls)
	}
	if !sawFirst {
		t.Fatal("first-domain answer must surface unchanged when guard trips")
	}
}

// delayedModel simulates a slow child so the per-child wall-clock branch of
// boundedTool (not the iteration cap) is exercised (S7).
type delayedModel struct {
	d     time.Duration
	inner *scriptModel
}

func (m *delayedModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}
func (m *delayedModel) Generate(ctx context.Context, in []*schema.Message, o ...model.Option) (*schema.Message, error) {
	time.Sleep(m.d)
	return m.inner.Generate(ctx, in, o...)
}
func (m *delayedModel) Stream(ctx context.Context, in []*schema.Message, o ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	// Cooperative like real provider clients (HTTP honors ctx): the wall
	// clock is enforced BY CONTEXT PROPAGATION; a client that ignored
	// cancellation would fall back to its own request timeout (bounded),
	// documented in agent_split.go.
	t := time.NewTimer(m.d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-t.C:
		return m.inner.Stream(ctx, in, o...)
	}
}

func TestSubWallClockFallbackDone(t *testing.T) {
	bounds := AgentBounds{MaxIterations: 8, WallClock: 20 * time.Millisecond,
		TotalWallClock: 60 * time.Second, MisrouteMax: 1}
	var mis [][2]string
	agent, err := NewSplitAgent(context.Background(), SplitConfig{
		Provider: contract.ProviderConfig{Provider: "mock"}, EntryInstruction: "route",
		Bounds: bounds,
		NewModel: func(contract.ProviderConfig) (model.ToolCallingChatModel, error) {
			return &scriptModel{rounds: [][]*schema.Message{
				{assistantToolCall("wc-1", "product", `{"request":"q"}`)},
				{assistantText("超时兜底收尾")},
			}}, nil
		},
		NewChildModel: func(Domain) (model.ToolCallingChatModel, error) {
			return &delayedModel{d: 120 * time.Millisecond, inner: &scriptModel{rounds: [][]*schema.Message{
				{assistantText("迟到的子答")},
			}}}, nil
		},
		OnMisroute: func(from, to Domain) { mis = append(mis, [2]string{string(from), string(to)}) },
		Domains:    []DomainSpec{{Domain: DomainProduct, Description: "d1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage("q")})
	if err != nil {
		t.Fatal(err)
	}
	var sawFinal, sawLate bool
	var recvErrs int
	for {
		m, e := st.Recv()
		if e != nil {
			recvErrs++
			break
		}
		if m == nil {
			continue
		}
		if strings.Contains(m.Content, "超时兜底收尾") {
			sawFinal = true
		}
		if strings.Contains(m.Content, "迟到的子答") {
			sawLate = true
		}
	}
	st.Close()
	if sawLate {
		t.Fatal("wall-clock exceeded but late child answer still surfaced")
	}
	if !sawFinal {
		t.Fatal("child wall-clock breach must stay tool-level: entry must still reach its final turn")
	}
	if len(mis) != 0 {
		t.Fatalf("timeout must not count as misroute: %v", mis)
	}
}

// MN-R1: the REROUTE (fallback) arm must obey the same containment contract
// as the primary arm: a fallback-domain failure stays tool-level (fixed
// wording), the late answer never surfaces, entry still finishes, and the
// single hop is counted exactly once.
func TestFallbackArmErrorContained(t *testing.T) {
	bounds := AgentBounds{MaxIterations: 8, WallClock: 20 * time.Millisecond,
		TotalWallClock: 60 * time.Second, MisrouteMax: 1}
	var mis [][2]string
	agent, err := NewSplitAgent(context.Background(), SplitConfig{
		Provider: contract.ProviderConfig{Provider: "mock"}, EntryInstruction: "route",
		Bounds: bounds,
		NewModel: func(contract.ProviderConfig) (model.ToolCallingChatModel, error) {
			return &scriptModel{rounds: [][]*schema.Message{
				{assistantToolCall("fa-1", "product", `{"request":"q"}`)},
				{assistantText("兜底收尾")},
			}}, nil
		},
		NewChildModel: func(d Domain) (model.ToolCallingChatModel, error) {
			if d == DomainProduct {
				return &scriptModel{rounds: [][]*schema.Message{{assistantText("商品域做不了 " + NO_MATCH_HINT)}}}, nil
			}
			return &delayedModel{d: 120 * time.Millisecond, inner: &scriptModel{rounds: [][]*schema.Message{{assistantText("迟到的ops答")}}}}, nil
		},
		OnMisroute: func(from, to Domain) { mis = append(mis, [2]string{string(from), string(to)}) },
		Domains: []DomainSpec{
			{Domain: DomainProduct, Description: "d1", Fallback: DomainOps},
			{Domain: DomainOps, Description: "d2"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := agent.Stream(context.Background(), []*contract.Message{contract.UserMessage("q")})
	if err != nil {
		t.Fatal(err)
	}
	var sawFinal, sawLate, sawRaw bool
	for {
		m, e := st.Recv()
		if e != nil {
			break
		}
		if m == nil {
			continue
		}
		if strings.Contains(m.Content, "兜底收尾") {
			sawFinal = true
		}
		if strings.Contains(m.Content, "迟到的ops答") {
			sawLate = true
		}
		if strings.Contains(m.Content, "deadline") || strings.Contains(m.Content, "context canceled") {
			sawRaw = true
		}
	}
	st.Close()
	if sawLate || sawRaw {
		t.Fatalf("fallback arm leaked late/raw error: late=%v raw=%v", sawLate, sawRaw)
	}
	if !sawFinal {
		t.Fatal("fallback-arm failure must stay tool-level; entry must finish")
	}
	if len(mis) != 1 {
		t.Fatalf("misroute counter = %v, want the single hop counted once", mis)
	}
}
