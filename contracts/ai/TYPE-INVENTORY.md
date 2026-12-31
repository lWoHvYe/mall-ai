# P0 步骤 1：C-A（AIService）类型归属清单

> **用途**：AI-2A 试点方案 §4 P0 步骤 1 / §8“统一 mall.v1 切分”风险的第一个工作产物。
> **事实来源**：gin-kratos-gorm `api/proto/mall/v1/mall.proto` @ `96c0133`（P-1 仅改 3 个 proto 的 `go_package` 行，AI 段未变）。
> **方法**：按 `service AIService` 的 16 个 RPC 入参/出参做传递闭包（消息字段引用），并与其余 11 个业务 service 的闭包求交；另做反向扫描（业务消息是否引用 AI 类型）。
> **状态**：草稿盘点，随 C-A 草稿同分支；共享类型处置**待 Contract DRI（human）裁决**（见 §4）。

## 1. 边界事实

- `AIService`：**16 个 RPC**（方案盘点写“~14”，实测 16：Chat/SubmitFeedback/FeedbackSummary/SearchKnowledge/GetCartDraft/CompleteCartDraft/GetPreferences/SetPreferences/ClearPreferences/OpsBrief/LatestOpsBrief/OpsFeedback/StartCampaignDraft/CheckCampaignDraft/ResumeCampaignDraft/AbortCampaignDraft）。
- AI 段源码位置：`mall.proto:1529-1686`（service 1530-1552，消息 1554-1686；注释随块）。
- `mall.proto` 全文**无 enum、无 import、无嵌套 message**（AI 消息亦如此）→ 无枚举/嵌套类型归属问题，无需引入 well-known types。
- AI 闭包合计 **28 个 message 类型**：25 个 AI 专属 + 3 个共享（`Empty`、`Campaign`、`PromotionRule`）。
- **反向引用 = 0**：除 AI 段自身外，没有任何业务消息引用 AI 类型。

## 2. AI 专属类型（25 个，归属 mall-ai `contracts/ai`）

按 RPC 组归类（名字均为源文件原名）：

| 组 | RPC | 消息 |
|---|---|---|
| Chat 流 | Chat | `AIChatRequest`, `AIChatContext`, `AIChatEvent` |
| 反馈 | SubmitFeedback / FeedbackSummary | `AIFeedbackRequest`, `FeedbackSummaryRequest`, `FeedbackSummaryReply`, `FeedbackDaySummary`, `FeedbackComment` |
| 知识检索（admin） | SearchKnowledge | `KnowledgeSearchRequest`, `KnowledgeSearchReply`, `KnowledgeDoc` |
| 购物车草案 | GetCartDraft / CompleteCartDraft | `GetCartDraftRequest`, `CartDraftReply`, `CompleteCartDraftRequest` |
| 偏好 | GetPreferences / SetPreferences / ClearPreferences | `AIPreferences`, `GetAIPreferencesRequest`, `SetAIPreferencesRequest`, `ClearAIPreferencesRequest` |
| 运营简报（admin） | OpsBrief / LatestOpsBrief / OpsFeedback | `OpsBriefRequest`, `OpsBriefReply`, `OpsFeedbackRequest` |
| 活动草案（admin） | StartCampaignDraft / CheckCampaignDraft / ResumeCampaignDraft / AbortCampaignDraft | `StartCampaignDraftRequest`, `CampaignDraftReply`, `AbortCampaignDraftRequest`, `ResumeCampaignDraftRequest` |

事实校正：`CartDraftReply` **不**复用 cart 业务消息类型（仅 `draft_json` 字符串 + `confirmed` 布尔）；方案 §8 举的“CartDraftReply 复用 cart 语义”不是 proto 类型共享，不构成切分障碍。`CampaignDraftReply` 同理（`checkpoint_id` + `draft_json` 字符串）。

## 3. 共享类型（3 个）与处置

| 类型 | 现状 | 业务侧引用方 | 处置（草稿采用） | 理由 / 风险 |
|---|---|---|---|---|
| `Empty` | `mall.proto:7`，AI 11 个 RPC 用作返回/入参 | 其余 11 个 service 均用 | **在 `mall.ai.v1` 本地重声明 `message Empty {}`** | 空消息 wire 等价；避免 AI 契约对业务包的无谓依赖；Go 类型由 `mallv1.Empty` 变 `aiv1.Empty`，消费方随契约版本重生成 |
| `Campaign` | `mall.proto:993-1007`（14 字段） | PromotionService 等 | **保留在 gin api（C-C 权威），C-A 草稿 import `mall/v1/mall.proto` 并引用 `.mall.v1.Campaign`** | 不复制业务定义（避免第二权威/漂移）；字段号 5 语义与 wire 不变；代价是 C-A 契约编译/Go 模块依赖 gin api 锁定版本（C-C 消费） |
| `PromotionRule` | `mall.proto:1010-1031`（21 字段） | PromotionService 等 | 同上，引用 `.mall.v1.PromotionRule` | 同上 |

唯一触发点：`ResumeCampaignDraftRequest`（`mall.proto:1635-1642`）字段 5 `campaign`、6 `rule`；被 Check/Resume 两个 admin RPC 作为入参。

## 4. 待合同 DRI 裁决的问题（上游问题，不做实现补丁）

**Q1（类型归属，阻断语义定稿）**：`ResumeCampaignDraftRequest` 内嵌业务域 `Campaign`/`PromotionRule`——这是 AI 域契约直接依赖业务域消息的设计耦合。选项：

- **A（草稿采用）**：C-A 契约 import 业务契约（gin api 模块）并锁定其正式版本；行为/字段/wire 完全不变。需批准“C-A 契约依赖 C-C 契约模块”的版本耦合；C-A v1.0.0 需声明其 gin api 依赖版本。
- **B**：重设计 resume/check 请求为 AI 域自有载荷（如只传 `draft_json`/业务编号/快照），彻底解耦。**属语义/契约变更**，需走 AI v2 的 Spec/AC 变更，不属于 P0 行为等价范围。
- **C（拒绝）**：在 C-A 内复制 `Campaign`/`PromotionRule`——形成第二份业务 schema 权威，与 L1.5 冲突。
- **D（拒绝）**：把这组 admin RPC 留在 gin——AIService 服务不完整，违背整服务迁移。

**Q2（契约包名）**：草稿将 proto package 从 `mall.v1` 改为 `mall.ai.v1`，gRPC 方法路径相应变为 `/mall.ai.v1.AIService/*`（RPC 名、消息名、字段号不变；提供方与消费方在 P0 同时切换）。备选是保留 `package mall.v1` 以维持旧路径，但会与 gin `mall.v1` 共享包名并在过渡期存在同名 `AIService` 注册冲突，不推荐。请 DRI 确认命名空间切分。

**Q3（Empty）**：确认本地重声明（草稿采用）或改为 import 业务 `Empty` / `google.protobuf.Empty`。

## 5. 绑定与后续

- 本盘点与草稿提交于 mall-ai feature 分支 `p0-ca-aiservice-draft`；Draft Snapshot SHA 由该分支首个 commit 绑定，登记在试点方案 §10（后续步骤）。
- Q1–Q3 需 human/Contract DRI 裁决后才进入“正式契约 PR 合入随发 v1.0.0”；裁决前不将草稿当作正式版本，不启动自认语义的实现适配。
- 草稿 Go 代码生成依赖 gin api 的 P-1 产物（`github.com/lWoHvYe/gin-kratos-gorm/api`，待人类合入并打 `api/v1.0.0`）；草稿本地用工作树 include 路径生成，正式发布前必须切正式依赖版本。
