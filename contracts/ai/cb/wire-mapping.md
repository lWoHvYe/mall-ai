# C-B v2 传输映射（proto ↔ SSE JSON）

> 权威：ADR-0004 决策 4（human 2027-01-01）；本表是 scenario 双侧断言与实现映射（mall-ai service 产出、gin BFF 转发）的单一声明处。场景文件在 `scenarios/`，逐条 traces 到 canonical AC。

| v2 事件 type | AIChatEvent（proto）字段用法 | SSE JSON 事件对象 | 备注 |
|---|---|---|---|
| `delta` | `type`,`delta`,`turn_id` | `{type,delta,turn_id}` | 真流式分片；首 delta 前无整段聚合（Q1 判定在 neutral seam） |
| `tool_call` | `type`,`turn_id`,`payload_json={"name","arguments"}` | `{type,turn_id,payload:{name,arguments}}` | `tool` 字段不再使用（历史读取除外） |
| `tool_result` | `type`,`turn_id`,`payload_json={"name","ok","summary","truncated"}` | `{type,turn_id,payload:{name,ok,summary,truncated}}` | summary ≤256 字符、脱敏（无 PII/raw prompt），truncated 标记截断 |
| `interrupt` | 审核运行产生（SPEC-0045：provider 观测面工件 `review/interrupt-event.schema.json`；聊天 SSE 不产生，R5） | 保留 | 消费方若在聊天流收到（违规形态）：按已知 type 解析占位、warn，不断流（既有策略不变，零必须跟进） |
| `draft` | `type`,`turn_id`,`draft_json`,`action_id`,`action_type` | `{type,turn_id,draft_json,action_id,action_type}` | 每 turn ≤1 个 action-bearing（FR-012 不变） |
| `attribution` | `type`,`turn_id`,`attribution_json` | `{type,turn_id,attribution_json}` | 语义不变（用户作用域、无他人数据） |
| `usage` | `type`,`turn_id`,`payload_json={"prompt_tokens","completion_tokens","total_tokens","cost_cents"}` | `{type,turn_id,payload:{...}}` | 时序：usage 事件先于 done；数值同源 metrics/记账（D2 唯一真相源） |
| `done` | `type`,`turn_id` | `{type,turn_id}` | 终态标记；空答案场景以 error 替代 done |
| `error` | `type`,`error`,`turn_id` | `{type,error,turn_id}` | mid-stream 失败；BFF 本地合成 error 复用 last known turn_id（AI-TA-01） |
| （未知 type） | 任意 | 原样透传 `type` 或跳过 | **降级策略**：consumer skip + warn/metrics；MUST NOT 断流（SPEC-0021/0022 承接 AC） |

- proto→SSE 的 `payload_json`→`payload` 由 BFF 解析重封装；前端只见解析后的对象。
- v1 `tool` 类型在切换窗口后不再产生；历史兼容读取不入本契约（排空切换策略，Release record 披露）。
- turn_id 在全部事件（含 BFF 合成 error）上同值：回归断言见 `scenarios/turn-identity.yaml`。
## agent 归因（C-B v1.4.0 行，SPEC-0046 B4 口径 / SPEC-0047 载体）

| 字段 | producer | 出现 | consumer 义务 |
|---|---|---|---|
| `payload.agent` ∈ {product, order_aftersales, marketing, ops} | split 拓扑子域帧（streamEino 归一枚举） | delta/tool_call/tool_result 可选；缺失=entry/预拆分形态 | 可忽略（未知/缺失降级=entry）；仅观测面，**不得**参与授权/路由（AI-3）；draft 经 `action_type` 封闭映射恢复、usage/error 无归因 |
