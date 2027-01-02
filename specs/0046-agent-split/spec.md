# Feature Specification: 入口分发 + 域子 Agent（AI-AGENT-SPLIT-01）

**Feature Branch**: `0046-agent-split`（起点 `origin/main@32491c0`，声明于 `.tmp/review/AI-AGENT-SPLIT-01/START.md`，含 eino v0.9.24 框架事实源码实证）
**Created**: 2027-01-02
**Status**: **opt-in 合入 — `AI-AGENT-SPLIT-01-R1`**（human 2027-01-02，T021；Q1–Q6 裁决见下表；**默认翻正由 SPEC-0047 B1-a 承接**，split-on 量化门 FAIL 细节见《Gates & Release Record》）。
**Risk class**: **中高**（办事写入口经子 agent 路径=审批/写入口/身份边界延伸；AGENTS §4）。PRE-REVIEW 无豁免 + CODE-REVIEW；human 门两处。
**路由**: **mall-ai 单仓**（pilot §10.30）：C-A 零改动；C-B **additive minor**（事件面若需 agent 归因字段，降级策略兜底，consumer 无必须改动）；gin BFF 超时 brief 为出口前留账项。
**Input**: 提案 D5/§5-4；pilot §10.28（阶段 4 移交）/§10.30（本单 gate open + 判据锚定）；0045 冻结件（eval 容差/token 放大/usage 基线）；START.md 框架事实 1–5。
**Out of Scope**: 多模型 provider 接入（D7 结构位）；RAG 管线迁移（阶段 6）；真 checkpoint 跨子边界增强（框架 CompositeInterrupt 现状为限）；BFF/前端消费子事件（后续窗口）；live/云侧验证（N/A 维持）。

## 裁决表（待 human 逐项）

| # | 问题 | 选项空间 | 裁决 |
|---|---|---|---|
| Q1 | 域切分粒度与首批子 agent | A=双子域（customer/admin，entry 去业务工具）；B=四业务域细切；C=保守单切（仅 admin 域先行，框架支持多域） | ✅ **B（human 2027-01-02）：四业务域细切——product（catalog/search）、order-aftersales（orders/after-sales/cart draft）、marketing（pricing/campaign 含 HITL 面按 Q4）、ops（admin 聚合）四子 Agent；entry 保留跨域知识面（search_policy/search_knowledge）与路由，业务工具全部下沉。连带义务：token 放大容差为硬门（冻结件 1.5×/2.5×，失守=回退/再收拢由 Q6 降级面承接）；错域率必须在 plan 给出可判定义并实测入矩阵** |
| Q2 | 子事件透出形态 | EmitInternalEvents 直通外发 + 归因字段 vs 父侧聚合转发；C-B 形状（可选 agent 路径字段/仅日志归因） | ✅ **A（human 2027-01-02）：直通外发（保流式），C-B additive=各事件类型新增可选 `agent` 归因字段（entry\|product\|order_aftersales\|marketing\|ops）；旧 consumer 忽略即零影响；turn_id 贯穿与终态互斥不变**。实现落地收窄（MJ-1，PRE-REVIEW 后决策）：归因只上 delta/tool_call/tool_result；draft 经 action_type 封闭映射恢复、usage 无单一 producer——待 T021 human 可见确认 |
| Q3 | usage/预算归因 | 子调用 token 记入同 turn 同 user（防双计/漏计），预算判定点位置 | ✅ **A（human 2027-01-02）：每 turn 单 usage 事件（父+子聚合总量，事件数不变）；agent 级拆分仅入服务端 metrics/日志与 eval 工件；预算判定点保持阶段 3 turn-start 语义（预检+真实总量扣减），每 agent 另加 wall-clock/MaxIterations 硬上界防失控；契约零变动** |
| Q4 | HITL/写边界作用域 | campaign draft + HITL 链留 entry vs 入子 agent（CompositeInterrupt 跨边界复用） | ✅ **A（human 2027-01-02）：draft_campaign/preview_campaign 下沉 marketing 子 agent（草案在子内产生，draft sink 跨边界传递由 FR-003 用例钉死）；Start/Check/Resume 外部 RPC 与 0045 审核运行保持 entry 层不动；子内 interrupt 仅按框架 CompositeInterrupt 现状语义测试记录，不承诺增强** |
| Q5 | FR-012 跨子边界形态 | 每 turn ≤1 draft 不变量在子并发/重试下的判定面（sink 计数在 ctx 值通道上复验） | ✅ **A（human 2027-01-02）：既有语义原样保持（sink 计数经 ctx 值通道自然聚合父+子；超限整 turn 失败判定不变，AC-ST-03/FR-012 措辞零改动）；新增仅为跨子边界复验用例（双子并发抢发/子内重试/交错时序）** |
| Q6 | 失败/降级策略 | 子 agent 超时/错误/循环时 entry 行为（错误语义映射、降级话术、C-B 既有 error/done 终态互斥不破） | ✅ **A+主动重路由（human 2027-01-02）：子失败/超时/错域以工具结果层错误回 entry；错域**自动重路由至正确域（上限 N=1，plan 定死并可配）**，仍失败才拒答话术；仅 turn 级不可恢复走 error 终态（done/error 互斥不变）；每 agent wall-clock+MaxIterations 硬上界 + 整 turn 总预算上界；保留单开关回退面=entry 直连全工具（0045 等价锚，US5#2）。重路由的 usage/归因并入同 turn 聚合（Q3 口径）** |

## User Scenarios & Testing *(mandatory)*

### US1 - 入口分发的对话连续性（P1）

用户/管理员照常对话；入口 Agent 将请求分发给域子 Agent 执行，**对外事件流与阶段 4 行为在契约层等价**：同 turn_id 贯穿、delta 连续、tool_call/tool_result/draft/usage 语义不变（Q2 定归因形态）、done/error 终态互斥不变。

**Acceptance Scenarios**:
1. Given 域切分后的 admin 会话，When 一次 chat 触发子 agent 内工具调用，Then v2 事件流含该 tool_call/tool_result（归因按 Q2 裁决），turn_id 全链一致，done 终态唯一。
2. Given 子 agent 输出 delta，When 客户端消费 SSE，Then 事件按帧到达（非聚合首包），直通时延门（阶段 2 Q1 口径）复跑不回退。
3. Given 入口误路由（业务问题派给错域），Then 域内工具面拒绝/空结果不产生越权读取（工具 allowlist 仍为唯一授权面，AI-3），用户侧得到可理解的拒答而非错误终态。

### US2 - 写边界与 HITL 跨子边界不破（P1，安全承重）

草案/action 发布链经子 agent 时，draft→人工确认→BFF 写入的既有不变量（AC-AIH-04..10、AI-TA-05/08、FR-005/012）**逐条原样成立**；sink/turn/action 身份注入走自定义 ctx 值通道并有跨边界用例锚定（START 事实 4/5）。

**Acceptance Scenarios**:
1. Given draft_campaign 在子 agent 内产生（按 Q4 裁决位置），When turn 完成，Then ai:action 记录、done marker、Start/Check/Resume 全链与 0045 行为逐字段一致（HITL 回归族绿）。
2. Given 子 agent 尝试经事件面携带写意图，Then 无任何新写工具/RPC 暴露（AI-2），Exit/Transfer 等动作被框架边界作用域过滤（事实 2）+ 本仓策略表兜底复验。
3. Given 子 agent 内工具参数越界/跨用户探测，Then guardrails 动作 gate 照常 denied（链在每个 agent 挂载且单挂——装配哨兵按 §10.27/G5 纪律覆盖**每个子 agent 构造点**）。

### US3 - 预算/归因/观测不失真（P1）

**Acceptance Scenarios**:
1. Given 一次分发到子 agent 的 turn（按 Q3 口径），Then usage 事件与日预算扣减 = 该 turn 真实总消耗（父+子，无双计无漏计），cost cents 指标同理。
2. Given 子 agent 运行，Then 观测面可区分 entry 与域贡献（日志/指标按 Q2 归因形态），eval/时延工件可判。
3. Given checkpoint/恢复路径（若 Q4 涉 HITL 子边界），Then CompositeInterrupt 传播语义有用例锚定，跨边界恢复后 action/claim 状态不漂移。

### US4 - 质量与成本不回退（P1，出口门）

**Acceptance Scenarios**:
1. Given 冻结数据集（0045 baselines 锚），When 拆分后复跑三面 eval，Then ai-eval ≥80% 且结构组零容忍全过、rag hit@5 ≥80%、pref ≥3/5、guardrails 四门槛原值——**任一失守=阶段 5 不得 Release**（冻结件容差条款）。
2. Given token 放大口径，Then 中位 ≤1.5×、p95 ≤2.5× vs 冻结基线（usage 事件聚合，同协议复测）。
3. Given 子 agent 工具选择质量面，Then 错域率有量化定义与实测记录入矩阵（提案 §5-4 义务）。

### US5 - 契约与回退面（P2）

**Acceptance Scenarios**:
1. Given C-B additive minor 变更（若 Q2 引入归因字段），Then envelope 既有字段/终态语义零改动、frozen set 不破坏、consumer 无必须改动；BINDING 行登记。
2. Given 拆分回退需求，Then 存在单开关/构造路径回退面（entry 直连全工具 = 阶段 4 形态）且行为与 0045 基线等价可测（等价锚沿用双 digest 思路）。

## Requirements *(mandatory)*

- **FR-001**: 域子 Agent MUST 经 eino `adk.NewAgentTool` 实现（不造第二套 agent 框架抽象）；每个 agent 构造 MUST 经产品装配单点（buildChatModelAgent 同族），护栏链挂载/单挂哨兵**覆盖到每个子 agent**。
- **FR-002**: 对外事件契约 MUST 保持 C-B 既有语义（turn_id 贯穿、终态互斥、非聚合首包）；归因/透出形态按 Q2 裁决走 additive（C-B minor），旧 consumer 降级策略兜底成立。
- **FR-003**: 写边界不变量 MUST 跨子边界逐条复验（AI-2/AI-3、AC-AIH-04..10、AI-TA-05/08、FR-005/012）；自定义 ctx sink 的跨边界传递 MUST 有正/负用例（含框架未来改隔离 ctx 时的红测试预警锚）。
- **FR-004**: usage/预算/成本按 Q3 口径唯一归因；判定与扣减点不因拆分漂移（阶段 3 turn-start 日预算语义保持）。
- **FR-005**: HITL/campaign 链按 Q4 裁决位置运行，跨子 interrupt 仅在框架 CompositeInterrupt 语义内使用；0045 HITL 全族回归不放宽。
- **FR-006**: 失败/降级按 Q6 定义；错误分类映射不破 done/error 互斥；子不可用时用户侧语义可理解、可观测。
- **FR-007**: 出口 eval 门=冻结件原样引用（含 token 放大与时延复跑）；矩阵新增"AgentAsTool 事件/跨边界 sink"capability 行（结论按实际证据口径，禁越实措辞）；live N/A 口径不变。
- **FR-008**: 治理回写自携：SPEC-0006/0007 相关条款映射（拆分行）、SPEC-0040 矩阵、C-B tag+BINDING（如涉）、open-work、pilot §10.32+ 出口记录。
- **FR-009**: 回归族不放宽：0040/0041/0043/0044/0045 全族 + `make verify`（含 eval 门）+ 真 Redis seam ×2 + race；UAT 面按 §10.29 两闸口径执行（真栈涉及处用 RUNBOOK，不重蹈环境假设）。

## Edge Cases & Known Limitations

- 子 agent 循环/超长链：MaxIterations 每层独立计还是全局预算（Q6 定）；wall-clock 上界语义。
- 事件顺序：子事件与父事件交错时序（sink 计数、delta 交错断言按 FR-012 族扩展）。
- 历史断层：子看不到父历史（事实 3）——依赖上下文连续性的题面质量影响由 eval 门兜底，不口头保证。
- checkpoint 跨边界恢复的边界行为仅按框架现有语义测试记录，不承诺增强。
- live provider N/A（云侧）、VM 栈未验证、gin brief 留账——如实随 Release record。

## Success Criteria *(mandatory)*

- **SC-001**: Q1–Q6 全部裁决折叠，无开放项过 PRE-REVIEW。
- **SC-002**: 事件契约等价性用例（US1/US5）+ 写边界跨子复验（US2）+ 归因唯一性（US3）全绿；跨边界 sink 红→绿链在案。
- **SC-003**: 冻结件出口门全达标（US4 三条），复跑工件绑定最终 Release HEAD；错域率有数。
- **SC-004**: C-B（若动）additive minor tag+BINDING 落地；C-A diff 恒空实证；回退面等价锚定（US5#2）。
- **SC-005**: 回归族+两闸纪律不回退（FR-009），双审 findings 清零，治理回写逐项在案。

## Measurement Baselines

沿用 0045 冻结件（数据集/指标/容差/放大口径/预算基线），本单只引用不重定义；新增面（错域率、每 agent 构造点哨兵）在本 packet 定义判定方法。

## Gates & Release Record（T021 human 裁决，2027-01-02；lead 记录）

**Release 定性：`AI-AGENT-SPLIT-01-R1` = opt-in 合入 main（`AI_AGENT_SPLIT` 默认 off），**不发 split-on Release**（B1）。出口门量化依据（工件 `.tmp/review/AI-AGENT-SPLIT-01/` EVAL-GATE 三轮 + FINAL-HEAD 电池 @ `fdaeacd`）：错域率 55%≫6.7% **FAIL**（三轮，含路由强化与幻影域修正后）；token 放大 med 0.76× ✓ / p95 3.12× **FAIL**（冻结 §2 双阈值，usage 事件级实测）；ai-eval/rag/绝对中位 prompt 过；S8①②/S9/C-A 等价锚全绿。

- **B2（Q1 处置）**：维持 B 四域（两面并集口径见 MJ-6 记账）；错域修复列 **5b 专项**（候选：检索式预路由/题面预消歧/更强模型面复测；5b 出口=错域率≤6.7% 且放大双阈值过，方可议默认翻正）。
- **B3（pref 重冻结）**：同题最佳-of-3 取中位再过 ≥3/5 阈；已回写 0045 eval-freeze.md §1（本裁决为其修订授权）。
- **B4（Q2 追认）**：归因范围实现形态获追认——delta/tool_call/tool_result 带 `agent`；draft 经 action_type 封闭映射恢复、usage 不归因（G5-①）。
- **B5（C-B 载体）**：**v1.4.0 tag 缓发**随 5b 翻正；contracts/ai 本单零 diff 保持（T014 关闭为"授权缓发"，非欠账）；SPEC-0007 已注记字段属实验拓扑观测面。
- **G5 闸内缺陷台账（合入前定性=并入 R1，无 R2）**：①归因范围收窄（B4 追认）；②customer 面 marketing 幻影域（MN-5 反向断言暴露，指令+表已修，R-1/data-model 记账）；③S2 落库/可执行分层口径（turns.Done 硬锚）；④历史混入 12MB 编译产物（filter-branch 全清 + 强推，重写后电池重绑；c035008→平移注记在收口提交）；⑤services 套件偶发红×2（根因已定位=共享 harness `newV2Service` 钉 `Timeout:1s`，拆分拓扑 3–6 模型往返在高负载下越窗；round-3 修复 `splitSvc` 提至 30s，12 烧核负载 ×3 连跑绿；早期"不可复现"表述更正——低频负载敏感即复现）；⑥MJ-4 残留面（split-token/entry-echo 双声明，测试钉主路径）。
- 独立审查三轮：PRE-REVIEW APPROVE WITH COMMENTS（13 项闭环）→ CODE-REVIEW 第一轮 REQUEST CHANGES（12 项）→ 第三轮 **APPROVE WITH COMMENTS（0/0/4，本提交闭环）**。
