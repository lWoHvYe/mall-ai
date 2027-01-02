# Implementation Plan: 入口分发 + 域子 Agent（AI-AGENT-SPLIT-01）

**Branch**: `0046-agent-split` | **Date**: 2027-01-02 | **Spec**: [spec.md](./spec.md)

**Note**: Q1–Q6 已由 human 全部裁决（B/A/A/A/A/A+重路由），本 plan 不携带开放项；框架事实引用 START.md 编号（源码实证）。

## Summary

把单 entry 全工具形态切分为 **entry（路由+知识面）+ 四个域子 Agent**（product / order_aftersales / marketing / ops），子 agent 经 `adk.NewAgentTool` 挂为工具（Q1=B）；子事件经 `ToolsConfig.EmitInternalEvents` 直通外发，v2 事件在 runtime→services 中性链上补 **可选 agent 归因**（Q2=A，C-B additive minor）；usage 保持每 turn 单事件聚合（Q3=A）；campaign 草案工具下沉 marketing、HITL 审核链留 entry（Q4=A）；FR-012 语义零改动仅加跨子复验（Q5=A）；子失败=工具级错误回 entry，错域**自动重路由 N=1**，每 agent wall-clock/MaxIterations + 整 turn 总预算硬上界，**单开关回退=0045 直连形态**（Q6=A+重路由）。出口门=0045 冻结件原样引用。

## Technical Context

**Language/Version**: Go 1.27.5（dev-env 单入口）
**Primary Dependencies**: eino v0.9.24（`adk.NewAgentTool`/`EmitInternalEvents`/`AgentEvent.AgentName`/CompositeInterrupt——全部 START.md 源码实证项，AI-7 零新增栈）
**Storage**: 无新存储；既有 `ai:*` 键面不动（0045 RUNBOOK 契约沿用）
**Testing**: 红先行；conformance（含跨子边界 sink/interrupt/交错时序新用例族）；真 Redis seam ×2 + race；真栈 eval 门（冻结件容差）；哨兵覆盖**每个 agent 构造点**（§10.27/G5）
**Target Platform**: mall-ai gRPC/SSE 服务（UAT 形态）
**Project Type**: web-service 单仓
**Performance Goals**: 直通时延门（阶段 2 Q1 口径）不回退；token 放大中位 ≤1.5×/p95 ≤2.5×（vs 0045 冻结基线）；错域率判定=plan/data-model 定义
**Constraints**: C-A diff 恒空；C-B 仅 additive `agent` 可选字段（旧 consumer 忽略）；写边界/HITL 不变量跨子原样（AC-AIH-04..10、AI-TA-05/08、FR-005/012）；单开关回退面与 0045 行为等价（双 digest 同族锚）
**Scale/Scope**: runtime（agent 构造/runner 映射/中性 contract 字段）+ services（域装配/路由指令/归因事件发射/回退开关）+ C-B 文档面 + eval/矩阵

## Constitution Check

*GATE：pre-research pass；post-design recheck。*

| Principle | Gate | 说明 |
|---|---|---|
| AI-1 失败安全 | PASS | 子失败=工具级错误+entry 兜底（Q6），错误分类映射不吞终态；预算/上界 fail-closed |
| AI-2 写边界 | PASS | 工具下沉≠写权限扩大；策略表/allowlist 每 agent 独立挂载复验（FR-001 哨兵）；Start/Check/Resume 面不动（Q4） |
| AI-3 身份/权威服务端 | PASS | subject/turn/audit 经 ctx 值通道注入，子 agent 工具无法从模型参数取得身份（既有面 + 跨边界用例） |
| AI-4 兼容/回滚 | PASS | C-B additive；单开关回退=0045 形态（US5#2 等价锚）；无状态悬崖 |
| AI-5 状态悬崖纪律 | N/A+理由 | 无键面/数据形态变更（事件字段 additive 不构成存储换代） |
| AI-6 契约修订发布 | PASS | C-B minor tag（若动）本会话自携 BINDING 登记；gin 零必须改动声明 |
| AI-7 依赖纪律 | PASS | 全用既有导出（START 事实），零新增模块 |
| AI-8 行为证据 | PASS | 出口=冻结件 + 错域率实测 + 矩阵行（实际面措辞纪律沿用） |

**Gate**: 通过。Post-design 复查见文末。

## Project Structure

### Documentation (this feature)

```text
specs/0046-agent-split/
├── plan.md
├── research.md          # 域-工具映射底图、sink 跨边界机制、归因通道、重路由状态机、token 预算测算、回退等价锚
├── data-model.md        # agent 拓扑实体、事件归因字段、重路由状态、错域率定义
├── quickstart.md        # 验证指南（conformance 新族 + 真栈 eval 门 + 回退开关双跑）
├── contracts/cb-agent-attribution.md   # C-B minor 形状（可选 agent 字段 + 场景义务）
└── tasks.md             # /speckit-tasks 产物
```

### Source Code (repository root)

```text
internal/ai/runtime/
├── agent_split.go        # 新增：域 AgentTool 构造（每个子 agent 经 buildChatModelAgent 单点，护栏链含哨兵断言）
├── adk_agent.go          # 改：streamEino 映射透传 event.AgentName（中性契约字段，不泄 eino 类型）
├── contract/message.go   # 改：neutral Message 增可选 Agent 字段（内部词汇，非 C-A）
└── handlers_guardrails.go# 复用：每 agent 挂载同源链（构造点在 agent_split.go）

internal/services/ai/
├── domain_agents.go      # 新增：域→工具映射 + entry 路由指令（含重路由 N=1 语义）+ 单开关装配
├── agent.go / provider_config.go   # services 侧 Config 增 AgentSplit 开关（默认 off=0045 形态，出口验收后再议默认）
├── event_payload.go      # 改：v2 payload 补 agent 归因（emit 时从 contract.Message.Agent 取）
└── service.go            # usage 聚合点核对（多源 usage 帧折叠为单事件；Q3）

contracts/ai/cb/          # events.schema.json 可选 agent 字段 + wire-mapping 行 + 场景（additive）
specs/0040-ai-runtime-v2/matrix.md  # AgentAsTool 事件/sink 跨边界 capability 行
```

**Test placement**: 红先行用例=`internal/ai/runtime/agent_split_test.go`（新）+ `internal/services/ai/domain_split_e2e_test.go`（真 Redis）+ 既有 v2/CDC 族扩展。

## Decisions（详 research.md）

1. **D-1 域映射底图**：product={search_products,get_product}；order_aftersales={list_my_orders,get_my_order,list_my_after_sales,get_my_after_sale,draft_cart}；marketing={preview_campaign,draft_campaign}（+admin 面按 surface 表）；ops={sales_summary,refund_summary,low_stock}；entry 保留 {search_policy,search_knowledge}（Q1=B，知识面按 spec 裁决行）。
2. **D-2 归因通道**：runtime 映射层读 `event.AgentName` → 中性 `Message.Agent`（可选）→ services 事件 payload `agent` 字段；子事件与父事件同通道排序天然保持（框架 generator 转发）。
3. **D-3 usage 聚合**：services 在 turn 收尾折叠所有源（entry+子+重路由）usage 帧为**单条** usage 事件（Q3=A）；预算扣减点不变（turn 结束真实总量）。
4. **D-4 重路由状态机**：entry 侧工具级错误分类（错域=deny/空结果特征码）→ 至多 1 次跨域重投（同一 sink/ctx 值通道）；再失败→拒答话术（不 error 终态）。判定与计数入指标（misroute_total{from,to}）。
5. **D-5 硬上界**：每 agent MaxIterations≤8 + wall-clock 45s（子）/ entry 总 90s（=45×2 重路由最坏路径，≤kratos 120s 服务器超时）——**数值单源=data-model §1 + T002 常量**，本行仅指针（MN-4 修正自指矛盾）；子超时以工具错误回 entry。
6. **D-6 回退开关**：`AI_AGENT_SPLIT=false`（默认 false 上线，出口验收后经 human 翻默认）→ 构造 0045 单体形态；等价锚=既有双 digest + 新 split 形态的等价事件序列比对测试（同一脚本模型双跑）。
7. **D-7 C-B minor**：`agent` 可选枚举字段（entry|product|order_aftersales|marketing|ops|router? 无 router——子工具调用归因域）；envelope 结构不动；场景新增（split 事件序 + 旧 consumer 忽略复验）；tag v1.4.0 自携。
8. **D-8 错域率**：定义=（触发重路由或最终拒答的 eval 题数）/总题数，于冻结数据集复跑实测；阈值 plan 定（拟 ≤6.7%＝15 例集内 ≤1 例触发重路由且 0 例因此答错）；入矩阵/Release record。

## Risk & Rollback

- **风险**：token 放大越门（首要，Q1=B 的直接代价）→ D-6 开关即时回退；子链错误语义误伤终态 → 用例族覆盖；框架升级改变 agent-tool 事件语义 → START 事实锚 + 季度复验行。
- **回滚**：开关置 false = 0045 形态（已等价锚定）；无数据迁移。

## Post-design Constitution re-check

全 gate 维持；D-2/D-3 不触 C-A；D-7 additive；D-6 回退面本身即 AI-4 证据。无 NEEDS CLARIFICATION 残留。
