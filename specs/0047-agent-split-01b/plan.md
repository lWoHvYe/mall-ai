# Implementation Plan: 错域修复·确定性预路由（AI-AGENT-SPLIT-01B）

**Branch**: `0047-agent-split-01b` | **Date**: 2027-01-02 | **Spec**: [spec.md](./spec.md)

**Note**: This template is filled in by the `/speckit-plan` command; its definition describes the execution workflow.

## Summary

在 0046 opt-in 拓扑上新增**确定性预路由层**（spec Q1=E）：services 侧纯函数分类器（域词表单源，题面→{域|低置信}）+ 运行时 turn 锁执行（越权伪工具调用在工具层拒绝并纠偏）+ entry 指令注入（首跳提示）。既有"模型自选 + 单跳重路由"完整保留为低置信兜底与安全网；0046 全部等价/安全锚不动。目标=F-1 双门达标（错域率≤6.7% ∧ 放大 med≤1.5×/p95≤2.5×）与 SC-002 标注判据集 ≥90%。不达标（G2b 两轮）触发已授权的 D 模型面复测（Q2）。

## Technical Context

<!--
  ACTION REQUIRED: Replace the content in this section with the technical details
  for the project. The structure here is presented in advisory capacity to guide
  the iteration process.
-->

**Language/Version**: Go 1.27（本仓单源 dev-env 口径不变）

**Primary Dependencies**: cloudwego/eino v0.9.24（沿用，不升级）、go-redis、既有 platform/config+metrics；零新依赖（分类器纯标准库）

**Storage**: 判据集=入库文件 `deploy/eval/domain-route-cases.yaml`（长期资产，AGENTS §7）；运行时零新键面（turn 锁=ctx 值，同 0046 draftSink 通道）

**Testing**: go test 表测/流测 + 真栈三轮 eval 门（quickstart 口径同 0046）+ `-race`/seam×2

**Target Platform**: ai 服务容器（compose 真栈，本机可复现口径）

**Project Type**: web-service（既有单仓布局，零新目录树）

**Performance Goals**: 分类器 O(题面长度) 纯内存 <1ms/turn；直通时延门沿用（TTFB 不劣于 0046 ON 实测）

**Constraints**: F-1/F-2 冻结双门；off 态字节级等价不可触（S8①）；AI-2/AI-3 授权与观测纪律；G2b 两轮即停；判据表与域描述/桶表对账断言防漂移（G3）

**Scale/Scope**: 单文件级新面（services `preroute.go` + runtime 锁执行小改）+ 判据集 + 测试族；不改 C-A/C-B/审核链/策略表

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| 原则 | 判定 | 说明 |
|---|---|---|
| AI-1 中性面 | PASS | 分类器/锁全在 services/runtime 内部，contract API 零扩展 |
| AI-2 授权面单源 | PASS | 策略表仍是唯一授权权威；turn 锁是**路由**约束非授权约束，越锁调用→工具级拒+纠偏，跨面域不可达性由 0046 双表保证不动 |
| AI-3 身份/观测 | PASS | 归因仍观测面；锁决策不吃归因；身份注入路径零触碰 |
| AI-4 HITL 边界 | PASS | 审核链/草案面不动（S6 守卫正交复用） |
| AI-8 eval 证据 | PASS(承重) | 本单核心=eval/判据集证据链：标注集入库、三轮真栈、放大 usage 事件级；防拟合协议（R-8）随单 |
| 宪法其余 | PASS | 无新键面/无迁移/无契约 diff |

## Project Structure

### Documentation (this feature)

```text
specs/0047-agent-split-01b/
├── plan.md / research.md / data-model.md / quickstart.md
├── contracts/cb-preroute-observation.md   # 仓内接口契约（非 C-B：观测/判据形状）
├── checklists/{requirements.md,split-review.md}
└── tasks.md             # /speckit-tasks 产物
```

### Source Code (repository root)

```text
internal/services/ai/
├── preroute.go                  # NEW: 分类器纯函数 + 域词表（单源）+ turn 锁 ctx 注入（装配层注入，无新 agent 类型）
├── domain_agents.go             # entry 指令注入预路由提示；装配挂载 preroute
├── domain_split_test.go         # +预路由/锁/三态计数用例族
├── preroute_table_test.go       # NEW: 判据集表测（≥30 题面，含 eval 外变体）
└── guardrails_flow_test.go      # §10.35① 已收口（scratch→t.TempDir）

internal/ai/runtime/
├── agent_split.go               # boundedTool turn-lock 执行臂（锁定期望域外调用=工具级拒绝+纠偏文案）
└── agent_split_test.go          # 锁执行红→绿用例

internal/platform/
├── config/config.go             # AI_PREROUTE 开关（默认 on∈split-on 内；关=0046 原形）—— 数值单源注记
└── metrics/metrics.go           # mall_ai_agent_preroute_total{outcome=hit\|lowconf\|rescued\|off}（新计数器，不改既有 label 集）

deploy/eval/domain-route-cases.yaml   # NEW 长期资产：标注判据集（题目+surface+期望域）
scripts/                            # split_amplify.py 复用（零改）
```

**Structure Decision**: 全部落既有包（services 拥有路由决策数据，runtime 拥有执行点），零新目录；判据集与 rag-cases.yaml 同目录同待遇。

## Decisions（详 research.md）

| # | 决定 | 锚 |
|---|---|---|
| D-1 | 机制=E：确定性预路由为主，两轮不达转 D 复测（Q1/Q2 human 裁决） | R-1/R-2 |
| D-2 | 分类器=纯函数表判（关键词/正则 + 知识面负例表 + 混合冲突→低置信），零模型调用零嵌入 | R-1 |
| D-3 | 词表单源=新增唯一表 `domainLexicon`，对账断言绑定 data-model 域描述/桶表（漂移即红） | R-3 |
| D-4 | 执行三层：指令注入（引导）→ turn 锁（工具层拒越锁，防不服从）→ 0046 重路由网保留（低置信/救回兜底） | R-4 |
| D-5 | 三态观测：hit/lowconf/rescued 新计数器 `mall_ai_agent_preroute_total{outcome}`；misroute 原样 | R-5 |
| D-6 | 开关：`AI_AGENT_SPLIT` 内默认启用预路由，另设 `AI_PREROUTE=off` 逃生（=0046 ON 原形，双门数字仍可对照） | R-2 |
| D-7 | 判据集入库 + 防拟合协议（构建方法/来源分层记录在集头部注释） | R-8 |

## Risk & Rollback

- **拟合风险（主）**：词表照题写=0046 round-2 复辙。缓解：R-8 分层构建法 + 判据集 held-out 变体 + PRE-REVIEW 专审词条来源。
- **不服从/误锁**：锁定期模型仍可能绕（已用工具层拒兜底）；误锁知识面题→US3#4 fail-open（低置信即解锁）。
- **放大反升**：锁拒绝消息注入额外帧 → 测量义务 R-5（rescued 率进表，门不过照样如实）。
- **回退面**：`AI_PREROUTE=off`（=0046 ON 形态）与 `AI_AGENT_SPLIT=false`（默认）两级，均锚测试；本单不碰默认值。

## Post-design Constitution re-check

Phase 1 工件（research/data-model/contracts/quickstart）落定后逐项复核上表：结论维持全 PASS——新增面均为观测/路由数据，授权与契约面零触碰（判定记录随 analyze 工件）。

## Complexity Tracking

> 无宪法违规需豁免（表空置）。


> **Fill ONLY if Constitution Check has violations that must be justified**

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| [e.g., 4th project] | [current need] | [why 3 projects insufficient] |
| [e.g., Repository pattern] | [specific problem] | [why direct DB access insufficient] |

### 追记（PRE-REVIEW round-1 MJ-2）
- 注入载体定案：`ChatModelAgentMiddleware.BeforeAgent` per-run 改 Instruction（eino 815–825 实证）；构造期通道作废。
- 越锁纠偏上限 **n=2/turn**（第三次解锁 fail-open）——D-4 数值入 plan（"数值 plan 定死"纪律补账）。
