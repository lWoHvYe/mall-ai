# contracts/ai —— ai 域机器契约（C-A / C-B）

> **权威归属**：Contract DRI = human；契约草稿 Orchestrator（唯一写入者）= lead agent；契约仓合入审批 = human。所有权指针见 mall-governance `governance/ownership-matrix.md`。
> **内容边界**（L1.5 契约权威三分）：本目录只承接**机器接口**（proto / 事件 schema / 生成代码）与 **scenarios**；业务行为权威是 ai 域 canonical spec，不在本目录，也不得在本目录复制第二套业务 Canonical。跨域不变量场景放 `scenarios/`（阶段 2 起）。
> **版本发布**：Go 子模块 `github.com/lWoHvYe/mall-ai/contracts/ai`；契约正式版本随契约 PR 合入 `main` 打 tag `contracts/ai/v1.0.0`（契约包是 schema，不等服务 Release）。草稿/预发布只供联调，不得进消费方 `main`（L1.5）。

## 当前状态：v1.0.0（2027-01-01 随契约 PR 合入 main 发布；按 DRI 裁决定稿）

- **DRI 裁决（人类 2027-01-01）**：Q1 选 **B1**（AI 域 typed 草案消息，不再引用业务 `Campaign`/`PromotionRule`）；Q2 确认 proto package `mall.ai.v1`；Q3 确认本地 `Empty`。
- **C-A（v1.0.0）** `api/proto/mall/ai/v1/ai.proto`：AIService 16 个 RPC + 25 个源 AI 专属消息 + 本地 `Empty` + Q1-B1 新增 `AICampaignDraft`（10 字段）/`AIPromotionRuleDraft`（16 字段）。**不 import 任何 gin 业务 proto，无 C-C 契约模块依赖**。`ResumeCampaignDraftRequest` 字段 5/6 为 `AICampaignDraft`/`AIPromotionRuleDraft`（DRI 批准的 Q1-B1 语义变更，替代原 `mall.v1.Campaign`/`mall.v1.PromotionRule`）。生成 Go：`api/gen/mall/ai/v1/`。
- **行为/校验语义**：AI 域草案消息字段与 StartCampaignDraft 返回的 `draft_json`、confirmation 时的 hash 校验字段一一对应；BFF 负责将业务展示/保存类型映射到该 AI 域载荷。业务契约 C-C（gin api）的 `Campaign`/`PromotionRule` 权威不变，业务保存路径仍用 C-C 类型。
- **类型归属清单与决策记录**：Q1–Q3 裁决与执行记录见 mall-governance `pilots/ai-2a/ai-2a-pilot-plan.md` §10.8；草稿期工作清单曾位于本目录 `TYPE-INVENTORY.md`（已按 `contracts/ai` 内容边界移除，历史保留在 mall-ai git 记录 `d708b7a4` 及之前）。
- **C-B**（SSE 事件契约 v2 / 中性词汇表）：阶段 2 才定义，本目录暂无。

## 生成命令（草稿期）

前置：protoc 36.2、protoc-gen-go v1.36.12、protoc-gen-go-grpc v1.5.1（与 gin CI 同版本）。契约自包含，不需要业务 proto include 路径：

```bash
cd mall-ai/contracts/ai
protoc --proto_path=api/proto \
  --go_out=api/gen --go_opt=paths=source_relative \
  --go-grpc_out=api/gen --go-grpc_opt=paths=source_relative \
  api/proto/mall/ai/v1/ai.proto
go build ./...
```

生成代码只依赖 `google.golang.org/grpc` / `google.golang.org/protobuf`（及其间接依赖），不 import `github.com/lWoHvYe/gin-kratos-gorm/api`。

## 后续步骤（P0 步骤 4 起）

1. gin 消费方切正式版 `contracts/ai/v1.0.0`、锁定依赖、重跑契约测试后独立合 main（需另行授权；当前仅有 dev 分支绑定草稿）。
2. 服务代码/测试（`internal/services/ai` 等约 11.6k 行 Go）行为等价迁入本仓并适配 Q1-B1 载荷；ai 域 canonical/SPEC-0006..0011/0032/0038 迁入 `specs/`。L2 基线 Constitution/AGENTS/spec-guide 已由 human 批准 v0.1.0（mall-ai main）。
