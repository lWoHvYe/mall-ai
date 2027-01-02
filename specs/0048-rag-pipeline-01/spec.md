# Feature Specification: RAG 管线 Eino 抽象迁移（AI-RAG-PIPELINE-01）

**Feature Branch**: `0048-rag-pipeline-01`

**Created**: 2027-01-02

**Status**: Draft

**Input**: User description: 按 mall-governance pilot §10.42 执行阶段 6（SPEC-0048 / AI-RAG-PIPELINE-01），工作区 mall-ai，起点 origin/main。前置核对 root 已做；判据冻结值在 0045 contracts/eval-freeze.md；§12-6 继承判定（0008 §9 #1–#4）归本单 clarify；G1–G5 全纪律适用；AC-RAG-01 契约面若需变更即停手上报 root 判级。

> 定位：提案 `ai-runtime-v2-design.md` C8/D6 拆分出的**"确属 Eino 抽象"部分**（loader/splitter/indexer/retriever 语义）迁移到 eino 核心组件接口；**必然自研层保留**——版本化 index/alias/pointer、consumer、reconcile、rerank/RRF 构成（提案 §4-D6）。风险分级=中（§10.42），审查门不降（试点惯例）。

## 裁决表（本单判定项）

| # | 问题 | 选项 | 裁决 |
|---|---|---|---|
| Q1 | §8 行 4 定性：**行为变更 vs 纯实现替换** | A 纯实现替换 / B 行为变更（借迁移调整 top-k 构成） | ✅ **B（human 2027-01-02）：行为变更**。后果链（本单承接）：①AC-RAG-03 构成变更走 canonical supersession（0008 §4 该 AC 行随收口批更新，引本裁决为据）；②出口门"不劣化于冻结基线"原样冻结有效（rag 5/5×3 仍是硬门）；③机制面证据增设：入库检索回归语料（≥20 查询+期望文档，`deploy/eval/rag-pipeline-cases.yaml`，与冻结 5 题分离，0047 R-8 先例）承接构成变化判别力，frozen 5 题禁改；④embedder 契约（AC-RAG-01）停手上报线不因 B 放松 |
| Q2 | §9#3 旧索引清理/保留策略 | a 有界保留 keep-2 / b 全量保留+runbook / c TTL / 自定义 | ✅ **自定义（human 2027-01-02）："旧索引清除即可，不必保留"**。落地口径（作者工程化，PRE-REVIEW 可核）：发布成功+指针切换后回收旧版本（无保留档），仅对在途读读者设切换宽限（≥2×`RAG_ALIAS_REFRESH`，非回滚保留）；护栏六集（pointer/alias/registry·lease/降级未超窗/可解析孤儿/在建）永不误删；清理失败告警不阻断；"指针回滚旧版"通道随之废止——0008 §8 该行随收口批 canonical supersession 改写（回滚=重建） |
| Q3 | §9#1/#2/#4 判定 | 三缺口写入本单 tasks（测试/健康位补全） | **继承**（作者判定，§12-6 行 3 三类之一：均为"新实现出现同类测试义务"；#3 随 Q2 决策**关闭**原 gap——策略落定即消失） |

## User Scenarios & Testing *(mandatory)*

### US1 - Eino 抽象对齐的检索组件面（P1，本单核心）

**This story is about**: RAG 的"文档/索引/检索"概念面改经 eino 核心抽象（`schema.Document` + `indexer.Indexer` / `retriever.Retriever` / `embedding.Embedder` 适配器）表达，为后续复用 Eino 生态（loader/splitter/管道组合）留正解耦面；**对外签名与存储契约结构不变；检索构成按 Q1=B 受治理调整**（证据链=语料基线+冻结门）。

**Independent Test**: 迁移前后 `make ai-rag-eval` 对冻结基线不劣化；`ai:rag:*` 键面/pointer/alias 结构逐字段不变（特征化锚）；SearchKnowledge 契约面零 diff。

**Acceptance Scenarios**:

1. Given 迁移后的索引构建路径，When 全量 build 一轮，Then 写出的 index/prefix/文档字段/embedding 字节级等价格（特征化对表：同 embedder 同语料 → 同 doc id/字段值哈希），发布 pointer/alias 流程不变。
2. Given 检索入口已实现 eino Retriever 形态且构成经本单调整（Q1=B），When 跑回归语料（入库 ≥20 查询+期望文档，`deploy/eval/rag-pipeline-cases.yaml`，与冻结 5 题分离），Then 回归语料 hit@5 不低于迁移前基线（在最终旧实现上先采一次基线入工件），且冻结 5 题门 5/5×3 不劣化。
3. Given eino 抽象为**适配层**（非重写），Then 现有 RAGSearcher/RAGIndex 消费面（service/工具/cmd）无签名破坏；embedder 行为契约（AC-RAG-01：hash 确定性/dim、openai wire 请求形状）不变——若任何实现路径迫使 AC-RAG-01 变更，**停手上报 root**（§10.42）。

---

### US2 - §9 缺口清零（P1，还债承重）

1. Given reconcile 周期路径（#1），Then 直接测试覆盖：漏事件修复、幂等重放、水位语义不越权（真 Redis seam）。
2. Given provider 恢复后的 swap/健康检查（#2），Then lazy 面测试覆盖"失败→降级→恢复→swap 生效→健康位可读"全链，含在途查询不受扰。
3. Given 旧索引清理策略（#3，Q2 决策态），Then 保留/清扫行为有测试钉死（指针/alias 对象永不删可证），运维 runbook 行入 configuration。
4. Given 故障注入（#4），Then provider/Redis 故障下 chat 主链继续（工具降级）、lazy fail-closed、恢复可观测；断言错误分类与 0 副作用。

---

### US3 - 默认面与既有契约零回退（P1，安全承重）

1. Given 本单全程，Then `SearchKnowledge` C-A 面与 `ai:rag:*` 存储契约零 diff（D6 约束：兼容或整链同 change 重切——本单取**兼容**路线）；AC-RAG-01 冻结（停手线）；AC-RAG-03 按 Q1=B 走 canonical supersession（构成 delta 全入 DELTAS 清单）。
2. Given 相邻面，Then chat/HITL/工具/预路由全族回归绿（0046/0047 锚不动），`make verify` 绿。
3. Given 回退，Then 本单为纯实现替换+补缺（无开关需求）；如出现行为面新增需求立即停手上报，不自创豁免。

## Edge Cases & Known Limitations *(mandatory)*

- **回归语料防拟合**（0047 教训移植）：语料先于构成调整撰写入库；调整仅以"回归语料+冻结门"双证据推进；"照语料写死特例"=审查必问项。
- **半新半旧禁令（D6）**：迁移期间禁止新栈与旧栈读写同一 alias——整链切换 + 特征化锚对表，或分 index 名并行验证后再切。本单取整链路线（代码级替换，无并存态）。
- **eino-ext 缺位**：模块缓存仅有 eino 核心 + eino-ext/model-openai；**无网络拉包**（GOPROXY=off 纪律）。迁移只用 eino 核心接口自实现适配器；任何"必须引入 eino-ext 组件"的发现=范围变更，停手上报。
- **rerank/RRF 不外包**：构成算法保留自研（Q1=B 允许调参与换融合，不允许把 rerank 让渡给不存在的第三方抽象）。
- **清理误删风险**：Q2（零保留+降级时刻宽限）的清扫必须过六集护栏+降级锚后再删；测试含"清理撞上并发 build"负例。
- **hit@5 波动**：rag-cases 仅 5 题（100% 冻结基线）——不劣化=5/5 三轮；任何 4/5 即失败入账（禁缩题集/禁换判据）。

## Assumptions

- 判据单源=0045 `contracts/eval-freeze.md` rag 行（hit@5 ≥80%，基线 5/5）+ §10.42"不劣化于冻结基线"；本单只引用不复定义（G3）。
- 0008 仍是 RAG 行为的 canonical 载体；本单为其"阶段 6 检索构成"承接者（README 矩阵行）：Q1=B → 0008 §4 AC-RAG-03 行随收口批 supersession（DELTAS 终表为据）；§8 回滚行按 Q2 supersession；§9 表随收口批更新（gap 处置注记）。
- ADR-0021 版本化索引模型保持；Q2 决策若引入保留策略新参数，数值入 configuration（单源）并可进后续 ADR 注记。

## Requirements *(mandatory)*

- **FR-001**: 索引与检索的文档概念面必须经 eino 核心抽象表达（`schema.Document`/`indexer.Indexer`/`retriever.Retriever` 适配），适配器为薄层；业务组合（版本化/alias/pointer/consumer/reconcile/RRF/rerank）保留自有实现（提案 D6 拆分线）。
- **FR-002**: 构成变更受治理（Q1=B 态）：每项 top-k/融合/rerank 差异必须在 plan 列"构成 delta 清单"（动机+预期+证据位），禁止无主改动；`ai:rag:*` 存储契约结构兼容（键面/字段格式不变；文档内容随构成允许变化并由回归语料兜住）。
- **FR-003**: AC-RAG-01 embedder 行为契约不得变更；实现路径若迫使变更=停手上报 root 判级（L-A 苗头，§10.42 原文义务）。
- **FR-004**: §9 缺口按 Q2/Q3 处置：#1/#2/#4 继承（测试落地）；#3 关闭（策略成文+测试+runbook）。
- **FR-005**: C-A/C-B 契约零 diff（`git diff origin/main..HEAD -- contracts/ai/api contracts/ai/proto` 恒空；cb 无新增需求）；SPEC-0007/SearchKnowledge 行为面不动。
- **FR-006**: 出口取证=真栈 `make ai-rag-eval` ≥3 轮 5/5（不劣化=全对），同轮 `make verify`/回归族/等价锚全绿；G2b 适用；工件 `.tmp/review/AI-RAG-PIPELINE-01/`。
- **FR-007**: 故障注入测试（#4）须断言：chat 流不产生 error 终态恶化（既有语义）、lazy 未就绪错误分类不变、恢复后 swap 原子（无半新半旧读）。

## Success Criteria *(mandatory)*

- **SC-001**: 三轮 rag 门 5/5×3 ∧ 回归语料不低于迁移前基线 ∧ 构成 delta 清单逐项有证据位（Q1=B 证据链）。
- **SC-002**: §9 #1–#4 全处置有锚（reconcile/swap+健康/清理策略/故障注入四族测试入库并常跑）。
- **SC-003**: 存储契约特征化锚（键面结构/文档字段哈希）+ C-A 零 diff + 0046/0047 全族回归绿 + `make verify` 绿。
- **SC-004**: 两闸审查无 blocker 出闸；G5 台账随单；Q1/Q2 human 裁决回写后无悬空。
- **SC-005**: canonical 承接闭环：0008 §9 状态行更新、README 矩阵"检索构成"行注记、pilot 出口记录登记（§10.4x 顺延位）。

## Measurement Baselines

引用不重定义：0045 `contracts/eval-freeze.md` rag 行（5/5=100% 基线，≥80% 阈）；`deploy/eval/rag-cases.yaml`（冻结 5 题，禁改）；0047 末轮 rag 5/5 为最近复证点。本单新增面：存储契约特征化锚（新测试件，入库）。

## Gates & Release Record（0048 出口 human 裁决，2027-01-02；lead 记录）

**Release 定性：`AI-RAG-PIPELINE-01-R1` = 合入 main（REL 裁决）；SPEC-0008 承接 v1.1.0（CANON 裁决，§9 四 gap 关闭+四行 supersession+retired 键写入方）；回归语料门槛写入 0045 eval-freeze（FREEZE 裁决，双锁语料 ≥21/22 常模）。**

- 出口证据（官方三轮 r5–r7 + 复证 r8，修复后代码态）：frozen hit@5 **5/5×3**（=冻结基线水平且过 ≥80% 阈）；回归语料 **21/22×3**（=T009b 旧实现基线，唯一 miss 既有）；chat 面 12/15=80.0%（三失败例=0047 已登记双侧漂移族，名级持久锚见 review 工件 EVAL-GATE 附记；结构组零失败）；最终电池 @ `fe8f4e4`+closure 批全绿（FINAL-HEAD.txt）。
- 发现轮全量留账（EVAL-GATE/LEDGER）：r1–r4 排序契约回归（G5#7）由表计探针定位（两轮假设后停猜转取证，G2b 合规）；503 服务性瞬时定性有独立证；r5 与修复 commit 的 20s 时序如实注记（严格同 head 三连=r6/r7+r8）。
- G5 台账 7 项（#1 spec 回写失真、#2 孤儿泄漏缺陷发现与承接、#3 旧裁决残留、#4 C3 未落宣称、#5 AI-1 边界编码前自纠、#6 批量中断宣称失实（fe8f4e4 措辞失锚亦计入）、#7 排序契约回归）——全列于 review 目录 LEDGER，随单闭合。
- 独立审查：PRE-REVIEW 两轮（0/3/8→APPROVE 附 D 项全闭）；CODE-REVIEW 一组成审（四派，0/2/6，MJ/MN 全闭含键名收敛与 configuration 单源补行）。审查会话三次 429 未降门。
- canonical 承接：SPEC-0008 v1.1.0 已落字（本批）；`contracts/ai` **零 diff**（本单无 C-A/C-B 触面，AC-RAG-01 停手线全程未触发——embedder 行为面零变化实证于 diff 未触 newEmbedder）。
