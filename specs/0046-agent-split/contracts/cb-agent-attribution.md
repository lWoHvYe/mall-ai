# C-B Contract Delta (additive minor): agent 归因字段（SPEC-0046 / Q2=A）

> 性质：`contracts/ai` cb **additive minor** → tag `contracts/ai/v1.4.0`（本会话自携）。
> 消费者影响：**零必须改动**——新字段为可选 string；gin 既有"未知/新增 payload 字段忽略"降级策略兜底成立（阶段 2 口径）。

## events.schema.json

- delta/tool_call/tool_result/draft/usage 的 payload 对象各增可选属性：

```json
"agent": {"enum": ["entry", "product", "order_aftersales", "marketing", "ops"],
          "description": "origin agent of this event (SPEC-0046 Q2=A); absent = entry (pre-split producers). Attribution only; carries no authorization meaning."}
```

- **error 类型不增字段**（工具级错误不外发终态化，归因面与终态解耦，防误标）。
- envelope 结构、required 集、frozen scenarios（count==7）与 loader **不动**（0045 载体纪律沿用）。

## wire-mapping.md

- 新行：`agent 归因 | producer 侧标记 | 可选 | consumer 忽略即可（降级兜底）；UI 分组显示属后续 change`。

## scenarios（新增，不入 frozen chat set）

- `contracts/ai/cb/review/` 同级新增 `split/agent-attribution.json` 观测形状示例（provider 面场景，traceability → SPEC-0046 FR-002/Q2）；执行义务=services 侧 `TestDomainSplitAttribution`（红先行）+ 既有 CDC 复跑证明旧场景零扰动。

## BINDING.md

- v1.4.0 tag 行（commit 绑定）+ 影响声明（零必须改动 + 默认开关 off 期间字段可为缺省）+ go.mod require 现状注记（主模块维持 v1.3.0 引用位，Go 包内容变化仅 gen 类型加字段——如生成码变化则记录重测）。
