# Implementation Plan: AI Runtime v2 阶段 3：服务端会话 scope 与键迁移

**Branch**: `0043-session-scope-v2`（起点 `origin/main@514ae19`） | **Date**: 2027-01-01 | **Spec**: [spec.md](./spec.md)

**Note**: 原生 `/speckit-plan` 产物。设计输入=提案 §4-D3/C7/§6 切换表、clarify Q1–Q6（human 2027-01-01 逐项裁决；Q6=B+充分利用 Eino 能力）、ADR-0002 AI-CSB 承接表、SPEC-0007 §9 #2/#3/#6、constitution v0.1.0（AI-1/2/3/5/7/8）、pilot §10.24。高风险：**首个真破坏性状态悬崖**；PRE-REVIEW 无豁免。路由（Q6=B 后）：mall-ai 主导 + 一次 C-A additive minor（`AIFeedbackRequest` optional `admin`/`context` → `contracts/ai v1.2.0` 契约工作流；旧调用方 wire 兼容，gin 无必须跟进）；C-B 零触；不建跨仓 brief。

## Summary

把会话历史装载键从 `(user, client session_id)` 切换为服务端派生 scope `(user_id, surface, context_kind?, context_ref?, runtime_ns) + session_id`：历史、preference 使用记录随 scope 迁移（Q1=a）；per-user 并存窗口上限 16 + LRU 淘汰（Q2=a）；gap #2 fail-open 契约化+观测点（Q3=a）、gap #3 UTC 日切+软限额语义化（Q4=a）；非历史键（turn/lease、`ai:action`、draft_cart、HITL checkpoint）跨切可用，在途 turn 自然收尾（Q5=a）；旧历史键不迁移、不双读，一次性作废+披露。键命名空间与旧键物理分离，回滚对称作废新键。

## Technical Context

**Language/Version**: Go（现基线 main，含阶段 1/2 Release）；Eino v0.9.24 不变（本包不触框架行为面）。

**Primary Dependencies**: 零新增（AI-7）——Redis（既有 go-redis v9）、`sha256`/stdlib、既有 Lua 脚本模式（`turnActionClaimScript` 先例）。

**Storage**: Redis。新键族（v2 命名空间）：
- 窗口：`ai:sess:v2:{<uid>}:<h24>`（hash tag `{uid}` 与索引同 slot；`h24`=sha256(scope-tuple)[:24]）
- 索引：`ai:sess:v2:{<uid>}:idx`（zset，member=窗口键，score=最后使用时间；LRU 依据）
- 偏好使用记录：`ai:prefs:applied:<uid>:<h24>`（Q1=a，随窗口同寿命维度）
- 旧键 `ai:sess:<uid>:<sha12(sid)>` 与旧 `ai:prefs:applied:<uid>:<sid>`：**不读、不迁、不删**（TTL 自然蒸发；切换披露）

**Migration**: 直接切换（无并行读、无回填）；部署前尽量排空 lease（操作约束，非机制）；悬崖披露入 Release record（措辞对齐 SPEC-0032 FR-011/SPEC-0039 FR-009）。

**Testing**: 真 Redis seam 同 head ×2 + race + 跨用户/跨 surface/跨 context 隔离负例（0 副作用）+ LRU 原子性（淘汰后键与索引项同步消失）+ 旧键跨读守卫（新实现读到旧键即 fail）+ 回滚对称断言（旧代码不读新键）。

**Project Structure / Scale**: ~8 文件触面：`internal/services/ai/session.go`（scope 派生/键/LRU Lua）、`preferences.go`（记录键）、`feedback.go`（scope 维度）、`context.go`/`chat_context.go`（surface/context 归一化复用）、service.go（recordPreferenceUse 传参）、配置 `AI_RUNTIME_NS`（platform/config）、对应测试。contracts/ 变更 = T004b（Q6=B C-A additive：proto+regen+BINDING 行）；cmd 仅 config 接线。

**Constraints**:
- AI-5：Redis 键所有权清单更新随本包（`specs/0043-session-scope-v2/contracts/state-keys.md`）。
- AI-3：surface 只能由服务端身份派生（`req.admin`），context 字段是提示不是授权；scope 不改变身份边界。
- 键长度/字符集防御：context_kind/ref 客户端可控——归一化（trim、长度帽、控制字符剥离）后哈希，杜绝键注入/爆破（既有 sessionKey sha 先例）。
- FR-010 环境纪律：seam 复用既有 redis-stack（探测优先 16379→6380），禁共享 FLUSHALL，不新起容器。
- WIP=1；阶段 4 在本包 human 出口前不启动。

## Constitution Check（阶段 3 复判）

| 条款 | 对齐 |
|---|---|
| AI-1 故障隔离 | 偏好加载失败=fail-open 契约化（Q3）；scope 派生失败 fail-closed 于 AI 请求面，不触业务主链路 |
| AI-2 写边界 | 纯 AI 自身状态键演进；无业务写、无新 RPC |
| AI-3 身份/作用域 | surface 服务端派生；身份仍只来自 user_id 注入；跨 scope 隔离=本包核心目标 |
| AI-5 状态与迁移 | 键所有权清单随迁移维护（state-keys.md）；不做长期并行、不伪报兼容；悬崖+回滚对称披露 |
| AI-6 契约版本 | C-B 零触；C-A 仅 Q6=B 授权的 optional 新增（additive minor，草稿 SHA→human→tag，Q7 先例同构）；scope 本体仍是内部派生，不进对外契约 |
| AI-7 技术栈 | 零新增依赖；`AI_RUNTIME_NS` 进既有配置面 |
| AI-8 矩阵/eval | 矩阵补"会话 scope 键族"行（结论口径=本地/真 Redis，非 live）；eval 基线不回退门（SC-005） |
| I.4 / spec-guide §6 | SPEC-0043 为 change packet；scope 条款合并回 SPEC-0007 canonical（§8 行 2 处置），feature spec 不作第二权威 |

**Result**: PASS，无新违例。两个**需显式处理的门**：
1. **AI-CSB 承接兑现清单**（ADR-0002）：01/02/03/04/06 → 本包 AI-SS 族条款与测试逐项映射，Release 合并时写入 SPEC-0007 §4.1/§8 并在 ADR-0002 承接表打完成注记；不得以"阶段 3 spec 存在"当行为批准（Release 为准）。
2. **悬崖 fail-closed 语义边界**：`draft→confirm` 链跨切保持（Q5=a）——confirm 走 turn/action 键，不涉旧历史键；但"以旧上下文生成的草案在新 scope 会话中确认"属披露项（草案载荷自洽，hash 绑定不变）。

## 重构原则（human 2027-01-01：彻底重构，非历史受限的补丁式）

1. **P-1 scope 一等值对象**：`sessionStore.Load/Append(ctx, uid, sid)`、`recordPreferenceUse(ctx, uid, sid, …)`、`sessionKey(uid, sid)` 等旧签名**删除重写**为面向 `SessionScope`（单一派生入口 `deriveSessionScope(req, cfg)`），不留 deprecated 包裹；turn 域（lease=`(user, sid)`，D3 承诺）与 session 历史域在类型/函数上显式分离，把"意外共用字符串键"变成"设计上两种域"。
2. **P-2 零历史包裹**：无双读、无 fallback、无 flag；旧键格式串物理删除 + 静态守卫（R-4）。
3. **P-3 侧车=一等索引非创可贴**：by-sid 反查索引与 smap 映射、:idx 同为窗口命名空间的长期组成（feedback 判定第二源 + 运营按 (uid,sid) 聚合），不因 BFF 字段齐备而计划移除；请求字段与侧车冲突记 `scope_conflict` 不静默。
4. **P-4 Eino 能力用到底不越界**：`adk.WithSessionValues` 投影 scope（R-9）；历史权威仍在本仓 Redis，不迁框架 runSession。
5. **P-5 测试驱动接口形状**：红 seam 按目标接口行为断言；实现不得为迁就旧签名弱化断言。

## Project Structure / Phases

**A. 设计/门（本包）**
- A1 spec+clarify ✅（v0.3.0，Q1–Q6 折叠）→ A2 plan（本文）+ research + data-model + state-keys 清单 + quickstart → checklist（requirements 自评 + reviewer-owned `scope-review.md` 原样送审不代勾）→ tasks → analyze → **A3 PRE-REVIEW（独立上下文，硬门，无豁免）** → A4 human 批准 SPEC/ADR 面。
- 交付物不建跨仓 brief（Q6=B 字段 optional、BFF 填充属可选后续；契约动作以 BINDING/草稿 SHA 登记承接）；SPEC-0007 canonical 回写、ADR-0002 注记、pilot §10.24 出口记录 = Release 期 root/human 位。

**B. 实现切片（批准后，本仓工作区连续驻留）**
- session.go：scope 结构体（surface 枚举校验、context 归一化、runtime_ns 注入）→ 窗口键/索引键 → Load/Append 走 scope → LRU Lua（ZADD/ZREMRANGEBYRANK+DEL 原子）→ 旧键零引用。
- preferences.go/feedback.go/service.go：记录键迁移（Q1=a）、feedback 增 scope 维度保留 session_id 字段、recordPreferenceUse 传 scope。
- config：`AI_RUNTIME_NS` 接线（platform/config + configuration.md）。
- 测试红先行：scope 连续性/隔离/fail-closed/旧键跨读守卫/回滚对称/LRU 原子/在途 turn 收尾断言；真 Redis seam ×2 + race。
- 文档：矩阵行、state-keys 清单、configuration、open-work（#2/#3/#6 关闭注记，待 CODE-REVIEW/human）。

**C. 出口（human/root）**
- CODE-REVIEW（独立上下文硬门）→ 批准合入 main → Release record（悬崖披露、Q1–Q6 结果、C-A additive 动作、侧车设计、known limitations、回滚对称声明）→ SPEC-0007 §8/§4.1 合并 + §9 #2/#3/#6 关闭 + ADR-0002 承接注记 + pilot 阶段 3 出口行。

## Tasks 前置清单（供 /speckit-tasks 展开）

- 红测试先行清单（核心 seam）：US1 连续性双例、US2 三负例（跨 surface/跨 context/越指 admin）、非法 scope fail-closed 0 副作用、旧键零跨读守卫、回滚对称（旧代码形态读不到新键）、LRU 淘汰原子性（17 窗口→最旧键+索引同灭；非首项覆盖）、在途 turn 收尾（done 追加落新窗口首条）、feedback scope 字段、prefs applied 记录键、gap#2 metric 点位、gap#3 日界入账单测（注入 now 跨日）。
- 实现：scope 派生与归一化、键与 Lua、config、prefs/feedback 迁移、矩阵/state-keys/configuration 文档。
- 验证：`make verify`、真 Redis seam 同 head ×2、`-race`、量化出口（会话读写分位 + 键基数对比记录，SC-005；口径对齐 §5-4）。
- 收口：/speckit-converge（单仓部分）、清理 `.tmp/review/AI-SESSION-SCOPE-V2-01/`（Release 后）。

## Risks & Fallbacks

| 风险 | 处置 |
|---|---|
| R1 悬崖低估（用户续聊丢上下文被报"bug"） | 披露入 spec/Release record 为**已裁决行为**；quickstart 含切换演练场景；无并行读回退承诺 |
| R2 LRU 与并发追加竞态 | 原子 Lua + 真 Redis 并发测试（同 head ×2）；淘汰只碰本用户 slot 内键 |
| R3 context 归一化碰撞（截断致同哈希） | 归一化规则确定性 + 碰撞单测（长度帽内不同值必异键；超限行为定稿=截断+域分隔） |
| R4 recordPreferenceUse 迁移破坏 AC-AIC-09 观测 | 记录键改、值结构保留 session_id 字段；既有 attribution 事件面零改动 |
| R5 回滚窗口数据丢失误报 | 回滚=对称作废新键，披露写死（Q5=a 机制必然性表述） |
| R6 环境纪律回潮（新起容器/FLUSH 共享） | FR-010 条款 + quickstart 前置命令含实例探测；review checklist 单列项 |

## ADR Plan

无需新 ADR：scope 模型/悬崖/回滚语义 = 提案 D3 已批 + ADR-0002 承接执行件；本包是其**兑现**而非新决策。若 PRE-REVIEW 提出键格式/淘汰语义需偏离 D3 表外细节（如 hash tag 与集群 slot 约束冲突），回 human 裁决并评估补记 ADR-0002 附录。
