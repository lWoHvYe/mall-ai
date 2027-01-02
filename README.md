# mall-ai —— AI Runtime 服务与 ai 域契约权威仓

> **定位**：AI Runtime v2 的服务载体（`cmd/ai`、ai 域 canonical specs、eval 基建）与 **ai 域契约权威**（C-A AIService、C-B SSE 事件契约，位于 `contracts/ai/`）。治理权威与所有权指针见 **mall-governance** 仓（`governance/ownership-matrix.md`）；本仓按已批准的 2A 试点方案（mall-governance `pilots/ai-2a/ai-2a-pilot-plan.md`）建立。
> **托管**：已推送到 `github.com/lWoHvYe/mall-ai`（本地先行的远程同步，2027-01-01；D-7b）。

## 当前状态（2027-01-01，阶段 1–3 已 Release）

- `contracts/ai/`：**C-A AIService 已发布至 v1.2.0**（tag `contracts/ai/v1.2.0` @ `febda8c`，SPEC-0043 Q6=B additive）；C-B SSE 事件契约 v1.1.0 已发布（tag `contracts/ai/v1.1.0`，阶段 2）；C-A v1.0.0（tag `contracts/ai/v1.0.0` @ `9718b4e`）为初始版本；proto package `mall.ai.v1`，AI 域契约自包含。`contracts/ai/README.md` 记录权责/生成/版本。
- 服务代码/测试/eval 已按行为等价迁入：`cmd/ai`、`cmd/ai-eval`、`cmd/ai-pref-eval`、`cmd/ai-rag-eval`、`internal/services/ai/`、所需 `internal/platform/` 子集、`deploy/eval/`、`scripts/check-ai-mesh.sh`、Dockerfile/Makefile/dev-env。
- ai 域 canonical specs 已迁入 `specs/`: SPEC-0006..0011、0032、0038（`specs/README.md`）；ADR 历史留在 gin，本仓 `docs/adr/README.md` 起册回链。
- **`ai-runtime` canonical v0 = SPEC-0040 已建立并 Release**（`AI-RUNTIME-V2-01-R1`，2027-01-01）：Eino v0.9.24、`internal/ai/runtime` 单一边界与中性契约词汇表 v0、harness-only YAML 场景 mock/无网络 conformance/能力矩阵 v0；Release 范围与限制见 `specs/0040-ai-runtime-v2/spec.md` Release record。
- 阶段 1–3 已 Release：阶段 1 `AI-RUNTIME-V2-01-R1`（SPEC-0040）、阶段 2 `AI-STREAM-V2-01-R1`（SPEC-0041，C-B `contracts/ai v1.1.0`）、阶段 3 `AI-SESSION-V2-01-R1`（SPEC-0043，session scope 键迁移，C-A `contracts/ai v1.2.0`）。阶段 3.5 已 Release：`AI-GUARDRAILS-01-R1`（SPEC-0044，护栏三类经 v0.9 Handlers 挂载，**默认开启**，`AI_GUARDRAILS_ENABLED=false` 回退阶段 2 直通；eval 三门槛与直通时延门实测入 Release record；还债 A/B 两笔定格）。阶段 5 `AI-AGENT-SPLIT-01-R1` opt-in 合入后，阶段 5b `AI-AGENT-SPLIT-01B-R1`（SPEC-0047）完成错域修复：确定性预路由三层（词表/锁/网）官方三轮全门 PASS（题级错域 0/15×3，放大 med 0.78–0.79×/p95 1.34–1.61××3），`AI_AGENT_SPLIT` **默认已翻正 true**（false 回退位保留等价锚），C-B 归因载体 `contracts/ai v1.4.0` 随批发布。阶段 4 已 Release：`AI-HITL-V2-01-R1`（SPEC-0045，模型驱动 HITL interrupt/checkpoint，D4 裁决 B/A/A/A/A 落地；外部 Start/Check/Resume/Abort 契约零变化，C-B additive `contracts/ai v1.3.0`；checkpoint 工具继承面阶段 4 事件回归即本单 `TestCheckpointResumeToolSurface`/`TestHitlV2*` 族闭环）。下一步：SPEC-0010/0011 残债与 5b 发布观察窗（rescued/denied 首周关注，见 configuration）排期由 human 决定。当前仓内工作默认按单仓工作区执行；跨 C-A/C-B/BFF/frontend 的变更按根工作区 brief 分仓执行。
- L2 基线（Constitution v0.1.0 / AGENTS v0.1.2 / spec-guide v0.1.0，human 2027-01-01 批准）已在 main 生效。
- 迁移/分支合并、D4 基线切出与远程推送记录见 mall-governance 试点 §10；本仓 main 已推远端。业务 C-C 依赖已锁 gin `api/v2.0.0`（D4 后 semver major）；本仓 `go.mod` 锁定 `contracts/ai v1.2.0`。

## 红线

- `contracts/ai/` 只承接机器接口与 scenarios，行为权威是 canonical spec；不成为第二套业务 Canonical（L1.5）。
- 业务契约（C-C）权威在 gin-kratos-gorm `api/` 独立 module，本仓锁定版本消费，不复制本体。
