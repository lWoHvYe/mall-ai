# Research: RAG 管线 Eino 抽象迁移（AI-RAG-PIPELINE-01）

> 判据单源在 spec（Q1/Q2 裁决 + eval-freeze rag 行），本文只记机制决策；数值（RRF k、fetch 倍率、宽限窗）以代码/configuration 为唯一源，本文引用不复定义（G3）。

## R-1 eino 抽象落点

**Decision**: 新增 `rag_eino.go` 适配层：①`ragDoc ⇄ *schema.Document`（Meta: kind/id/score/tokens/payload 键，映射表入 data-model §1）；②`vectorRetriever` / `lexicalRetriever` 各实现 `retriever.Retriever`（现有 KNN/词面两路各自封装）；③`hybridRetriever` 组合两路 + RRF + rerank（算法照搬现 `fuseRRF/rerankLexical` 起步，delta 在 R-2 治理下改）；④`ragIndexer` 实现 `indexer.Indexer.Store`（版本化写入路径的文档面；删除/指针/alias 保留自研 API——eino Indexer 无删除语义，不硬套）；⑤`embedderAdapter` 实现 `embedding.Embedder.EmbedStrings`（float32→float64 仅边界转换，AC-RAG-01 行为面零变化）。对外 `RAGSearcher/RAGIndex` 签名与错误语义不变。

**Rationale**: 提案 C8 明示"只迁移确属 Eino 抽象的部分"；接口=组合骨架，算法=自有——既对齐生态（未来 loader/splitter 可插），又不引入 eino-ext（缓存缺位+离线纪律）。

**Alternatives considered**: 全量换 eino-ext redis 组件（不可得：离线+未证契约面兼容）；仅改名不改结构（空转迁移，PRE-REVIEW 必红，否）；把 consumer/reconcile 也塞进 indexer（语义错位，D6 保留自研，否）。

## R-2 构成 delta 治理（Q1=B 的执行框架）

**Decision**: 流程=①在**最终旧实现**上跑回归语料+冻结集，采一次基线（工件 `BASELINE.md`，含逐题 top-5）；②delta 清单表（contracts 模板）逐项填 {动机, 预期影响, 命中测试位, 语料前后差, 门影响}；③每项 delta 独立 commit（可单项 revert）；④全部 delta 收敛后跑官方三轮门。**初始候选清单**（据旧码弱点观察，最终取舍以证据定）：
- Δ1 `fetch` 深扩与截断策略：现 `limit*4`（cap 40）对 24 文档小库近乎全取——构成变化小，但 hybrid 语义边界应显式化；
- Δ2 ~~tie-break 确定性~~ **读码取证不成立（2027-01-02）**：fuseRRF 并列已按 id 字典序、rerankLexical 为 SliceStable 且输入序确定——无缺陷则不改；此条保留在清单以证治理流程能拦"想当然 delta"（R-2 机制首案）；
- Δ3 ~~tokenize 双口径~~ **读码取证不成立**：索引侧 `terms` 与查询/rerank 共用同一 `tokenize()+uniqueTokens`（lexicalTerms 单实现）；权重调优仅在基线显示词面侧短板时才立项（证据驱动）；
- Δ4 lexical 失败回退路径的观测与语义（现仅 warn+计数，回退结果质量不可见）。

**Rationale**: Q1=B 给了改构成的权，但 5 题冻结集功效不足（0047 pref 教训同族）→ 用"语料基线+逐项消融+独立可 revert"把行为变更变成可证过程；tie-break 确定性属"隐性缺陷修复"，即使不带来命中率提升也做（正确性优先）。

**Alternatives considered**: 一步大改融合算法（无消融位，失败不可归因，违 G2b 精神，否）；完全不调整只迁移（=Q1=A，已被 human 否）。

## R-3 回收模型（Q2 落地）

**Decision**: publish 成功后执行 sweep。**侦察新证（现状缺陷，G5#2@0048）**：现 `pruneVersions` 仅按 7 天摘除 `ai:rag:versions` 注册项，**从不删除版本索引与哈希键**——注册摘除后旧 `ai_kb_v*` 索引/键永久孤儿化（键面泄漏实锤，且"prune"名不副实）。因此回收器输入面必须为：FT 索引枚举（`FT._LIST`）∪ `ai_kb_v*` 键扫描 ∪ registry，减护栏六集（规范面=data-model.md §3；创建锚仅用于 registry 外孤儿的资格判断，主锚=ai:rag:retired 降级时刻——D-C 收敛引用，不再复列）；registry 条目随删除同步摘除。sweep 触发点（B1 修正，0008 §5 单一写入方）：**仅 build Job 执行**——publish 成功时对让位版本打降级标记（`ZADD ai:rag:retired <unix-ts> <version>`，同属 build 写面），随后同步执行一次 sweep；崩溃恢复由下一轮 build tick 补扫。ai 进程（follower/reconcile）**零删除职责**。
   宽限锚（B2 修正）：失格条件=**降级时刻 + 宽限窗 ≤ now**（非创建锚——刚让位的旧版本 created_at 可能早已超窗，按创建锚会即删，恰伤 Q2 要护的在途读者）。registry 外孤儿无降级记录：仅当版本名可解析出创建时间戳（`{base}_v<unixnano>` 约定）且创建超窗才可删；解析失败一律 skipped（宁漏删）；宽限窗=max(2×`RAG_ALIAS_REFRESH`, 10m)（防在途 follower 仍读旧 alias——非回滚保留，与 Q2"不必保留"兼容）；删除=FT.DROPINDEX + 键批量删；失败 `log.Warn` + 新计数 `mall_ai_rag_recycled_total{result}` 单点注册，不阻断 build 成功语义。0008 §8"指针回滚旧版"行随收口批 supersession（回滚=重建）。

**Rationale**: 零保留 + 在途读保护是最小安全线；宽限窗参数进 configuration 单源。

**Alternatives considered**: 立即硬删（alias 刷新周期内 follower 断读，违 AC-RAG-10 精神，否）；后台 cron 独立清扫（多一处活动面/锁交互，构建即扫更简，否）。

## R-4 回归语料设计（防拟合）

**Decision**: `deploy/eval/rag-pipeline-cases.yaml`：≥20 条 {id, query, expect_any_docs[], surface, note}；来源=seed 目录品类/政策的语义改写、跨品类混淆、纯词面/语义分侧题；**harness 语义下无否定题位（expected_any 无"应无结果"表达）**——原宣称据实修正（C6），判定粒度=1/22≈4.5pp/题；近重复 1 对（c-battery-life≈c-usage-charge）按 base 不可变契约保留并注记；头部注记撰写时间戳与"先于 delta 冻结"承诺（delta 若需加题=新 tier 并注因，不得回改既有条目）。判定脚本复用 `cmd/ai-rag-eval -cases`（其 schema 兼容则最小改旗标；不兼容则扩 harness，harness 改动列 delta 外）。

**Rationale**: 0047 R-8 直接移植；Q1=B 的构成改动必须有无偏判别面。

**Alternatives considered**: 扩 frozen rag-cases（禁改冻结件，否）；只靠 5 题门（功效不足，否）。

## R-5 D6 切换与特征化锚

**Decision**: 整链一次性切换（代码级），无双栈：特征化锚=①`ai:rag:*` 键面结构（pointer JSON 字段集、versioned index 命名、文档字段名集）测试断言；②未改构成部分（KNN 查询体、FT 索引 schema）字节级对表。切换风险由"同一 build 产物自证"消化（新栈全量重建 + 双 harness 通过即切）。

**Cache determinism note (pre-empted)**: query cache (`ai:rag:q:<writeIndex>:*`) and semantic cache (`ai:rag:sem:<writeIndex>`) are **version-scoped** — P2 parity tests run against freshly built versioned prefixes per case and must still flush both namespaces per assertion (no cross-run leakage; TTL 5m/10m otherwise pollutes repeat runs).

**P2 parity golden strategy (C4 决策)**：`specs/0048-rag-pipeline-01/baselines/parity-golden.json`——在 origin/main 旧实现上以确定性 hash embedder 离线采集语料逐题 top-5（id 集+序），**入库**（AGENTS §7：测试不得依赖 .tmp）；切换后 parity 测试对 golden 断言（未加 delta 前必等，逐 delta 后允许的差异必须挂 Δ 行）。缓存隔离取最强方案：每断言序列使用全新版本前缀（query/sem 缓存键含 writeIndex，天然隔离；不用 invalidateSearchCache——它不清 sem 面）。

**Alternatives**: 双 alias 灰度（引入并存态=违 D6 半新半旧禁令，否）。

## R-6 §9#2 健康位

**Decision**: 不新增外部健康端点（运维面最小化）：健康=既有 gauge（`AIRAGVersions`/`AIRAGConsumerPending`）+ 新 `recycled_total` 的组合可读；swap 路径测试以 in-process 断言（provider 失败→旧版服务持续→恢复→follower swap 原子→新版可检索）。若 PRE-REVIEW 判需显式健康位，改动限于 metrics 增量（L-B）。

## R-7 出口取证协议

**Decision**: 官方三轮=`make ai-rag-eval`（frozen 5 题）5/5×3 ∧ 回归语料 ≥基线 ∧ `make verify`/全族回归/等价锚全绿 + 电池（seam×2/-race/digests/C-A 零 diff/CDC 复跑）。G2b 适用于单个 delta。live 环境=0045 RUNBOOK compose 栈（RAG 索引重建流程已在本会话练顺：全清 `ai_kb*`+pointer → run --rm ai-rag-build）。
