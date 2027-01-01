# Quickstart / Validation Guide: SPEC-0040 AI-RUNTIME-V2-01

> 本文件是阶段 1 的验证/运行指南，不包含实现代码。阶段 1 已于 2027-01-01 Release（`AI-RUNTIME-V2-01-R1`，见 [spec.md](./spec.md) Release record）；本指南保留目标验证序列与命令，关键证据/限制以 Release record 为准。

## 1. 前置条件

- 在 mall-ai 仓库 `main`（或批准后的合并 HEAD），使用仓库本地 Go 环境：`source scripts/dev-env.sh`（或直接 `make ...`，Makefile 自动注入 repo-local 缓存）。
- Go 1.27.5+ / 模块路径 `github.com/lWoHvYe/mall-ai`；`go.mod` 中 Eino 目标 `v0.9.24`。
- Redis Stack（真实 Redis + Search）用于 Redis seam：例如本机 `redis/redis-stack-server`，设置 `TEST_REDIS_ADDR=127.0.0.1:16379`。
- 不要求真实 LLM provider；阶段 1 不录 fixture、不要求 live evidence（human clarify C；§12-4 A）。
- 需要外部 k8s/集群做排空/原子换版/回退演练时，按实际环境记录；无法执行需在 Release/Review 写 N/A+理由（不能伪造执行）。

## 2. 架构边界检查

```bash
# 目标行为：只有 internal/ai/runtime/** 可 import cloudwego/eino/adk
go test ./internal/ai/runtime/... -run 'TestRuntimeBoundary' -count=1
# 全仓 import 检查（等价实现由 tasks 提供；示例）
grep -rn '"github.com/cloudwego/eino' --include='*.go' internal cmd | grep -v '^internal/ai/runtime/'
# 期望：第二条无输出；第一条通过
```

## 3. 无网络 conformance

```bash
# 不依赖外部网络/真实模型；YAML 场景 mock 由 test/eval harness 注入
go test ./internal/ai/runtime/... -run 'TestConformance|TestRuntimeBoundary|TestProductionMockEngineBoundaries' -count=1
# 或：make runtime-conformance
# 期望：全部通过；覆盖场景见 contracts/runtime-vocabulary-v0.md §4 与 research.md §6
```

说明：YAML 场景覆盖累计/增量内容、并行/乱序/跳号 tool_calls、args 分片/畸形、流中断，并在模型适配器归一化层断言；unknown tool、MaxIterations、interrupt/checkpoint 由 Go 测试经真实 ADK wiring 覆盖。边界 guard 原 `TestScenarioMockHarnessOnly` 已按 SPEC-0041 Q5 重定义为 `TestProductionMockEngineBoundaries`（默认 mock 改为 runtime 内嵌场景引擎驱动；services/cmd 零 import scenario/mockdata/fakeendpoint，harness scenario 包仍 test-only，mockdata embed 单点）。

默认生产 mock 行为回归：

```bash
go test ./internal/services/ai -run 'TestGoldenAssistantTurns|TestProvider|TestChat' -count=1
# 期望：与阶段 1 前外部行为一致（v0.9.24 下 golden turn 的 unknown tool 问题已修复）
# SPEC-0041 阶段 2 起默认 mock 由 runtime 内嵌场景文件驱动（Q5），并产出 v2 事件词表；
# 场景引擎三形态与真流式/CDC 回归：
go test ./internal/ai/runtime -run 'TestMockShape|TestMockDeterminism|TestC4|TestFixture' -count=1
go test ./internal/services/ai -run 'TestV2|TestCbScenarios' -count=1
# Q1 数值门（隔离、校准环境）：
MALL_AI_Q1_EXIT=1 go test ./internal/ai/runtime -run TestQ1 -count=1
# 真实 gRPC 入口（bufconn server/client）：Chat 流 + SearchKnowledge
go test ./internal/services/ai -run 'TestAIServiceGRPCEntryChatAndSearchKnowledge' -count=1
# 失败隔离/限流/usage/读取工具预算与结果上限：
go test ./internal/services/ai -run 'TestChatFaultInjection|TestChatModelFailure|TestReadTools' -count=1
```

## 4. 既有行为与真实 seam 回归

```bash
make verify                 # fmt-check/vet/test/api-check（tmp-check 已于 2027-01-01 按 human 裁决移除，对齐 gin v7.3.0；当时 Release 证据含 tmp-check，为历史记录）
TEST_REDIS_ADDR=127.0.0.1:16379 go test ./internal/services/ai ./internal/platform/... -count=1
go test -race ./internal/services/ai ./internal/ai/runtime/... -count=1
```

期望：
- `make verify` 全绿；既有 Release AC 测试通过；
- 真实 Redis Stack 下 AI 服务的 HITL/turn/action/preferences/RAG follower/lease/usage 等测试实际运行（不是 skip）并通过；
- gRPC seam（Start/Check/Resume/Abort、Chat/草案流）与阶段 1 前行为一致；
- 不把 fixture replay 或真实模型 live 作为已完成证据。

## 5. 升级破坏面核对（v0.9.24）

```bash
# 在临时副本或实施分支确认 eino 版本
go list -m github.com/cloudwego/eino github.com/cloudwego/eino-ext/components/model/openai
# 期望：eino v0.9.24；eino-ext 版本按 plan/research 记录
```

按能力矩阵 v0（`specs/0040-ai-runtime-v2/matrix.md`）核对（结论/最后 live 日期/owner/触发节奏/破坏面清单）：
- `schema.Message` 与 `AgenticMessage` 两路径分行；
- v0.8 callback→Middleware / `AgentMiddleware` deprecated；
- v0.9 `WrapModel` 工具列表 checkpoint/resume 行为；
- 场景输出形态覆盖（多/并行 tool_calls、乱序/跳号 Index、args 累计/增量/畸形、unknown tool、MaxIterations、interrupt、断流）；
- live 验证日期/owner/触发节奏字段（live 未跑时按 known limitation 标注，不冒充已验证）。

## 6. 切换/回滚核对

- 部署：排空 AI pod → 整版本原子切换到 v0.9.x/runtime 版本；不在新旧 pod 间假设状态互读。
- 在途：active turn/lease 断流披露；未 claim `ai:action`/`draft_cart` 保持；usage/预算/feedback/preferences 保持；HITL checkpoint 格式不兼容时 fail-closed 重出草案并披露；session history 兼容则跨切，否则一次性作废并披露；RAG alias/pointer 不改。
- 回滚：整版本回退（旧镜像+旧代码）；披露 v2 已写键不可读的后果；执行/模拟回退演练并留证据（无法执行则记 N/A+理由）。
- 记录位置：Release record / PR / `.tmp/review/<change_id>/`；不提交 evidence 文件。

## 7. 治理核对（阶段 1 交付物）

- ADR-0001（重做授权）、ADR-0002（SPEC-0039/ADR-0056 supersede §7a）、ADR-0003（Phase 10 证据门改写）；
- SPEC-0007 §4.1/§9 更新、SPEC-0039/ADR-0056 指针/状态、specs/README canonical inventory（`ai-runtime` v0 = SPEC-0040）、gin 侧索引/roadmap/open-work；
- `docs/open-work.md` known-gaps 一次快照（阶段 1 继承：SPEC-0009 #1/#2/#3、SPEC-0007 #4、SPEC-0006 #1/#3；其余顺延对应阶段）；
- human Spec/ADR 批准、独立审查/合规记录（不把 AI 自审当批准）。
