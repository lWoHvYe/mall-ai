# Requirements Quality Checklist: AI Runtime v2 阶段 1（reviewer-owned）

**Purpose**: Reviewer/human requirements-quality gate for SPEC-0040 before plan/tasks/implementation acceptance. `[x]` means the reviewer judged the requirement-quality criterion satisfied; it is NOT implementation/test completion proof.
**Created**: 2027-01-01
**Feature**: [spec.md](../spec.md), [plan.md](../plan.md), [tasks.md](../tasks.md)

## Scope & boundaries

- [x] Scope is bounded to stage 1 (Eino v0.9.x upgrade, runtime boundary/neutral vocabulary v0, verification infrastructure) and explicitly excludes stage 2–6 behavior changes.
- [x] RAG migration decision is correctly recorded as “do, stage 6” and excluded from stage 1, consistent with §12-5 and clarify.
- [x] External C-A/C-B contracts and SSE/external behavior remain unchanged in stage 1; any required change would return to human.

## Runtime boundary & vocabulary

- [x] The single-framework-boundary requirement is unambiguous: Eino/ADK imports only under `internal/ai/runtime/**`; contract package is Eino-free.
- [x] Neutral vocabulary v0 covers events, message/history, tool schema/result, checkpoint handle, scope/state keys, model policy and SearchKnowledge/function boundary with testable obligations.
- [x] `ai-runtime` canonical v0 registration and mapping to SPEC-0006/0007/0009 (partial supersede; existing ACs remain current) is explicit and has no second-authority conflict.

## Eino upgrade & behavior invariants

- [x] Target version and compatibility risk are stated (v0.9.24; eino-ext/openai v0.1.13; scratch golden-turn failure) with a concrete regression/fix obligation.
- [x] Existing Release ACs and all external behavior are required to remain unchanged; failure to preserve them returns to human.
- [x] Checkpoint/session/state dispositions and rollback/drain decisions are explicit, testable and do not permit undefined mixed-version reads.
- [x] No fixture recording/replay or live-evidence claim is present in requirements/acceptance (clarify C and §12-4 A recorded honestly as limitations/waiver).

## Verification & evidence

- [x] Tests/tasks cover existing release regression, real Redis/gRPC seams, race/concurrency, architecture/import guard, no-network conformance and scenario mock coverage.
- [x] Scenario mock is explicitly harness-only and default production `AI_PROVIDER=mock` behavior is protected by regression.
- [x] Capability matrix v0 fields (capability×message path, conclusion, last live date/owner/cadence, breaking-surface list) are required and honest about live not-run.
- [x] Tasks have clear paths, dependency order, real verification actions and evidence locations; no task relies on unrun/stubbed evidence or forbidden committed evidence.

## Governance & human gates

- [x] ADR-0001/0002/0003, §7a six-step supersede, SPEC-0007 §4.1/§9, SPEC-0039/ADR-0056/gin index updates and known-gaps classification are all specified with cross-repo boundaries.
- [x] Known-gaps classification matches clarify A (inherited list + deferred owner/expiry), and open-work snapshot is required.
- [x] High-risk/migration review obligations, human Spec/ADR approval, independent review and Release/merge ownership are explicit; no agent self-approval.
- [x] D4 five-question decisions (B/A/A/A/A) are recorded as stage 4 design constraints without being implemented in stage 1.

## Notes

- Reviewer to mark items after reading spec/plan/tasks/contracts and evidence; do not mark based solely on author claims.
- Items left unchecked block plan/tasks acceptance or implementation as applicable; this checklist is not an AC status ledger.
- **Retrospective completion record (2027-01-01)**: This reviewer-owned checklist was completed retrospectively after implementation at HEAD `44810c5` (branch `0040-ai-runtime-v2`) because the pre-plan marking did not occur. Reviewer: `reviewer-0040` (independent context); model: `deepseek-v4.1-flash`; date: 2027-01-01. Judgements are based on the final spec/plan/tasks/contract documents and the evidence at that head (`VERIFY-FINAL.md`, `GAP-CLOSURE.md`, `CODE-REVIEW.md`), together with the reviewer's read-only reviews.
- All 18 criteria were judged satisfied on the requirements artifacts; no item is left unchecked. This is a requirements-quality judgement only: it is not a Release approval and does not claim, or substitute for, a pre-implementation review. Human gates T036 (approval/merge/Release), T040 (pre-implementation review waiver/retrospective decision), and T046 (inherited-gap disposition) remain open.
