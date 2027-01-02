# Data Model: 预路由决策与锁（AI-AGENT-SPLIT-01B）

> 阈值/判据单源在 spec（F-1/F-2）与 0045 冻结件；本表只定义新增数据结构与校验点。0046 data-model（S1–S9、域枚举、NO_MATCH_HINT）全部沿用不动。

## 新增实体

### 1. PreRouteDecision（turn 内瞬态，非存储）

| 字段 | 类型/约束 | 说明 |
|---|---|---|
| domain | 0046 域枚举 ∈{product, order_aftersales, marketing, ops} 或空 | 空=低置信/知识面题（不锁） |
| confidence | `hit \| lowconf`（封闭二值） | `hit` 才产生锁；两面并集口径下 surface 合法域集内取值（AI-2：分类器无权跨面） |
| basis | string（命中的词根/规则 id，仅日志与工件） | **观测面**，不参与授权（AI-3） |

### 2. domainLexicon（代码常量表，唯一权威）

| 结构 | 约束 | 对账（R-3 单测） |
|---|---|---|
| `map[Domain][]rule`（rule=词根/带上下文正则 + rule id） | 每域非空；知识面负例词表独立（`knowledgeBlocklist`） | ①桶表每键域 ≥1 词根锚；②知识面词 ∉ 任何域词条；③审核词汇 ∉ 表；④歧义规则入注释溯源 |

### 3. turn 锁（ctx 值通道，模式=draftSink）

| 字段 | 约束 |
|---|---|
| lockDomain | hit 时注入；生命周期=单 turn；子/父经 ctx 读取（同 session ctx 通道事实=R-4 依赖，drift 预警锚沿用 0046 R-4③，**锁 key 穿透断言入 T008 用例族**）。注入载体=per-run `BeforeAgent` handler 改 `runCtx.Instruction`（MJ-2 框架实证）；锁态子域协议后缀=收窄 NO_MATCH 语义（域内空结果不 hint；仅锁态生效，lowconf/未锁保持 0046 原形，MJ-1 线②） |
| 锁违规调用 | 工具级纠偏文本（不执行子 agent）；计入 `outcome=rescued`（单位=调用次，turn 级 hit/lowconf 与之分账，MN-1）；不产生 error 终态（Q6 语义沿用）。**上限 n=2/turn**：第三次越锁=解锁 fail-open 回 0046 原路径（R-4 定值） |

### 4. 观测计数器（平台 metrics 单点注册）

`mall_ai_agent_preroute_total{outcome}`，outcome∈{hit, lowconf, rescued}；`mall_ai_agent_misroute_total{from,to}` 原样（FR-007）。

### 5. 判据集文件（入库长期资产）`deploy/eval/domain-route-cases.yaml`

```yaml
# 头部注记：构建法（R-8 分层②③为验收面 held-out；①=eval 原文仅门用）
- {id, tier: gate|heldout-rewrite|heldout-mixed, surface: customer|admin,
   prompt, expect: domain枚举|entry-knowledge|lowconf-allowed, note}
```
验收：heldout 集首跳 ≥90%（SC-002）；`gate` 层不计验收（防拟合）。

## 校验矩阵（新增用例族 ↔ 判定点；0046 S1–S9 全族沿用为回归基座）

| # | 注入/场景 | 期望 |
|---|---|---|
| B1 | 判据集 heldout 表测（分类器纯函数） | ≥90% 首跳；知识面题=不锁；歧义题=lowconf（红先行） |
| B2 | 词表-桶表-知识面三方对账 | 违例即红（R-3 全四条） |
| B3 | 锁定期模型越锁调用 | 工具级纠偏、无子执行、rescued+1、turn 仍 done |
| B4 | 锁内域 NO_MATCH | 单跳重路由照常救回（0046 S5 语义不变）+ 既有 draft 守卫正交（S6） |
| B5 | lowconf/知识面题 | 行为逐字段=0046 ON 原形（注入关闭、无锁；**Q1-i 范围**：turn-notes 服务端注记仍重注入子域——notes 缺席时严格原形，双态由 TestPrerouteOffArmNotesScope/TestPrerouteOffParity0046 钉死） |
| B6 | `AI_PREROUTE=off` | 事件面/计数面回 0046 ON 原形（对照位；Q1-i 范围同 B5——notes 通道独立于 preroute 开关） |
| B7 | `AI_AGENT_SPLIT=false`（默认） | S8① 特征化与双 digest 零红（off 零扰动含新面） |
| B8 | 真栈三轮（R-7 协议） | F-1 双门每轮过 ∧ F-2 无回退；工件同 0046 格式 |
| B9 | 分类器 panic/nil 输入（边界） | recover→lowconf fail-open（US3#4），零副作用 |

## 状态机（沿用 0046 §3，新增前置一段）

```
classify ──hit──> 注入+锁 ──模型守锁──> 域执行 ──正常──> done
    │                │──越锁调用(≤n)──> 纠偏(rescued)──> 守锁重试──> …
    │                └──锁内 NO_MATCH──> 0046 单跳重路由网（不变）
    └──lowconf/知识面/panic──> 0046 原路径（模型自选+网）
```
终态不变式复述：done/error 互斥唯一；锁与纠偏均不产生 error 终态；usage 单事件不变（R-5）。
