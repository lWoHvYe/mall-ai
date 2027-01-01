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
- [x] Q1 acceptance numbers filled by A2.5 (T004/T005; baseline 74/76/0.2ms, targets ≤50/≤80/≤5ms; relative+absolute reconciled, no 2-FAIL). Gate rule satisfied — frozen before PRE-REVIEW submission.
- [x] Supersession obligations enumerated: AC-AIC-06 / AC-AIP-02 / AI-TA-07/12 impacts / SPEC-0021/0022 sync; §4.1 mapping writeback is an explicit release task, not implied.
- [x] Edge cases cover cutover window inter-read, usage/done ordering, 断流终态, mock baseline re-record drift.
- [x] Success criteria map to real seams: 双侧 CDC, 真实 E2E 同 head ×2, race, 降级策略测试, 出口记录一行边界健康观察; live 数字不冒充 (§12-4 A).

## Governance / collaboration conformance (live rules)

- [x] L-A graded correctly; contract slice first (§2.2); implementation slices stay in owning repos.
- [x] Brief persisted in-packet (spec cross-repo section + plan), three load-bearing items present (version target, merge order, sync list); session-only text disclaimed.
- [x] Mechanism gates minimized per §10.21 (cross-check deliberately NOT pre-built).
- [x] ADR boundary: C-B v2 semantics → mall-ai ADR register (0004 draft), not governance repo (no multi-repo mechanism change).
- [x] Known-gaps ruling recorded (Q6) per §12-6 before plan acceptance.

**Notes**: 原"Q1 数值开放"项已随 A2.5 关闭；本清单其余为作者自评。ADR-0004 的 BL-1 传输映射节待 human Q7 裁决后补齐——`stream-review.md` 中 ADR 项在裁决+补齐前保持未勾（reviewer 判定）。
