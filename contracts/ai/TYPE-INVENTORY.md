# P0 步骤 1：C-A（AIService）类型归属清单与 Q1–Q3 裁决

> **用途**：AI-2A 试点方案 §4 P0 步骤 1 / §8“统一 mall.v1 切分”风险的工作产物与 DRI 裁决记录。
> **事实来源**：gin-kratos-gorm `api/proto/mall/v1/mall.proto` @ `96c0133`（P-1 仅改 `go_package`，AI 段未变）。
> **方法**：按 `service AIService` 的 16 个 RPC 入参/出参做传递闭包，与其余 11 个业务 service 闭包求交，并做反向扫描；裁决后按 Q1-B1 重新定稿。
> **状态**：Q1–Q3 已由 Contract DRI（human）2027-01-01 裁决；草稿按 B1 更新，待正式契约 PR 合入 main 后发 v1.0.0。

## 1. 边界事实

- `AIService`：**16 个 RPC**（方案盘点写“~14”，实测 16：Chat / SubmitFeedback / FeedbackSummary / SearchKnowledge / GetCartDraft / CompleteCartDraft / GetPreferences / SetPreferences / ClearPreferences / OpsBrief / LatestOpsBrief / OpsFeedback / StartCampaignDraft / CheckCampaignDraft / ResumeCampaignDraft / AbortCampaignDraft）。
- AI 段源码位置：`mall.proto:1529-1686`（service 1530-1552，消息 1554-1686）。
- 源 `mall.proto` 全文**无 enum、无 import、无嵌套 message** → 无枚举/嵌套类型归属问题。
- 反向引用 = 0：除 AI 段自身外，没有任何业务消息引用 AI 类型。
- 源 AI 闭包 = 28 个 message：25 个 AI 专属 + 3 个共享（`Empty`、`Campaign`、`PromotionRule`）。

## 2. AI 专属消息（25 个，归属 mall-ai `contracts/ai`）

按 RPC 组归类（均为源文件原名）：

| 组 | RPC | 消息 |
|---|---|---|
| Chat 流 | Chat | `AIChatRequest`, `AIChatContext`, `AIChatEvent` |
| 反馈 | SubmitFeedback / FeedbackSummary | `AIFeedbackRequest`, `FeedbackSummaryRequest`, `FeedbackSummaryReply`, `FeedbackDaySummary`, `FeedbackComment` |
| 知识检索（admin） | SearchKnowledge | `KnowledgeSearchRequest`, `KnowledgeSearchReply`, `KnowledgeDoc` |
| 购物车草案 | GetCartDraft / CompleteCartDraft | `GetCartDraftRequest`, `CartDraftReply`, `CompleteCartDraftRequest` |
| 偏好 | GetPreferences / SetPreferences / ClearPreferences | `AIPreferences`, `GetAIPreferencesRequest`, `SetAIPreferencesRequest`, `ClearAIPreferencesRequest` |
| 运营简报（admin） | OpsBrief / LatestOpsBrief / OpsFeedback | `OpsBriefRequest`, `OpsBriefReply`, `OpsFeedbackRequest` |
| 活动草案（admin） | StartCampaignDraft / CheckCampaignDraft / ResumeCampaignDraft / AbortCampaignDraft | `StartCampaignDraftRequest`, `CampaignDraftReply`, `AbortCampaignDraftRequest`, `ResumeCampaignDraftRequest` |

事实校正：`CartDraftReply` **不**复用 cart 业务消息类型（仅 `draft_json` 字符串 + `confirmed` 布尔）；方案 §8 举的“CartDraftReply 复用 cart 语义”不成立。`CampaignDraftReply` 同理（`checkpoint_id` + `draft_json` 字符串）。

## 3. 源共享类型（3 个）与 DRI 裁决后的处置

| 源类型 | 业务侧引用方 | 裁决 | 定稿处置 |
|---|---|---|---|
| `Empty` | 其余 11 个 service 均用 | **Q3 确认：本地重声明** | `mall.ai.v1` 定义 `message Empty {}`（wire 等价；避免对业务包依赖）；无共享 message |
| `Campaign` | PromotionService 等 | **Q1 选 B1：AI 域 typed 载荷** | 不在 C-A 引用/复制业务类型。C-A 定义 AI 域 `AICampaignDraft`（10 字段），与 AI 现有草稿输出/哈希字段一一对应；业务 `mall.v1.Campaign` 权威仍在 gin `api/`（C-C） |
| `PromotionRule` | PromotionService 等 | 同上 | C-A 定义 `AIPromotionRuleDraft`（16 字段）；业务 `mall.v1.PromotionRule` 权威仍在 gin `api/`（C-C） |

**Q1-B1 新增 AI 域消息字段**（与 AI 服务内部 `campaignDraft`/`promotionRuleDraft` 及 `draft_json` 字段一致）：

- `AICampaignDraft`: `code=1, name=2, type=3, status=4, start_at_unix=5, end_at_unix=6, priority=7, budget_cent=8, per_user_limit=9, stack_mode=10`
- `AIPromotionRuleDraft`: `code=1, name=2, type=3, status=4, priority=5, exclusive=6, stack_group=7, scope_json=8, condition_expr=9, effect_json=10, max_discount_cent=11, budget_cent=12, per_user_limit=13, allow_with_coupon=14, start_at_unix=15, end_at_unix=16`
- `ResumeCampaignDraftRequest` 字段 1–4 不变；字段 5/6 由 `.mall.v1.Campaign`/`.mall.v1.PromotionRule` 改为 `AICampaignDraft`/`AIPromotionRuleDraft`（**Q1 语义变更**：类型与 schema 变化，校验字段集合/哈希语义由 BFF 映射保持）。
- 业务保存（admin `saveDraft` → PromotionService）继续使用 C-C 业务类型，不受 AI 域载荷影响。

**Q2 确认**：proto package 由 `mall.v1` 拆为 `mall.ai.v1`；service 全名变为 `mall.ai.v1.AIService`，gRPC 路径 `/mall.ai.v1.AIService/*`；RPC 名、消息名、字段号、字段语义不变（Q1 两字段除外）；提供方与消费方 P0 同时切换。
**Q3 确认**：`Empty` 本地重声明。

定稿后 AI 闭包 = 25 源 AI 消息 + `Empty` + `AICampaignDraft` + `AIPromotionRuleDraft` = **28 个 message**；**对 gin 业务 proto 的 import/依赖 = 0**（契约模块 `go.mod` 不再 require gin api）。

## 4. 裁决记录与草稿快照影响

- 2027-01-01 human（Contract DRI）在会话 ask-question 中裁决：Q1=B（→ 后续确认具体为 B1）；Q2=确认 `mall.ai.v1`；Q3=确认本地 `Empty`。
- 该 Q1 变更属于**草稿语义变更**：旧草稿快照 `2c6fcf0f`（引用业务 `Campaign`/`PromotionRule` 版本）自本裁决起**作废（INVALIDATED）**，不再作为联调/合入依据；gin 联调分支须重绑到按 B1 更新的草稿 SHA。
- 裁决前证据（原清单/旧草稿行为等价性）保留在 git 历史（mall-ai `2c6fcf0f`），仅作历史参考。

## 5. 绑定与后续

- 本清单与按 Q1-B1 更新的 C-A 草稿提交于 mall-ai feature 分支 `p0-ca-aiservice-draft`；新 Draft Snapshot SHA 由该分支提交绑定，记录在 mall-governance 试点方案 §10.2（旧 `2c6fcf0f` 标记 INVALIDATED）。
- 正式契约 PR 合入 `main` 并打 `contracts/ai/v1.0.0` 需 human 批准；裁决前不将草稿当作正式版本。
