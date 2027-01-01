# Implementation Plan: Guardrails on Eino v0.9 Middleware（AI-GUARDRAILS-01）

**Branch**: `0044-guardrails-middleware`（起点 `origin/main@e5a9dc4`） | **Date**: 2027-01-01 | **Spec**: [spec.md](./spec.md)

**Note**: 原生 `/speckit-plan` 产物。输入=spec v0.2.0（Q1–Q6 全裁决）、pilot §10.26 B4 令、提案 D1/§12 破坏面 #1#2、Eino v0.9.24 源码实测（`adk/handler.go`：`ChatModelAgentMiddleware`=`TypedChatModelAgentMiddleware[*schema.Message]`，`BaseChatModelAgentMiddleware` 提供 no-op 内嵌基座；`ChatModelAgentConfig.Handlers []ChatModelAgentMiddleware`；`ToolContext{Name,CallID}`；`InvokableToolCallEndpoint`/`StreamableToolCallEndpoint`）。风险中高（安全入口）：PRE-REVIEW 无豁免 + CODE-REVIEW 硬门。单仓路由，无契约动作（C-A/C-B 零触，无 BINDING 变更）。

## Summary

在 runtime 边界内以 v0.9 推荐 `Handlers`（非 deprecated `Middlewares`）承载三类护栏：输入侧注入检测与数据框定（`BeforeModelRewriteState` 单点）、输出侧 PII/价格/承诺流式拦截（`WrapModel` 响应链，48-rune 尾窗）、动作前置确定性策略 gate（`WrapInvokableToolCall`/`WrapStreamableToolCall`，结构化 denied）；同时完成两项还债：`toolAwareModel` 迁入 `WrapModel` handler（等价门硬约束）、WrapModel 工具列表×checkpoint 继承面复验定稿；顺带关闭 open-work F1（summary 信任边界）。全部策略=代码内确定性纯函数；可观测=三 metric 点位+采样审计；eval 门槛按 Q6 定稿。

## Technical Context

**Language/Version**: Go（现基线）；Eino v0.9.24（既有 pin，零版本变更、零新增依赖——AI-7）。

**Extension surface（源码核verified）**：
- `adk.ChatModelAgentConfig.Handlers []ChatModelAgentMiddleware`（推荐面；`Middlewares` 已标 deprecated，本单一律不用）；
- hooks：`BeforeAgent`（instruction/tools 初配置）、`BeforeModelRewriteState`（state.Messages/ToolInfos 可改写且**持久化进 state**——框架标注的改消息推荐位）、`AfterModelRewriteState`、`AfterAgent`（仅成功终态）、`WrapInvokableToolCall`/`WrapStreamableToolCall`（+Enhanced 变体；`ToolContext` 携 Name/CallID）、`WrapModel`（流/生成改写，重试/failover/流加工为其推荐用途；**改消息/工具列表为不推荐用途**）；
- fail-fast 语义：任一 handler 返回 error 即中止并送入事件流——护栏拒绝**不走 error**（Q3=结构化 denied 走 endpoint 返回值），检测/拦截异常**不返回 error**（Q2=fail-open+告警）。

**Storage**: Redis 零新键、零改动（护栏无持久态；审计走日志+metric，不落原文）。

**Testing**: 红先行（规则纯函数表驱动全分支穷举）；handler 链集成经真 ADK（fakeendpoint 驱动，无凭据 §12-4 A）；eval 样本集 `deploy/eval/guardrails/`（注入 ≥90 三源变体 / 正常 ≥200 / PII·承诺 ≥120 含跨 delta；脱敏断言复用 `scripts/assert-fixture-redaction.sh` 模式）；等价门=conformance 全场景+golden 9 例+v2 事件时序+`MALL_AI_Q1_EXIT=1` 时延门（±10%）；真 Redis seam 同 head ×2 + race + `make verify`；矩阵行（Handlers 能力 + 还债 B 结论）。

**Constraints**: Eino 类型不出 `internal/ai/runtime`（D1）；策略/规则配置从 services 以中性词汇注入（新 handler 组装入口在 runtime）；不改 C-B 事件形状（delta 文本被过滤仍是 delta 字符串）；`deploy/eval/` 资产入库受 V.14 提交边界（脱敏断言先于入库）。

**Scale**: ~10 文件触面：`internal/ai/runtime/guardrails/`（新包：rules.go 纯函数集、policy.go 策略表、audit.go metric/log）、`internal/ai/runtime/`（handlers.go 组装 `ChatModelAgentMiddleware` 实现 + adk_agent.go 接 Handlers、tool_stream.go→并入 WrapModel 后退役或收编）、`internal/platform/metrics`（3 点位）、services 侧注入装配、`deploy/eval/guardrails/`+断言脚本、文档/矩阵。

## Constitution Check（复判）

| 条款 | 对齐 |
|---|---|
| AI-1 故障隔离 | 护栏是 AI 域内加固：fail-open 语义保证检测器故障不阻断回答；不触业务主链路 |
| AI-2 写边界 | 动作 gate 早于一切副作用，denied 不改 draft→confirm 链；写候选面叠规则是收紧非松动 |
| AI-3 身份/作用域 | 注入=不可信内容非指令的机制化落地；admin/storefront 策略面互不放大 |
| AI-5 状态与迁移 | 零新键零迁移（护栏无状态），无悬崖 |
| AI-6 契约版本 | 不触 C-A/C-B（内容过滤在 payload 文本层，形状不变） |
| AI-7 技术栈 | 零新增依赖（正则/NFKC 走 stdlib `golang.org/x/text` 若需——**先核查现有依赖树**，缺则改用手工归一化，禁引新栈，plan 定稿见 research R-3） |
| AI-8 矩阵/eval | Handlers 能力矩阵行（本地/fake 结论，非 live 宣称）+ 还债 B 复验行；eval 样本集与 conformance 分离（§5-4）；门槛数值化（Q6） |
| I.4 | 新族 `AI-GD-01..06` 为 change-packet AC，Release 合并回 SPEC-0006 canonical §9 映射，不作第二权威 |

**Result**: PASS。两处**显式门**：① 还债 A 的等价门是发布条件（Q4=a 停单回报路径写死）；② x/text 依赖核查（R-3）若触发"新依赖"则改手工归一化——不允许静默加栈。

## 设计后果（必须显式做，不得静默）

1. **单点唯一**：输入面检测只在 `BeforeModelRewriteState` 一处施加（含幂等标记防重复框定）；WrapToolCall 出口**不再**二次检测（防双实现违 FR-003）。检索回灌若未来不走 tool 面（如阶段 6 RAG 管线直注），该点仍覆盖（state 内统一扫）。
2. **输出面唯一链**：拦截在 `WrapModel` 响应流（Generate/Stream 双分支），位于 ADK 事件与 service 映射之前 → 事件/历史/usage 天然同源；done 前冲刷含 error/cancel 路径统一（防"终态未过滤"）。
3. **toolAwareModel 收编**：还债 A 后 `newToolAwareModel` 的语义由 guardrails 包内 `modelNormalizeHandler`（WrapModel）+ `outputGuardHandler`（WrapModel，链式）承载；`newAgentWithModel` 注入 seam 保留（conformance 依赖）；退役判据=等价门全绿，否则 Q4 停单回报。
4. **checkpoint 面复验**（还债 B）：用例设计在 research R-6；结论若"不继承"→ 本仓 handlers 的工具面控制一律走 `BeforeModelRewriteState.ToolInfos`（框架单一权威，不依赖包装层），矩阵行定稿；若揭示现 `draftReviewAgent` checkpoint 路径受影响 → 并入 Q4 回报位。

## Project Structure / Phases（B4 单线，无 root 控制面）

**A. 设计/门（本包）**
- A1 spec+clarify ✅（v0.2.0）→ A2 plan（本文）+ research + data-model + eval-corpus 契约 + quickstart + reviewer-owned `guardrails-review.md`（原样送审不代勾）→ tasks → analyze → **A3 PRE-REVIEW（独立上下文，硬门无豁免）** → A4 human 批准 SPEC（v≥0.2.0→approved）。
**B. 实现切片（批准后本分支连续驻留）**
- B1 红先行（规则纯函数表驱动 + handler 链集成红 + 等价门基线快照）。
- B2 guardrails 包（rules/policy/audit）→ handlers 组装（输入框定/输出尾窗/gate denied）→ metrics 3 点位 → 接线（adk_agent Handlers、config 中性开关）。
- B3 还债 A 迁移 + 等价门复跑（含 直通时延门（阶段 2 Q1 口径））；不可调和即停单回报（Q4）。
- B4 还债 B 复验 + 矩阵两行落位；F1 断言并轨。
- B5 回归全量（真 Redis seam ×2 同 head、race、`make verify`、eval 门槛报告）+ 文档（configuration/open-work F1 closed/README）。
**C. 出口（本会话自携治理回写，§10.26 教训）**
- CODE-REVIEW（独立上下文，硬门）→ human 批准合入 main + Release record → SPEC-0006 §9 映射合并（AI-GD 族）+ open-work F1 closed + pilot 阶段 3.5 出口行（治理仓由本会话提交，回写项之一）+ `.tmp` 清理（Release 后）。

## Tasks 前置清单（供 /speckit-tasks 展开）

红清单（核心 seam 先红）：规则纯函数（注入/PII/承诺/参数边界/summary 白名单全分支+非首项）、输入框定幂等（重复扫不叠框）、跨 delta 尾窗（48-rune 边界/终帧冲刷/error 路径冲刷）、fail-open 异常注入、gate denied（结构化返回+0 副作用+审计+1、越面负例）、handler 链顺序（归一化→框定→输出过滤互不踩踏）、等价门（conformance/golden 全绿对照快照）、还债 B 双形态 checkpoint 用例、eval 集跑通门槛断言、性能 ±10% 门。

## Risks & Fallbacks

| 风险 | 处置 |
|---|---|
| R1 WrapModel 与归一化/过滤链组合不可调和（Q4 触发） | 停单回报 human；等价快照与差异证据先行归档 |
| R2 注入规则误报吞业务正常文案 | 100%/≤2% 双向门槛在 eval 集上先调规则后调门（不自降门槛）；框定标注保留内容可用（Q1=a 天然低破坏） |
| R3 尾窗引入输出延迟感知 | 48 rune 上限+终帧冲刷有断言；时延门 ±10% 兜底 |
| R4 gate 误拒合法调用 | 策略表纯函数全穷举测试+denied 可改口（回合不毁）；上线初期审计采样观察 |
| R5 checkpoint 复验翻出阶段 4 依赖 | Q5 路径：open-work 记录，阶段 4 spec 承接，不扩本单 |
| R6 新依赖诱惑（x/text NFKC） | R-3 核查先行；缺则手写最小归一化（有限字符类），AI-7 红线 |

## ADR Plan

无新 ADR：Handlers 用法、双门还债均属提案 D1/§12 既定路线的执行面。若还债 B 结论与本仓 checkpoint 现状冲突需改行为契约 → 升级 human 并评估补记（Q4/Q5 路径覆盖）。
