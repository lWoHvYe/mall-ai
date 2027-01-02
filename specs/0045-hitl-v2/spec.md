# Feature Specification: 模型驱动 HITL interrupt/checkpoint（AI-HITL-V2-01）

**Feature Branch**: `0045-hitl-v2`（起点 `origin/main@f347d4a`，声明于 `.tmp/review/AI-HITL-V2-01/START.md`）
**Created**: 2027-01-01
**Status**: **Released — `AI-HITL-V2-01-R1`（human T027 批准合入+发布 2027-01-02）**。Release record 见文末；双审闭环（PRE-REVIEW 两轮、CODE-REVIEW 两轮，findings 全关）。
**Risk class**: **高**（审批/写入口安全面：AGENTS §4"资金/库存/权限或审批、HITL/checkpoint 语义"）。**PRE-REVIEW 无豁免** + 实施后独立 CODE-REVIEW + 两处 human 门。
**路由**: **mall-ai 单仓**。外部 Start/Check/Resume/Abort 契约不变（C-A 零改动）；BFF 透传策略不动；C-B 事件面 **additive** → `contracts/ai` minor bump（本会话自携落 tag + BINDING 行）。若实现中发现任何一点会触碰 C-A/消费端必须跟进 → 按 Q4' 停单回报路径（见裁决表 R6）。
**Input**: pilot §10.27（阶段 4 gate open；观察项三条继承）；提案 §4-D4 五段位裁决 **B/A/A/A/A**（human 2027-01-01）；提案 §8 行 4 交付面（模型驱动 interrupt/checkpoint、确定性 review agent 删除、AC-AIH-06/07 §7a 措辞 supersession、UAT HITL E2E 负例、AI-TA-05/08/12 回归）；SPEC-0040 矩阵 C3 行（验证宣称收窄义务）；SPEC-0041 Q4 伏笔（interrupt 词汇保留→真实产生）；SPEC-0044 护栏链与 §10.27 装配哨兵规则。
**Out of Scope**: BFF/前端消费 interrupt（透传策略与 UI 协议不动）；promotion 写路径本体（仍 BFF→服务）；`draft_cart` 超时/预算面（SPEC-0038 不变）；live provider 证据（§12-4 A 口径）；HITL 多 action/批量审批。

## 裁决表（human 定死，直接入规范，不留开放）

| # | 问题（提案 §4-D4） | 裁决 | 规范化语义 |
|---|---|---|---|
| R1 | D4-1 运行边界：interrupt 落点与 turn 归属 | **B** | 允许一次**无聊天 turn 归属的审核运行**：interrupt 产生在 **Start 触发的模型驱动审核运行**内。聊天 turn 的提交/终态/done 语义完全不受影响；AI-TA-02 单活跃 turn 不破坏（审核运行不登记为 turn）。 |
| R2 | D4-2 resume 语义：续跑输出与 action 面 | **A** | **resume 输出抑制、仅作状态终结**：批准后的续跑不产生用户可见事件、不发布新 action、不改聊天历史；其唯一效果是把 HITL 状态机推进到终态。C3 验证宣称按实际面记录（interrupt 产生 + checkpoint 持久化 + 状态终结），矩阵不得写"全链路"。 |
| R3 | D4-3 abort 语义 | **A** | **abort 定死不 resume**：abort=CAS 记 FAILED+reason（AC-AIH-10 保住，SAVED 不回退）；**Resume 仅 CONFIRMING 可用**（AC-AIH-09），aborted 态无直接恢复路径；"以拒绝反馈 resume 让模型改稿"被 AI-2 写边界否决，不是选项。既有 **Check 的 FAILED→CONFIRMING 重试门属现状审批流本体（AC-AIH-08），不属否决对象**，原样保留——重试的 resume 以"已确认"语义终结状态机，不向模型重放拒绝反馈。 |
| R4 | D4-4 checkpoint 权威 | **A** | **旁路 meta 为权威**（owner/draft_hash/turn_id/action_id/状态机），checkpoint 携带的完整 agent 态是**不可信载荷**：resume 前执行双权威交叉校验（action 侧重算 draft_hash ↔ meta ↔ 绑定字段），任何不一致、畸形、越界（体积/版本）一律 **fail-closed**——不执行、不写状态、错误映射不吞。 |
| R5 | D4-5 in-turn interrupt × 终态提交前提（组合位） | **A** | 随 R1 定稿：被中断的对象是审核运行，**不是**聊天 turn → SPEC-0032 FR-004 非空答案提交前提、done marker、draft/action 发布窗口**全部不变**；§8 行 5 回归面按"审核运行中断不产生 in-turn interrupt"口径复验零漂移。 |
| R6 | 契约触界处置（本单新增程序位） | — | C-A diff 必须恒空；C-B 仅 additive（新示例/措辞），若发现需要消费端必须跟进的破坏性变化 → **停单回报 human**（Q4 同构，禁自选降级）。 |

## Change delta

| operation | canonical / 契约 reference | 变化 | 结果 |
|---|---|---|---|
| ADDED | SPEC-0006（新条款族 `AI-HV-01..0n`，Release 合并） | 模型驱动审核运行、interrupt/checkpoint 状态机、双权威 fail-closed、resume 输出抑制、abort 终态的长期 AC | **merged（2027-01-02，随 `AI-HITL-V2-01-R1`）** |
| MODIFIED | SPEC-0006 AC-AIH-06/07 | **§7a 授权的措辞 supersession**：AC-AIH-07 的"ADK interrupt"改为"模型驱动审核运行产生 interrupt（确定性 review agent 退役）"；AC-AIH-06 行为不变、措辞对齐新权威模型。行为语义（只读 DRAFT、不写 DB、校验面）不放宽 | **merged（2027-01-02，随 `AI-HITL-V2-01-R1`）** |
| MODIFIED | SPEC-0040 矩阵 C3 行 | interrupt/checkpoint 验证宣称按 R2 实际面如实收窄/升格；新增"模型驱动审核运行"capability 行 | **merged（2027-01-02，随 `AI-HITL-V2-01-R1`）** |
| MODIFIED | SPEC-0041 Q4 伏笔 / C-B 契约文档面 | `interrupt` 从"词汇保留、阶段 2 不产生"转为"**真实产生**（provider 侧审核运行产生；聊天流仍不产生 in-turn interrupt）"；events schema/wire-mapping/scenarios additive → `contracts/ai` minor bump | **merged（2027-01-02，随 `AI-HITL-V2-01-R1`）** |
| MODIFIED | runtime 实现面（非 canonical） | `draftReviewAgent` 确定性实现**删除**；Start 审核运行改经产品装配的 ChatModelAgent（含 SPEC-0044 护栏链），装配哨兵测试为硬门 | **merged（2027-01-02，随 `AI-HITL-V2-01-R1`）** |

## User Scenarios & Testing *(mandatory)*

### US1 - 模型驱动审核运行产生 interrupt（P1，主路径）

管理员在 admin 聊天中产出 `draft_campaign` action 后调用 Start；服务端以**真实模型运行**（产品装配面，护栏链挂载）对该草案执行审核，模型经审核工具决定挂起 → 产生结构化 interrupt、写入完整 checkpoint（旁路 meta 权威绑定），Start 响应与现行契约逐字段一致（`checkpoint_id` + draft 原文）。

**Acceptance Scenarios**:
1. Given 合法 proposed action + 可用模型，When Start，Then 审核运行经模型调用审核工具产生 interrupt，checkpoint（agent 态）+meta（owner/hash/turn/action/INTERRUPTED）落 Redis，TTL 30m 不变，响应契约不变。
2. Given 模型审核运行结束但**未**产生 interrupt（未调用审核工具/直接作答），When Start，Then fail-closed：无 checkpoint、无 meta、action 已 claim 的悬挂面按错误映射如实回报（与现状 ErrNoInterrupt→Internal 同形，测试钉死）。
3. Given Start 审核运行，When 检查装配点，Then 该运行经产品装配构造（含护栏 Handlers 链）——装配哨兵断言存在（§10.27 规则；仅 harness 直连不合格）。
4. Given 审核运行处理草案文本，Then 草案按数据边界框定进入模型状态（护栏输入面同源规则，不双实现）。

### US2 - Resume：双权威校验 + 输出抑制的状态终结（P1）

管理员确认后 Resume：先做 meta 权威交叉校验，通过后恢复运行至终态；模型续跑的任何输出对用户不可见、不发布 action、不进聊天历史；唯一效果=状态机推进（approved 终态），供 Check/BFF 现行协议消费。

**Acceptance Scenarios**:
1. Given 完好 checkpoint+meta、owner 匹配，When Resume，Then 校验通过→运行恢复→状态终态；响应与现行契约一致；无新增事件流、无新 action、聊天历史零变化（抑制面逐项断言）。
2. Given checkpoint 被篡改/与 meta.draft_hash 不一致/畸形 JSON/版本或体积越界，When Resume，Then fail-closed：不执行模型、状态不推进、错误映射如实（Conflict/Unavailable 类），0 副作用。
3. Given resume 续跑中模型尝试再调用工具，Then 工具面仅限 admin allowlist + 动作 gate（护栏链同源，AI-2 写边界不松动）；不产生任何绑定到新 turn/action 的发布（无 turn 身份→拒绝）。
4. Given resume 期间存储故障，Then fail-closed 且可观测（metric），终态不误标。

### US3 - Abort 终态与 Check 权威面（P1）

Abort 走 CAS 记 FAILED（SAVED 不回退）；**aborted（FAILED）态不可直接 Resume**（Resume 仅 CONFIRMING，AC-AIH-09）；既有 Check 的 FAILED→CONFIRMING 重试门按现状保留（不向模型重放拒绝反馈）；Check 的权威来自 meta，不受 checkpoint 载荷内容影响。

**Acceptance Scenarios**:
1. Given INTERRUPTED，When Abort，Then CAS 终态（保住 AC-AIH-10 行为），重复 Abort 幂等/按现状语义。
2. Given 已 aborted（FAILED），When Resume，Then 拒绝（Resume 仅 CONFIRMING），0 执行、状态不漂移；When Check（现状重试门），Then FAILED→CONFIRMING 允许且审核运行不重放拒绝反馈。**"同形"操作定义**：该 checkpoint 后续 resume 进入模型的输入消息序列与未经 abort 的首次确认路径逐字段相等（instruction+原中断点消息态），且消息/工具参数中不存在任何 reason/拒绝反馈类字段（判据：与首确认基线样本字节级一致）。
3. Given checkpoint 值被**篡改**而 meta 完好，When Check，Then 照常通过（现状语义：Check 不读 cp 内容——meta 权威对载荷内容不敏感），损坏仅在 Resume 执行面 fail-closed。Given cp 键**缺失**而 meta 完好，Then Check=NotFound（**现状保持**，NEW-01 定稿：CP 存在性属有效路径校验位，非权威面失守；SAVED no-op 路径不受影响）。

### US4 - 失败与对抗负例（P1，UAT E2E 义务）

提案 §8 行 4 点名的负例三件套 + 双权威对抗面必须在真 seam（真 Redis + 真 ADK 运行 + 模型经 fake endpoint 脚本）E2E 绿。

**Acceptance Scenarios**:
1. Given checkpoint/meta 写入失败（保存失败注入），When Start，Then 错误如实上抛、状态不误标 INTERRUPTED、可观测。
2. Given 同一 action 重复 Start / 已终态重复确认（重复确认注入），Then CAS 拒绝、0 双执行。
3. Given Abort（见 US3），Then 不 resume 面全链路负例绿。
4. Given 越权 uid（非 owner）Resume/Abort，Then 拒绝且不泄露 checkpoint 内容差异（错误语义与不存在同形面按现状保持）。

### US5 - interrupt 事件面真实产生与消费者零影响（P2，契约兑现）

阶段 2 Q4 伏笔兑现：`interrupt` 从"保留词汇"转为 provider **真实产生**的结构化事件（审核运行内部产生并可观测/入场景），聊天 turn 流不产生 in-turn interrupt（R5）；C-B 文档面 additive，BFF 透传策略与消费者行为零改动（其"已知类型不转发/warn/不断流"策略对旧消息继续无害）。

**Acceptance Scenarios**:
1. Given 审核运行产生 interrupt，Then provider 事件面可观测到 interrupt 结构化事件（类型/关联 checkpoint/摘要引用，不落草案原文之外的敏感面），场景文件入库并可由消费者重放。
2. Given C-B 变更为 additive，Then 既有 v2 场景（含 interrupt-reserved 负例的**改述版本**）与 gin 绑定策略零破坏；BINDING 行记录 minor bump 与消费端影响声明。
3. Given 聊天 turn 流，Then 全程不出现 in-turn interrupt（R5 零漂移断言）。

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Start 的审核运行 MUST 为模型驱动（真实模型循环经产品装配构造，含 SPEC-0044 护栏链挂载）；`draftReviewAgent` 确定性实现 MUST 删除且不留兼容分支；对外 Start/Check/Resume/Abort 请求响应契约与键面（`ai:hitl:*`、TTL 30m）**零变化**（C-A diff 恒空为门）。
- **FR-002**: interrupt MUST 由模型经审核工具调用在 Start 审核运行内产生（R1=B）；未产生 interrupt 的审核运行 MUST fail-closed（无 checkpoint/meta，错误映射如实）。审核运行 MUST 有硬上界（最大迭代/超时），越界=fail-closed。
- **FR-003**: checkpoint MUST 承载完整 agent 运行态（模型消息态）经中性 CheckpointStore 持久化；新增**体积上限**断言（超限拒写 fail-closed）；TTL/键面/访问主体沿用现状；敏感度评估入证据（提案 §10.2 义务），审计与事件面不落草案原文之外的敏感数据。
- **FR-004**: 权威模型按 R4：meta 旁路（owner/draft_hash/turn_id/action_id/状态机）为唯一权威；Resume 前 MUST 双权威交叉校验（action 侧重算 hash ↔ meta ↔ 绑定字段 + checkpoint 结构完好性），任何不一致/畸形/越界 **fail-closed 0 副作用**；校验拒绝 MUST 可观测（独立 metric kind）。
- **FR-005**: Resume 语义按 R2：续跑输出**抑制**——无用户可见事件、无新 action/draft 发布、聊天历史零变化；唯一效果为状态机终态推进（供 Check 与 BFF 现行确认协议消费）。抑制面 MUST 逐项断言（非"没测到"式通过）。
- **FR-006**: Abort 语义按 R3：CAS 记 FAILED+reason 保住 AC-AIH-10（SAVED 不回退）；FAILED 态直接 Resume MUST 拒绝（0 执行、状态不漂移）；FAILED→CONFIRMING 的既有 Check 重试门原样保留且 MUST NOT 向模型重放拒绝反馈；Check 权威面不受 checkpoint 载荷异常影响。
- **FR-007**: 审核运行的工具/身份面 MUST 复用现有 admin surface：工具 allowlist、动作 gate（GD-AX 族）、输入框定（GD-IN 同源单点）、subject 服务端注入；resume 续跑中的工具调用同样过 gate（AI-2 写边界不因 resume 松动）。
- **FR-008**: **装配点哨兵（§10.27 治理规则显式执行）**：至少一条测试经产品装配路径（NewService/buildADKAgent 等价 seam）断言审核运行确实挂载护栏链与模型配置；哨兵断言"链存在且单次挂载"。
- **FR-009**: interrupt 事件面按 US5：provider 真实产生结构化 interrupt（审核运行面），场景入 C-B scenarios（additive），wire-mapping "保留/不产生"措辞改述为"审核运行产生、聊天流不产生"；`contracts/ai` minor tag + BINDING 行由本会话自携。
- **FR-010**: SPEC-0006 AC-AIH-06/07 按 §7a 完成措辞 supersession（行为不放宽），并以条款族 `AI-HV-01..0n` 入 §4.3（Release 合并）；SPEC-0040 矩阵 C3 行按 R2 实际面改写（含"全链路"宣称禁止），新增模型驱动审核运行 capability 行。
- **FR-011**: 回归不放宽：AI-TA-05/08/12 全绿；AC-AIH-10；SPEC-0032 FR-004/FR-005/FR-012 不变式复验（R5 零漂移）；0040/0041/0043 族与 `make verify`（含 0044 eval 门）不回退；真 Redis seam（既有 6380 实例纪律）同 head ×2 + `-race`；UAT HITL E2E 负例三件套（保存失败/重复确认/Abort）。
- **FR-012**: 观察项继承：resume 重放导致的 denied/命中计数非幂等在本单给出**实测结论**（继续观察或消除，二选一入 open-work）；规则词表误拦观察期与 live N/A 口径随 Release record 如实披露。

### Constraints

- 宪法 AI-1（fail-open 只属护栏检测器；审批面 fail-**closed**）、AI-2（写边界不因审批态松动）、AI-3（身份/权威只信服务端注入与旁路 meta）、AI-8（模型行为面须 eval/矩阵证据，静态材料不得冒充 live）约束本单全部行为。
- 无新第三方栈；Eino 类型不出 runtime 边界（中性 CheckpointStore 既有词汇扩展）。
- C-B 变更 additive-only；场景可追溯 canonical 编号（contracts/ai README §6）。

### Dependencies

- SPEC-0044 护栏链（已 Release，`AI-GUARDRAILS-01-R1`）——审核运行复用其挂载面与装配哨兵规则。
- SPEC-0032 turn/action 协议（FR-004/005/012 不变式）。
- contracts/ai cb 冻结基线 `e52bc1c`（v1.1.0）之上的 additive 演进。

## Edge Cases & Known Limitations

- 模型不调用审核工具直接作答 → fail-closed（US1#2）。
- 审核运行内模型尝试越界动作（写形态参数/跨 surface 工具/越用户探测）→ 动作 gate denied，审核运行继续或超时 fail-closed；无副作用。
- checkpoint 超体积上限/版本前缀不认识/JSON 畸形 → 拒写或拒恢复，均 fail-closed 且计数。
- Redis 半程故障（meta 成功、checkpoint 失败，反之亦然）→ 状态不推进到可恢复假象；错误如实；观察重复 claim 悬挂面。
- 30m TTL 过期 → 按不存在语义（现状），负例断言不复活。
- resume 重放计数非幂等 → 实测结论入 open-work（FR-012）。
- live provider 未验证（§12-4 A）；模型审核判断质量不做评估（本单只交付状态语义与边界，回复内容面属后续）；矩阵/证据按实际面措辞，不得声称全链路已验证。

## Assumptions

- 审核运行的模型/凭据配置沿用 admin provider 现配置（无新配置面）；如需独立开关，plan 阶段按"默认继承 + 文档化"处理，不扩契约。
- 审核工具（模型可调用的挂起入口）为 runtime 内新增确定性工具描述，其参数仅草案引用类字段；命名与 schema 在 plan 定稿。
- interrupt 事件的摘要引用=checkpoint id + draft hash 形态，不携带 PII 面文本（护栏同源）。
- 体积上限具体数值由 plan 以现有草案实测分位定，spec 只约束"存在硬上限且越界 fail-closed"。

## Success Criteria *(mandatory)*

- **SC-001**: D4 五段位 R1–R5 全部有可判定的行为测试钉死（含 fail-closed 矩阵与抑制面逐项断言），无口头承诺残留。
- **SC-002**: UAT HITL E2E 负例三件套（保存失败/重复确认/Abort）+ 双权威对抗负例 + 越权/过期面全绿；真 Redis seam 同 head ×2 + `-race` 工件绑定最终 head。
- **SC-003**: 外部零变化可证：C-A diff 空；既有 v1 字段与 admin UI 协议行为回归绿；BFF 零改动声明入证据。
- **SC-004**: C-B additive 兑现：interrupt 真实产生场景按载体裁决入库并可执行重放（provider 侧重放测试绿），聊天 envelope/frozen set 零改动可核（count==7 断言不动），`contracts/ai` minor tag + BINDING 行由本会话自携落地。
- **SC-005**: 装配点哨兵（FR-008）存在且红先行；矩阵 C3 行改写后无"全链路"越实措辞；SPEC-0006 §4.3 AI-HV 族 + AC-AIH-06/07 supersession 合入。
- **SC-006**: 回归族（AI-TA-05/08/12、AC-AIH-10、SPEC-0032 不变式、0040/0041/0043/0044 面、make verify）全绿不回退；双独立审查 findings 清零后进 human 门；治理回写（pilot §10.28、open-work、README、specs/README）本会话自携逐项在案。

## Measurement Baselines（防口径漂移）

- fail-closed 矩阵通过率 = 全部对抗输入（篡改/畸形/越界/过期/越权/重复）→ 拒绝且 0 副作用，目标 100%。
- 抑制面断言数：resume 后事件流/历史/action 表三类观察点均零增量。
- 审核运行终态分布可观测：completed-without-interrupt（fail-closed）、interrupted（正常挂起）、fault（metric kind 分列）。

---

## Release record — `AI-HITL-V2-01-R1`（human 定稿 2027-01-02）

- **合入**：main merge `289543a`（分支 HEAD `8b11c64`；起点 `origin/main@f347d4a`）。`contracts/ai/api|proto` **diff 恒空实证**（quickstart §6 命令复核）；C-B additive → tag **`contracts/ai/v1.3.0`**（@bd23e3b；negative.yaml 改述落 tag 后，BINDING 登记注释性差异，不回改）。主模块 go.mod 维持 `contracts/ai v1.2.0`（Go 包内容不变）。
- **发布决定**：模型驱动 HITL 上线（Start 审核运行经产品装配、护栏链挂载；确定性 review agent 退役）。外部 Start/Check/Resume/Abort 契约、状态机语义（AC-AIH-08/09/10）、键面与 TTL **零变化**；新增 meta 字段（review_version/reason_code）为 additive。
- **门槛实测（真 Redis 6380、最终头收口复跑）**：UAT 三件套全绿（保存失败/重复确认收敛/Abort-重试门同形——归一化逐字节相等、零拒绝反馈回流）；V1..V12 对抗矩阵落地（六 kind 全发射）；`make verify` rc=0（含 0044 三门槛不回退）；真 Redis seam 同 head ×2 exit=0、`-race` 全绿；0044 双 digest 复验一致（3b993247/b1023e30）。
- **canonical 合并**：SPEC-0006 v1.4.0（§4.3 AI-HV-01..06 + AC-AIH-06/07 §7a 措辞 supersession + §9 注记）；SPEC-0040 矩阵 C3/interrupt 行按 R2/R5 实际面改写；open-work：FR-012 重放计数**实测结论回写（delta=0，无需去重，观察关闭为"已验证无此问题"）**；configuration.md `ai:hitl:*` 值形态换代披露行；specs/README/README 状态行；pilot §10.28（本会话自携）。
- **义务定格**：提案 §8 行 4 交付面全达；D4 五段位逐条测试锚定（审查者独立复跑吻合）；0044 移交的"阶段 4 真 checkpoint 事件面复验"义务由 `TestCheckpointResumeToolSurface`/`TestHitlV2AbortRetryInputSameShape`/convergence 用例履行闭合。
- **known limitations（不得声称为已验证）**：live provider N/A（§12-4 A）；模型审核判断质量不评估（本单交付状态语义与安全边界）；checkpoint 含框定草案正文副本（与 action payload 同域、30m TTL、服务内网可达；云上静态加密属平台基线）；completed_without_interrupt 后 action claim 悬挂属现状语义（观察项）；C-B tag 快照与分支 yaml 措辞存在已登记的注释性差异。
- **决策记录**：R1=B / R2=A / R3=A / R4=A（MJ-02 归因修正：version 主判、解码纵深；MJ-03 顺序：SAVED no-op 先行）/ R5=A / R6 未触发停单（C-A 恒空达成）。
- **审查**：PRE-REVIEW hv2-prereview 两轮（REJECT→delta APPROVE WITH COMMENTS，0 blocker）；CODE-REVIEW hv2-codereview 两轮（0 BL/6 MJ/9 MN→15 项全关→delta APPROVE WITH COMMENTS→NEW-01..05 收口）。教训延续：装配哨兵（§10.27 规则）在本单首次制度化执行并通过审查确认其判别边界（挂载存在探针；单挂=结构保证）。

> **Post-release addendum（2027-01-02，root 代录 human 于闸②会话的裁决，pilot §10.30）**：R1 定稿后、阶段 5 前置闸②真栈验证发现三件仅 live 暴露的缺陷并已修复合入 main（merge `fe27c0f`；独立 delta 评审两轮 REQUEST CHANGES→APPROVE，MJ/MN 全关）：grpcx 显式 120s unary 超时（kratos 默认 1s 曾遮蔽）、review-run 工具 ctx 服务端身份注入、审核指令 must-suspend 语义。账本定性：**R1 的 post-release 修复批次，不另发 R2**（human 认可）；live 口径修订见 `contracts/eval-freeze.md`（本机可复现≠云侧已验证）。gin 侧客户端 1s 对齐以 brief 移交并已在 gin roadmap/open-work 入账。过程偏离如实记：三件修复随闸分支走轻量 delta 评审，未另立 bug-extension packet——入账模板自 §10.32 起约束后续闸内发现。
>
> **观察窗复证 addendum（2027-01-02，root，pilot §10.39/§10.41——OBS-W1）**：本单移交的三项真栈待验面一次起栈全部闭合。① **gin 真栈 UAT E2E 同 head ×2 绿**（`frontend/e2e/admin-ai-turn-action.spec.ts` 4 例×2，rc=0；confirm 链 15.1s/12.8s 在 30s `WithoutCancel` 预算内，Start-fail 断言单次调用且 payload 键={action_id,turn_id}，close-fail 重试收敛 SAVED；绑定 gin `09d7f5bc`/mall-ai `38d19aa`，被测代码面=镜像构建 head，其后仅文档提交 diff 实证）——`cross-repo/bff-ai-timeout.md` 验收条款达成。② mall-ai 默认面正式三轮复证全门 PASS（题级错域 0/15×3；放大 med 0.78/0.77/0.80× ∧ p95 1.68/1.58/1.31×；ai-eval 28/30×3、结构组零失败、rag 5/5×3、pref B3 中位 4/3/3；数值折叠 0047 Release record 观察窗复证记录）。③ rescued/denied 抽查全窗 0/0（不服从率 0/30×3；guardrail 三计数器零增量；无脱敏残留）。环境契约新发现回写 `stack/RUNBOOK.md`：gateway/admin 健康探测指向 8080/8081 gRPC 语义位、实际 /healthz 在 9100，"全 healthy"对二容器不可达（功能等价判据=发布端口 /healthz 200）；全电池规模下日预算撞线复现，复证长跑前清 `ai:usage:<date>:*`。
