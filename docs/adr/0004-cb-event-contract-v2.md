# 0004 — C-B 事件契约 v2：词汇、增量演进纪律与降级策略

| 项 | 值 |
|---|---|
| Status | **Accepted**（human 2027-01-01 随 SPEC-0041 T009 批准；草拟同日经 PRE-REVIEW BLOCK→Q7 裁决→T035 复核 PASS） |
| Change ID | `AI-STREAM-V2-01`（SPEC-0041） |
| Date | 2027-01-01 |
| Deciders | human（Contract DRI，最终批准）；lead（作者/Orchestrator） |
| Related | SPEC-0041；SPEC-0007 §3.2/§6（AC-AIC-06）；SPEC-0009 AC-AIP-02；gin SPEC-0021/0022（同步清单）；ADR-0003（矩阵/证据门）；`contracts/ai/README.md`（版本发布流程）；governance live 文档 §2.1/§3；pilot §10.20/§10.21 |

## 背景

阶段 1 交付了 runtime 单一边界与中性词汇表 v0（内部），但对外 SSE 事件仍是旧集（`delta/tool/draft/attribution/error/done`），且非真流式聚合交付。提案 D2 定义事件流唯一真相与 v2 事件集；§8 行 1 将其定为行为 AC 变更由阶段 2 承接。多仓复审（§10.21）确认：C-B 是两仓唯一会反复触碰的高危接缝——阶段 4（interrupt 产生）、阶段 5（子 agent 事件透出）都会继续扩展事件面。若 v2 仍按"一次定稿、后续再破坏"设计，将触发 human 启发式中的"破坏性联改=拆分问题"信号。

## Decision

1. **词汇一次定稿，产生端分期解锁**。C-B v2 事件集定义为 9 类：`delta | tool_call | tool_result | interrupt | draft(action_id, action_type) | attribution | usage | done | error`；每个事件必带 server-issued `turn_id`（AI-TA-01 对新事件同样成立）。阶段 2 仅产生其中 8 类；**`interrupt` 为词汇-now、语义-then**：schema 与 scenarios 仅做结构断言，产生端行为由阶段 4 自身 spec/AC 定义。理由：避免第二波契约变更；同时禁止在阶段 2 声称任何 interrupt 行为能力。
2. **增量演进纪律**。C-B 段此后只增不改：新增事件类型/字段 = contracts/ai **minor** bump；破坏性收紧（删除/改语义/改必填）= major + 双仓 human 门 + 披露。`tool` → `tool_call`/`tool_result` 的重命名是一次性的、随 SPEC-0041 supersession 完成的唯一破坏面；此后同类改名禁止。
3. **消费方降级策略入契约**。任何消费方（gin BFF、storefront、admin-web）遇到**未知事件类型** MUST 跳过并告警（metrics/log），MUST NOT 中断流或报错给终端用户；已识别事件的必填字段缺失才构成 error 语义。该策略是"直接切换 + EMC N/A"（提案 §6/§10.20 第 5 条）的兼容性兜底，写入 SPEC-0021/0022 与 scenarios。
4. **v2 payload 传输映射（Q7，2027-01-01 human 裁决）**。`AIChatEvent` 新增唯一字段 `payload_json`（string, optional）承载 v2 结构化载荷；per-event 载荷 schema 由 C-B 声明：`tool_call` → `{"name","arguments"}`；`tool_result` → `{"name","ok","summary","truncated"}`（内容按脱敏/截断规则）；`usage` → `{"prompt_tokens","completion_tokens","total_tokens","cost_cents"}`；`interrupt` → 阶段 2 保留（仅 schema）。既有 9 字段零变更、语义不变（`tool` 字段仅继续服务历史读取，不再新产生）；wire 向后兼容（旧 consumer 忽略未知字段）；proto type 注释随契约 PR 更新为 v2 集（注释非 wire 语义）。BFF MUST 将 `payload_json` 透传进 v2 SSE 事件，并对未知 type 执行 warn+metrics+skip 降级。
5. **版本与绑定**。随 SPEC-0041 契约 PR 发布 `contracts/ai v1.1.0` = **C-A additive minor**（唯一新增 `payload_json`，既有字段零变更）+ **C-B 新增段**；草稿期消费方按 Draft SHA 绑定登记（L1.4/L1.5），重绑/作废走通知；pre-main guard 拦截草稿/预发布进 main。
6. **补偿机制为 ADR 生效条件**。本决策的增量纪律依赖 §10.21 最小机制集（双侧共用 scenarios/CDC、绑定登记、pre-main guard）持续存在；任一缺失期间发生的 C-B 变更须回 human 裁决，不得默认"文字纪律会兜底"。

## Alternatives rejected

- **字段复用承载第二语义**（Q7 (b)，PRE-REVIEW 否决）：给冻结字段加第二含义比新增 optional 字段更破坏契约单义性。
- **signal-only 事件**（Q7 (c)）：usage/tool 载荷到不了消费端，D2"唯一真相源"与前端展示目标打折。
- **interrupt 延到阶段 4 再入词汇**（Q4 (b)）：契约少一次动作，但阶段 4 将再触发一轮"schema+双侧 scenarios+前端"联动波；且降级策略已使未产生事件类型零成本。
- **major v2 整包**：无 C-A 破坏事实支撑，白白重验全部引用。
- **按 EMC 双版本并行**：与已批准的直接切换策略冲突（提案 §6 行 2、clarify A 系列），代价大于收益（单团队、WIP=1、排空窗口成立）。
- **降级策略只写 gin 侧不进契约**：会把"新增事件 = 兼容性动作"重新变成破坏性联改，正是 §10.21 要防的形态。

## Consequences

- C-B 成为与 C-A 同级的版本化机器契约段，`contracts/ai/README.md` 需补 C-B 段说明（生成/校验命令、scenarios 追溯规则）。
- 阶段 4/5 的事件扩展成本被压到"minor bump + consumer 可选跟进"，两仓接缝健康观察项（§10.21）将按 additive/breaking 比验证本纪律是否真实生效；连续破坏性联改仍触发重切评估条款。
- `tool` 旧事件名在 Release 后仅存于历史映射（SPEC-0007 §4.1），当前契约无兼容别名。
- 本 ADR 不改任何运行时行为；实现与验收全部在 SPEC-0041 tasks。
