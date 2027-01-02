---
id: SPEC-0043
title: AI Runtime v2 阶段 3：服务端会话 scope 与键迁移
status: released
version: 1.0.0
updated_at: 2027-01-01
owner: lead
approved_by: human
approved_at: 2027-01-01
change_id: AI-SESSION-SCOPE-V2-01
domain: ai
supersedes: ["SPEC-0007 AC-AIC-13", "SPEC-0007 AC-AIC-14", "SPEC-0007 §9 gap #2", "SPEC-0007 §9 gap #3", "SPEC-0007 §9 gap #6"]
superseded_by: null
adr: ["ADR-0002（阶段 3 承接承诺，本包兑现）"]
contracts: ["contracts/ai v1.2.0（Q6=B：AIFeedbackRequest additive optional 字段）"]
---

# Feature Specification: AI Runtime v2 阶段 3：服务端会话 scope 与键迁移

**Feature Branch**: `0043-session-scope-v2`（起点 `origin/main@514ae19`，声明于 `.tmp/review/AI-SESSION-SCOPE-V2-01/START.md`）
**Created**: 2027-01-01
**Status**: **Released — `AI-SESSION-V2-01-R1`**（human 2027-01-01，T020 批准合入+发布；Release record 见文末）。原批准注记：Approved（T004；PRE-REVIEW 两轮：首轮 BLOCK→折叠→复审 APPROVE WITH COMMENTS→comments 清零）。
**Risk class**: **高**（状态悬崖=AI 服务会话状态键迁移；提案 §6 行 3、§10.24 硬要求）。完整原生路径 + 实施前独立 PRE-REVIEW（**无豁免**）+ 实施后独立 CODE-REVIEW。首个真破坏性状态悬崖：旧键不迁移、切换即失效。
**路由**: **mall-ai 主导 + 一次 C-A additive 契约动作**（键权威在本仓；Q6=B 使 `contracts/ai` 出现 optional 字段 minor→v1.2.0，走草稿 SHA→human→tag 契约工作流；旧消费方 wire 兼容，gin 无必须跟进，BFF 若填充新字段属可选后续 change；不拉 root 控制面，人类裁决与出口记录留治理位——pilot §10.24 + human Q6 裁决 2027-01-01）。
**Input**: 提案 §4-D3（键决策表**原样定死**）、§4-C7（悬崖披露）、§6 在途状态处置表、§5-4/§5-5（出口量化口径）；ADR-0002 AI-CSB-01..06 承接表；SPEC-0007 §9 gap #2/#3/#6（expiry=本 Release）；SPEC-0040/0041 Release 基座；SPEC-0032 FR-011 与 SPEC-0039 FR-009 披露措辞先例。

## Change delta（阶段 3 计划；结果列随 human 批准/Release 更新）

| operation | canonical / 契约 reference | 变化 | 结果 |
|---|---|---|---|
| MODIFIED | SPEC-0007 §3/§6 AC-AIC-13/14（历史装载与延续） | 历史装载键由 `(user, client session_id)` 改为**服务端派生 scope**；同 scope 连续性、跨 scope 隔离、校验 fail-closed 进入新条款族 `AI-SS-01..06`（承接 AI-CSB-01..06，AI-ST/SSE v2 语义不动） | merged 2027-01-01 in Release `AI-SESSION-V2-01-R1`（详见本包 Release record） |
| ADDED | SPEC-0007（新条款） | scope 模型定义（D3）：`scope = (user_id, surface, context_kind?, context_ref?, runtime_ns)`，客户端 `session_id` 保留为 scope 输入之一（"用户开新对话"语义与 AC-AIC-18 域不移除）；per-user 历史驻留总量上界新条款 | merged 2027-01-01 in Release `AI-SESSION-V2-01-R1`（详见本包 Release record） |
| CLOSED | SPEC-0007 §9 gap #6（session-reuse residual） | 服务端按 context 强制派生 scope 即本包交付面 | merged 2027-01-01 in Release `AI-SESSION-V2-01-R1`（详见本包 Release record） |
| MODIFIED | SPEC-0007 §9 gap #2（偏好加载失败静默） | 处置定稿为显式契约（选项待 clarify） | merged 2027-01-01 in Release `AI-SESSION-V2-01-R1`（详见本包 Release record） |
| MODIFIED | SPEC-0007 §9 gap #3（usage 日切/全局并发口径） | 口径定稿写入条款 | merged 2027-01-01 in Release `AI-SESSION-V2-01-R1`（详见本包 Release record） |
| MODIFIED | mall-ai `contracts/ai/`（C-A，Q6=B） | `AIFeedbackRequest` 新增 optional `admin` + `context`（复用既有 `AIChatContext` 形状）→ `contracts/ai v1.2.0` additive minor：草稿 SHA→human→tag（Q7 先例同构）；既有字段零变更、旧调用方忽略新字段；feedback 记录面见下行 | merged 2027-01-01 in Release `AI-SESSION-V2-01-R1`（详见本包 Release record） |
| UNCHANGED | C-B 事件段（v1.1.0 不动）、turn/lease 键 `(user, client session)`（AI-TA-02）、draft/action 键与 claim（AI-TA-05）、BFF 铸造 session_id（SPEC-0021）、SSE v2 事件、Redis 非会话键（`ai:action`/`ai:hitl:*`/`ai:cart:*` 语义） | 零契约/键语义变更；scope 为 mall-ai 内部派生 | merged 2027-01-01 in Release `AI-SESSION-V2-01-R1`（详见本包 Release record） |
| DISCLOSED | Release record（本包 + SPEC-0007 §4.1 映射） | 切换悬崖一次性作废披露、在途状态处置表逐项定稿 | merged 2027-01-01 in Release `AI-SESSION-V2-01-R1` |

> scope 本体不是对外契约（客户端不可指定 scope 内容，`session_id` 仍由 BFF 铸造并透传），不进事件面；本包唯一契约动作 = Q6=B 授权的 `AIFeedbackRequest` optional 字段（C-A additive minor → `contracts/ai v1.2.0`，**触发**契约工作流 §5 草稿 SHA→human→tag，Q7 先例同构）；C-B 零触。破坏性面是**存储态悬崖**，按 §6 直接切换 + fail-closed + 排空披露处置。

## D3 键决策表（提案 §4-D3 原样定死，不留开放——§10.24 硬要求）

| 键/记录 | v2 权威（本包定稿） | 触及已批 AC |
|---|---|---|
| history 装载 | 服务端 scope | AC-AIC-13/14 → 本包 `AI-SS-01/02`；吸收 SPEC-0039（ADR-0002：AI-CSB-01..04/06 承接） |
| active-turn lease | 维持 `(user, client session)`（粗粒度超集，不外溢） | AI-TA-02 不变 |
| draft/action 绑定 | 维持 owner/turn/action 现键 | AI-TA-05 不变 |
| preference 使用记录 | **随 history 迁入 scope（Q1=a）**：使用记录与历史同键同寿命，单一真相源；旧记录作废并入 history 同一悬崖披露 | AC-AIC-09 行为回归 |
| feedback 条目 | 增记 scope 维度，保留 client session_id 字段 | 无既有 AC 破坏 |
| BFF 铸造 session_id | 不变 | SPEC-0021 不变 |
| per-user 历史驻留总量 | **并存窗口上限 16/用户，LRU 淘汰（Q2=a）**：超限即淘汰最久未用窗口（删窗口键+索引项）；单窗 20 条/30min TTL 不变；实现含 per-user zset 索引键 | 新增条款 `AI-SS-06` |

scope 组件取值（非开放项，本包定死）：`surface ∈ {storefront, admin}`（由请求 admin 标志派生，客户端不可越指）；`context_kind/context_ref` 来自既有请求 context 提示字段（ADR-0001：context 是提示不是授权，身份仍只来自令牌/user_id）；`runtime_ns` 取部署级配置 `AI_RUNTIME_NS`（空=默认命名空间），仅作结构位支持未来多代并存，本阶段单值。

## Clarify decisions（2027-01-01，human ask-question 逐项裁决，不捆绑）

| # | 问题 | 裁决 |
|---|---|---|
| Q1 | preference 使用记录键迁移取舍（D3 行 4） | ✅ **随 history 迁入 scope**：单一真相源、AI-CSB-02 隔离语义完整；旧记录作废与 history 悬崖同批披露，无额外悬崖 |
| Q2 | per-user 历史驻留总量上界（D3 行 7） | ✅ **并存窗口上限 16/用户 + LRU 淘汰**（淘汰=删窗口键+索引项）；存储上界可算 16×20 条/用户；不选"不设限"（治理不接受无理由） |
| Q3 | gap #2 偏好加载失败处置 | ✅ **fail-open 契约化 + 观测点**：读取失败按无偏好继续对话（现行为升为条款），配 warn 日志 + 专用 metric 点位；理由锚定 AI-1 故障隔离。不触 C-B 契约（拒绝新增降级事件面，阶段 2 刚冻结） |
| Q4 | gap #3 usage 日切/全局并发口径定稿 | ✅ **UTC 自然日切 + 软限额**：turn 开始读当刻计数判定、结束原子 HINCRBY 入账；允许单并发 turn 至多一个 in-flight 超额，禁止跨日回填错账（入账日记 turn 开始日）。键格式维持现状（`ai:usage:<UTC yyyymmdd>:…`），语义正式化 |
| Q5 | 切换窗在途状态逐项处置 | ✅ **非历史键跨切可用 + 在途 turn 自然收尾**：turn/lease、`ai:action`、`draft_cart`、HITL checkpoint 键未变→跨切可用（现状语义）；在途未完成 turn 正常收尾，done 追加落在新 scope 成为该窗口首条（该 turn 早先历史随作废蒸发，机制上不可区分旧新 turn，必然行为）；披露写死 Release record + 部署前尽量排空 lease 的操作约束。拒绝 B（turn 键加 epoch 违背 D3「lease 键不变」）与 C（全量作废违背「维持现键」承诺） |
| Q6 | feedback 条目 scope 维度来源：`AIFeedbackRequest` 无 admin/context 输入，完整 ScopeID 不可重建（独立审查巡线发现，D3 行5 张力） | ✅ **B + 充分利用 Eino 能力（human 2027-01-01）**：① C-A additive：`AIFeedbackRequest` 增 optional `admin`/`context`（Q7 先例，contracts/ai v1.2.0 走草稿→human→tag）；② 即时精确：Chat 回合经 **ADK `WithSessionValues`**（chatmodel.go:174/call_option.go:52，Eino 类型不出边界）携带服务端派生 scope，服务层写侧车 `ai:sess:v2:{uid}:by-sid:<sha12(sid)>`（TTL 31m，随 LRU 连带清理）；`SubmitFeedback` 判定序=请求显式字段→侧车反查（唯一→精确 scope_id；多命中→candidates+ambiguous；无→unresolved），旧 BFF 不改即得精确/诚实歧义（research R-9/R-10） |

## User Scenarios & Testing

### US1 - 同 scope 会话连续性（P1，AI-CSB-01）
同一用户在同一 surface、同一上下文（含客户端 `session_id` 输入）内继续对话时，历史连续装载；开新对话（新 `session_id`）历史重新开始。

**Acceptance Scenarios**:
1. Given 用户在 storefront 会话 A 完成两轮对话，When 同 (user, surface, context, session) 再发起，Then 服务端装载到前轮历史（≤20 条既有上限不变）。
2. Given 同用户开新 `session_id`，Then 历史为空、行为等价新会话（AC-AIC-18 语义保持）。

### US2 - 跨上下文/跨面隔离与 fail-closed（P1，AI-CSB-02/03）
不同 scope 的历史互不可见；scope 输入非法/越界时不静默跨界读写。

**Acceptance Scenarios**:
1. Given 同用户先后以 context X 与无 context 请求（admin=false），Then 两者历史相互不可见（服务端按派生 scope 强制重键，客户端 session_id 相同也隔离）。
2. Given storefront 请求声称 admin scope 输入（越指），Then 以令牌身份为准/拒绝（AI-3 身份边界，不产生跨面读写）。
3. Given 派生 scope 组件非法（超长/非法字符），Then fail-closed 返回既有 InvalidArgument 语义、无副作用（0 写入）。

### US3 - 切换悬崖与在途状态处置（P2，AI-CSB-06/C7/§6 表）
v2 scope 命名空间上线即一次性作废旧历史键（不迁移、不双读）；在途状态按 Q5 定稿处置并披露。

**Acceptance Scenarios**:
1. Given 部署切换完成，When 老用户携旧会话续聊，Then 装载空历史继续服务（无报错、无跨读旧键），Release record 披露一次性作废。
2. Given 切换时刻存在各在途态（turn/draft/action/checkpoint），Then 行为=Q5 定稿逐项，且任一态不产生跨用户/跨 scope 泄漏（负例断言 0 副作用）。
3. Given 旧键已过期/被外部注入，Then 新实现绝不读取旧键（键空间完全分离）。

### US4 - 旁路记录随 scope 一致（P2，D3 行 4/5 + gap #2）
preference 使用记录与 feedback 的 scope 维度按 Q1/定稿形状落地；偏好加载失败处置=Q3 定稿。

**Acceptance Scenarios**:
1. Given 偏好档案生效的对话，Then 使用记录与 attribution 事件行为不回退（AC-AIC-09 回归）。
2. Given 偏好存储读取失败，Then 行为=Q3 定稿（契约化，不再"未定"）。
3. Given feedback 提交，Then 条目含 scope 维度且保留原 session_id 字段（旧字段语义不破坏）。

### US5 - usage 口径定稿（P3，gap #3）
usage 日切（本地/UTC、跨日竞态）与全局并发计数口径写入条款并有测试锚点。

**Acceptance Scenarios**:
1. Given 日切时刻并发写入，Then 计数归属=Q4 定稿口径且无丢失/双计（测试锚点）。

## Requirements

- **FR-001**: MUST 以服务端派生 scope 为历史唯一装载键：`scope = (user_id, surface, context_kind?, context_ref?, runtime_ns)` + 客户端 `session_id` 输入；键格式/哈希规则在 plan 定稿并写入条款，客户端不可指定 scope 本体。
- **FR-002**: MUST 保持 turn/lease、draft/action、feedback 之外的既有键语义零改动（D3 表）；不新增业务写 RPC；身份仍只来自 user_id（ADR-0001）。feedback 相关变更仅限 Q6=B 授权的 `AIFeedbackRequest` optional 字段（additive minor）；C-B 事件段零触。
- **FR-003**: MUST 跨 scope 隔离为机制化断言：真 Redis seam 下跨用户/跨 surface/跨 context 负例（读写不可见、0 副作用），非仅文档。
- **FR-004**: MUST 直接切换 + fail-closed：旧 `(user, session)` 历史键不迁移不双读；切换披露（一次性作废）入 Release record，措辞对齐 SPEC-0032 FR-011 / SPEC-0039 FR-009 先例。
- **FR-005**: 在途状态处置表（turn/draft_cart/action/checkpoint/history）逐项定稿"跨切可用"或"fail-closed 重生成+披露"（Q5），无遗留开放格。
- **FR-006**: per-user 并存历史窗口 MUST ≤16，超限 MUST 按最近使用淘汰最旧窗口（淘汰=删该窗口键及其索引项，原子性有测试锚点）；单窗 20 条/30min TTL 语义不变。
- **FR-007**: gap #2/#3 MUST 以定稿文本入 canonical：偏好加载失败=fail-open 契约 + 观测点（warn+metric，无偏好继续）；usage=UTC 日切 + 软限额入账语义（turn 开始日入账、单并发至多一个 in-flight 超额）。各带测试锚点；SPEC-0007 §9 三行（#2/#3/#6）随本 Release 关闭。
- **FR-008**: 行为变更测试齐全：核心 seam 红测试先行；负例断言错误分类/状态不变/0 副作用；真实 Redis seam 同 head ×2 + race；`make verify`；无 live 凭据（§12-4 A 维持）。
- **FR-009**: 证据入 `.tmp/review/AI-SESSION-SCOPE-V2-01/` 不提交；PRE-REVIEW/CODE-REVIEW 双独立审查硬门（无豁免）；出口含量化口径（§5-4：会话状态读写延迟分位/键基数变化 + 既有 TTFB 门不回退）。
- **FR-010**: 环境纪律：seam 测试复用既有 redis-stack 实例（约定口优先，端口探测先行），禁止共享实例 FLUSHALL，测试键自清理，不新起容器。
- **FR-011**: feedback scope 判定序 MUST 为：请求显式 `admin`/`context`（Q6=B optional 字段，归一化同 chat 规则）→ 侧车 `ai:sess:v2:{uid}:by-sid:<sha12(sid)>` 反查（唯一命中→精确 `scope_id`；多命中→`scope_candidates`+`scope_ambiguous=true`；无→`scope_unresolved`），禁止猜测式精确化；侧车 MUST 与窗口共命运——机理（MJ-3 修复）：`ai:sess:v2:{uid}:smap`（hash：窗口键→sha12(sid)）与 by-sid 集、窗口键、idx 同 `{uid}` slot，LRU 淘汰在同一 Lua 内按被淘汰成员查 smap→SREM by-sid 成员→HDEL smap→DEL 窗口键；feedback 唯一命中前 MUST 校验窗口键 EXISTS（死 scope 降级 unresolved）；请求显式字段与侧车唯一命中冲突时以请求为准并记 `scope_conflict=true`（禁止静默）。

## Success Criteria

- **SC-001**: US1–US5 全部 AC 在本地/fake/真 Redis seam 下确定性通过（同 head ×2、race 绿）。
- **SC-002**: 旧键零跨读、新键零泄漏有机制断言（负例 + guard 测试），切换披露完整。
- **SC-003**: SPEC-0007 §9 #2/#3/#6 关闭 + AI-SS 族/映射写入 §4.1/§8（Release 合并回 canonical，ADR-0002 承接承诺兑现清单逐项）。
- **SC-004**: 双独立审查无未关闭 blocker；human Release record 含悬崖披露、Q1–Q6 裁决结果、C-A additive 动作与侧车设计、known limitations。
- **SC-005**: 出口量化：会话状态读写分位基线与切换前后键基数记录在案；TTFB/端到端既有门不回退。

## Edge Cases

- 同用户并存窗口达 16 上限：LRU 淘汰最旧窗口；被淘汰窗口键与索引项 MUST 同步消失（无幽灵条目）。
- context 提示字段值碰撞（kind 相同 ref 不同 / ref 超长截断后碰撞）：派生规则必须无歧义。
- admin↔storefront 同 session_id：必须互不可见（surface 进键）。
- 部署回滚：v2 新键在旧版本代码下为未知前缀——回滚=再次作废新键（与悬崖对称，披露）。
- 切换窗口进行中的 turn（lease 键未变，Q5=a）：正常收尾、done 追加落新 scope 首条；客户端断开路径维持 canceled 语义。
- `runtime_ns` 空值与配置变更：视为不同 scope（一次性作废语义，披露）。

## Out of Scope

D4 HITL 模型驱动化（阶段 4）、子 agent/事件透出（阶段 5）、RAG 管线（阶段 6）、`runtime_ns` 多代并存运营、客户端可见 scope API、旧键数据迁移/双读、跨仓契约变更（除 Q6=B optional 字段外无；BFF 填充新字段属可选后续 change，非本包验收面）。

## Assumptions

- 键格式与哈希策略（命名空间前缀、截断长度、zset 索引键名）由 plan 定稿后写入 AC；本 spec 锁定语义面。
- 20 条上限/30 分钟 TTL 维持现值（SPEC-0041 T020 已闭环），Q2 只定"并存窗口总量"新维度。

## Release record

| 项 | 值 |
|---|---|
| release_id | `AI-SESSION-V2-01-R1` |
| approved_by | human |
| approved_at | 2027-01-01 |
| source | SPEC-0043（approved 1.0.0，T004 同日 ask-question 批准）；clarify Q1–Q6 全部 human 逐项裁决（2027-01-01，不捆绑；Q6=B 附"充分利用 Eino 能力"指示）。Release 批准由 human 明确作出（本会话 T020 选项"批准，按清单执行回写"），作者据此记录，非自批 |
| scope | 服务端会话 scope 键迁移（D3 表七行定死落地）：历史/preference 使用记录入 scope 命名空间 `ai:sess:v2:*`（一等值对象 SessionScope，旧 (uid,sid) 签名删除）；16 窗 LRU（单 Lua 含 smap/by-sid 共命运，ms 评分）；by-sid 一等索引 + feedback `feedback_scope` 判定序（显式→存活侧车→unresolved，conflict 记录）；gap #2 fail-open 契约化、#3 UTC 日切+软限额+turn-start 归属、#6 关闭；C-A `contracts/ai v1.2.0`（`AIFeedbackRequest` optional `admin`/`context`）；turn/lease、draft/action、checkpoint、usage/rate 键零改动；C-B 零触 |
| merged canonical | SPEC-0007 v1.4.0（§4.4 AI-SS-01..06/§4.1 映射/§6/§8/§9 #2#3#6 关闭）；ADR-0002 AI-CSB 承接兑现注记；specs/README；docs/configuration.md（`AI_RUNTIME_NS`、键 27→29）；docs/open-work.md；SPEC-0040 矩阵 scope 行。gin 侧无必须跟进（字段 optional；BFF 填充属可选后续 change） |
| verification | PRE-REVIEW 两轮（pr0043 独立上下文：首轮 BLOCK→折叠→复审 APPROVE WITH COMMENTS→comments 清零）；CODE-REVIEW 两轮（cr0043：首轮 APPROVE WITH COMMENTS（0 BL，MJ×3/MN×9）→处置（MJ-2 idx 幽灵为真 bug 根治：EXISTS-guarded touch + Lua 自净；MJ-1 四分支测试补齐；MJ-3 证据重造）→复审 **APPROVE**）；收口复跑于冻结 HEAD 5f2fb610：真 Redis seam（既有 redis-stack@6380，无 FLUSHALL）169 PASS/0 FAIL/1 合法 etcd-skip ×2（`# exit=0` 行内）、`-race` 三包 exit=0、`make verify` rc=0；Q1（TTFB/E2E/断流）门同 HEAD 复跑无回退；SC-005 出口：Append p50 0.57/p95 0.98ms、Load p50 1.41/p95 2.17ms、窗口基数 10/16（SCOPE-EXIT.json）；relock v1.2.0 后双模块 build/verify 复绿 |
| known_limitation | live 证据 N/A（§12-4 A 延续，本包全为本地/真 Redis 非生产）；**行为变更声明**：admin=true+非法 context 由 v1"忽略 context"变拒绝（InvalidArgument）；多字节 session_id 截断口径 byte→rune（turn/scope/feedback 三径统一，声明语义）；旧历史键一次性作废=用户可感知的上下文丢失悬崖（Q5=a 已裁决，切换排空为操作约束）；Eino `WithSessionValues` 未接入（R-9 定级修正为阶段 5 D5 样板，零工具读者时注入即死代码——CODE-REVIEW MN-3 判定 YAGNI 收敛）；外部预注入存量幽灵的正向 purge 独立用例留阶段 4 补强（防御层已由自净循环覆盖）；`AI_RUNTIME_NS` 生产部署值未定（默认 d） |
| rollback | 排空后整版本回退（`contracts/ai v1.2.0` tag 不可变，与 v1.1.0/v1.0.0 并存）；旧代码回退后 `ai:sess:v2:*` 不可见=对称一次性作废（新历史随 TTL 蒸发）；turn/action/hitl/usage 键跨版本连续；无 DB 迁移；`AI_RUNTIME_NS` 回滚不改键；重新发布需重新 human gate |
| post_release_addendum | **2027-01-02 闸内修复（G5）**：LRU 评分全序化。red=CI run 53285873546（docs-only 提交上 `TestScopeLRUBound` FAIL："oldest window survived LRU"，确定性复现）——ms 评分在快速 runner 上同刻并列，ZSET 回退 member 字典序淘汰错窗；fix=`scopeAppendScript`/新 `scopeTouchScript` 内 `score=max(µsNow, idxTop+1)` 单调 bump（脚本原子=全序），touch 路径并入脚本（顺带闭合旧非原子 EXISTS+ZADD 漂移），时钟统一 µs。零契约/AC/C-B 变化、无跨仓接收方；定性=**并入原 Release（`AI-SESSION-V2-01-R1`）作 addendum**（human 会话指示修复，2027-01-02）。验证见提交注记（本地真 Redis 连跑 + `-race` + TZ=UTC + CI 转绿）。 |

> 过程诚实记录：contracts 切片首次合并因分支失误成为 self-merge no-op（push 未含 main），当场发现并以真实 merge commit 17525f2 修正后推送；tag v1.2.0 指向契约内容 commit febda8c，可达性已核。
