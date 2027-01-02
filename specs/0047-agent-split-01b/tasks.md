# Tasks: 错域修复·确定性预路由（AI-AGENT-SPLIT-01B）

**Input**: Design documents from `specs/0047-agent-split-01b/`
**Prerequisites**: plan.md（D-1..D-7）、spec.md（F-1/F-2/F-3 冻结 + Q1=E/Q2=授权）、research.md（R-1..R-9）、data-model.md（B1–B9 矩阵）、contracts/cb-preroute-observation.md、quickstart.md

**Note**: 高风险面（模型/路由/工具行为，AGENTS §4）：红测试先行、两闸独立审查、真栈三轮取证、human 门齐备。`[P]` = 分文件可并行。

## Phase 1: Setup & Gates

- [x] T001 基线锚定：`go test -count=1 -run 'TestEquivalenceBaselineSnapshot|TestGuardGoldenBaseline' ./internal/ai/runtime/ ./internal/services/ai/` 复验 exit=0；`.tmp/review/AI-AGENT-SPLIT-01B/BASELINE.md` 记录起点 head + 0046 前测数字（EVAL-ON3 misroute 16/29、AMPLIFY med 0.76×/p95 3.12×——从 spec Release record 转录，含指针）；§10.35① 已收口 commit 指针登记
- [x] T002 `internal/platform/config/config.go` + `agent_split_test.go`：`AI_PREROUTE`（默认启用∈split-on 内；`off`=0046 ON 原形，LookupEnv 语义对齐 AI_MISROUTE_MAX 纪律）+ `internal/platform/metrics/metrics.go` 注册 `mall_ai_agent_preroute_total{outcome}`（单点注册，label 集 per contracts §1 且 outcome 枚举以 data-model.md `§4 观测计数器.outcome` 为唯一源；`mall_ai_agent_misroute_total` 定义零改动断言入测）
- [x] T003 [P] `specs/0047-agent-split-01b/checklists/split-review.md`：沿用 0046 CHK001–017 框架 + 本单新增审查位（R-8 防拟合专审词条来源、B2 三方对账强度、锁 fail-open 面、D 备选触发合规性）
- [x] T004 [reviewer] PRE-REVIEW（终稿全工件 + spec 裁决表 + 本 tasks，独立上下文只读）：findings 清零进 T005
- [x] T005 [human] 批准 spec/实施启动（PRE-REVIEW 后、实现主体前）

## Phase 2: Foundational（红先行）

- [x] T006 [P] [US1] 判据集资产 `deploy/eval/domain-route-cases.yaml`：头部 R-8 分层构建法注记；`gate` 层=eval 15 例原文（仅门用）；`heldout-rewrite`+`heldout-mixed` ≥30 题（含 0046 三轮错域形状：product↔order、ops↔marketing 相邻混叠、多轮指代、知识面误触、闲聊拒判）；期望域取值以 data-model.md `§5 判据集文件.expect` 枚举为唯一源（`entry-knowledge`/`lowconf-allowed` 两态语义同表）
- [x] T007 [US1] 红灯组 A（表测面，先于实现）`internal/services/ai/preroute_table_test.go`：`TestPrerouteJudgementSet`（读 T006 集跑 classify 纯函数：heldout 首跳 ≥90%；gate 层仅报告不判死）、`TestPrerouteLexiconCrossCheck`（R-3 四条对账：每域非空锚/桶表键覆盖/知识面词 ∉ 域词条/审核词汇不入表）——红（`classify` undefined）
- [x] T008 [US1] 红灯组 B（执行面，先于实现）`internal/ai/runtime/preroute_test.go`：`TestPrerouteLockEnforcement`（锁定期越锁伪工具调用=工具级纠偏、子不执行、回调计数、done 不受扰）、`TestLockNoMatchReroute`（锁内 NO_MATCH→0046 单跳网照常救回，S5 语义回归）、`TestLowconfParity0046`（无锁=0046 事件面逐字段原形）、`TestPreroutePanicFailOpen`（nil/panic 输入→lowconf 路径）——红

## Phase 3: User Story 1 — 首跳选域正确（P1）

- [x] T009 [US1] 实现 `internal/services/ai/preroute.go`：`domainLexicon`（唯一权威，词条注源；歧义规则上下文正则+注释溯源；低置信 margin 阈值入表注源，由判据集验收兜底（A4）+ `knowledgeBlocklist` + `classify(surface, text) (runtime.Domain, string, string)` 纯函数（recover→lowconf fail-open）；使 T007 转绿
- [x] T010 [US1] runtime 锁执行 `internal/ai/runtime/agent_split.go`：`SplitConfig.PreRoute`（期望域+conf）经 ctx 注入；`boundedTool` 锁臂（`lock≠""&&b.domain≠lock`→不执行、纠偏文本与拒绝语义 per data-model.md `§3 turn 锁.lockDomain`/`§3 turn 锁.锁违规调用`；NO_MATCH 网不变）+ 越锁回调（services 计 rescued）；使 T008 转绿
- [x] T011 [US1] 装配 `internal/services/ai/domain_agents.go` + `service.go`/`agent.go` Deps 接线 + `cmd/ai/main.go`：装配层注入（无新 agent 类型，A3 名称统一）——classify 结果经 entry 指令后缀（复用 0046 单源通道）+ ctx 锁 + 三态 metrics hook（hit/lowconf/rescued）+ `AI_PREROUTE=off` 旁路（B6，钉名 `TestPrerouteOffParity0046`：off 位事件面/计数面与 0046 ON 原形逐字段比对）；服务级用例（红先行分类注记）：越锁 wire 证据 + 低置信原形比对

## Phase 4: User Story 2 — 放大双阈值（P1）

- [x] T012 [US2] 计量义务核验：纠偏文本帧/注入后缀计入既有 usage 单事件聚合（B 矩阵 S4 复用 + 新增断言：rescued turn 的 usage 无第二事件）；`scripts/split_amplify.py` 零改动直接可用（契约 §1 消费位）
- [x] T013 [US2][P] in-process 时延/门回归：`MALL_AI_SPLIT_LATENCY=1 TestSplitLatencyGate` 含预路由臂仍过 +10%（脚本模型）；本单不新增独立时延门（引用 0046 T013 口径）

## Phase 5: User Story 3 — 默认面与既有安全零回退（P1，安全承重）

- [x] T014 [US3] 0046 全族回归：S1–S9/钉名族/双 digest/off 特征化（B7）/`TestSplitVisibleParity` 全绿 + `make verify`（含 eval-guardrails）exit=0；`AI_AGENT_SPLIT` 默认值零改动断言（config 测）
- [x] T015 [US3] 授权面自证：锁决策不消费归因（grep 断言入测试注记）；跨面域不可达在预路由下仍由双表成立（B2 对账 + 既有 sentinel 复跑）；`AI_PREROUTE=off` 对照位数值留表（消融）

## Phase 6: User Story 4 — 可观测与三轮出口取证（P2）

- [x] T016 [US4] 真栈重建（quickstart §3；docker-config/stack.env/RAG 索引/目录种子按需）+ 确认 `preroute_total` 上线快照非空〔实证：seed 重放自 gin 仓路径（mall-ai 无 deploy/seed——路径纠偏入账）；RAG 首建踩到 hash/256 残留态，全清重建 openai@1024 后 rag 5/5；COUNTERS-on-r1 hit=54 非空〕
- [x] T017 [US4] 出口门 3 轮（R-7 冻结协议）：每轮 OFF/ON 配对 ai-eval(-repeat 2，**含逐题 misroute 计数差仪表化——`cmd/ai-eval` 扩展 per-case 快照对，MJ-1 题级取数的机制承接，红先行**) /rag/**pref（B3 唯一口径：每门轮 3 次 run 取通过例数中位对 ≥3/5——MJ-3 裁决 i，eval-freeze 已同文钉死）**/misroute+preroute 快照/`split_amplify.py`；G2b：预路由参数迭代两轮假设不达→停，触发 R-6 D 备选（同模型双侧重基线）或如实呈报"继续 opt-in"；**防拟合轮间账（MN-8）：每门轮 commit `domainLexicon` 快照 hash + 与上轮 diff 入 EVAL-GATE，轮间增词须溯源注记（照 eval 残余失败题补词=拟合，T020 必审）**；工件 `.tmp/review/AI-AGENT-SPLIT-01B/EVAL-GATE.md`
- [x] T018 [US4] 最终 head 电池：`make verify` + services seam ×2 + `-race` 全包 + S9-CDC 复跑 + 双 digest + latency + `git diff origin/main..HEAD -- contracts/ai/api contracts/ai/proto` 恒空 → `FINAL-HEAD.txt` 绑 head

## Phase 7: Polish & Cross-Cutting

- [x] T019 [P] `specs/0040-ai-runtime-v2/matrix.md` AgentAsTool 行追加预路由修订注记（验证面=实际面口径，引用本单 B 矩阵与门轮数据指针）；G3 单一来源自检（判据数字/词表/开关各唯一定义点清单入 commit 注记）
- [x] T020 [reviewer] CODE-REVIEW（独立上下文，重点：R-8 防拟合实况审查——词条与题面 n-gram 复制检查、B2 对账判别力、锁 fail-open 路径、三轮数字与宣称一致性）；findings 全闭环
- [x] T021 [human] 出口门：呈报三轮表 + （达标）"默认翻正 + v1.4.0 载体"选项 / （未达标）继续 opt-in 定性——判据不重开（§10.36），G5 台账随单
- [x] T022 writeback（按 T021 裁决）：configuration `AI_PREROUTE` 行 + specs/README + README + open-work（5b 收口行、判据集长期资产注记）+ pilot 出口记录（mall-governance，提权单文件追加）+（若翻正获批）T014-of-0046 遗留载体批（events.schema agent 字段 + cb/split 场景 + 重放测试 + tag v1.4.0/BINDING 自携）
- [x] T023 收口：`/speckit-converge`、真栈拆除 + `stack.env` 绞碎、`.tmp/review/AI-AGENT-SPLIT-01B/` 按 §7 清理（数值已折叠）、终报告（live §4 格式）〔收口：converge 0 findings（tasks 未追加）；最终电池 @457bec7 全绿（FINAL-HEAD-0047.txt，含 C-A 0/历史无根级 blob）；main=a6f91da 已验；tag contracts/ai/v1.4.0 已推；pilot §10.38 已登记；真栈已拆、stack.env 绞碎、review 目录按 §7 清理〕

## Dependencies（执行序）

```
T001 → T002/T003 → T004(PRE-REVIEW) → T005(human) → 红组 T006–T008 →
T009 → T010 → T011 → US2/US3（T012–T015）→ US4 真栈（T016 → T017 → T018）→
T019 → T020(CODE-REVIEW) → T021(human) → T022 → T023
```
- 并行位：T006∥T007 文件分离但 T007 依赖 T006 集存在（顺序写）；T012∥T013；T014∥T015。
- US 依赖：US2/US3 的测量依赖 US1 装配完成；US4 三轮依赖 T016 栈重建。

## Implementation Strategy

- **MVP**：T001–T011（表测 + 锁执行 + 装配全绿，0046 族无红）即可演示"首跳修复"。
- 增量：US2 计量 → US3 零回退 → US4 真栈三轮（本单价值出口=门数字）。
- 纪律：每批 commit 前核 `git show --stat` 与测试结果（G1）；红/绿分类如实注记；G2b 两轮即停；G5 台账随单。
