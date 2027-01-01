---
id: SPEC-0040
title: AI Runtime v2 阶段 1：Eino 运行时升级与运行时契约基线
status: draft
version: 0.1.0
updated_at: 2027-01-01
owner: lead
change_id: AI-RUNTIME-V2-01
domain: ai
supersedes: []
superseded_by: null
adr: []
---

# Feature Specification: AI Runtime v2 阶段 1：Eino 运行时升级与运行时契约基线

**Feature Branch**: `0040-ai-runtime-v2`
**Created**: 2027-01-01
**Status**: Draft（待 clarify/plan/tasks/approval）
**Input**: 已批准的 AI Runtime v2 设计提案（rev 0.5）、AI-2A 试点方案 §4/§8/§9.4、以及 human 2027-01-01 对提案 §12 决定 1–6 的逐项裁决（记录于 mall-governance `pilots/ai-2a/ai-2a-pilot-plan.md` §10.12）。本 change 为 `AI-RUNTIME-V2-01` / SPEC-0040（阶段 1）；RAG 管线按 §12-5 裁决纳入 v2 但排期为独立阶段 6，不在本阶段实现。

## Change delta

| operation | canonical reference | 变化 | 结果 |
|---|---|---|---|
| ADDED | 新 canonical `ai-runtime`（本 change 起建，v0） | 登记运行时边界与中性契约词汇表：事件类型、消息/历史条目、工具 schema/结果包装、checkpoint 句柄、scope/state 键类型、SearchKnowledge 等对外函数签名；从 SPEC-0007/0009（及 SPEC-0006 相关段）迁出的条款映射须在 clarify/plan 定稿并保留原条款引用，避免第二份长期权威 | pending |
| MODIFIED | 无既有 AC 行为变更 | 阶段 1 不改对外行为；既有 SPEC-0006..0011/0032/0038 AC 作为回归门保持当前有效；任何外部行为变化须回到阶段 2+ 的独立 change/AC 批准 | pending |

> 本阶段不实施阶段 2（SSE v2/真流式）、3（会话 scope）、4（HITL 模型驱动）、5（子 agent 拆分）、6（RAG 管线迁移）；阶段 1 只完成 Eino v0.9.x 升级、runtime 边界与验证基建，为后续阶段建立可回归的基座。

## Clarifications

### Session 2027-01-01

- Q: 模型驱动 HITL 的 interrupt 应发生在 Chat turn 内（A），还是 turn 完成后由 Start 审核运行中产生（B）？ → A: **B**（Chat turn 正常 done 并提交 action；Start 在 turn 完成后运行模型驱动 review agent 并产生 interrupt/checkpoint；confirm/resume 关闭；不改 AI-TA-02/FR-004/Start/confirm/abort 外部契约）
- Q: D4-2：HITL resume 时模型是否允许续跑并产生新输出/工具调用？ → A: **A**（resume 输出抑制，仅作状态终结；保留 FR-005 exact payload 与 FR-012 单 action；矩阵如实记录验证面较窄）
- Q: D4-3：HITL abort 后是否允许以拒绝反馈 resume 让模型改稿？ → A: **A**（不 resume；保持当前 CAS 语义与 AC-AIH-10；拒绝反馈 resume 被写边界否决）
- Q: D4-4：HITL checkpoint 运行态与业务绑定 meta 之间谁是权威、如何防篡改？ → A: **A**（ADK checkpoint 是 agent 运行态权威，旁路 meta 是业务绑定权威；resume 前交叉校验 owner/cas/draft_hash/turn/action，任何不一致/缺失 fail-closed；体积上限、30m TTL、敏感度/重放面在阶段 4 定义）
- Q: D4-5：in-turn interrupt 与终态提交（FR-004/done marker）如何定稿？ → A: **A**（随 D4-1 B，Chat turn 内不产生 interrupt；FR-004/done marker/终态提交语义不变；interrupt 仅发生在 turn 完成后的 Start 审核运行中）

## HITL D4 decisions (stage 4 design constraints, 2027-01-01 clarify)

- 运行边界：**B** — Chat turn 正常完成后，Start 在其审核运行中触发模型驱动 interrupt/checkpoint；不新增活跃 turn，不改 AI-TA-02、FR-004、Start/confirm/abort 外部契约。
- resume：**A** — 抑制模型在 resume 阶段输出/tool_calls/额外 action，仅作状态终结；矩阵/验证宣称按该较窄验证面如实记录。
- abort：**A** — 不 resume；拒绝反馈改稿不采纳；保持 AC-AIH-10 与 CAS 状态机。
- checkpoint 权威：**A** — ADK checkpoint（agent 运行态）与旁路 meta（业务绑定）双层权威，resume 前交叉校验 owner/cas/draft_hash/turn/action，不一致 fail-closed；体积上限、TTL、敏感度/防重放于阶段 4 spec 定稿。
- in-turn interrupt：**A** — 随 D4-1 B，turn 内不产生 interrupt；无 interrupted turn 的终态提交新语义；action/draft 发布窗口保持现有语义。
- 以上为阶段 4 的实现约束；阶段 1 不实现模型驱动 HITL，仅作为 clarify 覆盖与后续设计的已决输入。

## User Scenarios & Testing

### User Story 1 - 现有 AI 能力在升级后行为不变 (Priority: P1)

客户与管理员继续使用现有 AI 对话、购物车/活动草案确认、偏好、反馈、运营简报、知识检索、HITL 审核与错误降级流程；在 Eino 升级后，用户对外可观察行为、错误分类、超时/限流/预算、身份边界与既有 AC 不发生变化。

**Why this priority**: 阶段 1 的代价是升级现役实现；必须先把行为回归零点固定下来，否则后续阶段无法归因。

**Independent Test**: 运行既有 Release AC 回归与全套既有测试；对比升级前录制 fixture 与升级后 replay 事件；对任意差异按行为回归缺陷处理（不得以“升级”为由降级已批准行为）。

**Acceptance Scenarios**:

1. **Given** 既有 AI 配置与依赖正常，**When** 用户使用 Chat、草案确认、偏好、反馈、知识检索、运营简报等现有功能，**Then** 对外行为、事件字段、错误分类与资源边界保持原契约，既有 Release AC 全量回归通过。
2. **Given** provider 故障、限流、超时或 AI 关闭，**When** 请求发生，**Then** 不影响 browse/checkout/payment，既有失败关闭与降级行为不变。
3. **Given** 升级过程中发现 v0.8/v0.9 破坏面超出可等价改造范围，**When** 无法在不改变阶段 1 行为承诺下完成升级，**Then** 停止并回人类裁决，不私自降低目标或改 AC。

### User Story 2 - 运行时边界与中性契约词汇成立 (Priority: P1)

实现者与后续阶段（2–6）可以在不向业务层扩散 Eino/ADK 类型的前提下演进 AI runtime：Eino 类型只存在于 runtime 边界内；事件、消息历史、工具结果、checkpoint、scope/state、检索接口等以中性词汇表表达并版本化。

**Why this priority**: 单一框架边界是后续真流式、scope、模型驱动 HITL、子 agent 与 RAG 的公共基座。

**Independent Test**: 运行架构/import 检查与类型边界测试；在 runtime 之外不得出现 Eino/ADK 类型引用；中性词汇表的类型/语义有可追溯定义。

**Acceptance Scenarios**:

1. **Given** 新增或修改的运行时代码，**When** 执行架构检查，**Then** 非 runtime 包不直接 import `cloudwego/eino`/ADK 类型，不使用 `schema.Message` 或 `adk.*`。
2. **Given** 需要新定义的事件/消息/工具结果/checkpoint/scope/SearchKnowledge 等契约，**When** 实现消费这些概念，**Then** 使用中性词汇表 v0（或在改版本时按契约版本化流程）；词汇表定义与版本可追溯。
3. **Given** 阶段 1 的运行时替换，**When** 检查外部 gRPC/SSE/DB/Redis 等对外契约，**Then** 阶段 1 不改变既有外部契约（C-B SSE v2、C-A 正式版本等保持到对应阶段再评估）。

### User Story 3 - 升级可回归：fixture、场景 mock、conformance 与矩阵 (Priority: P1)

在升级前从 v0.7.13 现役实现录制脱敏 fixture；在 v0.9.x 上升级后 replay 逐事件一致；无网络的 conformance CI 覆盖已声明的模型输出形态；矩阵 v0 记录能力×消息路径结论与 v0.8/v0.9 破坏面清单。

**Why this priority**: 没有可重复的验证证据，升级只是换版本号；这些基建直接决定阶段 2–6 能否可信演进。

**Independent Test**: 在无网络 CI 运行 conformance 套件；对比记录 fixture 的 replay 事件序列；检查矩阵 v0 字段完整性与破坏面清单；确认默认 `AI_PROVIDER=mock` 的对外行为在阶段 1 不变（场景引擎仅 harness 注入）。

**Acceptance Scenarios**:

1. **Given** 升级前从 v0.7.13 现役实现录制的脱敏 fixture，**When** 在 v0.9.x runtime 上 replay，**Then** 输出事件逐项一致；不一致按回归失败处理并有定位证据。
2. **Given** YAML 场景 mock，**When** 运行 conformance，**Then** 覆盖多/并行 tool_calls、乱序/跳号 Index、args 累计/增量/畸形截断 JSON、unknown tool、MaxIterations 逃逸、interrupt、断流等已声明形态，且无需网络。
3. **Given** 阶段 1 默认线上 mock 路径，**When** 场景 mock 引擎只通过 test/eval harness 注入，**Then** `AI_PROVIDER=mock` 的对外可观察行为与升级前一致（默认剧本替换属阶段 2 行为 AC 变更）。
4. **Given** 能力矩阵 v0，**When** 审阅证据，**Then** 至少有“能力×消息路径（schema.Message / AgenticMessage）”行、结论列（已验证/支持未用/不支持需自研）、最后 live 验证日期与 owner/触发节奏字段，并列出 v0.8/v0.9 已知破坏面。

### User Story 4 - 治理决定落地且可审计 (Priority: P2)

批准的重做授权、SPEC-0039/ADR-0056 supersede（§7a 完整包）、Phase 10 证据门改写与 known gaps 债务规则在本阶段按各仓规则落地，决策可追溯，不把未决项带入后续阶段。

**Why this priority**: 阶段 1 是行为切换前的基座；治理债务若留到实现中会变成无主假设。

**Independent Test**: 检查新 ADR、被 supersede 的 Spec/ADR 指针、SPEC-0007 §4.1/§9、specs/README/ADRs 索引与 known gaps 分类记录；确认无未记录偏离。

**Acceptance Scenarios**:

1. **Given** human 已批准 §12-1..3 与 §12-6，**When** 阶段 1 交付审查，**Then** 对应 ADR（重做授权、SPEC-0039/ADR-0056 supersede、Phase 10 证据门改写）存在且状态/链接正确；§7a 六步清单逐项有记录。
2. **Given** 过期 known gaps，**When** 进入本阶段 plan，**Then** 每条属于本阶段的 gap 已显式判为继承/关闭/顺延并记录 owner/expiry；未判定不进入 plan。

### Edge Cases

- v0.8 callback→Middleware 变更、`AgentMiddleware` 废弃，v0.9 `WrapModel` 工具列表修改在 checkpoint/resume 中不继承，`AgenticMessage` 与 `schema.Message` 路径并存：矩阵必须如实列出并对应到 conformance 用例/计划；不得静默忽略。
- fixture 脱敏边界：除模型输出形态外，system prompt 版本占位、工具结果内容掩码/哈希、用户文本不落盘；不得把 demo 外真实数据写入 fixture。
- 升级回滚：整版本回退时 v2 已写状态的可读性需按切换语义披露；阶段 1 未改对外契约但不得假设旧新 pod 可互读未知状态。
- 既有 HITL checkpoint（payload 级）与 session history 的存储格式兼容/失效策略须在 clarify/plan 定稿（见 Known Gaps）。
- 默认 mock 行为改变、provider 错误消息变化、事件顺序/字段变化均视为对外行为回归，即使测试断言未覆盖也应停下评估。

## Requirements

### Functional Requirements

- **FR-001**: 阶段 1 MUST 将 AI 运行时升级到提案指定的 Eino v0.9.x（含相关 v0.8/v0.9 破坏面改造），并保持提案 §2 不变量与既有 Release AC 行为不变；若破坏面超出等价改造范围，MUST 停止回人类裁决。
- **FR-002**: 运行时边界 MUST 为单一框架边界：非 runtime 包不得直接引用 Eino/ADK 类型（含 `schema.Message`、`adk.*`）；以机械架构检查保证。
- **FR-003**: MUST 定义并版本化中性契约词汇表 v0（事件类型、消息/历史条目、工具 schema 与结果包装、checkpoint 句柄、scope/state 键类型、SearchKnowledge 等对外函数签名），并在 clarify/plan 定稿其与 SPEC-0007/0009（及 SPEC-0006 相关段）的条款映射；不得成为第二份长期权威。
- **FR-004**: 升级前 MUST 从 v0.7.13 现役实现录制脱敏 fixture；升级后 v0.9.x replay MUST 逐事件一致；fixture 脱敏字段清单与存储位置遵守提案 §5-2 与宪法提交边界。
- **FR-005**: MUST 提供仅经 test/eval harness 注入的 YAML 场景 mock 引擎，覆盖提案列出的模型输出形态；不得改变阶段 1 默认 `AI_PROVIDER=mock` 对外行为。
- **FR-006**: MUST 提供无网络 conformance 套件与能力矩阵 v0（含能力×消息路径、结论、最后 live 验证日期/owner/触发节奏、v0.8/v0.9 破坏面清单）；矩阵为证据交付物，不等同 canonical 行为契约。
- **FR-007**: 本 change MUST 包含“切换与回滚”节，逐项定稿提案 §6 的在途状态（active turn/lease、未 claim `ai:action`、`draft_cart`、HITL checkpoint、会话历史、usage/预算/feedback、RAG alias/pointer）处置与回滚演练口径；不允许“混布互读”未定义行为。
- **FR-008**: 治理交付 MUST 完成 §12-1..3 对应 ADR、§7a SPEC-0039/ADR-0056 supersede 完整包（含 AI-CSB-01..06 去向、SPEC-0007 §4.1/§9 同步、索引更新与悬崖等效披露）、§12-6 known gaps 分类；跨仓改动按各仓人类批准/合入门执行。
- **FR-009**: 阶段 1 MUST NOT 实施 RAG 管线迁移（按 §12-5 批准纳入 v2 但排期阶段 6 `AI-RAG-PIPELINE-01`）；阶段 1 不改变检索/排序/RAG 运行行为，须记录该范围决定。
- **FR-010**: 阶段 1 MUST NOT 改变 C-A/C-B 正式契约对外行为（事件协议 v2/真流式/默认 mock 剧本替换等属阶段 2；scope 属阶段 3；HITL 模型驱动属阶段 4；子 agent 属阶段 5）；不新增兼容层/flag 回退；回滚=整版本回退。
- **FR-011**: 行为变更必须有测试；本阶段回归 MUST 覆盖既有 Release AC、真实 Redis seam、真实 gRPC 服务入口与竞态；高风险门后续按规范执行。不得以单测/静态检查替代真实行为验证。
- **FR-012**: 安全与数据边界 MUST 保持不变：身份只来自服务端、工具只读与 draft→confirm→业务 RPC、RAG 版本化、API key/敏感配置不入库；fixture/测试数据须脱敏。
- **FR-013**: 阶段 1 提交/发布 MUST 遵守 WIP=1、无未记录偏离、按 2A 跨仓契约/版本流程；SPEC-0040 经 human 批准前不得实施代码。

### Key Entities

- **Runtime 边界**：唯一允许接触 Eino/ADK 的运行时包与其对外中性接口。
- **中性契约词汇表 v0**：事件、消息/历史、工具结果、checkpoint 句柄、scope/state 与 SearchKnowledge 接口的版本化定义。
- **Fixture / Replay**：升级前录制的脱敏模型输出样本与升级后逐事件一致性证据。
- **场景 mock 引擎**：仅用于测试/eval harness 的 YAML 场景注入器，不改变阶段 1 默认 mock 行为。
- **能力矩阵 v0**：能力×消息路径的证据表与破坏面清单（非 canonical 本体）。

## Success Criteria

- **SC-001**: 既有 Release AC 全量回归通过；阶段 1 对外可观察行为无未批准变化（Chat、草案/HITL、偏好、反馈、知识检索、运营简报、错误分类与资源边界）。
- **SC-002**: 升级前录制 fixture 在 v0.9.x replay 逐事件一致（目标 100%；任何差异有失败证据并被修复或按回归缺陷处理）。
- **SC-003**: conformance CI 在无网络环境通过，覆盖提案列出的全部模型输出形态类别；默认 `AI_PROVIDER=mock` 对外行为不变。
- **SC-004**: 架构检查证明 runtime 外 0 处 Eino/ADK 类型引用。
- **SC-005**: 能力矩阵 v0 包含要求的行/列字段与 v0.8/v0.9 破坏面清单，能被 reviewer 直接审阅。
- **SC-006**: 切换/回滚节完成，在途状态逐项有处置结论，回退演练有证据或明确的 N/A+理由。
- **SC-007**: ADR/§7a supersede/known gaps 分类/索引与指针交付完成并被相应人类门批准；无未记录偏离。

## Assumptions

- 已批准的提案 rev 0.5 与试点方案是输入；§12-1..6 的人类裁决已记录于 mall-governance 试点 §10.12。
- 阶段 1 不改变对外行为，因此不需要新的 C-A/C-B 公开契约版本；内部中性词汇表按契约版本化流程管理，SSE 事件 v2 留在阶段 2。
- live 环境证据按 §12-4 选项 A 作为 known limitation；不阻断阶段 1 Release，但非生产范围/未覆盖项须如实披露。
- RAG 管线按 §12-5 选“做”，但排期在阶段 6；阶段 1 不改变 RAG 行为与运行模型。
- 阶段 1 采用直接切换+整版本回滚，不保留旧路径兼容层；在途状态处置须按 FR-007 定稿。

## Known Gaps / Clarifications（进入 plan 前需关闭）

以下为提案 §8/§11、试点 §8 与 SPEC-0040 clarify 必须覆盖的开放问题；未关闭前不得进入 plan/implement：

1. ✅ **D4 HITL 四问 + D4-5（已在 2027-01-01 clarify 定稿）**：B / A / A / A / A，见 `Clarifications` 与 `HITL D4 decisions`；阶段 4 实现，阶段 1 仅作为已决输入记录。
2. **阶段 1 在途状态与混布处置**：active turn/lease、未 claim action、draft_cart、HITL checkpoint、会话历史、usage/预算/feedback、RAG alias/pointer 在升级滚动窗口的逐项“跨切可用”或“fail-closed+披露”结论；Eino checkpoint/session 格式是否受升级影响；回退演练方案。
3. **ai-runtime canonical 条款映射**：从 SPEC-0007/0009（及 SPEC-0006 相关段）迁出的条款/AC 逐条双向映射与 partial supersede 方式，保证不产生第二份长期权威。
4. **验证基建具体口径**：fixture 录制环境（无真实模型时如何取得 v0.7.13 录制样本）、脱敏字段清单与 fixture 提交路径/保留策略；场景 mock YAML 语法与 conformance 覆盖边界；能力矩阵字段值、owner/触发节奏。
5. **既有 known gaps 逐条分类**：按 §9 规则列出属于阶段 1 的过期 gap（继承/关闭/顺延 + owner/expiry），形成一次快照。
6. **决策 §12 实施的跨仓边界**：SPEC-0039/ADR-0056 历史记录在 gin、canonical 在 mall-ai；§7a 六步与 Phase 10 ADR/超权威记录的具体提交归属与 human 批准顺序。

## Out of Scope

- 真流式/SSE 事件协议 v2/默认 mock 剧本替换（阶段 2）；会话 scope 键切换（阶段 3）；模型驱动 HITL 实现（阶段 4）；入口分发+域子 agent（阶段 5）；RAG 管线迁移实现（按 §12-5 做，阶段 6）。
- 新的 C-A/C-B 公开版本、生产放量、非 dev live 模型证据门（§12-4 选 A 为 known limitation）。
- 旧实现兼容层、双路径并行、长期 flag 回退。
