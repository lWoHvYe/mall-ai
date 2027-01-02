# specs/ — mall-ai canonical spec index

> **权威归属（2027-01-01 迁入）**：本目录承接 ai 域 canonical specs（SPEC-0006..0011、0032、0038），自 `gin-kratos-gorm` 仓迁入（迁出源提交 `c95644b` 时点的正文）。行为权威在本仓 `specs/`；**gin-kratos-gorm 仓只留指针行/占位指针，不保留第二份正文**（AI-2A 试点方案 §5）。ADR 全部留 gin-kratos-gorm 仓 `docs/adr/` 作历史；本仓 `docs/adr/README.md` 重新起册并回链。
> 一个 domain/capability 一份 canonical spec；change packet 是 change 记录/历史，不是第二份长期权威。AC 行为以 canonical Spec 的 `AC | 验收标准` 表为准；验证判断由 Tasks/Review 承担；Release 记录在 Spec/ADR。操作流程见 [AGENTS](../AGENTS.md) 与 [spec-guide](../docs/guides/spec-guide.md)。

## Canonical inventory（迁入时状态，2027-01-01）

| Capability | Canonical spec | Status / Version | Owner | 备注（迁入时） |
|---|---|---|---|---|
| ai-tools-hitl | [SPEC-0006](0006-ai-tools-hitl/spec.md) | approved v1.4.0 (updated 2027-01-02) | lead | 已合入 SPEC-0032 turn-scoped action/Start 绑定、SPEC-0038 `draft_cart` 5 秒预算与失败关闭（AI-DCT-01..04）；2027-01-01 阶段 1 继承 gaps #1/#3 关闭（Release `AI-RUNTIME-V2-01-R1`）；2027-01-01 §4.2 合入 SPEC-0044 护栏族 AI-GD-01..06（Release `AI-GUARDRAILS-01-R1`），F1 summary 信任边界关闭；**2027-01-02 §4.3 合入 SPEC-0045 AI-HV-01..06（Release `AI-HITL-V2-01-R1`），AC-AIH-06/07 §7a 措辞 supersession 完成** |
| ai-chat | [SPEC-0007](0007-ai-chat/spec.md) | approved v1.4.0 (updated 2027-01-01) | lead | 已合入 SPEC-0032/0035/0041/**0043**（v2 事件 `AI-ST-01..03` + 会话 scope `AI-SS-01..06`；Release `AI-STREAM-V2-01-R1`/`AI-SESSION-V2-01-R1`）；gap #1..#4/#6 全关闭，余 #5 live；known limitation 口径不变 |
| ai-rag | [SPEC-0008](0008-ai-rag/spec.md) | approved v1.0.0 (updated 2026-12-03) | lead | 独立 capability |
| ai-provider | [SPEC-0009](0009-ai-provider/spec.md) | approved v1.1.0 (updated 2027-01-01) | lead | 已合入 SPEC-0041（AC-AIP-02→07 默认 mock 场景化，§4.1 映射；Release `AI-STREAM-V2-01-R1`）；阶段 1 继承 gaps #1/#2/#3 关闭 |
| ai-ops-brief | [SPEC-0010](0010-ai-ops-brief/spec.md) | approved v1.1.0 (updated 2026-12-29) | lead | 已合入 SPEC-0034（ai-ops-brief anomaly explanations，0034 正文按方案留 gin 仓为 change packet 历史） |
| ai-knowledge | [SPEC-0011](0011-ai-knowledge/spec.md) | approved v1.0.0 (updated 2026-12-03) | lead | 独立 capability |
| ai-runtime | [SPEC-0040](0040-ai-runtime-v2/spec.md) | canonical v0 / released v1.0.1 (updated 2027-01-01; Release `AI-RUNTIME-V2-01-R1`；v1.0.1 记录 harness-only 条款退役=SPEC-0041 Q5) | lead | 新 capability：runtime 单一边界 + 中性契约词汇表 v0 + 验证基建；与 SPEC-0006/0007/0009 的条款映射/后续 partial supersede 见 SPEC-0040 plan/contracts；由 human 2027-01-01 批准并 Release |

## Change packets（历史，不是 canonical）

| Spec | Canonical 目标 | Merge 状态 | 备注 |
|---|---|---|---|
| [SPEC-0032](0032-ai-turn-action-protocol/spec.md) | SPEC-0007 + SPEC-0006 | **merged 2026-12-20** | Release `AI-TURN-ACTION-01-R1`；`AI-TA-01..12` 已合入；`AC-AIC-10` 由 `AI-TA-11` 替代；admin Chat UI 随 change 记录保留 |
| [SPEC-0038](0038-ai-draft-cart-timeout/spec.md) | SPEC-0006 §3.1/§4/§9 | **merged 2026-12-31** | Release `AI-DRAFT-CART-TIMEOUT-01-R1`；`draft_cart` 同受 5 秒工具预算；超时/依赖失败不返回成功草案或发布提案；AI-DCT-01..04 已入 SPEC-0006 |
| [SPEC-0041](0041-ai-stream-v2/spec.md) | SPEC-0007/0009/0040（+gin 0021/0022 同步） | **merged 2027-01-01** | Release `AI-STREAM-V2-01-R1`；真流式+事件协议 v2（AI-ST-01..03）+C-B 契约 `contracts/ai v1.1.0`（Q7 additive `payload_json`）+默认 mock 场景化（AC-AIP-07）+C4 并行解锁；限制披露见包内 Release record |
| [SPEC-0043](0043-session-scope-v2/spec.md) | SPEC-0007（gap #2/#3/#6 + AC-AIC-13/14 目标态；ADR-0002 AI-CSB 承接） | **merged 2027-01-01** | Release `AI-SESSION-V2-01-R1`；服务端会话 scope 键迁移（AI-SS-01..06 入 SPEC-0007 v1.4.0）+ 16 窗 LRU/侧车共命运 + C-A `contracts/ai v1.2.0`（Q6=B optional）+ gap #2/#3/#6 关闭；限制披露见包内 Release record |
| [SPEC-0044](0044-guardrails-middleware/spec.md) | **released v1.0.0（Release `AI-GUARDRAILS-01-R1`，human 2027-01-01）** | lead | 阶段 3.5 `AI-GUARDRAILS-01`：Eino v0.9 Handlers 挂载三类护栏（输入框定/输出 PII·价格·承诺拦截/动作前置 gate），默认开启（`AI_GUARDRAILS_ENABLED`）；还债两笔定格（迁移等价三证+§12#2 真 checkpoint 定稿）；AI-GD-01..06 已并入 SPEC-0006 §4.2；门槛实测入 Release record |
| [SPEC-0045](0045-hitl-v2/spec.md) | **released v1.0.0（Release `AI-HITL-V2-01-R1`，human 2027-01-02）** | lead | 阶段 4 `AI-HITL-V2-01`：模型驱动 HITL interrupt/checkpoint（D4 五段位 B/A/A/A/A 定死）；外部契约零变化（C-A diff 空实证），C-B additive tag `contracts/ai/v1.3.0`；确定性 review agent 退役、装配哨兵制度化；AI-HV-01..06 已并入 SPEC-0006 §4.3 |
| [SPEC-0048](0048-rag-pipeline-01/spec.md) | **Release `AI-RAG-PIPELINE-01-R1`（human 2027-01-02）** | lead | 阶段 6 RAG 管线：eino 核心抽象迁移（Retriever/Embedding 真用、中性 RAGDoc、AI-1 边界内引擎）+ Q1=B 受治理构成调整（Δ4 回退观测/Δ5 输入列规范化；Δ2/Δ3 取证否决）+ §9 四 gap 全闭（reconcile/swap/回收/故障注入测试入库）+ 零保留回收器（降级时刻宽限、六集护栏、仅 build Job）；门=frozen 5/5×3 + 回归语料 21/22×3 平旧基线；SPEC-0008 承接 v1.1.0；发现轮 r1-r4 排序契约回归（G5#7）全量留账 |
| [SPEC-0047](0047-agent-split-01b/spec.md) | **Release `AI-AGENT-SPLIT-01B-R1`（human 2027-01-02，B1-a 默认翻正）** | lead | 5b 错域修复专项：确定性预路由三层（词表单源/turn 锁 n=2/重路由网保留）；官方三轮全门 PASS（题级错域 0/15×3、放大 0.78–0.79×/1.34–1.61××3、pref run-中位 4；G5#7 子域 turn-notes 降级已结构修复并 live 复证）；`AI_AGENT_SPLIT` 默认 **true**（false 回退位锚不变）；C-B v1.4.0 载体发布（`cb/split/` 新目录，冻结 7 场景零触碰）；Q1-i 三臂范围；G5 台账 9 项 |
| [SPEC-0046](0046-agent-split/spec.md) | **opt-in 合入（Release `AI-AGENT-SPLIT-01-R1`，human 2027-01-02 T021；默认翻正由 SPEC-0047 B1-a 承接）** | lead | 阶段 5 域拆分拓扑（Q1=B 四域=两面并集）：`AI_AGENT_SPLIT` 默认 **off**；**split-on 未 Release**——错域率 55%≫6.7% 与放大 p95 3.12×>2.5× 双量化门 FAIL（三轮真栈），5b 专项出口=双门达标方可议翻正（B2）；归因观测面/C-B 载体 v1.4.0 授权缓发（B4/B5，contracts 零 diff 保持）；G5 台账 6 项（含历史 blob 自纠）见 spec《Gates & Release Record》 |

## 跨仓指针（正文不在本仓）

- **SPEC-0021/0022（gateway/admin BFF）、SPEC-0035（gateway 上下文契约）、SPEC-0037（payment）**：按试点方案 §5 留 `gin-kratos-gorm` 仓 `specs/`。其中 SPEC-0035 同时是 SPEC-0007 的部分 change packet；其正文仍在 gin，本仓 SPEC-0007 已合并相应条款。
- **SPEC-0034（ai-ops-brief change packet）**：正文按方案留 gin；本仓仅留 SPEC-0010 canonical 与指针占位（`specs/0034-ai-ops-brief-anomaly-explanations/spec.md` 为指针）。
- **ADR**：全部历史 ADR 留 gin `docs/adr/`；本仓 `docs/adr/README.md` 回链相关 ADR。
- **`ai-runtime` canonical**：已建立并 Release 为 [SPEC-0040](0040-ai-runtime-v2/spec.md)（canonical v0 / Release `AI-RUNTIME-V2-01-R1`）；与 SPEC-0006/0007/0009 的双向条款映射/后续 partial supersede 见 SPEC-0040 plan/contracts 与 ADR-0002；不替代尚未迁移的既有行为 AC。

## 维护约定

- 行为变更从 canonical spec 起步（见 spec-guide §6）；change packet 写 `## Change delta`，Release 时 delta merge 回 canonical 并保留 `superseded_by` 映射。
- 迁入后的 spec 文件仅做仓库归属/相对链接指针适配；本次迁移不改变任何已批准 AC 行为文本。已知跨仓相对链接已通过本仓 `docs/adr/` 与 `docs/` 的指针占位保留可达性。
- 根级 `specs/0034-*`、`specs/0035-*` 目录只含指向 gin 正文的指针，不登记为本仓 canonical。
