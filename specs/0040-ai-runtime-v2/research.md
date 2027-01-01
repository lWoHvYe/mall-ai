# Research: SPEC-0040 / AI-RUNTIME-V2-01

**Date**: 2027-01-01
**Inputs**: approved proposal rev 0.5, mall-governance pilot §10.12, SPEC-0040 clarify sessions (2027-01-01).

## 1. Eino target version and compile compatibility

- **Decision**: Target `github.com/cloudwego/eino v0.9.24` (latest stable v0.9.x available on goproxy.cn at 2027-01-01; v0.10.0 is alpha-only and not selected).
- **Evidence**: `go list -m -versions github.com/cloudwego/eino` lists v0.9.0…v0.9.24 plus v0.10.0-alpha.*; `go mod download github.com/cloudwego/eino@v0.9.24` succeeded.
- **Scratch probe**: copied `internal/`, `cmd/`, `go.mod`, `go.sum` to `/tmp/mall-ai-eino-spike`; changed only root eino requirement to v0.9.24; `go mod tidy` OK; `go build ./...` passed with **no source changes** in the probe. This does **not** mean behavior is unchanged (see next finding).
- **Rationale**: Upgrade in stage 1 keeps upgrade/refactor separate from behavior changes (stage 2+) and provides the v0.9 baseline for runtime boundary refactoring.

## 2. Observed breakage under v0.9.24

- **Finding**: With only the Eino bump, `go test ./internal/services/ai` fails:
  - `TestGoldenAssistantTurns` subtests `knowledge`, `orders`, `policy`, `after-sales`, `admin-sales`, `admin-stock`, `admin-refunds`, `admin-campaign`
  - Error: `[NodeRunError] failed to stream tool call mock-call-1: unknown tool` (ToolNode path).
- **Root cause found (2027-01-01)**: Eino v0.9 ChatModelAgent passes the tool list as a call-time `model.WithTools(...)` option; the old `mockModel` only read tools set by its `WithTools` method, so its tool list was empty under v0.9. ADK's `ToolsNode` then rejected the fallback tool name (customer requests behaved as `search_products`; admin requests failed as unknown tool).
- **Fix applied**: `internal/services/ai/provider.go` `mockModel.Generate` now reads `model.GetCommonOptions(&model.Options{}, opts...).Tools` when present, falling back to the old `WithTools` field for compatibility with both old/new call paths. No external behavior change; internal tool routing restored.
- **Verification after fix**: `TestGoldenAssistantTurns` all 9 subtests PASS under eino v0.9.24; `make verify` OK; real Redis Stack (`TEST_REDIS_ADDR=127.0.0.1:16379`) tests for `./internal/services/ai` and `./internal/platform/...` pass (exit 0). This supports strategy A; eino-ext v0.1.13 remains via MVS (real-provider live evidence not available; known limitation A).
- **Other packages**: platform tests passed (config, consumer, grpcx, id, metrics, mq, redis, runtime, tracing).
- **Risk**: remaining v0.9 behavior surfaces (v0.8 callbacks/Middleware, AgenticMessage, eino-ext tool/stream path under v0.9) still require targeted conformance/tests during T013/T018-T020; if external behavior would change, stop and return to human per FR-001.

## 3. eino-ext/openai compatibility and capability surface

- **What we use**: only `github.com/cloudwego/eino-ext/components/model/openai` directly; `internal/services/ai/provider.go` calls `openai.NewChatModel(ctx, &openai.ChatModelConfig{APIKey, BaseURL, Model, MaxTokens, Temperature, Timeout})` for `AI_PROVIDER=deepseek`. The returned `model.ToolCallingChatModel` provides OpenAI-compatible chat completion, streaming, tool/function-call conversion (`WithTools` → tools), message conversion, token usage metadata and error propagation. `libs/acl/openai` is a transitive dependency, not directly imported. We do not use Azure/ByAzure, ReasoningEffort, multimodal/image, custom response parser, Responses API, or other eino-ext components. `AI_PROVIDER=mock` does not use eino-ext at all.
- **Upstream fact (2027-01-01)**: latest `components/model/openai` tag is v0.1.13; `libs/acl/openai` latest tag is v0.1.17; upstream `main` `components/model/openai/go.mod` still requires `github.com/cloudwego/eino v0.7.13`. eino-ext imports `cloudwego/eino/callbacks` (v0.7.x API; v0.8 changed callback→Middleware). Thus there is **no official eino-ext release/version set supporting eino v0.9**, and no other used eino-ext component to upgrade together.
- **Scratch evidence**: root eino bump to v0.9.24 + eino-ext v0.1.13 via Go MVS compiles; 8 golden assistant-turn tests fail `unknown tool` under v0.9.24 (our mock/ADK/tool path; eino-ext network path is not exercised by those tests). Real-provider eino-ext behavior under v0.9 is unproven; live evidence remains known limitation (§12-4 A).
- **Human strategy decision (2027-01-01): A (chosen)** — eino v0.9.24 + latest eino-ext v0.1.13 via Go MVS, bounded inside runtime with targeted construction/stream/tool/regression tests; stop and return to human if behavior mismatch. No code-level compatibility layer. B (in-repo adapter) remains the fallback if A fails; C (wait upstream) not chosen. Details of alternatives preserved below:
  - **A (chosen)**: eino v0.9.24 + latest eino-ext v0.1.13 via MVS, bounded inside runtime with targeted construction/stream/tool/regression tests; stop and return to human if behavior mismatch.
  - **B**: remove eino-ext/openai dependency, implement an in-repo OpenAI-compatible adapter directly against eino v0.9 `model.ToolCallingChatModel`; eliminates mixed dependency state but expands implementation/validation scope.
  - **C**: defer stage-1 Eino upgrade until upstream eino-ext publishes v0.9 compatibility (no release timeline; blocks stage 1).
- **Compatibility layer**: no code-level old/new Eino API shim is planned (violates direct-switch/no-compat decision); runtime boundary is an architectural adapter, not a version compatibility layer. Go MVS version skew is the material risk to decide on.
- **No speculative upgrade**: do not bump other eino-ext modules/components (only the used module and its transitive libs exist; latest tags still pin v0.7.13).

## 4. Known v0.8/v0.9 breaking surfaces from proposal (must be represented in matrix/tests)

- v0.8: callback → Middleware; `AgentMiddleware` deprecated.
- v0.9: `WrapModel` tool-list modification not inherited by checkpoint/resume (hits current `toolAwareModel.WithTools`).
- v0.9: `AgenticMessage` path coexists with `*schema.Message`; matrix must split both message paths.
- Current Eino API usage found in `internal/services/ai`: adk (Runner/NewChatModelAgent/Interrupt/ResumeInfo/AgentEvent/MessageVariant/AsyncIterator), schema (Message/ToolCall/StreamReader/Pipe/ToolInfo/ToolMessage etc.), components/model (`ToolCallingChatModel`/Option), components/tool + utils (`InferTool`), compose (`ToolsNodeConfig`). All of these imports are targets for confinement under `internal/ai/runtime`.

## 5. Runtime boundary / neutral vocabulary

- **Decision**: Create `internal/ai/runtime/contract` for Eino-free neutral vocabulary v0 and `internal/ai/runtime` adapters as the only place importing Eino/ADK. Service code (`internal/services/ai`) consumes runtime/contract interfaces; no Eino type in non-runtime package APIs.
- **Rationale**: Proposal D1; allows conformance tests/eval harnesses to use neutral types; bounds upgrade blast radius; enables architecture guard.
- **Alternative rejected**: keeping Eino types in service package or a thin facade exposing Eino types (would not satisfy single boundary/tests; rework risk).

## 6. Verification infrastructure decisions

- **Scenario mock engine**: YAML-driven, harness-injected only; production default `AI_PROVIDER=mock` behavior unchanged. It must support the output-shape matrix required by proposal §5-1 (multi/parallel tool_calls, out-of-order/skipped Index, cumulative/incremental/truncated args JSON, unknown tool, MaxIterations escape, interrupt, stream break).
- **Conformance**: no-network CI tests asserting neutral runtime output events; package-level tests under runtime with fixtures under test data.
- **Capability matrix v0**: evidence artifact referenced by SPEC-0040; rows = capability × message path (`schema.Message` / `AgenticMessage`); columns = conclusion + last live verification date + owner + trigger cadence; includes v0.8/v0.9 breaking surface list. It is not the canonical behavior spec.
- **Fixture waiver**: human clarify chose C — no pre-upgrade fixture recording/replay; no fixture sanitization/collection in this stage; tests use YAML scenario mock + existing Release AC regression. Matrix/Release record must not claim fixture/live verification; live stays known limitation (§12-4 A).
- **Testing commands**: existing `make verify`; `TEST_REDIS_ADDR=... make verify`/targeted AI tests for Redis seams; race; architecture guard; targeted gRPC seam tests.

## 7. Governance/cross-repo decisions

- **Canonical**: establish `ai-runtime` canonical v0 = SPEC-0040 after human Spec approval; register in mall-ai `specs/README.md`; existing SPEC-0006/0007/0009 behavior AC remain current until later stages do partial supersession; mapping documented in `contracts/runtime-vocabulary-v0.md`/plan.
- **ADRs**: mall-ai new ADR register starts at 0001: 0001 redo authorization, 0002 SPEC-0039/ADR-0056 supersede (§7a full package), 0003 Phase 10 evidence gate rewrite. Historical ADRs remain in gin (`docs/adr/gin/` pointers in mall-ai).
- **§7a cross-repo**: stage 1 includes both repos' changes, each independently branched/reviewed/approved/merged; mall-ai updates SPEC-0007 §4.1/§9, specs README; gin updates SPEC-0039 frontmatter/ADR-0056 status/ADR index/roadmap-status/open-work; no large joint merge.
- **Known gaps**: human clarify A — stage 1 inherits validation-related gaps (SPEC-0009 #1/#2/#3, SPEC-0007 #4, SPEC-0006 #1/#3); others deferred to owning stages (0006 #2→stage 4; #4/#5→later BFF/permission change; 0007 #1-3→stage 2/3; 0008 #1-4→stage 6; 0010 #1-6→stage 5/separate OpsBrief; 0011→stage 2/5). owner=lead; expiry=corresponding stage Release; snapshot in `docs/open-work.md`.
- **RAG**: human §12-5 chose DO; scheduled as stage 6 `AI-RAG-PIPELINE-01`; stage 1 makes no retrieval/RAG behavior change. Reconfirmed by clarify.
- **Live evidence**: §12-4 A (known limitation, non-blocking).

## 8. Switching / rollback decisions

- **Decision**: clarify A — drain AI pods and atomic whole-version switch; AI is optional so short unavailability is acceptable; no mixed-version reads.
- Active turn/lease: in-flight requests interrupted (disclosed); lease keys unchanged.
- Unclaimed `ai:action` and `draft_cart`: key/format preserved (not Eino-state-dependent in stage 1; regression to prove).
- HITL checkpoint: if new format is unreadable by new version or old version cannot read new format, fail-closed and re-generate draft; disclose; no silent partial read.
- Session history: cross-cut only if format compatible under upgraded Eino; otherwise one-time invalidation + disclosure.
- usage/budget/feedback/preferences: keys/formats preserved.
- RAG alias/pointer: unchanged in stage 1.
- Rollback: whole-version rollback; disclose that v2-written state may be unreadable; no compatibility layer/flag; rollback drill evidence or explicit N/A limitation in record.

## 9. Open technical risks (tracked for tasks/review, not unresolved clarify)

1. Fix `TestGoldenAssistantTurns` under v0.9.24 without external behavior change.
2. Refactor size: 9 production files + tests use Eino APIs; introduce neutral vocabulary without changing wire output/event fields.
3. ADK checkpoint serialization compatibility across versions; test fail-closed path and document.
4. eino-ext/openai behavior under v0.9 MVS; conformance/regression coverage needed.
5. No fixture/live evidence by decision (C/A): matrix/Release must state actual evidence level; follow-up possible.
6. Cross-repo §7a/ADR changes require separate human approvals; no unilateral merge.
