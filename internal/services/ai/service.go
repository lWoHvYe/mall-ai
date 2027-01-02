package ai

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	aiv1 "github.com/lWoHvYe/mall-ai/contracts/ai/api/gen/mall/ai/v1"
	"github.com/lWoHvYe/mall-ai/internal/platform/id"
	"github.com/lWoHvYe/mall-ai/internal/platform/metrics"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime"
	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	maxMessageRunes = 2000
	streamTimeout   = 120 * time.Second
	// promptVersion changes whenever systemPrompt or adminSystemPrompt changes.
	promptVersion = "2026-11-20"
)

// Config holds the assistant knobs that are not model-provider specific.
type Config struct {
	Enabled    bool
	Timeout    time.Duration
	RateLimit  int
	RateWindow time.Duration
	Provider   string
	Model      string

	DailyTokenBudget       int64
	GlobalDailyTokenBudget int64
	PricePromptPer1K       int64
	PriceCompletionPer1K   int64
	CircuitFailures        int
	CircuitCooldown        time.Duration

	// RuntimeNS scopes the v2 session namespace (SPEC-0043 D3; empty = "d").
	RuntimeNS string
	// GuardrailsEnabled mounts the SPEC-0044 handler chain in runtime.
	GuardrailsEnabled bool
	// AgentSplit (SPEC-0046): entry dispatch over domain sub-agents.
	// Default false = pre-split topology (rollback surface, US5#2).
	AgentSplit bool
	// Preroute wires the SPEC-0047 deterministic first-hop layer when
	// AgentSplit is on (default via cmd: enabled unless AIPrerouteOff).
	Preroute    bool
	AgentBounds runtime.AgentBounds
}

// Service streams assistant turns. It never touches business state directly:
// the agent can only call the read-only tools it was built with.
type Service struct {
	aiv1.UnimplementedAIServiceServer

	cfg        Config
	agent      agentRunner
	adminAgent agentRunner
	// SPEC-0045 review-run assembly (production path): the full provider
	// config + admin allowlist tools + guardrail settings are retained so
	// StartCampaignDraft builds its ReviewFlow through the SAME wiring
	// NewService uses (assembly-sentinel anchor, §10.27 rule).
	provider      ProviderConfig
	reviewTools   []contract.Tool
	guardrailsCfg contract.GuardrailConfig
	// checkpointOverride is a TEST-ONLY seam (store fault injection,
	// SPEC-0045 T015/T016); production wiring never sets it.
	checkpointOverride contract.CheckpointStore
	sessions           sessionStore
	limiter            limiter
	usage              usageStore
	cache              redis.UniversalClient
	breaker            *circuitBreaker
	rag                RAGSearcher
	drafts             CartDraftWriter
	turns              turnStore
	actions            turnActionStore
	orders             orderClient
	afterSales         afterSalesClient
	inventory          inventoryClient
	// budgets/prices are copied out of cfg for cheap per-request access.
	dailyBudget      int64
	globalBudget     int64
	pricePromptPer1K int64
	priceCompletion  int64
	log              *slog.Logger
}

// NewService wires the agent, Redis session store and per-user limiter. The
// agent is only built when the feature is enabled, so a disabled assistant does
// not dial the model or the catalog.
func NewService(ctx context.Context, cfg Config, provider ProviderConfig, d deps, cache redis.UniversalClient, logger *slog.Logger) (*Service, error) {
	cfg.Provider = provider.Provider
	cfg.Model = provider.Model
	metrics.AIInfo.WithLabelValues(provider.Provider, provider.Model, promptVersion).Set(1)
	// SPEC-0044 BL-01 closure: settings flow THROUGH Deps into every agent
	// this service builds (customer + admin surfaces share the switch).
	d.Guardrails = contract.GuardrailConfig{Enabled: cfg.GuardrailsEnabled, AuditSampleRate: 64}
	d.Logger = logger
	d.AgentSplit = cfg.AgentSplit
	d.Preroute = cfg.Preroute
	d.AgentBounds = cfg.AgentBounds
	var runner, adminRunner agentRunner
	if cfg.Enabled {
		built, err := buildADKAgent(ctx, provider, d, false)
		if err != nil {
			return nil, err
		}
		runner = built
		adminBuilt, err := buildADKAgent(ctx, provider, d, true)
		if err != nil {
			return nil, err
		}
		adminRunner = adminBuilt
	}
	svc := New(cfg, runner, newSessionStore(cache), newLimiter(cache, cfg.RateLimit, cfg.RateWindow), logger)
	svc.provider = provider
	svc.guardrailsCfg = contract.GuardrailConfig{Enabled: cfg.GuardrailsEnabled, AuditSampleRate: 64}
	adminTools, aerr := newAdminTools(d)
	if aerr != nil {
		return nil, aerr // CODE-REVIEW MN-6: no silent degraded review assembly
	}
	svc.reviewTools = adminTools
	svc.cache = cache
	svc.rag = d.RAG
	svc.drafts = d.Drafts
	svc.turns = newRedisTurnStore(cache)
	svc.actions = newRedisTurnActionStore(cache)
	svc.orders = d.Orders
	svc.afterSales = d.AfterSales
	svc.inventory = d.Inventory
	svc.adminAgent = adminRunner
	svc.dailyBudget = cfg.DailyTokenBudget
	svc.globalBudget = cfg.GlobalDailyTokenBudget
	svc.pricePromptPer1K = cfg.PricePromptPer1K
	svc.priceCompletion = cfg.PriceCompletionPer1K
	svc.breaker = newCircuitBreaker(cfg.CircuitFailures, cfg.CircuitCooldown)
	if svc.dailyBudget > 0 || svc.globalBudget > 0 {
		svc.usage = newUsageStore(cache)
	}
	return svc, nil
}

func New(cfg Config, agent agentRunner, sessions sessionStore, limit limiter, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = streamTimeout
	}
	return &Service{cfg: cfg, agent: agent, sessions: sessions, limiter: limit,
		breaker: newCircuitBreaker(5, time.Minute), log: logger,
		pricePromptPer1K: cfg.PricePromptPer1K, priceCompletion: cfg.PriceCompletionPer1K,
		dailyBudget: cfg.DailyTokenBudget, globalBudget: cfg.GlobalDailyTokenBudget}
}

func (s *Service) Chat(req *aiv1.AIChatRequest, stream aiv1.AIService_ChatServer) error {
	start := time.Now()
	result := "ok"
	defer func() {
		metrics.AIRequests.WithLabelValues(result).Inc()
		metrics.AIDuration.WithLabelValues(result).Observe(time.Since(start).Seconds())
	}()

	if !s.cfg.Enabled {
		result = "disabled"
		return status.Error(codes.Unavailable, "ai assistant is disabled")
	}
	if req == nil || req.GetUserId() <= 0 {
		result = "invalid"
		return status.Error(codes.InvalidArgument, "user id is required")
	}
	message := strings.TrimSpace(req.GetMessage())
	if message == "" {
		result = "invalid"
		return status.Error(codes.InvalidArgument, "message is empty")
	}
	if utf8.RuneCountInString(message) > maxMessageRunes {
		result = "invalid"
		return status.Error(codes.InvalidArgument, "message is too long")
	}
	sessionID := strings.TrimSpace(req.GetSessionId())
	if sessionID == "" {
		sessionID = "default"
	}
	// CODE-REVIEW MN-2: ONE sid normalization for BOTH key domains (turn
	// lease and scope; rune-based ≤64 per data-model §1 — replaces the v1
	// byte-truncation twin that could diverge on multibyte ids; declared
	// semantic, goes to Release known limitations).
	sessionID = normalizeClientSessionID(sessionID)

	// SPEC-0043: conversation history keys on the SERVER-DERIVED scope.
	// Derived before any state write (fail-closed: invalid scope inputs
	// produce InvalidArgument with 0 side effects); the turn domain below
	// intentionally keeps the coarser (user, client session) lease (D3).
	scope, err := deriveSessionScope(req.GetUserId(), req.GetAdmin(), req.GetContext(), s.cfg.RuntimeNS, sessionID)
	if err != nil {
		result = "invalid"
		return err
	}

	ctx, cancel := context.WithTimeout(stream.Context(), s.cfg.Timeout)
	defer cancel()

	turnID := id.Event()
	if s.turns == nil {
		result = "error"
		return status.Error(codes.Unavailable, "assistant is temporarily unavailable")
	}
	acquired, err := s.turns.Acquire(ctx, req.GetUserId(), sessionID, turnID, s.cfg.Timeout+5*time.Second)
	if err != nil {
		result = "error"
		s.log.Warn("ai turn acquire failed", "user_id", req.GetUserId(), "error", err)
		return status.Error(codes.Unavailable, "assistant is temporarily unavailable")
	}
	if !acquired {
		result = "conflict"
		return status.Error(codes.Aborted, "a chat turn is already in progress for this session")
	}
	cleanupBase := context.WithoutCancel(stream.Context())
	defer func() {
		releaseCtx, releaseCancel := context.WithTimeout(cleanupBase, time.Second)
		defer releaseCancel()
		if err := s.turns.Release(releaseCtx, req.GetUserId(), sessionID, turnID); err != nil {
			s.log.Warn("ai turn release failed", "user_id", req.GetUserId(), "error", err)
		}
	}()
	sendEvent := func(ev *aiv1.AIChatEvent) error {
		ev.TurnId = turnID
		return stream.Send(ev)
	}

	if s.breaker != nil && !s.breaker.Allow() {
		result = "circuit_open"
		return status.Error(codes.Unavailable, "assistant is temporarily unavailable")
	}
	if s.usage != nil {
		used, err := s.usage.Load(ctx, req.GetUserId())
		if err != nil {
			result = "error"
			s.log.Warn("ai usage load failed", "user_id", req.GetUserId(), "error", err)
			return status.Error(codes.Unavailable, "assistant is temporarily unavailable")
		}
		if s.dailyBudget > 0 && used >= s.dailyBudget {
			result = "budget"
			metrics.AIBudgetExceeded.WithLabelValues("user").Inc()
			return status.Error(codes.ResourceExhausted, "daily token budget exceeded")
		}
		if s.globalBudget > 0 {
			global, err := s.usage.LoadGlobal(ctx)
			if err != nil {
				result = "error"
				s.log.Warn("ai global usage load failed", "error", err)
				return status.Error(codes.Unavailable, "assistant is temporarily unavailable")
			}
			if global >= s.globalBudget {
				result = "budget"
				metrics.AIBudgetExceeded.WithLabelValues("global").Inc()
				return status.Error(codes.ResourceExhausted, "global token budget exceeded")
			}
		}
	}

	allowed, err := s.limiter.Allow(ctx, req.GetUserId())
	if err != nil {
		result = "error"
		s.log.Warn("ai rate limiter failed", "user_id", req.GetUserId(), "error", err)
		return status.Error(codes.Unavailable, "assistant is temporarily unavailable")
	}
	if !allowed {
		result = "rate_limited"
		metrics.AIRateLimited.Inc()
		return status.Error(codes.ResourceExhausted, "assistant rate limit exceeded")
	}

	// Tools read the user id from this context; model arguments can never
	// select another user's data.
	ctx = withUserID(ctx, req.GetUserId())
	ctx, draftSink := withDraftSink(ctx)
	ctx = withTurnID(ctx, turnID)
	ctx = contract.WithAuditID(ctx, turnID)
	ctx = contract.WithSubject(ctx, req.GetUserId())
	ctx = withTurnActionStore(ctx, s.actions)

	var contextPrompt string
	if !req.GetAdmin() {
		// SPEC-0043 R-2: context resolution consumes the normalized scope
		// inputs (single source; control-char refs normalize instead of
		// erroring, business-record validation unchanged). A request without
		// context stays nil here (no-context semantics preserved).
		var normalizedCtx *aiv1.AIChatContext
		if req.GetContext() != nil {
			normalizedCtx = &aiv1.AIChatContext{Kind: scope.ContextKind, Ref: scope.ContextRef}
		}
		contextPrompt, err = s.resolveChatContext(ctx, req.GetUserId(), normalizedCtx)
		if err != nil {
			result = "error"
			if status.Code(err) == codes.InvalidArgument {
				result = "invalid"
			}
			s.log.Warn("ai chat context failed", "user_id", req.GetUserId(), "error", err)
			return err
		}
	}

	history, loadErr := s.sessions.Load(ctx, scope)
	err = loadErr
	if err != nil {
		result = "error"
		s.log.Warn("ai session load failed", "user_id", req.GetUserId(), "error", err)
		return status.Error(codes.Unavailable, "assistant is temporarily unavailable")
	}
	turns := append(history, &contract.Message{Role: contract.RoleUser, Content: message})
	var attribution []byte
	if !req.GetAdmin() {
		prefs, prefsErr := s.loadPreferences(ctx, req.GetUserId())
		if prefsErr != nil {
			// Q3=a fail-open contract: an unavailable preference store must not
			// break the assistant turn (AI-1). We continue WITHOUT
			// preferences and make the event observable (warn + metric).
			s.log.Warn("ai preference load failed; continuing without preferences", "user_id", req.GetUserId(), "error", prefsErr)
			metrics.AIPreferenceLoadFailures.Inc()
		} else {
			if prompt := preferencePrompt(prefs); prompt != "" {
				turns = append([]*contract.Message{{Role: contract.RoleSystem, Content: prompt}}, turns...)
				if applied, ok := preferenceAttributionOf(prefs); ok {
					attribution = applied.JSON()
				}
				s.recordPreferenceUse(ctx, scope, prefs)
			}
		}
	}
	if contextPrompt != "" {
		turns = append([]*contract.Message{{Role: contract.RoleSystem, Content: contextPrompt}}, turns...)
	}

	runner := s.agent
	if req.GetAdmin() {
		runner = s.adminAgent
	}
	if runner == nil {
		result = "disabled"
		return status.Error(codes.Unavailable, "assistant is not available")
	}
	var promptTokens, completionTokens int64
	// Q4=a: attribution day is snapshotted when the turn starts (budget check
	// reads the same day); the deferred accounting books THERE even if the
	// clock crosses UTC midnight before done.
	usageDay := ""
	if s.usage != nil {
		usageDay = s.usage.CurrentDay()
	}
	defer func() {
		s.recordUsage(ctx, usageDay, req.GetUserId(), promptTokens, completionTokens)
	}()
	// SPEC-0047: split children see no parent history (0046 D5); pass the
	// server-side per-turn system notes through the ctx channel so the
	// runtime handler re-injects them into child instructions (pref/order
	// context parity between flat and split topologies).
	if sysNotes := systemNotesOf(turns); len(sysNotes) > 0 {
		ctx = runtime.WithTurnNotes(ctx, sysNotes)
	}
	out, err := runner.Stream(ctx, turns)
	if err != nil {
		result = "error"
		s.breaker.Failure()
		s.log.Warn("ai stream failed", "user_id", req.GetUserId(), "error", err)
		if actionSinkError(ctx) != nil {
			return status.Error(codes.Unavailable, "assistant action state is temporarily unavailable")
		}
		_ = sendEvent(&aiv1.AIChatEvent{Type: "error", Error: "assistant is temporarily unavailable"})
		return nil
	}
	defer out.Close()

	var answer strings.Builder
	// v2 fail-closed terminal for FR-012 violations (parallel interleave of
	// action-bearing tools): no further draft events, error is terminal.
	failMultiAction := func() error {
		result = "error"
		s.breaker.Failure()
		_ = sendEvent(&aiv1.AIChatEvent{Type: "error", Error: "assistant produced more than one action; no action is available"})
		return nil
	}
	for {
		chunk, recvErr := out.Recv()
		if errors.Is(recvErr, io.EOF) {
			break
		}
		if recvErr != nil {
			result = "error"
			s.breaker.Failure()
			s.log.Warn("ai stream recv failed", "user_id", req.GetUserId(), "error", recvErr)
			if actionSinkError(ctx) != nil {
				return status.Error(codes.Unavailable, "assistant action state is temporarily unavailable")
			}
			_ = sendEvent(&aiv1.AIChatEvent{Type: "error", Error: "assistant stream interrupted"})
			return nil
		}
		if chunk == nil {
			continue
		}
		if chunk.Agent != "" && strings.Contains(chunk.Content, runtime.NO_MATCH_HINT) {
			// MJ-4: NO_MATCH_HINT is an internal routing protocol token; it
			// must not reach user deltas, tool_result payloads, or session
			// history. Suppression is exact-substring on attributed (child)
			// frames before any role dispatch. Two documented residuals
			// (round-2 MN-d1): a model that SPLITS the token across deltas,
			// and an UNATTRIBUTED (entry) frame that ECHOES the token —
			// neither is stripped. Pinned as whole-token/attributed-only in
			// TestSplitHintSuppression; entry echo is mitigated by the
			// routing instruction forbidding protocol recitation.
			chunk.Content = strings.ReplaceAll(chunk.Content, runtime.NO_MATCH_HINT, "")
		}
		if chunk.Role == contract.RoleTool {
			name := chunk.ToolName
			if name == "" {
				continue
			}
			// Drafts published by this tool round replace the raw
			// tool_result event (wire-mapping: draft carries identity, the
			// raw payload never does). A second action poisons the turn:
			// suppress everything and end terminal.
			pending := draftSink.drainAll()
			if draftSink.actionCount() > 1 {
				return failMultiAction()
			}
			replaced := false
			for _, p := range pending {
				if p.toolName == "" || p.toolName == name {
					replaced = true
				}
				_ = sendEvent(&aiv1.AIChatEvent{Type: "draft", DraftJson: string(p.data), ActionId: p.actionID, ActionType: p.actionType})
			}
			if !replaced {
				_ = sendEvent(&aiv1.AIChatEvent{Type: "tool_result", PayloadJson: withAgent(toolResultPayload(name, true, chunk.Content), chunk.Agent)})
			}
			continue
		}
		if chunk.Role == contract.RoleAssistant && len(chunk.ToolCalls) > 0 {
			for _, call := range chunk.ToolCalls {
				_ = sendEvent(&aiv1.AIChatEvent{Type: "tool_call", PayloadJson: withAgent(toolCallPayload(call.Function.Name, call.Function.Arguments), chunk.Agent)})
			}
		}
		if chunk.ResponseMeta != nil && chunk.ResponseMeta.Usage != nil {
			promptTokens += int64(chunk.ResponseMeta.Usage.PromptTokens)
			completionTokens += int64(chunk.ResponseMeta.Usage.CompletionTokens)
		}
		if chunk.Content == "" {
			continue
		}
		answer.WriteString(chunk.Content)
		if err := sendEvent(&aiv1.AIChatEvent{Type: "delta", Delta: chunk.Content, PayloadJson: attributionPayload(chunk.Agent)}); err != nil {
			result = "canceled"
			return err
		}
	}

	if answer.Len() == 0 {
		result = "error"
		s.breaker.Failure()
		_ = sendEvent(&aiv1.AIChatEvent{Type: "error", Error: "empty assistant response"})
		return nil
	}
	if draftSink.actionCount() > 1 {
		return failMultiAction()
	}
	// Drafts published without a following tool chunk (defensive; normal
	// rounds drain above) are emitted inline before usage/done.
	for _, p := range draftSink.drainAll() {
		_ = sendEvent(&aiv1.AIChatEvent{Type: "draft", DraftJson: string(p.data), ActionId: p.actionID, ActionType: p.actionType})
	}
	if ctx.Err() != nil {
		result = "canceled"
		return ctx.Err()
	}
	commitCtx, commitCancel := context.WithTimeout(cleanupBase, 2*time.Second)
	committed, commitErr := s.turns.Commit(commitCtx, req.GetUserId(), sessionID, req.GetAdmin(), turnID, 30*time.Minute)
	commitCancel()
	if commitErr != nil {
		result = "error"
		s.log.Warn("ai turn commit failed", "user_id", req.GetUserId(), "error", commitErr)
		_ = sendEvent(&aiv1.AIChatEvent{Type: "error", Error: "assistant is temporarily unavailable"})
		return status.Error(codes.Unavailable, "assistant is temporarily unavailable")
	}
	if !committed {
		result = "canceled"
		_ = sendEvent(&aiv1.AIChatEvent{Type: "error", Error: "chat turn is no longer active"})
		return nil
	}
	s.breaker.Success()
	appendCtx, appendCancel := context.WithTimeout(cleanupBase, 3*time.Second)
	appendErr := s.sessions.Append(appendCtx, scope,
		&contract.Message{Role: contract.RoleUser, Content: message},
		&contract.Message{Role: contract.RoleAssistant, Content: answer.String()})
	appendCancel()
	if appendErr != nil {
		// A failed history write must not fail a delivered answer.
		s.log.Warn("ai session append failed", "user_id", req.GetUserId(), "error", appendErr)
	}
	s.log.Info("ai chat", "user_id", req.GetUserId(), "session_id", sessionID, "admin", req.GetAdmin(),
		"provider", s.cfg.Provider, "model", s.cfg.Model, "prompt_version", promptVersion,
		"latency_ms", time.Since(start).Milliseconds(), "chars", answer.Len())
	if len(attribution) > 0 {
		// Attribution is sent with the completed answer so the storefront can
		// show which explicit preferences were applied; it is omitted when the
		// profile is empty or the user is an admin.
		_ = sendEvent(&aiv1.AIChatEvent{Type: "attribution", AttributionJson: string(attribution)})
	}
	// Usage event precedes done (cb invariant usage-before-done). The same
	// counters feed recordUsage/metrics (deferred): one source, no drift.
	if promptTokens > 0 || completionTokens > 0 {
		_ = sendEvent(&aiv1.AIChatEvent{Type: "usage", PayloadJson: usagePayload(promptTokens, completionTokens, s.pricePromptPer1K, s.priceCompletion)})
	}
	return sendEvent(&aiv1.AIChatEvent{Type: "done"})
}

// recordUsage persists the token counters and exposes metrics. It runs after a
// provider stream, whether the answer completed or failed mid-stream.
func (s *Service) recordUsage(ctx context.Context, day string, userID int64, prompt, completion int64) {
	if prompt <= 0 && completion <= 0 {
		return
	}
	metrics.AITokens.WithLabelValues("prompt").Add(float64(prompt))
	metrics.AITokens.WithLabelValues("completion").Add(float64(completion))
	costCents := (prompt*s.pricePromptPer1K + completion*s.priceCompletion) / 1000
	if costCents > 0 {
		metrics.AICostCents.WithLabelValues("prompt").Add(float64(prompt * s.pricePromptPer1K / 1000))
		metrics.AICostCents.WithLabelValues("completion").Add(float64(completion * s.priceCompletion / 1000))
	}
	if s.usage == nil {
		return
	}
	if err := s.usage.Add(ctx, day, userID, prompt, completion, costCents); err != nil {
		s.log.Warn("ai usage add failed", "user_id", userID, "error", err)
	}
	if s.globalBudget > 0 {
		if err := s.usage.AddGlobal(ctx, day, prompt, completion, costCents); err != nil {
			s.log.Warn("ai global usage add failed", "error", err)
		}
	}
}
