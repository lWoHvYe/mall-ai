# Open work — SPEC-0040 / AI-RUNTIME-V2-01 known-gaps snapshot（2027-01-01）

> **视图/快照，不是行为权威**；权威行为见 `specs/` canonical 与 `docs/adr/`。本快照按 SPEC-0040 clarify A 完成 known gaps 分类（owner=lead；expiry=对应阶段 Release），并记录阶段 1 交付边界。不建执行台账；后续阶段 change 可更新本快照一次。

## 阶段 1 继承并由验证基建承担

- SPEC-0009 #1（limiter 仅 noop，Redis window 无直接测试）→ 阶段 1 Release `AI-RUNTIME-V2-01`
- SPEC-0009 #2（usage 测试依赖 Redis）→ 阶段 1 Release
- SPEC-0009 #3（失败隔离无故障注入）→ 阶段 1 Release
- SPEC-0007 #4（失败隔离无故障注入）→ 阶段 1 Release
- SPEC-0006 #1（draft_cart Redis Get/Complete 无直接测试）→ 阶段 1 Release
- SPEC-0006 #3（除 draft_cart 外读取工具超时/上限/失败隔离无直接测试）→ 阶段 1 Release

## 阶段 1 继承 gaps 的关闭证据（2027-01-01；待 T046 human 确认后更新 §9）

| Gap | 关闭证据（本地测试；非 live） | 状态 |
|---|---|---|
| SPEC-0009 #1 | `TestRedisLimiterWindowLimitAndFailClosed`（真实 Redis：limit/window、第三请求拒绝、TTL、无效用户、Redis 断开 fail-closed） | 证据就绪，待 human Release 确认 |
| SPEC-0009 #2 | `TestRedisUsageStore` 在 `TEST_REDIS_ADDR` 下实际运行；新增全局 usage 增量/no-op/TTL 断言 | 证据就绪，待 human Release 确认 |
| SPEC-0009 #3 | `TestChatFaultInjectionStopsBeforeModelWithoutSideEffects`（limiter/usage/session/熔断故障在模型前 fail-closed、零事件/零会话/零模型调用）与 `TestChatModelFailureEmitsSafeErrorWithoutFakeState`、`TestChatUsageWriteFailureDoesNotBreakTurn` | 证据就绪，待 human Release 确认 |
| SPEC-0007 #4 | 同上服务故障注入；另运行 gin BFF `TestAIChatMapsAIStreamUnavailable`（AI 不可用被隔离为主链路外错误，BFF 测试通过）；README/验收记录仍按 `AC-AIC-21` 回归 | 证据就绪，待 human Release 确认 |
| SPEC-0006 #1 | 既有真实 Redis 直测 `TestCartDraftRequiresSuccessfulTurnAndAllowsPriorDraftConfirmation`（Get/Complete、跨用户/无 done/无 turn 绑定拒绝、done 键副作用检查）在阶段 1 最终 Redis 套件中运行通过 | 证据就绪，待 human Release 确认 |
| SPEC-0006 #3 | `TestReadToolsEnforceResultCaps`、`TestReadToolsSetDeadlineAndPropagateDependencyFailure`（客户/管理员读取工具与 knowledge：5s/8s deadline、page/limit 上限、依赖错误传播）；`TestDraftCart*` 覆盖 5s 预算与失败关闭 | 证据就绪，待 human Release 确认 |

> 这些仍是本地/非 live 证据；不改变 fixture C 豁免与 §12-4 A known limitation。T046 由 human 决定关闭或重新延期后，才从 canonical §9 移除/改写对应行。

## 顺延对应阶段（不在阶段 1 关闭）

- SPEC-0006 #2（HITL Check/Resume 并发/SAVED 后 meta/owner 清理）→ 阶段 4 Release（`AI-HITL-V2-01`）
- SPEC-0006 #4/#5（admin BFF CompleteCartDraft/campaign 入口未定义；admin 工具权限来源/暴露面）→ 后续 BFF/权限 change
- SPEC-0007 #1/#2/#3（timeout/长度/TTL/20 覆盖；偏好加载失败静默契约；usage 日切/全局并发口径）→ 阶段 2/3 对应 change（最迟阶段 3 Release `AI-SESSION-SCOPE-V2-01`）
- SPEC-0007 #5（真实模型 live context eval/UAT/第二客户 live）→ follow-up；按 §12-4 A 为 known limitation
- SPEC-0007 #6（session-reuse residual；SPEC-0039 停止后重登记）→ 阶段 3 Release `AI-SESSION-SCOPE-V2-01`
- SPEC-0008 #1–#4（reconcile/provider recovery/index 保留/RAG 失败隔离）→ 阶段 6 Release `AI-RAG-PIPELINE-01`
- SPEC-0010 #1–#6（OpsBrief 测试/webhook/DLQ/锁/links）→ 阶段 5 Release `AI-AGENT-SPLIT-01` 或独立 OpsBrief change
- SPEC-0011 #1–#3（feedback Redis 汇总/preferences 真 Redis/失败隔离）→ 阶段 2/5 对应 change（最迟阶段 5 Release）

## 阶段 1 目前未完成/后续

- SPEC-0040 实现/验证/独立实现审查/独立事后设计审查已完成（findings 已修复或记录；HEAD 见分支）；`specs/0040-ai-runtime-v2/spec.md` Approved v1.0.0 但尚未 Release；**T036 human 合入/Release record 待执行**。
- 升级前 fixture 录制/replay 由 human clarify C 明确豁免；live provider 证据按 §12-4 A 为 known limitation；不得声称为已验证。
- RAG 管线迁移按 §12-5 决定“做”，排期阶段 6，不在阶段 1。
- 独立审查：post-implementation 独立上下文 review 已完成（implementation APPROVE WITH COMMENTS；delta review 确认无技术 blocker）；事后独立 design review（明确 retrospective，不是 pre-implementation）为 ACCEPT WITH COMMENTS，发现的继承 gaps/gRPC/状态与文档问题已在本轮处理，待 human 确认。未单独记录 pre-implementation design review（阶段 1 提案风险分级为“中”，human 直接批准 SPEC/ADR；mall-ai AGENTS §4 内容定义仍可能要求）——T040 待 human 明确豁免或接受 retrospective review，不声称已满足高风险双审查。
- **T046 待 human**：逐项确认 6 个继承 gaps 关闭/重新延期；之后更新 canonical §9 与快照。**T037**（合并/放弃后清理 `.tmp/review` 与最终标记）待执行。
- **T034 演练 N/A 已记录**于 runbook §4：无可用非生产集群；仅本地测试/runbook 核对，未伪造 cluster drill。
