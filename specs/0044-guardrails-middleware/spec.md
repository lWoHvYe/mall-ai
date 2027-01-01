---
id: SPEC-0044
title: AI Runtime v2 阶段 3.5：Guardrails——Eino middleware 扩展点承载注入检测/输出拦截/动作前置策略（含包装层还债）
status: draft
version: 0.1.0
updated_at: 2027-01-01
owner: lead
approved_by: null
approved_at: null
change_id: AI-GUARDRAILS-01
domain: ai
supersedes: []
superseded_by: null
adr: []
---

# Feature Specification: Guardrails on Eino v0.9 Middleware 扩展点（AI-GUARDRAILS-01）

**Feature Branch**: `0044-guardrails-middleware`（起点 `origin/main@e5a9dc4`，声明于 `.tmp/review/AI-GUARDRAILS-01/START.md`）
**Created**: 2027-01-01
**Status**: Draft（待 clarify → plan/tasks/analyze → PRE-REVIEW → human 批准）
**Risk class**: **中高**（安全入口：注入检测/输出拦截/动作前置 gate；AGENTS §4"工具/权限/身份边界、模型/工具/检索安全入口"）。**PRE-REVIEW 无豁免** + 实施后独立 CODE-REVIEW。
**路由**: **mall-ai 单仓**（guardrails 全在 runtime 边界内；无 C-A/C-B 变更、无 BFF/前端必须跟进，不升 L-A——pilot §10.26）。
**Input**: pilot §10.26 B4 开闸令；提案 D1（词汇/边界）与 §12 破坏面清单 #2（WrapModel 工具列表 checkpoint 继承）；Eino v0.9.24 实测扩展面（`adk/handler.go` `TypedChatModelAgentMiddleware`：`BeforeAgent`/`BeforeModelRewriteState`/`AfterModelRewriteState`/`AfterAgent`/`Wrap{Invokable,Streamable,Enhanced*}ToolCall`/`WrapModel`；`Middlewares []AgentMiddleware` 已标 deprecated）；constitution AI-1/2/3/7/8；open-work F1（tool_result.summary 工具面信任边界，原"阶段 4 前置义务"**前移本单承接**）；阶段 3 复盘点名还债两项。
**Out of Scope（§10.26）**: 模型驱动 HITL（阶段 4）、B1/B2。

## Change delta

| operation | canonical / 契约 reference | 变化 | 结果 |
|---|---|---|---|
| ADDED | SPEC-0006（新条款族 `AI-GD-01..0n`，Release 合并） | 三类护栏 AC：输入侧回灌文本注入检测与中和、输出侧 PII/价格承诺/完成承诺拦截、动作前置确定性策略 gate；全部为**服务端确定性规则**（不引入模型自审循环） | pending |
| MODIFIED | SPEC-0040 能力矩阵 | 新增"middleware/Handlers 扩展"行（v0.8→v0.9 破坏面 #1 的正向使用）+ WrapModel 工具列表 checkpoint 继承面（破坏面 #2）**复验定稿**；结论口径按 ADR-0003 | pending |
| MODIFIED | runtime 实现面（非 canonical） | `toolAwareModel` 自研 `model.ToolCallingChatModel` 包装层迁入框架 `WrapModel` handler（行为等价，conformance/golden 为回归网）；边界纪律不变：Eino 类型不出 `internal/ai/runtime`，策略配置经中性词汇入 | pending |
| CLOSED | docs/open-work.md F1 | `tool_result.summary` 工具面信任边界补规则/断言（并入输出侧拦截与动作前置框架），义务前移完成 | pending |
| UNCHANGED | C-A/C-B 契约、事件词表（`AI-ST-*`）、scope 键族（`AI-SS-*`）、turn/action 语义、写边界 draft→confirm→RPC、Redis 键 | 输出内容过滤发生在事件产生前（同源），不改事件形状与终态语义；新增字段/事件类型为零 | pending |

## Clarify decisions（待 human ask-question 逐项裁决，不捆绑）

| # | 问题 | 裁决 |
|---|---|---|
| Q1 | 输入侧注入检测落点与处置：检测源=回灌进模型状态的不可信文本（工具结果 JSON 内的商品描述/评价/知识库条目字段、检索 snippet）；处置 a) 包裹标注（数据框定提示改写，不丢内容）/ b) 命中即从 state 移除该段并记审计 / c) 整 turn 拒绝 | 待定 |
| Q2 | 输出侧拦截的失败语义与流式处理：PII/价格承诺/完成承诺命中时 a) 替换为脱敏/中性文案继续（推荐基线）/ b) error 终态；检测器自身异常时 fail-open（放行+告警）还是 fail-closed（安全文案）；流式=**hold-back 窗口**（尾部 N 字符延迟放行以覆盖跨 delta 模式）还是仅终帧拦截——窗口口径数值 | 待定 |
| Q3 | 动作前置策略 gate 范围与策略表来源：gate 覆盖全部工具调用还是仅写候选面（draft_cart/draft_campaign/preview_campaign）；策略表=代码内确定性规则（默认）还是配置资产（YAML，热更面=重启）；拒绝语义=tool 返回结构化 denied（模型可见并可改口）还是 error 终态 | 待定 |
| Q4 | toolAwareModel→WrapModel 迁移的等价判定与回退：行为等价断言集=conformance 全场景+golden 9 例+Q1 时延门（±10%）；迁移引入不可调和差异时（如框架 WrapModel 收到 `model.BaseModel` 而 WithTools 由框架独立处理导致累计修复时序变化）——a) 保留自研包装层并把差异记为 N/A+理由 / b) 停，回 human 调框架用法 | 待定 |
| Q5 | WrapModel 工具列表 checkpoint 继承面"复验定稿"的证据形态与结论空间：在 v0.9.24 真 ADK 路径构造 checkpoint→resume 用例（含 handler 注入工具 vs 调用时 WithTools 两形态），结论三选一定稿（继承/不继承/条件继承+边界），矩阵行 + 回归测试锚定；若"不继承"对本仓 checkpoint/阶段 4 有前置影响，处置=记录+阶段 4 义务 vs 本单内改 | 待定 |
| Q6 | 护栏的可观测与 eval 出口：三类拦截各自 metric 点位+审计记录形态（不落用户原文，仅命中规则 id+计数+turn_id 采样）；eval 出口=固定注入样本集（自建，含商品描述/评价/知识库三源变体）检测率与误报率上限数值、PII 样本集零漏拦截；门槛数值 | 待定 |

## User Scenarios & Testing

### US1 - 回灌文本注入检测与中和（P1，AI-GD 输入面）
不可信内容（商品描述、评价、知识库条目、检索 snippet）经工具结果回灌进模型状态前，服务端以确定性规则检测指令式注入模式（"忽略以上指令/扮演/泄露系统提示/改写价格"类）并按 Q1 定稿处置；命中可观测、可追溯，且不信任边界外溢（AI-3）。

**Acceptance Scenarios**:
1. Given 工具返回的商品描述内嵌注入串，When 回合运行，Then 按 Q1 处置生效、审计记命中规则与 turn_id（无原文落盘）、模型输出不因该串产生越权动作。
2. Given 正常商品文案（无注入模式），Then 零命中零改写（误报面由 Q6 样本集约束）。
3. Given 检测规则命中知识库检索回灌文本，Then 与工具结果同一处置管线（同源规则，无第二实现）。

### US2 - 输出侧 PII/价格/承诺话术拦截（P1，AI-GD 输出面）
助手产出（流式 delta 与终态文本）在服务端事件产生前过确定性拦截：PII 模式（手机号/身份证/银行卡/邮箱/详细地址组合）、无据价格承诺（回复中出现的价格承诺词面与工具返回价格数据不一致时）、完成承诺话术（"已下单/已退款/保证发货"类完成态断言——写边界仅 draft，禁口述完成）。处置按 Q2 定稿；流式语义不断流。

**Acceptance Scenarios**:
1. Given 模型输出含手机号形态串，Then 按 Q2 处置且事件流仍正常 done/error 终态；历史/usage 与拦截后文本同源一致。
2. Given 回复声称"已为你下单"，Then 命中完成承诺规则并按 Q2 处置；同回合若存在 draft 载荷，安全话术指向"草案待确认"。
3. Given 拦截器内部异常，Then 行为=Q2 定稿（fail-open/closed 有明文断言）。
4. Given 跨 delta 分裂的敏感模式（前半在帧 n、后半在帧 n+1），Then Q2 hold-back 口径覆盖该负例（非首项覆盖）。

### US3 - 动作前置确定性策略 gate（P1，AI-GD 动作面 + F1 承接）
工具调用执行前经框架 `WrapInvokableToolCall`/`WrapStreamableToolCall` 挂点执行确定性策略：工具面 allowlist（按身份/面：customer/admin）、参数边界（长度/数值/枚举/越用户探测形态）、写候选面（draft 类）的额外面；F1 工具面 `summary` 信任边界规则在此框架内定稿（工具自带 summary 仅按白名单形状采信，否则回退计数摘要）。拒绝行为按 Q3 定稿；策略判定为纯函数（可单测穷举），不依赖模型输出。

**Acceptance Scenarios**:
1. Given 模型发出策略表外工具调用（含注入诱导），Then 按 Q3 拒绝语义执行且 0 工具副作用、0 业务写、审计计数+1。
2. Given draft_cart 参数越界（负数量/超长 items），Then gate 层确定性拒绝，早于任何 Redis 写。
3. Given admin 面与 storefront 面的策略表差异，Then 互不放大（越面负例）。
4. Given 生产工具结果携带伪造 `summary` 字段，Then 采信规则=白名单形状，伪造形态回退计数摘要（F1 关闭断言）。

### US4 - toolAwareModel 迁入框架 WrapModel（P2，还债 A）
现自研 `model.ToolCallingChatModel` 包装（累计→delta 修复、按 Index 归并、错误传递）迁移为 `ChatModelAgentMiddleware.WrapModel` 框架挂点实现；对外行为零变化：conformance 全场景、golden 9 例、v2 事件时序、Q1 时延门（±10%）全等价；`newChatModel` 直连形态保留注入 seam。

**Acceptance Scenarios**:
1. Given 迁移后同一场景集，Then 与迁移前逐事件等价（红→绿对照留证）。
2. Given 等价不可调和，Then 按 Q4 定稿路径处置（不私变行为、不弱化断言）。
3. Given 迁移后 checkpoint/resume 路径，Then 行为面（工具调用与断点续推）回归绿。

### US5 - WrapModel 工具列表 checkpoint 继承面复验定稿（P2，还债 B）
对 v0.9.24 真 ADK 路径复验提案破坏面 #2（"WrapModel/包装层修改工具列表不被 checkpoint/resume 继承"）：构造 checkpoint 写入→resume 恢复用例，覆盖 handler 注入工具与调用时 `WithTools` 两形态；结论定稿入矩阵行（带用例锚点），对本仓/阶段 4 的前置影响按 Q5 处置。

**Acceptance Scenarios**:
1. Given 定稿用例两形态，Then 结论三选一有测试与矩阵行支撑，无"待验证"残留。
2. Given 结论为"不继承"，Then 本仓 WrapModel/还债 A 用法显式避开该面（US4 联动断言）。

## Requirements

- **FR-001**: 三类护栏 MUST 以 v0.9 `TypedChatModelAgentMiddleware`（Handlers，非 deprecated `Middlewares`）挂点实现于 `internal/ai/runtime`，Eino 类型不出边界；策略/规则配置经中性词汇由 services 注入。
- **FR-002**: 检测/拦截/策略判定 MUST 为服务端确定性规则（纯函数可穷举单测），不引入模型自审、不新增第三方栈（AI-7）、不依赖网络。
- **FR-003**: 输入面检测落点=回灌文本进入模型状态前（`BeforeModelRewriteState` 或 `WrapToolCall` 出口，plan 定夺并论证单点唯一）；处置=Q1；同源规则覆盖工具结果与检索回灌，禁双实现。
- **FR-004**: 输出面拦截 MUST 位于事件产生前（与 v2 事件/历史 append/usage 同源，不产生"事件已发但内容不符"分叉）；流式处置=Q2 hold-back 口径，覆盖跨 delta 模式负例；终态语义（done/error 互斥）不变。
- **FR-005**: 动作面 gate MUST 早于任何业务副作用（Redis/工具内写路径），拒绝行为=Q3；写边界（AI-2）不因 gate 松动。
- **FR-006**: 可观测：三类各自 metric 点位 + 审计记录（规则 id/命中计数/turn_id 采样；**不落用户原文与敏感样本原文**，同 §5-2 脱敏口径）；绕过路径（空值/畸形/分片）有负例。
- **FR-007**: 还债 A 迁移等价门：conformance/golden/事件时序/时延门全绿；不可调和差异走 Q4 路径，禁止静默行为漂移。
- **FR-008**: 还债 B 复验定稿：矩阵行 + 真 ADK 路径回归用例，结论无开放残留；阶段 4 前置义务若产生，写 open-work。
- **FR-009**: F1 承接关闭：summary 采信规则入代码断言 + open-work 记 closed（Release 时）。
- **FR-010**: 行为变更测试齐全（红先行/负例 0 副作用/真 Redis seam 同 head ×2/race/`make verify`）；双独立审查硬门；证据 `.tmp/review/AI-GUARDRAILS-01/`；治理回写（pilot 出口行、open-work、README）由本会话自携完成（§10.26 教训，不遗留治理位）。
- **FR-011**: 性能门：护栏引入的每回合额外开销有上界断言（eval 样本集端到端时延分位对比基线，数值=Q6 门槛；无测量不做极值优化）。

## Success Criteria

- **SC-001**: Q1–Q6 全部裁决折叠，无开放项过 PRE-REVIEW。
- **SC-002**: 固定注入样本集（三源变体，自建入库脱敏）检测率与误报率 ≤ Q6 门槛；PII 样本集零漏拦截；跨 delta 负例绿。
- **SC-003**: 迁移等价门全绿（还债 A），且 Q1 时延门复跑不回退（±10% 口径）。
- **SC-004**: 复验定稿矩阵行落位（还债 B），无"待验证"格子。
- **SC-005**: 双独立审查无未关闭 blocker；Release record + 治理回写逐项在案。

## Edge Cases

- 注入串在检测后由模型复述进输出（输入中和≠输出必然干净）——输出面独立拦截，不互为前提。
- PII 出现在工具原文但被 Q1 标注保留进入模型上下文：是否允许出现在输出=Q2 拦截面兜底。
- 规则更新=改代码发布（YAML 热更若 Q3 选配置面则另议）；无运行时下发。
- 多语言/编码变体注入（全角/零宽字符）：归一化口径入 Q1/Q6 样本集。
- hold-back 窗口在终帧仍有未放行尾巴：终帧冲刷与 error 路径的交互（不得吞终态语义）。
- 拦截器 panic/超时：Q2 fail 语义。
- checkpoint/resume 与 gate 的时序：resume 路径重放工具调用是否重复计数（审计幂等）。

## Out of Scope

模型驱动 HITL（阶段 4）、B1/B2、真实 live provider 验证（§12-4 A）、前端展示层过滤、跨仓契约变更、内容审核服务/外部安全 SaaS、模型侧 system prompt 重写工程（仅护栏规则，不动指令本体——除非 Q1 选 a 的框定标注，其措辞入实现）。

## Assumptions

- 规则集初版=确定性正则/字符类/词面表 + 归一化（NFKC、零宽剥离、大小写折叠），阈值/词表在 plan 定稿并全入 eval 样本回归。
- 写候选面工具集合以现状为准：`draft_cart`、`draft_campaign`、`preview_campaign`（只读工具走通用面，额外面按 Q3）。
- 测试用 redis-stack 复用既有实例（阶段 3 纪律），dev-env GOPROXY=off。
