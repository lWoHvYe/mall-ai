# Feature Specification: 域拆分错域修复专项（AI-AGENT-SPLIT-01B）

**Feature Branch**: `0047-agent-split-01b`

**Created**: 2027-01-02

**Status**: **Released — `AI-AGENT-SPLIT-01B-R1`（human 2027-01-02 批准默认翻正合入并发布；Release record 见文末）**。

**Input**: User description: 按 mall-governance pilot §10.36 执行 SPEC-0047 / AI-AGENT-SPLIT-01B（错域修复专项）。起点 origin/main，分支 0047-agent-split-01b。出口判据冻结于 B2/B5，不得重开：错域率≤6.7% ∧ 放大 med≤1.5×/p95≤2.5×，达标方可议默认翻正 + contracts/ai v1.4.0 载体发布；候选路径（检索式预路由/题面预消歧/更强模型面复测）已记 §10.34，eval 判据引用 0045-hitl-v2/contracts/eval-freeze.md（含 B3 重冻结）。顺手账：guard 摘要测试输出路径收敛（§10.35①）。纪律：G1–G5 全适用，三轮真栈口径，G5 台账随单。

> 前序：SPEC-0046 以 opt-in 合入（Release `AI-AGENT-SPLIT-01-R1`），split-on 因**错域率 55%**（三轮）与**放大 p95 3.12×**（usage 事件级）双量化门 FAIL 未 Release。本单=其延续修复专项（pilot §10.34/§10.35①/§10.36），非并行第二 change。

## 裁决表（冻结项不再议；机制项待 human 逐项）

| # | 问题 | 选项 | 裁决 |
|---|---|---|---|
| F-1 | 出口判据 | 错域率≤6.7%（**题级**，单位 per contracts §1）∧ 放大 med≤1.5× ∧ p95≤2.5×（放大配对=usage 事件级同题法 scripts/split_amplify.py；"事件级"仅指放大，与错域单位无关——MN-D1 括注点明） | **冻结（B2/B5，§10.36 重申不得重开）** |
| F-2 | 质量面不回归 | ai-eval ≥80%（结构组零容忍）、rag hit@5 ≥80%、pref ≥3/5（B3 判定单位唯一口径=每门轮 3 次 run 的**通过例数中位**——PRE-REVIEW MJ-3 human 裁决 i，2027-01-02，同文回写 eval-freeze B3 行钉死歧义） | **冻结（0045 eval-freeze + B3 回写件）** |
| F-3 | 取证轮次 | 真栈 ≥3 轮（§10.36"三轮真栈口径"），G2b 两轮假设即停适用于机制迭代 | **冻结** |
| Q1 | **修复机制路径** | A 确定性信号预路由（代码级语义判据先行，模型仅低置信兜底）/ B 检索式预路由（嵌入相似度选域）/ C 题面预消歧（改写入题再路由）/ D 更强模型面复测（换模型不改编排）/ E 混合（A 为主 + D 为最后备选） | ✅ **E（human 2027-01-02）：A 为主，两轮假设不达（G2b）后触发 D 复测备选；C 排除（放大冲突）** |
| Q2 | **D 路径的模型面授权**（仅当 Q1 含 D） | 现有 key 池内可用模型（含 reasoning 类）允许进入本单复测 / 限现役 deepseek-chat | ✅ **授权（human 2027-01-02）：A 两轮不达后，现有 key 池内模型可复测；OFF 基线同模型重测，放大仍对拆分前基线口径；成本差异如实入账，云侧 N/A 不变** |

## User Scenarios & Testing *(mandatory)*

### US1 - 首跳选域正确（P1，本单核心）

**This story is about**: 拆分拓扑开启时，绝大多数请求第一次就被分到正确的域，重路由退化为罕见兜底而非质量承重网。

**Why this priority**: 0046 三轮实测错域率 27–55% 是 split-on 不可发布的第一量化依据；重路由网当前"平均 2 跳"既伤时延又伤放大尾部。

**Independent Test**: 冻结 15 例集 + 扩展标注判据集（见 FR-008）上测量首跳命中率，不经实现细节。

**Acceptance Scenarios**:

1. Given split ON 的真栈会话，When 按冻结协议跑 15 例 ×3 轮，Then **题级**每轮触发重路由的题 ≤1（≤1/15=6.7%，门单位唯一口径——PRE-REVIEW MJ-1 human 裁决 A：回到 0046 D-8 冻结原文"15 例内 ≤1 例触发重路由且 0 例因此答错"；取数=逐题计数差，见 contracts §1），且 0 例因路由变化答错（结构组零容忍不变）。配套语义裁决（线②）：**仅锁态**收窄域协议——域内查询为空如实作答不发 NO_MATCH_HINT（回退网只留真跨域）；未锁/lowconf/`AI_PREROUTE=off` 态 0046 协议与行为逐字段原形不动。
2. Given 标注判据集（≥30 题面，覆盖 eval 15 例 + 跨域混合/边缘/闲聊变体），When 机制选域，Then 首跳正确率 ≥90%（机制验收面；判据集与 eval 集分离编制，见 FR-008）。
3. Given 预路由信号低置信/缺失，When 进入路由，Then 回退到既有的模型自选 + 单跳重路由（0046 行为完整保留为安全网）。

---

### US2 - 放大双阈值达标（P1）

**This story about**: 修路由不引入新的 token 放大；错域二跳消失后，同题放大回到冻结带内。

**Independent Test**: `scripts/split_amplify.py` 对 OFF/ON 双侧 usage 事件级配对，零实现依赖。

**Acceptance Scenarios**:

1. Given 同一轮取证，When 配对 15 题，Then 放大中位 ≤1.5× 且 p95 ≤2.5×。
2. Given admin 草案题面（0046 p95 驱动题 admin-sales），When split ON，Then 该题 turn 计数与 0046 ON 轮同形或更优（无第三跳、无重复注入）。
3. Given 预路由机制每次运行，Then 其自身开销计入 usage 聚合（无旁路计量），且不新增独立 usage 事件（Q3=A 单事件不变）。

---

### US3 - 默认面与既有安全零回退（P1，安全承重）

**This story about**: 本单只动"选域"，不触碰 0046 已钉死的等价/安全面。

**Acceptance Scenarios**:

1. Given `AI_AGENT_SPLIT` 未设置（默认），Then 0046 的 off 特征化锚（S8①+双 digest）逐字段不变红。
2. Given 任何路由机制产出，Then 归因/重路由/防双草案/身份注入/审核链语义与 0046 完全一致（S1–S9 全族仍绿）；路由组件不得消费归因字段做授权判定（AI-3）。**例外指针（MN-D2）**：锁态 NO_MATCH 协议收窄=MJ-1 裁决 A 批准的行为例外（S5 触发面在锁态收窄）；未锁/lowconf/`AI_PREROUTE=off` 三臂**除 turn-notes 服务端注记重注入外**逐字段原形（范围追认=0047 出口 human Q1-i，2027-01-02：G5#7 修复有意全臂生效，低置信/off 臂同样受益偏好面；notes 缺席时三臂严格原形）——B5/B6 锚定按此口径，B4 对表以本指针为准。
3. Given 路由信号与模型自选冲突，Then 授权面以策略表为唯一权威（GD-AX 族不因路由决策放宽；跨面域不可达，含 admin 面 customer 域反向亦然）。
4. Given 路由机制异常（panic/超时/未配置），Then 行为退化为 0046 现形态（fail-open 到模型自选，绝不 fail-close 掉答复）。

---

### US4 - 可观测与判定证据（P2）

1. Given 每 turn 首跳，Then 预路由三态（`hit`/`lowconf` / 越锁纠偏 `rescued`）以新计数器区分，网救回经 misroute×preroute 关联承载；既有 misroute 定义与 label 集**零改动**（防 metric 漂移；单位口径 per contracts §1）。
2. Given 出口取证，Then 三轮数据（错域率/放大/质量三面）按 0046 EVAL-GATE 工件同格式入本单 review 目录并折叠进 Release record 预稿。

## Edge Cases & Known Limitations *(mandatory)*

- **过拟合防线（本单最大治理风险）**：确定性判据表若按 eval 15 题逐题写死=拟合单轮噪声（0046 round-2 前车之鉴）。判定义务：判据从域语义词表（0046 R-1/data-model 同源）推导，扩展标注集（≥30，含 eval 外变体）作为机制验收面；eval 集只作出口门。
- **多轮对话**：路由按当前 turn 判题面（0046 子 agent 无父历史事实不变）；跨轮意图延续（"再便宜点的"）允许回退到模型自选路径，不强判。
- **知识/政策面**：customer 面 policy/knowledge 工具留 entry（Q1' 0046 裁决沿用）——预路由不得把这些工具题错分进域。
- **draft 题面**：路由改动不得改变防双草案守卫（S6）触发面；草案位置/数量等价仍过 parity 用例。
- **更强模型面（Q2 已授权为 D 备选）**：触发条件=A 两轮假设不达（G2b）；仅作测量面对比记录，不改变 C-A/C-B 契约；OFF 基线须同模型重测（同题双侧同模型），放大比仍对"拆分前基线"口径；成本与配额差异如实入账，云侧仍 N/A（live 口径=本机可复现）。
- **默认翻正与本单边界**：达标只产生"可议"资格（B2 原文），翻正 + v1.4.0 载体仍是出口 human 门单独裁决项，不在本 spec 预设结果。

## Assumptions

- 0046 的拓扑、归因、重路由、守卫、哨兵全部保留为基座（本单是修复专项，不重开架构）。
- 真栈环境按 0045 RUNBOOK + 0046 override 重建（本机 compose，deepseek-chat 现行 key 池；§10.33 human 已裁"暂不轮换"）。
- pref 门判定用 B3 重冻结协议（唯一口径见 0045 eval-freeze B3 行：每门轮 3 次 run 的通过例数中位对 ≥3/5——MN-D1 引用位收敛）。
- 数值单源：出口判据数字以本表 F-1/F-2 为准，plan/data-model 只引用不复定义（G3）。

## Requirements *(mandatory)*

- **FR-001**: 系统必须提供"域选择"的确定性判定面：给定题面与 surface，产出 {域 | 低置信} 可测试决策；判据来源必须可追溯到域语义词表/描述（与 data-model 同源，单一权威）。
- **FR-002**: 低置信或判定缺失时系统必须回退到 0046 既有模型自选 + 单跳重路由路径，行为等价于 0046 ON 态。
- **FR-003**: 首跳命中率必须能在无模型参与下被单测/表测判定（标注判据集），且判据集文件入库（长期资产，非 .tmp）。
- **FR-004**: 任何路由机制的 token 开销必须并入既有 usage 事件聚合，不得旁路计量、不得新增事件。
- **FR-005**: 本单不得改变：C-A/C-B 契约（零 diff 保持）、off 态字节级等价锚、S1–S9 语义、审核链、策略表授权面、归因枚举（AI-3 观测性）。
- **FR-006**: 出口取证必须 ≥3 轮真栈、按 F-1/F-2 判据出表，错域率与放大按冻结协议判定；G2b 两轮假设即停适用于机制参数迭代。
- **FR-007**: 路由决策可观测：命中/回退/兜底救回三态经既有计数器区分（不新增冲突 label）。
- **FR-008**: 判据集与 eval 集分离：机制验收用扩展标注集（≥30 题面，含 eval 15 例的改写变体与未见于 eval 的跨域混合题），验收线见 US1#2；frozen eval 只作出口门（防拟合纪律，0046 round-2 教训入册）。

## Success Criteria *(mandatory)*

- **SC-001**: 三轮真栈：错域率每轮 ≤6.7%（**题级**，MJ-1 裁决口径）∧ 放大 med ≤1.5× ∧ p95 ≤2.5×（F-1），同批 ai-eval/rag/pref（B3 唯一口径=**run 级通过例数中位**对 ≥3/5，MJ-3 裁决，已回写冻结件）无回退（F-2）。
- **SC-002**: 标注判据集首跳 ≥90%，且该集的构建（题目+期望域）入库可复审；判据实现与词表同源可追溯（G3 自检记录在案）。
- **SC-003**: 0046 全等价/安全锚（S8①②、S1–S9、双 digest、C-A 零 diff、off 默认）在本单最终 head 全绿；`make verify` 全绿。
- **SC-004**: 审查链无 blocker 出闸；G5 台账随单（本单新增缺陷/偏差全列）；达标后"默认翻正 + v1.4.0"作为 human 门选项呈报（不预设）。
- **SC-005**: 顺手账 §10.35① 已在分支收口（guard 摘要测试不再再生旧 change 目录，全套件复验）。

## Measurement Baselines

引用不重定义：0045 `contracts/eval-freeze.md`（含 B3 重冻结行）、0046 `EVAL-GATE` 三轮基线（OFF 93.3/83.3、ON 93.3/90.0/90.0、错域 55%、放大 med 0.76×/p95 3.12×、ON 中位 prompt 3,543）、`scripts/split_amplify.py` 为放大/判定工具基线。本单新增面：标注判据集（新文件，入库）。


## Gates & Release Record（0047 出口 human 裁决，2027-01-02；lead 记录）

**Release 定性：`AI-AGENT-SPLIT-01B-R1` = 默认翻正合入 main（B1-a：`AI_AGENT_SPLIT` 默认 true）+ C-B 载体发布（B2：`contracts/ai v1.4.0`，`cb/split/` 新目录，冻结 7 场景/loader 零触碰；`events.schema.json` additive：`tool_call/tool_result` 分支 optional `agent` 枚举，required/additionalProperties 零变化，draft/usage/error 未触——delta 自由形状走 wire-mapping/scenario）。**

- 出口证据（官方三轮 r4–r6，修复后镜像，EVAL-GATE.md）：题级错域 **0/15 ×3**（hit=24/lowconf=6/rescued=0 ×3）；放大 **med 0.78–0.79× / p95 1.34–1.61× ×3**（amplify exit 0）；ON 中位 prompt ≤3.4k；ai-eval ON 90–93.3%（失败例双向对称=模型漂移；结构组零失败）；rag 5/5；pref B3 run-中位 ON=4（OFF=3）。
- 出口 human 裁决：Q1-i（MJ-3 范围）=三臂原形**除 turn-notes 重注入外**逐字段（notes 缺席时严格原形，双态钉测）；B1=a 立即翻正（false 回退位保留 S8① 锚）；B2=随翻正发 v1.4.0（跨仓 L1.4 通知 brief：`cross-repo/carrier-notice.md`）。
- 过程账（诚实面）：发现轮 r1–r3 暴露 pref 子域降级（G5#7 结构根因+修复+官方轮复证 2→4）；pref r3 记账失真按 MJ-1 更正（3/2/3，r2 唯一 FAIL）；防拟合补强=词表冻结后 blind 12 题 **41/42**（唯一 miss 不回改词表，泛化正向证据；heldout 共设计缺陷如实入账 SC-002 定性）。
- G5 台账 10 项（含 #5 56MB 二进制再犯自纠、#8 image-verified 措辞失真、#9 翻正宣称先于代码的整段无码违例——当场抓出真实现+更正提交、#10 "schema 零改动"未证假设被结构 diff 证伪——自纠为两分支 optional agent 枚举并同步全部措辞；全表见 review 目录 DECISION-PACKET A2，数值折叠于本节）。
- 独立审查：PRE-REVIEW 两轮（0/3/8 → APPROVE 0/0/2 闭）；CODE-REVIEW 一轮（0/3/8：MJ-1 记账更正、MJ-2 词表碎片剔除+blind 层、MJ-3=Q1-i 裁决；MN-1..8 全闭）——delta 复审见 tasks T020 追记。
- 观察窗（运维注记）：默认 ON 出厂首周关注 `mall_ai_agent_preroute_total{outcome}` 之 rescued（不服从率）与 denied 族（0044 观察期沿用，不新增豁免）；**默认面正式三轮复证（当前默认出厂证据=opt-in 壳层三轮 + 默认位 15 题冒烟，delta-review MN-N4）列首周关注项**；回退=单 env。
- **观察窗复证记录（OBS-W1，2027-01-02 root 执行，pilot §10.41）——首周关注项闭合**：
  - **默认面正式三轮（rD1–rD3）全门 PASS**：题级错域 0/15×3；放大 med 0.78/0.77/0.80× ∧ p95 1.68/1.58/1.31×；ON 绝对 med prompt 3383/3383/3208；ai-eval 28/30×3（结构组 4 例全 2/2×3）；rag 5/5×3；pref B3 run-中位 4/3/3（rD3 其一跑因日预算撞线 429 中断按非判定失败处理，补跑 4/5 替代，九跑留档披露）。接线=容器 env 空串→`config.go:785` 视为未设置→代码默认 true（`docker exec` 实证），与 opt-in 壳层（env="true"）区分；OFF 臂同轮配对 27/28/27。逐值与出口轮 r4–r6 同带（hit=24/lowconf=6/rescued=0 计数形态逐轮一致）——翻正未引入回归。绑定 mall-ai `38d19aa`（被测代码=`41dd4d1`，其后仅文档提交，非 doc diff=0 实证）。
  - **rescued/denied 抽查 PASS**：rescued=0（不服从率 0/30 turn×3）；misroute 全窗 0；guardrail denied 族（`mall_ai_guardrail_{input_annotations,output_interceptions,action_denials}_total`）全窗 0 增量；ON 输出无脱敏残留/围栏泄漏（grep 0）。首周关注项以本窗三轮实测闭合，转入常规观察（回退=单 env 不变）。
