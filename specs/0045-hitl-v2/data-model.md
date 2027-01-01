# Data Model: AI-HITL-V2-01（SPEC-0045）

## 实体

### 1. HITL meta（权威实体，Redis `ai:hitl:meta:{checkpoint_id}`，TTL 30m 不变）

| 字段 | 现状/新增 | 说明 |
|---|---|---|
| state | 现状 | 机位见下 |
| owner(uid 旁证 `ai:hitl:owner:*`) | 现状 | 服务端权威 |
| draft_hash / campaign_code / rule_code | 现状 | 双权威校验输入 |
| turn_id / action_id | 现状 | 绑定不变式（AI-TA-05） |
| failure_reason | 现状 | Abort reason |
| review_version | **新增** | 审核运行形态版本标（`v2`）；旧值/缺失=旧 payload 形态→resume fail-closed（R-8 悬崖的显式位点） |

### 2. checkpoint（不可信载荷，`ai:hitl:cp:{checkpoint_id}`）

- 值：adk `CheckPointStore` 持久化的**完整 agent 运行态**（消息态+图态），非草案 payload（升级点）。
- 校验规则（**执行序定死，MJ-03**）：① 现状 `validateDraftCheckpoint` 原序原语义——其中 **meta.state=SAVED 的成功 no-op 短路先行**（重复确认 success 不变，AC-AIH-10 零漂移）；② 仅当有效路径处于 CONFIRMING 时执行新增 checkpoint 侧校验：存在性、owner 旁证、key 前缀 uid、体积 ≤65536、`meta.review_version=v2`（**主判**）、adk 结构解码（纵深）。任一失败=fail-closed。
- 任何校验拒绝：状态不推进、不执行模型、metric kind 分列（`missing|owner|oversize|corrupt|version|state`）。

### 3. 审核运行（无持久实体；一次性运行）

- 输入：instruction（审核 prompt）+ 草案文本（经护栏输入面框定，US1#4）。
- 中断 info 字段集：`{checkpoint_id, draft_hash, reason_code, surface}` + 可选 `summary_ref`（≤64 rune，NEW-04 对齐实现；引用面，无草案正文）。
- 工具面：admin allowlist + `request_admin_review`（参数 `reason∈{policy,pricing,identity,other}`、可选 `summary_ref`；首跑=StatefulInterrupt，info 仅 {checkpoint_id, draft_hash, reason_code}）。
- 终局三类：`interrupted`（正常挂起）/ `completed_without_interrupt`（fail-closed 报错，US1#2）/ `fault|deadline`（fail-closed）。

## 状态机（外部行为不变，内部驱动换代）

```
(Start 成功) ──> INTERRUPTED ──Check──> CONFIRMING ──Resume──> SAVED ──(close cp key)
     │                │                     │
     │Abort           │Abort                │Resume 失败(并发已 SAVED 视成功=现状)
     ▼                ▼                     ▼
   FAILED <───────────┴─── Check(FAILED→CONFIRMING 重试门，原样保留；不重放拒绝反馈)
```

- **Resume 仅 CONFIRMING**（AC-AIH-09 不变）→ FAILED 无直接恢复路径（R3=A 的机位表达）。
- SAVED 幂等、不回退（AC-AIH-10）。
- `closeDraftCheckpoint` 语义不变（Del cp key）。

## 抑制面（R2=A 的可断言集）

resume 成功路径 MUST 断言以下观察点零增量：
1. v2 事件 sink/流（聊天面）：interrupt/delta/done 均无新增（审核面无 sink，结构上无通道 + 断言）。
2. turn action 表：无新 action、既有 action 状态除 claimed→(经状态机)外无漂移。
3. 会话历史（scope 键面）：无新写入。
4. `request_admin_review` resume 分支返回固定文本；模型终答文本被驱动消费丢弃（不落审计原文）。

## fail-closed / fail-open 边界表（R-7）

| 面 | 语义 | 失败动作 |
|---|---|---|
| 护栏规则检测器（GD-IN/OUT，审核运行内照常运行） | fail-open（0044 Q2=a） | 放行+告警+metric，不阻断 |
| 权威校验（hash/owner/体积/结构/版本/state） | **fail-closed** | 拒绝执行/推进+metric kind 分列 |
| checkpoint 存储故障 | fail-closed | 状态不推进、错误如实（现状映射） |
| 聊天 turn 面（本单零改动） | 现语义 | done/error 终态不变（R5） |

## 对抗校验矩阵（US4 负例清单，测试按行落地）

| # | 注入 | 期望 |
|---|---|---|
| V1 | 篡改 checkpoint 值（合法 JSON 非 adk 态） | Check 照常（不读内容，现状）；Resume 拒恢复 corrupt，0 执行 |
| V2 | meta.draft_hash vs **请求侧重算** hash 不一致（等价链：请求侧与 Start 时 action 侧走同一 `requestDraftHash/draftOutputHash` 推导，无第二实现，MN-05） | Conflict "does not match"，不推进 |
| V3 | checkpoint 缺失而 meta 在（Del cp） | Check=NotFound（现状保持，NEW-01 定稿）；Resume NotFound，不误终态；**meta 权威的正确含义**=对 cp 内容篡改不敏感 + SAVED no-op 恒真（V1/V11 证） |
| V4 | 非 owner uid Resume/Abort | Forbidden/NotFound 同形（现状语义保住） |
| V5 | 体积 >65536 构造 | 拒写 oversize / 拒恢复 oversize |
| V6 | `meta.review_version` 缺失/≠v2（旧形态样本，checkpoint 值刻意放"可宽容解码"内容） | 主判 version 标 fail-closed（kind=version），证明不依赖解码失败（R-8/MJ-02） |
| V7 | FAILED 直接 Resume | 拒绝 state（AC-AIH-09 机位） |
| V8 | 重复 Confirm 并发（双 Resume） | CAS 收敛=**终态迁移恰 1 次成功**、另一路 success no-op；注：执行层允许并发 replay（现状），资损/状态面由 CAS 封闭 |
| V9 | 保存失败注入（Set 返回错） | Start 如实报错，无 INTERRUPTED 假象，无孤儿 meta |
| V10 | 模型完成未调审核工具 | ErrNoInterrupt→Internal，claim 悬挂观察（V9 组合） |
| V11 | 终态后重复确认（state=SAVED 且 cp 已删） | **success no-op 恒成立**（新校验不得先于 SAVED 短路，MJ-03） |
| V12 | 入站 gRPC deadline 发生在 claim 后（Start 挂起形态） | 观察行：client 视角 UNKNOWN 由传输层产生、service 无 return；服务端按 fault 类 fail-closed+计数；悬挂 action 入观察项不阻塞（MJ-06） |
