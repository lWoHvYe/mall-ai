# Reviewer-owned Checklist: AI-SESSION-SCOPE-V2-01（阶段 3 送审；reviewer 勾选，作者不代勾）

> 原样送审。PRE-REVIEW（A3，独立上下文）与 CODE-REVIEW 由 reviewer 逐项判定；作者会话不得预先勾选。

## Spec / 决策完备性

- [ ] D3 键决策表七行全部落到定稿值，无开放行（§10.24 硬要求）。
- [ ] Q1–Q6 均经 human 逐项 ask-question 裁决（非捆绑；Q6=B+充分利用 Eino 能力），裁决文本回写 spec 且与 data-model/contracts 一致。
- [ ] 两 [NEEDS CLARIFICATION]（D3 行4/7）已清零；requirements checklist 同步。
- [ ] gap #2（fail-open）、gap #3（UTC 日切+软限额）、gap #6（scope 重键）关闭条件写清且各带测试锚点。
- [ ] AI-SS-01..06 ↔ AI-CSB-01..06 承接映射逐项可追溯 ADR-0002（不得以 spec 存在当行为批准，Release 为准）。

## 悬崖 / 破坏性（本包核心风险）

- [ ] 一次性作废披露完整：老用户续聊空历史无报错、在途 turn 早先上下文蒸发但正常收尾、回滚对称作废。
- [ ] 旧键不读/不迁/不删有**机制**断言（静态 grep 守卫 + 运行期负例），非仅 prose。
- [ ] 非历史键（turn/lease、`ai:action`、draft_cart、HITL checkpoint）跨切可用——确认键确实未变（无隐性 epoch 违背 D3「lease 键不变」承诺）。
- [ ] 部署前 lease 排空为操作约束且与"机制上不区分旧新 turn"表述一致，不夸大。

## 隔离与安全（AI-3）

- [ ] surface 仅服务端由 `req.admin` 派生，客户端不可越指（含 admin↔storefront 同 session_id 互不可见负例）。
- [ ] context_kind 白名单、context_ref 归一化（strip 控制字符 + rune 截断），防键注入/枚举爆炸。
- [ ] 归一化后同串=同窗口是**声明语义**且写死碰撞处理；`\x00` 字段序连接防串位。
- [ ] scope 输入非法 fail-closed，0 副作用（不写新键/旧键）。

## 状态机制（AI-5）

- [ ] LRU 上界 16/用户，淘汰原子（ZADD+ZREMRANGEBYRANK+DEL 同 Lua），无幽灵索引成员。
- [ ] hash tag `{uid}` 使窗口键与索引同 cluster slot（Cluster 下 Lua 不 CROSSSLOT）；有集群 slot 断言或说明。
- [ ] 观测并存窗口 ≤16 有测试锚点；idx TTL（31m）与窗口 TTL（30m）关系明确（索引不早于成员失效）。
- [ ] state-keys.md 清单覆盖新增/退役/零改动全族，与 plan/data-model 无漂移。

## 验证充分性（FR-008 / §5-4）

- [ ] 真 Redis seam 同 head ×2 + `-race`，退码未被管道吞（`${PIPESTATUS[0]}`，live §7）。
- [ ] 环境纪律（FR-010）：复用既有 redis-stack、探测序 16379→6380、禁新起容器、禁共享 FLUSHALL、测试键自清理——有 quickstart 命令佐证。
- [ ] 红测试先行（scope/LRU/isolation/old-key-void/cutover-void 核心 seam）。
- [ ] 量化出口三数（Load/Append 分位、键基数上界、TTFB 门不回退）记录在案，非纯定性。
- [ ] 矩阵补会话 scope 键族行，结论口径=本地/真 Redis（非 live 冒充）。

## 权威与纪律

- [ ] 单仓路由核实：无 C-A/C-B 变更、无跨仓 brief、无 root 控制面拉入（§10.24）。
- [ ] scope 本体不进契约面；proto 唯一新增=Q6=B optional `admin`/`context`（既有字段与 payload_json 语义零触）。
- [ ] 证据仅 `.tmp/review/AI-SESSION-SCOPE-V2-01/` 不提交；分支 `0043-session-scope-v2` 起点声明一致。
- [ ] SPEC-0007 §9 关闭与 §4.1/§8 合并留 Release 期（root/human 位），实现期不提前改 canonical 行为文本。

## Notes

- PRE-REVIEW 无豁免（硬门）；blocker 清零方可进 human 批准。
- CODE-REVIEW 覆盖联动面（LRU 并发、越指 admin、旧键守卫、悬崖演练）。
