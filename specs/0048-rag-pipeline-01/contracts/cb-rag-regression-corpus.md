# 仓内契约：RAG 回归语料 + 构成 delta 清单（SPEC-0048）

> 非 C-B（`contracts/ai` 本单零 diff 义务沿用；SearchKnowledge 不动）。本文件钉死的是测试/审查可依赖的形状。

## 1. 语料 schema（`deploy/eval/rag-pipeline-cases.yaml`）

- `id` 唯一稳定；`tier: base`（先于任何 delta 撰写）| `added-<日期>`（补题必须注因，base 条目禁改禁删）。
- 判定脚本：`cmd/ai-rag-eval -cases deploy/eval/rag-pipeline-cases.yaml`（hit@5 输出行）。
- 常跑位：`TestRAGCorpusShape`（结构校验：≥20 条、base≥16、字段完备、doc-ref 均存在于 seed 目录）入 services 套件；**live 对照**在出口轮跑。

## 2. 构成 delta 清单模板（plan R-2 落地表，每项一 commit）

| 字段 | 要求 |
|---|---|
| id | Δ1.. |
| 动机 | 引用旧实现观察（文件:行/现象），禁"感觉更好" |
| 预期影响 | 语料/门的具体预期（如 "tie-break 确定性 → 重复运行方差归零"） |
| 命中测试位 | 用例名（P 矩阵） |
| 语料前/后 | 基线值 → 新值（劣化即 revert） |
| 门影响 | 冻结 5 题逐轮记录 |

## 3. 回收参数（configuration 单源行）

| 参数 | 值/来源 | 说明 |
|---|---|---|
| RAG 回收宽限窗 | `max(2×RAG_ALIAS_REFRESH, 10m)` | 非保留档（Q2=零保留）；只护在途读 |
| 护栏六集 | pointer.index/alias 目标/registry·在建 lease/降级未超窗（`ai:rag:retired`，锚=降级时刻）/可解析超窗孤儿/本轮在建 | 永不删；宁漏删不误删（skipped 计数）；执行体仅 build Job |

## 4. parity golden 语义注记（Δ5 取证后，2027-01-02）

`specs/0048-rag-pipeline-01/baselines/parity-golden.json` 为**单构建快照**：
- 跨构建的并列组构成随存储内浮点统计漂移（KNN 零距离 ties + BM25 tie-group 变化）——此为迁移前既有属性，非回归；
- 因此 golden 的契约语义 = **集合参照 + 输入面文档集证据**，不作跨构建顺序/集合断言；
- 确定性契约分层：同索引序确定（`TestRAGWithinIndexDeterminism`）/引擎级手算 golden（runtime）/live 门集合口径（hit@5 any-match）。
