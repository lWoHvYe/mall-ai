# Specification Quality Checklist: AI Runtime v2 阶段 2：真流式与事件协议 v2

**Purpose**: Validate specification completeness and quality before planning/implementation acceptance
**Created**: 2027-01-01
**Feature**: [spec.md](../spec.md), [plan.md](../plan.md)

## Content Quality

- [x] Behavior visible to acceptance separated from mechanism; approved constraints (runtime boundary, contracts minor versioning, EMC N/A+理由) kept as constraints, details in plan/ADR-0004.
- [x] Clarify Q1–Q6 all adjudicated by human 2027-01-01 and folded back into spec text (no silent defaults).
- [x] Mandatory sections complete; Change delta names every canonical touched (SPEC-0007/0009 + gin 0021/0022 sync + contracts ADDED) with pending results.
- [x] Scope boundaries explicit: stage 3/4(产生端)/5/6 excluded; C-A/Redis/写边界 unchanged.

## Requirement Completeness

- [x] FRs testable: v2 schema/CDC both sides, TTFB measurement protocol, C4 preconditions enumerated, mock scenario-driven replacement, degradation policy, mechanism gates (pre-main guard/CDC/binding registry), no-silent-guard-retirement (harness-only redefinition recorded as AC-visible consequence).
- [ ] Q1 acceptance numbers filled — **intentionally open**: A2.5 baseline measurement must land before PRE-REVIEW; spec carries the freeze table and the "no open numbers through the gate" rule. (Owner: lead; due: A3 前)
- [x] Supersession obligations enumerated: AC-AIC-06 / AC-AIP-02 / AI-TA-07/12 impacts / SPEC-0021/0022 sync; §4.1 mapping writeback is an explicit release task, not implied.
- [x] Edge cases cover cutover window inter-read, usage/done ordering, 断流终态, mock baseline re-record drift.
- [x] Success criteria map to real seams: 双侧 CDC, 真实 E2E 同 head ×2, race, 降级策略测试, 出口记录一行边界健康观察; live 数字不冒充 (§12-4 A).

## Governance / collaboration conformance (live rules)

- [x] L-A graded correctly; contract slice first (§2.2); implementation slices stay in owning repos.
- [x] Brief persisted in-packet (spec cross-repo section + plan), three load-bearing items present (version target, merge order, sync list); session-only text disclaimed.
- [x] Mechanism gates minimized per §10.21 (cross-check deliberately NOT pre-built).
- [x] ADR boundary: C-B v2 semantics → mall-ai ADR register (0004 draft), not governance repo (no multi-repo mechanism change).
- [x] Known-gaps ruling recorded (Q6) per §12-6 before plan acceptance.

**Notes**: item 2 unchecked by design (gate rule, not a defect); all other items self-checked by author — reviewer/human owns `stream-review.md`.
