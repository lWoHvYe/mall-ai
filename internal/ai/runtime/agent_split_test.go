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

func TestRerouteOnceAndDraftGuard(t *testing.T) {
	entry := &scriptModel{rounds: [][]*schema.Message{
		{assistantToolCall("t1", "product", `{"request":"经营问题"}`)},
		{assistantText("已转答")},
	}}
	var childCall int
	missile := &scriptModel{rounds: [][]*schema.Message{{assistantText("做不了 " + NO_MATCH_HINT)}}}
	opsAns := &scriptModel{rounds: [][]*schema.Message{{assistantText("ops 数据如下")}}}
	_ = missile
	var mis [][2]string

	newSplit := func(hasDraft bool) contract.Agent {
		childCall = 0
		mis = nil
		agent, err := NewSplitAgent(context.Background(), SplitConfig{
			Provider:         contract.ProviderConfig{Provider: "mock"},
			EntryInstruction: "route",
			Bounds:           splitBounds(),
			NewModel:         func(contract.ProviderConfig) (model.ToolCallingChatModel, error) { return entry, nil },
			NewChildModel: func(d Domain) (model.ToolCallingChatModel, error) {
				if d == DomainProduct {
					return &countingModel{inner: &scriptModel{rounds: [][]*schema.Message{{assistantText("做不了 " + NO_MATCH_HINT)}}}, n: &childCall}, nil
				}
				return opsAns, nil
			},
			HasDraft:   func(context.Context) bool { return hasDraft },
			OnMisroute: func(from, to Domain) { mis = append(mis, [2]string{string(from), string(to)}) },
			Domains: []DomainSpec{
				{Domain: DomainProduct, Description: "d1", Fallback: DomainOps},
				{Domain: DomainOps, Description: "d2"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return agent
	}

	// reroute allowed
	a := newSplit(false)
	st, err := a.Stream(context.Background(), []*contract.Message{contract.UserMessage("q")})
	if err != nil {
		t.Fatal(err)
	}
	var gotOps bool
	for {
		m, e := st.Recv()
		if e != nil {
			break
		}
		if m != nil && strings.Contains(m.Content, "ops 数据") {
			gotOps = true
		}
	}
	st.Close()
	if !gotOps {
		t.Fatal("fallback domain answer not surfaced")
	}
	if len(mis) != 1 || mis[0] != [2]string{"product", "ops"} {
		t.Fatalf("misroute events = %v", mis)
	}

	// draft already emitted -> NO reroute (double-draft guard, S6)
	b := newSplit(true)
	st2, err := b.Stream(context.Background(), []*contract.Message{contract.UserMessage("q")})
	if err != nil {
		t.Fatal(err)
	}
	var sawOps bool
	for {
		m, e := st2.Recv()
		if e != nil {
			break
		}
		if m != nil && strings.Contains(m.Content, "ops 数据") {
			sawOps = true
		}
	}
	st2.Close()
	if sawOps || len(mis) != 0 {
		t.Fatalf("reroute happened despite existing draft (S6 violated): sawOps=%v mis=%v", sawOps, mis)
	}
}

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
