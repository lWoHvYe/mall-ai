# mall-ai 项目宪法 v0.1.0（草案，待 human 批准）

> **状态：Proposed（2027-01-01）**。本文件是 mall-ai 仓 L2 起步基线草案：按已批准的 AI-2A 试点方案（mall-governance 仓 `pilots/ai-2a/ai-2a-pilot-plan.md` §5）与多仓治理权威稿附录 D，自 gin-kratos-gorm Constitution v9.0.0 移植，**按其自身技术栈与领域裁剪，不作逐字复制**。human 批准前不作为正式仓内治理基线。
> **上位约束**：多仓治理权威稿（mall-governance 仓 `governance/polyrepo-governance-design-overview.md`）与已批准的 AI-2A 试点方案；所有权指针见 mall-governance `governance/ownership-matrix.md`。本仓规则可更严，不得削弱 L0/L1 已批准底线；本仓 L2 正式生效由 human 批准本草案及后续修订。

## I. Spec 是行为契约

1. **行为变更先有 Spec。** 新/改行为、AC 或对外接口先更新 ai 域 canonical Spec/ADR，再实现；一个 change 一个 outcome。
2. **Spec 写 what/why。** 目标/非目标、行为、AC、状态所有权、异常/恢复、兼容/回滚与未决；设计机制写 plan/ADR，不把实现 walkthrough 当 Spec。
3. **AC 是行为契约。** 每条 AC 可判定，写目标行为、条件、结果与必要边界；不记录验证状态、检查类型、检查引用或审查者/日期。验证责任由 Tasks 安排、Review 判断；AC 不是验证台账。
4. **三层权威分离。** 业务行为权威 = ai 域 canonical Spec/ADR；机器接口权威 = 本仓 `contracts/ai/`（C-A AIService、C-B SSE 事件契约）；可执行验证权威 = scenarios/CDC/eval 与集成测试。三者不得互相替代，`contracts/ai/` 不成为第二套业务 Canonical。
5. **契约域边界。**
   - C-A / C-B 契约由本仓维护，Contract DRI = human；草稿 Single-Writer = 经授权的 Orchestrator（唯一写入者），草稿写在 owner 仓 feature 分支，稳定后同一分支长成正式 PR；草稿维护权不含语义批准、合入审批或放量权。
   - C-C（catalog/order/cart/aftersales/promotion/inventory）契约权威在 gin-kratos-gorm 仓 `api/` 独立 Go module。本仓只消费正式版本（锁定依赖、重测），不复制业务定义；跨域类型引用按 Contract DRI 裁决。
6. **Spec 与 ADR 分层。** ADR 只记跨服务协议/事件、数据/迁移、状态机、并发、技术选型等不可逆决策；一页一决策，不改，用新 ADR supersede。机制不得用 plan 代替 ADR。

## II. 人类决定与审查

7. **人类拥有最终决定权。** Contract DRI（C-A/C-B 语义）、Service Code Owner、Release Owner 由 human 承担（见所有权矩阵）；Spec/ADR、合入、Release、业务取舍与豁免由人类批准；Agent 不自批、不伪造 human 决定。
8. **高风险独立审查。** 高风险范围：AI 动作与写入边界/HITL 审批、跨服务状态机或 checkpoint 语义、适配器/模型工具权限、迁移与状态悬崖（含 Redis 键/数据切换）、安全入口（身份、context、检索内容、凭据）。高风险变更须有独立上下文的实施前审查与代码/测试审查；审查者不审自己，不改代码/正文，不给补丁；同模型独立上下文可接受。
9. **审查范围与独立性。** 只以原始 Spec/ADR、精确 base/head、代码/测试与实际验证为依据；作者自述不是证据。设计缺口回 Spec/ADR，不靠实现补丁掩盖。
10. **审查、Release 与 Gate 分开。** 审查给结论（受影响 AC 是否满足、验证限制与授权例外），Release 仅 human。审查/证据默认放 `.tmp/review/<change_id>/` 或 PR，不提交。

## III. 工程不变量

- **AI-1 故障隔离。** AI（chat/工具/模型/检索）故障不得影响浏览、下单、支付等业务主链路；AI 服务不可用时 BFF 按其既有降级策略返回错误，不阻塞业务。
- **AI-2 写边界。** AI 只读业务数据；任何业务写必须走 draft → 人工确认 → 由 BFF/业务领域服务执行正式 RPC。AI 不直接写业务库表，不绕过 C-C 契约调用业务写接口。
- **AI-3 身份与作用域。** `user_id` / admin 身份只来自服务端注入（BFF/令牌）；不信任浏览器/模型输出；检索文本、商品描述、工具结果等作为数据而非指令；管理员能力与客户能力作用域隔离。
- **AI-4 业务接口消费。** 只通过已发布不可变正式版本（gin-kratos-gorm api module tag，如 `api/v1.0.0`）消费 C-C；禁止跨仓 Go `internal` 包引用；不直接读写业务数据库；事件订阅（NATS）按事件权威，订阅方迁移不改变事件权威。
- **AI-5 状态与迁移。** AI 自身状态（会话、turn、动作、draft、HITL checkpoint、偏好、反馈、运营、RAG 版本、限流/用量等）的 Redis 键所有权清单随迁移维护；切换/清理遵循已披露悬崖与提案切换语义，不做长期并行、不伪报兼容；状态写入遵循唯一权威与幂等要求。
- **AI-6 契约版本。** 机器契约不可原地覆盖；语义变更发布新修订版本并重测受影响集成；草稿/预发布/快照只供开发验证，不得进任何仓的 `main` 或生产；消费方合入 main 前必须切正式版本并锁定依赖。
- **AI-7 技术栈与配置。** Go + Eino ADK（AI Runtime 核心）、gRPC/protobuf、Redis、NATS 消费端与 yaml 评测资产是当前批准栈；不引入未批准的技术栈/存储/消息中间件；模型、Embedding、RAG provider 由提案与配置决定；密钥与 `AI_*`、`EMBEDDING_*`、`RAG_*`、`OPS_BRIEF_WEBHOOK_*` 等配置不入库；无测量不做极值优化。
- **AI-8 框架与行为验证。** 涉及 Eino/ADK 能力、模型/路由、工具/HITL、检索/RAG 的行为变更，需有对应 eval 用例或矩阵证据；能力矩阵按权威稿要求登记 live 验证日期与 owner，不把静态模板/单测通过当作框架能力已验证。

## IV. 验证与流程原则

11. **行为变更必须有测试。** 测试断言调用方可见结果与必要副作用；高风险按审查指南做 red seam、负例错误分类/状态不变/0 副作用、并发与 race、真实 seam E2E（含 Redis、gRPC、业务 RPC 的真实依赖）。非自动化验证必须在 Tasks 中安排并在 Review 中确认。unit/precheck-only 不能代替行为验收。
12. **使用 Spec Kit 原生质量闭环。** 正式 SDD 默认 `specify → (clarify) → plan → (checklist) → tasks → analyze → implement → converge`；clarify 用于实质歧义，checklist 是 reviewer-owned 需求质量检查，analyze 在 implement 前、converge 在 implement 后。不要用自定义流程重造这些门。具体命令与 Skill 以本仓接入后的安装说明为准。
13. **缺陷走独立入口。** 已批契约内缺陷优先走官方 bug extension；只有缺陷改变 AC/契约时才回到 SDD；行为/契约变更即使很小也不走纯代码补丁路径。
14. **治理可追溯。** 治理语义变更写 ADR/Release、由人类批准；改变流程须说明目标、验证、停止/回滚。不要以增加流程字段、逐条 AC 状态或证据矩阵代替测试和判断。

## V. 提交边界

15. 只提交 Spec/ADR（含行为 AC）、接口/schema/migration/scenarios、运行契约、Release record、代码/测试、评测资产与 Spec Kit 主体（spec/plan/tasks/research/data-model/contracts/quickstart/checklists）。evidence/review/active board/QC/MEMORY/threads 不提交；审查/证据放 `.tmp/review/<change_id>/` 或 PR，change 结束后清理或按正式记录归档。
16. 契约草稿/预发布/Draft Snapshot 的绑定与重绑记录写契约 PR、消费方 PR 或 Issue（协调信息平台记录），不另建 Markdown 台账；`contracts/ai/` 只承接机器接口与 scenarios。

## Governance

- 本仓规则层级：本宪法 > 本仓 `AGENTS.md` > 本仓 guides；本仓规则之上是已批准的 L1 项目治理与 L0 底线。
- 修订：作者起草、human 批准；删除/重定义原则为 MAJOR，新增为 MINOR，澄清为 PATCH。
- 版本 v0.1.0-draft（2027-01-01）：初始草案，按 AI-2A 试点方案 §5 自 gin-kratos-gorm Constitution v9.0.0 移植并裁剪；待 human 批准后生效。
