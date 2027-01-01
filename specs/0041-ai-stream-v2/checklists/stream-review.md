# Requirements Quality Checklist: AI Runtime v2 阶段 2（reviewer-owned）

**Purpose**: Reviewer/human requirements-quality gate for SPEC-0041 before implementation acceptance. `[x]` means the reviewer judged the criterion satisfied; it is NOT implementation/test completion proof. Do not mark from author claims.
**Created**: 2027-01-01
**Feature**: [spec.md](../spec.md), [plan.md](../plan.md), [tasks.md](../tasks.md), ADR-0004 draft
**Gate timing**: 本清单随 PRE-REVIEW 一并执行（阶段 2 高风险，实施前审查无豁免）。

## Scope & boundaries

- [ ] Scope bounded to stage 2 (真流式 + C-B v2 + 并行解锁条件 + 默认 mock 场景化 + 消费/前端同步), excluding stage 3 scope keys, stage 4 interrupt 产生端, stage 5/6.
- [ ] C-A / Redis 键 / 写边界 / RAG explicitly unchanged; any drift returns to human (FR-008).
- [ ] Q1–Q6 rulings recorded verbatim with dates; no silent re-interpretation of recommendations vs adopted decisions.

## Contract & event vocabulary

- [ ] C-B v2 schema is additive-only with a stated degradation policy; interrupt is vocabulary-now/emitter-later and cannot leak stage-4 behavior claims.
- [ ] contracts/ai versioning (v1.1.0 minor) and draft→binding→formal flow follow contract workflow §5; binding registry exists before any consumer implementation.
- [ ] scenarios/CDC are the single source for provider+consumer assertions and trace to canonical AC IDs (spec-guide §6 / 契约边界).

## Behavior & measurement honesty

- [ ] TTFB/分位 numbers are frozen before this gate; measurement protocol (环境、数据源、分位) is reproducible; live numbers stay known-limitation (Q2/§12-4 A), no fixture/live overclaim.
- [ ] C4 preconditions enumerated and each has a test/decision; partial unlock is a failure, not a fallback.
- [ ] Default mock replacement declares UAT execution-shape impact; golden baseline re-record is explicit, assertions not weakened.
- [ ] harness-only guard redefinition is recorded as a ruled consequence (Q5) with the new boundary test, not a silent deletion.

## Cross-repo collaboration conformance

- [ ] Brief persisted in-packet with the three load-bearing items (frozen version/SHA, merge order, sync list incl. SPEC-0007/0009 + gin 0021/0022 + both frontends); repo sessions cannot proceed on memory-only instructions.
- [ ] Phase order respects §2.2: contract slice first, B∥C only after frozen SHA, root joint verification serial after both; per-repo independent merges; no unified merge.
- [ ] Mechanism gates minimized per §10.21 (pre-main guard, bilateral CDC, binding registry; cross-check deferred); no gate-stack completeness theater.
- [ ] Exit record will contain the one-line boundary-health observation (L-A count, additive/breaking, gate catches, rebinds).

## Verification sufficiency

- [ ] Test plan meets high-risk bar: red seam before impl, negative 0-side-effect, batch/interleave non-first-item, real seam E2E 同 head ×2, race, 双侧 CDC, frontend typecheck/vitest/E2E; N/A needs reason.
- [ ] Both independent reviews planned (PRE-REVIEW here, CODE-REVIEW after integration) by separate contexts; evidence paths under `.tmp/review/AI-STREAM-V2-01/` only.

## Governance

- [ ] ADR-0004 states C-B v2 semantics, additive discipline, degradation, interrupt deferral, EMC N/A maintenance; placed in mall-ai register per ADR boundary criterion.
- [ ] Known-gaps: SPEC-0007 #1 inheritance has concrete tasks; #2/#3 deferral updates have owners/expiry; canonical §4.1/§9 writeback scheduled at release.

## Notes

- Reviewer marks after reading raw artifacts + baseline numbers; author items left unchecked stay unchecked until judged independently.
