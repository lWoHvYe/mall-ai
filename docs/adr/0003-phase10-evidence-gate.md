# 0003 — Phase 10 证据门改写：矩阵与评测证据齐备才可生产启用 multi-agent/路由

| 项 | 值 |
|---|---|
| Status | Proposed（2027-01-01；待 human 批准；提案 §12-3 已批准） |
| Change ID | `AI-RUNTIME-V2-01`（SPEC-0040） |
| Date | 2027-01-01 |
| Deciders | human（最终批准）；lead（作者/Orchestrator） |
| Related | AI Runtime v2 提案 §5-3、§6、§12-3；`specs/0040-ai-runtime-v2/matrix.md`（v0）、SPEC-0007/0009/0040 |

## 背景

原 Phase 10 的 multi-agent/路由证据门缺少可判定检查人与 gate；提案 §12-3 已被 human 批准改写为：**矩阵+评测证据齐备才可生产启用 multi-agent/路由**，并写明检查人/检查 gate（矩阵评审、Release record）。

## Decision

1. **生产启用门**：任何 multi-agent（入口分发/域子 agent）或模型路由（per-intent 路由/两级编排）进入生产启用、扩量前，必须同时具备：
   - 能力矩阵（能力×消息路径，含 `schema.Message`/`AgenticMessage` 路径）针对目标版本的结论，且相关格子有最后 live 验证日期/owner/触发节奏；过期格按“支持未验证”处理，不计入已验证；
   - 对应业务 eval/评测证据（数据、指标、容差；live 环境中真 provider 证据按阶段/口径要求记录；`§12-4 A` 下 live 为 known limitation 时的限制须在 Release 明示）；
   - 目标版本组合与相关回归/AC 已通过，未覆盖项/known gaps 已定 owner/expiry。
2. **检查人与 gate**：矩阵/证据由 lead 作为 owner 维护并接受独立评审（reviewer/人类），生产启用/扩量由 Release Owner（human）在 Release record 中批准；检查 gate = 矩阵评审记录 + 对应阶段/Release record；不得由 Agent 自批生产启用/放量。
3. **阶段 1 范围**：本 ADR 记录门规则；阶段 1 只交付矩阵 v0 骨架与 breaking-surface 清单；不生产启用 multi-agent/路由，不宣称矩阵/live 已验证；阶段 2–5 各自 change 继续填充证据并走 human Release。
4. **RAG 与相关范围**：RAG 管线迁移按 §12-5 批准“做”但排期阶段 6；其启用/迁移按本门与阶段 6 spec/Release 处理，不因本 ADR 自动启用。

## Alternatives rejected

- 保留旧 Phase 10 模糊门/无检查人：无法判定何时可生产启用 multi-agent/路由。
- 以静态模板、单测通过、CI 绿灯替代矩阵/评测证据：违反宪法 AI-8 与治理证据分级。
- 把阶段 1 矩阵 v0 骨架当作生产启用证据：阶段 1 不启用 multi-agent/路由，不能提前宣称已验证。

## Consequences

- multi-agent/路由生产启用被明确门禁；矩阵维护 owner=lead，独立评审/Release record 留痕。
- 阶段 1 只建矩阵骨架与破坏面清单；live 未验证格如实标注，不会被误计为已验证。
- 本 ADR 不改变阶段 1 对外行为；后续阶段实现/启用仍需各自 Spec/AC 与 Release 批准。
