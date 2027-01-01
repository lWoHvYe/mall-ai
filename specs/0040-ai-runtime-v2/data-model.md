# Data Model: AI Runtime v2 阶段 1 中性契约词汇表 v0

> Internal neutral vocabulary (not an external C-A/C-B schema change in stage 1). It is consumed by `internal/services/ai`, runtime adapters, tests and eval harnesses. Eino/ADK types are adapter-private.

## 1. Message / history entry

| Field | Type | Rules |
|---|---|---|
| `Role` | enum/string (`system`, `user`, `assistant`, `tool`) | Mirrors existing roles; no new externally visible role in stage 1 |
| `Content` | string | Text content; existing PII/prompt/session rules unchanged |
| `ToolCalls` | list of `ToolCall` | Ordered as emitted; `Index` preserves provider index when present |
| `ToolName` | string | Set for tool-result messages; existing tool names unchanged |
| `ResponseMeta` | optional metadata | Carries provider response metadata used for usage/token accounting; semantics preserved |

`ToolCall`: `ID`, `Type`, `Function.Name`, `Function.Arguments`, optional `Index`; merge/normalize behavior is runtime-internal and must preserve existing stream results.

## 2. Runtime event

| Field | Type | Rules |
|---|---|---|
| `Type` | string | Stage 1 keeps existing external event vocabulary/fields (`delta/tool/done/error/attribution/draft` at SSE); internal vocabulary may include additional neutral event types only where already produced |
| `Delta` | string | Delta content; stage 1 cumulative/delta normalization preserves existing output |
| `Tool` | string | Tool name for existing tool event |
| `Error` | string | Existing safe error message semantics |
| `DraftJSON` | string | Unchanged; `action_id/action_type` existing semantics |
| `AttributionJSON` | string | Unchanged owner-scoped attribution semantics |
| `TurnID` | string | Unchanged turn identity; same value on all events of a turn |
| `ActionID` / `ActionType` | string | Existing turn-scoped action fields on draft events; unchanged semantics |

Stage 1 is not the SSE protocol v2 change; wire serialization and external event behavior must remain identical.

## 3. Tool descriptor / result

| Entity | Fields | Rules |
|---|---|---|
| `ToolSpec` | `Name`, `Description`, `ParametersSchema` (neutral JSON schema representation), handler/interface | Service tools declare neutral specs; runtime adapts to Eino tool types. Existing tool names/schemas/effects unchanged (read-only tools + draft actions) |
| `ToolResult` | content/structured result, error classification, optional metadata | Preserve tool error mapping/timeout/fail-closed semantics; no write path introduced |
| `ToolCall` | see Message above | Runtime adapter ensures v0.9 tool execution matches existing behavior (including golden-turn fix) |

## 4. Checkpoint handle

| Field | Type | Rules |
|---|---|---|
| `Handle/ID` | string | Existing Redis checkpoint ID format unchanged |
| `OwnerID` | int64 | Must match user/admin; tamper/mismatch fail-closed |
| `State` | opaque runtime-internal state | ADK checkpoint state authority; not exposed as business contract to service layer |
| `BusinessBinding` | meta record (draft_hash, turn_id, action_id, owner, state, TTL) | Business binding authority; cross-checked on Check/Resume; stage 4 D4-4 dual-authority decision recorded |
| `TTL` | duration | 30m existing; unchanged in stage 1 |

ADK checkpoint serialization is adapter-private. Stage 1: if incompatible across upgrade, NEW format/pod must fail-closed and require regeneration + disclosure; no mixed-version read assumption.

## 5. Scope / state keys

- `ScopeKey` / `StateKey` are neutral typed keys for runtime state; stage 1 keeps existing Redis key strings/TTLs (no key rename, no scope-model change — that is stage 3).
- Existing key namespaces remain authoritative per `docs/configuration.md` (session/history, turn/action, draft_cart, HITL, preferences, feedback, ops, RAG, rate limit, usage).
- Runtime adapters may construct keys internally but external observable behavior/key layout is regression-tested.

## 6. Model policy / provider-neutral request

| Entity | Fields | Rules |
|---|---|---|
| `ModelPolicy` | provider, timeout, max tokens, streaming flag, retry/circuit config, pricing/usage hooks | Same values/defaults as current configuration; no new provider in stage 1 |
| `ModelRequest` / `ModelStream` | neutral messages/tool list/options; stream of neutral chunks/errors | Runtime adapter converts to/from Eino `model.ToolCallingChatModel` and `schema.StreamReader`; existing 30s model timeout/120s stream limits preserved |

`SearchKnowledge` and other runtime-facing function signatures become neutral (`contract.SearchKnowledge`-style) as required by proposal D1; external gRPC contract stays C-A `contracts/ai v1.0.0` unchanged.

## 7. Scenario mock (harness-only)

| Field | Type | Rules |
|---|---|---|
| `Scenario` | YAML document | Injected only by tests/eval harness; production `AI_PROVIDER=mock` unaffected |
| `Chunks` / `StreamError` | ordered scripted model chunks and optional terminal stream error | Supports multi/parallel tool calls, out-of-order/skipped Index, cumulative/delta/truncated JSON args, and stream break; unknown tool/MaxIterations/interrupt are Go-constructed tests over the ADK wiring |
| `Expect.Messages` / `Expect.ErrorContains` | expected normalized messages and/or error substring | YAML conformance asserts normalized `schema.Message` output at the model-adapter layer; no external network |

## 8. Capability matrix v0 (evidence, not canonical)

| Field | Rules |
|---|---|
| `Capability` × `MessagePath` | Rows split `schema.Message` vs `AgenticMessage` |
| `Conclusion` | 已验证 / 支持未用 / 不支持需自研 |
| `LastLiveVerificationDate` | Required field; empty/never with reason when not run (live is known limitation A) |
| `Owner` / `TriggerCadence` | lead / stage-exit + quarterly (per approved proposal); stale cells downgrade to “支持未验证” |
| `BreakingSurfaceList` | v0.8 callback→Middleware/AgentMiddleware deprecation; v0.9 WrapModel/checkpoint tool-list; AgenticMessage coexistence; etc. |

## 9. State/lifecycle constraints (stage 1)

- Direct switch + whole-version rollback; no dual-write/dual-read compatibility layer.
- Drain-then-atomic deployment for AI service.
- In-flight dispositions per clarify A (spec FR-007): disclosed active-turn interruptions; preserved unclaimed actions/drafts/usage/preferences/feedback; fail-closed HITL checkpoint if incompatible; session history compatible or one-time invalidation; RAG alias/pointer unchanged; rollback disclosures.
