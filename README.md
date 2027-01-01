# mall-ai —— AI Runtime 服务与 ai 域契约权威仓

> **定位**：AI Runtime v2 的服务载体（`cmd/ai`、ai 域 canonical specs、eval 基建）与 **ai 域契约权威**（C-A AIService、C-B SSE 事件契约，位于 `contracts/ai/`）。治理权威与所有权指针见 **mall-governance** 仓（`governance/ownership-matrix.md`）；本仓按已批准的 2A 试点方案（mall-governance `pilots/ai-2a/ai-2a-pilot-plan.md`）建立。
> **托管**：已推送到 `github.com/lWoHvYe/mall-ai`（本地先行的远程同步，2027-01-01；D-7b）。

## 当前状态（2027-01-01，P0 步骤 4 迁移内容）

- `contracts/ai/`：**C-A AIService v1.0.0 已发布**（本地 tag `contracts/ai/v1.0.0` @ `9718b4e`）；proto package `mall.ai.v1`，AI 域契约自包含。`contracts/ai/README.md` 记录权责/生成/版本。
- 服务代码/测试/eval 已按行为等价迁入：`cmd/ai`、`cmd/ai-eval`、`cmd/ai-pref-eval`、`cmd/ai-rag-eval`、`internal/services/ai/`、所需 `internal/platform/` 子集、`deploy/eval/`、`scripts/check-ai-mesh.sh`、Dockerfile/Makefile/dev-env。
- ai 域 canonical specs 已迁入 `specs/`: SPEC-0006..0011、0032、0038（`specs/README.md`）；ADR 历史留在 gin，本仓 `docs/adr/README.md` 起册回链。
- `ai-runtime` canonical 尚未建立，SPEC-0040 起在本仓 `specs/` 新建。
- L2 基线（Constitution/AGENTS/spec-guide v0.1.0，human 2027-01-01 批准）已在 main 生效。
- 迁移/分支合并、D4 基线切出与远程推送记录见 mall-governance 试点 §10；`contracts/ai/v1.0.0` 与本仓 main 已推远端。业务 C-C 依赖已锁 gin `api/v2.0.0`（D4 后 semver major）。

## 红线

- `contracts/ai/` 只承接机器接口与 scenarios，行为权威是 canonical spec；不成为第二套业务 Canonical（L1.5）。
- 业务契约（C-C）权威在 gin-kratos-gorm `api/` 独立 module，本仓锁定版本消费，不复制本体。
