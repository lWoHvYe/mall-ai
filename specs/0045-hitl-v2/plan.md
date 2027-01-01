# Implementation Plan: 模型驱动 HITL interrupt/checkpoint（AI-HITL-V2-01）

**Branch**: `0045-hitl-v2` | **Date**: 2027-01-01 | **Spec**: [spec.md](./spec.md)

**Note**: `/speckit-plan` 产物；裁决 R1–R6 直接来自 spec 裁决表（human D4 B/A/A/A/A），无开放项。

## Summary

把 admin campaign HITL 的 Start 审核从手写确定性 `draftReviewAgent` 升级为**模型驱动审核运行**（R1=B：独立、无聊天 turn 归属的产品装配 ChatModelAgent 运行，护栏链挂载）：模型经 `request_admin_review` 工具产生真实 interrupt 与完整 agent 态 checkpoint；Resume 输出**抑制**、仅作状态终结（R2=A）；Abort 定死不直接 resume（R3=A，既有 Check 重试门原样）；旁路 meta 为唯一权威，resume 前双权威交叉校验 fail-closed（R4=A）；聊天 turn 终态语义零变化（R5=A）。外部 Start/Check/Resume/Abort 契约与 C-A 零改动；C-B interrupt 从保留词汇转真实产生（additive，minor tag 本会话自携）。

## Technical Context

**Language/Version**: Go 1.27.5（本仓 dev-env 单入口）
**Primary Dependencies**: Eino v0.9.24（`adk.Runner`/`tool.Interrupt`/`tool.GetInterruptState`——均为既有依赖，AI-7 零新增栈）、`contracts/ai`（cb additive）、Redis（既有 `ai:hitl:*` 键面 + CheckpointStore）
**Storage**: Redis（checkpoint `ai:hitl:cp:*`、meta `ai:hitl:meta:*`、owner `ai:hitl:owner:*`，TTL 30m 不变；checkpoint 值从 payload 级升为完整 agent 态 → 新增**硬体积上限**断言，数值见 research R-5）
**Testing**: go test + 真 Redis(6380 既有容器纪律) seam ×2 + `-race`；red-first；fakeendpoint 脚本模型；装配哨兵走产品构造路径（§10.27）
**Target Platform**: mall-ai gRPC 服务（admin 面）；无前端改动
**Project Type**: web-service（多仓单仓执行）
**Performance Goals**: Start 新增一次模型运行：MaxIterations=8、单审核运行 wall-clock 上限 **60s**（plan 定死，改值回 plan）、每调用沿用 provider TimeoutSec；deadline 命中=fault 类 fail-closed+计数；入站 gRPC deadline 悬挂面=data-model V12 观察行。不做极值优化；时延门沿用护栏面口径，本单不改 Q1 基线。
**Constraints**: AI-1 审批面 fail-**closed**（与护栏检测器 fail-open 语义分列）；AI-2 写边界不因 resume 松动；AI-3 权威只信服务端 meta；Eino 类型不出 runtime 边界；C-A diff 恒空；C-B additive-only
**Scale/Scope**: 单特性：runtime 审核运行驱动 + services 状态机接线 + C-B 契约文档/场景 + 回归族

## Constitution Check

*GATE: pass before Phase 0；post-design re-check。*

| Principle | Gate 结果 | 说明 |
|---|---|---|
| AI-1 失败安全 | PASS（设计级） | 审批/校验路径全部 fail-closed；护栏检测器 fail-open 语义不外溢到本单权威校验面（research R-7 边界表） |
| AI-2 写边界 | PASS | resume 续跑工具面=admin allowlist+动作 gate；无任何新写 RPC/工具；promotion 写入仍 BFF→服务 |
| AI-3 身份/权威服务端 | PASS | owner/subject 服务端注入沿用；checkpoint 载荷明文定义为不可信（R4），meta 旁路权威+双校验 |
| AI-4 兼容/回滚 | PASS | 外部契约零变化；回滚面=代码回退（无数据双写）；checkpoint 值形态换代在 TTL=30m 内自然清零，升级期在途 checkpoint 处置按悬崖口径披露（research R-8） |
| AI-7 依赖纪律 | PASS | 零新增模块；全部 API 为 eino v0.9.24 既有导出（本地 module cache 核对） |
| AI-5 状态悬崖纪律 | PASS（触界单） | checkpoint 值形态换代=Redis 状态悬崖：version 标前置 fail-closed（D-8 修正口径）、不做长期双读、TTL 30m 自然清零披露；docs/configuration.md 键面/值形态披露行由 T028 认领 |
| AI-6 契约修订发布 | PASS | C-B 语义变更按 additive minor `contracts/ai/v1.3.0` tag 发布 + 受影响集成重测（api-check/conformance/新重放测试）；消费端零必须跟进声明入 BINDING |
| AI-8 行为证据 | PASS（义务登记） | 模型审核运行属行为面：UAT E2E 脚本化模型 + 真 Redis seam ×2 + race + 矩阵/场景入库；live N/A 如实；无静态材料冒充 |

**Gate**: 无违规，进入 Phase 0/1。Post-design 复查见文末（无漂移）。

## Project Structure

### Documentation (this feature)

```text
specs/0045-hitl-v2/
├── plan.md              # 本文件
├── research.md          # Phase 0：eino resume/interrupt API 事实、审核工具契约、体积上限、悬崖口径、fail-closed 边界表
├── data-model.md        # Phase 1：HITL 状态机 + checkpoint/meta 权威模型 + 校验矩阵
├── contracts/           # Phase 1：cb-interrupt.md（interrupt 事件 schema 定义 + wire-mapping 改述 + 场景义务）
├── quickstart.md        # Phase 1：验证指南（UAT E2E 三负例 + 双权威对抗 + 装配哨兵命令）
└── tasks.md             # /speckit-tasks 产物（下一步）
```

### Source Code (repository root)

```text
internal/ai/runtime/
├── adk_hitl.go                  # 重写：draftReviewAgent 删除；ReviewFlow（Start/Resume 驱动，中性选项入、错误出）
├── review_tool.go               # 新增：request_admin_review 工具（tool.Interrupt / GetInterruptState 双面；Eino 不出边界）
├── handlers_guardrails.go       # 复用不改动（审核运行经 cfg.Guardrails 单点挂载）
├── contract/                    # 新增载体：WithReviewBinding(ctx, checkpointID, draftHash)（中性，审计/工具绑定用）
└── adk_agent.go                 # 复用：newAgentWithModel 单点装配（审核运行同 seam）

internal/services/ai/
├── adk_hitl.go                  # Start/Resume 接线改走 ReviewFlow（产品装配）；体积上限/校验拒绝错误映射；Check/Abort 语义不动
├── review_assembly.go           # 新增：审核运行装配（buildReviewFlow：provider+admin tools+Guardrails+Logger；§10.27 哨兵锚点）
└── event_payload.go             # 不改（summary 信任面已闭）

contracts/ai/cb/
├── events.schema.json           # 仅改述 chat 分支（撤销 placeholder、保留 x-reserved=聊天流禁发；结构不动）
├── wire-mapping.md              # "阶段 2 不产生"→"审核运行产生；聊天流不产生"
├── review/                      # 新增独立工件目录：interrupt-event.schema.json + interrupt-review-run.yaml（载体裁决）；scenarios/ 顶层与 loader 不动
├── BINDING.md
└── BINDING.md                   # minor tag 行 + 消费端影响声明（gin 零必须跟进）

internal/platform/metrics/       # 新增 2 族：review-runs outcome / validation-rejections kind
specs/0040-ai-runtime-v2/matrix.md # C3 行改写（R2 实际面）+ 模型驱动审核运行行
docs/ + specs/ + open-work        # 状态行、§10.27 观察项处置（R FR-012 实测结论）、AI-HV 族 Release 合并
```

**Test placement**: 红测试入 `internal/ai/runtime/review_flow_test.go`（新）、`internal/services/ai/hitl_v2_flow_test.go`（新，真 Redis）、既有 adk_hitl 测试族迁移改写（确定性 agent 用例随删除而退役，携带矩阵/注记义务）。

## Decisions（要点，全文 research.md）

1. **D-1 审核运行构造**：services `buildReviewFlow` → runtime `NewReviewFlow(cfg ReviewConfig)` → 内部 `newAgentWithModel`（Guardrails.Enabled 单点挂载链，Admin surface）。工具面 = admin allowlist + `request_admin_review`。
2. **D-2 interrupt 机制**：`request_admin_review.InvokableRun` 首次调用返回 `tool.Interrupt(ctx, info)`（info=**原语 map[string]string**，仅 checkpointID/draftHash 引用，无草案正文，无注册类型）；resume 重放经 `tool.GetInterruptState` 识别"曾被中断"→ 返回确定性"审核已确认，结束"文本。无状态分支、无新栈、info 用原语 map 不新增注册类型（research R-1/MJ-04）；`GetInterruptState` 分支的本仓首个实证位=T003。
3. **D-3 resume 抑制**：ResumeReview 驱动仅消费迭代器至终态；输出文本不转发任何 sink、不建 action/draft 事件、不写聊天历史（结构上无通道 + 断言钉死）。
4. **D-4 双权威校验**：现状 `validateDraftCheckpoint`（hash/owner/绑定字段）保留并**追加**：resume 前对 checkpoint 体积上限、结构完好（adk 解码成功）与 meta.state 机位联合校验；拒绝=独立 metric kind + 不执行不写态。
5. **D-5 体积上限**：`ai.hitl.checkpoint.max_bytes` 代码常量（默认 **65536**，依据：admin 消息态典型 <12KB×5 安全余量，research R-5 实测脚本入证据），超限拒写/拒恢复均 fail-closed。
6. **D-6 interrupt 事件面**：审核运行 iterator 的 `Action.Interrupted` 即"真实产生"锚点；services 记结构化 slog + `interrupt_events` counter + C-B 场景文件（形状=场景化 AgentEvent 映射，非 SSE 聊天事件）。聊天 SSE 永不出现 interrupt（R5；场景负例）。
7. **D-7 fail-open 边界表**：护栏检测器=放行+告警（0044 语义）；本单校验器=fail-closed；两者互不外溢（data-model 表）。
8. **D-8 升级悬崖（MJ-02 归因修正）**：**主判=`meta.review_version` 前置校验**（缺失/≠v2→fail-closed）；checkpoint 序列化实为 `serialization.InternalSerializer`（sonic JSON+类型注册表，非 gob），对旧值可能宽容部分解码——解码/结构校验仅作**纵深**，不承担主判。旧形态 TTL 30m 内自然清零；披露入 Release record（AI-4/AI-5）。

## Risk & Rollback

- **风险**：模型不调审核工具直接完成（fail-closed，US1#2）；action claim 后无 checkpoint 的悬挂（现状同形，FAILED 无态可查→观察项，tasks 记负例断言"悬挂 action 不产生可恢复 checkpoint"）；resume 续跑越界工具尝试（gate 拦截面用例）。
- **回滚**：代码回退即可（外部契约与键面未变）；无数据迁移、无 feature flag 新增（审核运行随 admin agent provider 配置存在）。

## Phase 0/1 Outputs

见 [research.md](./research.md)、[data-model.md](./data-model.md)、[contracts/cb-interrupt.md](./contracts/cb-interrupt.md)、[quickstart.md](./quickstart.md)。

**Post-design Constitution re-check**: 全部 gate 维持 PASS；D-2/D-3 未引入写面/新栈；D-6 未触碰聊天事件契约；无 NEEDS CLARIFICATION 残留。
