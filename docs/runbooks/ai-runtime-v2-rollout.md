# AI Runtime v2 阶段 1（SPEC-0040）切换与回滚 Runbook

> 适用：`AI-RUNTIME-V2-01`（Eino v0.9.24 + runtime 单一边界 + 验证基建）。阶段 1 不改变对外行为、C-A/C-B 契约、SSE 字段或 Redis 键名/TTL。切换决定见 SPEC-0040 clarify A（2027-01-01）。

## 1. 切换步骤（排空 + 原子换版）

1. 发布前确认目标镜像/版本已在非生产环境通过 `make verify`、`make runtime-conformance`、真实 Redis seam 与回退预演。
2. 暂停/排空 AI 服务入口流量（AI 是可选面，短暂 AI 不可用可接受），等待在途 Chat/审核请求结束或按超时断开；确认无新旧 pod 同时处理同一状态。
3. 原子切换到包含 Eino v0.9.24/runtime 的新版本；确认 gRPC/HTTP 健康与启动日志；
4. 恢复流量；观察 error/timeout/tool/HITL 指标与 Redis 读写；
5. 记录切换窗口、版本、证据与任何异常（Release record / PR / `.tmp/review/AI-RUNTIME-V2-01/`，不提交 evidence）。

## 2. 在途状态处置（阶段 1，clarify A）

| 状态 | 阶段 1 处置 |
|---|---|
| active turn / lease | 排空窗口在途请求可能断开，属披露项；lease 键/TTL 语义不变；不新增/不自动恢复请求 |
| 未 claim `ai:action` | 键/格式不变（阶段 1 不改 action 语义）；跨切可用 |
| `draft_cart` 草案 | 键/格式/TTL 不变；跨切可用；确认仍走既有 draft→confirm→Cart RPC |
| HITL checkpoint | 键/ID/TTL 不变；若 Eino checkpoint 新格式无法读取，必须 fail-closed 并报错/要求重新生成草案；不得静默部分读取或假装成功（测试 `TestResumeReviewCheckpointIncompatibleFailsClosed`） |
| 会话历史 | 当前存储为 role/content 字符串格式，升级不改键/格式；阶段 1 期望跨切可用（既有 session 键/TTL/20 条不变；不实施阶段 3 scope 键变更） |
| usage/预算/feedback/preferences | 键/格式保持；跨切可用（阶段 1 不改） |
| RAG alias/pointer/index | 阶段 1 不改 RAG 运行模型/管线（§12-5 选做但排期阶段 6） |
| 模型 provider / eino-ext | eino v0.9.24 与 eino-ext/openai v0.1.13 经 Go MVS 组合（策略 A）；无兼容层；若实际 provider 行为异常按 research §3 停止并回人类（可转 B/C） |

## 3. 回滚（整版本回退）

- 回滚 = 整版本回退（旧镜像+旧代码）；不保留旧/新并行兼容层。
- **披露**：v0.9/runtime 版本写入的 Eino checkpoint（若格式不可被旧版读取）及任何新状态在旧版可能不可读；旧版可能 fail-closed/要求重新生成草案；会话历史键/格式阶段 1 预计兼容，但必须按实际 schema 校验。
- 回滚步骤：暂停/排空 AI → 重新部署上一版本 → 健康检查 → 恢复流量 → 观察并记录。
- 回滚演练：在可用非生产环境执行并留证据；若当前环境无可部署集群，记录 `N/A + 原因（无集群/仅本地 non-production 试点）` 与剩余风险，不得伪造演练结果。

## 4. 阶段 1 演练记录（2027-01-01）

- **排空/原子换版/整版本回退 cluster drill：N/A** — 原因：本阶段无可用非生产 Kubernetes 集群，仅在本地 non-production 环境以测试与本文 runbook 核对；未执行真实流量排空/镜像回退演练，未伪造结果。
- 已执行/核对：HITL 不兼容 checkpoint fail-closed 测试、会话兼容格式测试、状态键保留回归、真实 Redis seam、真实 gRPC 入口、失败注入、race；命令与结果见 `.tmp/review/AI-RUNTIME-V2-01/`。
- 剩余风险（须在 human Release record 披露）：真实集群的排空时延、旧镜像回退时延及混合版本窗口未实测；按 clarify A 以整版本回退 + 披露为边界。

## 4. 验证命令与证据

```bash
source scripts/dev-env.sh && make verify
make runtime-conformance
TEST_REDIS_ADDR=127.0.0.1:16379 go test ./internal/services/ai ./internal/ai/runtime/... ./internal/platform/... -count=1
go test -race ./internal/services/ai ./internal/ai/runtime/... -count=1
```

- 证据放 `.tmp/review/AI-RUNTIME-V2-01/`（不提交）或 PR/Release record。
- **无 live/fixture 声称**：fixture replay 由 human clarify C 明确豁免；live 证据按 §12-4 A 为 known limitation；matrix v0 如实标注 N/A。
