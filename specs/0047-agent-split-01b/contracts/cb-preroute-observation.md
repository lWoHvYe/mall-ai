# 接口契约（仓内）：预路由观测面与判据形状（SPEC-0047）

> 性质：**非 C-B**。`contracts/ai` 本单零 diff 保持（v1.4.0 载体仍按 0046 B5 缓发随翻正批）。
> 本文件钉死的是仓内消费者（测试/eval 脚本/运维）可依赖的形状。

## 1. 计数器（prometheus /metrics，9111 端）

| 指标 | label | 语义 |
|---|---|---|
| `mall_ai_agent_preroute_total` | `outcome ∈ {hit, lowconf, rescued}` | 单位分账（MN-1）：`hit`/`lowconf` = 每 turn 恰一次（分类结局）；`rescued` = 越锁**调用**次数（不服从诊断位，一 turn 可多计，上限 2 后解锁）。`hit+lowconf` = 总 turn 数恒等式成立 |
| 开关语义（MN-5 钉死） | `AI_PREROUTE` | unset/空串/on/true/非法 = **启用**（fail-toward-repair）；`off`/`false`/`0`（去空格、小写不敏感）= 禁用回 0046 ON 原形。config 测逐值钉名 |
| `mall_ai_agent_misroute_total` | `{from,to}`（0046 原样） | 重路由触发；本单预期量级大幅下降而**定义不变** |

错域率判定口径（F-1，冻结；MJ-1 裁决 A **题级**唯一单位）：每轮判定式 = **触发过重路由的 distinct 题数 / 15 ≤ 1**（0046 D-8 原文口径）。取数方法（脚本化，杜绝单位混用复发）：`cmd/ai-eval` 逐题前后抓 `mall_ai_agent_misroute_total` 快照差（9111 端），diff>0 归该题；输出 `MISROUTE-CASES:` 行入 EVAL-GATE。事件级计数仅作诊断辅助（0046 曾以事件数汇报——BASELINE.md 已注记该口径偏严且 0046 题级值不可精确回算，前测叙述以事件数+推断归因并列）。

## 2. 判据集 schema（`deploy/eval/domain-route-cases.yaml`）

- `id` 唯一；`tier ∈ {gate, heldout-rewrite, heldout-mixed}`；`surface ∈ {customer, admin}`；
- `expect ∈ {product, order_aftersales, marketing, ops, entry-knowledge, lowconf-allowed}`；
- 表测入口：`go test ./internal/services/ai/ -run TestPrerouteJudgementSet`（exit≠0 ⇔ heldout 首跳 <90% 或 B2 对账违例）；
- 文件头部注记构建法与来源分层（R-8），任何修改必须同步注记（防"照题改表"）。

## 3. 分类器内部 API（services，测试可见）

`classify(surface string, text string) (domain runtime.Domain, confidence string, basis string)`
——纯函数、无 IO、无模型；`confidence=="hit"` 时 domain 必属该 surface 合法域集（构造断言）。

## 4. 消费者影响

- gin/BFF：**无**（无事件形状变化；纠偏文本走既有 tool_result 形态，协议 token 由 0046 抑制面净化）。
- 运维/评测：新增快照位=`preroute_total`（EVAL-GATE 取数表加列，脚本零改）。
