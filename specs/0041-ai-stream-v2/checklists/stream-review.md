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

- [x] TTFB/分位 numbers are frozen before this gate; measurement protocol (环境、数据源、分位) is reproducible; live numbers stay known-limitation (Q2/§12-4 A), no fixture/live overclaim. **MJ-2 RESOLVED @c03f3df**: 口径 note now separates 数值判定 seam（frozen neutral seam, T020 same test）from 全链 assertions（order/non-aggregation/degradation only, transport latency = observation, no uncalibrated target）; US1-AC1 reworded accordingly — contradiction removed.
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

- [x] ADR-0004 states C-B v2 semantics, additive discipline, degradation, interrupt deferral, EMC N/A maintenance; placed in mall-ai register per ADR boundary criterion. **BL-1 RESOLVED @c03f3df**: human Q7=(a) adopted; ADR decision 4 = per-event `payload_json` mapping (tool_call/tool_result/usage shapes + redaction; `tool` field not repurposed; wire-compatible additive), decision 5 rewords "字节不变"→"既有字段零变更 + 唯一 optional 新增", rejected alternatives (b)/(c) recorded; spec Q3/Q7 rows, FR-001/FR-011, Out-of-scope boundary, T010/T024 aligned. Residual freeze-break risk: none material (NIT: T010 may spell "add field + regen gen-code" explicitly; T028 wording see below).
- [x] Known-gaps: SPEC-0007 #1 inheritance has concrete tasks; #2/#3 deferral updates have owners/expiry; canonical §4.1/§9 writeback scheduled at release. **MJ-1 RESOLVED @c03f3df**: SPEC-0040 harness-only supersession chain complete — change-delta MODIFIED row, frontmatter supersedes ("SPEC-0040 FR-005/US3-AC2 …与 Independent Test 对应断言" — US3-AC2 reference verified correct against specs/0040 §US3 scenario 2), sync list item 2, US2-AC3, plan E 追加, T033 writeback list; SPEC-0040 Release record untouched as history ✓. TA-07/12 ruling materialized as REGRESSION delta row + T033 authorization annotation ✓. **RESIDUAL (MINOR)**: T028 still says "SPEC-0021/0022 §4.1 映射合并回 canonical" — contradicts corrected SYNC row/T033 ("映射位随 0042"); one-line wording fix. Also Q1-BASELINE.md 修订注 missed the E2E run1 p50 cell (73.8/73.9 vs JSON 73.699/73.529).

## Notes

- Reviewer marks after reading raw artifacts + baseline numbers; author items left unchecked stay unchecked until judged independently.
- Reviewer note: independent PRE-REVIEW pass by subagent `pre-reviewer-0041b` (model qwen3.8-flash, separate context from author), 2027-01-01 — judged against raw spec/plan/tasks/ADR, canonicals (SPEC-0007/0009/0006, contracts/ai proto+README, specs/README), proposal §4-§12, live 文档 §2-§4, pilot §10.17-10.21 and A2.5 evidence JSONs. Verdict BLOCK: BL-1 C-A payload capacity vs「C-A 不动」; MJ-1 SPEC-0040 supersession omission; MJ-2 TTFB seam caliber conflict; MJ-3 AC-AIP-02 replacement text not drafted for human approval; minors incl. Q6 TS-gen unassigned, gin §4.1 misref, evidence-table drift (73.8/73.9 vs JSON 73.693/73.516). AI-TA-01/07/12 ruled regression-only + release-time wording annotation, no §4.1 supersession row. Working tree only, not committed.
- re-check c03f3df 2027-01-01 qwen3.8-flash (T035, scope-limited): BL-1/MJ-1/MJ-2/MJ-3 verified resolved and MN-1..5 reflected as claimed; all 3 previously-held items re-marked [x]; checklist now 18/18 (correction: the first-pass note's "16/19" was a reviewer tally mislabel — actual first pass was 15 checked + 3 held, consistent with the committed artifact's states). Re-check verdict **PASS** with residuals: MINOR — T028 stale "§4.1" wording (use "映射位随 0042"); NITs — Q1-BASELINE.md E2E-run1 cell still uncorrected (73.8/73.9→73.7/73.5), T010 may name "add payload_json field + regen gen-code" explicitly, Q7 row inserted between Q5/Q6 (cosmetic). No new freeze-break risk. Working tree only, not committed.
