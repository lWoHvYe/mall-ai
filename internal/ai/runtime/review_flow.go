package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"

	"github.com/lWoHvYe/mall-ai/internal/ai/runtime/contract"
	"github.com/lWoHvYe/mall-ai/internal/platform/metrics"
)

// review_flow.go — SPEC-0045 R1/R2: the model-driven HITL review run.
// Independent of any chat turn (R1=B): built through the SINGLE agent-assembly
// point (buildChatModelAgent, guardrail chain included), producing its
// interrupt via request_admin_review and persisting the full agent state
// through the neutral CheckpointStore with a hard size cap (fail-closed).
// Resume drives the replay to a terminal state and DISCARDS all output —
// suppression is structural (no sink exists on this surface) and asserted by
// tests (FR-005).

const (
	// ReviewCheckpointMaxBytes is the plan-pinned checkpoint cap (SPEC-0045
	// plan D-5; value changes MUST go back to plan, never implementation).
	ReviewCheckpointMaxBytes = 65536
	// ReviewMaxIterationsCap / ReviewWallClockMax are the plan-pinned review
	// bounds (Performance Goals; 改值回 plan).
	ReviewMaxIterationsCap = 8
	ReviewWallClockMax     = 60 * time.Second
)

// ErrOversizeCheckpoint fail-closes Start/Resume on cap violation (V5).
var ErrOversizeCheckpoint = errors.New("hitl checkpoint exceeds size cap")

// Product semantics (SPEC-0045 R1, real-stack correction): entering Start IS
// the human-review request — the model's discretion is over the REASON and
// any read-tool investigation, never over WHETHER to suspend. A run that
// finishes without suspending stays fail-closed (US1#2) as defense-in-depth.
const reviewInstruction = "你是活动草案审核助手。对给定草案做政策审核，" +
	"随后必须调用 request_admin_review 工具挂起本审核（这是本运行的唯一终局动作）。" +
	"理由码从 policy/pricing/identity/other 中选择最主要的一项。" +
	"可以先调用只读工具核对数据；不要输出批准或拒绝结论，不要执行任何其他操作。"

type ReviewConfig struct {
	Provider      contract.ProviderConfig
	Tools         []contract.Tool // admin allowlist tools (services-provided)
	Guardrails    contract.GuardrailConfig
	Admin         bool
	Logger        *slog.Logger
	MaxIterations int
	TimeoutSec    int
	Store         contract.CheckpointStore
	Instruction   string
}

type ReviewFlow struct {
	cfg ReviewConfig
	log *slog.Logger
}

func NewReviewFlow(cfg ReviewConfig) (*ReviewFlow, error) {
	if cfg.Store == nil {
		return nil, errors.New("review flow requires a checkpoint store")
	}
	if cfg.MaxIterations <= 0 || cfg.MaxIterations > ReviewMaxIterationsCap {
		cfg.MaxIterations = ReviewMaxIterationsCap
	}
	if cfg.TimeoutSec <= 0 || cfg.TimeoutSec > int(ReviewWallClockMax/time.Second) {
		cfg.TimeoutSec = int(ReviewWallClockMax / time.Second)
	}
	if cfg.Instruction == "" {
		cfg.Instruction = reviewInstruction
	}
	if !containsTool(cfg.Tools, ReviewToolName) {
		rt, err := NewReviewInterruptTool()
		if err != nil {
			return nil, err
		}
		cfg.Tools = append(cfg.Tools, rt)
	}
	log := cfg.Logger
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &ReviewFlow{cfg: cfg, log: log}, nil
}

// containsTool checks for the review tool. Callers must treat cfg.Tools as
// OWNERSHIP-TRANSFERRED: NewReviewFlow appends, so shared slices need a copy
// at the call site (services buildReviewFlow passes a fresh slice per call).
func containsTool(tools []contract.Tool, name string) bool {
	for _, t := range tools {
		if t != nil && t.Name() == name {
			return true
		}
	}
	return false
}

// cappedStore enforces the checkpoint size cap on BOTH directions: Set
// rejects oversized writes (Start side), Get rejects oversized reads before
// the framework decodes them (Resume side, data-model §2 volume gate).
// The oversize flag is written/read from the run-driving goroutine only;
// iterator channel handoff provides the happens-before edge (CODE-REVIEW
// MN-9 note: do not touch this from another goroutine without adding a mutex).
type cappedStore struct {
	inner    contract.CheckpointStore
	oversize bool
}

func (c *cappedStore) Get(ctx context.Context, id string) ([]byte, bool, error) {
	data, ok, err := c.inner.Get(ctx, id)
	if err == nil && ok && len(data) > ReviewCheckpointMaxBytes {
		c.oversize = true
		return nil, false, ErrOversizeCheckpoint
	}
	return data, ok, err
}

func (c *cappedStore) Set(ctx context.Context, id string, data []byte) error {
	if len(data) > ReviewCheckpointMaxBytes {
		c.oversize = true
		return ErrOversizeCheckpoint
	}
	return c.inner.Set(ctx, id, data)
}

func (f *ReviewFlow) agent(ctx context.Context) (*adk.ChatModelAgent, error) {
	cm, err := newChatModel(ctx, f.cfg.Provider)
	if err != nil {
		return nil, err
	}
	// Guardrails ON: the review run ALWAYS mounts the chain (harness opt-out
	// is not a production shape; sentinel FR-008 covers the assembly claim).
	return buildChatModelAgent(ctx, AgentConfig{
		Name: "campaign-draft-review", Description: "admin draft review run",
		Instruction: f.cfg.Instruction, MaxIterations: f.cfg.MaxIterations,
		Tools: f.cfg.Tools, Provider: f.cfg.Provider, Admin: true,
		Guardrails: f.cfg.Guardrails, Logger: f.log,
	}, cm)
}

// Start runs the review over the draft until the model suspends via
// request_admin_review. Returns the reason code on interrupt; ErrNoInterrupt
// fail-closes a run that finished without suspending (US1#2); oversize store
// writes fail closed (V5).
func (f *ReviewFlow) Start(ctx context.Context, checkpointID string, b contract.ReviewBinding, draft string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(f.cfg.TimeoutSec)*time.Second)
	defer cancel()
	b.CheckpointID = checkpointID
	ctx = contract.WithReviewBinding(ctx, b)
	agent, err := f.agent(ctx)
	if err != nil {
		f.outcome("fault")
		return "", err
	}
	framed, _ := frameUntrusted(ctx, f.log, "review_draft", draft)
	userMsg := "请审核以下活动草案数据并按判断调用 request_admin_review：\n\n" + framed
	store := &cappedStore{inner: f.cfg.Store}
	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: agent, CheckPointStore: &reviewCheckpointStore{store: store}})
	iter := runner.Run(ctx, []adk.Message{schema.UserMessage(userMsg)}, adk.WithCheckPointID(checkpointID))
	reason, interrupted := "", false
	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event.Err != nil {
			f.outcome("fault")
			if store.oversize {
				return "", fmt.Errorf("%w: %v", ErrOversizeCheckpoint, event.Err)
			}
			return "", event.Err
		}
		if event.Action != nil && event.Action.Interrupted != nil {
			interrupted = true
			reason = interruptReason(event.Action.Interrupted)
			break
		}
	}
	if !interrupted {
		f.outcome("completed_without_interrupt")
		return "", ErrNoInterrupt
	}
	if store.oversize { // late flag race (Set rejected but run kept going)
		f.outcome("fault")
		return "", ErrOversizeCheckpoint
	}
	f.outcome("interrupted")
	metrics.HitlInterruptEvents.Inc()
	return reason, nil
}

func interruptReason(info *adk.InterruptInfo) string {
	// Data is the primitive JSON string emitted by the review tool (see
	// review_tool.go gob-encoding note).
	if info == nil {
		return "other"
	}
	// The tool-level Info lives in the root-cause InterruptCtx (framework
	// fact, internal/core/interrupt.go InterruptCtx.Info); Data is checked
	// first for direct-interrupt producers.
	for _, cand := range []any{info.Data, interruptCtxInfo(info)} {
		s, ok := cand.(string)
		if !ok {
			continue
		}
		var m map[string]string
		if err := json.Unmarshal([]byte(s), &m); err == nil {
			if r := m["reason_code"]; r != "" {
				return r
			}
		}
	}
	return "other"
}

func interruptCtxInfo(info *adk.InterruptInfo) any {
	for _, c := range info.InterruptContexts {
		if c == nil {
			continue
		}
		if c.IsRootCause && c.Info != nil {
			return c.Info
		}
	}
	for _, c := range info.InterruptContexts {
		if c != nil && c.Info != nil {
			return c.Info
		}
	}
	return nil
}

// Resume replays the checkpoint to a terminal state, discarding every output
// frame (R2 suppression is structural: events are never forwarded anywhere).
func (f *ReviewFlow) Resume(ctx context.Context, checkpointID string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(f.cfg.TimeoutSec)*time.Second)
	defer cancel()
	agent, err := f.agent(ctx)
	if err != nil {
		f.outcome("resume_fault")
		return err
	}
	store := &cappedStore{inner: f.cfg.Store}
	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: agent, CheckPointStore: &reviewCheckpointStore{store: store}})
	iter, err := runner.Resume(ctx, checkpointID)
	if err != nil {
		f.outcome("resume_fault")
		if store.oversize {
			return ErrOversizeCheckpoint
		}
		return err
	}
	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event.Err != nil {
			f.outcome("resume_fault")
			if store.oversize {
				return ErrOversizeCheckpoint
			}
			return event.Err
		}
		if event.Action != nil && event.Action.Interrupted != nil {
			// A resumed run suspending AGAIN is a protocol fault for HITL
			// (a confirm must terminate; R3 refuses refusal-refeed).
			f.outcome("resume_fault")
			return errors.New("resumed review run re-interrupted (protocol fault)")
		}
		// outputs intentionally DISCARDED (suppression, FR-005)
	}
	f.outcome("resumed")
	return nil
}

func (f *ReviewFlow) outcome(kind string) {
	metrics.HitlReviewRuns.WithLabelValues(kind).Inc()
}
