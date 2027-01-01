# Data Model: 会话 scope（阶段 3）

**Date**: 2027-01-01 | 权威行为文本以本包 spec + Release 合并回 SPEC-0007 为准（I.4）。

## 1. SessionScope（服务端派生值对象）

| 字段 | 来源 | 归一化 | 不变量 |
|---|---|---|---|
| `UserID` | 服务端注入（请求 user_id） | >0 校验 | 身份不可客户端指定（AI-3） |
| `Surface` | `req.admin` 布尔 | `storefront` \| `admin` | 仅服务端派生 |
| `ContextKind` | 请求 context 提示 | 白名单 `order/after_sale/""`；未知 kind 维持既有 InvalidArgument 拒绝（CSB-03 语义保留） | 提示非授权 |
| `ContextRef` | 请求 context 提示 | strip 控制字符，rune≤128 | 与 Kind 联合参与哈希 |
| `RuntimeNS` | 配置 `AI_RUNTIME_NS` | strip，空→`d` | 部署级，变更=新命名空间（作废披露） |
| `ClientSessionID` | BFF 铸造透传 | trim，空→`default`，rune≤64 | 语义保持（AC-AIC-13/18） |

`ScopeID = hex(sha256(join("\x00", uid, surface, kind, ref, ns, sid)))[:24]`（R-1/R-2）。归一化后同串=同窗口为**声明语义**；哈希前字段序固定，`\x00` 连接防串位。

`sha12(sid) = hex(sha256(sid))[:12]` —— **6 字节切片的 12 个 hex 字符**；与旧键 `sessionKey` 的 `sum[:12]`（=24 hex）无关。测试与实现一律以本式为准，防红测与实现分叉（MN-R4 附带项）。

## 2. 键族与状态

| 键 | 类型/TTL | 迁移 |
|---|---|---|
| `ai:sess:v2:{uid}:<ScopeID>` | list，条≤20，TTL 30min，Append 续期（Load 仅 touch idx，不续窗） | **新**（替代 `ai:sess:<uid>:<sha12>`；旧键不读不迁不删） |
| `ai:sess:v2:{uid}:idx` | zset（score=末次使用秒），TTL 31min | **新**；成员恒等=该用户现存窗口集 |
| `ai:prefs:applied:<uid>:<ScopeID>` | string，1h | **键迁移**（原 `<uid>:<sid>`；值含 session_id+scope 字段） |
| feedback 条目 | 现键不变 | **值扩展**：+`surface` +`scope_id`（或 `scope_candidates`+`scope_ambiguous` / `scope_unresolved`；与请求字段冲突记 `scope_conflict`），保留 `session_id`；判定序=R-10 |
| `ai:sess:v2:{uid}:by-sid:<sha12(sid)>` | **新增一等索引**（Q6=B/P-3） | set：(uid,sid)→已用 scope 元组；TTL 31m 随 idx 续期；LRU 淘汰经 smap 连带 SREM（R-3，同 Lua 原子） |
| `ai:sess:v2:{uid}:smap` | **新增映射**（MJ-3 机理） | hash：窗口键→sha12(sid)；供淘汰定位 by-sid 成员；同 slot 同生命周期 |
| turn/lease、`ai:action:*`、`ai:cart:*`、`ai:hitl:*`、`ai:usage:*`、`ai:rate:*` | 不变 | 零改动（D3 表；usage 语义仅正式化 Q4） |

## 3. 窗口生命周期（LRU，Q2=a）

1. Load 命中 → touch（ZADD score=now）。
2. Append 成功 → ZADD + `ZREMRANGEBYRANK 0 -17` 捕获被淘汰成员 → 逐个 DEL 窗口键（同一 Lua 原子）。
3. 不变量：任一时刻观测并存窗口数 ≤16（写后）；被淘汰键与其 idx 成员**同刻消失**（无幽灵）；淘汰只及本 `{uid}` slot 内键。
4. 空历史新窗口（首条=在途 turn done 追加，Q5=a 场景）为合法状态。

## 4. 切换状态机（悬崖）

旧实例态（部署前）：历史读旧键。新实例态（部署后）：仅新键。**无中间态、无双读**。
- 老用户续聊=空历史继续（无错误）。
- 在途 turn：lease/终态键跨切可用（键未变）；done 追加落新窗口首条；中断=canceled 语义不变。
- 回滚：新键对旧代码未知→对称作废+TTL 蒸发（披露）。

## 5. AI-SS 条款族 ↔ AI-CSB 承接映射（ADR-0002 兑现面）

| 新条款（SPEC-0007 目标态） | 内容 | 承接 |
|---|---|---|
| AI-SS-01 | 同 scope 历史连续装载（≤20/30min 不变） | AI-CSB-01 |
| AI-SS-02 | 跨 scope（用户/surface/context/ns）互不可见 | AI-CSB-02 |
| AI-SS-03 | scope 输入非法→fail-closed InvalidArgument，0 副作用 | AI-CSB-03 |
| AI-SS-04 | client session_id 保留为 scope 输入；无 context/admin/旧客户端行为域 | AI-CSB-04 |
| AI-SS-05 | turn/action/draft/SSE/偏好/只读工具语义不变（引用既有条款，不重复权威） | AI-CSB-05（不 supersede） |
| AI-SS-06 | 并存窗口 ≤16 LRU + 悬崖/回滚对称披露 | AI-CSB-06 + D3 行 7 |
