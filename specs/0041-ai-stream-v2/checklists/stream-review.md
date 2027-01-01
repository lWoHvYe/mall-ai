# Requirements Quality Checklist: AI Runtime v2 阶段 2（reviewer-owned）

**Purpose**: Reviewer/human requirements-quality gate for SPEC-0041 before implementation acceptance. `[x]` means the reviewer judged the criterion satisfied; it is NOT implementation/test completion proof. Do not mark from author claims.
**Created**: 2027-01-01
**Feature**: [spec.md](../spec.md), [plan.md](../plan.md), [tasks.md](../tasks.md), ADR-0004 draft
**Gate timing**: 本清单随 PRE-REVIEW 一并执行（阶段 2 高风险，实施前审查无豁免）。

## Scope & boundaries

- [x] Scope bounded to stage 2 (真流式 + C-B v2 + 并行解锁条件 + 默认 mock 场景化 + 消费/前端同步), excluding stage 3 scope keys, stage 4 interrupt 产生端, stage 5/6.
- [x] C-A / Redis 键 / 写边界 / RAG explicitly unchanged; any drift returns to human (FR-008). **Note**: text present (spec.md:34/99); BL-1 shows the C-A claim is not yet demonstrable for v2 payloads — resolving BL-1 without a human ruling would itself be drift.
- [x] Q1–Q6 rulings recorded verbatim with dates; no silent re-interpretation of recommendations vs adopted decisions.

## Contract & event vocabulary

- [x] C-B v2 schema is additive-only with a stated degradation policy; interrupt is vocabulary-now/emitter-later and cannot leak stage-4 behavior claims. (ADR-0004 §1–§3; one-off `tool` rename explicitly bounded as the sole breaking surface §2.)
- [x] contracts/ai versioning (v1.1.0 minor) and draft→binding→formal flow follow contract workflow §5; binding registry exists before any consumer implementation. (T010–T011; draft never enters main, T019/T025 pre-main guards.)
- [x] scenarios/CDC are the single source for provider+consumer assertions and trace to canonical AC IDs (spec-guide §6 / 契约边界). (T010 traceability requirement; T018/T025 bilateral; files land at T010, post-gate.)

## Behavior & measurement honesty

- [ ] TTFB/分位 numbers are frozen before this gate; measurement protocol (环境、数据源、分位) is reproducible; live numbers stay known-limitation (Q2/§12-4 A), no fixture/live overclaim. **UNCL(PRE-REVIEW MJ-2)**: numbers frozen ✓ and §12-4A honest ✓, but the frozen target is neutral-seam-only (spec.md:57-58) while US1-AC1 (spec.md:66) asserts "TTFB ≤ Q1 目标" on the runtime→SSE 全链, and no transport-inclusive baseline exists — the assertion seam must be harmonized.
- [x] C4 preconditions enumerated and each has a test/decision; partial unlock is a failure, not a fallback.
- [x] Default mock replacement declares UAT execution-shape impact; golden baseline re-record is explicit, assertions not weakened. (Q5/FR-005/US4; T020/T027 断言不放宽; R5 concentrated one-time re-baseline.)
- [x] harness-only guard redefinition is recorded as a ruled consequence (Q5) with the new boundary test, not a silent deletion. (plan 设计后果§1 + T016 new assertions replacing `TestScenarioMockHarnessOnly` (internal/ai/runtime/conformance_test.go:154, verified to fail once Q5 lands); retirement reason=Q5 stated. **Canonical retirement text still owed via MJ-1.**)

## Cross-repo collaboration conformance

- [x] Brief persisted in-packet with the three load-bearing items (frozen version/SHA, merge order, sync list incl. SPEC-0007/0009 + gin 0021/0022 + both frontends); repo sessions cannot proceed on memory-only instructions.
- [x] Phase order respects §2.2: contract slice first, B∥C only after frozen SHA, root joint verification serial after both; per-repo independent merges; no unified merge.
- [x] Mechanism gates minimized per §10.21 (pre-main guard, bilateral CDC, binding registry; cross-check deferred); no gate-stack completeness theater.
- [x] Exit record will contain the one-line boundary-health observation (L-A count, additive/breaking, gate catches, rebinds).

## Verification sufficiency

- [x] Test plan meets high-risk bar: red seam before impl, negative 0-side-effect, batch/interleave non-first-item, real seam E2E 同 head ×2, race, 双侧 CDC, frontend typecheck/vitest/E2E; N/A needs reason.
- [x] Both independent reviews planned (PRE-REVIEW here, CODE-REVIEW after integration) by separate contexts; evidence paths under `.tmp/review/AI-STREAM-V2-01/` only.

## Governance

- [ ] ADR-0004 states C-B v2 semantics, additive discipline, degradation, interrupt deferral, EMC N/A maintenance; placed in mall-ai register per ADR boundary criterion. **UNCL(PRE-REVIEW BL-1)**: register placement ✓ (docs/adr/README.md:24), all topics stated, but ADR §4 "C-A 段字节不变" is unproven — frozen `AIChatEvent` (contracts/ai proto:206-222, fields type/delta/tool/error/draft_json/attribution_json/turn_id/action_id/action_type) has no carrier for v2 `usage`/`tool_call`/`tool_result` payloads across the gRPC hop; the transport-mapping decision is missing.
- [ ] Known-gaps: SPEC-0007 #1 inheritance has concrete tasks; #2/#3 deferral updates have owners/expiry; canonical §4.1/§9 writeback scheduled at release. **UNCL(PRE-REVIEW MJ-1)**: SPEC-0007 #1 ✓ (T020/T021), deferrals ✓ (Q6), but SPEC-0040 is registered canonical (specs/README.md:16) whose harness-only clauses (FR-005/US-AC2/术语行/scope 行) are superseded by Q5 yet appear in NO change-delta/supersedes/sync-list/writeback task.

## Notes

- Reviewer marks after reading raw artifacts + baseline numbers; author items left unchecked stay unchecked until judged independently.
- Reviewer note: independent PRE-REVIEW pass by subagent `pre-reviewer-0041b` (model qwen3.8-flash, separate context from author), 2027-01-01 — judged against raw spec/plan/tasks/ADR, canonicals (SPEC-0007/0009/0006, contracts/ai proto+README, specs/README), proposal §4-§12, live 文档 §2-§4, pilot §10.17-10.21 and A2.5 evidence JSONs. Verdict BLOCK: BL-1 C-A payload capacity vs「C-A 不动」; MJ-1 SPEC-0040 supersession omission; MJ-2 TTFB seam caliber conflict; MJ-3 AC-AIP-02 replacement text not drafted for human approval; minors incl. Q6 TS-gen unassigned, gin §4.1 misref, evidence-table drift (73.8/73.9 vs JSON 73.693/73.516). AI-TA-01/07/12 ruled regression-only + release-time wording annotation, no §4.1 supersession row. Working tree only, not committed.
