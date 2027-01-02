# Open work — SPEC-0040 / AI-RUNTIME-V2-01 known-gaps snapshot（2027-01-01；Release `AI-RUNTIME-V2-01-R1`）

> **视图/快照，不是行为权威**；权威行为见 `specs/` canonical 与 `docs/adr/`。本快照按 SPEC-0040 clarify A 完成 known gaps 分类（owner=lead；expiry=对应阶段 Release），并记录阶段 1 交付边界。不建执行台账；后续阶段 change 可更新本快照一次。

## 阶段 1 继承并由验证基建承担

- SPEC-0009 #1（limiter 仅 noop，Redis window 无直接测试）→ 阶段 1 Release `AI-RUNTIME-V2-01`
- SPEC-0009 #2（usage 测试依赖 Redis）→ 阶段 1 Release
- SPEC-0009 #3（失败隔离无故障注入）→ 阶段 1 Release
- SPEC-0007 #4（失败隔离无故障注入）→ 阶段 1 Release
- SPEC-0006 #1（draft_cart Redis Get/Complete 无直接测试）→ 阶段 1 Release
- SPEC-0006 #3（除 draft_cart 外读取工具超时/上限/失败隔离无直接测试）→ 阶段 1 Release

## 阶段 1 继承 gaps 的关闭证据（2027-01-01；human T046 已确认关闭并更新 §9）

| Gap | 关闭证据（本地测试；非 live） | 状态 |
|---|---|---|
| SPEC-0009 #1 | `TestRedisLimiterWindowLimitAndFailClosed`（真实 Redis：limit/window、第三请求拒绝、TTL、无效用户、Redis 断开 fail-closed） | closed 2027-01-01（Release `AI-RUNTIME-V2-01-R1`） |
| SPEC-0009 #2 | `TestRedisUsageStore` 在 `TEST_REDIS_ADDR` 下实际运行；新增全局 usage 增量/no-op/TTL 断言 | closed 2027-01-01（Release `AI-RUNTIME-V2-01-R1`） |
| SPEC-0009 #3 | `TestChatFaultInjectionStopsBeforeModelWithoutSideEffects`（limiter/usage/session/熔断故障在模型前 fail-closed、零事件/零会话/零模型调用）与 `TestChatModelFailureEmitsSafeErrorWithoutFakeState`、`TestChatUsageWriteFailureDoesNotBreakTurn` | closed 2027-01-01（Release `AI-RUNTIME-V2-01-R1`） |
| SPEC-0007 #4 | 同上服务故障注入；另运行 gin BFF `TestAIChatMapsAIStreamUnavailable`（AI 不可用被隔离为主链路外错误，BFF 测试通过）；README/验收记录仍按 `AC-AIC-21` 回归 | closed 2027-01-01（Release `AI-RUNTIME-V2-01-R1`） |
| SPEC-0006 #1 | 既有真实 Redis 直测 `TestCartDraftRequiresSuccessfulTurnAndAllowsPriorDraftConfirmation`（Get/Complete、跨用户/无 done/无 turn 绑定拒绝、done 键副作用检查）在阶段 1 最终 Redis 套件中运行通过 | closed 2027-01-01（Release `AI-RUNTIME-V2-01-R1`） |
| SPEC-0006 #3 | `TestReadToolsEnforceResultCaps`、`TestReadToolsSetDeadlineAndPropagateDependencyFailure`（客户/管理员读取工具与 knowledge：5s/8s deadline、page/limit 上限、依赖错误传播）；`TestDraftCart*` 覆盖 5s 预算与失败关闭 | closed 2027-01-01（Release `AI-RUNTIME-V2-01-R1`） |

> 这些仍是本地/非 live 证据；不改变 fixture C 豁免与 §12-4 A known limitation。human 2027-01-01 确认关闭全部六项，canonical SPEC-0006 v1.2.1 / SPEC-0007 v1.2.2 / SPEC-0009 v1.0.1 §9 已同步。

## 顺延对应阶段（不在阶段 1 关闭）

- SPEC-0006 #2（HITL Check/Resume 并发/SAVED 后 meta/owner 清理）→ 阶段 4 Release（`AI-HITL-V2-01`）
- SPEC-0006 #4/#5（admin BFF CompleteCartDraft/campaign 入口未定义；admin 工具权限来源/暴露面）→ 后续 BFF/权限 change
- SPEC-0007 #1（timeout/长度/TTL/20 覆盖）→ **closed 2027-01-01**（Release `AI-STREAM-V2-01-R1`）：边界覆盖测试 `TestChatRejectsTooLongMessage` 长度、turn TTL/并发 + 20 条上限负例经真实 Redis seam、`TestC4TurnDeadlineWinsOverToolBudget` 超时语义；T030 独立 CODE-REVIEW PASS 与 T032 human Release 已确认（本地/fake 非 live）。
- SPEC-0007 #2（偏好加载失败静默契约）→ **closed 2027-01-01（Release `AI-SESSION-V2-01-R1`，SPEC-0043）**：fail-open 契约 + 观测点（Q3；`mall_ai_preference_load_failures_total` + warn；WRONGTYPE 注入测试；CODE-REVIEW APPROVE 链在案）。
- SPEC-0007 #3（usage 日切/全局并发口径）→ **closed 2027-01-01（Release `AI-SESSION-V2-01-R1`，SPEC-0043）**：UTC 自然日 + 软限额 + turn-start 日归属（Q4；`TestUsageDayAttribution` 跨日注入）。
- SPEC-0007 #5（真实模型 live context eval/UAT/第二客户 live）→ follow-up；按 §12-4 A 为 known limitation
- SPEC-0007 #6（session-reuse residual；SPEC-0039 停止后重登记）→ **closed 2027-01-01（Release `AI-SESSION-V2-01-R1`，SPEC-0043）**：服务端 scope 强制重键（AI-SS-01..06 入 SPEC-0007 v1.4.0；20 条/TTL 断言重写为 scope 存储版 `TestScopeWindowCapsToMaxMessages`，强度不降）。
- SPEC-0008 #1–#4（reconcile/provider recovery/index 保留/RAG 失败隔离）→ **已随阶段 6 `AI-RAG-PIPELINE-01-R1` 全部关闭**（见下方阶段 6 记录）
- SPEC-0010 #1–#6（OpsBrief 测试/webhook/DLQ/锁/links）→ 独立 OpsBrief change（阶段 5 以 opt-in 合入收口，未承载该批债——见下方阶段 5 记录）
- SPEC-0011 #1–#3（feedback Redis 汇总/preferences 真 Redis/失败隔离）→ 阶段 2/5 对应 change；preferences 面已随 B3 重冻结协议更新判定法，本体债转 5b/独立 change

## 阶段 1 完成记录与剩余后续

- **Released**：SPEC-0040 v1.0.0 / Release `AI-RUNTIME-V2-01-R1`（human 2027-01-01 批准）。mall-ai main merge `d2dbf53`（branch HEAD `6cd9a1b`），gin main merge `19c82d91`（branch HEAD `2923f03d`）。Release record 见 `specs/0040-ai-runtime-v2/spec.md`。
- 实现/验证/独立代码审查/事后独立设计审查已完成；findings 已修复或记录；reviewer-owned checklist 18/18 已补记（retrospective）。
- 升级前 fixture 录制/replay 由 human clarify C 明确豁免；live provider 证据按 §12-4 A 为 known limitation；不得声称为已验证。
- RAG 管线迁移按 §12-5 决定“做”，排期阶段 6，不在阶段 1。
- **T040 human waiver**：human 2027-01-01 明确豁免缺失的实施前独立设计审查，接受 retrospective design review 作为缓解；未声称实施前预审已执行。
- **T046**：human 2027-01-01 确认关闭六个继承 gaps；canonical §9 已同步。
- **T037**：已完成——`.tmp/review/AI-RUNTIME-V2-01/` 已按 AGENTS 清理（Release record 保存关键证据；证据目录不提交），最终任务状态已更新。
- **T034 演练 N/A 已记录**于 runbook §4：无可用非生产集群；仅本地测试/runbook 核对，未伪造 cluster drill。

## 阶段 2（`AI-STREAM-V2-01-R1`，2027-01-01）后续记录

- **阶段 4 前置义务（CODE-REVIEW F1）**：`tool_result.summary` 工具自带摘要的信任边界现为约定+测试；生产工具当前均不携带 summary 字段（透传分支仅场景演练）。阶段 4 引入产生端前必须补工具面规则/断言（owner lead / expiry 阶段 4 spec）。
- **硬化 follow-up（F4 nit）**：BFF 对空 turn_id 事件按样转发不修复——provider 从不产生、CDC 无此输入；如未来需硬化，回契约/行为讨论。
- **真栈验证后续**：storefront v2 E2E 以本地 v2 bundle + 自包含 route-mock 同 head ×2 通过；VM UAT 栈恢复后做一次全链断言重定（真实 SSE 经 BFF + 非 AI 旧 spec 回归），属部署观察项，不阻断本 Release（SPEC-0041 Release record 已披露）。

## 阶段 3.5（`AI-GUARDRAILS-01`，SPEC-0044）后续记录


- **F1 CLOSED（随 `AI-GUARDRAILS-01-R1` Release 定格，2027-01-01）**：`tool_result.summary` 信任边界由 SPEC-0044 Q3=a 同框架定稿——动作面全部工具经代码策略表 gate（结构化 denied、0 副作用），工具自带 summary 不作为任何授权/信任输入（服务端注入的 subject/审计载体权威，AI-3）；上方"阶段 4 前置义务（CODE-REVIEW F1）"已关闭。实现锚点：`guardrails.TrustSummary`（短纯文/计数式摘要白名单+坏形态拒绝）已在 `toolResultSummary` 事件产生前把关，伪造/超长/markup/URL 摘要回退服务端计数摘要（`TestToolResultSummaryTrust`/`TestToolResultSummaryPassThrough`/`TestTrustSummary`）；冻结 C-B 场景摘要（"七天无理由"/"3 条售后"）为合规短纯文，透传语义不变。
- **直通时延门口径更名**：SPEC-0044 起阶段 2 Q1 时延门复跑称"直通时延门（阶段 2 Q1 口径）"，护栏开启面判据为端到端 p95 劣化 ≤10%（`TestQ1GuardrailLatency`，Q6=a）。
- **known limitations（随 Release record 披露）**：live provider 证据 N/A（§12-4 A 同口径）；规则词表为首发版本（发布=改代码，无热更面）；denied 观察期——动作 gate 拒绝语义上线后首周关注 `mall_ai_guardrail_action_denials_total` 误拦。

## 阶段 4（`AI-HITL-V2-01-R1`，2027-01-02）后续记录

- **FR-012 观察项已验证关闭**：checkpoint/resume 重放对 denied 计数与 GD-IN 命中计数实测 delta=0（`TestReplayCounterIdempotence`/`TestReplayAnnotationCountersStable`），无需去重；pilot §10.27 移交观察项落地为"已验证无此问题"。
- **新观察行**：completed_without_interrupt 后 action claim 悬挂属现状 fail-closed 语义（无孤儿 checkpoint，action 需人工重发草案）；`ai:hitl:*` 值形态换代披露入 configuration.md；C-B tag `v1.3.0` 与分支 negative.yaml 改述的注释性差异已在 BINDING 登记（未来 minor 吸收）。
- **继承观察期（0044）**：denied/词表误拦首周观察继续，审核运行同面复用不新增豁免。
- **下一步**：阶段 5 及以后排期由 human 决定；本单无新增治理欠账。


## 阶段 5（`AI-AGENT-SPLIT-01-R1`，2027-01-02）收口记录

- **定性**：opt-in 合入 main（`AI_AGENT_SPLIT` 默认 off，等价锚 S8①②全绿）；**split-on 未 Release**。量化依据（三轮真栈，工件在会话 review 目录，收口后按 §7 清理，数值已折叠进 spec Release record）：错域率 55% > 6.7% 门；放大 med 0.76× 过 / p95 3.12× > 2.5× 门；单 turn 中位 prompt 3,543 ≤ 6.5k 过。
- **5b 出口条件（B2 授权记账）**：错域率 ≤6.7% 且放大双阈值过（候选路径：检索式预路由/题面预消歧/更强模型面复测）；达标后方可议默认翻正 + `contracts/ai v1.4.0` 载体发布（B5 缓发对子项）。
- **pref 门重冻结协议（B3）已回写** 0045 `contracts/eval-freeze.md` §1：同题最佳-of-3 取中位再过 ≥3/5 阈（活模型摆动实证：OFF 侧 2/5~3/5）。
- **G5 缺陷台账（并入 R1 定性，6 项）**：归因范围收窄（B4 追认）/customer 面 marketing 幻影域（已修+R-1 记账）/S2 落库-可执行分层/历史 12MB blob（filter-branch 全清+强推，SHA 平移注记在案）/services 偶发红×2 已定位修复（harness 1s 窗 ×split 多往返；splitSvc=30s，负载×3 绿）/MJ-4 split-token+entry-echo 残留声明。
- **gin brief 状态**：`cross-repo/bff-ai-timeout.md`（1s 客户端超时 + Start 竞态）owner=root/gin，本单未触碰；到期=阶段 5 出口记录，现转 5b 持续跟踪（mall 侧栈已收拆）。**2027-01-02 OBS-W1 闭合**：gin 修复已合入（merge `8e62e406`），真栈 UAT E2E 同 head×2 绿（4 例×2，见 0045 spec 观察窗复证 addendum / pilot §10.41）。
- **下一步**：5b 排期由 human 决定；本单新增治理回写=pilot §10.32 出口记录（含 G5 模板首次完整使用）。


## 阶段 5b（`AI-AGENT-SPLIT-01B-R1`，2027-01-02）收口记录

- **结果**：预路由三层修复达标（三轮官方门全过，数值折叠 spec Release record），`AI_AGENT_SPLIT` 默认翻正 true；C-B `contracts/ai v1.4.0` 载体发布（L1.4 通知 brief：`specs/0047-agent-split-01b/cross-repo/carrier-notice.md`，gin 侧换正式版+重跑契约测试独立合入为消费方动作）。
- **观察窗（OBS-W1，已销账 2027-01-02）**：rescued/denied 首周关注与默认面正式三轮复证经 §10.39 合并为观察窗任务，已由 root 一次起栈闭合——rescued=0（0/30 turn×3）、denied 族三计数器全窗零增量、三轮全门 PASS（数值折叠 0047 spec《观察窗复证记录》，pilot §10.41）；回退位 `AI_AGENT_SPLIT=false`（等价锚在）不变，观察项转入常规。
- **判据集/词表长期资产**：`deploy/eval/domain-route-cases.yaml`（gate/heldout/blind 分层+再冻结规则）+ preroute 表测族入常跑；翻正后任何词表改动须带判据集注记（防背题再犯）。
- **5b 残账（非本单范围）**：SPEC-0010/0011 债务指针维持；D 模型面复测预案未触发（A 路径达标）；嵌入检索式（0047 R-1 备选 B）留作后续可选强化。

## 阶段 6（`AI-RAG-PIPELINE-01-R1`，2027-01-02）收口记录

- **结果**：RAG 检索管线迁移至 eino 核心抽象（引擎在 internal/ai/runtime，AI-1 边界内；services 注入闭包）；Q1=B 构成治理（Δ4 回退观测、Δ5 输入列规范化实施；Δ2/Δ3 读码取证否决；Δ1 无据不改）；SPEC-0008 §9 #1–#4 全闭（reconcile/swap+健康/回收/故障注入四族测试入库常跑，v1.1.0 承接四行改写）；零保留回收器上线（`ai:rag:retired` 降级时刻锚、六集护栏、仅 build Job 执行、`mall_ai_rag_recycled_total` 观测）。
- **门账（§10.42 冻结判据）**：官方三轮 frozen 5/5×3 + 回归语料 21/22×3（=T009b 旧实现基线，唯一 miss c-delivery-sla 既有）；复证轮 r8 持平；回归语料门槛经 human Q3 裁决写入 0045 eval-freeze（双锁不可变语料，新基线重登记规则随）。
- **发现轮留账（G5#7）**：迁移首版以 WITHSCORES 顶替 KNN `SORTBY score` 致排序契约破坏（r1–r4 确定性 3/5+9/22），表计探针定位后恢复 SORTBY+alias 上浮；教训入 R 位——迁移类改动禁顺手替换排序契约，探针先行。
- **观察位（新增）**：`mall_ai_rag_recycled_total{result}`（skipped 持续升高=命名漂移/孤儿信号；failed>0 查 build 日志 sweep 段）；排序哨兵 warn（`rag ordering sentinel` 日志行）出现即查 embedding/索引维度链路。
- **残账（非本单）**：embedding provider 模型漂移对 hit@5 的长期影响入观察池；B9 多模态维持 pilot 观察池；SPEC-0010/0011 指针不变。


## Brief 接收：product-schema-v2（gin SPEC-0043 / ADR-0057–0060；2027-01-02，root 工作区交付并扫描）

- **来源**：gin `specs/0043-catalog-stock-projection-multiwh/BRIEF-product-schema-v2.md`（依据 ADR-0057–0060 ACCEPTED，gin `2b3efc5e`+`a013741c`；接收时 gin main=`83a31490`）。交付动作=本条入账 + 消费点扫描（brief §2"根工作区执行"条款，root 会话执行）。**本仓实施不阻塞 gin P1–P7**；gin deprecated 删除收口以本仓确认（ADR-0059 D5）为前提，确认依据=本节待适配项清零 + 届时 tag 重测。
- **消费点扫描报告（mall-ai main=`4ff6e84`，逐项 grep/读码取证）**：
  - **C-A/C-B 契约面：零嵌入商品 schema，无需契约版本动作**。`contracts/ai/api/proto/mall/ai/v1/ai.proto` 唯一 stock 相关=`low_stock`（ops brief 指标位，非商品投影）；`cb/events.schema.json` 无 price/stock/sku 字段；`cb/scenarios/draft-action.yaml` draft_cart args 仅 `{sku_id, quantity}`（投影不进 wire）。
  - **catalog RPC 直连面（`internal/services/ai/`）**，受影响读点四条：
    1. **`Product.attributes`（deprecated 预备）×2 读点**：`tools.go` productSummary（:221，search/get_product 工具面）+ `rag.go` productDoc（:960–961，RAG 语料"规格"段，另 :397 ListProducts 全量摄入）。P2（attribute_values）/P5（media）翻档后本仓需换源；`attributes` 删除收口前本仓必须完成适配（本条=未来确认清单第一项）。
    2. **`Sku.price_cent` 读点 ×1（成交/挂牌价断言）**：`cart_draft_tool.go` :76/:91（可购校验+草案行价）。W-PRICE 挂牌价权威 Catalog→Pricing 后，本工具属 brief §1"AI 导购链路 price 断言"类——**待适配：成交价复核改指 Pricing quote（或由 root 裁决留用 catalog 投影+口径注记）**；本条=确认清单第二项。
    3. **库存判定口径（P1 同型面）**：`cart_draft_tool.go` :79 `inventory.GetStock` 不带 warehouse_id → `normalizeWarehouse` 落**默认仓 W1**——多仓生效后"非 W1 有货/W1 空"会误报 insufficient stock，与 ADR-0059 D3 清单①（gateway legacy `ensureStocks`）同型。**待适配：draft_cart 库存断言改合计或分配器口径，并入 P1 锁版重测清单**（建议 gin 将本点补入 D3 清单④的展开）。
    4. **catalog `Sku.stock` 字段：本仓零直读**（`.GetStock()` 命中均为 inventory RPC；P1 语义变更对 mall-ai 无字段级破坏）；**`specs_json`：零引用**；`GetMedia/GetContent/GetSkuCode/GetPurchasable/GetTotalAvailable`：现无引用（新字段按需启用）。
  - **RAG 事件面**：`rag_consumer.go` :21 订阅 `shop.catalog.product.changed.v1`——brief 保证 v1 不变，**无影响**；新事件 `product.structure.changed.v1`（随 P2）是否订阅=本仓索引时效后续决定（现 `lazy_rag.ReconcileProducts` 兜底在位）。
  - **非跨界注记**：`provider.go` :195/:322 `min_price_cent` 为进程内 mock provider 解析本仓自有 tool_result 形状，非 catalog 消费点；`ops_brief.go` :47 ListLowStock 行形状不变，多仓行增殖若发生属 gin 实施侧观察（本仓渲染逐行链接，可容忍）。
- **下一步**：①等 gin P1 契约 tag（合入顺序 brief §3，不可调换）；②tag 到后本仓开适配 change（price/stock 口径 + attributes 换源随 P2/P5 批次）+ 锁版重测；③适配完成后在本条回写"确认"，才允许对应字段删除收口。协调通道=ai-2a root 工作区；本条由 root 会话登记（human 2027-01-02 指令发起）。
