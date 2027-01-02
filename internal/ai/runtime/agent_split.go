package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/adk"
	einotool "github.com/cloudwego/eino/components/tool"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
)

// agent_split.go — SPEC-0046: entry dispatch over domain sub-agents via the
// framework's AgentTool (adk.NewAgentTool), never a second agent abstraction.
// Facts pinned in START.md/1–5 (module cache): child events flow to the
// parent generator only with ToolsConfig.EmitInternalEvents (wired via
// AgentConfig.Split); they are NOT recorded in the parent runSession;
// Interrupted propagates via CompositeInterrupt; Exit/Transfer/BreakLoop are
// filtered at the boundary; children see NO parent history (request string
// only). Attribution rides event.AgentName -> schema Extra -> contract
// Message.Agent (observation only, AI-3).

// Domain is the closed attribution vocabulary (C-B `agent` enum mirror).
type Domain string

const (
	DomainEntry     Domain = "entry"
	DomainProduct   Domain = "product"
	DomainOrder     Domain = "order_aftersales"
	DomainMarketing Domain = "marketing"
	DomainOps       Domain = "ops"
)

// NO_MATCH_HINT is the protocol token a domain agent must end with when the
// question is outside its domain or its lookups came up empty (research R-5).
const NO_MATCH_HINT = "NO_MATCH_HINT"

// domainInstructionSuffix is appended to EVERY domain instruction so the
// protocol cannot be forgotten by a caller-supplied instruction (single
// source; entry reroute depends on it).
const domainInstructionSuffix = "\n\n域协议：本题不属于本域或查询结果为空时，回答必须以 " + NO_MATCH_HINT +
	" 结尾；不得虚构数据，不得越权调用工具。"

// domainInstructionSuffixNarrow is the MJ-1-A (human) LOCKED-state protocol:
// empty in-domain results are honest answers, NOT a cross-domain signal —
// only genuinely off-topic questions may emit NO_MATCH_HINT. Applied by the
// preroute handler via exact-string rewrite of the built instruction, and
// ONLY while the turn lock is held (unlocked/lowconf/off keep the original
// suffix byte-for-byte, spec US3#2 exception pointer).
const domainInstructionSuffixNarrow = "\n\n域协议（锁定）：仅当本题确属其他域时，回答必须以 " + NO_MATCH_HINT +
	" 结尾；域内查询为空属正常结果，如实作答，不得发 " + NO_MATCH_HINT + "；不得虚构数据，不得越权调用工具。"

// --- SPEC-0047 preroute lock (enforcement side) ---------------------------

// prerouteBypassCap is plan-pinned (D-4): after N refused violations the
// lock releases fail-open back to the 0046 path (prevents correction loops
// from becoming the amplification tail).
const prerouteBypassCap = 2

// PrerouteLockState is shared per turn (pointer in ctx, mutex-guarded:
// sibling domain tools can execute concurrently, ExecuteSequentially=false).
type PrerouteLockState struct {
	mu       sync.Mutex
	domain   Domain
	refusals int
	unlocked bool
}

type prerouteKey struct{}

// WithPrerouteLock binds a deterministic first-hop decision to the turn.
func WithPrerouteLock(ctx context.Context, d Domain) context.Context {
	if d == "" {
		return ctx
	}
	return context.WithValue(ctx, prerouteKey{}, &PrerouteLockState{domain: d})
}

// turnNotes carries the server-injected per-turn system notes (user
// preferences, order context) that the ENTRY receives inside its message
// history. Domain children see NO parent history (0046 D5 fact), so the
// split topology would otherwise answer preference-shaped questions
// WITHOUT the preference plane — the AI-AGENT-SPLIT-01B gate rounds
// caught exactly this degradation (pref run-median ON 2 < OFF 3). The
// handler re-injects them into child instructions per run.
type turnNotesKey struct{}

func WithTurnNotes(ctx context.Context, notes []string) context.Context {
	if len(notes) == 0 {
		return ctx
	}
	return context.WithValue(ctx, turnNotesKey{}, notes)
}

func turnNotesFrom(ctx context.Context) []string {
	n, _ := ctx.Value(turnNotesKey{}).([]string)
	return n
}

func prerouteFrom(ctx context.Context) *PrerouteLockState {
	st, _ := ctx.Value(prerouteKey{}).(*PrerouteLockState)
	return st
}

// allows decides a domain-tool execution under the lock: locked-domain and
// post-cap runs pass; the first cap violations are refused (cb observes).
func (st *PrerouteLockState) allows(d Domain, observed func()) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.unlocked || st.domain == d {
		return true
	}
	st.refusals++
	if st.refusals > prerouteBypassCap {
		st.unlocked = true // this call AND subsequent ones run the 0046 path
		return true
	}
	if observed != nil {
		observed()
	}
	return false
}

// Locked / Unlocked expose lock state to the services-side wiring.
func (st *PrerouteLockState) Locked() (Domain, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.domain, !st.unlocked && st.domain != ""
}

// prerouteHandler rewrites per-RUN instructions from the turn lock:
// entry gets the "pre-decided domain" hint; the locked child gets the
// narrow protocol. Carrier = ChatModelAgentMiddleware.BeforeAgent, which
// fires per agent run and may modify runCtx.Instruction (eino v0.9.24
// chatmodel.go:815-825 source-verified; construction-time channels CANNOT
// carry per-turn values — PRE-REVIEW MJ-2 finding).
type prerouteHandler struct {
	*adk.TypedBaseChatModelAgentMiddleware[*schema.Message]
	domain Domain // "" = entry
}

func (h *prerouteHandler) BeforeAgent(ctx context.Context, runCtx *adk.ChatModelAgentContext) (context.Context, *adk.ChatModelAgentContext, error) {
	// One rewrite point (G3): lock semantics first, then the child-side
	// turn-notes re-injection, regardless of lock state.
	st := prerouteFrom(ctx)
	if st != nil {
		if locked, active := st.Locked(); active {
			if h.domain == DomainEntry {
				runCtx.Instruction += "\n\n本轮预路由已定域: " + string(locked) + "（直接调用该域工具，不要改选其他域，不要复述本段协议文字）"
			} else if h.domain == locked {
				runCtx.Instruction = strings.Replace(runCtx.Instruction, domainInstructionSuffix, domainInstructionSuffixNarrow, 1)
			}
		}
	}
	if h.domain != "" && h.domain != DomainEntry {
		if notes := turnNotesFrom(ctx); len(notes) > 0 {
			runCtx.Instruction += "\n\n服务端提供的本轮上下文（用户偏好/订单语境，仅作排序与措辞参考，不改变域边界与授权）：\n" + strings.Join(notes, "\n")
		}
	}
	return ctx, runCtx, nil
}

// DomainFromAgentName maps framework event agent names onto the closed enum;
// unknown names attribute to entry (fail-safe, never invented domains).
func DomainFromAgentName(name string) Domain {
	switch Domain(name) {
	case DomainProduct, DomainOrder, DomainMarketing, DomainOps:
		return Domain(name)
	default:
		return DomainEntry
	}
}

// AgentBounds are the plan-pinned execution bounds (data-model §1 single
// source; runtime re-clamps defensively — changes go BACK TO PLAN).
type AgentBounds struct {
	MaxIterations  int
	EntryMaxIter   int // entry router iterations (SPEC-0046 MN-2; zero => plan default 12, ceiling 12)
	WallClock      time.Duration
	TotalWallClock time.Duration
	MisrouteMax    int
}

func (b AgentBounds) clamped() AgentBounds {
	if b.MaxIterations <= 0 || b.MaxIterations > 8 {
		b.MaxIterations = 8
	}
	if b.WallClock <= 0 || b.WallClock > 45*time.Second {
		b.WallClock = 45 * time.Second
	}
	if b.TotalWallClock <= 0 || b.TotalWallClock > 90*time.Second {
		b.TotalWallClock = 90 * time.Second
	}
	if b.MisrouteMax < 0 {
		b.MisrouteMax = 1
	}
	if b.EntryMaxIter <= 0 || b.EntryMaxIter > 12 {
		b.EntryMaxIter = 12
	}
	return b
}

// DomainSpec describes one domain sub-agent (tools are the SURFACE-filtered
// subset assembled by services; cross-surface combos are construction
// errors — data-model §1).
type DomainSpec struct {
	Domain      Domain
	Description string
	Instruction string
	Tools       []contract.Tool
	Fallback    Domain // "" = no reroute target
}

// SplitConfig is the neutral assembly surface (no Eino types escape).
type SplitConfig struct {
	Provider         contract.ProviderConfig
	EntryName        string
	EntryDescription string
	EntryInstruction string
	EntryTools       []contract.Tool
	Domains          []DomainSpec
	Guardrails       contract.GuardrailConfig
	Admin            bool
	Logger           *slog.Logger
	Bounds           AgentBounds

	// Test seams: nil falls back to the production constructors (single
	// assembly path unchanged; seams exist ONLY for deterministic in-process
	// models — same pattern precedent: maskFn).
	NewModel      func(contract.ProviderConfig) (model.ToolCallingChatModel, error)
	NewChildModel func(Domain) (model.ToolCallingChatModel, error)

	// HasDraft reports whether the current turn already produced a draft
	// action (S6 double-draft guard); OnMisroute observes reroute edges.
	// OnBypass (SPEC-0047) observes lock violations (rescued metric).
	HasDraft   func(context.Context) bool
	OnMisroute func(from, to Domain)
	OnBypass   func(locked, attempted Domain)
}

// contractEinoTool exposes an internal tool.BaseTool as a neutral
// contract.Tool so entry assembly keeps ONE tool vocabulary (toEinoTools
// passes it through unchanged).
type contractEinoTool struct {
	inner einotool.BaseTool
	name  string
}

func (t contractEinoTool) Name() string { return t.name }

func (t contractEinoTool) Spec(ctx context.Context) (contract.ToolSpec, error) {
	info, err := t.inner.Info(ctx)
	if err != nil {
		return contract.ToolSpec{}, err
	}
	spec := contract.ToolSpec{Name: info.Name, Description: info.Desc, Metadata: info.Extra}
	if info.ParamsOneOf != nil {
		js, err := info.ParamsOneOf.ToJSONSchema()
		if err == nil {
			if raw, e := json.Marshal(js); e == nil {
				spec.ParametersSchema = json.RawMessage(raw)
			}
		}
	}
	return spec, nil
}

func (t contractEinoTool) Invoke(ctx context.Context, argumentsJSON string) (contract.ToolResult, error) {
	iv, ok := t.inner.(einotool.InvokableTool)
	if !ok {
		return contract.ToolResult{ErrorClass: contract.ToolErrorInternal}, errors.New("tool is not invokable")
	}
	raw, err := iv.InvokableRun(ctx, argumentsJSON)
	if err != nil {
		class := contract.ToolErrorInternal
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			class = contract.ToolErrorTimeout
		case errors.Is(err, context.Canceled):
			class = contract.ToolErrorCanceled
		}
		return contract.ToolResult{ErrorClass: class}, err
	}
	return contract.ToolResult{Content: raw}, nil
}

func (t contractEinoTool) einoTool() einotool.BaseTool { return t.inner }

// boundedTool adds the plan-pinned bounds and the single-hop reroute
// (Q6: cap enforced by construction — fallback runs its INNER tool directly,
// so reroute chains can never exceed one hop even if tables misconfigure).
type boundedTool struct {
	onBypass   func(locked, attempted Domain)
	domain     Domain
	inner      einotool.InvokableTool
	bounds     AgentBounds
	fallback   *boundedTool
	hasDraft   func(context.Context) bool
	onMisroute func(from, to Domain)
}

func (b *boundedTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return b.inner.Info(ctx)
}

func (b *boundedTool) InvokableRun(ctx context.Context, args string, opts ...einotool.Option) (string, error) {
	// SPEC-0047 turn-lock arm (before any child execution): violations are
	// refused at tool level with a correction string (never an error
	// terminal, never executes the wrong domain); after prerouteBypassCap
	// refusals the lock releases fail-open to the 0046 path.
	if st := prerouteFrom(ctx); st != nil {
		if !st.allows(b.domain, func() {
			if b.onBypass != nil {
				b.onBypass(st.domain, b.domain)
			}
		}) {
			locked, _ := st.Locked()
			return fmt.Sprintf("路由已锁定 %s：越域调用被拒，请直接调用 %s 工具。", locked, locked), nil
		}
	}
	// Enforcement model: wall clock via CONTEXT PROPAGATION (framework
	// agent + provider clients are ctx-cooperative; a non-cooperative tool
	// would fall back to its own client timeout). If cancellation is ever
	// broken upstream, this is the single place to add a watchdog race.
	c, cancel := context.WithTimeout(ctx, b.bounds.WallClock)
	out, err := b.inner.InvokableRun(c, args, opts...)
	cancel()
	if err != nil {
		return containChildErr(b.domain, out, err)
	}
	if b.fallback == nil || b.bounds.MisrouteMax == 0 {
		return out, nil
	}
	if !strings.Contains(out, NO_MATCH_HINT) {
		return out, nil
	}
	if b.hasDraft != nil && b.hasDraft(ctx) {
		// S6: draft already emitted this turn -> NO reroute (double-draft guard)
		return out, nil
	}
	if b.onMisroute != nil {
		b.onMisroute(b.domain, b.fallback.domain)
	}
	c2, cancel2 := context.WithTimeout(ctx, b.fallback.bounds.WallClock)
	defer cancel2()
	// single hop: call the fallback's INNER directly (skips its reroute
	// arm); MN-R1: the fallback arm obeys the SAME containment contract.
	fout, ferr := b.fallback.inner.InvokableRun(c2, args, opts...)
	return containChildErr(b.fallback.domain, fout, ferr)
}

// containChildErr implements the Q6 contract for BOTH child arms (MN-R1):
// turn-level context.Canceled is rethrown (a cancellation is not a domain
// fact; the existing ctx.Err() mapping ends the stream), while wall-clock
// (DeadlineExceeded) and business failures stay TOOL-LEVEL with fixed
// wording so the entry can still finish. Provider detail is never forwarded
// into the model prompt (server-side err log line = 5b follow-up).
func containChildErr(domain Domain, out string, err error) (string, error) {
	if err == nil {
		return out, nil
	}
	if errors.Is(err, context.Canceled) {
		return "", err
	}
	return fmt.Sprintf("domain %s unavailable", domain), nil
}

// totalDeadlineAgent enforces the entry-side total wall clock per run
// (bounds.TotalWallClock; inner streams keep working — the deadline arrives
// as a context error surfaced per the existing error mapping).
type totalDeadlineAgent struct {
	inner contract.Agent
	d     time.Duration
}

func (a *totalDeadlineAgent) Stream(ctx context.Context, history []*contract.Message) (contract.MessageStream, error) {
	c, cancel := context.WithTimeout(ctx, a.d)
	st, err := a.inner.Stream(c, history)
	if err != nil {
		cancel()
		return nil, err
	}
	return &clockBoundStream{inner: st, cancel: cancel}, nil
}

type clockBoundStream struct {
	inner  contract.MessageStream
	cancel context.CancelFunc
}

func (s *clockBoundStream) Recv() (*contract.Message, error) {
	m, err := s.inner.Recv()
	if err != nil {
		// io.EOF and any terminal error both release the deadline ctx;
		// Close stays the contract-level backstop (MN-7a).
		s.cancel()
	}
	return m, err
}
func (s *clockBoundStream) Close() error {
	s.cancel()
	return s.inner.Close()
}

// NewSplitAgent assembles entry + domain tools through the SINGLE agent
// construction point (buildChatModelAgent): guardrail chains mount per
// agent exactly once, entry and children alike (FR-001 sentinel anchor).
func NewSplitAgent(ctx context.Context, cfg SplitConfig) (contract.Agent, error) {
	if len(cfg.Domains) == 0 {
		return nil, errors.New("split config without domains")
	}
	bounds := cfg.Bounds.clamped()
	log := cfg.Logger
	if log == nil {
		log = discardLoggerDefault()
	}
	seen := map[Domain]bool{}
	built := map[Domain]*boundedTool{}
	for _, spec := range cfg.Domains {
		if spec.Domain == "" || seen[spec.Domain] {
			return nil, fmt.Errorf("invalid or duplicate domain %q", spec.Domain)
		}
		if spec.Fallback != "" && spec.Fallback == spec.Domain {
			return nil, fmt.Errorf("domain %q self-fallback", spec.Domain)
		}
		seen[spec.Domain] = true
		var cm model.ToolCallingChatModel
		var err error
		if cfg.NewChildModel != nil {
			cm, err = cfg.NewChildModel(spec.Domain)
		} else {
			cm, err = newChatModel(ctx, cfg.Provider)
		}
		if err != nil {
			return nil, err
		}
		child, err := buildChatModelAgent(ctx, AgentConfig{
			Name:          string(spec.Domain),
			Description:   spec.Description,
			Instruction:   spec.Instruction + domainInstructionSuffix,
			MaxIterations: bounds.MaxIterations,
			Tools:         spec.Tools,
			Provider:      cfg.Provider,
			Admin:         cfg.Admin,
			Guardrails:    cfg.Guardrails,
			Logger:        log,
		}, cm, &prerouteHandler{domain: spec.Domain})
		if err != nil {
			return nil, err
		}
		at := adk.NewAgentTool(ctx, child)
		iv, ok := at.(einotool.InvokableTool)
		if !ok {
			return nil, fmt.Errorf("agent tool for %q is not invokable", spec.Domain)
		}
		built[spec.Domain] = &boundedTool{onBypass: cfg.OnBypass, domain: spec.Domain, inner: iv, bounds: bounds,
			hasDraft: cfg.HasDraft, onMisroute: cfg.OnMisroute}
	}
	for _, spec := range cfg.Domains {
		if spec.Fallback == "" {
			continue
		}
		fb, ok := built[spec.Fallback]
		if !ok {
			return nil, fmt.Errorf("domain %q fallback %q not built", spec.Domain, spec.Fallback)
		}
		built[spec.Domain].fallback = fb
	}
	tools := append([]contract.Tool(nil), cfg.EntryTools...)
	for _, spec := range cfg.Domains {
		tools = append(tools, contractEinoTool{inner: built[spec.Domain], name: string(spec.Domain)})
	}
	var em model.ToolCallingChatModel
	var err error
	if cfg.NewModel != nil {
		em, err = cfg.NewModel(cfg.Provider)
	} else {
		em, err = newChatModel(ctx, cfg.Provider)
	}
	if err != nil {
		return nil, err
	}
	entryName := cfg.EntryName
	if entryName == "" {
		entryName = "mall-assistant"
	}
	entry, err := buildChatModelAgent(ctx, AgentConfig{
		Name: entryName, Description: cfg.EntryDescription,
		Instruction: cfg.EntryInstruction, MaxIterations: bounds.EntryMaxIter,
		Tools: tools, Provider: cfg.Provider, Admin: cfg.Admin,
		Guardrails: cfg.Guardrails, Logger: log, Split: true,
	}, em, &prerouteHandler{domain: DomainEntry})
	if err != nil {
		return nil, err
	}
	return &totalDeadlineAgent{inner: newADKStreamRunner(entry), d: bounds.TotalWallClock}, nil
}

func discardLoggerDefault() *slog.Logger {
	return slog.New(slog.NewTextHandler(discardWriter{}, nil))
}

type discardWriter struct{}

func (discardWriter) Write(p []byte) (int, error) { return len(p), nil }
