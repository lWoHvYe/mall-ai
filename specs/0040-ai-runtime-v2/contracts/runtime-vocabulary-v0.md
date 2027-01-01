# Contract: AI Runtime 中性契约词汇表 v0（内部，阶段 1）

> 本文件是 `ai-runtime` canonical v0 的词汇表/边界契约（阶段 1，内部契约；不是对外 C-A/C-B 的新版本，也不是行为 Spec 的替代）。实现必须在 `internal/ai/runtime/contract` 提供对应中立类型/接口；除 `internal/ai/runtime/**` 外禁止出现 Eino/ADK 类型。术语定义以 spec.md/data-model.md 为准；本 contract 只固定边界与不可变量。

## 1. 边界声明

- **唯一框架 import 区**：`internal/ai/runtime/**` 可以 import `github.com/cloudwego/eino/...`；其他 `internal/**`、`cmd/**`、`contracts/**` 不得 import Eino/ADK 类型。可执行检查由架构测试/脚本执行（运行时 C 时导入只允许 runtime 前缀）。
- **对外契约不变**：阶段 1 不改变 C-A `contracts/ai v1.0.0` 的 protobuf、gRPC 方法、字段与对外行为；不改变 SSE 事件字段、Redis 键/TTL 语义（除按切换/回滚决定披露的 fail-closed 行为外）。
- **中性边界**：service/eval/测试通过中性类型（`contract.*`/runtime 对外接口）交互，不直接传递 `schema.Message`、`adk.*`、Eino 流类型。

## 2. 词汇表 v0（必须实现的中性抽象）

| 术语 | 中性契约 | 不变量 |
|---|---|---|
| Event | `Event{Type, Delta, Tool, Error, DraftJSON, AttributionJSON, TurnID, ActionID, ActionType, ...}` | 阶段 1 对外事件类型/字段/顺序与现有行为一致；turn_id 在所有事件上保持同一 turn 身份 |
| Message / HistoryEntry | `Message{Role, Content, ToolCalls, ToolName, ResponseMeta}`；`ToolCall{ID, Type, Function{Name, Arguments}, Index?}` | 保持 user/assistant/tool 语义、历史 TTL/20 条边界、上下文快照不入 history；不改变存储键（阶段 1） |
| ToolSpec / ToolResult | 中立工具声明（name/description/JSON schema/handler）与结果/错误包装 | 工具集合/只读与 draft→confirm 写边界不变；超时/失败关闭语义不变（含 draft_cart 5s）；Eino 类型只在 runtime 内部 |
| CheckpointHandle | `CheckpointHandle` + 旁路业务绑定（owner/draft_hash/turn_id/action_id/state） | 现有格式/ID 保持；resume 前 owner/cas/hash/turn/action 校验；不兼容状态 fail-closed + 披露；双权威按 D4-4 决定 |
| ScopeKey / StateKey | 中性、类型化的键/状态标识 | 阶段 1 键串/TTL 不变（scope 模型变更属阶段 3）；不得因 adapter 改写键 |
| ModelPolicy / ModelRequest / ModelStream | 中性模型策略与请求/流事件 | 相同 provider 配置/超时/预算/限流/熔断；不得改变默认 `AI_PROVIDER=mock` 行为；场景 mock 仅 harness 注入 |
| SearchKnowledge 等工作函数 | 中性函数/接口签名 | 对外行为与现有 C-A 调用语义不变；实现适配 Eino/外部依赖在 runtime 内 |

> 具体 Go 类型/签名在 plan/implementation 中定型；本 contract 固定语义边界、命名领域与检查要求。词汇表版本化：后续阶段（2–6）如需改变事件集/scope/StateStore 语义，必须走对应阶段的行为 AC/契约变更，不在阶段 1 偷渡。

### 阶段 1 实现状态（2027-01-01）

- **生产路径已使用**：`Message`（含 `ToolCallID`）、`MessageStream`、`Agent`、`Tool`/`ToolSpec`/`ToolResult`、`ToolCall`、`ResponseMeta`/`Usage`、`ProviderConfig` 现有字段、`SearchKnowledge`/`KnowledgeSearcher`/`KnowledgeChunk`（经 service RAG adapter）。
- **已定义并通过合同测试、但阶段 1 生产路径保留/未接线**：`Event`（现有 SSE 仍走 C-A protobuf，阶段 2 的 SSE v2 上游）、`CheckpointHandle`/`BusinessBinding`/`ReviewRunner`（阶段 4 双权威模型；当前 HITL meta 仍为既有内联 map）、`ScopeKey`/`StateKey`（阶段 3 scope 键）、`ModelRequest`/`ModelStream`/`ModelChunk`、`ModelPolicy` 的 `Streaming`/`PromptPricePer1K`/`CompletionPricePer1K`/`UsageHook`、`ToolResult.Structured`/`Metadata`/`ToolErrorInvalidArguments`。
- 上述保留字段是 FR-003 的词汇表定义，不代表阶段 1 已实现后续阶段行为；必须在阶段 2+ 的对应 change 中接线并验证。

## 3. 与现有 canonical 的映射（阶段 1 初始映射；后续阶段逐条 partial supersede）

| ai-runtime 契约主题 | 来源 canonical | 阶段 1 处理 |
|---|---|---|
| 事件类型/字段（旧 SSE 集合） | SPEC-0007 §3.2/§6、SPEC-0032 相关回归 | 词汇表预留，但阶段 1 不改变外部事件行为；SSE v2 在阶段 2 supersede |
| 消息/历史与 scope | SPEC-0007 §3.1/§3.3/§3.4 | 中性 Message/HistoryEntry 表达；scope 键仍维持现状，阶段 3 再做行为变更/迁移 |
| 工具 schema/结果与只读边界 | SPEC-0006（工具/HITL/写边界）、SPEC-0003 错误语义 | 仅适配到中性类型；行为 AC 保持；Eino/ADK 类型不外泄 |
| checkpoint/HITL 语义 | SPEC-0006 HITL、SPEC-0032 FR-005/FR-012 | 阶段 1 保留现有 Start/Check/Resume/Abort 与 payload 行为；模型驱动实现属阶段 4（D4 已裁决 B/A/A/A/A） |
| ModelPolicy / provider / mock | SPEC-0009 §3.1、AC-AIP-02 | 中性策略接口；阶段 1 不改变默认 mock 行为（替换属阶段 2）；场景 mock 仅 harness |
| SearchKnowledge / knowledge/attribution | SPEC-0011、SPEC-0007 AC-AIC-09 | 中性签名与适配；行为回归既有 AC；无新外部行为 |
| RAG 版本化/alias/pointer | SPEC-0008 | 阶段 1 不改；RAG 管线迁移按 §12-5 在阶段 6（AI-RAG-PIPELINE-01）独立处理 |

**非权威声明**：本 contract 不是 canonical spec；业务行为权威仍是 `specs/` canonical（阶段 1 后 `ai-runtime` canonical v0 = SPEC-0040，既有 SPEC-0006/0007/0009 的未迁 AC 继续为当前权威）。任何条款迁移以对应 canonical 的 partial supersession 与 human 批准为准，禁止仅凭本文件宣称替代既有 AC。

## 4. 验证约束（阶段 1）

- 架构测试：扫描 import，仅 `internal/ai/runtime/**` 可 import Eino/ADK；否则失败。
- Conformance：YAML 场景 mock（仅 harness 注入）覆盖多/并行 tool_calls、乱序/跳号 Index、累计/增量/畸形 args JSON、unknown tool、MaxIterations 逃逸、interrupt、断流；逐事件断言中性输出；无网络。
- 回归：既有 Release AC 测试、真实 Redis（HITL/turn/preferences/RAG follower/usage 等）、真实 gRPC seam、race；默认 `AI_PROVIDER=mock` 对外行为不变。
- 证据限制：无升级前 fixture（human 2027-01-01 clarify C 明确豁免）；live 证据按 §12-4 A 为 known limitation；不得把 YAML/conformance 冒充真实模型或 live 证据。
