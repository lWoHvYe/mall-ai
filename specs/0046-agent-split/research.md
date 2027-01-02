# Research: AI-AGENT-SPLIT-01（SPEC-0046）

**Date**: 2027-01-02 · 无 NEEDS CLARIFICATION（Q1–Q6 已裁）；本文档固化设计事实与取舍。

## R-1 域 × surface × 工具映射（Q1=B 底图）

| 域 agent | customer surface | admin surface | 备注 |
|---|---|---|---|
| product | search_products, get_product | —（admin 无商品查询需求，保持面最小） | |
| order_aftersales | list_my_orders, get_my_order, list_my_after_sales, get_my_after_sale, draft_cart | — | 身份走 ctx（AI-3），子内不可选他人 |
| marketing | —（**R-1 修订，第二轮 MJ-6**：preview_campaign 生产接线仅 admin 构造（tools.go 单点），customer 面 marketing 域因空工具集不装配——原 customer 列系纸面误记） | preview_campaign, draft_campaign | draft_campaign 仅 admin（策略表+allowlist 双保险，Q4） |
| ops | — | sales_summary, refund_summary, low_stock | admin 专属 |
| entry | search_policy, search_knowledge（policy customer 表属实）+ AgentTool{product, order_aftersales}（**R-1 二轮修订 MN-R2**：marketing 在 customer 面无生产工具→不装配，与本表 marketing 行修订同口径） | **无知识面**（现状 admin 装配不挂 search_policy——policy 表亦禁，GD-AX-01；search_knowledge 虽 policy 允许但 admin 现面无接线，本次不新增）+ AgentTool{marketing, ops} | Q1 裁决"知识面留 entry"仅及 customer surface；admin 知识面如后续要加=独立声明（本单不做隐性放宽，CHK012） |

**Decision**: 每 surface 一套 entry（customer entry 挂 product/order（+知识面工具）；admin entry 挂 marketing(含 draft)/ops），AgentTool 按 surface 组装、**空工具集域不装配**（R-1 修订注：四域=两面并集，customer 面实际双域）。`request_admin_review` 属 0045 审核运行专用面，**保持 entry 层 ReviewFlow 装配，不入任何域子 agent**（工具全量对账=15：customer 9 + admin 5 + review 1，MN-3 修正）。**Rationale**: 现有双 surface 是授权面（GD-AX 表），子 agent 不得成为跨面通道。**Alternatives**: 全域一把抓单 entry 双面共用=授权面混淆，否。

## R-2 归因通道（Q2=A）

- **Fact**（agent_tool.go/chatmodel.go 实证，START 1/2）：EmitInternalEvents 开时子事件进父 generator；`TypedAgentEvent.AgentName` 携带源名；现 `adkStreamRunner.streamEino` 拍平事件丢弃 AgentName。
- **Decision**: runtime 映射读 `event.AgentName` → 中性 `contract.Message` 增可选 `Agent` 字段（MessageOption 风格与 ToolName 同构）→ services 在 delta/tool_call/tool_result/draft/usage payload 注入 `agent`。**Rationale**: 中性词汇扩字段不泄 eino 类型（D1 纪律）；payload 层加字段=C-B additive。**Alternatives**: 父侧重封装丢序（否，破非聚合首包）；SessionValues 携带（否，官方 session 通道语义不同，START 5）。
- **命名契约**: `agent ∈ {entry, product, order_aftersales, marketing, ops}`；AgentTool 名=域名的固定映射表在 runtime 常量，防自由字符串。

## R-3 usage 聚合（Q3=A）

- **Fact**（service.go:489-492）：usage 计数器在流消费中逐帧累加，**单条 usage 事件 usage-before-done**（C-B 不变量）；recordUsage/metrics 同源不漂移。
- **Decision**: 子 agent 模型帧的 ResponseMeta 经同一映射通道累加（验证用例：子帧带 usage → 总量=父+子；无双计——子 usage 帧不触独立发送）。**Risk 锚**: 若框架把子 usage 挂在被丢弃字段上（红测试暴露），退而 runtime 映射层显式搬运。

## R-4 sink/身份跨边界机制（Q4/Q5 依赖）

- **Fact**（START 4/5 + agent_tool.go:189-205）：AgentTool 以**同一 Go ctx** 驱动子 runner；本仓 sink 全为 ctx 值键（draftSinkKey/turnIDKey/userIDKey/turnActionStoreKey，context.go）→ 结构上穿透；官方 `withSharedParentSession` 走的是 session 通道，与本仓 sink 无关。
- **Decision**: 红先行用例三族——①子内 draft_campaign 触发 sink，父 turn 收到 draft 事件且 FR-012 计数含子；②子内工具读 ctx 身份=服务端注入（越权参数无效复验）；③**预警锚**：若未来 ctx 被框架隔离（用例①②变红即暴露框架行为变更），矩阵行注记该依赖。
- **Alternatives**: 经工具参数传身份——违 AI-3，否。

## R-5 重路由判定协议（Q6=A+N=1）

- **Decision**: 错域信号=①域工具对题面全部空结果/参数校验拒 且 ②域内以固定 `NO_MATCH_HINT` 收尾话术（子指令要求）。entry 收到后**至多一次**将原始题面投给次相关域（路由表按 surface 静态候选序），记 `misroute_total{from,to}`；再失败→拒答话术（非 error 终态）。误判保险：重路由前检查首域是否已产生 draft/tool 事件——有则不重路由（防双写草案）。
- **Alternatives**: LLM 自评分重路由（+token 违放大门）；无限重试（违上界）——皆否。

## R-6 token 放大测算协议（冻结件硬门）

- **Method**: 同题集（冻结 ai-cases 15×2）于 split on/off 双形态复跑，usage 事件聚合中位/p95 比值即放大数；**判定线** 中位 ≤1.5×、p95 ≤2.5×（失守=默认开关保持 off，plan→spec 升级裁决回 human）。
- **Cost basis**: 四域细切下每题典型 entry 1 跳 + 域 1–2 跳；重路由再 +1 跳；上限有界由 D-5 上界封顶。

## R-7 回退开关与等价锚（Q6/D-6）

- **Decision（MJ-3 两轨定稿）**: `AI_AGENT_SPLIT` env（默认 **false** 上线；出口验收+human 复核后另批翻默认——G5 式入账）。off=0045 构造路径字节级不变；on=拆分形态。等价判据分两轨：
  - **轨①（特征化锚，T004）**：off vs 0045 基线——双 digest 同族 + 事件序列逐字段一致（off 态无 agent 字段，无"除…外"限定语空转）。
  - **轨②（on vs off 用户可见面，T015）**：最终答案 delta 文本、draft 事件**位点与数量**、usage 聚合总量、turn_id 贯穿、终态类型五者一致；**AgentTool 伪工具帧（domain 名 tool_call/tool_result）显式排除在比对外**（属可见增量，见 contracts 注记），否则逐字段相等不可能成立。

## R-8 错误语义映射（Q6 终态不变）

- 子 agent 超时/panic 面→框架工具错误→entry 收到工具级错误结果：可恢复（重路由/改道/拒答）不触终态；仅 entry 自身/预算/熔断类错误映射既有 error 终态分类（done/error 互斥、终态唯一不变）。子内 CompositeInterrupt 现状语义用例记录（0045 checkpoint 族复用）。

## 遗留 NEEDS CLARIFICATION

无。数值上界（每 agent wall-clock/MaxIterations、错域率阈值）按 D-5/D-8 plan 定死，改值回 plan（0045 纪律沿用）。
