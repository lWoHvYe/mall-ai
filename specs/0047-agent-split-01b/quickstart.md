# Quickstart: 验证 AI-AGENT-SPLIT-01B（错域修复·预路由）

> 环境口径沿用 0046：`export GOCACHE=$PWD/.tmp/gocache GOMODCACHE=$PWD/.tmp/modcache GOPATH=$PWD/.tmp/gopath GOTMPDIR=$PWD/.tmp/gotmp GOFLAGS=-mod=mod GOSUMDB=off GOPROXY=off TEST_REDIS_ADDR=127.0.0.1:6380`。
> `-run` 无匹配会静默 exit=0——一律核对 `--- PASS` 行数与用例数（0046 MJ-3 纪律沿用）。

## 0. 顺手账 §10.35①（已收口，回归位）

```bash
rm -rf .tmp/review/AI-GUARDRAILS-01
go test -count=1 ./internal/ai/runtime/ ./internal/services/ai/ >/dev/null
ls .tmp/review/            # 期望：无 AI-GUARDRAILS-01 再生
```

## 1. 表测/conformance（B1–B6、B9）

```bash
go test -count=1 ./internal/services/ai/ -run 'TestPrerouteJudgementSet|TestPrerouteLexiconCrossCheck|TestPrerouteOffParity0046' -v
go test -count=1 ./internal/ai/runtime/ -run 'TestPrerouteLockEnforcement|TestLockNoMatchReroute|TestLowconfParity0046|TestPreroutePanicFailOpen' -v
```
期望全 PASS（heldout ≥90% 断言在 judgement-set 测试内）。

## 2. 回归基座（0046 全族仍绿）

```bash
go test -count=1 ./internal/ai/runtime/... ./internal/services/ai/ ./internal/platform/...
```
含 S1–S9/钉名族/off 特征化（B7）；`MALL_AI_SPLIT_LATENCY=1 go test -count=1 -run TestSplitLatencyGate ./internal/ai/runtime/`。

## 3. 真栈重建与出口取证（B8，R-7 协议 ×3 轮）

```bash
# docker-config 重建（如缺）+ 栈起（0045 RUNBOOK + 0046 override；AI_AGENT_SPLIT=true 壳层插值）
export DOCKER_CONFIG=$PWD/.tmp/docker-config DOCKER_HOST=unix:///Users/lWoHvYe/.docker/run/docker.sock
mkdir -p .tmp/docker-config && printf '{\n  "cliPluginsExtraDirs": ["/Users/lWoHvYe/.docker/cli-plugins"]\n}\n' > .tmp/docker-config/config.json
# stack.env 按 secret/key.txt 重生（不入库不回显）；RAG 索引重建按需 FT.DROPINDEX+del ai_kb*+run --rm ai-rag-build
cd ../gin-kratos-gorm/deploy/compose
AI_AGENT_SPLIT=true docker compose -p mall -f infra.yml -f services.yml -f ../../../mall-ai/specs/0045-hitl-v2/stack/override-local.yml up -d --build ai
cd ../../../mall-ai
# 每轮：ai-eval -repeat 2（逐题 misroute+preroute 计数差仪表）+ rag + pref（B3 唯一口径见 eval-freeze B3 行）+ 计数快照；OFF/ON 同轮对照跑 split_amplify.py
go run ./cmd/ai-eval -repeat 2
curl -s http://127.0.0.1:9111/metrics | grep -E "^mall_ai_agent_(misroute|preroute)"
python3 scripts/split_amplify.py .tmp/review/AI-AGENT-SPLIT-01B/EVAL-OFF*.txt .tmp/review/AI-AGENT-SPLIT-01B/EVAL-ON*.txt
```
判定：三轮全部 F-1 双门 PASS ∧ F-2 无回退（每轮 exit 码与数值入 EVAL-GATE.md）。G2b：预路由参数迭代两轮假设不达即停，转 R-6 D 备选（Q2 已授权）并如实呈报。

## 4. 门后呈报（human 门材料）

`EVAL-GATE.md`（三轮表 + preroute/misroute 三态分布）+ `FINAL-HEAD.txt` 电池 + G5 台账 + （若达标）"默认翻正 + v1.4.0 载体"选项页——判据本身不得重开（§10.36）。
