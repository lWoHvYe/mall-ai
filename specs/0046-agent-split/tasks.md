# Tasks: 入口分发 + 域子 Agent（AI-AGENT-SPLIT-01）

**Input**: [spec.md](./spec.md)（Q1–Q6 已裁）/ [plan.md](./plan.md) / [research.md](./research.md) / [data-model.md](./data-model.md) / [contracts/cb-agent-attribution.md](./contracts/cb-agent-attribution.md) / [quickstart.md](./quickstart.md) / [checklists/split-review.md](./checklists/split-review.md)
**Rules**: 红先行并分类（新增行为 vs 特征化锚）；测试完成=已执行转绿；负例=0 副作用+状态不变+错误分类；哨兵覆盖每个 agent 构造点；数值改值回 plan。

## Phase 1: Setup

- [x] T001 [mall-ai] 基线与锚点：0045 双 digest 复验（split off 态）记录起点；`.tmp/review/AI-AGENT-SPLIT-01/BASELINE.md`（长期锚一律入库 `specs/0046-agent-split/baselines/`，0044/0045 纪律）。
- [x] T002 [mall-ai] `internal/platform/config/`：`AI_AGENT_SPLIT` bool env（默认 false）+ `AIAgentBounds`（每 agent MaxIterations≤8/wall-clock 45s；**entry 总封顶 90s**=45s×2 重路由最坏路径可容纳，且 ≤ kratos 120s 服务器超时——算术注记入码，改值回 plan，MN-4）+ `AI_MISROUTE_MAX`（默认 1，spec Q6"N=1 并可配"落点，MN-5）；`internal/platform/metrics/` 新增 `mall_ai_agent_misroute_total{from,to}` 单点注册（防双注册事故纪律）+ config 单测。

## Phase 2: Foundational（红先行——分类标注）

- [x] T003 [mall-ai] 红灯组 A（runtime）`internal/ai/runtime/agent_split_test.go`：`TestDomainToolSurfaceMap`（R-1 映射与策略表交叉一致断言，新增行为红）、`TestNeutralMessageAgentField`（contract.Message.Agent 选项透传，红）、`TestStreamEinoAgentAttribution`（fakeendpoint 驱动 entry+子双 agent，事件按 `AgentName` 打标、顺序保持，红）、`TestAgentBoundsEnforced`（子超 MaxIterations→工具级错误非终态，红）、`TestRerouteNoDoubleDraftGuard`（状态机 S6 语义的 runtime 侧支撑面，红）。〔执行指针对：实际落名 `agent_split_test.go`——`TestStreamEinoAgentAttribution`→`TestSplitAttribution`，`TestAgentBoundsEnforced`→`TestSubBoundsEnforced`，`TestRerouteNoDoubleDraftGuard`→`TestNoRerouteWhenDraftEmitted`（另加 `TestMisrouteRerouteOnce`）〕
- [x] T004 [mall-ai] 红灯组 B（services）`internal/services/ai/domain_split_e2e_test.go`：`TestDomainAssemblySentinel`（**每个** agent 构造点：entry+4 域经产品装配、护栏链挂载探针+唯一调用点结构断言，红）、`TestSplitOffEquivalence`（**特征化锚**：off 态与 0045 事件序列逐字段一致——对现状即绿，声明分类禁凑红）、`TestDomainSplitAttribution`（真 Redis 事件面 agent 字段全类型覆盖 + error 无字段，红）。〔执行指针对：实际落名 `domain_split_test.go`——`TestDomainSplitAttribution`→`TestDomainSplitAttributionEvents`；wire 事件面证据由 `TestSplitVisibleParity`/`TestSplitDraftCrossBoundary` 分担（MJ-1 口径：usage/draft 无归因字段属声明行为）〕

## Phase 3: User Story 1 — 入口分发与事件直通（P1）

- [x] T005 [mall-ai] `internal/ai/runtime/agent_split.go`：`NewDomainAgentTool(domain, cfg)` 经 `buildChatModelAgent` 单点构造（护栏链含），`adk.NewAgentTool` 包装；domain 枚举常量表（R-2 命名契约）。使 T003 映射/字段/上界组转绿。
- [x] T006 [mall-ai] `internal/ai/runtime/adk_agent.go`：`streamEino` 透传 `event.AgentName` → 中性 `Message.Agent`（含 tool-role 与 usage 帧路径）；`ToolsConfig` 增 `EmitInternalEvents: true`（仅 split on 装配时）。使 T003 归因转绿。
- [x] T007 [mall-ai] `internal/services/ai/domain_agents.go`：surface×域装配（R-1 表）+ entry 路由指令（域工具描述拼装）+ 开关判定（off=0045 路径字节级不动）；NewService 接线。使 T004 sentinel/归因转绿。

## Phase 4: User Story 2 — 写边界/HITL 跨子不破（P1，安全承重）

- [x] T008 [mall-ai] S1/S2/S3 用例落地 `domain_split_e2e_test.go`（**实际落名 `domain_split_test.go`，见执行注记**）：子内 draft_campaign→draft 恰 1，归因按 MJ-1 口径经 **action_type 封闭映射恢复**（=marketing）；双子并发抢发→fail-closed 契约（≤1 draft、error 终态、无 usage/done；泄漏 PROPOSED 经 turns.Done 门不可执行——S2 行分层口径）；子内工具 user_id 变体参数→GD-AX-03 denied（身份 ctx 通道）。真 Redis、同 head ×2。
- [x] T009 [mall-ai] 0045 HITL 全族在 split on 下回归（Start/Check/Resume/Abort 面不经新路径的负例断言 + marketing 子产 draft → 审核链全链绿）；结果随 T016 记录。

## Phase 5: User Story 3 — usage/预算/观测（P1）

- [x] T010 [mall-ai] S4 usage 聚合用例：子帧 ResponseMeta 经映射入同 turn 累加、单事件不变、recordUsage/预算同源；发现框架丢帧则按 R-3 Risk 锚补搬运（同批 commit）。
- [x] T011 [mall-ai] S5/S6/S7 重路由与降级（钉名 `TestMisrouteRerouteOnce` / `TestNoRerouteWhenDraftEmitted` / `TestSubWallClockFallbackDone`）：`misroute_total` 计数、NO_MATCH_HINT 信号判定（R-5）、子 wall-clock 越界→工具错误→entry 兜底话术、终态仍 done；误判保险（已有 draft/tool 事件不重路由）用例。

## Phase 6: User Story 4 — 出口质量与成本门（P1）

- [x] T012 [mall-ai] 真栈 split on/off 双跑冻结集（quickstart §4）：三面指标对表、token 放大比（中位/p95）**与单 turn 中位 prompt ≤6.5k（冻结件 §3 判据补列，MN-1）**、计算脚本入 `scripts/`（长期 helper 纪律）、错域率=D-8 定值 **≤6.7%（15 例集内 ≤1 例触发重路由且 0 例因此答错）**，取数路径=prometheus `:19090` 抓取 `misroute_total` + 9111 `/metrics` 快照入工件（MN-10）；工件 `.tmp/review/AI-AGENT-SPLIT-01/EVAL-GATE.md` + 数值结论入 Release record 预稿。
- [x] T013 [mall-ai] 直通时延门复跑：新增 `TestSplitLatencyGate`（同 `TestQ1GuardrailLatency` 模式，on/off 同轮 A/B + 冻结基线常量），隔离判定 env `MALL_AI_SPLIT_LATENCY=1` 判 on 态 E2E p95 ≤+10%（基线工件=0045 q1 evidence JSON，T013 判据具体化）+ race/seam ×2（绑最终 head）。

## Phase 7: User Story 5 — 契约与回退（P2）

- [x] T014 [mall-ai] C-B：events.schema.json 可选 `agent` 字段（五处 payload，error 除外）、wire-mapping 行、`cb/split/agent-attribution.json` 场景 + services 重放测试 `TestSplitScenarioReplay`（0045 载体纪律沿用：frozen set/loader 不动）；tag `contracts/ai/v1.4.0` + BINDING 自携。。〔T021-B5 关闭：载体**授权缓发**随 5b 翻正——contracts 零 diff 实证保持，非欠账〕
- [x] T015 [mall-ai] S8/S9：off 等价锚转正式测试常跑（默认套件内低成本版）；旧 consumer 兼容=既有 CDC/`TestCbScenarios*` 复跑零扰动记录。

## Phase 8: Polish & Cross-Cutting

- [x] T016 [mall-ai] SPEC-0040 矩阵：AgentAsTool 事件/sink 跨边界 capability 行（实际面措辞）+ ctx 漂移预警锚注记（R-4③）。
- [x] T017 [mall-ai] 全量回归：`make verify`（含既有 eval 门）、0040/0041/0043/0044/0045 全族、真 Redis seam ×2 + `-race`（绑最终 head）、C-A diff 恒空实证；工件齐 `.tmp/review/AI-AGENT-SPLIT-01/`。
- [x] T018 [reviewer] PRE-REVIEW（终稿全工件+split-review 清单）：无豁免；findings 清零进 human 门。
- [x] T019 [human] 批准 spec/实施启动（PRE-REVIEW 后、实现主体前）。
- [x] T020 [reviewer] CODE-REVIEW：重点=每构造点哨兵、归因不重不漏、error 无字段、重路由防双草案、off 等价锚真实性、eval 门数字对账。
- [x] T021 [human] 批准合入 main + Release record（含 on/off 数据、放大比、错域率、默认 off 上线与翻正另批计划——G5 入账定性）。〔裁决 B1–B5 全文折叠于 spec.md《Gates & Release Record》；T014 按 B5 关闭=授权缓发〕
- [x] T022 [mall-ai] canonical 回写（自携）：SPEC-0007 事件归因条款、SPEC-0006 拆分行映射（如需）、specs/README/README、open-work（gin brief 状态同步）、docs/configuration `AI_AGENT_SPLIT` 行、pilot §10.32+ 出口记录（含 G5 缺陷入账模板首用）。。〔回写清单完成：SPEC-0007 观测字段条款/eval-freeze B3 协议/spec+README+configuration+open-work 各行/pilot §10.34（gov main）；历史 blob 与 flake root-cause 已入 G5 台账〕
- [x] T023 [mall-ai] 收口：baselines 落库、最终头四件套复跑、`/speckit-converge`、`.tmp` 按 §7 清理、final report（push/逐项回写/blockers）。。〔收口：无新长期锚（digest 不变，C-A 零 diff）；speckit-converge **converged**（0 findings，tasks 字节不变）；最终电池 @ `9c00e7b` 全绿记录 FINAL-HEAD.txt；真栈已拆除、stack.env 绞碎、review 工件目录按 §7 清理〕

## Dependencies

**实现闸（先行，AGENTS §4）**：T001/T002 → T018 → T019 → 红组（T003/T004）→ T005–T011（US1–US3；T005→T006→T007；T008/T010/T011 分文件并行）→ T012/T013（US4，依赖 T007）→ T014/T015（US5，T014 可并行）→ T016 → T017 → T020 → T021 → T022 → T023。
并行位：T003∥T004；T005∥bounds 常量；T008∥T010∥T011；T014 与 US3 并行（分文件）。

## Parallel Example（US1）

```text
T003 (runtime 红组) ∥ T004 (services 红组/特征化)
→ T005 (agent_split.go) → T006 (runner 映射) → T007 (services 装配)
```

## MVP Scope

T001–T007 + T010（分发+归因+usage 正确）= 可演示增量；US2 安全复验（T008/T009）为 Release 前必做，非可选。

## Implementation Strategy Notes

- `AI_AGENT_SPLIT` 默认 off 贯穿开发与出口验证；**on 态全门绿**才可提议翻默认（另批 human 裁决）。
- 每处"已验证"宣称带指针对（live G1）；patch 脚本失败同批中止；两轮假设即停转表计（本单首个执行样本）。

## 执行状态注记（MN-7③，CODE-REVIEW 第一轮后对账）

- T004/T008 实际文件为 `internal/services/ai/domain_split_test.go`（tasks 原文写 `domain_split_e2e_test.go`，命名偏差在此登记，不另造第二文件）。
- T008 的"agent=marketing"断言按 MJ-1 收窄口径改为 **action_type 封闭映射恢复**（draft 事件无 payload 归因）。
- T011 三个钉名测试已存在且非空洞（fresh scripts per test；原合并测试第二遍 vacuous 已在批 A 说明）。
- T012 两轮均 FAIL-on-misroute 如实记录（非通过性任务勾选依赖结果——任务本身"跑门并记录"已完成）。
- T014 未做（收口批，human 决定是否发 v1.4.0 归因载体）；T015 的 S9 最终 head 复跑并入 T017 收口工件；T017/T020 待最终 head 复验与 delta re-review 结论后勾选；T021–T023 未开始。
