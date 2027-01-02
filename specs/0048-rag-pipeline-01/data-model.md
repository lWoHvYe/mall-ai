# Data Model: RAG 迁移面（AI-RAG-PIPELINE-01）

> 存储契约结构不变量在本表（键面/字段名级）；数值参数单源=configuration/代码常量表（G3）。0008 §5 状态所有权全表沿用不改。

## 1. ragDoc ⇄ RAGDoc ⇄ schema.Document 映射（eino 变换全部在 runtime 内完成，services 只见中性 RAGDoc——AI-1/G5#5；新增概念面）

| ragDoc 字段 | Document 落位 | 约束 |
|---|---|---|
| ID（`<prefix>:<kind>:<ref>`） | `Document.ID` | 生成规则不变（字节级兼容锚） |
| Content | `Document.Content` | 现 content 字段原样 |
| Kind / Score / Tokens / 载荷元数据 | `Document.Meta[kind\|score\|tokens\|payload]` | Meta 键集封闭；score 仅观测面透传（融合层重算） |
| ProductID / content_hash | `Document.Meta[product_id\|content_hash]` | hash 幂等面（Upsert/Reconcile 跳变依赖）——映射往返无损断言含此二键 |

不变式：映射双向无损（往返等值测试）；`Meta` 键不得进入授权判断（AI-3）。

## 2. 管线组件（eino 接口实现，进程内瞬态）

| 组件 | 接口 | 职责 | 保留自研点 |
|---|---|---|---|
| vectorRetriever | retriever.Retriever | KNN 一路 | 查询体/参数数值单源不变 |
| lexicalRetriever | retriever.Retriever | 词面一路 | 预分词字段语义 |
| hybridRetriever | retriever.Retriever | 组合+RRF+rerank+回退 | Δ 清单项在此演进（R-2 治理） |
| ragIndexer | indexer.Indexer | 文档写入面 | 删除/pointer/alias/lease 不走 Indexer（无此语义，不硬套） |
| embedderAdapter | embedding.Embedder | EmbedStrings 边界（float32→64） | AC-RAG-01 行为零变化；适配器不改确定性/dim |

## 3. 回收状态（新增一键：`ai:rag:retired` ZSET，member=version，score=降级时刻；其余瞬态）

| 集合/参数 | 定义 | 测试 |
|---|---|---|
| guardSet（六集，C3 统一口径） | pointer.index ∪ alias 目标 ∪ registry/在建 lease ∪ **降级未超窗**（`ai:rag:retired` ZSET，B2 锚=降级时刻）∪ registry 外孤儿（仅版本名可解析时间戳且创建超窗才可删；解析失败 skipped）∪ 本轮在建前缀 |
| 执行体（B1） | 仅 build Job（publish 内联 + 下一 build tick 补扫）；ai 进程零删除（0008 §5 单一写入方） | 六集逐一钉死 + 并发 build 负例（宁漏删） |
| graceWindow | max(2×`RAG_ALIAS_REFRESH`, 10m)，**锚=降级时刻**（B2）；configuration 单源 | 边界时刻断言 |
| 指标 | `mall_ai_rag_recycled_total{result=deleted\|skipped\|failed}` 单点注册 | metrics 断言 |

## 4. 回归语料实体（入库长期资产）

```yaml
# deploy/eval/rag-pipeline-cases.yaml 头部注记：frozen-before-delta 时间戳+commit；
# 条目只增不改（改判=新 id + 原因注记），防"照结果修题"
- {id, query, expected_any: [doc-ref...], surface, tier: base|added-<日期>, note}  # 字段名与 cmd/ai-rag-eval caseSpec 对齐（harness 复用零改）
```
判定：`hit@5(corpus) >= 基线值`（基线=旧实现一次采样，工件在案）。

## 校验矩阵（新增用例族 ↔ 判定点；0008 AC-RAG-01..10 全族沿用回归基座）

| # | 场景 | 期望 |
|---|---|---|
| P1 | Document 双向映射往返 | 无损；Meta 封闭键集 |
| P2 | 组件化管线 ≙ 旧实现 | 对**入库 golden**（`baselines/parity-golden.json`，origin/main 旧实现 hash-embedder 采集）逐题 top-5 一致（C4；每断言全新版本前缀隔离缓存） |
| P3 | 每 delta | 语料前后差 + 命中测试位（delta 清单表）；劣化=单项 revert |
| P4 | 回收 | guardSet 六集永不删；宽限**降级锚**边界（刚降级不可删/超窗可删）；孤儿删除依赖 `_v<unixnano>` 命名约定且解析失败 skipped（C3 点名）；并发 build 负例；执行体仅 build（B1 断言无 follower 路径） |
| P5 | §9#1 reconcile | 漏事件修复/幂等/水位语义（真 Redis） |
| P6 | §9#2 swap/健康 | 失败→降级→恢复→swap 原子→新版可检索；在途读不断 |
| P7 | §9#4 故障注入 | provider/Redis 故障：chat 主链语义不恶化、lazy 错误分类不变、0 副作用 |
| P8 | 键面结构锚 | pointer JSON/索引命名/文档字段名集/**`ai:rag:retired` ZSET 形状**（新键入列，D-B）字节级断言 |
| P9 | 门 | 三轮 5/5×3 ∧ 语料≥基线 ∧ verify/全族/等价锚/C-A 零 diff/电池 |
