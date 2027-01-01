# mall-ai ADR index（重新起册）

> 历史 ADR 全部留在 gin-kratos-gorm 仓 `docs/adr/` 作历史（试点方案 §5）；本仓 ADR 索引自 2027-01-01 迁入后重新起册，仅供未来 mall-ai 自身 ADR 使用，并回链相关历史 ADR；不复制正文。
> 历史 ADR 的回链指针保存在 `docs/adr/gin/`（保留 gin 编号，仅指针不复制正文）；本仓自有 ADR 在 `docs/adr/` 根下从 `0001` 起独立编号（引用时注明 mall-ai ADR-NNNN，避免与 gin 编号混淆）。

## 与 ai 域相关的历史 ADR（权威正文在 gin-kratos-gorm 仓 `docs/adr/`）
- ADR-0001 internal trust — `gin-kratos-gorm/docs/adr/0001-internal-trust.md`
- ADR-0004 P3-0 contract and production scope — `gin-kratos-gorm/docs/adr/0004-p3-0-contract-and-production-scope.md`
- ADR-0019 ai hitl tool safety — `gin-kratos-gorm/docs/adr/0019-ai-hitl-tool-safety.md`
- ADR-0020 ai chat orchestration — `gin-kratos-gorm/docs/adr/0020-ai-chat-orchestration.md`
- ADR-0021 ai rag versioned index — `gin-kratos-gorm/docs/adr/0021-ai-rag-versioned-index.md`
- ADR-0022 ai provider runtime — `gin-kratos-gorm/docs/adr/0022-ai-provider-runtime.md`
- ADR-0023 ai ops brief — `gin-kratos-gorm/docs/adr/0023-ai-ops-brief.md`
- ADR-0024 ai knowledge surfaces — `gin-kratos-gorm/docs/adr/0024-ai-knowledge-surfaces.md`
- ADR-0046 spec authority model — `gin-kratos-gorm/docs/adr/0046-spec-authority-model.md`（按该仓索引为准）
- ADR-0050 ai turn action protocol — `gin-kratos-gorm/docs/adr/0050-ai-turn-action-protocol.md`
- ADR-0055 AC verification governance — `gin-kratos-gorm/docs/adr/0055-ac-verification-governance.md`
- ADR-0056 SPEC-0039 stop/retention record — `gin-kratos-gorm/docs/adr/0056-*`（按该仓 ADR 索引）

## mall-ai ADR
- [ADR-0001](0001-ai-runtime-v2-redo-authorization.md) — AI Runtime v2 重做授权（提案 §12-1）：框架能力验证目标、直接切换与不变量（Accepted；human 2027-01-01 批准）
- [ADR-0002](0002-spec-0039-adr-0056-supersede.md) — SPEC-0039 / gin ADR-0056 supersede（§7a 完整包；Accepted；human 2027-01-01 批准）
- [ADR-0003](0003-phase10-evidence-gate.md) — Phase 10 证据门改写：矩阵+评测证据齐备才可生产启用 multi-agent/路由（Accepted；human 2027-01-01 批准）
- [ADR-0004](0004-cb-event-contract-v2.md) — C-B 事件契约 v2：词汇一次定稿、增量演进纪律、未知事件降级、interrupt 词汇-now/语义-then（**Proposed**；随 SPEC-0041 PRE-REVIEW 送审，待 human 批准）
