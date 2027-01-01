# Quickstart: AI-HITL-V2-01 验证指南

## 前置

```bash
source scripts/dev-env.sh            # Go 缓存族/GOPROXY=off 等单入口
# 真 Redis：复用既有容器（勿新建、勿 FLUSHALL、唯一 uid、只删己键）
export TEST_REDIS_ADDR=127.0.0.1:6380
```

## 1. 单测族（红先行已随实现转绿）

```bash
go test -count=1 ./internal/ai/runtime/ -run 'TestReviewFlow'
go test -count=1 ./internal/services/ai/ -run 'TestHitlV2'
```

期望：全 PASS。覆盖面 = data-model 对抗矩阵 V1–V12、抑制面四断言、fail-closed 边界表。

## 2. 装配哨兵（§10.27 规则，FR-008）

```bash
go test -count=1 ./internal/services/ai/ -run 'TestReviewAssemblySentinel' -v
```

期望 PASS 且日志显示审核运行经 `buildReviewFlow`→`runtime.NewReviewFlow`→`buildChatModelAgent` 单点挂载（护栏链=4，不双挂）。

## 3. UAT HITL E2E 三负例（真 Redis，提案 §8 行 4 义务）

```bash
go test -count=1 ./internal/services/ai/ -run 'TestHitlV2E2E_SaveFailure|TestHitlV2E2E_ResumeStoreFailure|TestHitlV2DuplicateConfirmConvergence|TestHitlV2AbortSemantics|TestHitlV2AbortRetryInputSameShape' -v
```

期望：保存失败→无 INTERRUPTED 假象；重复确认→CAS 收敛；Abort 后 Resume→拒绝（AC-AIH-09/10）。

## 4. 回归不放宽

```bash
go test -count=1 ./internal/services/ai/ -run 'TestTurnAction|TestHITL|TestCampaignDraft'      # AI-TA-05/08/12 族 + 既有 HITL 迁移面
MALL_AI_GUARD_VERIFY=1 go test -count=1 -run 'TestEquivalenceBaselineSnapshot|TestGuardGoldenBaseline' ./internal/ai/runtime/ ./internal/services/ai/
make verify    # 含 0044 eval 门，不回退
```

## 5. 双跑 + race（同最终 head）

```bash
go test -count=1 ./internal/services/ai/                     # ×2
go test -count=1 -race ./internal/ai/runtime/... ./internal/services/ai/
```

## 6. 契约门

```bash
git diff origin/main -- contracts/ai/api contracts/ai/proto   # 必须为空（C-A 零改动）
make api-check && make runtime-conformance
git tag -l 'contracts/ai/v1.3.0'                              # v1.3.0 tag 落地后（本仓打 tag 推送；消费端 guard=gin 仓 scripts/check-contracts-ai.sh，非本仓路径）
ls contracts/ai/cb/review/                                      # 载体工件存在性（schema+yaml）
go test -count=1 ./internal/services/ai/ -run 'TestHitlV2ReviewScenarioReplay'   # 场景重放门
```

## 7. 手工冒烟（本地，非 live provider）

fakeendpoint 起一个 admin 脚本（draft → Start → interrupt → Check → Resume），断言 `ai:hitl:meta:*` 状态轨迹 INTERRUPTED→CONFIRMING→SAVED 且聊天键面无新事件写入。
