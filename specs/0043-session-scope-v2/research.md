# Research: 阶段 3 会话 scope 键迁移（Phase 0）

**Date**: 2027-01-01 | **Spec**: [spec.md](./spec.md) | **Plan**: [plan.md](./plan.md)
所有 clarify 开放项已由 human 裁决（Q1–Q6）；本文只处置**技术未知项**（plan Technical Context 无 NEEDS CLARIFICATION 残留）。

## R-1 窗口键格式与集群 slot

- **Decision**: `ai:sess:v2:{<uid>}:<h24>`；`h24 = hex(sha256(scopeTupleNUL))[:24]`；scope 元组按固定字段序 `uid|surface|kind|ref|ns|clientSid` 以 `\x00` 连接，归一化后哈希。索引 `ai:sess:v2:{<uid>}:idx`（zset）。
- **Rationale**: hash tag `{uid}` 保证同用户窗口键与索引同 slot——Redis Cluster 下 LRU Lua 可原子（既有 `ai:turn:{<uid>}:done` 同先例，TestTurnCommitKeysShareRedisClusterSlot 证明该模式已被接受）；`v2` 命名空间与旧键物理分离=旧键零跨读的机制前提；24 hex（96bit）在本规模碰撞概率可忽略，且短于旧 sha12→留足增长。
- **Alternatives**: 无 tag（集群下 Lua CROSSSLOT fail——被否）；uid 前缀明文+单键拼接（不可枚举索引，淘汰需 SCAN——被否，SCAN 非常态路径违背机制优先）。

## R-2 scope 输入归一化（防键注入/碰撞）

- **Decision**: `session_id`：trim、空→`"default"`、按 rune 截 64（维持 AC-AIC-13 现语义）；`context_kind`：白名单枚举（`order`/`after_sale`/`""`）；**未知 kind 维持既有 InvalidArgument 拒绝**（ADR-0002 CSB-03「现有上下文校验/错误语义保留」——不改行为，仅正式化）；`context_ref`：strip 控制字符、rune 截 128；`surface`：由 `req.admin` 布尔服务端派生（`storefront|admin`），客户端字段不参与；`runtime_ns`：配置值 strip，空→`d`。全部参与哈希前归一化，归一化纯函数单测（含"截断后不同值仍异键"负例——哈希输入是归一化串，同归一化串才同键；超长截断的碰撞属于**已声明语义**并在 data-model 定死：截断发生在归一化串本身，两条归一化后相同的输入视为同一窗口）。
- **Rationale**: 客户端可控面只有 session_id/context 字段；kind 白名单消除任意枚举爆炸；截断语义显式化避免"隐式碰撞"未定义行为（AI-3 不信任浏览器输入）。
- **Alternatives**: ref 不截断（长 ref 撑大内存）；kind 自由串进键（可注入分隔符伪造元组——`\x00` 连接已防串位，但枚举失控仍否）。

## R-3 LRU 淘汰原子性

- **Decision**: Append 成功路径尾部单 Lua：`ZADD idx <now> key` + `HSET smap <key> <sha12(sid)>` + `SADD by-sid:<sha12(sid)> <scope 元组>`；随后 `ZREMRANGEBYRANK idx 0 -(17)` 取被淘汰成员，对每个成员：`HGET smap <窗口键>` → `SREM by-sid:<sha12(sid)> <scope 元组>` → `HDEL smap <窗口键>` → `DEL <窗口键>`（全同 `{uid}` slot，单脚本原子；score=末次使用秒）。Load 命中同样 ZADD touch。idx/smap/by-sid TTL=31min 随活动续。**本式为 FR-011/T008“键+索引+侧车同灭”的唯一权威**（MJ-3/MJ-R1 闭合）。
- **Rationale**: 16 上限（Q2=a）+1 容忍瞬时第 17 个再淘汰，行为可判定：写后窗口数 ≤16；淘汰=键+索引同灭（R2 竞态由同脚本消除）。
- **Alternatives**: 惰性淘汰（Load 时清理）——并存数无硬上界，违 Q2；独立计数器键——多键非原子，否。

## R-4 在途 turn 收尾与旧键零跨读机制

- **Decision**: 历史 Load/Append 仅经 scope 函数，代码内旧键格式串删除（grep 守卫测试断言 `internal/` 生产文件不再含 `ai:sess:` 旧前缀字面量，白名单仅测试）；在途 turn 无需特判——done 追加天然落新窗口（Q5=a 必然行为的实现即"什么都不做"，测试钉住该行为）。
- **Rationale**: 悬崖机制化=编译期不存在旧键路径；"跨读"从运行期风险降级为静态守卫（§10.23 采纳纪律②：prose→脚本断言）。
- **Alternatives**: 双读 fallback（违背直接切换前提，否）；运行时开关（AI-5 禁长期并行，否）。

## R-5 feedback / prefs-applied 记录形状

- **Decision**: feedbackEntry 增 `Surface string` `ScopeID string`（h24），保留 `SessionID`（D3 行 5）；`ai:prefs:applied:<uid>:<h24>` 值内保留 `session_id` 字段（Q1=a 迁移的是键不是语义）。
- **Rationale**: 运营侧可按窗口/面聚合，且旧字段向后兼容（AI-5 不做伪兼容反指记录字段稳定）。

## R-6 回滚对称性

- **Decision**: 回滚=旧代码不识别 `ai:sess:v2:` 前缀（零读）→ 新窗口数据随 TTL 蒸发；披露"回滚同样一次性作废切换后产生的历史"。不加迁移脚本。
- **Rationale**: 与 C7 悬崖对称；D3 表无回滚承诺，机制天然 fail-closed。

## R-7 量化出口口径（§5-4 延续）

- **Decision**: 出口记录三数：① 会话 Load/Append p50/p95（真 Redis seam 本地环回，同 head ×2）；② 切换前后键基数对照（`ai:sess:*` vs `ai:sess:v2:*`，验收=新键族上界 16×用户数）；③ TTFB/端到端既有门不回退（复跑 SPEC-0041 Q1 隔离门，容忍带 ±10%）。
- **Rationale**: 与阶段 2 判定口径同构（中性 seam、校准隔离环境），避免再造第二事实源。

## R-9 Eino v0.9.24 能力核查（Q6=B + human「充分利用 Eino 能力」指示）

- **Decision**: 采纳两处框架原生能力，其余不强行迁移：
  1. `adk.WithSessionValues` / `GetSessionValues` / `AddSessionValue`（chatmodel.go:174/299、call_option.go:52）：**定级修正（CODE-REVIEW MN-3）**——阶段 3 实际形态为服务层直接持 SessionScope（无工具读者，注入即死代码，YAGNI）；session-values 投影**降级为阶段 5 D5 的登记样板**（子 agent 边界透传出现真实读者时启用），不再是本包承诺。全仓 grep 确认零引用非遗漏。
  2. 既有 `compose.WithCheckPointStore`/`WithCheckPointID`（chatmodel.go:1047+）维持阶段 1 用法；本包不改 checkpoint 键（Q5=a）。
- **明确不采**: 不引入 ADK runSession 作为历史权威（历史权威=本仓 Redis 窗口键，AI-CSB 目标条款要求服务端可控 + 20/30min/LRU 语义是自有存储纪律；框架 session 不承担持久历史）；`withSharedParentSession`（agent_tool.go/call_option.go:69）属阶段 5 子 agent 边界透出面，本包仅在矩阵登记为候选机制，不接入。
- **Rationale**: 框架 session values 恰好解决"跨工具/记录路径传递服务端派生 scope"的自定义管道问题，同时给阶段 5 D5（自定义 ctx sink 跨边界契约）提前立样板。
- **Alternatives**: 全面改用框架 session 做历史=权威错位+AI-5 键清单失控（否）；继续纯自研 ctx values=无视指示且与 D5 冲突面更大（否）。

## R-10 feedback scope 双源判定（Q6=B 落地细节）

- **Decision**: 优先级 请求显式字段（proto optional，`admin` bool=5、`context` AIChatContext=6）→ 侧车 `ai:sess:v2:{uid}:by-sid:<sha12(sid)>`（set，成员=scope 元组 JSON 含 scope_id/surface/kind/ref；TTL 31m 随 idx 续期）→ `scope_unresolved`。判定细化：唯一命中还须窗口键 EXISTS 存活（共命运由 R-3 smap Lua 保证 + 双保险）；多命中记 `scope_candidates`+`scope_ambiguous=true`；请求显式字段与侧车唯一命中冲突→以请求为准并记 `scope_conflict=true`（诚实面，禁止静默）。
- **Rationale**: gin 跟进前旧 BFF 即得精确（单 surface 单 context 场景命中唯一）；有歧义时诚实标记，禁止猜测；字段填充后精确化，双通道收敛。
- **Alternatives**: 仅等 BFF 填字段（阶段 3 交付面空转，否）；反馈时反向暴力枚举所有窗口重算哈希（O(16) 可行但语义模糊于歧义处理，劣于侧车）。

## R-8 环境事实（FR-010）

- **Decision**: seam 实例探测序：`16379`（quickstart 约定口）→ `6380`（现运行 `redis-ai-turn-test`，无认证、search 模块在位）→ 停手上报；禁止新建容器与共享实例 FLUSHALL；测试键唯一前缀+Cleanup（阶段 2 已实证该纪律可行）。
- **Rationale**: human 2027-01-01 纠正记录在案（T020-REGRESSION.md 更正节）。
