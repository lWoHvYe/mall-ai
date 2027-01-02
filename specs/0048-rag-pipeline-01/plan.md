# Implementation Plan: RAG 管线 Eino 抽象迁移（AI-RAG-PIPELINE-01）

**Branch**: `0048-rag-pipeline-01` | **Date**: 2027-01-02 | **Spec**: [spec.md](./spec.md)

**Note**: This template is filled in by the `/speckit-plan` command; its definition describes the execution workflow.

## Summary

Q1=B（human）：借迁移调整检索构成，出口门"rag 5/5×3 不劣化"与 AC-RAG-01 停手线原样有效。技术路线=在 services 内以 eino 核心抽象重组检索管线（vectorRetriever / lexicalRetriever / hybridRetriever(RRF+rerank) + ragIndexer + embedder 适配），`RAGSearcher/RAGIndex` 对外签名不变（US1#3）；构成 delta 在 plan 治理表内证据驱动收口（D6 整链切换，无双栈）。还债：§9 #1/#2/#4 继承（测试族）、#3 关闭（发布后回收无保留+在途宽限，0008 §8 回滚行 supersession）。

## Technical Context

**Language/Version**: Go 1.27（dev-env 单源） · **Primary Dependencies**: cloudwego/eino v0.9.24 核心（indexer/retriever/embedding 接口；**eino-ext 非 model 组件不可用**——模块缓存仅 model/openai，GOPROXY=off，任何引入需求=停手上报）· **Storage**: Redis（`ai:rag:*` 键面结构契约冻结；文档内容随构成可变）· **Testing**: go test 真 Redis seam + 回归语料（新）+ 故障注入 + `make ai-rag-eval` 三轮 · **Target Platform**: ai 服务容器（compose 真栈）· **Constraints**: D6 存储结构兼容/整链切换；AC-RAG-01 停手线；frozen rag-cases 禁改；G2b；数值单源（RRF k/fetch、宽限窗入 configuration）· **Scale/Scope**: `internal/services/ai/rag*.go` 重组 + 一个回归语料文件 + 测试族 + 清理路径；零 C-A/C-B diff

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| 原则 | 判定 | 说明 |
|---|---|---|
| AI-1 中性面/边界 | PASS | 纯 services 内部重组；跨包 API（RAGSearcher/RAGIndex）签名不变 |
| AI-2 授权单源 | PASS | 检索无授权面；工具面零触碰 |
| AI-3 观测/身份 | PASS | 既有 rag 指标沿用+新增 recycled 计数单点注册；不消费归因 |
| AI-8 eval 证据（承重） | PASS(设计) | 三层证据：frozen 5 题门×3 + 回归语料基线对照 + 构成 delta 清单逐项证据位；语料先于调整入库（防拟合） |
| 宪法迁移/状态悬崖条款 | PASS(设计) | 整链切换无双写；回收护栏六集（降级时刻锚）；宽限窗防在途读断档 |

## Project Structure

### Documentation (this feature)

```text
specs/0048-rag-pipeline-01/
├── plan.md / research.md / data-model.md / quickstart.md
├── contracts/cb-rag-regression-corpus.md   # 仓内：回归语料 schema + delta 清单模板
├── checklists/{requirements.md,rag-review.md}
└── tasks.md
```

### Source Code (repository root)

```text
（G5#5 边界修正：eino 类型止步 internal/ai/runtime——AI-1；PRE-REVIEW 未捕获，编码前作者自纠）
internal/ai/runtime/
├── rag_pipeline.go           # NEW: 中性 RAGDoc + schema.Document 内部映射 + vector/lexical/hybrid 引擎（fuseRRF/rerank 迁入）+ Indexer/Embedder 适配
internal/services/ai/
├── rag.go                    # 重组：Search 经 runtime.RAGPipeline（注入 redis KNN/词面/嵌入闭包）；pointer/alias/lease/consumer/reconcile 自研段留 services
├── rag_recycle.go            # NEW: 发布后回收（六集护栏+降级时刻宽限，仅 build Job 执行）与清理指标
├── rag_reconcile_test.go     # §9#1 继承：真 Redis 对账直接测试
├── rag_health_swap_test.go   # §9#2 继承：失败->降级->恢复->swap->健康位全链
├── rag_faultinject_test.go   # §9#4 继承：provider/Redis 故障注入，chat 主链与 lazy 语义断言
├── rag_recycle_test.go       # #3 关闭：保留/清扫/并发 build 负例
└── rag_test.go / rag_*_test.go  # 既有族（构成 delta 后全量复验）
deploy/eval/rag-pipeline-cases.yaml  # NEW 长期资产：回归语料（>=20，先于 delta 撰写）
docs/configuration.md         # RAG 回收参数行（宽限窗/护栏集，单源）
```

**Structure Decision**: 全部落 `internal/services/ai`（RAG 属 ai 服务域），eino 适配以新文件集中（drift 隔离面）；语料入 `deploy/eval` 与 rag-cases 同权（禁改注记随文件）。

## Decisions（详 research.md）

| # | 决定 | 锚 |
|---|---|---|
| D-1 | eino 抽象只作**接口骨架**（Document/Indexer/Retriever/Embedder 适配），算法与运维面保留自研（提案 C8/D6 线） | R-1 |
| D-2 | 对外 `RAGSearcher/RAGIndex` 签名与错误语义不变；SearchKnowledge 零触碰 | R-1/US1#3 |
| D-3 | 构成 delta 治理：先旧实现基线（回归语料）→ 每项 delta 单列（动机/预期/证据位）→ 全门复验；无主改动=审查红线 | R-2 |
| D-4 | 回收模型（B1/B2 修正）：publish 时 ZADD `ai:rag:retired`（降级时刻），sweep=publish 内联 + 下一 build tick 补扫；删除=非六集护栏 ∧（降级时刻+max(2×RAG_ALIAS_REFRESH,10m) ≤ now）；孤儿按可解析 `_v<unixnano>` 创建超窗，解析失败 skipped；仅 build Job 执行；失败告警不阻断 | R-3 |
| D-5 | 语料防拟合：≥20 查询先于 delta 入库；frozen rag-cases 禁改；调整证据双轨 | R-4 |
| D-6 | 无双栈：代码级整链切换；特征化锚=键面结构+（未改构成部分）字段格式 | R-5 |

## Risk & Rollback

- **质量回退风险（B 路线主险）**：5 题冻结集统计功效有限 → 回归语料 + 逐 delta 消融位；任一 delta 语料劣化即回退该项（G2b 两假设即停）。
- **回收误删**：六集护栏（降级时刻锚）+ 单测负例（刚降级/可解析孤儿/并发 build）；宁漏删不误删（漏删计入 skipped 告警）。
- **AC-RAG-01 被迫变更**：适配层设计如出现 float32/64 或语义损失 → 停手上报 root（§10.42）。
- **回滚**：本单为整链替换——回滚=revert merge commit（无数据迁移残留；回收只删自己发布的旧版本）。

## Post-design Constitution re-check

Phase 1 工件落定后复核上表：维持全 PASS；AI-8 证据链按 D-3/D-5 具体化（判定记录随 analyze 工件）。
## Complexity Tracking

> **Fill ONLY if Constitution Check has violations that must be justified**

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| [e.g., 4th project] | [current need] | [why 3 projects insufficient] |
| [e.g., Repository pattern] | [specific problem] | [why direct DB access insufficient] |


## 项目约束（仅列本变更实际受约束的项）

- **ADR/INV**：链接相关 ADR（版本/条款）与领域不变量；写清 MUST / MUST NOT。若无 ADR，写“无 + 理由”。机制、状态机、并发、迁移以 ADR 为准。
- **状态所有权 / 异常恢复**：核心状态只能有一个写入方；写清幂等、重试、超时、崩溃恢复、部分成功和兼容/回滚。不能达到可判定时回 Spec/ADR，不用 plan 猜。
- **测试**：行为变更必须有测试；高风险按 [AGENTS.md](../../AGENTS.md) §4 与 [spec-guide.md](../../docs/guides/spec-guide.md) §5 做红 seam、负例、并发/race 和真实 seam E2E。不要用 unit/precheck-only 代替 outcome。必要时说明关键行为如何验证、需要哪些真实依赖/条件及限制；不要求逐 AC 建立验证矩阵，也不要求把运行证据复制进 plan。涉及模型/路由/工具/RAG 行为的高风险变更还须安排对应 eval/矩阵证据（AGENTS §4、宪法 AI-8），不得以静态材料代替 live 验证事实。
- **范围**：只写实现所需的改动路径和约束；不做无关重构/目录整理/扩 ignore。WIP、时间盒、deadline、allowed_paths 不是 plan 字段；团队节奏见 [AGENTS.md](../../AGENTS.md) §6。
- **契约变更**：触及 C-A/C-B 契约时按 [AGENTS.md](../../AGENTS.md) §5 的草稿/绑定/正式化流程；plan 记录锁定/冻结版本与验证依赖，不复制契约本体。
- 尽量用上游标准结构；`research.md`、`data-model.md`、`contracts/`、`quickstart.md` 按设计需要生成，不硬造空文件。
