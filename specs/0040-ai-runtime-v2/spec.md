---
id: SPEC-0040
title: AI Runtime v2 阶段 1：Eino 运行时升级与运行时契约基线
status: approved
version: 1.0.1
updated_at: 2027-01-01
owner: lead
approved_by: human
approved_at: 2027-01-01
change_id: AI-RUNTIME-V2-01
domain: ai
supersedes: []
superseded_by: null
adr: []
---

# Feature Specification: AI Runtime v2 阶段 1：Eino 运行时升级与运行时契约基线

**Feature Branch**: `0040-ai-runtime-v2`
**Created**: 2027-01-01
**Status**: Released 1.0.0（human 2027-01-01 批准并指定 Release；Release `AI-RUNTIME-V2-01-R1`）
**Input**: 已批准的 AI Runtime v2 设计提案（rev 0.5）、AI-2A 试点方案 §4/§8/§9.4、以及 human 2027-01-01 对提案 §12 决定 1–6 的逐项裁决（记录于 mall-governance `pilots/ai-2a/ai-2a-pilot-plan.md` §10.12）。本 change 为 `AI-RUNTIME-V2-01` / SPEC-0040（阶段 1）；RAG 管线按 §12-5 裁决纳入 v2 但排期为独立阶段 6，不在本阶段实现。

## Change delta

| operation | canonical reference | 变化 | 结果 |
|---|---|---|---|
| ADDED | 新 canonical `ai-runtime`（本 change 起建，v0） | 登记运行时边界与中性契约词汇表：事件类型、消息/历史条目、工具 schema/结果包装、checkpoint 句柄、scope/state 键类型、SearchKnowledge 等对外函数签名；从 SPEC-0007/0009（及 SPEC-0006 相关段）迁出的条款映射须在 clarify/plan 定稿并保留原条款引用，避免第二份长期权威 | merged 2027-01-01 in Release `AI-RUNTIME-V2-01-R1`; `ai-runtime` canonical v0 = SPEC-0040；实现词汇表在 `internal/ai/runtime/contract`（部分字段为后续阶段保留，见 contract 文档） |
| MODIFIED | 无既有 AC 行为变更 | 阶段 1 不改对外行为；既有 SPEC-0006..0011/0032/0038 AC 作为回归门保持当前有效；任何外部行为变化须回到阶段 2+ 的独立 change/AC 批准 | verified 2027-01-01 in Release `AI-RUNTIME-V2-01-R1`: no external behavior change; existing ACs remain current；本地验证通过，fixture C / live A 限制如实披露 |

> 本阶段不实施阶段 2（SSE v2/真流式）、3（会话 scope）、4（HITL 模型驱动）、5（子 agent 拆分）、6（RAG 管线迁移）；阶段 1 只完成 Eino v0.9.x 升级、runtime 边界与验证基建，为后续阶段建立可回归的基座。

## Clarifications

### Session 2027-01-01

- Q: 模型驱动 HITL 的 interrupt 应发生在 Chat turn 内（A），还是 turn 完成后由 Start 审核运行中产生（B）？ → A: **B**（Chat turn 正常 done 并提交 action；Start 在 turn 完成后运行模型驱动 review agent 并产生 interrupt/checkpoint；confirm/resume 关闭；不改 AI-TA-02/FR-004/Start/confirm/abort 外部契约）
- Q: D4-2：HITL resume 时模型是否允许续跑并产生新输出/工具调用？ → A: **A**（resume 输出抑制，仅作状态终结；保留 FR-005 exact payload 与 FR-012 单 action；矩阵如实记录验证面较窄）
- Q: D4-3：HITL abort 后是否允许以拒绝反馈 resume 让模型改稿？ → A: **A**（不 resume；保持当前 CAS 语义与 AC-AIH-10；拒绝反馈 resume 被写边界否决）
- Q: D4-4：HITL checkpoint 运行态与业务绑定 meta 之间谁是权威、如何防篡改？ → A: **A**（ADK checkpoint 是 agent 运行态权威，旁路 meta 是业务绑定权威；resume 前交叉校验 owner/cas/draft_hash/turn/action，任何不一致/缺失 fail-closed；体积上限、30m TTL、敏感度/重放面在阶段 4 定义）
- Q: D4-5：in-turn interrupt 与终态提交（FR-004/done marker）如何定稿？ → A: **A**（随 D4-1 B，Chat turn 内不产生 interrupt；FR-004/done marker/终态提交语义不变；interrupt 仅发生在 turn 完成后的 Start 审核运行中）

- Q: 阶段 1 的部署切换与在途状态策略选哪种？ → A: **A**（排空后原子换版 + 状态按类披露：不改对外契约/键名；active turn/lease 断流披露，未 claim action 与 draft_cart 保持，usage/偏好/feedback 保持，HITL checkpoint 与新格式不兼容时 fail-closed 重出草案，会话历史按兼容性跨切或一次性作废并披露，RAG alias/pointer 阶段 1 不改；回滚=整版本回退并披露不可读新状态）
- Q: 阶段 1 是否建立并登记 ai-runtime canonical v0？ → A: **A**（阶段 1 起建 ai-runtime canonical v0：仅运行时边界与中性契约词汇表；现有 SPEC-0006/0007/0009 行为 AC 暂不变，clarify/plan 写清双向映射与后续 partial supersede；经 human Spec 批准后登记 inventory）
- Q: 阶段 1 升级前 fixture 如何录制？ → A: **C**（不录 fixture；仅无网络 YAML 场景 mock + 既有测试/Release AC 回归；真模型 fixture/live 证据按 §12-4 A 为 known limitation；fixture replay 提案出口条件由 human 2027-01-01 明确豁免，不声称已验证）
- Q: 阶段 1 对过期 known gaps 采用哪种分类/继承方案？ → A: **A**（阶段 1 继承 SPEC-0009 #1/#2/#3、SPEC-0007 #4、SPEC-0006 #1/#3 的验证义务；其余按对应阶段顺延：0006 #2→阶段4、#4/#5→后续 BFF/权限 change；0007 #1/#2/#3→阶段2/3；0008 #1-4→阶段6；0010 #1-6→阶段5/独立 OpsBrief；0011 各条→阶段2/5；owner=lead，expiry=对应阶段 Release；写入 open-work 快照）
- Q: §7a supersede 完整包与三份 ADR 是否纳入 SPEC-0040 阶段 1？ → A: **A**（纳入阶段 1 并两仓各自独立提交：mall-ai 新 ADR 册 ADR-0001+、SPEC-0007 §4.1/§9/specs README；gin 更新 SPEC-0039 frontmatter/ADR-0056 状态/ADR 索引/roadmap-status/open-work；分别分支/评审/人类批准/合入，交叉只留指针）

## HITL D4 decisions (stage 4 design constraints, 2027-01-01 clarify)

- 运行边界：**B** — Chat turn 正常完成后，Start 在其审核运行中触发模型驱动 interrupt/checkpoint；不新增活跃 turn，不改 AI-TA-02、FR-004、Start/confirm/abort 外部契约。
- resume：**A** — 抑制模型在 resume 阶段输出/tool_calls/额外 action，仅作状态终结；矩阵/验证宣称按该较窄验证面如实记录。
- abort：**A** — 不 resume；拒绝反馈改稿不采纳；保持 AC-AIH-10 与 CAS 状态机。
- checkpoint 权威：**A** — ADK checkpoint（agent 运行态）与旁路 meta（业务绑定）双层权威，resume 前交叉校验 owner/cas/draft_hash/turn/action，不一致 fail-closed；体积上限、TTL、敏感度/防重放于阶段 4 spec 定稿。
- in-turn interrupt：**A** — 随 D4-1 B，turn 内不产生 interrupt；无 interrupted turn 的终态提交新语义；action/draft 发布窗口保持现有语义。
- 以上为阶段 4 的实现约束；阶段 1 不实现模型驱动 HITL，仅作为 clarify 覆盖与后续设计的已决输入。

## Stage-1 clarify decisions (2027-01-01)

- **切换/回滚（A）**：排空后原子换版（AI 可选面短暂不可用可接受）；在途状态按类披露：active turn/lease 断流属披露项，未 claim `ai:action` 与 `draft_cart` 保持既有键/语义，usage/预算/feedback/偏好保持，HITL checkpoint 若新格式不兼容则 fail-closed 重出草案并披露，会话历史按升级兼容性选择跨切或一次性作废并披露，RAG alias/pointer 阶段 1 不改；回滚=整版本回退并披露 v2 已写键不可读的后果。
- **ai-runtime canonical（A）**：阶段 1 起建并登记 `ai-runtime` canonical v0，范围=运行时边界+中性契约词汇表 v0；既有 SPEC-0006/0007/0009 行为 AC 暂不变，clarify/plan 记录双向映射；后续阶段逐条 partial supersede；Human Spec 批准后更新 `specs/README.md` canonical inventory。
- **fixture（C）**：不录制升级前 fixture；阶段 1 仅做无网络 YAML 场景 mock + 既有测试/Release AC 回归；真模型 fixture/live 证据按 §12-4 A 列 known limitation；**提案阶段 1 出口的 fixture replay 条件由 human 2027-01-01 明确豁免**，不得宣称已验证。
- **known gaps（A）**：阶段 1 继承验证相关 gaps：SPEC-0009 #1/#2/#3、SPEC-0007 #4、SPEC-0006 #1/#3（由阶段 1 验证基建/回归承担）；其余按对应阶段顺延（0006 #2→阶段4；#4/#5→后续 BFF/权限 change；0007 #1/#2/#3→阶段2/3；0008 #1-4→阶段6；0010 #1-6→阶段5/独立 OpsBrief；0011→阶段2/5）；owner=lead，expiry=对应阶段 Release；一次快照写入 open-work。
- **§7a/ADR 归属（A）**：纳入阶段 1；mall-ai 与 gin 各自独立分支、PR、评审、人类批准/合入；mall-ai 新 ADR 册从 0001 起，§7a 六步含 AI-CSB-01..06 去向、SPEC-0007 §4.1/§9 同步、索引与悬崖等效披露。

## User Scenarios & Testing

### User Story 1 - 现有 AI 能力在升级后行为不变 (Priority: P1)

客户与管理员继续使用现有 AI 对话、购物车/活动草案确认、偏好、反馈、运营简报、知识检索、HITL 审核与错误降级流程；在 Eino 升级后，用户对外可观察行为、错误分类、超时/限流/预算、身份边界与既有 AC 不发生变化。

**Why this priority**: 阶段 1 的代价是升级现役实现；必须先把行为回归零点固定下来，否则后续阶段无法归因。

**Independent Test**: 运行既有 Release AC 回归与全套既有测试；按 clarify C 不录制/不依赖 fixture replay；对任何既有行为回归按缺陷处理（不得以“升级”为由降级已批准行为）。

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

### User Story 3 - 升级可回归：场景 mock、conformance 与矩阵 (Priority: P1)

按 2027-01-01 clarify 选择 C：阶段 1 不录制升级前 fixture；通过无网络 YAML 场景 mock、conformance CI、既有测试/Release AC 回归与能力矩阵 v0（`specs/0040-ai-runtime-v2/matrix.md`）提供可重复验证证据；真模型 fixture/live 证据列为 known limitation。

**Why this priority**: 没有可重复的验证证据，升级只是换版本号；这些基建直接决定阶段 2–6 能否可信演进。

**Independent Test**: 在无网络 CI 运行 conformance 套件；检查矩阵 v0 字段完整性与破坏面清单；确认默认 `AI_PROVIDER=mock` 的对外行为在阶段 1 不变（场景引擎仅 harness 注入）；确认未声称 fixture replay/live 已验证。

**Acceptance Scenarios**:

1. **Given** YAML 场景 mock，**When** 运行 conformance，**Then** 覆盖多/并行 tool_calls、乱序/跳号 Index、args 累计/增量/畸形截断 JSON、unknown tool、MaxIterations 逃逸、interrupt、断流等已声明形态，且无需网络。
2. **Given** 阶段 1 默认线上 mock 路径，**When** 场景 mock 引擎只通过 test/eval harness 注入，**Then** `AI_PROVIDER=mock` 的对外可观察行为与升级前一致（默认剧本替换属阶段 2 行为 AC 变更）。
3. **Given** 能力矩阵 v0，**When** 审阅证据，**Then** 至少有“能力×消息路径（schema.Message / AgenticMessage）”行、结论列（已验证/支持未用/不支持需自研）、最后 live 验证日期与 owner/触发节奏字段，并列出 v0.8/v0.9 已知破坏面。
4. **Given** 本阶段未录 fixture 且 live 证据按 §12-4 选 A 为 known limitation，**When** 审查证据，**Then** 明确标注验证限制/豁免，不声称 fixture replay 或 live 已验证。

### User Story 4 - 治理决定落地且可审计 (Priority: P2)

批准的重做授权、SPEC-0039/ADR-0056 supersede（§7a 完整包）、Phase 10 证据门改写与 known gaps 债务规则在本阶段按各仓规则落地，决策可追溯，不把未决项带入后续阶段。

**Why this priority**: 阶段 1 是行为切换前的基座；治理债务若留到实现中会变成无主假设。

**Independent Test**: 检查新 ADR、被 supersede 的 Spec/ADR 指针、SPEC-0007 §4.1/§9、specs/README/ADRs 索引与 known gaps 分类记录；确认无未记录偏离。

**Acceptance Scenarios**:

1. **Given** human 已批准 §12-1..3 与 §12-6，**When** 阶段 1 交付审查，**Then** 对应 ADR（重做授权、SPEC-0039/ADR-0056 supersede、Phase 10 证据门改写）存在且状态/链接正确；§7a 六步清单逐项有记录。
2. **Given** 过期 known gaps，**When** 进入本阶段 plan，**Then** 每条属于本阶段的 gap 已显式判为继承/关闭/顺延并记录 owner/expiry；未判定不进入 plan。

### Edge Cases

- v0.8 callback→Middleware 变更、`AgentMiddleware` 废弃，v0.9 `WrapModel` 工具列表修改在 checkpoint/resume 中不继承，`AgenticMessage` 与 `schema.Message` 路径并存：矩阵必须如实列出并对应到 conformance 用例/计划；不得静默忽略。
- fixture 在本阶段被明确豁免（选择 C）；若后续补录，仍须遵守脱敏规则（system prompt 版本占位、工具结果掩码/哈希、用户文本不落盘），且不得追认为本阶段证据。
- 升级回滚：整版本回退时 v2 已写状态的可读性需按切换语义披露；阶段 1 未改对外契约但不得假设旧新 pod 可互读未知状态。
- 既有 HITL checkpoint（payload 级）与会话历史的存储格式兼容/失效策略按 clarify A：HITL checkpoint 新格式不兼容时 fail-closed 重出草案并披露；会话历史按升级兼容性跨切或一次性作废并披露；具体落实在 plan/tasks。
- 默认 mock 行为改变、provider 错误消息变化、事件顺序/字段变化均视为对外行为回归，即使测试断言未覆盖也应停下评估。

## Requirements

### Functional Requirements

- **FR-001**: 阶段 1 MUST 将 AI 运行时升级到提案指定的 Eino v0.9.x（含相关 v0.8/v0.9 破坏面改造），并保持提案 §2 不变量与既有 Release AC 行为不变；若破坏面超出等价改造范围，MUST 停止回人类裁决。
- **FR-002**: 运行时边界 MUST 为单一框架边界：非 runtime 包不得直接引用 Eino/ADK 类型（含 `schema.Message`、`adk.*`）；以机械架构检查保证。
- **FR-003**: MUST 定义并版本化中性契约词汇表 v0（事件类型、消息/历史条目、工具 schema 与结果包装、checkpoint 句柄、scope/state 键类型、SearchKnowledge 等对外函数签名），并在 clarify/plan 定稿其与 SPEC-0007/0009（及 SPEC-0006 相关段）的条款映射；不得成为第二份长期权威。
- **FR-004**: 阶段 1 **不录制升级前 fixture**（human 2027-01-01 clarify 选择 C）；出口验证使用无网络 YAML 场景 conformance 与既有测试/Release AC 回归；真模型 fixture/live 证据按 §12-4 A 记为 known limitation；提案阶段 1 的 fixture replay 出口条件为本阶段明确豁免，不得声称已验证。
- **FR-005**: MUST 提供仅经 test/eval harness 注入的 YAML 场景 mock 引擎，覆盖提案列出的模型输出形态；不得改变阶段 1 默认 `AI_PROVIDER=mock` 对外行为。
- **FR-006**: MUST 提供无网络 conformance 套件与能力矩阵 v0（含能力×消息路径、结论、最后 live 验证日期/owner/触发节奏、v0.8/v0.9 破坏面清单）；矩阵为证据交付物，不等同 canonical 行为契约。
- **FR-007**: 本 change MUST 采用 2027-01-01 clarify 的切换/回滚决定（A）：排空后原子换版；在途状态按类披露——active turn/lease 断流属披露，未 claim `ai:action` 与 `draft_cart` 保持既有键/语义，usage/预算/feedback/偏好保持，HITL checkpoint 若新格式不兼容则 fail-closed 重出草案，会话历史按兼容性跨切或一次性作废并披露，RAG alias/pointer 阶段 1 不改；回滚=整版本回退并披露不可读新状态；不允许未定义混布互读。
- **FR-008**: 治理交付 MUST 完成 §12-1..3 对应 ADR、§7a SPEC-0039/ADR-0056 supersede 完整包（含 AI-CSB-01..06 去向、SPEC-0007 §4.1/§9 同步、索引更新与悬崖等效披露）、§12-6 known gaps 分类；按 clarify A，两仓各自独立分支/评审/人类批准/合入（mall-ai 新 ADR 册 ADR-0001+，gin 更新 SPEC-0039/ADR-0056/索引/roadmap/open-work），交叉只留指针。
- **FR-009**: 阶段 1 MUST NOT 实施 RAG 管线迁移（按 §12-5 批准纳入 v2 但排期阶段 6 `AI-RAG-PIPELINE-01`）；阶段 1 不改变检索/排序/RAG 运行行为，须记录该范围决定。
- **FR-010**: 阶段 1 MUST NOT 改变 C-A/C-B 正式契约对外行为（事件协议 v2/真流式/默认 mock 剧本替换等属阶段 2；scope 属阶段 3；HITL 模型驱动属阶段 4；子 agent 属阶段 5）；不新增兼容层/flag 回退；回滚=整版本回退。
- **FR-011**: 行为变更必须有测试；本阶段回归 MUST 覆盖既有 Release AC、真实 Redis seam、真实 gRPC 服务入口与竞态；高风险门后续按规范执行。不得以单测/静态检查替代真实行为验证。
- **FR-012**: 安全与数据边界 MUST 保持不变：身份只来自服务端、工具只读与 draft→confirm→业务 RPC、RAG 版本化、API key/敏感配置不入库；fixture/测试数据须脱敏。
- **FR-013**: 阶段 1 提交/发布 MUST 遵守 WIP=1、无未记录偏离、按 2A 跨仓契约/版本流程；SPEC-0040 经 human 批准前不得实施代码。
- **FR-014**: 阶段 1 MUST 起建并登记 `ai-runtime` canonical v0（范围=运行时边界+中性契约词汇表 v0；既有 SPEC-0006/0007/0009 行为 AC 暂不变，clarify/plan 记录双向映射；human Spec 批准后更新 specs/README canonical inventory）；后续阶段逐条 partial supersede。

### Key Entities

- **Runtime 边界**：唯一允许接触 Eino/ADK 的运行时包与其对外中性接口。
- **中性契约词汇表 v0**：事件、消息/历史、工具结果、checkpoint 句柄、scope/state 与 SearchKnowledge 接口的版本化定义。
- **验证证据边界**：阶段 1 不录 fixture（human 2027-01-01 选择 C）；仅 YAML 场景 conformance、既有测试/Release AC 回归与矩阵 v0 作为证据，live/fixture 记 known limitation。
- **场景 mock 引擎**：仅用于测试/eval harness 的 YAML 场景注入器，不改变阶段 1 默认 mock 行为。
- **能力矩阵 v0**：能力×消息路径的证据表与破坏面清单（非 canonical 本体）。

## Success Criteria

- **SC-001**: 既有 Release AC 全量回归通过；阶段 1 对外可观察行为无未批准变化（Chat、草案/HITL、偏好、反馈、知识检索、运营简报、错误分类与资源边界）。
- **SC-002**: 按 human 2027-01-01 clarify 选择 C，阶段 1 不录 fixture；不把 fixture replay 作为已验证出口（提案该出口条件已明确豁免），真模型 fixture/live 证据在 known limitation 中如实披露。
- **SC-003**: 无网络 YAML 场景 conformance CI 通过，覆盖提案列出的全部模型输出形态类别；既有 Release AC 回归通过；默认 `AI_PROVIDER=mock` 对外行为不变。
- **SC-004**: 架构检查证明 runtime 外 0 处 Eino/ADK 类型引用。
- **SC-005**: 能力矩阵 v0 包含要求的行/列字段与 v0.8/v0.9 破坏面清单，能被 reviewer 直接审阅。
- **SC-006**: 切换/回滚节完成，在途状态逐项有处置结论，回退演练有证据或明确的 N/A+理由。
- **SC-007**: ADR/§7a supersede/known gaps 分类/索引与指针交付完成并被相应人类门批准；无未记录偏离。

## Assumptions

- 已批准的提案 rev 0.5 与试点方案是输入；§12-1..6 的人类裁决已记录于 mall-governance 试点 §10.12。
- 阶段 1 不改变对外行为，因此不需要新的 C-A/C-B 公开契约版本；内部中性词汇表按契约版本化流程管理，SSE 事件 v2 留在阶段 2。
- live 环境证据按 §12-4 选项 A 作为 known limitation；不阻断阶段 1 Release，但非生产范围/未覆盖项须如实披露。
- RAG 管线按 §12-5 选“做”，但排期在阶段 6；阶段 1 不改变 RAG 行为与运行模型。
- 阶段 1 采用直接切换+整版本回滚，不保留旧路径兼容层；在途状态处置已按 clarify 决定 A 写成 FR-007。
- eino-ext 策略（2027-01-01 human 决定）：采用 **A**——eino v0.9.24 + 最新 eino-ext/openai v0.1.13 通过 Go MVS 组合，适配器限定在 runtime 内，补构造/流/工具/回归测试；无官方 v0.9 配套版本，如实测不兼容则停下回人类（B 自研适配器/C 等上游为备选）。
- 2027-01-01 clarify 已裁决：D4=B/A/A/A/A；切换/回滚 A；ai-runtime canonical A；fixture C（豁免）；known gaps A；§7a 两仓独立提交 A。

## Known Gaps / Clarifications（全部已关闭，2027-01-01 clarify）

以下六项已由 human 在 clarify 中逐项裁决并写回 `Clarifications` / `Stage-1 clarify decisions`：
1. ✅ **D4 HITL 四问 + D4-5**：B / A / A / A / A（阶段 4 实现，阶段 1 记录为已决输入）。
2. ✅ **阶段 1 在途状态/切换回滚**：A（排空后原子换版；按类披露；HITL checkpoint 不兼容 fail-closed；回滚整版本回退）。
3. ✅ **ai-runtime canonical**：A（阶段 1 起建 v0；只登记边界/词汇；既有 AC 暂不变；后续 partial supersede）。
4. ✅ **验证基线与 fixture**：C（不录 fixture；YAML 场景 + 既有测试/Release AC；live/fixture 记 known limitation；fixture 出口豁免）。
5. ✅ **known gaps 分类**：A（阶段 1 继承 SPEC-0009 #1/#2/#3、SPEC-0007 #4、SPEC-0006 #1/#3；其余按阶段顺延；owner lead/expiry=对应阶段 Release；写入 open-work 快照）。
6. ✅ **§7a/ADR 跨仓归属**：A（纳入阶段 1；两仓各自独立分发/评审/批准/合入；mall-ai ADR-0001+，gin 更新 SPEC-0039/ADR-0056/索引/roadmap/open-work）。

**仍存在的已知限制（不是未决问题）**：无升级前真模型 fixture；live provider 证据按 §12-4 A 为 known limitation；Eino v0.8/v0.9 破坏面若超出等价改造范围按 FR-001 回人类裁决。

## Out of Scope

- 真流式/SSE 事件协议 v2/默认 mock 剧本替换（阶段 2）；会话 scope 键切换（阶段 3）；模型驱动 HITL 实现（阶段 4）；入口分发+域子 agent（阶段 5）；RAG 管线迁移实现（按 §12-5 做，阶段 6）。
- 新的 C-A/C-B 公开版本、生产放量、非 dev live 模型证据门（§12-4 选 A 为 known limitation）。
- 旧实现兼容层、双路径并行、长期 flag 回退。

## Release record

| 项 | 值 |
|---|---|
| release_id | `AI-RUNTIME-V2-01-R1` |
| approved_by | human |
| approved_at | 2027-01-01 |
| source | SPEC-0040 / ADR-0001、ADR-0002、ADR-0003；human 2027-01-01 批准 SPEC/ADR 与 Release。Release 批准由 human 在本会话 ask-question 明确作出（批准两仓合入；授权作者记录其 Release 批准；豁免实施前预审并接受 retrospective 设计审查；关闭 6 个继承 known gaps），作者据此记录，不构成自批 |
| scope | 阶段 1：Eino 升 v0.9.24；`internal/ai/runtime` 单一边界与中性契约词汇表 v0；harness-only YAML 场景 mock、无网络 conformance、能力矩阵 v0；§7a（SPEC-0039/ADR-0056 supersede/adr 册/known gaps 分类/open-work 快照）；不改 C-A/C-B、SSE、proto/schema、Redis 键/TTL、RAG 运行行为；RAG 管线留阶段 6 |
| merged canonical | mall-ai main merge `d2dbf53`（branch `0040-ai-runtime-v2` @ `6cd9a1b`）；gin main merge `19c82d91`（branch `0040-spec0039-supersede-pointers` @ `2923f03d`）。`specs/README.md` 登记 `ai-runtime` canonical v0 = SPEC-0040；SPEC-0006 v1.2.1、SPEC-0007 v1.2.2、SPEC-0009 v1.0.1 关闭阶段 1 继承 known gaps |
| verification | 验证代码 HEAD `6cd9a1b`：`make verify` PASS、`make runtime-conformance` PASS、`go test -race ./internal/services/ai ./internal/ai/runtime/...` PASS、真实 Redis Stack 套件 PASS、阶段 1 gap 定向 Redis 测试 PASS（limiter window/fail-closed、usage per-user/global、draft Get/Complete）；真实 gRPC bufconn Chat 流 + SearchKnowledge 测试 PASS；gin BFF `TestAIChatMapsAIStreamUnavailable` PASS。独立代码/测试审查（reviewer-0040，独立上下文）结论 implementation APPROVE WITH COMMENTS，后续 delta review 确认无技术 blocker；独立 retrospective design review（reviewer-0040-design，独立上下文）ACCEPT WITH COMMENTS，findings 已在 `44810c5` 前处理；reviewer-owned checklist 18/18 已补记（retrospective）。证据在 `.tmp/review/AI-RUNTIME-V2-01/`（不提交；Release 后已按 AGENTS 清理） |
| known_limitation | 升级前 fixture 录制/replay 由 human clarify C 明确豁免；真实 provider live 未运行（§12-4 A known limitation）；eino v0.9.24 + eino-ext/openai v0.1.13 经 Go MVS 组合，上游错配与真实 provider 行为未验证、无兼容层；`AgenticMessage`、`WrapModel`/checkpoint 工具列表继承未验证；真实集群排空/原子换版/整版本回滚演练 **N/A**（无可用非生产集群；仅本地测试/runbook 核对，见 runbook §4）；HITL 不兼容 checkpoint 仅以损坏字节测试 fail-closed，未回放真实旧格式；会话兼容为格式级验证；部分中性词汇表字段为后续阶段保留（见 contract 文档）。以上不阻断本阶段 Release，但不得宣称已验证 |
| human_waiver | human 2027-01-01 明确豁免缺失的实施前独立设计审查，接受独立 retrospective design review（ACCEPT WITH COMMENTS）作为缓解；未声称实施前预审已执行（T040 记录） |
| rollback | 按 clarify A 排空后整版本回退（旧镜像+旧代码），披露新版本已写但旧版本不可读的状态；不假设混合版本互读。HITL checkpoint 不兼容 fail-closed、需重新生成草案；会话格式/Redis 键/TTL 本阶段不变；回滚不涉及 DB migration；重新发布需重新走 human gate |

> **2027-01-01 harness-only 条款退役（v1.0.1；SPEC-0041 Q5，Release `AI-STREAM-V2-01-R1`）**：FR-005、US3 AC2、Key Entities"场景 mock 引擎"行与 Independent Test 中的"仅经 test/eval harness 注入"限定由 human 同日裁决退役——scenario 引擎允许进入 `internal/ai/runtime` 的 provider 选择路径作为默认 mock 实现。新边界（阶段 2 起）：`internal/services/ai` 与 `cmd/` 不得直接 import scenario，runtime 内单一生产入口，contract 包保持 Eino-free；断言见 SPEC-0041 T016 替换测试。上文原文保留为阶段 1 历史表述，不再代表当前边界。
