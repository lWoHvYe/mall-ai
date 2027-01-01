# specs/ — mall-ai canonical spec index

> **权威归属（2027-01-01 迁入）**：本目录承接 ai 域 canonical specs（SPEC-0006..0011、0032、0038），自 `gin-kratos-gorm` 仓迁入（迁出源提交 `c95644b` 时点的正文）。行为权威在本仓 `specs/`；**gin-kratos-gorm 仓只留指针行/占位指针，不保留第二份正文**（AI-2A 试点方案 §5）。ADR 全部留 gin-kratos-gorm 仓 `docs/adr/` 作历史；本仓 `docs/adr/README.md` 重新起册并回链。
> 一个 domain/capability 一份 canonical spec；change packet 是 change 记录/历史，不是第二份长期权威。AC 行为以 canonical Spec 的 `AC | 验收标准` 表为准；验证判断由 Tasks/Review 承担；Release 记录在 Spec/ADR。操作流程见 [AGENTS](../AGENTS.md) 与 [spec-guide](../docs/guides/spec-guide.md)。

## Canonical inventory（迁入时状态，2027-01-01）

| Capability | Canonical spec | Status / Version | Owner | 备注（迁入时） |
|---|---|---|---|---|
| ai-tools-hitl | [SPEC-0006](0006-ai-tools-hitl/spec.md) | approved v1.2.0 (updated 2026-12-31) | lead | 已合入 SPEC-0032 turn-scoped action/Start 绑定、SPEC-0038 `draft_cart` 5 秒预算与失败关闭（AI-DCT-01..04） |
| ai-chat | [SPEC-0007](0007-ai-chat/spec.md) | approved v1.2.0 (updated 2026-12-30) | lead | 已合入 SPEC-0032、SPEC-0035 客户订单/售后上下文；真实模型 live/UAT/第二客户 live 仍是 known gap |
| ai-rag | [SPEC-0008](0008-ai-rag/spec.md) | approved v1.0.0 (updated 2026-12-03) | lead | 独立 capability |
| ai-provider | [SPEC-0009](0009-ai-provider/spec.md) | approved v1.0.0 (updated 2026-12-03) | lead | 独立 capability |
| ai-ops-brief | [SPEC-0010](0010-ai-ops-brief/spec.md) | approved v1.1.0 (updated 2026-12-29) | lead | 已合入 SPEC-0034（ai-ops-brief anomaly explanations，0034 正文按方案留 gin 仓为 change packet 历史） |
| ai-knowledge | [SPEC-0011](0011-ai-knowledge/spec.md) | approved v1.0.0 (updated 2026-12-03) | lead | 独立 capability |

## Change packets（历史，不是 canonical）

| Spec | Canonical 目标 | Merge 状态 | 备注 |
|---|---|---|---|
| [SPEC-0032](0032-ai-turn-action-protocol/spec.md) | SPEC-0007 + SPEC-0006 | **merged 2026-12-20** | Release `AI-TURN-ACTION-01-R1`；`AI-TA-01..12` 已合入；`AC-AIC-10` 由 `AI-TA-11` 替代；admin Chat UI 随 change 记录保留 |
| [SPEC-0038](0038-ai-draft-cart-timeout/spec.md) | SPEC-0006 §3.1/§4/§9 | **merged 2026-12-31** | Release `AI-DRAFT-CART-TIMEOUT-01-R1`；`draft_cart` 同受 5 秒工具预算；超时/依赖失败不返回成功草案或发布提案；AI-DCT-01..04 已入 SPEC-0006 |

## 跨仓指针（正文不在本仓）

- **SPEC-0021/0022（gateway/admin BFF）、SPEC-0035（gateway 上下文契约）、SPEC-0037（payment）**：按试点方案 §5 留 `gin-kratos-gorm` 仓 `specs/`。其中 SPEC-0035 同时是 SPEC-0007 的部分 change packet；其正文仍在 gin，本仓 SPEC-0007 已合并相应条款。
- **SPEC-0034（ai-ops-brief change packet）**：正文按方案留 gin；本仓仅留 SPEC-0010 canonical 与指针占位（`specs/0034-ai-ops-brief-anomaly-explanations/spec.md` 为指针）。
- **ADR**：全部历史 ADR 留 gin `docs/adr/`；本仓 `docs/adr/README.md` 回链相关 ADR。
- **`ai-runtime` canonical**：尚未建立；SPEC-0040 起在 mall-ai `specs/` 新建，并按提案要求写清与 SPEC-0006/0007/0009 的双向条款映射（partial supersede），详见 AI Runtime v2 设计提案 §7。

## 维护约定

- 行为变更从 canonical spec 起步（见 spec-guide §6）；change packet 写 `## Change delta`，Release 时 delta merge 回 canonical 并保留 `superseded_by` 映射。
- 迁入后的 spec 文件仅做仓库归属/相对链接指针适配；本次迁移不改变任何已批准 AC 行为文本。已知跨仓相对链接已通过本仓 `docs/adr/` 与 `docs/` 的指针占位保留可达性。
- 根级 `specs/0034-*`、`specs/0035-*` 目录只含指向 gin 正文的指针，不登记为本仓 canonical。
