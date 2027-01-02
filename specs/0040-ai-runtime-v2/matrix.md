# AI Runtime v2 能力矩阵 v0（SPEC-0040 / `AI-RUNTIME-V2-01`）

> **证据交付物**（不是 canonical 行为 Spec；行为权威见 `specs/README.md` / `specs/0040-ai-runtime-v2/spec.md` 及既有 canonical）。
> **日期**：2027-01-01。**Owner**：lead。**触发节奏**：每阶段出口 + 季度升级评估（见提案 §5-3）。
> **结论图例**：`已验证` 必须有最后 live 验证日期且在有效窗口内；本阶段无 live 证据（§12-4 A），故本地测试结论只能记 `支持未验证（本地测试通过）`；`支持未用` 表示本阶段未接入；`不支持需自研` 表示上游无该能力且需本仓实现。
> **Last live verification date**：全部为 **N/A（live 未运行；§12-4 A known limitation）**。过期/未跑格子不得计为已验证。

| 能力 | 消息路径 | 结论（2027-01-01） | Last live verification date | Owner | Trigger cadence | 阶段 1 本地证据 / 说明 |
|---|---|---|---|---|---|---|
| ADK ChatModelAgent 工具循环（ChatModel.WithTools 调用时 option） | `schema.Message` | 支持未验证（本地测试通过） | N/A（live 未运行） | lead | 阶段出口 + 季度 | `TestGoldenAssistantTurns` 9/9；`TestDeepSeekAdapterToolOptionContract`（fake OpenAI server）；`TestMockModelReadsCallTimeTools` |
| 流 chunk 归一化：累计/增量内容、并行/乱序/跳号 tool_calls、args 合并 | `schema.Message` | 支持未验证（本地测试通过） | N/A | lead | 阶段出口 + 季度 | `TestConformanceScenarios`：cumulative-content、parallel-tool-calls、out-of-order-index、skipped-index、incremental-args、malformed-args、stream-break |
| 未知工具失败关闭 | `schema.Message` | 支持未验证（本地测试通过） | N/A | lead | 阶段出口 + 季度 | `TestConformanceUnknownTool`（ADK ToolNode / UnknownToolsHandler） |
| MaxIterations 逃逸有界失败 | `schema.Message` | 支持未验证（本地测试通过） | N/A | lead | 阶段出口 + 季度 | `TestConformanceMaxIterations`（MaxIterations=2，已知工具循环） |
| interrupt / checkpoint / resume（模型驱动审核运行；SPEC-0045 换代，确定性 review agent 已退役） | `schema.Message` | 支持未验证（本地测试通过；**验证面=R2 实际面**：interrupt 产生、checkpoint 持久化/恢复、resume 状态终结与输出抑制；模型审核判断质量与 live provider 不在宣称内） | N/A（live 未运行；§12-4 A） | lead | 阶段出口 + 季度 | runtime `TestReviewFlow*`（含 GetInterruptState 重放首个本仓实证）；services `TestReviewAssemblySentinel`（产品装配+单挂）、`TestHitlV2ResumeSuppression`（四观察点）、`TestReplayCounterIdempotence`（重放不重复计数，实测 delta=0）、`TestHitlV2AbortSemantics`/`TestHitlV2AdversarialRows`/`TestHitlV2DuplicateConfirmConvergence`（真 Redis 6380）；旧确定性用例覆盖义务已同 commit 迁移（T017 注记在 adk_hitl_test.go） |
| `AgenticMessage` 内容块/事件路径 | `AgenticMessage` | 支持未用（阶段 1 未接入） | N/A | lead | 阶段出口 + 季度 | 阶段 1 保持 `schema.Message` 路径；v0.9 两路径并存；后续阶段评估 |
| v0.8 callback → Middleware / `AgentMiddleware` 迁移面 | `schema.Message` | 支持未用（阶段 1 未使用这些扩展） | N/A | lead | 阶段出口 + 季度 | 破坏面已记录；阶段 1 代码不依赖 callback/AgentMiddleware；后续引入 middleware 时再验证 |
| `WrapModel`/checkpoint/resume 工具列表继承 | `schema.Message` | 支持未验证（风险已列） | N/A | lead | 阶段出口 + 季度 | 提案已列 v0.9 破坏面（`WrapModel.WithTools` 不被 checkpoint/resume 继承）；阶段 1 保持现有 `toolAwareModel` 包装与确定性 checkpoint；需后续阶段性验证 |
| eino-ext/openai ChatModel（OpenAI-compatible 端点） | `schema.Message` | 支持未验证（上游版本错配，策略 A） | N/A | lead | 阶段出口 + 季度 | eino-ext/openai v0.1.13 + eino v0.9.24 经 MVS；fake OpenAI 测试（构造、Generate、`model.WithTools`/tool_calls、Stream、provider error）通过；real provider live 未跑（§12-4 A） |
| 多 agent / agent-as-tool / DeepAgents | `schema.Message` / `AgenticMessage` | 支持未用（阶段 5） | N/A | lead | 阶段 5 出口 + 季度 | 阶段 1 未启用；生产启用另受 ADR-0003 证据门约束 |
| RAG 管线（Eino loader/splitter/indexer/retriever） | N/A（管线组件） | 未在阶段 1 评估（阶段 6） | N/A | lead | 阶段 6 | 按 §12-5 批准“做”，排期阶段 6 `AI-RAG-PIPELINE-01`；阶段 1 不改 RAG 行为/alias |
| C-B v2 事件契约产出（真流式、delta 同源、非聚合首包） | SSE/`schema.Message` | 支持未验证（本地测试通过） | N/A（live 未运行；§12-4 A） | lead | 阶段出口 + 季度 | `TestV2SingleToolRoundtrip`/`TestV2ParallelToolCalls`/`TestV2DraftEventBeforeAnswer`/`TestV2ErrorTerminalNoDone`/`TestV2ToolResultSummaryRedaction`；真实 Redis 114/0/0×2；Q1 出口实测入 SPEC-0041 表 |
| v2 事件 usage 归因 + done 时序（usage-before-done） | `schema.Message` | 支持未验证（本地测试通过） | N/A | lead | 阶段出口 + 季度 | `TestV2SingleToolRoundtrip`（cost 同源）+ `TestCbScenariosProviderCDC`（usage-before-done 不变量） |
| 并行 tool_calls 解锁（ExecuteSequentially=false） | `schema.Message` | 支持未验证（本地测试通过） | N/A | lead | 阶段出口 + 季度 | `TestC4ParallelTimingConvention`（红先行顺序 503ms→绿）、`TestC4TurnDeadlineWinsOverToolBudget`、`TestV2TwoActionsConcurrentInterleave`(-race)；对应 SPEC-0041 US3/C4 |
| 默认 mock 场景引擎（内嵌 mockdata 三形态、确定性） | `schema.Message` | 支持未验证（本地测试通过） | N/A | lead | 阶段出口 + 季度 | `TestMockShape{DirectAnswer,SingleToolRoundtrip,ParallelToolCalls}`/`TestMockDeterminism`/`TestMockCartDraftShape`/`TestGoldenAssistantTurns` 9/9；harness 注入路径与生产默认路径分离（`TestProductionMockEngineBoundaries`） |
| AgentAsTool 域子 agent（adk.NewAgentTool + ToolsConfig.EmitInternalEvents；SPEC-0046 拆分拓扑） | `schema.Message`（归因经 Extra 中性化，出界即 contract） | 支持未验证（本地测试通过；**验证面=实际面**：子事件外发/归因枚举化/单跳重路由/跨边界 sink/边界动作过滤=框架源码实证+脚本模型用例；子工具选择质量=出口 eval 门实测；live N/A §12-4 A） | N/A（live 未运行） | lead | 阶段出口 + 季度 | runtime `TestSplitAttribution`/`TestMisrouteRerouteOnce`/`TestNoRerouteWhenDraftEmitted`/`TestSubWallClockFallbackDone`/`TestSubBoundsEnforced`（合并旧 vacuous `TestRerouteOnceAndDraftGuard` 已删，round-2 MN-a）；services `TestDomainAssemblySentinel`（**entry 侧重入 framing 经 wire 证据；子侧单点构造论证 + admin 草案跨边界用例旁证**，MN-6 修正）/`TestSplitDraftCrossBoundary`（S1）/`TestSplitOffEquivalence`（回退轨①）；**框架漂移预警锚**：域协议/归因依赖 event 通道与 ctx 值传递——若未来版本隔离子 ctx 或改事件字段，S1/归因用例转红即暴露（research R-4③），届时本行降级重评 |
| v0.9 Handlers 扩展面（ChatModelAgentMiddleware：BeforeModelRewriteState/WrapModel/Wrap*ToolCall；deprecated Middlewares 零使用） | `schema.Message` | 支持未验证（本地测试通过） | N/A | lead | 阶段出口 + 季度 | SPEC-0044 guardrails 全链（input/output/gate handlers 挂载 + 链序行为测试 + `TestNormalizeParity` 与构造包装逐帧相等） |
| WrapModel×工具列表 checkpoint/resume 继承面（§12 破坏面 #2 定稿） | `schema.Message` | 已定稿：框架按调用重绑工具列表（options），包装层本地 tool 状态**不继承亦不可依赖**；工具权威=ToolsConfig+`BeforeModelRewriteState.ToolInfos` | N/A（用例为本地 ADK，非 live） | lead | 阶段 4 前复验一次 | `TestCheckpointToolInheritance` 双形态（构造丢弃式 wrapper / Handlers 链）均断言 per-call 重绑；**并含真 checkpoint 写→Resume 往返用例 `TestCheckpointResumeToolSurface`（护栏链挂载下中断落盘、恢复后重执行与逐调用工具面断言）**；本仓设计不触该破坏面 |

| 会话 scope 键族（服务端派生、16 窗 LRU、by-sid/smap 共命运、旧键零跨读） | N/A（存储层） | 支持未验证（本地/真 Redis 通过） | N/A | lead | 阶段出口 + 季度 | SPEC-0043 T016：真 Redis seam 162 PASS/0 FAIL ×2 + race；`TestScopeLRUBound`/`TestCutoverOldKeyVoid`/`TestScopeRollbackSymmetry`/`TestScopePerfBaseline`（Append/Load p95 ≤1.8ms，SCOPE-EXIT.json） |
| interrupt 事件（SPEC-0045 兑现：审核运行观测面真实产生；聊天 SSE 恒不产生） | provider 观测面工件/`schema.Message` | 支持未验证（本地测试通过；**聊天面产生=禁止且已负例守卫**，审核面产生=真实产生并场景可重放） | N/A | lead | 阶段出口 + 季度 | `contracts/ai/cb/review/{interrupt-event.schema.json,interrupt-review-run.yaml}`（tag `contracts/ai/v1.3.0`）；`TestHitlV2ReviewScenarioReplay`（重放+schema 校验）、`TestHitlV2InterruptObservability`（审计引用面、不落草案正文）、`TestV2InterruptNeverEmitted` + `cb-interrupt-reserved-negative`（聊天流零 interrupt，R5 改述版） |

## v0.8 / v0.9 破坏面清单（v0）

1. **v0.8**：AgentEvent callback → Middleware 不兼容；`AgentMiddleware` 标为 deprecated（将被移除）。阶段 1 的 `runtime` 当前不依赖 AgentMiddleware/callback 钩子；后续阶段使用 middleware 时必须按新接口接入。
2. **v0.9**：`WrapModel`（或在模型包装层修改工具列表）不被 checkpoint/resume 继承；当前 `toolAwareModel.WithTools` 属此风险面，阶段 1 保持现有行为并在后续 checkpoint 相关阶段（4）复验。→ **2027-01-01 SPEC-0044 提前定稿**：v0.9.24 实测框架在每次模型调用经 options 重绑工具集，包装层本地列表状态不进入调用面（双形态用例 `TestCheckpointToolInheritance`）；本仓护栏与归一化 handler 均不改工具列表，工具面唯一权威 = ToolsConfig + BeforeModelRewriteState.ToolInfos。阶段 4 前置复验缩减为：真 HITL resume 事件面（draft payload 语义）行为回归；工具面已由 `TestCheckpointResumeToolSurface`（真 checkpoint 写→Resume）锚定。
3. **v0.9**：`schema.Message` 与 `schema.AgenticMessage` 双路径并存；ADK 泛型消息类型仅允许二者；阶段 1 仅走 `schema.Message` 路径，`AgenticMessage` 留待后续能力评估。
4. **v0.9**：ChatModelAgent 通过调用时 `model.WithTools(...)` 传工具（不再只靠 `ChatModel.WithTools` 方法）；已修复 mockModel 读取调用时 option；eino-ext v0.1.13 通过 MVS 支持该 option（fake OpenAI 测试覆盖）。
5. **eino-ext 版本错配**：上游最新 `components/model/openai v0.1.13` / `libs/acl/openai v0.1.17` 及 main 仍 pin `eino v0.7.13`；按 human 策略 A 用 Go MVS 组合，风险/停止条件见 research §3。
6. **阶段 1 未做 live/真实模型验证**：fixture replay 由 human clarify C 明确豁免；live 证据按 §12-4 A 为 known limitation；不得把本地 conformance 结果表述为生产/框架 live 已验证。
