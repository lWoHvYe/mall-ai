# Research: 错域修复·确定性预路由（AI-AGENT-SPLIT-01B）

> 判据/数值单源在 spec 裁决表（F-1/F-2）与 0046 冻结件，本文只记机制决策与证据链，不复定义阈值（G3）。

## R-1 分类器机制选型

**Decision**: 纯函数表判分类器 `classify(surface, text) → (Domain, confidence, basis)`：每域一组语义关键词/正则（购买/订单/售后/营销/经营…），知识面负例表（政策/规则/怎么/物流时效类）优先短路到"entry 知识面（无锁）"，多域命中且分差不足或全零 → `lowconf`。零模型调用、零嵌入、零 IO。

**Rationale**: §10.34 三候选中 A 唯一同时满足：放大零成本（F-1 p95 门对额外调用敏感）、完全可单测（SC-002 表测）、可追溯词源（防拟合审证面）。0046 三轮数据表明错域集中于**相邻域语义混叠**（product↔order、ops↔marketing），恰是词表可判的形状；而"拿不准"正是 0046 已定义的 NO_MATCH 场景，交低置信回退无损。

**Alternatives considered**: B 嵌入检索式（泛化上限高，但每 turn +1 IO 与语料维护面，且 embedding 面在 admin 题增益不明——留作 5c 候选）；C 题面预消歧（+1 模型轮，与放大门直接冲突，spec Q1 已排除）；直接改 entry prompt（0046 round-2 实测 55% 更差，G2b 停过，不再作主线）。

## R-2 默认形态与开关

**Decision**: 预路由挂载点=services 装配（`buildSplitADKAgent` 内构造 wrapper agent），`AI_AGENT_SPLIT=true` 时默认启用；`AI_PREROUTE=off` 显式逃生回 0046 ON 原形。默认 off（`AI_AGENT_SPLIT=false`）路径**零字节扰动**（S8① 保持）。

**Rationale**: 双开关保留三层对照测量能力（off / on+原形 / on+预路由），出口门可用同轮数据直接对比"修复贡献"；逃生面是发布纪律（0044 护栏开关先例）。

**Alternatives**: 只随 split 一个开关（丢对照位，逃生粒度粗，否）。

## R-3 词表单一权威与对账

**Decision**: `domainLexicon` 为唯一新增数据表（services/preroute.go），**对账断言**（单测）：①每域词条非空且互斥冲突白名单化（歧义"活动/优惠券"=marketing vs "活动价商品"=product 以正则上下文消歧——规则本身入库注源）；②桶表每个键的域必须在 lexicon 有 ≥1 词根锚；③知识面词（政策/规则/保修条款…）不得出现在任何域词条集（防知识面被抢锁）；④`request_admin_review`/审核链词汇不入表。

**Rationale**: G3 自检 + Q1' 0046 裁决沿用（知识面留 entry）。对账断言让"词表-桶表-描述"三角漂移变红。

**Alternatives**: 从 domainDescriptions 自动抽词（分词质量不可控，判据噪声源，否）。

## R-4 执行三层（引导→锁→网）

**Decision**: ①**指令注入（载体=已核框架事实，PRE-REVIEW MJ-2 修复）**：`ChatModelAgentMiddleware.BeforeAgent(ctx, runCtx)` 每次 agent run 执行且可改 `runCtx.Instruction`（eino v0.9.24 chatmodel.go:815–825 源码实证；构造期常量通道**不可**承载 per-turn 值——原"复用 domainInstructionSuffix"设想作废）。实现=预路由 handler（挂既有 per-agent 链）在 BeforeAgent 读 ctx 锁值，追加"本轮预路由已定域 X（勿改选）"；零历史污染、零重建、装配单点不变。锁内子域协议后缀同步收窄（仅"非本题域"才 NO_MATCH_HINT；"域内查询为空"如实作答不 hint——MJ-1 裁决线②，仅锁态生效，lowconf/未锁=0046 原后缀逐字段原形）。
②**turn 锁**：同值经 ctx（新 key，模式=draftSink 既有通道；穿透预警锚沿用 0046 R-4③，锁 key 断言同批入 T008 用例族）传入 runtime，`boundedTool` 在 `lock≠"" && 本域≠lock` 时不执行子 agent，返回工具级纠偏文本（"路由锁定 X，请调用 X"），计入 `outcome=rescued` 观测（单位=越锁**调用**次数，MN-1 口径）。**纠偏上限 n=2**（plan 定死，D-4 数值入册）：同 turn 第 3 次越锁=解锁 fail-open 回 0046 原路径（防纠偏循环成放大尾部来源）。
③**网**：锁内域仍 NO_MATCH（=真跨域信号，收窄协议后）→ 0046 单跳重路由照常；`lowconf` → 无锁=0046 原形。

**Rationale**: 纯注入有不服从残余（模型自选仍可能错）；纯 bypass 需重建归因/会话/事件面（S1–S9 全冒险，否）。三层组合改动最小且每层可独立关掉做消融。

**Alternatives**: 直接程序化调用锁内域工具、跳过 entry 首跳轮（省 1 轮放大更好看，但绕过 parent runSession 的会话记录与归因通道=违反 0046 已钉事实，风险面大，留 5c）；ToolsConfig 每轮裁剪=ADK 不支持（0046 D2 已证）。

## R-5 观测与计量义务

**Decision**: 新计数器 `mall_ai_agent_preroute_total{outcome=hit|lowconf|rescued}`（单点注册，防双注册纪律）；既有 `mall_ai_agent_misroute_total{from,to}` label 集不动（FR-007"不新增冲突 label"）。分类器自身零 token；被拒调用的纠偏文本帧计入既有 usage 聚合（无旁路，FR-004）。

**Rationale**: 三态可分=US4 判据；rescued 率高=词表/注入不同步的信号（诊断位）。

## R-6 D 备选（模型面复测）协议

**Decision**: 触发=A 两轮假设不达（G2b）；执行=AI_MODEL 切 key 池内更强模型（reasoning 类）**双侧同模型重跑基线**（OFF 对照必须同轮同模型），放大仍按 `scripts/split_amplify.py` 同题配对口径；结果单独成节入 EVAL-GATE，不与 chat 面数字混表；成本/延迟如实记录，云侧 N/A 口径不变（本机可复现≠云验证）。

**Alternatives**: 混轮对比（不同模型两侧——违冻结口径，否）。

## R-7 出口取证协议

**Decision**: ≥3 轮真栈（§10.36 三轮口径），每轮=ai-eval -repeat 2（含逐题 misroute+preroute 计数差仪表——reviewer 建议采纳，rescued 题面归因不再回日志刨）+ rag + pref（B3 唯一口径见 eval-freeze B3 行，MN-D1 引用位收敛）+ 计数快照 + `split_amplify.py` 配对（OFF/ON 同轮重建，容器计数断裂规避=usage 事件级法）。全部工件 `.tmp/review/AI-AGENT-SPLIT-01B/`，数值折叠进 Release record 预稿。

## R-8 防拟合协议（本单最大治理风险的机制化）

**Decision**: 判据集 `deploy/eval/domain-route-cases.yaml` 头部注记构建法并入库：①eval 15 例原文（门用，不计入验收 90%）；②**同域改写变体**（人工语义改写，非词面复制）；③**跨域混合/边缘题**（eval 未见过形状，含闲聊拒判、多轮指代、知识面误触）；held-out 判定=②③≥30 题面首跳 ≥90%。词表 PR 审查义务：任何词条若为 eval/判据题面的 n-gram 复制（≥8 字连续）→ PRE-REVIEW 必须质询（防照题写表）。

**Rationale**: 0046 round-2"拟合单轮噪声"教训的直接机制化；判据集成为长期回归资产（后续翻正复测零成本复用）。

## R-9 与 0046 资产的关系

**Decision**: 0046 全部测试族/锚/工件视为回归基座（本单最终 head 全族必须仍绿）；`EVAL-ON3` 的 55% 错域与 `AMPLIFY.txt` p95 3.12× 即本单的"前测基线"，后测同格式对照成表。§10.35① 顺手账已在本分支先行收口（commit 在案）。
