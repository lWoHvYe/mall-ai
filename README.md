# mall-ai —— AI Runtime 服务与 ai 域契约权威仓

> **定位**：AI Runtime v2 的服务载体（`cmd/ai`、ai 域 canonical specs、eval 基建）与 **ai 域契约权威**（C-A AIService、C-B SSE 事件契约，位于 `contracts/ai/`）。治理权威与所有权指针见 **mall-governance** 仓（`governance/ownership-matrix.md`）；本仓按已批准的 2A 试点方案（mall-governance `pilots/ai-2a/ai-2a-pilot-plan.md`）建立。
> **托管**：已推送到 `github.com/lWoHvYe/mall-ai`（本地先行的远程同步，2027-01-01；D-7b）。

## 当前状态

- `contracts/ai/`：AI 域机器契约权威（C-A AIService、C-B SSE 事件契约）；正式版本、冻结/绑定与消费方锁版以 `contracts/ai/README.md`、`contracts/ai/cb/BINDING.md` 及 git tag 为准。
- 服务代码/测试/eval 已按行为等价迁入：`cmd/ai`、`cmd/ai-eval`、`cmd/ai-pref-eval`、`cmd/ai-rag-eval`、`internal/services/ai/`、所需 `internal/platform/` 子集、`deploy/eval/`、`scripts/check-ai-mesh.sh`、Dockerfile/Makefile/dev-env。
- ai 域 canonical specs 已迁入 `specs/`: SPEC-0006..0011、0032、0038（`specs/README.md`）；ADR 历史留在 gin，本仓 `docs/adr/README.md` 起册回链。
- 阶段/Release 状态、`ai-runtime` canonical（SPEC-0040）与后续阶段记录以 `specs/README.md`、各 change 的 Release record 与 mall-governance pilot §10 为准；本 README 不维护阶段快照。
- L2 基线与治理规则以本仓 `.specify/memory/constitution.md`、`AGENTS.md`、`docs/guides/spec-guide.md` 的当前版本及 mall-governance pilot §10 为准。
- 依赖版本以本仓 `go.mod` 与对应 tag 为准（业务 C-C 依赖 gin `api/v2` 正式版本）；迁移/分支合并、D4 基线切出与远程推送记录见 mall-governance 试点 §10。

当前仓内工作默认按单仓工作区执行；跨 C-A/C-B/BFF/frontend 的变更按根工作区 brief 分仓执行。

## 红线

- `contracts/ai/` 只承接机器接口与 scenarios，行为权威是 canonical spec；不成为第二套业务 Canonical（L1.5）。
- 业务契约（C-C）权威在 gin-kratos-gorm `api/` 独立 module，本仓锁定版本消费，不复制本体。
