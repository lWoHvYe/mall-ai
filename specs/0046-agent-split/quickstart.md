# Quickstart: AI-AGENT-SPLIT-01 验证指南

## 前置

```bash
source scripts/dev-env.sh
export TEST_REDIS_ADDR=127.0.0.1:6380            # 既有容器纪律（唯一键、只删己键）
# 真栈复跑（出口 eval 门）：按 0045 specs/0045-hitl-v2/stack/RUNBOOK.md 起栈
#   —— 含 DOCKER_CONFIG 免提权、compose≥v2.24、9100=HTTP、seed/索引义务，勿再继承历史端口口径（live G2a）
```

## 1. 单元/conformance（红→绿链在 tasks）

```bash
go test -count=1 ./internal/ai/runtime/ -run 'TestDomainFromAgentName|TestSplitAttribution|TestMisrouteRerouteOnce|TestNoRerouteWhenDraftEmitted|TestSubWallClockFallbackDone|TestSubBoundsEnforced|TestFallbackArmErrorContained' -v
go test -count=1 ./internal/services/ai/ -run 'TestDomainToolSurfaceMap|TestDomainSplitAttributionEvents|TestSplitDraftCrossBoundary|TestSplitConcurrentDoubleDraftFails|TestSplitChildIdentityDeny|TestSplitUsageAggregation|TestSplitHintSuppression|TestAttributionPayloadHardening' -v
```
期望全 PASS。覆盖面 = data-model S1–S9 校验矩阵。
**纪律（MJ-3 教训）**：`-run` 无匹配时 go test 静默 exit=0——核对 `--- PASS` 行数与用例数一致，勿只信 rc。

## 2. 每个 agent 构造点哨兵（§10.27/G5 纪律）

```bash
go test -count=1 ./internal/services/ai/ -run 'TestDomainAssemblySentinel' -v
```
期望：entry + 4 域全部经产品装配构造、护栏链挂载存在（挂载探针）+ `guardrailHandlers` 唯一调用点结构断言在码。

## 3. 回退开关等价锚（R-7/S8）

```bash
go test -count=1 ./internal/services/ai/ -run 'TestSplitOffEquivalence' -v    # 轨①：off 态特征化（对 0045 事件形态）
go test -count=1 ./internal/services/ai/ -run 'TestSplitVisibleParity' -v      # 轨②：on vs off 用户可见不变量（五元组，声明式增益注明）
```

## 4. 出口 eval 门（冻结件原样引用，0045 contracts/eval-freeze.md）

```bash
# AI_AGENT_SPLIT 是**服务端**开关——在 0045 stack override 的 ai.environment 块加
# `AI_AGENT_SPLIT: "true"`（compose up 无 -e 内联旗标，MJ-2 修正），再 up -d ai：
# export DOCKER_CONFIG=…/.tmp/docker-config DOCKER_HOST=unix://~/.docker/run/docker.sock
docker compose -p mall -f infra.yml -f services.yml -f ../../../mall-ai/specs/0045-hitl-v2/stack/override-local.yml up -d ai
AI_EVAL_USER_URL=http://127.0.0.1:18080 AI_EVAL_ADMIN_URL=http://127.0.0.1:18081 \
AI_EVAL_REDIS_ADDR=127.0.0.1:16379 go run ./cmd/ai-eval -repeat 2
go run ./cmd/ai-rag-eval -cases deploy/eval/rag-cases.yaml
go run ./cmd/ai-pref-eval
```
判定：ai-eval ≥80% 且结构组零容忍；rag hit@5 ≥80%；pref ≥3/5；token 放大（on/off usage 聚合比）中位 ≤1.5×、p95 ≤2.5×；错域率按 D-8 实测记录。

## 5. 回归与两闸纪律

```bash
make verify                     # 含 0044/0045 全部 gate，不回退
go test -count=1 ./internal/services/ai/         # ×2 同最终 head
go test -count=1 -race ./internal/ai/runtime/... ./internal/services/ai/
git diff origin/main..HEAD -- contracts/ai/api contracts/ai/proto   # C-A 必须为空
```

## 6. 留账核对（出口前逐项）

- gin brief（BFF 超时 + UI 竞态）状态=已落地或显式续账（G5 入账规则）；
- C-B tag `contracts/ai/v1.4.0` + BINDING；`AI_AGENT_SPLIT` 默认值翻正需 human 另批；
- Release record 含 on/off 实测数据与矩阵行（禁越实措辞）。
