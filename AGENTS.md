# mall-ai AGENTS.md v0.1.2

> **状态：Approved（human 2027-01-01 批准 v0.1.0；同日指示对齐 v0.1.1：同步 SPEC-0040 Release 与协作规则；v0.1.2：协作规则权威移至 mall-governance live 文档，并按 human 裁决移除 `.tmp` 顶层白名单与 `tmp-check`，对齐 gin v7.3.0 口径）**。按 AI-2A 试点方案 §5（mall-governance 仓 `pilots/ai-2a/ai-2a-pilot-plan.md`）自 gin-kratos-gorm AGENTS v7.2.0 移植，按 mall-ai 的 AI 服务/契约域职责裁剪。冲突以本仓[宪法](.specify/memory/constitution.md)与已批准的多仓治理权威稿为准。

> **2027-01-01 v0.1.2（阶段 2 试点准备）**：工作区协作规则以 mall-governance `governance/ai-2a-workspace-collaboration.md`（pilot）为权威版本；本仓 §0.1 为最小派生摘要。不改变本仓 SDD、独立审查和 human 门。

## 0. 先读

- 必读：[宪法](.specify/memory/constitution.md)、当前 change 的 Spec/ADR、`contracts/ai/README.md`。
- Spec Kit 已接入：Spec Kit 1.5.1（dsh integration、sh scripts、bug extension v1.0.2）；配置见 `.specify/init-options.json` / `.specify/integration.json`，命令以 `.dsh/skills/speckit-*/SKILL.md` 为准。
- 治理上位文件在 mall-governance 仓，按性质引用：`governance/ownership-matrix.md`、`pilots/ai-2a/ai-2a-pilot-plan.md` 读该仓**当前 main**（指针表随 Release 演进；pilot §10 append-only，历史不可变，重要裁决另注 commit）；`governance/polyrepo-governance-design-overview.md` 为稳定设计稿，可按锁定 commit 引用。当前生效的 live 协作规则一律以该仓 main 为准，禁止把历史锁版误当现行规则。
- 提案输入（不在本仓，引用时按 git 历史锁定）：AI Runtime v2 设计提案（gin-kratos-gorm 仓 `docs/proposals/ai-runtime-v2-design.md` rev 0.5+）。SPEC-0040 起，行为以 mall-ai `specs/` 内 change packet 与 ai 域 canonical 为准。
- ai 域 canonical 与 SPEC-0006..0011/0032/0038 已迁入本仓 `specs/`（2027-01-01）；`ai-runtime` canonical v0 = SPEC-0040 已建立并 Release（`AI-RUNTIME-V2-01-R1`）；以 `specs/README.md` 的 canonical inventory 作为长期行为权威入口。
- 工作区协作规则权威：mall-governance 仓 `governance/ai-2a-workspace-collaboration.md`（pilot；按该仓当前 main 引用，重要裁决另注 commit）。

## 0.1 工作区协作与跨仓升级

- **默认单仓执行，lead 直接工作**：本仓实现/调试/测试/证据优先在 mall-ai 工作区由 lead 连续完成；subagent 仅用于独立审查、只读高输出调查或边界冻结、低耦合、自包含的任务；不设常驻多角色流水线；写入单线程。
- **并发与写所有权**：同一时刻本仓至多一个写会话；root 交接后声明所有权移交，本仓会话上报跨仓问题后停笔等待；写前检查 `git status`/未提交 diff，发现非己方改动停手上报；别仓状态（tag/main）现查远端，不依赖他会话记忆。
- **本仓负责**：C-A/C-B 契约与 ai 域 canonical、runtime/service、AI 工具/HITL/RAG 及相关测试/证据。
- **跨仓升级条件**：需要修改 C-A/C-B 契约并影响 gin 消费端；需要同步 gin BFF/frontend（例如阶段 2 C-B/SSE v2）；需要改 C-C/ gin `api/`；或跨仓治理指针/阶段裁决需多仓一致。遇到这些情况停下并上报 root/human；跨仓 brief **必须持久化**（本仓 change packet 的 cross-repo coordination 一节或 PR 描述），会话内文本仅作草稿。涉及多权威点的行为变更（如 SSE：SPEC-0007 + `contracts/ai/` + gin SPEC-0021/0022）须在 brief 列全同步清单与合入顺序。
- **机制优先与分级**：L-A（接口/行为耦合）的兼容安全主要由机制承接——`contracts/ai/` schema/scenarios、Draft SHA 绑定登记、锁版 `cross-check`；brief 承重 = 冻结版本 + 合入顺序 + 同步清单。L-B（指针/文档同步）走本仓纯文档通道（§2），不进控制面、不需要 brief。
- **实施前/后独立审查**仍按本仓 §3/§4 和 human 门执行；跨仓试点不降低高风险门。
- **G1–G5 本地摘要（派生自 live §3/§5/§7；冲突以 live 为准）**：G1 宣称-证据绑定（"已完成/已验证/已修"须附命令+exit/工件路径/测试名；commit message 前核 `git show --stat`，脚本失败同批中止）；G2a 触及传输/框架/代理/认证边界的 change 在 packet/RUNBOOK 记层间默认值清单；G2b 排障连续两个修复假设失败即停转表计取证（排障止损阈值，不是普通任务的机械次数）；G3 fix 后检查同一事实定义点，>1 即收敛；G4 运维/联调开工先盘点权威信息源与权限足迹，跨界动作工作区化；G5 闸内修复的产品缺陷出闸前须在 Release record 定性 addendum 并在接收仓入账，缺一不得记 DONE。跨仓变更的 root 只负责契约/决定/顺序/集成/人类门，日常实现尽量保留在 owning 仓工作区。

## 1. 角色

| 角色 | 做 | 不做 |
|---|---|---|
| 作者 | Spec/ADR/plan/tasks/契约草稿/代码/评测/测试；交人类决定 | 自审；改审查裁决；Release；语义自批 |
| 审查者 | 独立审 Spec/ADR/代码/测试/契约；判断 AC 覆盖与验证充分性，给审查裁决 | 改代码/正文；给补丁 |
| 人类（Contract DRI / Service Code Owner / Release Owner） | 批准 Spec/ADR/契约语义与正式版本、合入、Release、业务取舍/豁免 | 逐条核对文字 |
| Orchestrator（契约草稿 Single-Writer） | 按授权维护 `contracts/ai/` 草稿，绑定/重绑 Draft SHA，收集联调证据 | 自批契约语义；批准合入/Release；越权改其他 Owner 域契约 |

- 子 Agent 仅在任务指定仓库/分支/路径内写入；发现契约缺失、语义不清或测试假设错误，**暂停相关实现并上报 Orchestrator 与 Contract DRI**，不私下改接口假设。
- 表中的作者/审查者/人类/Orchestrator 是职责帽，不是常设 agent 角色；独立审查必须换上下文（同模型新上下文可接受），不设六角色/多角色常驻编排。
- 契约草稿单写授权只覆盖草稿维护权；正式契约 PR 合入与版本发布由 human 批准。

## 2. 按变更类型进入

| 变更 | 默认入口 |
|---|---|
| 纯文档/错字/索引，不改权威行为 | 直接改 |
| 缺陷，且不改变既有 AC/契约 | 官方 bug extension：`/speckit-bug-assess → /speckit-bug-fix → /speckit-bug-test` |
| 行为/契约变更 | Spec Kit 原生路径：`/speckit-specify → [clarify] → /speckit-plan → [checklist] → /speckit-tasks → /speckit-analyze → /speckit-implement → /speckit-converge` |
| 高风险（见 §4） | 行为/契约变更：完整原生路径；已批契约内缺陷：bug extension + 实施前独立预审/实施后独立审查 |

- Spec Kit 是默认作者工作台；不另造流程绕过 clarify/checklist/analyze/converge 或 bug 入口。有实质歧义用原生 clarify；正式 SDD 必须有 tasks、analyze、converge。
- `specs/<id>/` 是 change packet（spec/plan/tasks 等），每次显式指定目标；长期行为权威在 ai 域 canonical，new feature spec 不得成为第二份长期权威（见 [spec-guide](docs/guides/spec-guide.md) §6）。
- 行为变更测试不是 optional；实现不做无关重构、不扩大 ignore/目录，结束停在作者交接。

## 3. 审查、AC 与记录

- 普通变更靠原生质量门、测试与正常 code review；高风险另做两次独立审查（§4）。
- 独立审查者必须是另一个上下文，不审自己；只读原始 Spec/ADR/plan/tasks/diff/checks；审查不改代码/正文、不给补丁。同模型的新上下文可以。
- AC 表只写 `AC | 验收标准`：可判定的目标行为、条件与结果；不写验证状态、检查类型、检查引用、审查者或日期。测试代码、命令、SHA、CI/运行结果留在测试、CI、PR 或 Review。
- Tasks 必须包含行为变更所需的测试、集成、真实环境或人工验证；任务完成意味着工作已执行并达到预期，不是仅改完代码。
- Review 必须判断受影响 AC 是否满足、测试与证据是否存在且有效、是否仍有未解决风险或已知缺陷；结论写审查结论、未覆盖与经授权接受的例外，不写逐条 AC 状态。不能自动化验证的 AC 仍须在 Tasks 与 Review 中明确安排及确认。
- Release record 由人类写，放 Spec/ADR；只写最终发布决定、范围、风险与未解决问题，不把每轮审查/中间批准塞进 Spec。历史审查/证据放 `.tmp/review/<change_id>/` 或 PR，不提交。

## 4. 高风险

- 定义（按权威稿，不限于）：资金/库存/权限或审批、跨服务状态机、迁移，及其安全入口。本仓特别包括：AI 动作/draft→confirm 写入边界与 HITL/checkpoint 语义、工具/权限/身份边界、模型/工具/检索安全入口、迁移与状态悬崖（含 Redis 键/数据切换）、对话/SSE 事件契约语义变更。
- 行为/契约变更走完整原生路径；clarify 对影响契约/状态/错误矩阵的歧义必须使用；checklist、tasks、analyze、converge 不能跳过。
- 实施前做一次独立契约/设计审查（终稿 Spec/ADR、plan/tasks、analyze 报告及原始材料）；实现后做一次独立代码/测试审查。报告写 `.tmp/review/<change_id>/PRE-REVIEW.md` / `CODE-REVIEW.md`，不提交；无 blocker 才进入下一 human gate。人类书面豁免须记录。
- 领域测试要求：核心 seam 红测试先于实现；负例断言错误分类、状态不变与 0 副作用；多 item/batch 覆盖非首项；必须命中目标分支；真实 seam E2E 在实现后同一 head 连跑两次，另加负例/并发/race。核心不能靠 unit/precheck 代替；不适用写 `N/A + 理由`。
- 涉及模型/路由/工具/RAG 行为的高风险变更，除代码测试外须提供对应 eval/矩阵证据（见宪法 AI-8）；不得以静态材料代替 live 验证事实。
- human 批准 Spec/ADR、契约合入与版本发布、代码合入与 Release；独立审查报告不等于 Release。人类可抽查关键 diff，记录 `reviewer_model`/`human_spot_check` 于审查报告。

## 5. 契约工作流（本仓特有）

1. **草稿**：`contracts/ai/` 变更由 Orchestrator 单写在 feature 分支，语义与当前权威默认等价（除非另有批准的 change）；草稿不能合 `main` 或作为消费方 `main` 依赖。
2. **绑定**：消费方按草稿 commit SHA（Draft Snapshot）在开发分支联调并登记；草稿更新由契约 owner 按 L1.4/L1.5 分级（纯格式；SUPERSEDED-COMPATIBLE；INVALIDATED）通知已绑定消费方重绑；消费方对作废 SHA 的门禁拦截须先修复。
3. **正式化**：裁决稳定后，草稿分支直接长成正式契约 PR；人类批准合入 `main` 并**随合入发布正式版本 tag**（如 `contracts/ai/v1.0.0`）；契约 PR 不绑大合并，各仓独立合入。
4. **消费方**：gin-kratos-gorm 等消费方切正式版本、锁定依赖、重跑契约测试后独立合 main；不得以草稿/预发布进 main。
5. **C-C 业务契约**：本仓只读消费 gin-kratos-gorm api module 的正式版本；`go.mod` 中正式依赖不得使用临时 replace；升级须锁定版本、重测受影响集成并在 PR 记录版本组合。
6. **契约内容边界**：`contracts/ai/` 只放机器接口 schema、生成代码与 scenarios；行为权威仍是 canonical Spec/ADR；scenarios 必须可追溯到 canonical spec/ADR/INV 编号（阶段 2 C-B 起建立）。

## 6. 团队交付节奏（非治理 gate）

- WIP=1、一个 change 一个 outcome；只做 outcome/blocker，follow-up 只记录。
- 时间盒、2-FAIL 等团队约定由 human 在具体 change 决定；不得用拆 change、缩范围或新增豁免绕过失败。

## 7. 本地缓存与 `.tmp`

- 审查/证据/脚本输出只放 `.tmp/review/<change_id>/`；change 合入或放弃后清理该目录。需要长期保留的内容写进 PR/CI 或正式记录。
- `.tmp/` 是 gitignored 的本地状态，不做机械白名单校验（2027-01-01 human 裁决对齐 gin v7.3.0：本地散落文件不应阻断构建/提交；证据摆放仍按上条约定）。
- 服务代码迁入后，Go 缓存路径由本仓单一实际入口（`scripts/dev-env.sh`）统一暴露；不得各建变体。契约子模块 `contracts/ai`（草稿并入后）的独立生成/校验命令见其 README。
- 脚本/测试不得依赖 `.tmp` 里的源码或手工文件；长期 helper 提交到 `scripts/`。
