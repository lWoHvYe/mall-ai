# contracts/ai —— ai 域机器契约（C-A / C-B）

> **权威归属**：Contract DRI = human；契约草稿 Orchestrator（唯一写入者）= lead agent；契约仓合入审批 = human。所有权指针见 mall-governance `governance/ownership-matrix.md`。
> **内容边界**（L1.5 契约权威三分）：本目录只承接**机器接口**（proto / 事件 schema / 生成代码）与 **scenarios**；业务行为权威是 ai 域 canonical spec，不在本目录，也不得在本目录复制第二套业务 Canonical。跨域不变量场景放 `scenarios/`（阶段 2 起）。
> **版本发布**：Go 子模块 `github.com/lWoHvYe/mall-ai/contracts/ai`；契约正式版本随契约 PR 合入 `main` 打 tag `contracts/ai/v1.0.0`（契约包是 schema，不等服务 Release）。草稿/预发布只供联调，不得进消费方 `main`（L1.5）。

## 当前状态：P0 草稿（分支 `p0-ca-aiservice-draft`）

- **C-A** `api/proto/mall/ai/v1/ai.proto`：AIService 16 个 RPC + 25 个 AI 专属消息 + 本地 `Empty`；自 gin-kratos-gorm `api/proto/mall/v1/mall.proto` @ `96c0133` 切出。字段号/名字/类型/RPC 签名与源等价（仅 proto package 改为 `mall.ai.v1`、两个 Campaign 字段使用 `.mall.v1.*` 限定名、`Empty` 本地声明）。生成 Go：`api/gen/mall/ai/v1/`。
- **类型归属清单与开放问题**：[TYPE-INVENTORY.md](TYPE-INVENTORY.md)。其中 **Q1（ResumeCampaignDraftRequest 内嵌业务 Campaign/PromotionRule）、Q2（包名切到 mall.ai.v1）、Q3（Empty）待 Contract DRI 裁决**；裁决前草稿不是正式版本。
- **C-B**（SSE 事件契约 v2 / 中性词汇表）：阶段 2 才定义，本目录暂无。

## 生成命令（草稿期，本地工作树）

前置：protoc 36.2、protoc-gen-go v1.36.12、protoc-gen-go-grpc v1.5.1（与 gin CI 同版本）；`gin-kratos-gorm/api` 已拆独立 module（P-1）。

```bash
cd mall-ai/contracts/ai
# 依赖 C-C 业务契约 proto：gin api 模块的 proto/ 目录。
# 本地并列工作区：-I ../../../gin-kratos-gorm/api/proto
# 外部消费：go mod download -json github.com/lWoHvYe/gin-kratos-gorm/api@<locked-version> 取 Dir 后 -I $Dir/proto
protoc --proto_path=api/proto --proto_path=<gin-api-proto-dir> \
  --go_out=api/gen --go_opt=paths=source_relative \
  --go-grpc_out=api/gen --go-grpc_opt=paths=source_relative \
  api/proto/mall/ai/v1/ai.proto
```

生成代码会 import `github.com/lWoHvYe/gin-kratos-gorm/api/gen/mall/v1`（C-C 业务类型）；本模块 `go.mod` 锁定 gin api 正式版本（P-1 合入并打 `api/v1.0.0` 后可用）。

## 待后续步骤（P0）

1. DRI 裁决 Q1–Q3 → 定稿草稿 → 契约 PR 合入 `main` 并打 `contracts/ai/v1.0.0`。
2. gin gateway 按草稿 commit SHA（Draft Snapshot）联调（只进开发分支）；同分支切正式版重测后独立合 main（L1.5）。
3. 服务代码/测试（`internal/services/ai` 等约 11.6k 行 Go）行为等价迁入本仓；ai 域 canonical/SPEC-0006..0011/0032/0038 迁入 `specs/`，本仓起册自己的 Constitution/AGENTS（按权威稿附录 D）。
