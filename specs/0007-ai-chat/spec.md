---
id: SPEC-0007
title: ai-chat
status: approved           # backfill baseline；人类 2026-12-03 批准
version: 1.4.0
updated_at: 2027-01-01   # 头版本随 v1.3.0/v1.4.0 合并修正（此前滞留 1.2.2，正文 delta 行为准）
owner: lead
change_id: AI-BACKFILL-01
approved_by: human
approved_at: 2026-12-03
partial_merge_approved_by: human
partial_merge_approved_at: 2026-12-30
partial_merged_from: SPEC-0035
release: AI-CONTEXT-ASSIST-01-R1
domain: ai
backfill: true
adr: [0001, 0020, 0050]
---

# SPEC-0007 — ai-chat（as-is module contract，backfilled）

> 人类 2026-12-03 批准为 backfill baseline；不是 Release PASS。AC 台账已按 ADR-0055 清理；known gaps 仍开放。

> **2026-12-20 delta merge**：已将 [SPEC-0032](../0032-ai-turn-action-protocol/spec.md)（Release `AI-TURN-ACTION-01-R1`，ADR-0050）的 AI Turn / turn-scoped Action v1 合入本 canonical 的 §3、§4.1–§4.2、§5–§8。旧 `AC-AIC-10` 已由 `AI-TA-11` 替代（映射见 supersession history）；新增 `AI-TA-01..12`。

> **2027-01-01 governance delta（ADR-0002 / SPEC-0040 阶段 1）**：按已批准的 §7a 完整包，SPEC-0039 停止后的 pending supersession 行已从 §4.1 移除，AC-AIC-18/20 恢复为完整 current；session-reuse residual 重登记于 §9（owner lead / expiry 阶段 3 Release）。不改变既有 AC 行为文本。

> **2027-01-01 v1.4.0 delta merge（Release `AI-SESSION-V2-01-R1`，SPEC-0043）**：新增 §4.4 `AI-SS-01..06`（服务端会话 scope 键族：连续性/隔离/fail-closed/驻留上限/切换悬崖）；§6 补历史键与 feedback scope 记录；§8 补切换/回滚对称条款；§9 #2/#3/#6 关闭；`AC-AIC-14` 经 §4.1 映射由 `AI-SS-01/02` 承接，`AC-AIC-13` 保持并声明 sid 归一化口径（byte→rune，声明语义）；C-A `contracts/ai v1.2.0`（`AIFeedbackRequest` optional `admin`/`context`，SPEC-0041 Q6=B 授权）。

> **2027-01-01 v1.3.0 delta merge（Release `AI-STREAM-V2-01-R1`，SPEC-0041）**：§3.2/§6 事件文本升级到 v2 词汇（`AI-ST-01..03`，§4.3），`AC-AIC-06` 进 §4.1 历史映射；v1 `tool`→`tool_call`/`tool_result` 为经授权的一次性改名（此后 ADR-0004 增量纪律生效）。gap #1 关闭，#2/#3 expiry 收敛阶段 3。

> **2026-12-30 v1.2.0 delta merge（human 按当前证据 Release `AI-CONTEXT-ASSIST-01-R1`）**：已将 [SPEC-0035](../0035-order-context-assistant/spec.md) 的可选客户订单/售后上下文、BFF 形状校验、AI 服务所有权校验/安全快照与失败语义合入 §3.1、§3.4、§4.3、§5–§9、§11；新增 `AC-AIC-15..22`；真实模型 live/UAT/第二客户 live 仍未运行。旧 AC 未 supersede。storefront UI 行为无独立 canonical，保留在 SPEC-0035 change record。F3 eval 断言与 session-reuse residual 由 human 2026-12-30 接受为 follow-up。

## 1. 目标/非目标

**目标**：定义 AI Chat 的入口校验、限流/预算/熔断、会话、偏好、admin 选择、流事件、失败隔离；作为后续 AI change 的基线。

**非目标**：不定义工具/HITL（SPEC-0006）、RAG（后续）、provider 适配（后续）；不定义前端 UI；不允许 AI 直接写业务状态。

## 2. 边界/角色

- 入口：`Chat` gRPC/SSE；校验/限流/预算/熔断/会话/偏好。
- Agent：普通/ admin；工具由 SPEC-0006 定义。
- 事件：delta/tool/error/attribution/draft/done。
- 身份：user_id 只来自请求；admin 请求不加载用户偏好。

## 3. 关键行为

### 3.1 入口

- `Enabled=false` -> Unavailable；user_id<=0/message 空 -> Invalid；message>2000 runes -> Invalid。
- session_id 空 -> `default`；>64 截断。
- 客户 Chat 可携带可选 `AIChatContext {kind, ref}`（`order`/`after_sale`，公开单号）；BFF 只校验形状并转发，`user_id` 仍只来自访问令牌。无 context 请求保持不变；admin 请求中的 context 被忽略。上下文不是身份/授权来源；服务端验证/快照/错误语义见 §3.4。
- 请求 context timeout 120s。
- rate limit 超限 -> ResourceExhausted。
- daily/global token budget 超限 -> ResourceExhausted；usage load 失败 -> Unavailable。
- 每个已接受 Chat 由服务器生成 opaque `turn_id`，不可由客户端/模型指定；在 breaker/usage/limiter/model 前按 `(user_id, session_id)` 获取 Redis active lease (`ai:turn:{<user>}:active:<session-hash>`，TTL=`configured Chat timeout + 5s`，`SET NX`)；同会话冲突立即 gRPC `ABORTED`，不排队、不改历史/lease/业务；不同 user 或不同 session 独立。释放使用 fresh short-timeout context 的 compare-and-delete；崩溃/超时残留由 TTL 回收。
- 成功 turn 的线性化点是原子 terminal commit：active lease 仍等于本 turn_id 才设置 `ai:turn:{<user>}:done:<turn_id>`（TTL ≥30m）；失去 lease 的迟到 turn 不得 append/done/action。commit 后才 append 既有 history（append 失败只 warn），再发送 draft/done；commit 前 cancel/timeout/stream error/空答案不 append。done 写失败→`UNAVAILABLE` 且无 history/action。v1 不自动恢复/重放。
- active/done 两个 key 使用同一个 `{<user>}` hash tag，使 terminal-commit 脚本在 Redis Cluster 单 slot 合法。

### 3.2 熔断/流

- breaker open -> Unavailable；stream failure -> error event；success reset。
- 事件（v2，`AI-STREAM-V2-01-R1` 起）：`delta`/`tool_call`/`tool_result`/`usage`/`done`/`error` 由本阶段实际产生；`draft`/`attribution` 语义同前；`interrupt` 为词汇保留（产生端=阶段 4），阶段 2 任何流不得出现。空答案 -> error；客户端断开 -> canceled。v1 `tool` 类型退役，切换后不再产生（历史读取容忍，一次性改名经 §4.1 授权，不构成 additive 违例）。每个已接受 turn 的事件都带同一 server-issued `turn_id`；`draft` 还带同 turn 的 `action_id`/`action_type`；BFF 本地合成的 mid-stream error 复用最后已知 turn_id。
- **域归因观测字段（SPEC-0046，opt-in）**：拆分拓扑（`AI_AGENT_SPLIT`，默认 off）开启时，`delta`/`tool_call`/`tool_result` 的 payload 可带可选 string `agent` ∈ {product, order_aftersales, marketing, ops}（缺失=entry；`draft` 经 `action_type` 封闭映射恢复归因、`usage` 不带——T021-B4 追认口径）。纯观测面，不得参与授权/路由判定（AI-3）；错误终态不带归因。C-B 正式载体**已发布**：`contracts/ai v1.4.0`（0047 B2 裁决，形状权威 `contracts/ai/cb/split/agent-attribution.json` + wire-mapping agent 行）。且随 0047 B1-a，`AI_AGENT_SPLIT` 默认已 **true**——归因字段属默认面观测（`false` 回退位保留 flat 形态）。消费者零必须改动（忽略/缺失=entry 降级兜底）。
- 完成后 append user/assistant 到 session；append 失败只 warn。
- 非 admin 偏好 prompt + attribution；空偏好不发送；admin 不加载偏好。
- draft 只来自当前 turn action sink，且 1 个 turn 至多 1 个 action-bearing proposal；多于 1 个则整个 turn 失败（无 done/history/draft，不是 last-wins）。旧 per-user `PopRecent` 跨 turn/session 重放退役；无当前 turn sink 不发 draft，也不转发 tool JSON。

### 3.3 会话/用量

- Redis `ai:sess:<uid>:<hash>`；30m TTL；最多 20 条。
- usage 记录 prompt/completion/cost；失败只 warn。
- AI 失败不影响浏览/下单/支付/结算主链路。

### 3.4 客户记录上下文（合入自 SPEC-0035）

- `AIChatContext` 只用于客户 Chat；BFF 对 `kind`/`ref` 做形状校验后转发。AI 服务使用现有 `orders.GetOrder`/`afterSales.GetAfterSale` 读路径按请求 `user_id` 校验归属（5s read budget），在模型输入前生成安全快照；不新增工具/RPC/事件或数据源。
- 订单快照只含当前记录的状态、金额/退款、履约/发货、可用动作、商品名称/数量（有界）、履约分组与组级动作；售后快照只含类型、状态、金额/退款、退款单号、金额/回库状态。排除收货人姓名/电话/地址、售后自由文本 `reason`、用户填写的退货物流文本、`responsibility_*` 与售后 items；条数与单项字符串长度有上限。
- 快照只作为本次请求的 system message 注入，不追加到 session 历史；上下文不是长期记忆/偏好/业务状态。模型仍走既有 Turn/Action/偏好/预算/熔断/SSE 路径，AI 只读，不新增业务写入。
- 上下文读取失败在模型/session 前 fail-closed：非法形状 `InvalidArgument`；记录不存在或非当前用户统一 `NotFound`；`Unavailable`/`DeadlineExceeded`/`ResourceExhausted`/`Internal`/`Unknown`/`DataLoss`/`Unimplemented` 等依赖失败 `Unavailable`；错误不回显 ref，不泄露存在性，defer 释放 turn。admin context 不读取客户记录、不改变 admin agent。
- storefront 订单/售后详情页入口、活动上下文显示/移除、episode session 隔离、旧流 abort/fence 与确定性页面链接保留在 SPEC-0035 change record（无独立 storefront UI canonical），由 AC-AIC-15/16/18 覆盖。服务端不强制第三方客户端按 context 重键 session；历史消息仍会进入模型输入，属 human 2026-12-30 接受的 follow-up residual。

## 4. 验收标准（AC）

| AC | 验收标准 |
|---|---|
| AC-AIC-01 | disabled/user/message/rate limit 拒绝 |
| AC-AIC-02 | message >2000 runes 拒绝 |
| AC-AIC-03 | 请求超时 120s |
| AC-AIC-04 | daily/global budget 拒绝；usage load 失败 Unavailable |
| AC-AIC-05 | breaker open/stream failure/success reset |
| AC-AIC-06 | delta/tool/error/done；空答案 error |
| AC-AIC-07 | session load/append；20 msgs/30m；append 失败不影响答案 |
| AC-AIC-08 | admin 选 admin agent；不加载用户偏好 |
| AC-AIC-09 | 非 admin 偏好 prompt/attribution；空偏好不发 |
| AC-AIC-10 | draft 事件：sink/recent；drafts=nil 转发 tool JSON |
| AC-AIC-11 | usage 记录 prompt/completion/cost；失败只 warn |
| AC-AIC-12 | AI 失败不影响浏览/下单/支付主链路 |
| AC-AIC-13 | session_id 默认/截断 64 |
| AC-AIC-14 | session key 稳定且按 user 隔离 |

### 4.1 AC supersession history

| 被替代 AC | superseded_by | release |
|---|---|---|
| AC-AIC-10 | AI-TA-11 | AI-TURN-ACTION-01-R1 |
| AC-AIC-06 | AI-ST-01..03（v2 事件词汇产生/真流式/终态与 action 判定面） | AI-STREAM-V2-01-R1 |
| AC-AIC-14 | AI-SS-01/02（历史装载键 (user, session_id) → 服务端派生 scope；用户隔离并入 scope 定义） | AI-SESSION-V2-01-R1 |
| AC-AIC-13 | AC-AIC-13'（保持："新对话"语义与 default/64 截断；归一化口径声明为 rune，进入 `SessionScope.ClientSessionID` 定义） | AI-SESSION-V2-01-R1 |

`AC-AIC-10` 的“sink 或 PopRecent、drafts=nil 转发 tool JSON”已被 `AI-TA-11` 的“只发当前 turn sink 产出、无 sink 不发、PopRecent 退役”替代；旧原文保留在上一表。

> **SPEC-0039 supersession（2027-01-01，ADR-0002 / SPEC-0040 阶段 1）**：上表不再保留 SPEC-0039 的 pending 行；AC-AIC-18 与 AC-AIC-20 恢复为完整 current。SPEC-0039 的 AI-CSB-01..06 去向与 D3 阶段承接边界见 mall-ai `docs/adr/0002-spec-0039-adr-0056-supersede.md`；本 change 不把未实施的 D3 行为冒充当前 canonical 行为。

### 4.2 Turn/Action v1 AC（合入自 SPEC-0032）

| AC | 验收标准 |
|---|---|
| AI-TA-01 | 已接受 Chat 的每个 AI/SSE 事件（含 BFF 合成 mid-stream error）携带同服务器签发 turn 身份；首个事件前错误无可见 turn；客户端不能指定/覆盖 |
| AI-TA-02 | 同一 `(user, session)` 单活跃 turn；并发冲突在模型/工具前拒绝，0 会话/业务改动 |
| AI-TA-03 | 成功/失败/取消/超时释放槽；terminal commit 以 active lease 原子 fencing，失租旧 turn 不能 append/done；崩溃残留有界过期后可再次发起，无自动恢复 |
| AI-TA-04 | 失败/取消/超时/空答案不追加 assistant 历史；既有历史保留 |
| AI-TA-05 | `draft_cart` 与 admin campaign HITL 草案绑定 owner+生成 turn；admin HITL Start 还须请求 turn 与 action turn 一致且来自同一 admin Chat；Cart 允许同 owner 后续 turn 确认先前成功草案；跨 owner、生成 turn 未成功/过期、未知/旧 unbound 不写 |
| AI-TA-06 | 成功 turn 的确认保留既有价格/库存/幂等/未关闭草案语义且只写一次 |
| AI-TA-07 | 旧 Chat 客户端与既有成功 `draft_cart` 流程兼容（fixture 可迁移、断言不放宽）；新增字段 additive；不再重放 PopRecent 旧草案 |
| AI-TA-08 | 不新增 AI 写工具/写 RPC，只读 allowlist 不变；admin campaign HITL 原有审批权限与 promotion 写入语义保持（Start 新增同一 Chat turn 绑定） |
| AI-TA-09 | Redis/Turn 状态连接/写失败→UNAVAILABLE 且在模型/工具前 fail-closed，缺失记录才 NOT_FOUND；含 fault-injection，AI 故障不影响主链路 |
| AI-TA-10 | 并发/race：同会话并发一胜一冲突、同草案并发确认至多一次 Cart 写入；同 turn >1 action-bearing proposal 时整个 turn 失败（无 done/history/action） |
| AI-TA-11 | v1 不再通过 PopRecent 跨 turn/跨 session 重放 draft；无本 turn sink 不发 draft；Release 时将 SPEC-0007 AC-AIC-10 标 historical |
| AI-TA-12 | admin Chat UI 可流式显示回答/tool/campaign draft action 与 turn/action 身份；发起审核只用同 turn_id/action_id 并接既有 Start/确认/Abort；失败无 fallback；旧 direct Start 按钮禁用，admin-web typecheck/build 及既有 Playwright E2E 同 head 两次通过 |

### 4.3 v2 事件 AC（合入自 SPEC-0041，Release `AI-STREAM-V2-01-R1`）

| AC | 验收标准 |
|---|---|
| AI-ST-01 | v2 产生端词汇：`delta`/`tool_call`/`tool_result`/`usage`/`done`/`error` 实际产生，`draft`/`attribution` 语义同前，`interrupt` 不产生（负例守卫）；全事件同 turn 同一 server-issued `turn_id`；`usage` 先于 `done`；`done`/`error` 终态互斥且 error 后无 done |
| AI-ST-02 | 真流式：首 `delta` 非全量聚合（结构性断言）；工具轮产生 `tool_call`/`tool_result` 事件；`tool_result.summary` ≤256 字符且脱敏、缺失时计数/形态摘要回退；畸形 args/交错/unknown tool 的 fail-closed 语义与 v1 一致 |
| AI-ST-03 | 并行 action 判定面：每 turn 至多 1 个 `draft` 事件；并行交错下以 sink 计数判定，超限整 turn 失败（对齐 AI-TA-05..07 且断言不放宽）；TTFB/端到端数值验收仅在 SPEC-0041 冻结校准口径判定，全链层断言时序与非聚合 |

`AC-AIC-06` 的"delta/tool/error/done；空答案 error"由 `AI-ST-01..03` 整体替代（`tool`→`tool_call`/`tool_result` 为经授权的一次性改名；此后事件面变更遵循 ADR-0004 增量纪律）。

### 4.4 会话 scope AC（合入自 SPEC-0043，Release `AI-SESSION-V2-01-R1`）

| AC | 验收标准 |
|---|---|
| AI-SS-01 | 同 scope `(user_id, surface, context_kind?, context_ref?, runtime_ns) + client session_id` 会话历史连续装载（单窗 ≤20 条/30min TTL 语义不变；写续 TTL，读仅 LRU touch 不续窗） |
| AI-SS-02 | 跨 scope 互不可见：surface（服务端由 admin 标志派生）、context kind/ref、runtime_ns、client session_id 任一不同即异窗；同 (uid,sid) 跨面/跨上下文装载零泄漏（内容级断言） |
| AI-SS-03 | scope 输入非法 fail-closed：未知 context kind 维持既有 `InvalidArgument`（"invalid chat context"），0 键写入；归一化（控制字符剥离、ref 128-rune/sid 64-rune 截断）后同串=同窗为声明语义；身份仍只来自 user_id（hint 非授权） |
| AI-SS-04 | client `session_id` 保留为 scope 输入之一（BFF 铸造不变，AC-AIC-18 "开新对话"语义保持）；preference 使用记录与 feedback 随 scope 归因（`ai:prefs:applied:<uid>:<ScopeID>`；feedback 值 +`feedback_scope{surface,scope_id|candidates+ambiguous|unresolved,conflict,source}`，`session_id` 字段不动） |
| AI-SS-05 | turn/lease、draft/action、checkpoint、usage/rate 键语义与格式零改动（粗粒度 `(user, client session)` lease 为有意超集）；feedback 判定序=请求显式字段→by-sid 一等索引（存活校验）→unresolved，冲突记 `scope_conflict` 不静默 |
| AI-SS-06 | 每用户并存窗口 ≤16（LRU 单 Lua 原子：窗口键/idx/smap/by-sid 同灭，ms 评分）；切换悬崖：历史键一次性作废不迁移不双读，旧代码回滚对称作废，披露入 Release record |

配套机制权威：键族/归一化/判定序细节 = SPEC-0043 包 `contracts/state-keys.md` + `data-model.md`（§4.1 映射不复制正文）。

### 4.3 客户记录上下文 AC（合入自 SPEC-0035）

以下 AC 合入自 SPEC-0035；旧 AC 未 supersede。

| AC | 验收标准 |
|---|---|
| AC-AIC-15 | 订单详情页入口：打开订单详情页的“问 AI”后，当前订单自动成为活动上下文，客户无需重新输入订单号；回答使用当前订单可读取的数据，不编造状态/金额/动作 |
| AC-AIC-16 | 售后详情页入口：打开售后详情页的“问 AI”后，当前售后单自动成为主要上下文；关联订单只经当前用户有权访问的现有读取路径获取，并区分两类记录 |
| AC-AIC-17 | 所有权与安全：上下文不构成授权；user_id 只来自服务端；非本人、不存在、格式错误或类型不匹配的上下文不读取/不展示、不泄露存在性；会话/turn/偏好隔离保持 |
| AC-AIC-18 | 上下文生命周期与兼容：活动上下文可见且可移除；通用入口无上下文；切换记录不静默复用上一记录；旧客户端无上下文字段行为不变 |
| AC-AIC-19 | 上下文回答：基于当前权威记录/只读工具结果；在数据支持时给出当前状态、下一步和适用政策/已有页面入口；不编造或承诺结果；失败时明确无法确认 |
| AC-AIC-20 | 只读与回归：不新增订单/售后写入 RPC、写入工具、业务状态；不执行取消/退款/确认收货等动作；现有 draft/Turn/Action/偏好/会话行为不变 |
| AC-AIC-21 | 失败隔离：AI 关闭/模型/工具失败不阻断订单/售后页面和主链路；上下文入口遵守 AI 可用性；失败不产生伪造回答或业务状态 |
| AC-AIC-22 | 可复跑验证：提供覆盖订单/售后上下文、无上下文/通用回退、越权/不存在/格式错误及工具失败的评测/测试；真实模型 live 结果未跑前不得声称已验证 |

## 5. 状态所有权

| 数据 | 唯一写入方 | 说明 |
|---|---|---|
| session `ai:sess:*` | ai-chat | 30m/20 msgs |
| rate limit | ai-chat | per user |
| usage/budget | ai-chat | per user/global |
| breaker | ai-chat | provider failure state |
| preferences/attribution | ai-chat | 非 admin |
| draft | ai-tools-hitl | chat 只转发当前 turn sink 的成功 action proposal |
| turn active/done `ai:turn:{<user>}:*` | ai-chat | active lease TTL=timeout+5s；done ≥30m；terminal commit 仅本 turn 可写 |
| campaign action `ai:action:<id>` | ai-tools-hitl | owner/admin/turn/type/draft_hash/payload/state，TTL 30m；PROPOSED→CONSUMED 原子 claim |
| customer record context（request-only `AIChatContext`） | none（不持久化） | 只通过现有用户归属的 Order/AfterSale 读路径解析；admin 忽略；不写 session/Redis/DB/业务状态 |

## 6. 接口/事件/错误

- gRPC：`Chat`（server stream）。
- 客户 `AIChatRequest` additive `AIChatContext context = 5`（`kind`/`ref`）；public `/api/v1/ai/chat` 接受 optional `context`，BFF 校验形状后转发；无 context 旧请求保持不变；admin 请求忽略 context。不新增 route/RPC/event。
- 事件：v2 词汇（`AI-ST-01..03`）：`delta`/`tool_call`/`tool_result`/`interrupt`（保留，阶段 2 不产生）/`draft`/`attribution`/`usage`/`done`/`error`；`AIChatEvent` additive `turn_id`/`action_id`/`action_type`（历史，AC-AIC-06 文本已替代）；**C-A v1.1.0 additive `payload_json`**（tool_call/tool_result/usage 结构化载荷；逐事件结构权威 = `contracts/ai/cb/events.schema.json` + `cb/wire-mapping.md`，ADR-0004 决策 4/5；既有字段零变更）。
- 错误：Unavailable（disabled/breaker/usage load/Redis 或 turn/action store 连接/写失败）、Invalid（user/message/length）、ResourceExhausted（rate/budget）、Aborted（同 user/同 session 活跃 turn 冲突）、Internal。
- 上下文错误：`InvalidArgument`（形状/类型非法）、泛化 `NotFound`（不存在或非当前用户，不泄露存在性）、`Unavailable`（依赖/Internal/Unknown/DataLoss/Unimplemented 等读取失败）；错误不回显 ref，失败在模型/session 前返回。
- `draft_cart`：存储 turn_id；Get/Complete 在既有 done 幂等后只校验 owner 与生成 turn 的 done（无当前 turn 入参；同 owner 后 turn 可确认先前成功草案）；旧 unbound/无 done fail-closed。
- admin HITL：`StartCampaignDraftRequest` 只接受 `turn_id`+`action_id`；从 `ai:action:<action_id>` 校验 owner/admin/type/turn/done、stored payload hash 与 state，原子 claim 后才创建一个 checkpoint；旧字段不 fallback，旧 unbound checkpoint 不可确认。
- 依赖：agent runner、session store、limiter、usage store、breaker、RAG/tools（通过 agent）。

## 7. 异常/恢复

- disabled/breaker：Unavailable，不调用模型。
- stream 失败：error event，不 append 不完整答案。
- session load 失败：Unavailable；append 失败：warn，答案已交付。
- 偏好加载失败：静默忽略（当前行为，待确认）。
- 客户端断开：canceled；commit 前取消不 append/done，commit 后终止不撤销 success/action。
- Redis 连接/写失败：UNAVAILABLE，fail-closed；缺失记录才 NOT_FOUND；损坏/语义冲突 CONFLICT；不得伪装 NotFound/Internal 继续写。
- 失租/迟到 turn：terminal commit CAS 拒绝，不 append/done/action；release 用 fresh context，失败由 TTL 兜底。
- 上下文读取/校验失败：fail-closed，按 §3.4/§6 错误分类，不调用模型、不读/写 session、不产生 action；defer 释放 turn；admin context 忽略。
- AI 故障：不影响主链路。

## 8. 兼容/回滚

- 事件类型 additive；新增 `turn_id`/action 字段为 additive，旧客户端可忽略；新增字段不能当授权。
- session key hash；client session_id 变化即新会话。
- 升级后旧 unbound `draft_cart`/HITL checkpoint 一律 fail-closed，必须重新生成；已确认旧记录的既有 done 幂等读取可返回原确认，不产生新写入。`PopRecent` 重放不再存在。
- 回滚：关闭 AI/停止 chat；不写业务状态；turn/action/hitl key 自然过期；不得恢复旧无 turn Start/PopRecent 旧路径，不写 DB。
- 会话 scope 切换（`AI-SESSION-V2-01-R1`）：历史键切至 `ai:sess:v2:*` 命名空间，旧 `ai:sess:<uid>:*` 不迁移/不双读/不删除（TTL 蒸发）；老用户续聊=空历史继续（无错误）；切换时刻在途未完成 turn 正常收尾、其 done 追加落新窗首条（该 turn 早先历史随作废蒸发，机制上不可区分旧新 turn）；回滚=新键对旧代码不可见，对称作废；`AI_RUNTIME_NS` 变更视同再切换。`AIFeedbackRequest` field 5/6 为 optional additive，旧调用方走服务端 by-sid 索引归因（unresolved/ambiguous 诚实标记）。
- `AIChatContext`/BFF context additive；旧客户端不设置 field 5 保持原行为。回滚可移除 context 输入/服务端快照注入/storefront 入口/前端 episode，不改既有 chat/session；无数据迁移或业务状态清理。

## 9. Known gaps

| # | Gap | owner/expiry |
|---|---|---|
| 2 | 偏好加载失败静默忽略是否契约未定 | lead / 阶段 3 Release（AI-SESSION-SCOPE-V2-01） |
| 3 | usage 日切/全局并发口径未定义 | lead / 阶段 3 Release（AI-SESSION-SCOPE-V2-01） |
| 5 | 真实模型 live context eval、真实模型手工 UAT、第二客户 live 越权未运行（UAT `AI_PROVIDER=mock`；human 2026-12-30 按当前证据 Release，live 保留为 known limitation）；F3 live eval 断言由 human 接受为 follow-up | lead / follow-up（§12-4 A：live 为 known limitation） |
| 6 | session-reuse residual：服务端尚未按 context 强制重键 session（SPEC-0039 已停止/由 ADR-0002 supersede；D3 阶段 3 将承接 scope 模型） | lead / 阶段 3 Release（AI-SESSION-SCOPE-V2-01） |

> **2027-01-01 v1.4.0 closure（阶段 3，Release `AI-SESSION-V2-01-R1`）**：#2 关闭——偏好加载失败=fail-open 契约（继续无偏好 + warn + `mall_ai_preference_load_failures_total`；WRONGTYPE 注入测试）；#3 关闭——usage=UTC 自然日切 + 软限额 + turn-start 日归属（`TestUsageDayAttribution`）；#6 关闭——服务端 scope 强制重键（`AI-SS-01..06` 全链，真 Redis seam 169 PASS ×2/race）。live/UAT known limitation 与 §12-4 A 延续不变。

> **2027-01-01 v1.3.0 closure（阶段 2）**：原 gap #1（timeout/长度/session TTL/20 边界覆盖）已在 Release `AI-STREAM-V2-01-R1` 关闭（SPEC-0041 T020 边界覆盖负例 + T017 并发计时口径测试；本地/fake 环境，非 live）。#2/#3 expiry 由"阶段 2/3"收敛为阶段 3。

> **2027-01-01 closure**：原阶段 1 继承 gap #4（失败隔离无故障注入测试）已在 Release `AI-RUNTIME-V2-01-R1` 关闭；证据为服务层 limiter/usage/session/model/熔断故障注入与 gin BFF AI-unavailable 回归（本地/非 live）。live/UAT 限制仍为 known limitation，不据此宣称已 live 验证。

## 10. ADR

- [ADR-0020](../../docs/adr/gin/0020-ai-chat-orchestration.md)：入口校验/配额/熔断/会话/偏好/事件/失败隔离。
- [ADR-0001](../../docs/adr/gin/0001-internal-trust.md)：BFF 信任边界；可选 context 只是提示，`user_id` 仍只来自访问令牌。
- [ADR-0050](../../docs/adr/gin/0050-ai-turn-action-protocol.md)：AI Turn / turn-scoped Action v1（Release `AI-TURN-ACTION-01-R1`，2026-12-20）。
- provider 适配/模型选择归 ai-provider；不在此重复。

## 11. Backfill

- 来源：`internal/services/ai/{service,session,context,tool_stream,agent}.go`、`service_test.go`、`breaker_test.go`、`preferences_test.go`、`usage_test.go`；AI Turn/action delta 来自 `internal/services/ai/{turn,turn_action,context,service,cart_draft_store,cart_draft_tool,adk_hitl}.go`、真实 Redis 测试与 `frontend/e2e/admin-ai-turn-action.spec.ts`。
- 2026-12-30 Release `AI-CONTEXT-ASSIST-01-R1`（SPEC-0035）：客户订单/售后上下文来自 `internal/services/ai/{chat_context,service}.go`、`internal/services/gateway/ai_handlers.go`、`frontend/apps/storefront-web/{components/AiAssistant.vue,stores/aiAssistant.ts,pages/orders/[orderNo].vue,pages/after-sales/[no].vue}`、`cmd/ai-eval` 与 `deploy/eval/context-cases.yaml`；AC-AIC-15..22 状态见 §4.3。
- 置信度：中高；AC-AIC-03/07/11/12/13 未验证。
- 未知项按 §9 处理。
