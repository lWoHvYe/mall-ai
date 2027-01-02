# Requirements Quality Checklist: 入口分发 + 域子 Agent（AI-AGENT-SPLIT-01）

**Purpose**: 审查者持有的需求质量清单（PRE-REVIEW/CODE-REVIEW 用；`[x]`=审查者判定满足）
**Created**: 2027-01-02
**Feature**: [spec.md](../spec.md)

## Requirement Completeness

- [ ] CHK001 — 域×surface 工具映射是否对全部 12+1 生产工具穷举且无遗漏/重复归属？[Completeness, research R-1]
- [ ] CHK002 — 归因字段是否覆盖全部事件类型并说明 error 例外理由？[Completeness, contracts §events]
- [ ] CHK003 — 重路由是否定义"不重路由"防双草案条件与计数口径？[Coverage, data-model §3/S6]
- [ ] CHK004 — usage/预算/recordUsage 三处同源关系在拆分后的不变式是否有用例对应？[Coverage, R-3/S4]
- [ ] CHK005 — 回退开关的"等价"是否有可判定义（除 agent 字段外逐字段）？[Measurability, R-7/S8]
- [ ] CHK006 — 错域率数值阈值是否定死且可判（样本集/触发定义）？[Clarity, D-8]

## Requirement Clarity

- [ ] CHK007 — 每 agent 上界数值（MaxIterations/wall-clock/总预算封顶）是否单一来源且标注"改值回 plan"？[Clarity, D-5]
- [ ] CHK008 — `agent` 枚举命名是否与 domain 常量表一一对应（无自由字符串面）？[Clarity, R-2]
- [ ] CHK009 — "错域信号"判定（空结果+NO_MATCH_HINT）是否有可测的操作定义？[Clarity, R-5]

## Consistency

- [ ] CHK010 — spec/plan/data-model/contracts 对 C-B additive 范围的表述是否一致（error 无字段/frozen set 不动）？[Consistency]
- [ ] CHK011 — 与 0045 冻结件/矩阵/RUNBOOK 的引用是否原样（无另起口径）？[Consistency, FR-007]
- [ ] CHK012 — FR-012/AC-ST-03/AC-AIH/AI-TA 各既有 AC 在拆分语义下有无隐性放宽？[Consistency, Q4/Q5]

## Scenario & Edge Coverage

- [ ] CHK013 — S1–S9 矩阵是否覆盖并发抢发/子超时/错域/双跑等价/旧 consumer 全列？[Coverage]
- [ ] CHK014 — 子 agent 被未来框架变更隔离 ctx 时的红测试预警锚是否在案？[Edge, R-4③]

## Non-Functional & Governance

- [ ] CHK015 — 出口门（冻结件容差+放大比+错域率）是否全部指向可执行命令？[Acceptance, quickstart §4]
- [ ] CHK016 — 治理回写清单（SPEC-0007 事件族/C-B tag/矩阵/open-work/pilot §10.32+）是否逐项可核？[Traceability, FR-008]
- [ ] CHK017 — G1–G5 机制在本单的执行点（宣称指针对/两轮假设即停/单一来源/权限足迹/闸内入账）是否各有落位？[Governance, live §3/§5/§7]

## Notes

- 未满足项由审查者在报告引用 CHK 编号；作者改文，审查不动笔。
