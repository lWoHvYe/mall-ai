---
description: "Task list for SPEC-0040 / AI-RUNTIME-V2-01 implementation"
---

# Tasks: AI Runtime v2 阶段 1：Eino 运行时升级与运行时契约基线

**Input**: Design documents from `/specs/0040-ai-runtime-v2/`

**Prerequisites**: spec.md (required), plan.md (required), research.md, data-model.md, contracts/runtime-vocabulary-v0.md, quickstart.md

**Tests**: Included because SPEC-0040 FR-011 requires behavior tests/real seams and this change is a migration/upgrade. Fixture recording/replay is explicitly waived (clarify C); do not add fixture tasks or claim fixture/live verification.

**Organization**: Tasks are grouped by user story (US1–US4) and priority order.

**Format**: `- [ ] T### [P?] [US#] description with exact file paths`

## Path Conventions

- Mall-ai Go module root: `/Users/lWoHvYe/IdeaProjects/ai-2a/mall-ai` (`internal/`, `cmd/`, `docs/`, `specs/`).
- Cross-repo governance edits in `/Users/lWoHvYe/IdeaProjects/ai-2a/gin-kratos-gorm` are separate branches/commits/PRs; never bundle the two repos into one merge.
- Evidence/review outputs only under `.tmp/review/<change_id>/`; never commit evidence.

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Baseline, human gate, and scaffolding.

- [x] T001 Capture baseline on current `main`/feature base: run `source scripts/dev-env.sh && make verify`; record `go list -m github.com/cloudwego/eino github.com/cloudwego/eino-ext/components/model/openai` and current test/Redis results; confirm target `eino v0.9.24` (see `research.md` §1–§2). **Do not record fixture data** (clarify C).
- [x] T002 Human gate: obtain recorded approval of SPEC-0040 and required ADRs (via human Review/Owner per AGENTS) before starting T004+ implementation; record approval location/commits (no self-approval). Evidence level note: SPEC/ADR approval only; no code implementation yet.
- [x] T003 [P] Create `internal/ai/runtime/contract/` neutral vocabulary v0 types/interfaces per `specs/0040-ai-runtime-v2/contracts/runtime-vocabulary-v0.md` and `data-model.md` §1–§6: explicitly cover `Message.Role`, `Message.Content`, `Message.ToolCalls`, `Message.ToolName`, `Message.ResponseMeta`, `ToolCall.ID`, `ToolCall.Type`, `ToolCall.Function.Name`, `ToolCall.Function.Arguments`, `ToolCall.Index`; `Event.Type`, `Event.Delta`, `Event.Tool`, `Event.Error`, `Event.DraftJSON`, `Event.AttributionJSON`, `Event.TurnID`, `Event.ActionID`, `Event.ActionType`; `ToolSpec.Name`, `ToolSpec.Description`, `ToolSpec.ParametersSchema`, `ToolResult.content`, `ToolResult.error classification`, `ToolResult.metadata`; `CheckpointHandle.Handle/ID`, `CheckpointHandle.OwnerID`, `CheckpointHandle.State`, `CheckpointHandle.BusinessBinding`, `CheckpointHandle.TTL`; `ScopeKey`, `StateKey`; `ModelPolicy.provider`, `ModelPolicy.timeout`, `ModelPolicy.max tokens`, `ModelPolicy.streaming flag`, `ModelPolicy.retry/circuit config`, `ModelPolicy.pricing/usage hooks`, `ModelRequest`, `ModelStream`; plus SearchKnowledge-style neutral function signatures; package MUST NOT import Eino/ADK. Keep existing external wire serialization untouched.
- [x] T004 [P] Create `internal/ai/runtime/` package skeleton and injected interfaces for agent/model/tools/stream/checkpoint adapters; add `internal/ai/runtime/scenario/` directory for harness-only scenario mock (no production wiring yet). No behavior change.

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core boundary guarantees before behavior/regression stories can be closed.

- [x] T005 [P] Add architecture/import guard test `internal/ai/runtime/boundary_test.go` (or `internal/ai/runtime/boundary_import_test.go`) that scans all non-test and test Go files under `internal/` and `cmd/` and fails if `cloudwego/eino`/ADK imports exist outside `internal/ai/runtime/**`; allowlist only the runtime tree; make failure message list offending files.
- [x] T006 [P] Add neutral runtime adapter interfaces for tool execution (`data-model.md` §3 `ToolSpec.Name`, `ToolSpec.Description`, `ToolSpec.ParametersSchema`, `ToolResult.content`, `ToolResult.error classification`, `ToolResult.metadata`) and model streaming (`data-model.md` §6 `ModelPolicy.provider`, `ModelPolicy.timeout`, `ModelPolicy.max tokens`, `ModelPolicy.streaming flag`, `ModelPolicy.retry/circuit config`, `ModelPolicy.pricing/usage hooks`, `ModelRequest`, `ModelStream`); keep Eino types out of exported service-facing signatures.
- [x] T007 [P] Add neutral checkpoint handle/business-binding interface (`data-model.md` §4 `CheckpointHandle.Handle/ID`, `CheckpointHandle.OwnerID`, `CheckpointHandle.State`, `CheckpointHandle.BusinessBinding`, `CheckpointHandle.TTL`, and BusinessBinding `draft_hash`/`turn_id`/`action_id`/`owner`/`state`/`TTL`) preserving current Redis key/ID/TTL strings (`docs/configuration.md` §Redis keys); no key rename/scope change in stage 1.

**Checkpoint**: T003–T007 complete and boundary guard passes for new code; implementation tasks can proceed.

## Phase 3: User Story 1 - 现有 AI 能力在升级后行为不变 (Priority: P1) 🎯 MVP

**Goal**: Upgrade to Eino v0.9.24 while keeping all existing observable behavior and Release ACs unchanged.

**Independent Test**: Existing Release AC regression + `make verify` + real Redis seams pass; golden assistant turns no longer fail under v0.9.24; behavior/event fields/error mapping unchanged.

### Tests for US1

- [x] T008 [US1] Add/adjust regression tests covering the observed v0.9.24 failure: `internal/services/ai/eval_test.go` `TestGoldenAssistantTurns` (all 8 subtests) must pass with identical expected tool calls/content/events; add a focused regression test in `internal/ai/runtime/...` or `internal/services/ai/...` for the unknown-tool/tool-binding failure mode so the fix is not only global-test luck. Reference `research.md` §2.
- [x] T009 [US1] Add/retain real seam tests for existing behavior: `internal/services/ai/adk_hitl_redis_test.go`, `turn_action_integration_test.go`, `turn_integration_test.go`, `preferences_integration_test.go`, `rag_follower_test.go`, `rag_lease_test.go`, `usage_test.go`, and gRPC command/tests as relevant; ensure they run (not skip) with `TEST_REDIS_ADDR` and pass under v0.9.24. Record commands/results in `.tmp/review/AI-RUNTIME-V2-01/`.
- [x] T010 [US1] Add tests for `data-model.md` §9 state dispositions and §4/§5 bindings: `CheckpointHandle.BusinessBinding` (`draft_hash`, `turn_id`, `action_id`, `owner`, `state`), `CheckpointHandle.TTL`, `ScopeKey`/`StateKey` preservation, HITL checkpoint incompatible-format fail-closed handling, preserved action/draft/usage/preferences/feedback keys, and session history cross-cut/one-time-invalidation disclosure behavior; use existing Redis test harness (`TEST_REDIS_ADDR`) rather than new fake-only logic.

### Implementation for US1

- [x] T011 [US1] Upgrade `go.mod`/`go.sum` to `github.com/cloudwego/eino v0.9.24` per human strategy A: keep `eino-ext/components/model/openai v0.1.13` (latest; no v0.9 release exists) via Go MVS; no compatibility layer; run `go mod tidy` with repo-local cache; record dependency diff and the explicit upstream-version-skew risk/fallback in PR/evidence.
- [x] T012 [US1] Fix v0.9.24 behavior breakage in `internal/ai/runtime/` adapters and/or `internal/services/ai/` tool/model wiring (golden-turn `unknown tool` at ToolNode) without changing tool names/schemas/read-only/draft→confirm boundaries or external SSE/error semantics. If external behavior change would be required, STOP and return to human (FR-001).
- [x] T013 [US1] Adapt v0.8/v0.9 deprecated/changed APIs found by build/tests (callbacks→middleware, WrapModel tool-list/checkpoint behavior, AgenticMessage coexistence) inside runtime adapters; add targeted tests for the eino-ext/openai path under runtime using a local fake OpenAI-compatible HTTP server (construction, chat completion/streaming, tool_calls/WithTools, message/usage conversion, error propagation) without real provider credentials; if behavior mismatch under v0.9.24, STOP and return to human (consider strategy B/C); document each breaking surface addressed in `specs/0040-ai-runtime-v2/matrix.md` v0 breaking-surface section.
- [x] T014 [US1] Implement/handle state compatibility and switching/rollback per clarify A in service/runtime: HITL checkpoint incompatible format fail-closed with clear error/disclosure (`CheckpointHandle.State`/`CheckpointHandle.BusinessBinding`); session history compatibility handling; preserve `ScopeKey`/`StateKey` and `ai:action`/`draft_cart`/usage/preferences/feedback/RAG keys; no new compatibility layer; add rollback/drain runbook notes and verify tests per T010.
- [x] T015 [US1] Run full existing regression under v0.9.24: `source scripts/dev-env.sh && make verify`; `TEST_REDIS_ADDR=... go test ./internal/services/ai ./internal/platform/... -count=1`; `go test -race ./internal/services/ai ./internal/ai/runtime/...`; record actual outputs/limitations; no fixture/live claim.

**Checkpoint**: US1 passes independently: v0.9.24 compilation/behavior regression green, golden turns fixed, preserved external behavior.

## Phase 4: User Story 2 - 运行时边界与中性契约词汇成立 (Priority: P1)

**Goal**: Confine all Eino/ADK imports to `internal/ai/runtime/**`; service/eval use neutral vocabulary.

**Independent Test**: `go test ./internal/ai/runtime/... -run TestRuntimeBoundary` passes; `grep` shows zero Eino imports outside runtime; service signatures use neutral types.

### Tests for US2

- [x] T016 [US2] Add/expand neutral boundary tests in `internal/ai/runtime/boundary_test.go` and contract round-trip tests in `internal/ai/runtime/contract/*_test.go` covering `data-model.md` §1–§6 entities and ensuring no Eino types leak into non-runtime exported signatures.
- [x] T017 [US2] Add service-level compile/signature regression tests or update existing tests in `internal/services/ai/*_test.go` to use neutral `contract.*` types for agent/model/tool/checkpoint interfaces where they previously used `schema.*`/`adk.*`; keep behavior assertions equivalent.

### Implementation for US2

- [x] T018 [US2] Migrate `internal/services/ai/adk_agent.go`, `agent.go`, `adk_hitl.go`, `provider.go`, `tool_stream.go`, `session.go`, `service.go`, `tools.go`, `cart_draft_tool.go`, and their tests so Eino/ADK types are confined to `internal/ai/runtime/**`; preserve all existing public/external behavior and test oracles.
- [x] T019 [US2] Implement runtime adapters under `internal/ai/runtime/` (agent/ADK runner, model/openai wrapper + streaming, tools/InferTool + compose tools node, checkpoint adapter, `toolAwareModel` wrapper) with neutral interfaces from T003/T006/T007; remove Eino imports from `cmd/`/service.
- [x] T020 [US2] Update architecture guard/docs references so `make verify` (or dedicated test target) enforces the boundary; ensure `internal/ai/runtime/contract` remains Eino-free; record violations=0 evidence.

**Checkpoint**: US2 passes independently: runtime boundary enforced, neutral vocabulary used by service/test/eval surfaces, no behavior regression.

## Phase 5: User Story 3 - 验证基建：场景 mock、conformance 与矩阵 (Priority: P1)

**Goal**: Harness-only YAML scenario mock, no-network conformance, capability matrix v0; no fixture recording (clarify C).

**Independent Test**: `go test ./internal/ai/runtime/... -run TestConformance -count=1` passes without network; matrix has required fields and breaking-surface list; default production mock behavior unchanged.

### Tests for US3

- [x] T021 [US3] Implement YAML scenario parser/loader and harness injection in `internal/ai/runtime/scenario/` (test/eval-only; not wired into production `cmd/ai` or default `AI_PROVIDER=mock`); cover `Scenario`, `Scenario.Steps`, `Scenario.Events`, `Scenario.Expectations` per `data-model.md` §7; add test data under `internal/ai/runtime/scenario/testdata/`.
- [x] T022 [US3] Add no-network conformance tests in `internal/ai/runtime/` covering all required shapes: multi/parallel tool_calls, out-of-order/skipped Index, cumulative/delta/malformed truncated args JSON, unknown tool, MaxIterations escape, interrupt, stream break; assert per-event neutral runtime output (see `contracts/runtime-vocabulary-v0.md` §4 and `research.md` §6).
- [x] T023 [US3] Add/retain regression that production `AI_PROVIDER=mock` observable behavior is unchanged in stage 1 and scenario engine is only harness-injected; ensure `cmd/ai` does not select scenario mock by config; test in `internal/services/ai/*_test.go`/`cmd/ai` tests.
- [x] T024 [US3] Create `specs/0040-ai-runtime-v2/matrix.md` capability matrix v0 per `data-model.md` §8 fields `Capability`, `MessagePath` (`schema.Message`/`AgenticMessage`), `Conclusion` (已验证/支持未用/不支持需自研), `LastLiveVerificationDate` (mark not-run/known limitation A), `Owner`, `TriggerCadence`, `BreakingSurfaceList`; reference from spec/contracts. Do not treat as canonical spec.

### Implementation for US3

- [x] T025 [US3] Wire scenario mock only into test/eval harness (e.g., test helper/eval package), not production provider selection; document invocation in `specs/0040-ai-runtime-v2/quickstart.md` if commands change; ensure no fixture recording/replay task or claim is introduced.
- [x] T026 [US3] Integrate conformance and boundary checks into an executable target/CI-ready command in Makefile/tests (`make verify` or documented target) and record expected outputs in `quickstart.md`; no network required for conformance itself.

**Checkpoint**: US3 passes independently: conformance green offline, scenario mock harness-only, matrix v0 complete with honest live limitation.

## Phase 6: User Story 4 - 治理决定落地且可审计 (Priority: P2)

**Goal**: ADRs, §7a supersede package, known-gaps classification, canonical registration; two-repo independent approvals.

**Independent Test**: ADR/§7a/index/known-gap checks and human approval records exist; no unresolved pointers; existing AC behavior text preserved except approved §7a updates.

### Tests / Verification for US4

- [x] T027 [US4] Add/execute doc/guard checks for ADR links/status, `specs/README.md` canonical inventory (`ai-runtime` = SPEC-0040 v0), SPEC-0007 §4.1/§9 updates, gin SPEC-0039/ADR-0056/index/roadmap/open-work pointers; check no broken relative links and no second authority copies; record outputs in `.tmp/review/AI-RUNTIME-V2-01/`.

### Implementation for US4

- [x] T028 [US4] Finalize the ADR drafts already prepared at `docs/adr/0001-ai-runtime-v2-redo-authorization.md`, `docs/adr/0002-spec-0039-adr-0056-supersede.md`, `docs/adr/0003-phase10-evidence-gate.md` after human approval: set Status/approval metadata, ensure §7a/matrix/evaluation-gate references match final artifacts, and update `docs/adr/README.md`; do not self-approve (approvals are T002/human gates).
- [x] T029 [US4] Update mall-ai canonical `specs/0007-ai-chat/spec.md` §4.1/§9 per §7a (remove two pending supersession rows, restore AC-AIC-18/20 current; register session-reuse residual gap owner lead/expiry stage 3 Release), and add `ai-runtime` canonical v0 row to `specs/README.md` after human approval; keep existing AC behavior text intact.
- [x] T030 [US4] In gin-kratos-gorm (separate branch/commit/PR): update `specs/0039-ai-context-session-binding/` frontmatter/historical pointer per §7a, `docs/adr/README.md` ADR-0056 status/pointer, `specs/README.md` add SPEC-0039 historical row/pointer, and `docs/roadmap-status.md`/`docs/open-work.md` stop/supersession records; no behavior code changes in gin.
- [x] T031 [US4] Record existing known-gaps classification per clarify A in canonical §9 tables and create `docs/open-work.md` snapshot: stage-1 inherited SPEC-0009 #1/#2/#3, SPEC-0007 #4, SPEC-0006 #1/#3; deferred mappings (SPEC-0006 #2→stage4; #4/#5→later BFF/permission change; SPEC-0007 #1/#2/#3→stage2/3; SPEC-0008 #1–4→stage6; SPEC-0010 #1–6→stage5/separate OpsBrief; SPEC-0011→stage2/5), owner=lead, expiry=corresponding stage Release; no unresolved gap status.
- [x] T032 [US4] Update `specs/0040-ai-runtime-v2/contracts/runtime-vocabulary-v0.md` mapping table after implementation if final types/terms refine; ensure `specs/0040-ai-runtime-v2/spec.md` Change delta/status and `docs/adr` references remain consistent; record RAG §12-5 (do, stage 6 not stage 1) and §12-4 A known limitation in relevant docs.

**Checkpoint**: US4 passes: governance artifacts complete and approved; no behavior AC unapproved changes.

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Final integration, independent review, human gates, release/rollback and closeout.

- [x] T033 Run final full verification on implementation HEAD: `source scripts/dev-env.sh && make verify`; `TEST_REDIS_ADDR=... go test ./internal/services/ai ./internal/platform/... -count=1`; `go test -race ./internal/services/ai ./internal/ai/runtime/... -count=1`; boundary/import guard; conformance; record actual outputs/limits in `.tmp/review/AI-RUNTIME-V2-01/`. Explicitly audit the diff: (a) zero C-A/C-B/proto/OpenAPI/SSE/DB schema/behavior changes (FR-010); (b) RAG retrieval/ranking/alias/pointer behavior unchanged and no RAG pipeline migration (FR-009, §12-5 stage 6 only); (c) security/data boundary regression: server-side identity, read-only tools + draft→confirm, PII/context snapshot rules, no fixture recording and no secret committed (FR-012). Do not claim fixture/live evidence.
- [x] T034 Run rollback/drain validation per clarify A: document rollout sequence (drain → atomic switch) and whole-version rollback; test incompatible HITL checkpoint/session handling fail-closed; if cluster drill cannot be executed, record N/A + concrete reason and limitation in Release/Review (never fake).
- [x] T035 Conduct independent review (separate context; read-only; reviewer does not edit code/text): pre-implementation design review of SPEC/ADR/plan/tasks/analyze and post-implementation code/test review for migration scope; record verdict/evidence in `.tmp/review/AI-RUNTIME-V2-01/`; no self-review/self-approval. (Human may waive recorded gates only explicitly.) — post-implementation review and retrospective design review recorded; pre-implementation portion explicitly waived by human 2027-01-01 (see SPEC-0040 Release record / T040).
- [x] T036 Obtain human approvals/merge per repo: mall-ai SPEC/ADR/code merge and Release record; gin §7a docs change human approval/merge; update pilot plan/mall-governance record with actual evidence, limitations (fixture C, live A, RAG stage6) and remaining known gaps; stop as author handoff (no self-Release).
- [x] T037 Update `specs/0040-ai-runtime-v2/` spec-guides/quickstart/checklists final status and clean `.tmp/review/AI-RUNTIME-V2-01/` per AGENTS after merge/abandon; verify `git status` clean and no evidence committed.

## Dependencies & Story Completion Order

- **Human gate**: T002 approval MUST precede T003–T037 implementation tasks; T001 is read-only baseline only.
- Setup/human gate (T001–T002) → foundational (T003–T007) → US2 boundary/runtime extraction (T016–T020) and US1 upgrade/regression (T008–T015) share runtime files; sequence **T003–T007 → T011–T013 (upgrade/fix) → T018–T020 (boundary extraction) → T008–T010/T014–T015 (complete tests/regression)** to avoid merge churn; US1 must be green before US3 closeout.
- US3 verification infra (T021–T026) depends on runtime boundary/adapters (T003–T007, T018–T020) and Eino upgrade (T011–T013), but scenario mock/parser tests can start after T003–T007.
- US4 governance (T027–T032) has no code dependency but T028–T029 gin/mall-ai canonical updates require human Spec/ADR approvals; T002 gate precedes implementation code.
- Polish/review/release (T033–T037) after US1–US4 green.
- WIP=1: do not start stage 2 (`AI-STREAM-V2-01`) implementation before this stage converges.

## Parallel Execution Examples

- **Setup/Foundational**: T003, T004, T005, T006, T007 can be prepared in parallel on distinct new files, but T003 types are dependency for T006/T007.
- **US1**: T005/T008 test additions can be drafted while T011 dependency bump is prepared; T012/T013 adapters touch overlapping files → serialize.
- **US3**: T021 scenario parser and T024 matrix authoring can run in parallel after contract types settle; T022 conformance depends on T021 and runtime adapters.
- **US4**: T028 ADR drafting and T031 gap classification/snapshot can be parallel; T029/T030 touch different repos and require separate branches/approvals.
- **Tests**: T008/T009 real Redis tests need `TEST_REDIS_ADDR`; run after T011/T012 compile; T015/T033 run at final HEAD; T035 reviewer independent.

## Implementation Strategy

1. Human approval gate for SPEC-0040/ADRs first; then implement foundational runtime contract/skeleton.
2. Upgrade Eino to v0.9.24 and fix golden-turn breakage; keep all existing behavior/ACs green (MVP for US1).
3. Move Eino behind runtime boundary (US2), verify import guard and service signatures.
4. Add scenario mock/conformance/matrix (US3) and complete governance deliverables (US4).
5. Finish with full verification, rollback evidence, independent review, human merge/Release; record actual evidence level and limitations honestly (fixture C waived, live A known limitation, RAG stage 6).

## Phase 8: Convergence

> **Task-text note**: `(partial)`/`(missing)` and similar labels in convergence task text record the gap type at discovery time. A checked item means the gap was implemented and evidenced; any still-reserved vocabulary fields are documented in `contracts/runtime-vocabulary-v0.md`.

- [x] T038 [US2] Implement the neutral tool vocabulary required by FR-003/T003: `ToolSpec` (`Name`, `Description`, `ParametersSchema`, metadata), `ToolResult` (`Content`, error classification, metadata), expose the Eino-inferred schema through the runtime tool adapter, preserve `ToolCallID` in `contract.Message` and the Eino round-trip, and add contract/runtime tests (partial).
- [x] T039 [US2] Complete the remaining neutral vocabulary per FR-003/T003: `ModelPolicy` with streaming/pricing/usage fields, a `contract.SearchKnowledge` neutral function signature plus `KnowledgeSearcher`/result types and a service adapter that preserves `SearchKnowledge` behavior, with tests (partial).
- [x] T040 [US4] Resolve the high-risk pre-implementation review gate gap: obtain a recorded human waiver or commission an independent retrospective design review of SPEC/ADR/plan/tasks and record it explicitly as retrospective (never claim pre-implementation review); record the decision in `.tmp/review/AI-RUNTIME-V2-01/` and the human gate (partial). — human waived pre-implementation review and accepted retrospective review; recorded in SPEC-0040 Release record.

## Phase 9: Convergence

- [x] T041 [US1] Close the stage-1 inherited verification gaps with executable tests/evidence: Redis limiter window/limit/fail-closed direct test; real-Redis usage per-user+global test; service fault-injection tests for limiter/usage/session/model failures with no fake answer/session/action state and fail-closed semantics; direct read-tool timeout/limit/failure-isolation tests (customer + admin read tools + knowledge); evidence from existing direct Redis draft Get/Complete tests; run the gin BFF AI-unavailable test as cross-repo failure-isolation evidence; record commands/results in `.tmp/review/AI-RUNTIME-V2-01/` (missing).
- [x] T042 [US1] Add a real gRPC service-entry test per FR-011: start/register AIServiceServer on an in-process listener (bufconn), use the generated AIService client for Chat streaming and SearchKnowledge, and assert existing C-A behavior/error mapping; record result in evidence (missing).
- [x] T043 [US2] Correct task/evidence status and vocabulary claims: uncheck T035 (pre-implementation review not performed; tracked by T040), record T034 rollback-drill N/A + reason in runbook/review, add contract tests for Event/CheckpointHandle/BusinessBinding/ScopeKey/StateKey, document which neutral vocabulary fields are reserved vs consumed (Event/ModelPolicy/ModelRequest/CheckpointHandle etc.), and ensure T038/T039/T010/T016 claims match actual evidence (partial).
- [x] T044 [US3] Align verification docs with implementation: quickstart architecture command (`TestRuntimeBoundary`, no nonexistent `TestImports`), conformance command includes `TestScenarioMockHarnessOnly`; data-model scenario fields use actual `Chunks/StreamError/Expect`; matrix includes skipped-index and eino-ext stream/error tests; conformance docs accurately say YAML covers normalization scenarios and Go tests cover unknown-tool/MaxIterations/interrupt; correct stale evidence hash (low).
- [x] T045 [US4] Update gin ADR-0056 status text/context to reflect that SPEC-0039 stopped and was superseded by mall-ai ADR-0002, implementation/Release were never completed, and stage-1 review status is a pointer (low).
- [x] T046 [US4] At the human gate, obtain an explicit decision to close or re-defer/accept each stage-1 inherited known gap (SPEC-0006 #1/#3, SPEC-0007 #4, SPEC-0009 #1/#2/#3), then update canonical §9 and `docs/open-work.md` accordingly; do not silently drop gaps (missing). — human 2027-01-01 confirmed closure of all six; canonical §9/open-work updated.
