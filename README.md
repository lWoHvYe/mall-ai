# mall-ai —— AI Runtime 服务与 ai 域契约权威仓

> **定位**：AI Runtime v2 的服务载体（`cmd/ai`、ai 域 canonical specs、eval 基建）与 **ai 域契约权威**（C-A AIService、C-B SSE 事件契约，位于 `contracts/ai/`）。治理权威与所有权指针见 **mall-governance** 仓（`governance/ownership-matrix.md`）；本仓按已批准的 2A 试点方案（mall-governance `pilots/ai-2a/ai-2a-pilot-plan.md`）建立。
> **托管**：本地先行（human 2027-01-01 批准 D-7b），后续推远程。

## 当前状态（P0 进行中）

- `contracts/ai/`：C-A 草稿在 feature 分支 `p0-ca-aiservice-draft`（Single-Writer = lead agent，见契约域 README）。
- **待 P0 后续步骤迁入**（行为等价搬迁，试点方案 §4/§9.1）：`cmd/ai`、`cmd/ai-eval`、`cmd/ai-pref-eval`、`cmd/ai-rag-eval`、`internal/services/ai/`、deploy/eval 资产、SPEC-0006..0011/0032/0038 canonical、ai-runtime canonical（SPEC-0040 起）。
- L2 起步模板（Constitution/AGENTS 按权威稿附录 D 移植、按其技术栈裁剪）：迁入代码前建立。

## 红线

- `contracts/ai/` 只承接机器接口与 scenarios，行为权威是 canonical spec；不成为第二套业务 Canonical（L1.5）。
- 业务契约（C-C）权威在 gin-kratos-gorm `api/` 独立 module，本仓锁定版本消费，不复制本体。
