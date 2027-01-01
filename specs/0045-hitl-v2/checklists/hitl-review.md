# Requirements Quality Checklist: HITL v2 高风险审查门（AI-HITL-V2-01）

**Purpose**: Unit tests for English — 验证 spec/plan/契约面措辞的完备、无歧义、可判定，供 PRE-REVIEW / CODE-REVIEW 审查者使用
**Created**: 2027-01-01
**Feature**: [spec.md](../spec.md) · 关联 [plan.md](../plan.md) / [data-model.md](../data-model.md) / [contracts/cb-interrupt.md](../contracts/cb-interrupt.md)

> Ownership: 审查者持有。`[x]` = 审查者判定该需求质量项满足；不表示实现完成；`/speckit-implement` 只读本清单状态，不改写标记。

## Requirement Completeness（权威面与安全边界）

- [ ] CHK001 — 是否对"双权威"的每一校验输入（owner/draft_hash/turn_id/action_id/state 机位/版本标/体积/结构完好）都有定义与失败动作？[Completeness, data-model §2]
- [ ] CHK002 — 是否定义了审核运行的全部终局类别（interrupted / completed-without-interrupt / fault / deadline）及各自的对外错误映射？[Completeness, spec US1#2, data-model §3]
- [ ] CHK003 — 是否对 resume 抑制面的**每个观察点**（事件 sink、action 表、聊天历史、审计文本）分别给出可判定的零增量口径？[Coverage, data-model 抑制面]
- [ ] CHK004 — 是否明确了 claim 后无 checkpoint 悬挂态的处置与可观测要求（V9/V10 组合面）？[Gap 检查, spec Edge Cases]
- [ ] CHK005 — 是否为 checkpoint 完整 agent 态的敏感度评估留了明确义务条目（哪些字段可能含草案/用户文本、落盘面与脱敏口径）？[Completeness, Spec FR-003, 提案 §10.2]
- [ ] CHK006 — 是否定义了 `request_admin_review` 参数封闭集（reason 枚举/summary_ref 规则）与越界参数的处置？[Clarity, research R-3]
- [ ] CHK007 — 升级悬崖（旧 payload 形态 checkpoint）处置是否被完整规定：识别位点、失败语义、TTL 自然清零披露，且无兼容双读的歧义残留？[Completeness, research R-8]

## Requirement Clarity（措辞 supersession 与口径）

- [ ] CHK008 — AC-AIH-06/07 的 §7a 措辞 supersession 是否给出 old/new 逐句对照并声明"行为不放宽"的可检验含义？[Clarity, delta 表]
- [ ] CHK009 — "resume 输出抑制、仅作状态终结"中"状态终结"的目标态名与 CAS 迁移是否唯一确定（无 CONFIRMING/SAVED 二义）？[Clarity, US2#1, data-model 状态机]
- [ ] CHK010 — "interrupt 真实产生"的承载面（审核运行观测面 vs 聊天 SSE）是否在 spec 与 contracts 两处口径一致且无"何时对用户可见"的悬置？[Clarity, FR-009, contracts/cb-interrupt]
- [ ] CHK011 — 体积上限数值（65536）的"复测义务/改值门"是否写死为"证据复测，改值须回 plan"，排除实现期私改歧义？[Clarity, research R-5]

## Requirement Consistency（跨文档与既有 AC 对齐）

- [ ] CHK012 — R3/A（abort 不 resume）与 AC-AIH-08 既有 FAILED→CONFIRMING 重试门的边界是否在 spec/data-model/plan 三处口径一致（否决对象仅限拒绝反馈重放）？[Consistency, R3, US3]
- [ ] CHK013 — R5（聊天流不产生 interrupt）与既有 `TestV2InterruptNeverEmitted`、C-B 场景改述版本是否互相引用、无相互矛盾的"保留/产生"表述残留？[Consistency, contracts/cb-interrupt]
- [ ] CHK014 — fail-closed（权威校验）与 fail-open（护栏检测器）边界表是否与 SPEC-0044 的 Q2=a 语义无冲突外溢？[Consistency, research R-7]
- [ ] CHK015 — 外部契约零变化声明（Start/Check/Resume/Abort 字段）与 C-B additive minor、C-A diff 空门三者是否互洽且无隐藏改动（如 reply 新字段）？[Consistency, Spec FR-001/SC-003, delta 表]
- [ ] CHK016 — 矩阵 C3 行"验证宣称收窄"的实际面清单（interrupt 产生+checkpoint 持久化+状态终结）与 US1/US2 断言集是否一一对应、无超卖词？[Consistency, R2, FR-010]

## Acceptance Criteria Quality（可判定与证据形态）

- [ ] CHK017 — SC-001..006 每条是否都能指向具体工件（测试名/矩阵行/tag/diff 证据）而无"基本/大致/应有"类软词？[Measurability, SC 表]
- [ ] CHK018 — UAT E2E 三负例的"通过判据"是否逐条写明（错误映射、状态不推进、计数 kind）而非仅"不崩溃"？[Acceptance Criteria, US4/quickstart §3]
- [ ] CHK019 — 装配哨兵（FR-008）的判定面是否明确"产品构造路径+链长 4+单挂"三要素均可断言？[Measurability, FR-008, research R-2]
- [ ] CHK020 — FR-012 观察项"实测结论二选一"是否有可判定的完成定义（测试+open-work 回写行）？[Acceptance Criteria, R-9]

## Scenario & Edge Coverage（对抗与故障）

- [ ] CHK021 — 对抗矩阵 V1..V10 是否覆盖 spec Edge Cases 全列，且每行给出期望观察点与状态断言（含 0 副作用面）？[Coverage, data-model 矩阵]
- [ ] CHK022 — 是否定义了 Redis 半程故障（meta 成功 cp 失败/反之）的组合语义与不误标要求？[Edge Case, US4#1]
- [ ] CHK023 — 并发面是否明确：双 Start、双 Resume、Resume 与 Abort 竞态三类在 CAS 下的唯一收敛结果？[Coverage, Gap 检查, data-model 状态机]
- [ ] CHK024 — 越权/非 owner 错误语义"与不存在同形"是否作为需求写死（防旁路探测信息泄露）？[Completeness, US4#4]

## Non-Functional & Governance

- [ ] CHK025 — 观测三件套（review-runs outcome / validation-rejections kind / interrupt_events counter）是否均有命名、标签集与不含敏感正文的口径？[Completeness, FR-004/009/012]
- [ ] CHK026 — 治理回写自携清单（pilot §10.28、open-work F 系列、README/specs/README、v1.3.0 tag+BINDING）是否在 SC-006/delta 表逐项可核？[Traceability, SC-006]
- [ ] CHK027 — live N/A、词表首发观察期、模型审核质量不评估三条 known limitations 是否同时出现在 spec 与 Release record 预稿口径（防收口时遗漏）？[Consistency, Edge/limitations]
- [ ] CHK028 — 是否显式声明本单不改既有 done/error 终态互斥与 v2 事件时序基线（R5 回归锚点）？[Completeness, R5, FR-011]

## Notes

- 发现任何项不满足：在 PRE-REVIEW/CODE-REVIEW 报告中引用 CHK 编号并提出措辞修订建议（审查者不改正文，作者改）。
- 本清单为需求质量审查工件；实现正确性由 tasks/quickstart 的测试面承接。
