---
id: SPEC-0041
title: AI Runtime v2 阶段 2：真流式与事件协议 v2
status: released
version: 1.0.0
updated_at: 2027-01-01
owner: lead
approved_by: human
approved_at: 2027-01-01
change_id: AI-STREAM-V2-01
domain: ai
supersedes: ["SPEC-0007 AC-AIC-06", "SPEC-0009 AC-AIP-02", "SPEC-0040 FR-005/US3-AC2 harness-only 条款与 Independent Test 对应断言"]
superseded_by: null
adr: []
---

# Feature Specification: AI Runtime v2 阶段 2：真流式与事件协议 v2

**Feature Branch**: `0041-ai-stream-v2`
**Created**: 2027-01-01
**Status**: **Released — `AI-STREAM-V2-01-R1`**（human 2027-01-01；T032 授权合入+发布；Release record 见文末）。原批准注记：Approved 1.0.0（T009；PRE-REVIEW=pre-reviewer-0041b：首轮 BLOCK→修复→复核 PASS，checklist 18/18）。
**Risk class**: **高**（SSE 对外契约变更 + action 判定面；提案 §6 行 2）。完整原生路径 + **实施前独立 PRE-REVIEW（本次无豁免）** + 实施后独立 CODE-REVIEW。
**Input**: 提案 rev 0.5 §4-D2/C2/C4、§5-2/§5-4、§6 行 2、§8 行 1/行 3/行 6、§11 风险 2/3；§12-4 A（live known limitation）、§12-5（RAG 属阶段 6）；mall-ai `AI-RUNTIME-V2-01-R1` Release（阶段 1 基座）；governance live 文档 §2.1 L-A/§2.2 契约切片/§3 机制清单；pilot §10.20/§10.21（C-B 增量演进纪律、机制门最小集）。

## Change delta（阶段 2 计划；结果列随 human 批准/Release 更新）

| operation | canonical / 契约 reference | 变化 | 结果 |
|---|---|---|---|
| ADDED | mall-ai `contracts/ai/`（C-B 事件契约 v2） | 事件 schema 本体 + scenarios/CDC 文件（双侧共用），按契约工作流 §5 草稿→正式→tag | pending |
| MODIFIED | SPEC-0007 §3.2/§6、AC-AIC-06 | 事件集 `delta/tool/draft/attribution/error/done` → v2 事件集（Q4 定词汇范围）；turn_id 全事件不变（AI-TA-01 回归）；真流式时序/断流/mid-stream error 语义定稿 | pending |
| REGRESSION | SPEC-0007 §4.2 AI-TA-07/12 | PRE-REVIEW 裁定：**回归 + 测试/断言措辞更新，AC ID 保留，不进 supersession 表**（一次性 `tool` 改名经 AC-AIC-06 替代授权，非 additive 原则违例；T033 在 §4.1/§8 加一行注记） | 回归计划 T012/T020/T026 |
| MODIFIED | SPEC-0009 §3.1、AC-AIP-02 | 固定剧本 → 新默认 mock（Q5 定形态）；对外可观察行为变化 + UAT 执行形态影响声明；从 canonical 起步写 supersession 映射 | pending |
| SYNC（gin 仓权威，跨仓清单） | gin SPEC-0021 §4/§6、SPEC-0022 | BFF SSE 转发 v2、未知事件降级、admin Chat UI 路由；随本 change 同步升版（注：SPEC-0021/0022 现无 §4.1 history 节——由 gin 0042 packet 按 canonical 约定新增映射节或随条款落注，具体位置 gin 会话定） | pending |
| MODIFIED | SPEC-0040 canonical 的 harness-only 条款（FR-005、US3/AC2 场景引擎仅 harness 注入、Independent Test 对应断言） | Q5 裁决后 scenario 引擎进入 runtime provider 选择成为生产默认路径；旧 harness-only 边界由新边界断言替代（services/cmd 零 import、runtime 单一入口、contract 包 Eino-free）；SPEC-0040 Release record 作历史不改写 | pending |
| UNCHANGED | SPEC-0006/0008/0010/0011、C-A RPC、Redis 键/TTL | 写边界、RAG、OpsBrief、`ai:*` 键语义不变；不新增业务写 RPC | pending |

> 承接提案 §8 行 6（纯实现替换回归既有 AC）与行 1/行 3（行为 AC 变更）。`supersedes` 仅列 mall-ai 权威 AC；gin 侧条款按 live 规则 §3 的同步清单执行，不在本仓复制正文。

## Clarify decisions（2027-01-01，human ask-question 逐项裁决，不捆绑）

| # | 问题 | 裁决 |
|---|---|---|
| Q1 | TTFB/端到端分位目标数值如何定 | ✅ **(a) 先测基线再定数**：A2/B 期在本地 fake endpoint + 场景 mock 测基线（live deepseek 数字不入库，§12-4 A）；验收=相对基线改善+绝对上限双卡；**目标数值在 PRE-REVIEW 终稿前写死进下方占位区，不得带开放数字过门** |
| Q2 | 每配置端点形态 fixture 的录制来源 | ✅ **(a) 本地 fake 端点录制**：fixture 入 `deploy/eval/fixtures/`，按 §5-2 脱敏规则（demo 种子环境、system prompt 版本占位、工具结果掩码/哈希、user 文本不落盘）；deepseek 真实形态在 Release record 记 live known limitation |
| Q3 | contracts/ai 版本策略 | ✅ **(a) minor v1.1.0**：C-B 为新增段，C-A 既有 9 字段零变更、语义不变；**Q7 修订（2027-01-01）：唯一允许变更 = `AIChatEvent` 新增 optional `payload_json` 字段（additive）**；gin 锁版重测后独立合 main |
| Q4 | v2 事件词汇范围 | ✅ **(a) 9 类一次入词汇**：`delta/tool_call/tool_result/interrupt/draft/attribution/usage/done/error` + 全事件 turn_id（提案 §8 行 1）；阶段 2 不产生 interrupt（产生端语义归阶段 4 自身 spec，届时只增不改），scenarios 对 interrupt 仅 schema 级断言 |
| Q5 | 默认 mock 形态（AC-AIP-02 替代文本） | ✅ **(a) 场景文件驱动 + 增强默认剧本**：scenario 引擎从 test/eval harness 进 runtime provider 选择（生产化边界与阶段 1 harness-only guard 的调整见 plan，Eino 边界纪律不变）；默认剧本=旧 golden 增强版（覆盖 tool_call 决策路径与并行形态）；UAT 执行形态随新剧本切换并在 AC-AIP-02（本 change 替代文本）声明 |
| Q7 | v2 payload 跨 gRPC hop 的 C-A 传输映射（**PRE-REVIEW BL-1 引出**） | ✅ **(a) additive optional 字段**：`AIChatEvent` 新增 `payload_json`（string，optional），per-event 载荷结构由 C-B schema 声明并双侧 scenarios 断言；`contracts/ai v1.1.0` = C-A additive minor（既有字段零变更）+ C-B 段；wire 兼容（旧 consumer 忽略新字段），proto type 注释同 PR 更新为 v2 集；BFF default 分支 warn+metrics 后 skip。映射细节入 ADR-0004"传输映射"节 |
| Q6 | 阶段 2 known gaps 承接（§12-6） | ✅ **继承 SPEC-0007 #1**（timeout/长度/TTL/20 边界覆盖，入 tasks）；#2/#3 顺延阶段 3；SPEC-0009/0006/0008/0010/0011 各顺延项维持原 expiry；前端 TS 生成链列入 gin tasks |

**Q1 目标数值（基线已测于 A2.5/T004，证据 `.tmp/review/AI-STREAM-V2-01/Q1-BASELINE.md`；已按 Q1 裁决写死，A3 PRE-REVIEW 送终稿）**：

| 指标 | 基线（现有 v1 实现，fake endpoint 工具环场景） | 目标（定死） | 实测（T020 出口，同一测试与脚本，同环境×2） |
|---|---|---|---|
| TTFB p50（fake endpoint，场景 mock） | 74 ms（两遍×两运行 73.5–74.0，n=30；TTFB≈端到端证实全量聚合首包；场景 mock 进程内地板 ≈0.2 ms） | 相对改善 ≥30% 且 ≤ **50** ms | **12.2–12.5 ms**（改善 ≈83%，双条件达）；E2E-TTFB 差 ≥40ms 结构断言常绿 |
| 端到端 p95 | 76 ms（间差 ≤1.6%） | 相对劣化 ≤5% 且 ≤ **80** ms | **74.9–78.0 ms**（最大劣化 +2.6%，双条件达） |
| 断流→error 事件延迟 | p50 0.2 ms / p95 0.3 ms（断连时刻→neutral 流 Recv 错误） | ≤ **5** ms | **p95 ≤0.41 ms**（断连→Recv 错误，同 seam 同脚本） |

> 出口实测（T020，证据 `.tmp/review/AI-STREAM-V2-01/Q1-EXIT.md`：`MALL_AI_Q1_EXIT=1` 隔离运行×2、每内两遍）三项全部达标；日常 verify 断言结构不变量（首包非聚合、E2E−TTFB≥40ms），数值门仅在校准环境隔离判定。
> 口径：测量与**数值判定** seam = runtime 中性 `contract.MessageStream`（service 同步 1:1 映射 v1 事件，事件等价；PRE-REVIEW MJ-2 调和：目标数值仅在本冻结口径上判定，T020 用同一测试复测）；**全链**（含 gRPC/SSE 传输）断言 = 事件时序 + 首包非聚合 + 降级行为，含传输延迟仅作出口观察记录、不设数值目标（避免未校准目标，§12-4 A 亦不覆盖真链路）。脚本化 provider 生成时间 ≥66ms；相对/绝对两条件经基线核算可两全（无 2-FAIL 触发）。

## User Scenarios & Testing

### US1 - 真流式交付与可量化延迟（P1）
首 token 前不再全量聚合，delta/tool_call/tool_result/usage 按实际时序流出；TTFB 与端到端分位达 Q1 目标；断流/超时的 error 语义与 AI-TA-04（失败不追加历史）保持。

**Acceptance Scenarios**:
1. Given 每配置端点形态 fixture（Q2），When 走 runtime→SSE 全链，Then 事件按时序出现、首 delta 前无整段聚合；TTFB/端到端数值目标在冻结的中性 seam 口径上判定（见 Q1 注），全链层仅断言时序与非聚合。
2. Given 流中断/超时，Then error 事件语义与 mid-stream error 合成规则不变量保持（AI-TA-01 turn_id 同值），无部分成功状态入库。

### US2 - 事件协议 v2 唯一真相（P1）
SSE 转发、metrics、usage 记账、history append、draft/action 发布同源于 v2 事件流；未知事件降级策略（Q4/§10.21）进入契约与双侧 scenarios。

**Acceptance Scenarios**:
1. Given v2 事件集（Q4 裁决范围），Then `contracts/ai` schema 与 mall-ai 产出、gin BFF 转发、前端消费三方断言同源，CDC 双侧绿。
2. Given consumer 收到未知事件类型，Then 按降级策略跳过+告警、不断流（具体行为写 AC）。
3. Given 阶段 2 出口，Then delta→v2 与 harness-only 退役的 supersession 映射已写入 SPEC-0007/0009/0040（及 gin 侧对应映射位），无第二事实源。

### US3 - 并行 tool_calls 解锁（P2，C4 完整前置条件）
`ExecuteSequentially` 解除当且仅当提案 C4 前置全部满足：C1 按端点形态修好；FR-012 单 action 在并行交错下以 sink 计数有 conformance 用例；工具 5s 预算与 Chat 总时限**并发计时口径**定稿；tool/delta 交错顺序入 v2 契约并有断言；usage 归因顺序定稿。

**Acceptance Scenarios**:
1. Given 并行 tool_calls 场景（fixture + YAML 场景），Then 交错顺序符合契约断言，单 action 判定与预算口径按定稿执行，负例 0 副作用。
2. Given 前置任一未满足，Then 保持顺序执行并记录为出口缺口，不部分解锁。

### US4 - 默认 mock 剧本替换（P2，UAT 执行形态）
按 Q5 裁决替换默认 mock；AC-AIP-02 显式 supersede；golden-turn 类回归以新剧本重定基线，不放宽断言。

**AC-AIP-02 替代文本草案（T009 随 SPEC 一并审）**：`AC-AIP-02`（替代版）：`AI_PROVIDER=mock` 时默认模型行为由 runtime 内嵌场景文件驱动（无网络），覆盖三类决策形态——(1) 无工具直接回答；(2) 单次 tool_call→tool_result→回答（与 v1 golden 行为等价可映射）；(3) 并行 ≥2 tool_calls→按 Index 归并→回答；同场景输入必须产生确定序列；`draft_cart`/HITL 载荷仍走既有 schema。可观察行为变化 = 默认剧本覆盖形态扩展（相对 v1 固定单线剧本），C-A RPC 语义与错误分类不变；UAT 执行形态影响与基线重定写入 Release record。

### US5 - 前端消费同步切换（P2，gin 仓执行）
storefront/admin-web 的 SSE 解析按 v2 重做（提案 §11 风险 2：不可漏项），未知事件降级生效；与 BFF 同仓切片，在冻结 SHA 后执行。

## Requirements

- **FR-001**: MUST 在 `contracts/ai/` 落地 C-B v2 事件 schema + scenarios（Q3/Q4），走草稿 SHA→绑定登记→human→正式 tag；C-A 既有字段零变更、语义不变，唯一新增 = Q7 授权的 optional `payload_json`。
- **FR-002**: MUST 实现真流式并满足 Q1 目标；测量口径（分位、环境、数据源）写入 AC/证据任务。
- **FR-003**: 事件产出、metrics、usage、history、draft 发布 MUST 同源 v2 流；AI-TA-01/07/12 回归。
- **FR-004**: 并行解锁 MUST 满足 C4 全前置（US3），否则显式保持顺序并记录。
- **FR-005**: 默认 mock MUST 为场景文件驱动（Q5 已裁决 (a)），AC-AIP-02 supersession 显式经 human；UAT 执行形态影响在 AC/Release record 声明；scenario 引擎生产化必须保持阶段 1 边界纪律（Eino 类型不出 runtime、contract 包 Eino-free、生产默认路径与 harness 注入路径区分且各有测试）。
- **FR-006**: 消费侧 MUST 实现未知事件降级（不静默断流），gin BFF + 两前端同步切换（§10.21 设计强制项）。
- **FR-007**: MUST 落地 §10.20 机制门最小集：pre-main 草稿/预发布 guard、双侧 CDC、Draft SHA 绑定登记；`cross-check` 按 §10.21 延后不预设。
- **FR-008**: MUST NOT 改变 Redis 键/TTL、写边界、RAG 行为；不新增业务写 RPC；EMC 维持 N/A+既有理由，代价由 FR-001/006/007 机制承接。
- **FR-009**: 行为变更测试齐全（red seam、负例 0 副作用、真实 seam E2E 同 head 两次、race）；PRE-REVIEW/CODE-REVIEW 两次独立审查为门；证据入 `.tmp/review/AI-STREAM-V2-01/` 不提交。
- **FR-010**: 跨仓执行按 live 规则：契约切片（本包 A 段）→ mall-ai/gin 并行实现切片 → root 联合收口；brief 持久化在本包 cross-repo 节。
- **FR-011**: v2 必须过 gRPC hop 的载荷（`usage` 数值、`tool_call` args、`tool_result` 结构化字段）MUST 依 ADR-0004"传输映射"节按 Q7 裁决落地：禁止复用既有字段承载第二语义；C-A 若扩展仅限新增 optional 字段且须 human 批准后方可 T011 冻结；BFF 对未知事件/新字段的降级分支 MUST 可观测（warn+metrics），不得静默丢弃。

## Success Criteria

- **SC-001**: v2 全链在 fixture 与本地 fake 端点下确定性通过（双侧 CDC、conformance、UAT mock 回归）；live provider 数字按 §12-4 A 记 known limitation，不冒充。
- **SC-002**: Q1 目标数值达基线记录与出口测量（mock/fake 环境）。
- **SC-003**: supersession 映射完备：SPEC-0007/0009（+gin 侧 0021/0022）§4.1 与 `contracts/ai` v1.1.0（或 Q3 裁决版本）互指，无第二权威。
- **SC-004**: 机制门就位且被调用过（guard 测试、CDC 双向、绑定登记记录）；阶段出口记录一行边界健康观察（§10.21）。
- **SC-005**: 高风险双审查（PRE/CODE）无未关闭 blocker；human 两仓独立合入 + Release record 完成，悬崖/切换披露入 record。

## Edge Cases

- 切换窗口内新 BFF 对旧 mall-ai 事件（或反向）：按直接切换策略，排空窗口 + fail-closed/降级披露，不假设互读。
- usage 事件与 done 的时序、并行交错的 tool_result 归因顺序：随 Q4/C4 定稿写入 AC。
- 断流后 turn 终态：沿用 AI-TA-03/04 语义，v2 error 事件承载。
- 新默认 mock 改变历史 UAT 断言：golden/eval 基线重定并记录，不放宽。

## Out of Scope

阶段 3 scope 键迁移（SPEC-0007 #2/#3 顺延对象）、阶段 4 模型驱动 interrupt 的**产生端语义**（词汇入契约见 Q4）、阶段 5 子 agent、阶段 6 RAG 管线、生产放量、真实 provider live 验证（known limitation）、`cross-check` 脚本（§10.21 延后）；`payload_json` 之外的一切 C-A 字段变更（含既有字段改名/删除/语义调整）。

## Cross-repo 同步清单（brief 定稿，T011 冻结 SHA e52bc1c @ mall-ai 0041-ai-stream-v2；BINDING 见 contracts/ai/cb/BINDING.md）

1. `mall-ai contracts/ai/`：C-B schema + scenarios + `payload_json`（**FROZEN e52bc1c** → v1.1.0 tag 随契约 PR）——**先行**；实现层对映射的断言以 `cb/wire-mapping.md` 为单一声明处；
2. `mall-ai specs/0007`、`specs/0009`、`specs/0040`：事件 supersession、AC-AIP-02 替代、harness-only 条款退役映射（Release 合并；0007 §4.1/§8 附一次性改名授权注记）；
3. `mall-ai runtime/service`：真流式、并行解锁（C4）、mock 替换、provider CDC、guard；
4. `gin specs/0021`、`specs/0022`：BFF 转发/降级/admin UI 条款升版（gin 侧映射）；
5. `gin internal/services/gateway|admin + platform/bff + frontend(storefront/admin-web)`：consumer 切片（Q6 已裁：前端 TS 生成链随 0042 tasks），锁 `contracts/ai v1.1.0` 后合 main；
6. `mall-governance`：阶段裁决与出口记录（无实现）。
合入顺序：**1 → (3 ∥ 5) → 2/4 随各仓 Release → root 联合验证 → 独立 human 合门/Release**。


## Release record

| 项 | 值 |
|---|---|
| release_id | `AI-STREAM-V2-01-R1` |
| approved_by | human |
| approved_at | 2027-01-01 |
| source | SPEC-0041（approved 1.1.0，T009 同日批准）+ ADR-0004（Accepted）；Q1–Q7 全部 human 逐项裁决（2027-01-01，ask-question）。Release 批准由 human 在本会话明确作出（T031a 授权现在执行 / T032 授权记录批准，同阶段 1 先例），作者据此记录，非自批 |
| scope | 真流式（首包非聚合）；事件协议 v2（9 类词汇产生 8 类，interrupt 保留）；C-B 契约 `contracts/ai v1.1.0`（C-A additive `payload_json`，既有字段零变更）；默认 mock 场景文件驱动（AC-AIP-02→07）；C4 五前置后并行解锁；消费侧降级/前端重做随 gin `AI-STREAM-V2-01-consumer` 同步合入（各自 Release 注记）。不改 Redis 键/TTL、写边界、RAG、C-C |
| merged canonical | SPEC-0007 v1.3.0（§3.2/§6/§4.3 AI-ST-01..03/§4.1 映射/§9 gap#1 关闭）；SPEC-0009 v1.1.0（§3.1/AC-AIP-07/§4.1）；SPEC-0040 v1.0.1（harness-only 退役注记）；ADR-0004；specs/README 行更新；gin 侧 SPEC-0021/0022 回写随其合入 |
| verification | 独立 PRE-REVIEW（pre-reviewer-0041b，首轮 BLOCK→修复→re-check PASS，checklist 18/18）；独立联合 CODE-REVIEW（code-reviewer-0041c，APPROVE WITH COMMENTS，F1–F5 全处置：F2 guard 四态自测、F3 漂移负例补档含无效探针如实记录、F5 context 确认）；root T029 联合复核（契约冻结零漂移 diff、mall-ai Redis 同 head ×2 13 ok/0 skip、race、conformance；gin 定向+race、consumer CDC 7/7）；换绑正式 v1.1.0 后两仓 make verify 复绿、gin `--require-tag` PASS；Q1 出口实测（校准隔离，同 head ×2）：TTFB p50 12.2–12.5ms（-83% vs 74ms 基线）、E2E p95 ≤78.0ms、断流→error p95 ≤0.41ms；storefront v2 E2E 自包含同 head ×2 全过；pre-main guard 双向实测拦截草稿 |
| known_limitation | 真 UAT 栈（VM）当前未运行：storefront v2 E2E 以本地构建 bundle + route-mock 完成（UI bundle 为 v2 重做后构建；VM 503 探测记录在案），真栈全链断言重定留作联合阶段后续验证项；真 UAT 全栈 admin E2E 为 route-mock 形态；live provider 数字不入库（§12-4 A 延续）；Q1 数值判定仅在冻结校准口径（MJ-2 调和），非生产时延承诺；F1 工具面 summary 信任边界为阶段 4 前置义务（open-work 记录）；eino/eino-ext MVS 错配与真实 provider 行为限制延续阶段 1；cluster drill 延续 N/A+理由 |
| rollback | 排空后整版本回退（v1.1.0 契约 tag 与历史 `contracts/ai v1.0.0` 并存不可变；服务回退旧镜像后 v2 事件不再产生，`payload_json` 对旧 consumer 不可见即忽略）；Redis 键/TTL 无变化；无 DB migration；回退披露同阶段 1 模式（runbook）；重新发布需重新 human gate |
