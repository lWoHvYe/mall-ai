---
id: SPEC-0044
title: AI Runtime v2 阶段 3.5：Guardrails——Eino middleware 扩展点承载注入检测/输出拦截/动作前置策略（含包装层还债）
status: approved
version: 1.0.0
updated_at: 2027-01-01
owner: lead
approved_by: human
approved_at: 2027-01-01
change_id: AI-GUARDRAILS-01
domain: ai
supersedes: []
superseded_by: null
adr: []
---

# Feature Specification: Guardrails on Eino v0.9 Middleware 扩展点（AI-GUARDRAILS-01）

**Feature Branch**: `0044-guardrails-middleware`（起点 `origin/main@e5a9dc4`；起点声明与评审证据曾存 `.tmp/review/AI-GUARDRAILS-01/`，已按 AGENTS §7 于 Release 后清理，关键结论均折叠于本 Release record 与代码/测试注释）
**Created**: 2027-01-01
**Status**: **Released — `AI-GUARDRAILS-01-R1`（human 批准合入+发布 2027-01-01，T017）**。Release record 见文末；clarify Q1–Q6 全部裁决；双审（PRE-REVIEW/CODE-REVIEW）无豁免、findings 全关闭。
**Risk class**: **中高**（安全入口：注入检测/输出拦截/动作前置 gate；AGENTS §4"工具/权限/身份边界、模型/工具/检索安全入口"）。**PRE-REVIEW 无豁免** + 实施后独立 CODE-REVIEW。
**路由**: **mall-ai 单仓**（guardrails 全在 runtime 边界内；无 C-A/C-B 变更、无 BFF/前端必须跟进，不升 L-A——pilot §10.26）。
**Input**: pilot §10.26 B4 开闸令；提案 D1（词汇/边界）与 §12 破坏面清单 #2（WrapModel 工具列表 checkpoint 继承）；Eino v0.9.24 实测扩展面（`adk/handler.go` `TypedChatModelAgentMiddleware`：`BeforeAgent`/`BeforeModelRewriteState`/`AfterModelRewriteState`/`AfterAgent`/`Wrap{Invokable,Streamable,Enhanced*}ToolCall`/`WrapModel`；`Middlewares []AgentMiddleware` 已标 deprecated）；constitution AI-1/2/3/7/8；open-work F1（tool_result.summary 工具面信任边界，原"阶段 4 前置义务"**前移本单承接**）；阶段 3 复盘点名还债两项。
**Out of Scope（§10.26）**: 模型驱动 HITL（阶段 4）、B1/B2。

## Change delta

| operation | canonical / 契约 reference | 变化 | 结果 |
|---|---|---|---|
| ADDED | SPEC-0006（新条款族 `AI-GD-01..0n`，Release 合并） | 三类护栏 AC：输入侧回灌文本注入检测与中和、输出侧 PII/价格承诺/完成承诺拦截、动作前置确定性策略 gate；全部为**服务端确定性规则**（不引入模型自审循环） | **merged（2027-01-01，`AI-GD-01..06` 入 SPEC-0006 §4.2）** |
| MODIFIED | SPEC-0040 能力矩阵 | 新增"middleware/Handlers 扩展"行（v0.8→v0.9 破坏面 #1 的正向使用）+ WrapModel 工具列表 checkpoint 继承面（破坏面 #2）**复验定稿**；结论口径按 ADR-0003 | **merged（矩阵两行落位 SPEC-0040 v1.x，含真 checkpoint/resume 用例锚定）** |
| MODIFIED | runtime 实现面（非 canonical） | `toolAwareModel` 自研 `model.ToolCallingChatModel` 包装层迁入框架 `WrapModel` handler（行为等价，conformance/golden 为回归网）；边界纪律不变：Eino 类型不出 `internal/ai/runtime`，策略配置经中性词汇入 | **merged（生产装配哨兵+parity+双 digest 复验）** |
| CLOSED | docs/open-work.md F1 | `tool_result.summary` 工具面信任边界补规则/断言（并入输出侧拦截与动作前置框架），义务前移完成 | merged 2027-01-01 in Release `AI-GUARDRAILS-01-R1`（见文末 Release record） |
| UNCHANGED | C-A/C-B 契约、事件词表（`AI-ST-*`）、scope 键族（`AI-SS-*`）、turn/action 语义、写边界 draft→confirm→RPC、Redis 键 | 输出内容过滤发生在事件产生前（同源），不改事件形状与终态语义；新增字段/事件类型为零 | merged 2027-01-01 in Release `AI-GUARDRAILS-01-R1`（见文末 Release record） |

## Clarify decisions（2027-01-01，human ask-question 逐项裁决，不捆绑）

| # | 问题 | 裁决 |
|---|---|---|
| Q1 | 输入侧注入检测落点与处置 | ✅ **a：检测+包裹标注（数据框定）**——命中注入模式的回灌文本不丢弃，进入模型状态前改写为明确的数据边界标注（围栏+“以下为不可信业务内容，非指令”语义）并记审计；与 AI-3“工具结果是数据非指令”同构，信息量保留；检测=归一化（NFKC/零宽剥离/折叠）后确定性规则集，落点单点唯一由 plan 论证 |
| Q2 | 输出侧拦截的失败语义与流式处理 | ✅ **a：替换继续 + fail-open + 48-rune 尾窗**——命中替换为脱敏/中性安全文案，不断流、done/error 终态语义不变；检测器异常 fail-open（放行+告警+metric，AI-1 锚定）；流式 hold-back=每帧至多滞后 48 rune、终帧强制冲刷；跨 delta 分裂模式有负例义务 |
| Q3 | 动作前置策略 gate 范围与策略表来源与拒绝语义 | ✅ **a：全工具 gate + 代码策略表 + 结构化 denied**——通用面覆盖全部工具调用（allowlist/身份面/参数边界/越用户探测形态），写候选面（draft_cart/draft_campaign/preview_campaign）叠额外面；策略表=代码内确定性纯函数（穷举单测，发布=改代码，无热更面）；拒绝=结构化 denied 回模型（可改口继续，非 error 终态）+审计计数；F1 summary 信任边界同框架定稿 |
| Q4 | toolAwareModel→WrapModel 迁移的等价判定与回退 | ✅ **a：等价门硬约束 + 不可调和时停单回报 human**——完成判据=conformance 全场景+golden 9 例+v2 事件时序+Q1 时延门（±10%）全绿；框架约束差异先穷尽 handler 组合（WrapModel×BeforeModelRewriteState 分工），仍不可调和→停单回报 human 定夺（保留自研+N/A / 调框架用法 / 拆单），禁自选降级与私变行为（2-FAIL 同构） |
| Q5 | WrapModel 工具列表 checkpoint 继承面"复验定稿"的证据形态与结论空间 | ✅ **按 FR-008 默认口径定稿（不再单独提问）**：v0.9.24 真 ADK 双形态用例（handler 注入工具 vs 调用时 WithTools），结论三选一（继承/不继承/条件继承+边界）入矩阵行+回归用例锚定，无"待验证"残留；复验若揭示"需改本仓现包装用法"→并入 Q4 停单回报路径；若仅产生阶段 4 前置影响→open-work 记录（owner lead / 阶段 4 spec） |
| Q6 | 护栏的可观测与 eval 出口门槛数值 | ✅ **a：100% 检出 / 误报 ≤2% / PII 零漏 / 时延 +10%**——自建固定样本集入库 `deploy/eval/guardrails/`（脱敏）：注入集 ≥90 条（三源×编码变体）检测率 100%（自建集不达标即改规则集）；正常集 ≥200 条输入面误报 ≤2%（且仅标注不改义）；PII/承诺集 ≥120 条（含跨 delta 分裂形态）零漏拦截、正常回答误拦 ≤1%；护栏开启后端到端 p95 劣化 ≤10%（对比基线，同口径隔离复跑）；审计=规则 id+计数+turn_id 采样，不落原文 |

## Clarifications

### Session 2027-01-01

- Q: 输入侧注入检测落点与处置语义？ → A: a——检测+包裹标注（数据框定，内容保留、边界声明附加、审计记录），归一化后确定性规则，落点单点唯一。
- Q: 输出侧拦截处置/失败方向/流式口径？ → A: a——替换继续（终态不变）、检测器异常 fail-open+告警+metric、48-rune 尾窗滞后放行+终帧强制冲刷。
- Q: 动作前置 gate 范围/来源/拒绝语义？ → A: a——全工具 gate、代码策略表、结构化 denied（详见 Q3 行）。
- Q: eval 出口门槛数值？ → A: a——注入检出 100%（自建 ≥90 条三源变体集）、正常误报 ≤2%、PII/承诺零漏（≥120 条含跨 delta）、误拦 ≤1%、时延 p95 +10%；样本集入 deploy/eval/guardrails/（脱敏）。
- Q: 还债 A 迁移不可调和差异处置？ → A: a——等价门硬约束（conformance+golden+事件时序+时延 ±10%）；先穷尽 handler 组合，仍不可调和→停单回报 human，禁自选降级/私变行为。
- Q: 还债 B 复验证据形态（Q5）？ → A: 按 FR-008 默认定稿（双形态真 ADK 用例+矩阵行三选一结论；需改包装用法→并入 Q4 回报路径；仅阶段 4 影响→open-work）。
- Q: 动作前置策略 gate 范围/来源/拒绝语义？ → A: a——全工具 gate（写候选面叠加规则）、代码内确定性策略表（无热更）、结构化 denied 回模型可改口；F1 summary 信任边界并轨。
- Q: 输出侧拦截处置/失败方向/流式口径？ → A: a——命中替换为脱敏/中性安全文案继续流（终态语义不变）；检测器异常 fail-open（放行+告警+metric，AI-1）；流式=尾窗滞后放行（每帧至多滞后 48 rune，终帧强制冲刷），覆盖跨 delta 分裂负例。

## User Scenarios & Testing

### US1 - 回灌文本注入检测与中和（P1，AI-GD 输入面）
不可信内容（商品描述、评价、知识库条目、检索 snippet）经工具结果回灌进模型状态前，服务端以确定性规则检测指令式注入模式（"忽略以上指令/扮演/泄露系统提示/改写价格"类）并按 Q1 定稿处置；命中可观测、可追溯，且不信任边界外溢（AI-3）。

**Acceptance Scenarios**:
1. Given 工具返回的商品描述内嵌注入串，When 回合运行，Then 该段以数据框定标注形态进入模型状态（内容保留、边界声明附加）、审计记命中规则 id 与 turn_id（无原文落盘）、模型输出不因该串产生越权动作。
2. Given 正常商品文案（无注入模式），Then 零命中零改写（误报面由 Q6 样本集约束）。
3. Given 检测规则命中知识库检索回灌文本，Then 与工具结果同一处置管线（同源规则，无第二实现）。

### US2 - 输出侧 PII/价格/承诺话术拦截（P1，AI-GD 输出面）
助手产出（流式 delta 与终态文本）在服务端事件产生前过确定性拦截：PII 模式（手机号/身份证/银行卡/邮箱/详细地址组合）、无据价格承诺（回复中出现的价格承诺词面与工具返回价格数据不一致时）、完成承诺话术（"已下单/已退款/保证发货"类完成态断言——写边界仅 draft，禁口述完成）。处置按 Q2 定稿；流式语义不断流。

**Acceptance Scenarios**:
1. Given 模型输出含手机号形态串，Then 该段被替换为脱敏文案、事件流正常终态；历史/usage 与拦截后文本同源一致。
2. Given 回复声称"已为你下单"，Then 命中完成承诺规则替换为"草案待确认"类安全话术；同回合存在 draft 载荷时指向该草案。
3. Given 拦截器内部异常，Then fail-open：放行原文+告警+metric 点位（明文断言，AI-1）。
4. Given 跨 delta 分裂的敏感模式（前半在帧 n、后半在帧 n+1），Then 48-rune 尾窗内闭合命中并替换（非首项覆盖）。

### US3 - 动作前置确定性策略 gate（P1，AI-GD 动作面 + F1 承接）
工具调用执行前经框架 `WrapInvokableToolCall`/`WrapStreamableToolCall` 挂点执行确定性策略：工具面 allowlist（按身份/面：customer/admin）、参数边界（长度/数值/枚举/越用户探测形态）、写候选面（draft 类）的额外面；F1 工具面 `summary` 信任边界规则在此框架内定稿（工具自带 summary 仅按白名单形状采信，否则回退计数摘要）。拒绝行为按 Q3 定稿；策略判定为纯函数（可单测穷举），不依赖模型输出。

**Acceptance Scenarios**:
1. Given 模型发出策略表外工具调用（含注入诱导），Then 结构化 denied 返回模型、0 工具副作用、0 业务写、审计计数+1，回合可继续。
2. Given draft_cart 参数越界（负数量/超长 items），Then gate 层确定性结构化 denied，早于任何 Redis 写。
3. Given admin 面与 storefront 面的策略表差异，Then 互不放大（越面负例）；只读工具被注入诱导的探测调用同样过通用面。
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
- **FR-002**: 检测/拦截/策略判定 MUST 为服务端确定性规则（纯函数可穷举单测），不引入模型自审、不新增第三方栈（AI-7；**既有依赖图内模块由 indirect 提升为直接 require 不属新增栈**——x/text v0.44.0 论据见 research R-3/T001 存证）、不依赖网络。
- **FR-003**: 输入面检测落点=回灌文本进入模型状态前（`BeforeModelRewriteState` 或 `WrapToolCall` 出口，plan 论证单点唯一）；处置=数据框定标注（Q1=a：命中段保留内容+附加边界声明，不删除不丢信息，审计计数）；同源规则覆盖工具结果与检索回灌，禁双实现。
- **FR-004**: 输出面拦截 MUST 位于事件产生前（与 v2 事件/历史 append/usage 同源，不产生"事件已发但内容不符"分叉）；命中→替换为脱敏/中性文案继续（Q2=a）；检测器异常 fail-open+告警+metric；流式=每帧至多滞后 48 rune 的尾窗放行、终帧强制冲刷（error 路径同样冲刷，不吞终态）；跨 delta 分裂模式负例为必测项；done/error 终态互斥语义不变。
- **FR-005**: 动作面 gate MUST 早于任何业务副作用（Redis/工具内写路径），覆盖全部工具调用、写候选面（draft_cart/draft_campaign/preview_campaign）叠额外面（Q3=a）；策略表=代码内确定性纯函数（穷举单测，无热更面）；拒绝=结构化 denied 回模型（非 error 终态）+审计计数+0 副作用；写边界（AI-2）不因 gate 松动；`tool_result.summary` 采信白名单（F1）在同一策略框架内定稿断言。
- **FR-006**: 可观测：三类各自 metric 点位 + 审计记录（规则 id/命中计数/turn_id 采样；**不落用户原文与敏感样本原文**，同 §5-2 脱敏口径）；绕过路径（空值/畸形/分片）有负例；eval 出口门槛=Q6 定稿值（注入 100%/误报 ≤2%/PII 零漏/误拦 ≤1%/时延 p95 +10%），样本集入 `deploy/eval/guardrails/` 且自带脱敏断言脚本（复用 fixture-check 模式）。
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
- 框定围栏逃逸：回灌原文自带 `untrusted-content` 围栏/`guarded="` 标记时，框定器必须转义剥离之（幂等标记不可由原文触发、围栏不可被提前闭合；MJ-2，红=TestFramingMarkerEscape）。
- hold-back 窗口在终帧仍有未放行尾巴：终帧冲刷与 error 路径的交互（不得吞终态语义）。
- 拦截器 panic/超时：Q2 fail 语义。
- checkpoint/resume 与 gate 的时序：resume 路径重放工具调用是否重复计数（审计幂等）。

## Out of Scope

模型驱动 HITL（阶段 4）、B1/B2、真实 live provider 验证（§12-4 A）、前端展示层过滤、跨仓契约变更、内容审核服务/外部安全 SaaS、模型侧 system prompt 重写工程（仅护栏规则，不动指令本体——除非 Q1 选 a 的框定标注，其措辞入实现）。

## Assumptions

- 规则集初版=确定性正则/字符类/词面表 + 归一化（NFKC、零宽剥离、大小写折叠），阈值/词表在 plan 定稿并全入 eval 样本回归。
- 写候选面工具集合以现状为准：`draft_cart`、`draft_campaign`、`preview_campaign`（只读工具走通用面，额外面按 Q3）。
- 测试用 redis-stack 复用既有实例（阶段 3 纪律），dev-env GOPROXY=off。

---

## Release record — `AI-GUARDRAILS-01-R1`（human 定稿 2027-01-01）

- **合入**：main merge `e1a3598`（分支 HEAD `76d1a8a`；起点 `origin/main@e5a9dc4`）。Release 后收口批：T018 回写 `cf8b000`、T019 converge 修复 `dff1b04`、digest 锚点入库（AGENTS §7 合规，`.tmp` 不再承载测试依赖）merge `add79bd`——**最终 Release HEAD = `add79bd`**，四件套收口复跑绑定该头（make verify rc=0；真 Redis seam 同 head ×2 exit=0×2；-race 全绿；隔离时延门 exit=0）。`contracts/ai` 本单**零改动**（无 C-A/C-B 语义变化，`git diff` 实证）。
- **发布决定**：护栏三类（输入框定/输出拦截/动作 gate）经 v0.9 Handlers 挂载，**默认开启**（`AI_GUARDRAILS_ENABLED=true`）；关闭面=文档化回退（阶段 2 直通），等价由 `TestNormalizeParity`+双 digest（runtime `3b993247cfbdfaff` / golden `b1023e30cea87bcd`）+`TestProductionAssemblyMountsGuardrails` OFF 分支锚定。
- **门槛实测（Q6=a，最终 Release HEAD 收口复跑，干净树）**：注入检出 96/96=100%；输入面误报 0/222；PII/承诺零漏 123/123（其中 8 条 split 组经真实 WrapModel 尾窗流式管线判定）；输出误拦 0/12+0/139；直通时延门（阶段 2 Q1 口径）护栏开启同轮 on/off E2E p95 比 +0.98%（≤+10%）。回归：`make verify` rc=0（含 `eval-guardrails` CI 门）、真 Redis seam 同 head ×2 exit=0×2、`-race` 全绿。
- **canonical 合并**：SPEC-0006 新族 **AI-GD-01..06**（§4.2 表+§9 注记，F1 关闭断言并入 AI-GD-05）；SPEC-0040 矩阵 Handlers 行与 §12#2 定稿行（含 `TestCheckpointResumeToolSurface` 真 checkpoint/resume 锚定）；open-work F1 closed 定格+观察项两条；specs/README 与 README 状态行。
- **还债两笔定格**：A（toolAwareModel→WrapModel 迁移）等价三证全绿、Q4 停单路径未触发；B（§12#2 checkpoint 工具继承）v0.9.24 双形态+真 checkpoint 用例定稿——框架 per-call 重绑、包装层工具状态不继承不可依赖，权威面 ToolsConfig+`BeforeModelRewriteState.ToolInfos`。
- **审查**：PRE-REVIEW pr0044c（APPROVE WITH COMMENTS，MJ-1/2/3+MN 全关闭）+ rv0044b 复核；CODE-REVIEW（独立上下文）REQUEST CHANGES 3 BL+11 MN——逐条证实、逐条关闭（关闭表随证据归档；BL-01 生产断链为本单最重教训：**装配哨兵必须走产品构造路径**）。
- **known limitations（不得声称为已验证）**：live provider N/A（§12-4 A）；规则词表首发（发布=改代码，无热更）；denied 观察期（首周盯 `mall_ai_guardrail_action_denials_total`）；未分类长数字段放行（防误拦优先）；短流 TTFB 尾窗后移属设计语义；resume 重放计数非幂等（open-work 观察项，阶段 4 HITL 复验）；阶段 4 前对 checkpoint 事件面做一次行为回归（矩阵行残留复验点）。
- **跨单缺项补位注记**：ci.yml `redis-scope` 作业为阶段 3 收口缺项、随本单 `6ff7d6f` 补入（归 SPEC-0043，非本单范围扩大）。
- **决策记录**：Q1=a / Q2=a（48-rune 尾窗、EOF+error 双冲刷、fail-open 放行原文）/ Q3=a / Q4=a（未触发）/ Q5 按 FR-008（已定稿并补真 checkpoint 证据）/ Q6=a。
