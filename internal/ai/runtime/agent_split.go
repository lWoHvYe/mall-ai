package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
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
	HasDraft   func(context.Context) bool
	OnMisroute func(from, to Domain)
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
		}, cm)
		if err != nil {
			return nil, err
		}
		at := adk.NewAgentTool(ctx, child)
		iv, ok := at.(einotool.InvokableTool)
		if !ok {
			return nil, fmt.Errorf("agent tool for %q is not invokable", spec.Domain)
		}
		built[spec.Domain] = &boundedTool{domain: spec.Domain, inner: iv, bounds: bounds,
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
	}, em)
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
