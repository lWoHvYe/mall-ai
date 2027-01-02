# Spec / Spec Kit Guide（mall-ai v0.1.0）

> 非规范；操作入口是 [AGENTS.md](../../AGENTS.md)，原则以[宪法](../../.specify/memory/constitution.md)为准。按 AI-2A 试点方案 §5 / 权威稿附录 D 自 gin-kratos-gorm `docs/guides/spec-guide.md` 移植并按 mall-ai 场景裁剪；human 2027-01-01 批准 v0.1.0（批准记录见 mall-governance 试点方案 §10.8）。Spec Kit 已在本仓接入并固定版本：**Spec Kit 1.5.1**（dsh integration、sh scripts、bug extension v1.0.2）；配置见 `.specify/init-options.json`、`.specify/integration.json`，技能见 `.dsh/skills/speckit-*/SKILL.md`。

## 1. 入口

| 场景 | 怎么走 |
|---|---|
| 纯文档/错字/索引，不改权威行为 | 直接改 |
| 缺陷，不改变已批 AC/契约 | 官方 bug extension：`/speckit-bug-assess → /speckit-bug-fix → /speckit-bug-test` |
| 行为/契约变更 | 原生 SDD：`/speckit-specify → [clarify] → /speckit-plan → [checklist] → /speckit-tasks → /speckit-analyze → /speckit-implement → /speckit-converge` |
| 高风险 | 行为/契约变更：完整原生 SDD；已批契约内缺陷：bug extension + 实施前独立预审；两者都按宪法 §II/§IV 与 AGENTS §4 的两次独立审查与测试要求 |

“方括号”是按需质量门：有实质歧义就用原生 clarify；需求复杂或高风险就用 checklist。**tasks、analyze、converge 是正式 SDD 的默认组成**，小 feature 用更短的 plan/tasks，但不要省掉闭环。

## 2. 默认步骤

1. **specify**：用 `/speckit-specify` 创建本次 change 的 `specs/<id>/spec.md`，写 what/why、行为、AC、状态所有权、异常/恢复、兼容/回滚与未决。设计机制留给 plan/ADR。若改动已有 ai domain/capability 行为，先读 canonical spec，并在 change spec 写明受影响的 canonical 与被替代的条款/AC；新目录是 change packet，不是第二份长期权威（§6）。
2. **clarify（按需）**：针对影响实现/验收的歧义提问，最多 5 个问题；答案直接回写 spec。clarify 不是 AC 审批，不另建状态表/摘要/二次文本确认门。
3. **plan**：写设计、技术约束、风险、验证与改动范围（仅项目追加 ADR/领域不变量约束、测试要求与契约链接）。按需说明关键行为的验证层级、真实依赖与限制；不要写 WIP/时间盒/allowed_paths 交付合同。
4. **checklist（按需）**：`/speckit-checklist` 的自定义 checklist 是**需求质量**清单，由 reviewer/human 判断并勾选；`[x]` 不代表实现或验证完成，也不能替代 Review。不要自批 checklist，不要把未勾选改造成审批状态。区分内置 `checklists/requirements.md`（spec 质量检查，随 specify/clarify）与自定义 reviewer checklist。
5. **tasks**：生成依赖有序的 `tasks.md`。行为变更必须有测试与必要验证任务；任务引用相关 AC/ADR/INV，写清动作与预期结果。任务完成意味着实现和必要验证已执行并达到预期，才可勾选；只是写完代码不算完成。一条 AC 不要求对应一条独立测试任务。
6. **analyze（implement 前）**：只读跨 spec/plan/tasks 一致性检查。发现问题回 upstream 源头修，再重跑；不把报告当 lint 丢在一边。
7. **implement**：按 tasks 实施，按阶段跑以控制上下文；不做无关重构、不扩 ignore/目录，不伪报完成。停止在作者交接，不自行给 Review 裁决或 Release。
8. **converge（implement 后）**：只追加缺口任务，不改代码或既有契约；有追加就再 implement，重复直到 `Converged`。
9. **交接**：作者提交可审计的 Spec Kit 产物与代码/测试/评测资产，交人类/审查者；高风险先走独立预审。

## 3. 产物与提交

- `specs/<id>/` 是唯一作者工作区。`spec.md`、`plan.md`、`tasks.md` 是正式 SDD 产物；`research.md`、`data-model.md`、`contracts/`、`quickstart.md`、`checklists/` 按需生成，可提交并保留结构；不为了目录整齐硬造空文件。
- **Spec 要短而可执行**：一个 change/outcome 一个 change packet；一个 domain/capability 一份 canonical spec。普通 change 的 spec 以 1–2 页为目标，只写行为、边界、AC 与关键约束，不写代码 walkthrough，不把 plan/ADR 原文复制进来。
- `spec.md` 的项目追加部分只有 `AC | 验收标准` 验收表、状态所有权/ADR/INV 链接与最小测试要求；审查报告、逐轮批准记录与澄清摘要不写进 spec。
- spec 头部 `**Status**` 与 frontmatter `status` 反映终态（`Released — <release_id>`、`opt-in 合入 — <id>` 等）；过程态（Draft/Approved/Gates-passed）只在正文记录；Release 时两处同步更新，与文末 Release record 一致，不留与终态相反的过程状态。
- AC 表只写目标行为，不写验证状态、检查类型、检查引用、审查者或日期；测试函数/路径、命令、commit SHA、CI 与运行结果留在测试、CI、PR 或 Review，不反向复制进 Spec。
- `plan.md` 是设计文档，不是交付管理表。Spec Kit 原生 Summary / Technical Context / Constitution Check / Project Structure / tests / complexity 等按需使用。复杂、高风险或跨服务变更可按需说明验证策略；不要求每条 AC 在 plan 有验证矩阵行。
- `tasks.md` 保持官方依赖/阶段/并行标记；每条任务引用相关 AC/ADR/INV。行为变更必须有测试与验证任务，写清动作与预期结果；验证任务完成前不得勾选。
- 历史/证据/审查报告放 `.tmp/review/<change_id>/` 或 PR，不提交；不要建逐 AC evidence 矩阵。已批准 spec 是行为契约，代码/测试是实现证据。
- 评测资产（如 `deploy/eval/*.yaml` 迁移后的对应路径）随 change 提交；模型/路由/工具/RAG 行为变更的 eval 证据与报告按宪法 AI-8 与 AGENTS §4 要求保留在测试/评测/PR/Review，不在 Spec 建验证台账。

### 3.1 AC 内容规范

- AC 的行为单元格只写人类已决定的目标行为：关键场景、条件、可观察结果、对外错误码/事件/状态语义。不要把当前实现事实、“已经完成”或内部机制写进行为。
- 没有人类决定的目标行为，写 `[NEEDS CLARIFICATION]` 或 Known Gap；作者不擅自推导目标。
- 当前代码实际行为按需放入 `Observed / Baseline` 或 plan；当前事实与目标的差异、未解决问题放 `Known Gaps`。`Observed / Baseline` 不是每个 Spec 都必须新增的固定字段。
- 测试函数、代码位置、oracle 留在测试、PR 或 Review；实际命令、退出码、HEAD、运行结果放 `.tmp/review/<change_id>/` 或 PR，不写入 AC 表。
- 一条 AC 对应一个可独立判断的对外可观察结果；行锁、CAS、唯一约束、事务边界、同事务 Outbox 等内部约束归 INV/ADR，可在 AC/INV 间相互引用，不重复描述。
- 每条新增/变更 INV 必须有验证责任：相关 AC 及 Tasks 中的验证工作，或 `N/A + 理由`；不在 Spec 中建立全量/全局 check-ref 映射。
- 现有 as-is canonical 的旧 AC 行为原文保留；不把旧验收标签当当前结论。

### 3.2 Tasks 与 Review 的验证责任

- **Tasks 是执行载体。** 行为变更的 Tasks 必须把需要的单元、契约、集成、真实依赖（Redis、gRPC、业务 RPC）、人工或外部环境验证写成可执行任务；任务完成包括执行验证并得到预期结果。验证方式由行为性质、风险和实际条件决定，不强制每条 AC 一个独立测试任务。
- **Review 是验收判断。** 普通变更按正常 code review；高风险按宪法 §II/§IV 与 AGENTS §4 做两次独立审查。Reviewer 必须读 Spec、实现、测试与实际证据，判断受影响 AC 是否满足、测试是否覆盖关键正例/反例/边界、是否存在假绿、绕过真实边界或未解决缺陷。
- **结论写在自然位置。** 普通变更的审查结论写 PR review；高风险写 `.tmp/review/<change_id>/` 的审查报告。结论至少说明受影响 AC 的满足情况、验证限制、未覆盖、剩余风险与经授权接受的例外；不维护逐条 AC 状态表。
- **不能自动化验证不能省略。** 人工操作、真实环境、部署或外部系统确认必须进入 Tasks，并在 Review 中确认；没有自动化测试不是不验证的理由，源码 oracle 也不能自动等同于行为已验证。
- **不得用形式信号替代判断。** Tasks 勾选、checklist `[x]`、CI 绿灯或 Docs CI 通过都只是输入，不是 AC 覆盖或流程有效的证明。

## 4. Spec Kit 工作区

- 每次确认目标是 `specs/<id>/`：可用 `.specify/feature.json`，或显式设置 `SPECIFY_FEATURE_DIRECTORY`；不要把未提交/旧 feature 指针当目标。
- 原生 clarify/checklist/analyze/converge 的规则以安装的 `.dsh/skills/speckit-*/SKILL.md` 与官方文档为准（本仓已安装 Spec Kit 1.5.1 + dsh integration；版本见 `.specify/init-options.json`）。项目 preset 只能追加最小契约约定，不得覆盖 checklist 归属、Clarify 行为或 analyze/converge 语义。
- 普通变更不运行自建 workflow；优先使用 Spec Kit 原生命令逐步执行并 review 结果。自动编排使用官方 `speckit`/bugfix workflow；若使用只含部分步骤的 workflow，仍须补齐 clarify/checklist/analyze/converge 质量门。
- 缺陷入口使用已安装的 bug extension；若 bug 暴露 AC/契约变化，再按 SDD 更新 spec。不要把每个 bug 都升级成计划/流程项目。
- 回填既有模块 Spec 遵循官方/移植后的 spec-backfill 指南（本仓移植后再启用）；不要全仓一次性反推。

## 5. 高风险

完整定义、两次独立审查、测试真实性、负例/并发/race、同模型独立上下文与人类 gate 见宪法 §II/§IV 与 AGENTS §4。高风险不是多一层标签，而是更严格的测试与独立判断。

## 6. Spec 的保留与演进

本仓采用 **domain-canonical Living Spec + change packet** 的混合模式（源自 gin-kratos-gorm 经验）：

- **每个 domain/capability 只有一个 canonical spec**，是长期行为权威（ai 域 canonical 迁入后见 `specs/README.md` 的 canonical inventory）。`specs/<id>/spec.md` 新建的 feature/change packet 是本次 change 的 delta/历史记录，不是第二份长期权威。
- **修改已有行为的 change 必须从 canonical spec 起步**：在 change spec 明示受影响的 canonical spec 与条款/AC；clarify、plan、implement 都针对该基线，不能只在新建目录写新行为而让旧 canonical spec 继续声称相反规则。
- **Release 时执行 delta merge**：把批准后的行为/AC 合入 canonical spec；被替换的旧条款/AC 保留旧原文与明确的 `superseded by <spec/AC>` 映射。AC 表不增加验证状态/检查引用；旧验证细节只在 Git 历史。新 change packet 写 `supersedes`，被部分替代的 canonical spec 写明确指针，`specs/README.md` 的当前权威映射同步更新。
- **change packet 的最小 delta 表（修改/替代既有 canonical 行为时强制）**（不是行为全文重写，也不是 DSL）：在 change spec 开头写 `## Change delta`，逐行给 `operation ∈ ADDED/MODIFIED/REMOVED | canonical reference | 变化 | 结果`；Release 后把结果标为 `merged <release>` 并指向 canonical 当前条款。修改、替代既有 canonical 行为且需要 canonical merge 的 change（典型为声明非空 `supersedes`）必须提供；纯新增 capability、不触既有 canonical 行为时不强制创建空表。声明了 `supersedes` 而没有 delta 表不满足结构要求。本仓无独立结构脚本时，是否发生 canonical merge 及 delta 是否充分由 reviewer/human 判断。
- **partial AC supersession 必须有历史映射**：在 canonical 的 AC 表后维护 `### AC supersession history`，映射统一为 `| 被替代 AC | superseded_by | release |`；`superseded_by` 指向当前 AC/条款，旧 AC 编号与行为归属保留，已存在的 AC 行为原文不因清理删除。新的 `supersedes: ["SPEC-XXXX AC-XXX"]` 必须与这张表互为指针，不能只写在任一侧；`supersedes` 仅支持单行 JSON-ish 列表，不要用 YAML block list。
- **结构可自动检查，语义仍需 reviewer/human**：结构检查（若有）只做机械校验；canonical merge 正确性由 review/Release 核对。Docs CI 通过不代表验证发生或流程有效。
- **change packet 保留为可审计历史**，plan/tasks 是它的派生品；不要用多个 feature spec 当当前行为真相。
