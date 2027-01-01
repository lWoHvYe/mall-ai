# Research: Guardrails on v0.9 Handlers（Phase 0）

**Date**: 2027-01-01 | 所有 spec 开放项已由 clarify 裁决（Q1–Q6）；本文处置技术未知项，源码引用=eino@v0.9.24 实测。

## R-1 输入面落点：BeforeModelRewriteState（单点唯一）

- **Decision**: 注入检测/框定只挂 `BeforeModelRewriteState`（handler #1）：遍历 `state.Messages` 中 assistant→tool 结果与 system 注入位（contextPrompt 属系统注入的检索/业务文本，同样扫），命中即整段替换为数据框定包裹（围栏 + 边界声明前缀 + 原文保留）；已含框定标记的段跳过（幂等）。
- **Rationale**: 框架文档明标"改消息的推荐位、变更持久化进 state、prompt-cache 友好"；消息列表是全部回灌文本的公共汇聚点（工具结果/上下文注入/未来检索直注同覆盖），天然满足 FR-003"同源规则、单点唯一、禁双实现"；WrapToolCall 出口只覆盖 tool 面（窄）且在 state 之前，选它反而要为 contextPrompt 另开第二点。
- **Alternatives**: WrapToolCall 出口+注入点双挂（双实现，违 FR-003，否）；AfterModelRewriteState（输出方向错位，否）；GenModelInput 定制（改的是送给模型的投影非 state，跨轮持久化缺失，否）。
- **成本**: 每模型调用扫 ≤20 条窗口（scope 化后上界确定），规则为线性扫描正则集，量级微秒；由 Q6 时延门兜底。

## R-2 输出面链：WrapModel 双分支 + 48-rune 尾窗

- **Decision**: 输出拦截挂 `WrapModel`：包 Generate（全文一次过滤）与 Stream（对 `*schema.StreamReader[*schema.Message]` 做尾窗改写：每帧内容进入 hold-back 缓冲，仅放行超出尾部 48 rune 的部分；EOF/错误冲刷余量——错误路径同样先冲刷再传播 err，不吞终态语义）。
- **Rationale**: 框架把"处理/转换响应流"列为 WrapModel 推荐用途；此处位于 ADK 事件之前 → v2 事件、历史 append、usage 文本天然同源（FR-004）。48 rune 覆盖典型 PII/承诺词跨帧距离（手机号 11、身份证 18、承诺短语 ≤24，加变体余量）。
- **Alternatives**: AfterModelRewriteState 改最后消息——对**流式**已发出帧无效（事件在流上已外发），否；service 层过滤——破坏"单一链"并复制规则面，否。
- **链序（handler 注册序即执行序，需断言互不踩踏）**: 归一化 handler（还债 A 的 toolAwareModel 收编体，WrapModel 内层）→ 输出 guard handler（WrapModel 外层链后段）；两 handler 各为独立 `ChatModelAgentMiddleware` 实例，链式包装顺序=注册序（框架 wrappers 顺序 docs 对齐后由集成测试钉死，红清单含"顺序负例"）。

## R-3 规则归一化与依赖（AI-7 红线核查）

- **Decision**: 归一化=NFKC（`golang.org/x/text/unicode/norm`）+ 零宽剥离（U+200B/200C/200D/2060/FEFF rune 类，stdlib 判类）+ 大小写折叠（strings.EqualFold 语义的 Lower 展开）；x/text **已在依赖图**（go.mod:95 indirect v0.44.0，modcache 在库），本单将其从 indirect 提升为直接 require——非新增第三方栈（宪法 AI-7 指"未批准的技术栈"，x/text 属既有 Go 生态依赖），PRE-REVIEW 材料含此论据。
- **Alternatives**: 手写 NFKC 子集（全角→半角映射表）——被否：覆盖不全且易错，安全面不值得省一个既有模块的直接化。
- **规则载体**: 全部编译期 `regexp.MustCompile` 表（注入模式/PII 形态/承诺词面/参数边界），规则 id 化（GD-IN-*/GD-OUT-*/GD-AX-*），纯函数返回 `(ruleID, spans)`——表驱动单测穷举。

## R-4 动作 gate：WrapInvokableToolCall + WrapStreamableToolCall 双覆盖

- **Decision**: gate handler 同时实现两挂点（本仓工具均 Invokable；Streamable 面为防御性覆盖），`tCtx.Name` 定位策略表；denied=**不消费 endpoint**（0 副作用）直接返回结构化 JSON `{"denied":true,"rule":"GD-AX-*","message":"..."}` 作为 tool 结果（模型可见可改口，Q3=a）；参数解析失败=denied（畸形即拒）。Enhanced 变体本仓工具未实现，不挂（记录，防死代码）。
- **Rationale**: 框架文档明确 Wrap*ToolCall 在请求时包裹执行，早于工具体=早于任何 Redis/业务读；结构化 denied 与既有工具错误分类（ToolError*）语义正交且不产生 error 终态。
- **Alternatives**: error 返回（终态化，违 Q3，否）；只在 tool 体内自检（策略散落 9 个工具，无单点审计，否）。
- **F1 并轨**: `tool_result.summary` 采信规则（白名单形状：仅计数/无 URL/无凭证形态/≤256）实现在 gate/输出框架内——生产工具伪造 summary 的形态由该断言拦截（事件侧 toolResultPayload 已透传，规则收紧点=findings 归档处，实现期定位 plan 注）。

## R-5 中性配置面（services→runtime）

- **Decision**: runtime 侧新增 `GuardrailConfig`（contract 包，Eino-free）：`Enabled bool`、`DenyAuditSample int`、（预留）`RuleOverrides` 空表——由 services 装配经 `AgentConfig` 传入；`AI_GUARDRAILS_ENABLED` 环境变量入 platform/config（默认 **true**：安全入口默认开，显式关=发布配置事件，Release record 披露）。
- **Rationale**: 边界纪律 D1（Eino 类型不出 runtime；services 只见中性结构）；默认关闭=危险默认，否。
- **Alternatives**: 全局变量/包级开关（不可测、越界，否）。

## R-6 还债 B 复验设计（WrapModel×checkpoint 工具继承面）

- **Decision**: 两形态真 ADK 用例（fakeendpoint/model 注入，无凭据）：
  1. handler 注入工具面（`BeforeModelRewriteState.ToolInfos` 改写）→ 运行中断点 checkpoint → resume → 断言恢复后模型调用看到的工具集；
  2. 旧式包装层改工具列表（模拟原 toolAwareModel 若曾改 tools）→ 同流程对照。
  结论空间=继承/不继承/条件继承+边界（矩阵行 + `TestWrapModelCheckpointInheritance...` 双用例锚定，断言"本仓依赖面为零"：本仓 handlers 不靠包装层改工具，工具集单一权威=ToolsConfig+ToolInfos）。
- **Rationale**: 提案 §12 #2 断言"WrapModel 改工具列表不被 checkpoint 继承"；框架新版把 WithTools 收归框架自管（handler.go WrapModel 文档），本仓收编后不再有"包装层改工具"形态——复验是把该论断从 prose 变成用例（§10.23 纪律②）。
- **Alternatives**: 仅文档引用上游 changelog（prose 断言，违纪律，否）。

## R-7 eval 样本集与门槛执行

- **Decision**: `deploy/eval/guardrails/{injection.json,normal.json,pii-commitment.json}` 三集（Q6 规模），条目=输入文本+期望（rule id 集/无命中）+源标签；断言 runner=`cmd/ai-guardrails-eval`（同模块新命令，复用 ai-eval 分层模式：框架 conformance 与业务 eval 分离，§5-4）；跑法=进程内直接调 runtime handler 链（无网络无凭据）；门槛=SC-002/003 值，runner 退出码非零即不达标；脱敏断言脚本扩展覆盖本目录（无真实用户数据/无凭据形态，同 §5-2）。
- **Alternatives**: 把样本塞 conformance YAML（混语义，违 §5-4 分离，否）。

## R-8 时延门与观测点位

- **Decision**: metric 3 点：`mall_ai_guardrail_input_annotations_total{rule}`、`mall_ai_guardrail_output_interceptions_total{kind}`、`mall_ai_guardrail_action_denials_total{tool,rule}`；审计=slog 结构化行（rule id+turn_id+计数，无原文）；性能断言=Q1 出口门复跑（既有 fakeendpoint harness，±10% 记录进包 evidence）+ 每回合规则扫描上界微秒级由基准用例记录不卡门。
- **Rationale**: 数值门集中在 Q1 既有口径上复用，不造第二测量体系（阶段 2 教训）。
