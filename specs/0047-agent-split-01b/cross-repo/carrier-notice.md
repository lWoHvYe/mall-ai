# L1.4 契约通知：contracts/ai v1.4.0（agent 归因观测面）

- 发出：mall-ai SPEC-0047（human B2 裁决，2027-01-02）；消费：gin-kratos-gorm（BFF/前端）。
- 内容：C-B **additive minor**——split 拓扑（`AI_AGENT_SPLIT` 默认已 true，0047 B1-a）下 `delta/tool_call/tool_result` 的 payload 可带可选 `agent` ∈ {product, order_aftersales, marketing, ops}（缺失=entry；draft/usage/error 不带，draft 经 action_type 封闭映射恢复）。形状权威 `contracts/ai/cb/split/agent-attribution.json` + wire-mapping 行；场景重放=provider 侧 `TestSplitScenarioReplay`。
- 消费者义务：**零必须改动**（未知/缺失字段忽略降级为既有兜底；0046 S9 CDC 已在最终 head 复跑证明）。UI 分组显示/利用归因=后续 change 自愿项。
- 合入顺序：mall-ai 合 main + tag `contracts/ai/v1.4.0` → gin 换正式版本 require 重跑契约测试独立合入（各仓独立，标准 L1.4）。
- 回退：`AI_AGENT_SPLIT=false` 即回 0045 flat 面（字段不再产生，无 schema 破坏）。
