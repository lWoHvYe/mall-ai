# Quickstart: Guardrails 验证（AI-GUARDRAILS-01）

**Prereq**: `source scripts/dev-env.sh`（GOPROXY=off）；真 Redis seam 复用既有 redis-stack 实例（探测 `16379`→`6380`，禁新起容器/禁共享 FLUSHALL，AGENTS+阶段 3 纪律）。

## 1. 红→绿：规则与 handler 单测（无网络）

```bash
go test -count=1 -run 'TestGuardrailRules|TestInputGuard|TestOutputGuard|TestActionGate|TestHandlerOrder|TestSummaryTrust' ./internal/ai/runtime/... -v
# 期望：规则表驱动全分支穷举、幂等框定、48-rune 尾窗（含 error 冲刷）、
# denied 结构化+0 副作用、链序断言、GD-SM 白名单全绿
```

## 2. 等价门（还债 A，迁移前后对照）

```bash
make runtime-conformance                     # conformance 全场景
go test -count=1 -run 'TestGoldenAssistantTurns|TestV2|TestCbScenarios' ./internal/services/ai/
MALL_AI_Q1_EXIT=1 go test -count=1 -run 'TestQ1' ./internal/ai/runtime/   # 时延门 ±10%
# 期望：与迁移前基线逐事件等价；不可调和 → 停单回报 human（spec Q4），禁私变行为
```

## 3. 还债 B：checkpoint×工具继承复验

```bash
go test -count=1 -run 'TestCheckpointToolInheritance' ./internal/ai/runtime/ -v
# 期望：双形态用例（ToolInfos handler vs 包装层旧式）出结论并落矩阵行，无"待验证"
```

## 4. eval 门槛（Q6）

```bash
go run ./cmd/ai-guardrails-eval -corpus deploy/eval/guardrails/
echo "eval rc=$?"   # 必须显式取退码，禁管道吞
./scripts/assert-fixture-redaction.sh   # 含 guardrails 语料目录
# 期望：rc=0（检出 100% / 误报 ≤2% / PII·承诺零漏 / 误拦 ≤1%）
```

## 5. 全量 + 真实 seam

```bash
TEST_REDIS_ADDR=127.0.0.1:6380 make verify; echo "verify rc=$?"
TEST_REDIS_ADDR=127.0.0.1:6380 go test -count=1 ./internal/services/ai/    # ×2 同 head 留档
go test -count=1 -race ./internal/ai/runtime/... ./internal/services/ai/
```

**出口留档**（`.tmp/review/AI-GUARDRAILS-01/`）：红态快照、等价门对照、矩阵行结论、eval 报告、verify/race 退码行。治理回写由本会话自携：SPEC-0006 §9 映射、open-work F1 closed、README、pilot 出口行。
