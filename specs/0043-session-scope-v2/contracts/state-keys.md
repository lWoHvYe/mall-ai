# Redis 状态键所有权清单 — 阶段 3 后（AI-5 交付物）

> 本清单是**证据/登记交付物**，非行为契约；行为权威=SPEC-0007（Release 合并后）与本包条款映射。切换披露与回滚对称声明进 Release record。

| 键模式 | 所有者 | TTL | 阶段 3 处置 | 备注 |
|---|---|---|---|---|
| `ai:sess:<uid>:<sha12(sid)>` | mall-ai services/ai | 30m | **退役**（不读不迁不删，TTL 自然蒸发） | 旧 `(user, client session)` 键 |
| `ai:sess:v2:{uid}:<ScopeID>` | mall-ai services/ai | 30m（写续期；读仅 LRU touch 不续窗——v1 行为，CODE-REVIEW MN-1） | **新增** 权威历史窗口 | hash tag=cluster slot 原子 |
| `ai:sess:v2:{uid}:idx` | mall-ai services/ai | 31m（续期） | **新增** per-user LRU 索引 | zset，成员=窗口键 |
| `ai:prefs:applied:<uid>:<sid>` | mall-ai services/ai | 1h | **退役**（同悬崖） | 原偏好使用记录 |
| `ai:prefs:applied:<uid>:<ScopeID>` | mall-ai services/ai | 1h | **新增**（Q1=a） | 值保留 session_id 字段 |
| `ai:feedback:*` | mall-ai services/ai | 90d | 值扩展（见 data-model §2 / research R-10） | 键不变；请求侧新增 optional 输入（Q6=B） |
| `ai:sess:v2:{uid}:by-sid:<sha12(sid)>` | mall-ai services/ai | 31m | **新增** 一等反查索引（feedback 第二源+运营聚合） | LRU 淘汰经 smap 连带清理（R-3） |
| `ai:sess:v2:{uid}:smap` | mall-ai services/ai | 31m | **新增** 窗口键→sid-sha 映射 | 淘汰原子性支撑（MJ-3） |
| `ai:turn:{uid}:*` / `ai:action:*` / `ai:cart:*` / `ai:hitl:*` | mall-ai（turn 域） | 现状 | **零改动**（D3 表承诺） | lease 键 `(user, client session)` 维持 |
| `ai:usage:<UTC day>:*` / `ai:rate:*` | mall-ai | 现状 | 零改动；Q4 语义正式化 | UTC 日切+软限额=既有行为的条款化 |
| gin BFF 侧键 | gin 仓 | — | 不触及 | 单仓路由；BFF 铸造 session_id 不变 |

**悬崖声明**（Release record 引用）：切换时刻旧 `ai:sess:`/`ai:prefs:applied:<sid>` 在途历史一次性作废（含在途 turn 早先上下文，该 turn 照常收尾、追加落新窗口首条）；回滚对称作废新键。非历史键族跨切可用。
