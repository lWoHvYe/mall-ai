# Data Model: AI-AGENT-SPLIT-01（SPEC-0046）

## 实体

### 1. Agent 拓扑（配置态，代码定义，非存储）

| 字段 | 约束 | 说明 |
|---|---|---|
| domain | 枚举 `entry\|product\|order_aftersales\|marketing\|ops`（spec 行文 order-aftersales 一律以枚举 `order_aftersales` 为准，MN-8） | 归因命名唯一源（runtime 常量表，research R-2） |
| surface | `customer\|admin` | 域 agent 仅挂授权允许的工具集（R-1 表）；跨面组合非法=构造期断言。**两面并集=四域（MJ-6 记账）**：customer 面实际装配 product/order_aftersales + entry 知识面（marketing 无 customer 生产工具→不装配）；admin 面装配 marketing/ops。域枚举集不变，Q1=B 不重开（装配事实经 MN-5 反向断言暴露并修正 entry 指令） |
| tools[] | 代码静态表 | 与策略表（guardrails policy）交叉一致断言用例 |
| bounds | MaxIterations≤8（子 agent）；entry 路由轮 EntryMaxIter≤12（MN-2 入 AgentBounds，不再散码）；wall-clock ≤ 45s（子）/90s（entry 总封顶，含全部子预算——45s×2 重路由最坏路径，≤ kratos 120s） | 数值 plan 定死（research D-5 纪律，改值回 plan；MN-1 修 60s 陈旧值） |
| split_enabled | env `AI_AGENT_SPLIT` 默认 false | 唯一开关（R-7）；off=0045 构造路径 |

### 2. 事件归因（C-B payload 可选字段）

| 字段 | 类型/约束 | 出现位置 |
|---|---|---|
| `agent` | string 枚举（上表 domain），**可选**；缺失=entry（旧 producer 兼容） | delta/tool_call/tool_result payload（Q2=A；**error 终态不带归因**防误标；**draft 不带 payload 归因**——frozen wire-mapping 形态 draft 无 payload_json，producer 由 `action_type` 封闭映射恢复：campaign_draft→marketing、cart_draft→order_aftersales；**usage 不归因**——turn 级聚合无单一 producer。此为对 Q2"A：各事件类型"的实质收窄，PRE-REVIEW 后决策，G5 入账供 human 可见（MJ-1） |

- 不变式：同 turn 内 `agent` 值 ⊆ surface 合法域集；子事件 turn_id=父 turn（不变）。

### 3. 重路由状态（turn 内瞬态）

```
route(first) ──正常完成──> done
     │
     ├─错域信号(R-5: 全空结果+NO_MATCH_HINT 且 无 draft/tool 事件)──> reroute(≤1 次)
     │                                   │─成功──> done   ──再失败──> 拒答话术(done)
     └─错域信号但已有 draft/tool 事件 ────> 不重路由（防双草案），按原域结果收尾
```
- 计数器：`misroute_total{from,to}`（仅观测，无终态影响）；重路由 usage 并入同 turn 聚合（Q3）。

### 4. usage 聚合（既有实体的约束延伸）

- 每 turn 单 usage 事件不变；累加源 = entry 帧 + 全部子帧 ResponseMeta（R-3 验证用例）；recordUsage/预算扣减同源（0043 语义零改动）。

## 状态机（turn 终态不变式复述）

- done 与 error 互斥唯一；子失败**不产生** error 终态（工具级错误语义）；中断类（HITL 面）保持 0045 面且不经子边界新增路径（Q4）。

## 校验矩阵（新增用例族 ↔ 判定点）

| # | 注入/场景 | 期望 |
|---|---|---|
| S1 | 子内 draft_campaign | draft 事件恰 1（FR-012 计数含子）；归因经 action_type=campaign_draft 恢复（=marketing，MJ-1 口径），action 身份跨边界完整 |
| S2 | 双子并发抢发 draft | 超限整 turn 失败判定不变（Q5）：≤1 draft 外发、error 终态、poison 后无 usage/done。并发帧到达序决定第一草案是否已外发——0045 真拓扑同款既有竞态剖面，非拆分回退（`TestSplitConcurrentDoubleDraftFails` 注记）。**落库/可执行分层**：泄漏的 PROPOSED action 因 poison turn 不达 done，`turns.Done` 判定使 Start 被拒（adk_hitl 门）——"不可执行"有硬锚，"store 不留记录"不再是本判据口径 |
| S3 | 子内工具带 user_id 参数变体 | GD-AX-03 denied（身份仅 ctx 通道，R-4）；`TestSplitChildIdentityDeny`：denial 在**子内**发生、tool_result 带拒绝与归因、无业务数据、终态 done |
| S4 | 子帧 usage 存在 | turn usage = 父+子求和，单事件（R-3）；`TestSplitUsageAggregation`：50/17 求和、usage-before-done、无第二事件 |
| S5 | 错域题面首域空结果 | 至多 1 次重路由，命中域答复；misroute 计数 +1 |
| S6 | 首域已出 draft 再判错域 | 不重路由（状态机防双草案） |
| S7 | 子 wall-clock 越界 | 工具级错误→entry 兜底；终态仍 done（话术）非 error。执行模型=**ctx 传播**（provider client 协作取消；不协作 client 退化为自身请求超时）；迟到子答丢弃、不计 misroute（`TestSubWallClockFallbackDone`） |
| S8 | 等价两轨（R-7/MJ-3）：①off vs 0045 基线逐字段（`TestSplitOffEquivalence` 特征化 + 冻结 digest）；②on vs off 用户可见不变量（`TestSplitVisibleParity`：draft 身份/数量、usage 总量、终态、逐事件 turn_id 相等；子归因 delta 文本为**声明式增益**非漂移）；AgentTool 伪工具帧排除在比对外 |
| S9 | 旧 consumer（忽略 agent 字段） | 既有 v2 处理零破坏（frozen set + CDC 复跑；起点 BASELINE.md 已录，**最终 head 复跑**随 T017 收口工件入账） |
