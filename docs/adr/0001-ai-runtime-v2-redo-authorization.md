# 0001 — AI Runtime v2 重做授权：框架能力验证、直接切换与不变量

| 项 | 值 |
|---|---|
| Status | Accepted（human 2027-01-01 批准；实现/落地按 SPEC-0040 tasks） |
| Change ID | `AI-RUNTIME-V2-01`（SPEC-0040） |
| Date | 2027-01-01 |
| Deciders | human（最终批准）；lead（作者/Orchestrator） |
| Related | AI Runtime v2 提案 rev 0.5、`pilots/ai-2a/ai-2a-pilot-plan.md` §10.12、SPEC-0040 |

## 背景

AI 服务现役实现以 Eino v0.7.13 为模型/ADK 运行时，Eino 类型渗入多个生产文件；目标之一是以电商场景验证 Eino 框架能力，同时 AI 模块需重做为可演进、可回归的运行时。human 2027-01-01 已批准提案 §12-1：目标加入“框架能力验证”；允许整层重写、直接切换；确认提案 §2 不变量清单。

## Decision

1. **目标授权**：AI Runtime v2 的目标包含以商城场景验证 Eino/ADK 框架能力；允许按阶段整层重写现役实现并直接切换，不保留旧实现兼容层或长期并行。
2. **保留的不变量**：提案 §2 清单全部保留——AI 可选面故障隔离、只读工具与 draft→人工确认→既有业务 RPC、身份仅服务端、Turn/Action 协议与幂等/所有权、配额/预算/熔断/工具超时失败关闭、RAG 运维模型/版本化 alias、OpsBrief 确定性、Preferences/attribution 语义、上下文快照不入 history、30 分钟/20 条边界。
3. **变更边界**：直接切换允许删除旧实现，但不放宽已 Release AC；任何对外行为/AC 变更必须逐条走对应阶段 Spec/AC 批准（阶段 2 真流式/SSE v2、阶段 3 scope、阶段 4 HITL、阶段 5 子 agent、阶段 6 RAG 管线）。
4. **阶段 1 范围**：Eino v0.9.x 升级（含 v0.8/v0.9 破坏面改造）+ runtime 单一边界与中性契约词汇表 v0 + 验证基建；不改对外行为；RAG 管线按 §12-5 选做但排期阶段 6，不在本阶段实现；阶段 1 出口验证不含升级前 fixture（human clarify C 豁免）且 live 证据按 §12-4 A 为 known limitation。
5. **回滚与发布**：阶段 1 采用排空后原子换版/整版本回退；在途状态按 clarify A 分类披露；生产启用/放量/异常/豁免由 human 按权限决策，Agent 不自批。

## Alternatives rejected

- 保留旧实现/并行兼容层以降低风险：与 human 直接切换/不做兼容指示及阶段依赖冲突，且会形成第二运行时权威。
- 用重做授权代替逐条 AC 批准：违反宪法 I.5/II；阶段 2–6 行为 AC 仍须各自批准。
- 把 RAG 管线迁移并入阶段 1：human §12-5 选做但排期阶段 6，阶段 1 不改变 RAG 行为。

## Consequences

- 现役实现可被重写/替换，旧代码随阶段裁撤；每次切换以既有 Release AC 回归与验证证据为门。
- 阶段 1 是基座，后续阶段才能改变对外事件/scope/HITL/agent 行为；任何超出阶段 1 的行为变化必须停下走各自 change。
- 无兼容层意味着回滚需整版本回退并披露不可读状态；无 fixture 录制/无 live 证据的有限性须在后续矩阵/Release 如实披露。
