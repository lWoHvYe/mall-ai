# Implementation Plan: AI Runtime v2 阶段 2：真流式与事件协议 v2

**Branch**: `0041-ai-stream-v2` | **Date**: 2027-01-01 | **Spec**: [spec.md](./spec.md)

**Note**: 原生 `/speckit-plan` 产物。设计输入=提案 rev 0.5（§4-D2/C2/C4、§5、§6 行 2、§8 行 1/3/6、§11）、SPEC-0040 Release 基座、clarify Q1–Q6（2027-01-01 human 裁决）、governance live 文档 §2.1–§3、pilot §10.20/§10.21。高风险阶段：PRE-REVIEW 为硬门（本次无豁免）。

## Summary

在阶段 1 基座上交付真流式与事件协议 v2：`contracts/ai` 以 **minor v1.1.0** 新增 C-B 事件 schema + 双侧共用 scenarios（Q3）；mall-ai runtime 输出同源 v2 事件流（9 类词汇一次入库、阶段 2 不产生 interrupt，Q4），默认 mock 改为**场景文件驱动**（Q5）；并行 tool_calls 仅在 C4 全前置满足时解锁（Q6 承接 SPEC-0007 #1）；TTFB 目标"先测基线再定数、PRE-REVIEW 前写死"（Q1）。gin 侧按冻结契约 SHA 做 BFF 转发 v2 + 未知事件降级 + storefront/admin-web 解析重做。跨仓执行按 live 规则 §2.2 契约切片先行、两仓实现并行、root 联合收口。不改变 C-A RPC、Redis 键/TTL、写边界、RAG 行为。

## Technical Context

**Language/Version**: Go（现基线）；mall-ai 现有 eino v0.9.24 + runtime 单一边界；gin 消费 `contracts/ai v1.0.0` → 本阶段升 `v1.1.0`。

**Primary Dependencies**: 无新增第三方栈（宪法 AI-7）。fake OpenAI-compatible 端点复用阶段 1 `httptest` 模式并抽为可复用 testutil；C-B schema 用 JSON Schema/YAML 文件承载（零基础设施，§10.21）；不引 Pact broker。

**Storage**: 不变——`ai:*` 键/TTL 零改动；v2 仅改事件流与 mock 形态，不改历史存储（阶段 3 事项）。

**Testing**: 双侧 CDC（provider: mall-ai conformance/集成；consumer: gin gateway/admin/bff 测试）共用 `contracts/ai/scenarios/` 文件；真实 seam E2E 同 head 两次 + race；golden/eval 基线随新默认剧本重定（断言不放宽，记录新基线）；`make runtime-conformance` 扩展事件 v2 断言；Q1 基线测量 = 本地 fake endpoint + 场景 mock，数字填死后进 PRE-REVIEW。

**Project Type / Scale**: 两仓行为契约演进 + 前端重做（gin 仓，§11 风险 2 明示不可漏）；mall-ai 侧 ~15 文件级触面（runtime/provider/service 事件产出 + contracts）。

**Constraints**:
- live 证据仍 §12-4 A known limitation；fixture 仅本地 fake 端点录制（Q2 裁决）+ §5-2 脱敏。
- EMC 维持 N/A+既由（§10.20 第 5 条）；切换=排空+原子换版披露，未知事件降级为兼容性兜底。
- 机制门最小集（§10.21）：pre-main 草稿/预发布 guard、双侧 CDC、Draft SHA 绑定登记；`cross-check` 不预设。
- WIP=1；阶段 3 在阶段 2 human 出口前不启动。

## Constitution Check（阶段 2 复判）

| 条款 | 对齐 |
|---|---|
| AI-1 故障隔离 | 真流式失败路径（断流/超时）映射既有 Unavailable/error 语义并有注入测试；不触业务主链路 |
| AI-2 写边界 | draft→confirm→BFF RPC 不变；`draft` 事件载荷语义沿用 AC-AIH/TA 族，v2 只改事件名/时序 |
| AI-3 身份/作用域 | turn_id 全事件保持（AI-TA-01 回归）；scope 键不动（阶段 3） |
| AI-6 契约版本 | C-B 新增段走 v1.1.0 minor + 草稿 SHA 绑定 + human 正式化；不覆盖既有制品 |
| AI-8 矩阵/eval | 矩阵补 v2 事件路径行（结论口径沿用"支持未验证（本地测试通过）"除非 live）；TTFB/eval 报告与 conformance 分离（§5-4） |
| I.4 / spec-guide §6 | SPEC-0041 为 change packet；事件/AC supersession 映射在 Release 合并回 SPEC-0007/0009（及 gin 0021/0022）canonical §4.1，feature spec 不作第二权威 |

**Result**: PASS，无新违例；两处**需随裁决显式调整的门**（见下"设计后果"）。

## 设计后果（clarify 裁决触发的既有门调整，必须显式做，不得静默）

1. **harness-only guard 重定义**（Q5）：阶段 1 `TestScenarioMockHarnessOnly` 断言"生产代码不得 import scenario 包"。默认 mock 场景化后该断言失效。调整方案：
   - scenario **引擎**允许的唯一生产入口 = `internal/ai/runtime` 的 provider 选择路径（`AI_PROVIDER=mock`）；`internal/services/ai` 与 `cmd/` 仍不得直接 import scenario；
   - 默认剧本文本文件是生产配置资产（`internal/ai/runtime/mockdata/*.yaml`，`go:embed`），与**评测 fixture**（`deploy/eval/fixtures/`，Q2 端点形态）分目录分语义，不得混用；
   - guard 测试改为断言新边界（服务层零 import + runtime 内单一入口 + contract 包仍 Eino-free），并在 SPEC-0041 的 AC 里把"旧 harness-only 语义退役"写明——退役原因=Q5 裁决，防止被当成违规回退。
2. **矩阵行更新**：C-B v2 事件路径（阶段 1 矩阵预留位）填入结论/owner/节奏；interrupt 行标"支持未用（产生端=阶段 4）"。
3. **UAT 口径**：mock 即 UAT 执行形态（§8 行 3 注），新默认剧本合入后既有 UAT 断言基线在 gin 仓记录重定。

## Project Structure / Phases（live 规则 §2.2 契约切片）

**A. root 控制面（进行中）**
- A1 spec+clarify ✅（本包）→ A2 plan（本文）+ checklist（requirements；reviewer-owned runtime-review 清单沿用 0040 模板）+ tasks + analyze → **A2.5 Q1 基线测量（mall-ai 工作区，仅测量不动契约：用现有实现 + fake endpoint/场景 mock 测现 TTFB 基线，填死 spec 占位表）** → **A3 PRE-REVIEW（独立上下文，硬门；前置=Q1 数值已填死）** → A4 C-B 草稿：`contracts/ai/` schema/scenarios + 绑定登记 + human 语义裁决，冻结 SHA。
- 交付 brief：本包 spec.md《Cross-repo 同步清单》节 + plan 该节为持久化载体（live §3 三件套：v1.1.0 目标 tag/草稿 SHA、合入顺序、同步清单）。

**B. mall-ai 实现切片（冻结 SHA 后，本仓工作区）**
- runtime：真流式产出（chunk→v2 事件）、usage 事件、C4 前置项逐一满足（并发计时口径、sink 计数 conformance、交错顺序断言）、场景驱动默认 mock + guard 重定义、provider 侧 CDC、T0 负例（Q1 基线已在 A2.5 完成）。
- service/cmd：事件名迁移、metrics 同源、历史/usage/draft 语义回归。
- 文档：矩阵、open-work（#1 关闭注记）、quickstart 更新。

**C. gin 实现切片（可与 B 并行，锚定同一草稿 SHA）**
- BFF/SSE 转发 v2、未知事件降级、mid-stream error 合成回归；gateway/admin 测试 + consumer 侧 CDC；storefront/admin-web 事件解析重做（独立 tasks 行，含 typecheck/vitest/E2E）；SPEC-0021/0022 升版映射；pre-main guard 脚本。

**D. root 联合收口（串行于 B/C 后）**
- 端到端真实 seam（UAT 栈同 head ×2）、双侧 CDC 合跑、绑定/版本核对、两仓最终 diff 复核、CODE-REVIEW（独立上下文，覆盖联动面）、两仓 Release record 草案供 human。

**E. 出口（human）**
- 两仓独立合入 + `contracts/ai v1.1.0` tag（随契约 PR）；SPEC-0007/0009（及 gin 0021/0022）§4.1 合并回写；pilot §10.22 阶段出口记录（含边界健康观察行）；`.tmp/review/AI-STREAM-V2-01/` 清理；Q6 承接结果回写 canonical §9。

## Tasks 前置清单（供 /speckit-tasks 展开）

- mall-ai：C-B 草稿（含 scenarios 9 类，interrupt schema-only）、guard 重定义、真流式、事件 v2 产出、usage 事件、mock 场景化、C4 前置×5、Q1 基线测量+填数、双侧 CDC 的 provider 半、真实 seam ×2 + race、矩阵/文档、converge。
- gin：锁草稿 SHA 绑定登记、BFF 降级、SPEC-0021/0022 delta、前端解析重做（两应用）、consumer CDC、pre-main guard、E2E/typecheck/build ×2、converge。
- root：PRE-REVIEW 组织、联合验证、CODE-REVIEW 组织、Release/pilot 记录。
- 证据一律 `.tmp/review/AI-STREAM-V2-01/`（各 owning 仓），不提交。

## Risks & Fallbacks

| 风险 | 处置 |
|---|---|
| R1 前端重做被低估（提案 §11 风险 2 史判） | tasks 中独立列两应用解析重做+测试；C 切片完成定义含 E2E 同 head ×2 |
| R2 切换窗口新旧互读 | 排空+原子换版 + 未知事件降级；披露入 Release record；不做双路径兼容层 |
| R3 TTFB 基线不支撑改善目标 | Q1"先测后定"；若测后目标无法两全（相对/绝对），回 human 调目标，不私降口径（2-FAIL 规则） |
| R4 C4 前置不齐 | 保持顺序执行，出口记缺口（FR-004），不部分解锁 |
| R5 场景化默认 mock 引发 golden/UAT 大面积断言漂移 | 新默认剧本以旧 golden 为增强基（行为可映射）；基线重定集中一次、记录在案 |
| R6 guard 退役被误读为边界松动 | 设计后果 §1 写入 spec/AC；reviewer 清单含该项 |

## ADR Plan

- 草拟 mall-ai **ADR-0004**：`contracts/ai` C-B 事件契约 v2 语义 + 增量演进纪律（Q3/Q4/降级策略/阶段 2 不产生 interrupt/EMC N/A 维持）；随 PRE-REVIEW 一并送审，human 批准。无新增跨仓协作机制，故不需要 mall-governance ADR；若 PRE-REVIEW 提出跨仓机制变化，再按 live §1 判据归档。
- **PRE-REVIEW 追加（BL-1/Q7）**：ADR-0004 需增"v2 payload→AIChatEvent 传输映射"决策节（推荐 additive optional 字段 = C-A 兼容扩展 + minor，双仓 human 门），裁决前契约冻结（T011）不得推进。
- **PRE-REVIEW 追加（MJ-1）**：SPEC-0040 canonical 的 harness-only 条款列入本包 supersession/回写范围（E 段）。
