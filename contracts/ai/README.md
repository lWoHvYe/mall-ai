# contracts/ai —— ai 域机器契约（C-A / C-B）

> **权威归属**：Contract DRI = human；契约草稿 Orchestrator（唯一写入者）= lead agent；契约仓合入审批 = human。所有权指针见 mall-governance `governance/ownership-matrix.md`。
> **内容边界**（L1.5 契约权威三分）：本目录只承接**机器接口**（proto / 事件 schema / 生成代码）与 **scenarios**；业务行为权威是 ai 域 canonical spec，不在本目录，也不得在本目录复制第二套业务 Canonical。跨域不变量场景放 `scenarios/`（阶段 2 起）。
> **版本发布**：Go 子模块 `github.com/lWoHvYe/mall-ai/contracts/ai`；契约正式版本随契约 PR 合入 `main` 打 tag `contracts/ai/v1.0.0`（契约包是 schema，不等服务 Release）。草稿/预发布只供联调，不得进消费方 `main`（L1.5）。

## 当前状态：v1.2.0（最新已发布；v1.1.0 / v1.0.0 为并存不可变版本）

- **v1.0.0（已发布）**：初始 C-A AIService 契约（tag `contracts/ai/v1.0.0`）。
- **v1.1.0（已发布）**：C-A + `AIChatEvent.payload_json`（Q7 additive）；C-B 新增段（`cb/`，冻结 `e52bc1c`，7 scenarios）。
- **v1.2.0 / v1.3.0（已发布，指针）**：C-A session-scope（SPEC-0043）；C-B HITL v2 载体（SPEC-0045，tag `contracts/ai/v1.3.0`）。
- **v1.4.0（发布中·本批）**：C-B `agent` 归因观测面载体（SPEC-0046 B4 口径 + SPEC-0047 B2；`cb/split/` 新目录，冻结 7 场景/loader 零触碰；`events.schema.json` additive——`tool_call/tool_result` 结构化 payload 分支各增 optional `agent` 枚举，required/additionalProperties 零变化，draft/usage/error 分支未触）。tag 随本分支合 main 批发布。
- **v1.2.0（已发布，SPEC-0043 Q6=B）**：C-A 再次 additive——`AIFeedbackRequest` 新增 optional `admin`(5)/`context`(6)，其余零变更；登记见 `cb/BINDING.md`（tag `contracts/ai/v1.2.0`，随契约切片合入 main）。

- **DRI 裁决（人类 2027-01-01）**：Q1 选 **B1**（AI 域 typed 草案消息，不再引用业务 `Campaign`/`PromotionRule`）；Q2 确认 proto package `mall.ai.v1`；Q3 确认本地 `Empty`。
- **C-A（v1.0.0）** `api/proto/mall/ai/v1/ai.proto`：AIService 16 个 RPC + 25 个源 AI 专属消息 + 本地 `Empty` + Q1-B1 新增 `AICampaignDraft`（10 字段）/`AIPromotionRuleDraft`（16 字段）。**不 import 任何 gin 业务 proto，无 C-C 契约模块依赖**。`ResumeCampaignDraftRequest` 字段 5/6 为 `AICampaignDraft`/`AIPromotionRuleDraft`（DRI 批准的 Q1-B1 语义变更，替代原 `mall.v1.Campaign`/`mall.v1.PromotionRule`）。生成 Go：`api/gen/mall/ai/v1/`。
- **行为/校验语义**：AI 域草案消息字段与 StartCampaignDraft 返回的 `draft_json`、confirmation 时的 hash 校验字段一一对应；BFF 负责将业务展示/保存类型映射到该 AI 域载荷。业务契约 C-C（gin api）的 `Campaign`/`PromotionRule` 权威不变，业务保存路径仍用 C-C 类型。
- **类型归属清单与决策记录**：Q1–Q3 裁决与执行记录见 mall-governance `pilots/ai-2a/ai-2a-pilot-plan.md` §10.8；草稿期工作清单曾位于本目录 `TYPE-INVENTORY.md`（已按 `contracts/ai` 内容边界移除，历史保留在 mall-ai git 记录 `d708b7a4` 及之前）。
- **C-B v1.1.0（已发布）**：SPEC-0041/ADR-0004 事件契约——`cb/events.schema.json`（9 类 SSE envelope + 逐类型载荷约束 + 未知 type 降级策略）、`cb/wire-mapping.md`（proto↔SSE 映射，含 `AIChatEvent.payload_json` optional 字段，proto:206+ 已 regen）、`cb/scenarios/*.yaml`（7 个双侧 CDC 场景，逐条 traces canonical AC）。绑定登记见 `cb/BINDING.md`。语义冻结于 SHA `e52bc1c`（T011 human 裁决，2027-01-01）；已随阶段 2 契约 PR 合入 main 并发布 tag `contracts/ai/v1.1.0`。

## 生成命令（契约包）

前置：protoc 36.2、protoc-gen-go v1.36.12、protoc-gen-go-grpc v1.5.1（与 gin CI 同版本）。契约自包含，不需要业务 proto include 路径：

```bash
cd mall-ai/contracts/ai
protoc --proto_path=api/proto \
  --go_out=api/gen --go_opt=paths=source_relative \
  --go-grpc_out=api/gen --go-grpc_opt=paths=source_relative \
  api/proto/mall/ai/v1/ai.proto
go build ./...
```

生成代码只依赖 `google.golang.org/grpc` / `google.golang.org/protobuf`（及其间接依赖），不 import `github.com/lWoHvYe/gin-kratos-gorm/api/v2`。

## 阶段进展（2027-01-01）

1. 契约版本：C-A v1.0.0 → v1.2.0（v1.2.0 为 SPEC-0043 Q6=B additive），C-B v1.1.0；各 tag 不可变、多版本并存，消费方以 `go.mod` 锁版（本仓当前锁定 `contracts/ai v1.2.0`、gin `api/v2 v2.0.0`）。
2. 阶段 1–3 已 Release（`AI-RUNTIME-V2-01-R1` / `AI-STREAM-V2-01-R1` / `AI-SESSION-V2-01-R1`）；状态以 `specs/README.md`、各 change 的 Release record 和 mall-governance 试点 §10 为准。
3. 下一步：B4 Guardrails（SPEC-0044 / `AI-GUARDRAILS-01`）gate open（pilot §10.26），待 human 启动。已知限制：真实模型/live/UAT 未跑（非生产试点范围）。离线 CI（`verify` + `runtime-conformance`）见 `.github/workflows/ci.yml`。
