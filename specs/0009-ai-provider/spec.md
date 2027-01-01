---
id: SPEC-0009
title: ai-provider
status: approved           # backfill baseline；人类 2026-12-03 批准
version: 1.1.0
updated_at: 2027-01-01
owner: lead
change_id: AI-BACKFILL-01
approved_by: human
approved_at: 2026-12-03
domain: ai
backfill: true
adr: [0022]
---

# SPEC-0009 — ai-provider（as-is module contract，backfilled）

> 人类 2026-12-03 批准为 backfill baseline；不是 Release PASS。AC 台账已按 ADR-0055 清理；known gaps 仍开放。

## 1. 目标/非目标

**目标**：定义 AI provider 选择、breaker、limiter、usage 的当前契约；作为后续 AI change 的基线。

**非目标**：不定义 chat 编排/工具/HITL/RAG 索引；不定义 quality/policy/preferences/feedback（见 SPEC-0011）；不定义模型训练/质量。

## 2. 边界/角色

- provider：mock/deepseek adapter；配置校验；模型创建。
- breaker：失败阈值/冷却/成功复位。
- limiter：per-user rate window。
- usage：per-user/global token/cost。
- 不负责：chat 编排、工具/HITL、RAG 索引、quality/policy/preferences/feedback。

## 3. 关键行为

### 3.1 Provider

- `mock` -> mock model（无网络，工具循环）。
- `deepseek`：API key 必填；base URL 默认 `https://api.deepseek.com`；max tokens/timeout 可配。
- unsupported -> error；缺 key -> error。
- 默认 mock 由 runtime 内嵌场景文件驱动（无网络，SPEC-0041 Q5；v1.1.0 起替代旧"调一次 tool 并用 tool 结果回答"单形态）：覆盖无工具直答、单轮工具环（与 v1 golden 行为等价可映射）、并行 ≥2 tool_calls 按 Index 归并三类形态；同场景同输入确定性；C-A RPC 语义与错误分类不变。

### 3.2 Breaker/Limiter/Usage

- breaker：连续失败达阈值 open；cooldown 后 half-open；success reset；open 时 chat Unavailable。
- limiter：per-user `ai:rl:<uid>` INCR+EXPIRE；超限拒绝；Redis nil -> noop；Redis error fail-closed。
- usage：UTC 日 key；tokens/cost；48h TTL；per-user/global；失败只 warn（chat）。

## 4. 验收标准（AC）

| AC | 验收标准 |
|---|---|
| AC-AIP-01 | provider mock/deepseek；缺 key/unsupported 失败；base URL/maxTokens/timeout |
| AC-AIP-02 | mock model tool-call/answer |
| AC-AIP-03 | breaker threshold/cooldown/success |
| AC-AIP-04 | limiter per-user/window；Redis nil noop；Redis error fail-closed |
| AC-AIP-05 | usage per-user/global；日 key/48h TTL |
| AC-AIP-06 | provider/limits/usage 失败不影响 chat/主链路 |
| AC-AIP-07 | 默认 mock 场景文件驱动（无网络）：无工具直答/单轮工具环/并行 ≥2 Index 归并三形态覆盖；同场景确定序列；draft_cart/HITL 载荷 schema 不变；UAT 执行形态随默认剧本切换（影响声明见 SPEC-0041 Release record） |

### 4.1 AC supersession history

| 被替代 AC | superseded_by | release |
|---|---|---|
| AC-AIP-02 | AC-AIP-07 | AI-STREAM-V2-01-R1 |

`AC-AIP-02` 的"调一次 tool 并用 tool 结果回答"由 `AC-AIP-07` 替代（旧形态是新剧本 (b) 类的子集）；默认 mock 替换经 SPEC-0041 Q5 human 裁决（2027-01-01），属行为 AC 变更（提案 §8 行 3），UAT 执行形态影响在 SPEC-0041 Release record 声明。旧原文保留在上表。

## 5. 状态所有权

| 数据 | 唯一写入方 | 说明 |
|---|---|---|
| provider config | ai-provider | 进程配置 |
| breaker | ai-provider | in-process |
| rate limit `ai:rl:*` | ai-provider | Redis window |
| usage `ai:usage:*` | ai-provider | 日 key/48h |

## 6. 接口/事件/错误

- Go：`newChatModel`、`newCircuitBreaker`、`newLimiter`、`newUsageStore`。
- 错误：Invalid/Unavailable/Internal；provider unsupported/missing key。
- 依赖：DeepSeek/mock、Redis。

## 7. 异常/恢复

- deepseek 缺 key/unsupported：启动/构建失败；不静默 mock。
- breaker open：chat Unavailable；cooldown 后探测。
- limiter/usage Redis error：chat fail-closed；不影响主链路。
- usage 失败只 warn；不阻断已交付答案。

## 8. 兼容/回滚

- provider/model 配置变化需重启；promptVersion 记录。
- usage key/保留期是运维契约；变化需迁移。
- breaker/limit 默认值可配置；调整不改变接口。

## 9. Known gaps

无仍未关闭的 known gap。原 #1（limiter 仅 noop/Redis window 无直接测试）、#2（usage 测试依赖 Redis）、#3（失败隔离无故障注入）均已在 Release `AI-RUNTIME-V2-01-R1` 关闭；证据为 Redis 限流窗口/fail-closed、真实 Redis usage per-user/global、服务故障注入与 gin BFF 回归（本地/非 live，不宣称 live provider 已验证）。

## 10. ADR

- [ADR-0022](../../docs/adr/gin/0022-ai-provider-runtime.md)：provider/breaker/limiter/usage。
- quality/policy/preferences/feedback 见 SPEC-0011/ADR-0024；多 provider 路由需新 ADR。

## 11. Backfill

- 来源：`internal/services/ai/{provider,breaker,limiter,usage}.go`、`provider_test.go`/`breaker_test.go`/`usage_test.go`。
- 置信度：中高；AC-AIP-04/06 未验证。
