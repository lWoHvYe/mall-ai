# Tasks: RAG 管线 Eino 抽象迁移（AI-RAG-PIPELINE-01）

**Input**: Design documents from `specs/0048-rag-pipeline-01/`
**Prerequisites**: spec.md（Q1=B/Q2=零保留/Q3=继承判定）、plan.md（D-1..D-6）、research.md（R-1..R-7）、data-model.md（P1–P9）、contracts/cb-rag-regression-corpus.md、quickstart.md、checklists/rag-review.md

**Note**: 高风险面（检索安全入口+状态悬崖，AGENTS §4）：红先行、两闸独立审查、真栈三轮、C-A/C-B 零 diff。`[P]`=分文件并行。

## Phase 1: Setup & Gates

- [x] T001 基线与锚点：0045 双 digest 复验 exit=0；`make verify` 起点绿记录；`.tmp/review/AI-RAG-PIPELINE-01/BASELINE.md`（起点 head、0047 末轮 rag 5/5 指针、§9 四 gap 判定转录=继承/继承/关闭(策略落定)/继承）
- [x] T002 [P] 回归语料 `deploy/eval/rag-pipeline-cases.yaml`：≥20 条（base tier≥16：seed 目录/政策的语义改写、跨品类混淆、纯词面/纯语义分侧、否定题）+ 头部 frozen-before-delta 注记；`internal/services/ai/rag_corpus_shape_test.go`：`TestRAGCorpusShape`（结构/下限/doc-ref 存在性；schema 以 data-model.md §4 语料实体为唯一源；红先行=文件先落、断言先写）
- [x] T003 [reviewer] PRE-REVIEW（终稿全工件+rag-review R1–R9，独立上下文只读）：findings 清零进 T004〔两轮：0BLK×2CMT→APPROVE WITH COMMENTS→D-A..D 全闭；前两次派单 429、第四次成审；B1/B2 修正+侦察 Δ2/Δ3 否决+孤儿泄漏缺陷 G5#2 入账〕
- [x] T004 [human] 批准 spec/实施启动（含 Q1=B 证据链形态与 Q2 落地口径追认）〔human 2027-01-02："批准实施主体"〕

## Phase 2: Foundational（红先行）

- [x] T005 [US1] 红灯组 A（管线面，G5#5 边界修正后）：`internal/ai/runtime/rag_pipeline_test.go`（`TestRAGDocMappingRoundTrip` P1 / `TestRAGEngineGoldenParity` P2 引擎级对入库 golden / `TestRAGDeterminism` 方差=0）+ `internal/services/ai/rag_pipeline_wire_test.go`（全链 P2 真 Redis+hash embedder 对 golden；`TestRAGKeyShapeAnchor` P8 含 retired ZSET）——红（引擎未存在）
- [x] T006 [US2] 红灯组 B（还债面）：`rag_reconcile_test.go`（P5：漏事件修复/幂等/水位）、`rag_health_swap_test.go`（P6：失败→降级→恢复→swap 原子→新版可检索+在途不断）、`rag_faultinject_test.go`（P7：provider/Redis 故障注入断言错误分类/0 副作用/chat 语义不恶化）、`rag_recycle_test.go`（P4：guardSet/宽限边界/并发 build 负例/宁漏删）——红
- [x] T007 metrics/config 位：`mall_ai_rag_recycled_total{result=deleted|skipped|failed}` 单点注册+断言测试；configuration 回收参数行（宽限窗公式单源注记）

## Phase 3: User Story 1 — Eino 抽象对齐（P1）

- [x] T008 [US1] 实现 `internal/ai/runtime/rag_pipeline.go`（eino 类型止步 runtime，AI-1/G5#5）：中性 RAGDoc、Document 映射、vector/lexical/hybrid 引擎（算法起步照搬现路径）、Indexer/Embedder 适配；services `rag.go` Search 改走引擎闭包注入（对外签名不变，D-2）；AC-RAG-01 对表测试同批（P2 转绿=T005 全绿）
- [x] T009a [US1] 离线 golden：`specs/0048-rag-pipeline-01/baselines/parity-golden.json`——在 **origin/main worktree** 旧实现上以 hash embedder 采语料逐题 top-5 入库（C4；测试依赖禁 .tmp）
- [x] T009b [US1] 旧实现 live 基线（**先于 T008 切换**，C7）：origin/main worktree 构建旧镜像起真栈，frozen 5 题 + 语料 live（openai@1024）逐题 top-5 入 `EVAL-BASELINE.txt`；T008 后新栈同条件复采对照（live 与离线不互替）

## Phase 4: User Story 2 — 构成 delta + §9 缺口（P1）

- [x] T010 [US2] Δ2 复核收口：读码取证 tie-break 已确定（fuseRRF id-lex + SliceStable），DELTAS.md 记"不成立→不改"案例；把确定性保证改为**回归测试**（`TestRAGPipelineParity` 增加重复运行方差=0 断言，防未来改动破坏它）
- [x] T011 [US2] Δ1/Δ3/Δ4 逐项评估（每项：动机引用→预期→实施或"证据不足不动"结论；实施项独立 commit+语料前后差入 DELTAS.md；劣化即单项 revert，G2b）
- [x] T012 [US2] 回收实现 `rag_recycle.go`：sweep 输入面=FT._LIST ∪ `ai_kb_v*` 键扫描 ∪ registry（覆盖现状 pruneVersions 只摘注册不删索引的孤儿泄漏，G5#2@0048）；guardSet 六集−宽限窗；失败告警+`recycled_total` 计数；`TestRAGRecycle*` 转绿（P4 含**孤儿索引回收**与 registry 空表负例——现行为回归对照）；0008 §8 supersession 措辞列入收口清单
- [x] T013 [US2] T006 四族转绿（P5–P7 真分支命中；swap 原子性断言含在途查询连续性）

## Phase 5: User Story 3 — 零回退与契约边界（P1）

- [x] T014 [US3] 0008 全族 AC-RAG-01..10 回归 + 0046/0047 全族 + `make verify`（含 eval-guardrails）exit=0；`git diff origin/main..HEAD -- contracts/ai/api contracts/ai/proto` 恒空实证；AC-RAG-01 若被逼变更=停手上报记录位（预期不发生）

## Phase 6: 出口门与取证（P2）

- [x] T015 [US1] 真栈官方三轮（R-7；cross-cutting gate，标签归 US1 门语义）：RAG 全清重建（openai@1024 核对）→ `make ai-rag-eval` 5/5×3 + 同轮语料 ≥基线；每轮数值/失败轮全列入 EVAL-GATE.md；G2b 破线处置记录
- [x] T016 最终 head 电池：`make verify`/services·runtime seam ×2/`-race` 全包/双 digest/latency/CDC/C-A/根级 blob 扫描 → FINAL-HEAD.txt 绑 head

## Phase 7: Polish & Cross-Cutting

- [x] T017 [P] canonical 承接（C2 全列）：0008 §9 状态行（#1/#2/#4→收口指针、#3→关闭+策略）、§8 回滚行 supersession（引 Q2）、§4 AC-RAG-03 行 delta 注记（引 Q1=B+DELTAS 终表）、**§3.3 "旧 index 保留；清理策略待定"行、§5 表注"旧版本保留"**并新增 `ai:rag:retired` → build Job 写入方行**、§7 "不自动删"行** 随零保留改写（勿留 canonical 教"不自动删"）；README 矩阵"检索构成"行更新；specs/README + 根 README 阶段 6 行；configuration RAG 行复核（G3 单源自检清单入 commit 注记）
- [x] T018 [reviewer] CODE-REVIEW（独立上下文；重点 R3 delta 归因诚实、R2 契约未动实证、R5 回收误删面、R7 门数字与宣称对表、语料防拟合实况）；findings 全闭环
- [x] T019 [human] 出口门：三轮表+DELTAS 终表+G5 台账呈报；Release 定性（合入 main；0008 版本推进由 human 裁）
- [x] T020 writeback：SPEC-0008 canonical 落字（按 T019 裁决）、0040 matrix RAG 行（若涉）、pilot 出口记录（mall-governance 提权单文件）、open-work 收口行（含 0008 gaps 清零声明）
- [x] T021 收口：`/speckit-converge`、真栈拆除 + `stack.env` 绞碎、`.tmp/review/AI-RAG-PIPELINE-01/` 按 §7 清理（数值折叠）、终报告（live §4 格式）〔converge 0 findings（0008 v1.1.0 承接+四族测试+回收器+门账全对号，无未完项需追加）；main=5c49a70 已验；pilot §10.43 登记；真栈拆除、stack.env 绞碎、review 目录按 §7 清理（数值折叠 spec Release record/EVAL-GATE 摘要行）〕

## Dependencies（执行序）

```
T001 → T002(语料+shape 红) → T003(PRE-REVIEW) → T004(human) →
红组 T005/T006/T007 → T009a/T009b(基线，先于切换) → T008(P2 对 golden 绿) → T010..T013(delta/回收/还债) →
T014(零回退) → T015(三轮) → T016(电池) → T017 → T018 → T019 → T020 → T021
```
- 并行位：T002∥T001；T005∥T006；T011 各项间互斥（单 delta 单 commit 串行）。
- US 依赖：delta 评估依赖 T009a/b 双基线；US3/门轮依赖全部实现收敛；T015 门轮记录须注明轮间 flush 或间隔 >5m（C5，防"独立三轮"宣称超出缓存事实）。

## Implementation Strategy

- **MVP**：T001–T009（组件化迁移 + parity + 基线）即"纯迁移正确性"可演示增量。
- 增量：golden 基线（T009a 离线 + T009b 旧实现 live，先于切换）→ Δ1/Δ3/Δ4 证据裁决 → 回收 → 还债族 → 门轮（Δ2 已证不成立，仅余方差=0 回归锁）。
- 纪律：语料先冻结后调整；每 delta 独立 revert 位；宣称带指针对；破线如实轮次入账。

## 执行状态注记（CODE-REVIEW 后对账）
- 实落名映射：`TestRAGEngineGoldenParity`→`TestRAGEngineHybridRRFGolden`（x10 确定性内联）；`TestRAGDeterminism`→`TestRAGWithinIndexDeterminism`；`TestRAGPipelineParity`→`TestRAGPipelineWireSanity`（P2 语义分层后）；`TestRAGSwapHealth`→`TestRAGFollowerSwapAtomic`。
- T011 结论行：Δ1 不改、Δ2/Δ3 读码否决（保留登记）、Δ4/Δ5 实施——见 DELTAS 终表；T015 官方三连=r5/r6/r7（r1-r4/r5a=发现轮）。
- T012"键扫描"输入面注：回收删除的键清=候选索引前缀 `name:*` 精确清；全库孤儿键枚举无必要（索引即删侧证），空表/不可解析路径由 skipped 兜住。
