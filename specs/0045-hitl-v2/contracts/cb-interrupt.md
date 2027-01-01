# C-B Contract Delta (additive): interrupt 事件面真实产生（SPEC-0045 / 阶段 4）

> 性质：`contracts/ai` **cb 切片 additive** → minor bump（`contracts/ai/v1.3.0`，本会话自携 tag+BINDING 行）。
> 消费者影响：**零必须跟进**（gin 现策略"已知类型：可解析、warn、不向 SSE 转发、不断流"继续无害成立；聊天流本 delta 后仍 MUST NOT 出现 interrupt）。

## events.schema.json 变更（additive）

1. `x-reserved-emitters.interrupt`:
   - old: `"stage-4 (vocabulary-now, emitter-later; stage 2 MUST NOT emit)"`
   - new: `"stage-4+: emitted on the admin HITL review-run surface ONLY (SPEC-0045 AI-HV); the chat-turn SSE stream MUST NOT carry interrupt (R5). Consumers MAY ignore/log it; forwarding policy unchanged."`
2. interrupt 的 `allOf` 分支按下方"载体裁决"处理（**保留 `x-reserved: true`，撤销 placeholder payload 定义**）。以下 JSON 块仅为 review 工件（`cb/review/interrupt-event.schema.json`）的**字段形状来源**，不落 events.schema.json：

```json
{
  "type": "object",
  "required": ["checkpoint_id", "draft_hash", "reason_code", "surface"],
  "additionalProperties": false,
  "properties": {
    "checkpoint_id": {"type": "string", "minLength": 1},
    "draft_hash":    {"type": "string", "pattern": "^[0-9a-f]{64}$"},
    "reason_code":   {"enum": ["policy", "pricing", "identity", "other"]},
    "surface":       {"const": "campaign_review"}
  },
  "description": "structured interrupt notice from the model-driven review run (SPEC-0045 R1/R6, AI-HV); references only, no draft body"
}
```
（落点=载体裁决 §2 的独立工件；含 `emitted_at_unix`/`trace_ref{draft_hash}` 两字段，映射来源=载体裁决 §2。）

- 无新事件类型、无字段删除、无既有类型语义变化 → minor。
## 载体裁决（PRE-REVIEW BLK-02，定死不留实现期私裁）

**聊天 envelope 与审核运行观测面是两个工件，禁止混叠：**

1. `events.schema.json`（聊天 SSE envelope，顶层 `required:["type","turn_id"]`）**结构不变**：enum 中 `interrupt` 保留为历史词位；其 `allOf` 分支撤销 payload placeholder 定义，改述为 `"x-reserved": true` + description "chat-stream MUST NOT emit (stage-4+, SPEC-0045 R5); the review-run interrupt surface has its own artifact at ../review/interrupt-event.schema.json"。不伪造 turn_id，不对 envelope 顶层约束分型化（那是破坏性演进，属未来 change）。
2. **新独立工件** `contracts/ai/cb/review/interrupt-event.schema.json`：封闭对象（`additionalProperties:false`），字段=上文 payload 四字段 + `emitted_at_unix` + `trace_ref{draft_hash}`；**无 turn_id**（语义正确：不属于任何聊天 turn）。
3. **场景工件** `contracts/ai/cb/review/interrupt-review-run.yaml`（新子目录；核对事实：`cb_cdc_test.go::loadCBScenarios` 仅扫 `scenarios/` 顶层非目录条目——**frozen set count==7 与 loader 均不动**）。由新增 provider 侧重放测试 `TestHitlV2ReviewScenarioReplay`（internal/services/ai）执行：脚本化审核运行→观测 interrupt 事件→按 review schema 校验 + 交叉断言聊天事件流零 interrupt（R5）。traceability → AI-HV-01/02、R1/R6（contracts README §6 可执行义务由该重放测试承接）。
4. **BINDING.md 行**：v1.3.0 tag（commit 绑定）+ 影响声明：chat envelope 行为零变化；review 工件为 provider 观测面新增；消费端零必须跟进；**主模块 go.mod 仍 require v1.2.0——本 delta 为 schema/docs 内容，Go 包不变（MN-07 防漂移误读）**。

## wire-mapping.md 变更

- interrupt 行：`保留（阶段 2 不产生；emitter=阶段 4）` → `审核运行产生（SPEC-0045）；聊天 SSE 不产生；消费端策略不变（解析/记录可选，不转发，不断流）`。

## scenarios

（载体与形状见上节裁决 2/3；旧命名 `interrupt-review-run.json` 作废。）
- 既有 `interrupt-reserved-negative.yaml` 改述保留：断言点从"provider 违反保留即违规"改为"**聊天流**出现 interrupt 即违规（R5 零漂移）"。

## BINDING.md

- 登记 v1.3.0 tag（commit 绑定）、消费端影响声明（gin 无必须跟进；锁版演进由 root/后续 change 决定）。
