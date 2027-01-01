# Research: AI-HITL-V2-01（SPEC-0045）

**Date**: 2027-01-01 · 全部 NEEDS CLARIFICATION 已在 spec 裁决表消解；本文档记录技术事实与取舍。

## R-1 eino v0.9.24 interrupt/resume 事实（本地 module cache 核对，非推测）

- **Decision**: 用 `tool.Interrupt(ctx, info)` / `tool.StatefulInterrupt(ctx, info, state)` + `tool.GetInterruptState[T](ctx)(wasInterrupted, hasState, state)` 实现审核工具的"首跑挂起 / resume 重放终结"双面；驱动面用 `adk.NewRunner(RunnerConfig{Agent, CheckPointStore})` 的 `Run(WithCheckPointID)` 与 `Resume(ctx, id)`。
- **Evidence（MJ-04/MN-08 分层如实）**：
  - 框架事实（module cache 源码）：`components/tool/interrupt.go` — `Interrupt`(L44)、`StatefulInterrupt`(L71)、`CompositeInterrupt`(L100)、`GetInterruptState[T]`(L150)；`adk/interrupt.go` — `ResumeInfo`(L33)；消息态序列化走 compose 默认 `serialization.InternalSerializer`（sonic JSON）。**实现期实证补记（T003）**：checkpoint 落盘时 interrupt payload 走 **gob interface 编码**——未注册的 `map[string]string` 直接失败落盘（"gob: type not registered for interface"），故 info 定死为 **JSON 原语字符串**（gob 原生可编码，零注册面），比 MJ-04 的"原语 map"更严。
  - 本仓实证（0044）：`TestCheckpointResumeToolSurface` 证明中断落盘→Resume→工具**被重放执行**、模型恢复、逐调用工具面框架重绑——但该用例工具用**调用计数**分支，未使用 `GetInterruptState`。
  - 因此 D-2 的 `GetInterruptState(wasInterrupted)` 重放识别在**本仓的首个实证位=T003 `TestReviewFlowResumeReplayDeterministic`**（红先行），此前不得称"已实证"。
  - **info 形态纪律（MJ-04）**：interrupt `info` 使用**原语容器**（`map[string]string`），不自定义结构体类型，规避类型注册表（GenericRegister）注册/双注册面（0044 metrics 双注册同类事故教训）。
- **Rationale**: 框架原生面即满足 R1/R2，无需自研状态机；重放语义使 resume 分支确定性可测。
- **Alternatives**: (a) 自定义 Agent 像 draftReviewAgent 一样手写 Run/Resume——即被本单删除的确定性形态，否；(b) CompositeInterrupt——无子图中断聚合需求，否。

## R-2 审核运行装配（§10.27 教训直接约束）

- **Decision**: `runtime.NewReviewFlow(ReviewConfig{Provider, Tools, Guardrails, Admin:true, Logger, MaxIterations, Instruction, CheckpointStore})` 内部经 `newAgentWithModel` 既有单点装配构造（护栏链由 cfg.Guardrails 自动挂载，不双挂）；services 侧唯一入口 `buildReviewFlow(d Deps, provider)` 复用 NewService 同款 Deps（Guardrails/Logger 贯通）。
- **Rationale**: BL-01 根因是"另一条构造路径没吃配置"；本单从设计上只有一条装配路径，且哨兵测试走它。
- **Alternatives**: 独立构造函数——制造第二装配面，否。

## R-3 request_admin_review 工具契约

- **Decision**: 工具名 `request_admin_review`；参数 schema 仅 `reason`（枚举字符串：`policy|pricing|identity|other`）+ `summary_ref`（草案 hash 前缀引用，可选）；首跑返回 `StatefulInterrupt(ctx, info{checkpointID, draftHash, reason}, state{})`——info 只携带**引用与理由码**，草案正文不进 interrupt 事件面（§5-2 脱敏口径同构）；resume 重放分支返回固定文本 `REVIEW_CONFIRMED`（确定性，模型据此收尾）。
- **Rationale**: 参数面收窄防注入面扩大；info 无正文避免 checkpoint/meta 双份草案（草案原文已在 meta 绑定的 action payload/Start 响应中，权威不变）。
- **Alternatives**: 让模型传整份草案进 info——重复数据+敏感度上升，否。

## R-4 admin 面工具集与 gate

- **Decision**: 审核运行工具 = admin allowlist（`sales_summary/refund_summary/low_stock/draft_campaign/preview_campaign/search_knowledge` 现状集）+ `request_admin_review`；`request_admin_review` 加入 SurfaceAdmin 表（读/挂起语义，非写）。Resume 重放与续跑全程过动作 gate（护栏链同源，无豁免分支）。
- **Rationale**: AI-2/AI-3；gate 表是代码策略面（0044 Q3=a），新增一行是唯一改动。
- **Alternatives**: 审核运行不带工具（纯文本判断）——模型无法挂起（interrupt 必须由工具产生），否。

## R-5 checkpoint 体积上限

- **Decision**: 代码常量 `reviewCheckpointMaxBytes = 65536`；超限 fail-closed（Start 拒写→错误映射 Unavailable；Resume 拒恢复→Unavailable 类（services 错误面统一"resume campaign draft checkpoint state"分类，kind=oversize 计数；NEW-02 对齐实现）），独立 metric kind=`oversize`。
- **Rationale（预估+复测门，MN-02/MN-06 修正）**: 预估值——现草案 action payload <4KB（turn action 存储同值），审核运行消息态=instruction+≤8 轮工具消息，预估 checkpoint JSON 约 6-12KB；64KB≈5× 安全余量。**T009 复测门**：证据脚本对**两类终局**（interrupted 挂起点宽度 / completed_without_interrupt 长终答宽度）实测入证据；若 interrupted 类 >32KB 或 completed 类常态超界 → 回 plan 修数值（不许实现期私改）。
- **Alternatives**: 不设上限——提案 §10.2 点名"体积/敏感度评估"欠账，否。

## R-6 interrupt 事件面（阶段 2 Q4 兑现形态）

- **Decision**: "真实产生"= 审核运行 iterator 的 `Action.Interrupted` 事件被 services 结构化记录（slog 事件行 type=interrupt + counter `mall_ai_hitl_interrupt_events_total`），C-B 场景工件按 **contracts/cb-interrupt.md 载体裁决**入库：`cb/review/interrupt-event.schema.json` + `cb/review/interrupt-review-run.yaml`（**独立封闭对象，无 turn_id，不入聊天 envelope**），由 provider 侧 `TestHitlV2ReviewScenarioReplay` 执行重放；聊天 envelope 与 frozen set（count==7）零触碰。聊天 SSE 事件流**永不**出现 interrupt（R5/US5#3 负例 + 既有 `TestV2InterruptNeverEmitted` 保留并扩言）。
- **Rationale**: 兑现"词汇→产生"而不把审核面事件混入聊天协议；消费者（gin 现策略=已知类型不转发/warn/不断流）零必须跟进，BFF 不动成立。
- **Alternatives**: 把 interrupt 塞进聊天 turn 事件——违反 R1/R5，直接改变 done/error 终态语义面，否。

## R-7 fail-closed / fail-open 边界表

- **Decision**: 护栏检测器（GD-IN/OUT 规则引擎）= fail-open（0044 Q2=a 语义不变）；HITL 权威校验（hash/owner/体积/结构/版本/state 机位）= fail-closed（AI-1 审批面）。两域交叠点唯一：审核运行内的规则检测照常 fail-open，但其产出的**状态推进**全部 fail-closed。
- **Rationale**: 防止"检测器坏了→审批被放行"类越权路径；表入 data-model 供测试对照。

## R-8 升级悬崖与在途处置

- **Decision（MJ-02 归因修正）**：悬崖**主判=`meta.review_version` 前置校验**（旧 meta 无此标→拒恢复，Conflict 类）；checkpoint 走 `serialization.InternalSerializer`（sonic JSON+类型注册表），旧 payload 值对新结构**可能宽容部分成功**，故解码/结构校验只作纵深不作机制保证。综合=等价"过期不存在"语义，30m TTL 自然清零；Release record 披露（AI-4/AI-5）。
- **Alternatives**: 双格式兼容读——留永久兼容面，违背"彻底重构不补丁历史"（human 长期指示），否。

## R-9 resume 重放计数非幂等（FR-012 观察项处置）

- **Decision**: 本单实测：`TestReplayCounterIdempotence`（真 ADK + gate）量化 resume 重放对 denied/命中计数与采样审计的影响，结论二选一并回写 open-work（"维持观察"或"turn/checkpoint 级去重"）。预期：interrupt 重放会再计一次 gate 相关命中；若实测>0 则**维持观察 + 文档化**（审批事件权威在 meta 状态机而非计数，无资损面），不做热路径状态膨胀去重。
- **Rationale**: §10.27 移交项闭环，不口头了事。

## R-10 测试基建事实

- `fakeendpoint`/`scenario` 已支持 tool-call/finish/usage 脚本（0041/0044 族）；`memCheckPointStore` 可复用；真 Redis 6380 容器复用纪律与唯一键清理沿用 START.md。
- 既有 `TestDraftReviewAgentInterruptsAndResumes`/`TestResumeReviewCheckpointIncompatibleFailsClosed` 随确定性 agent 删除**迁移改写**为 ReviewFlow 形态（不得简单删净——覆盖义务转移记录在 tasks）。

## 遗留 NEEDS CLARIFICATION

无。
