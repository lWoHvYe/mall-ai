# Tasks: AI Runtime v2 阶段 3.5（SPEC-0044 / `AI-GUARDRAILS-01`）

**Input**: Design documents from `specs/0044-guardrails-middleware/`. **Status**: draft（human 批准 + PRE-REVIEW 通过前，`Phase 3+ 实现`不得开始；红 seam 可先红）。
**Executors**: `[mall-ai]` 本仓会话（单仓自携治理回写，§10.26）；`[human]` 裁决/批准/Release；`[reviewer]` 双独立审查（无豁免）。
**Evidence**: `.tmp/review/AI-GUARDRAILS-01/`（不提交，Release 后清理）。验证退码禁管道吞（live §7）。

## Phase 1: Setup & Gates & Red Seams

- [x] T001 [mall-ai] 起点核对与环境：`git fetch` 校验 HEAD ⊇ 声明起点 `origin/main@e5a9dc4`；redis 探测 16379→6380 记 START.md；`go list -m golang.org/x/text` 确认 v0.44.0 在图（R-3 论据快照存证）。
- [x] T002 [mall-ai] RED seam 集（只经现有可编译 seam，红而非编译失败；`internal/ai/runtime/guardrails_test.go` + `internal/services/ai/guardrails_flow_test.go`）：
  - 规则行为表驱动：`TestGuardrailRulesOutcomes`（GD-IN 注入族×全角/零宽/大小写变体、GD-OUT-PII 四形态经运行链接出、GD-OUT-PRICE 数据一致性、GD-OUT-COMMIT、GD-AX、GD-SM 经行为 seam 穷举——**纯函数级全分支单测随 T006 实现补齐**（PRE-REVIEW MJ-1 措辞定稿）；
  - `TestInputGuardIdempotent`：二次扫不叠框、用户本人消息不框、工具/上下文源均覆盖（单点断言：WrapToolCall 路径零检测码）；
  - `TestOutputGuardTailWindow`：48-rune 边界、EOF 冲刷、**error 路径先冲刷再传播**（终态语义不变）、检测器 panic/err→fail-open+告警断言；
  - `TestActionGateDenied`：策略表外→结构化 denied（JSON 形状断言）+ 0 副作用（被包工具不执行，计数哨兵）+ 畸形参数=denied + customer/admin 越面负例 + Streamable 防御面；
  - `TestHandlerChainOrder`：归一化→框定→gate→输出过滤互不踩踏（链序快照断言，R-2）；
  - `TestWrapModelCheckpointInheritance`（还债 B 红哨兵：现 t.Fatal 声明"未定稿"，T012 换真实双形态用例，删除哨兵必须携矩阵行）；
  - 等价基线快照：`TestEquivalenceBaselineSnapshot`（runtime：content/toolloop/cumulative+多Index归并+error 传递+conformance testdata 全量 digest）+ `TestGuardGoldenBaseline`（services：golden 9 例内容 digest）双档存 `.tmp`（MJ-3 扩容定稿）；
  - `AI_GUARDRAILS_ENABLED` 默认 true 哨兵（config 测试，现形可编译：反射/默认值断言）。
：独立上下文只读审 spec(v0.2.0)/plan/research/data-model/eval-corpus/quickstart/两清单+红态；guardrails-review 由 reviewer 勾；报告 `.tmp/.../PRE-REVIEW.md`；BL 清零方可继续。
- [x] T004 [human] 批准 SPEC-0044（v≥0.2.0→approved 1.0.0）；specs/README 行 draft→approved。

- [x] T003 [human→reviewer] **PRE-REVIEW（硬门，无豁免）**：两轮完成（pr0044c 首轮 APPROVE WITH COMMENTS：0 BL、MJ-1/2/3+MN-1/2/3；处置批 f8344c4；rv0044b 复核确认三 MJ 实质闭环并留三注——golden 时钟字段根因归一 b1023e30cea87bcd、证据 (parent,commit,tree) 三元绑定、MN-2 指认补全，注于 a0e8e0e 全关）。过程记录：pr0044/44b/rv0044 三次 429 中断如实存档。**✅ 门通过**
- [x] T004 [human] 批准 SPEC-0044 → **approved 1.0.0**（2027-01-01 ask-question；README 行已登记）。**Phase 2+ 解锁**
## Phase 2: Foundation（T004 后）

 `internal/ai/runtime/contract/guardrails.go`：`GuardrailConfig` 中性配置面（R-5）+ `AgentConfig` 接入 + platform/config `AI_GUARDRAILS_ENABLED`（默认 true）+ cmd/ai 接线。
- [x] T006 [mall-ai] `internal/ai/runtime/guardrails/`：rules.go（编译期正则表+NFKC/零宽/折叠归一化，x/text 直接化 go.mod 注记）+ policy.go（`policyDecide` 纯函数+工具面表）+ audit.go（3 metric 点位注册 + slog 采样行，无原文）。使 `TestGuardrailRules` 转绿。

## Phase 3: 护栏 handlers（US1–US3）

[x] T007 [US1] [mall-ai] `internal/ai/runtime/handlers_guardrails.go`：`inputGuardHandler`（BeforeModelRewriteState 单点框定+幂等）——`TestInputGuardIdempotent` 绿。**✅ inputGuardHandler：BeforeModelRewriteState 单点框定+幂等+围栏转义；instruction(state[0] system)不误框（实施中发现的真 bug，测试先行暴露）**

[x] T008 [US2] [mall-ai] `outputGuardHandler`（WrapModel Generate/Stream；尾窗状态机含 error 冲刷与 fail-open）——`TestOutputGuardTailWindow` 绿。**✅ outputGuardHandler：WrapModel 流式尾窗（48 rune）；豁免按帧种类非 role（真 adapter 每帧带空 ResponseMeta/role 空——两次插桩定位）；error/EOF 先冲刷；fail-open recover**

[x] T009 [US3] [mall-ai] `actionGateHandler`（Wrap{Invokable,Streamable}ToolCall；denied 不消费 endpoint；GD-SM summary 采信并轨）——`TestActionGateDenied` 绿。**✅ actionGateHandler：Invokable+Streamable 双挂点；denied 不消费 endpoint；denial 形状在 tool_result payload 透出规则 id（审计可见）**

[x] T010 [mall-ai] `adk_agent.go` 装配 Handlers 链（顺序=注册序，含 `TestHandlerChainOrder` 绿）；services 注入 GuardrailConfig 装配点。**✅ guardrailHandlers 注册序 normalize→input→gate→output；NewAgent enabled 走 handlers、disabled 保留旧构造路径**


## Phase 4: 还债（US4–US5）

[x] T011 [US4] [mall-ai] toolAwareModel→`modelNormalizeHandler`（WrapModel 内层）迁移；`newAgentWithModel` seam 保留；等价门复跑=基线快照对照全绿（conformance+golden+事件时序+Q1 ±10%）；**不可调和→停单回报 human（Q4=a），禁私变**；留迁移对照证据。**✅ 迁移等价三证：TestNormalizeParity（corpus 逐帧序列相等）+ runtime/golden 双 digest VERIFY 通过（3b993247/b1023e30 与迁移前一致）+ services 全族绿；Q4 未触发（无不可调和差异）**

[x] T012 [US5] [mall-ai] 还债 B 复验执行：双形态用例转绿定稿（三选一结论）；矩阵两行落位（Handlers 能力行 + 继承面结论行，ADR-0003 口径）；若揭示需改本仓包装用法→并入 Q4 回报；仅阶段 4 影响→open-work 记录。**✅ TestWrapModelCheckpointInheritance 红哨兵按规则退役（矩阵行同 commit 落位），TestCheckpointToolInheritance 双形态（构造丢弃式 wrapper / Handlers 链）断言 v0.9.24 框架 per-call 重绑工具集——§12#2 提前定稿入破坏面清单注记；全仓 go test ./... 零 FAIL**


## Phase 5: eval 与全量回归

[x] T013 [mall-ai] `deploy/eval/guardrails/` 三集语料入库（规模/变体按 contracts/eval-corpus.md；脱敏断言脚本扩展并跑绿）+ `cmd/ai-guardrails-eval` runner（显式退码）；跑出门槛报告（100%/≤2%/零漏/≤1%）。**✅ 三门槛语料入库 deploy/eval/guardrails/（injection 96 条=三源×10短语×编码变体、normal 222 条、pii-commitment 132 条含 12 条 output-control 对照）+ cmd/ai-guardrails-eval 进程内 runner：检出 96/96=100%、误报 0/222、零漏 120/120、误拦 0/12，rc=0；语料撞出并修复两处真实口径（承诺规则收紧为代词执行式、18 位数字按 BIN 前缀分证件/银行卡）；assert-fixture-redaction 按目录分支（fixtures 零 PII / guardrails 合成号段白名单+example.* 邮箱+结构断言），make verify rc=0**

[x] T014 [mall-ai] 全量回归：`make verify`；真 Redis seam 同 head ×2（既有实例、唯一键、只删己键）；`-race`；直通时延门复跑（阶段 2 Q1 口径，±10%）记录 SC-003；既有 v1/v2/turn/scope/CDC 全族回归绿（不放宽）。**✅ make verify rc=0；真 Redis seam 同 head ×2 全绿（SEAM-RERUN-T014.txt，既有 6380 实例/唯一键/只删己键）；-race runtime 全族+services 绿（RACE-T014.txt）；直通时延门（阶段 2 Q1 口径）A/B 复跑 TestQ1GuardrailLatency——护栏开启端到端 p95 同轮比 +0.94% ≤ +10%（GUARD-LATENCY.txt+证据 JSON）；Release HEAD 收口复跑记于 T018**

[x] T015 [mall-ai] 文档：configuration（`AI_GUARDRAILS_ENABLED`）、open-work F1 closed 注记（Release 时定格）、specs/README 状态、矩阵行复核与 state 一致性；`.tmp` 证据索引文件。**✅ configuration.md 增 AI_GUARDRAILS_ENABLED（默认 true+回退语义）；open-work F1 closed 注记（Release record 定格时改写）+ 口径更名注记 + known limitations；specs/README 与 README 状态行更新；矩阵行复核无"待验证"残留；.tmp/review/AI-GUARDRAILS-01/EVIDENCE-INDEX.md 建卡**


## Phase 6: 收口（治理回写自携——§10.26 教训项）

[x] T016 [reviewer] **CODE-REVIEW（硬门）**：独立上下文审实现/测试/证据（链序、fail-open、denied 0 副作用、尾窗终态、还债等价、eval 门槛真实性、语料脱敏）；报告入 `.tmp`；BL 清零进 human 门。**✅ 独立审查者 gd-reviewer（只读上下文）REQUEST CHANGES：3 BL（生产装配断链/链双挂/F1 未接线）+11 MN 全部证实、全部关闭（逐条证据入 CODE-REVIEW.md 关闭记录）；三门槛/等价 digest 复跑一致**

[x] T017 [human] 批准合入 main + Release record（默认开启声明、门槛实测、known limitations（live N/A、规则词表首发、denied 观察期）、还债两笔定格）。**✅ human 批准合入+Release（2027-01-01，ask-question 记录）；Release record 入 spec.md 文末**

[x] T018 [mall-ai] canonical 合并：SPEC-0006 §9 映射 + AI-GD-01..06 入 §4/§6（Release 时）；specs/README merged 行；**pilot（mall-governance）阶段 3.5 出口行由本会话直接提交**（含边界健康观察行；治理仓写前查 status/远端新鲜度，L-B 通道）。**✅ main merge `e1a3598`（分支 HEAD `76d1a8a`）；canonical 自携回写完成：SPEC-0006 v1.3.0 §4.2 AI-GD-01..06+§9 注记、SPEC-0044 Release record、open-work F1 closed 定格+观察项、specs/README 行、README 状态行；contracts/ai 零改动实证；mall-governance pilot §10.27 出口记录随本会话提交（见收口批）**

[x] T019 [mall-ai] `/speckit-converge` + Release 后 `.tmp` 清理 + 最终回报（push 状态/回写逐项）。**✅ /speckit-converge 执行：FR-001..011/SC-001..005/plan 触点/宪法 AI-1·3·7·8 逐项复核，首轮 2 项偏差（runner 未写契约承诺的本地报告、eval-corpus 文档与实现漂移）已在 `dff1b04` 修复合入并复验，复跑零未决发现 → Converged（tasks.md 除本勾记外零改动）；收口四件套 @dff1b04 全 exit=0（VERIFY-CLOSEOUT/CLOSEOUT.txt）**


## Dependencies & Completion Order

- T001/T002 → T003（PRE-REVIEW）→ T004（human）→ T005/T006 →（T007–T009 ∥ 分文件并行；T010 装配依赖 T007–T009 全部落地）→ T011（依赖 T008 链序稳定）→ T012 → T013/T014/T015 → T016 → T017 → T018 → T019。
- 红清单先红留证（AGENTS §4）；等价门与 Q1 门在 T011 前后各跑一次成对照。
- 单写会话驻留本分支；停单回报位=T011/T012（Q4/Q5 路径），触发即冻结回报，不私进。

## 完成定义

Release record + SPEC-0006 §9 映射合并 + AI-GD 族入 canonical + F1 closed + 矩阵两行定格 + eval 三门槛实测达标 + 等价门对照留档 + 双独立审查无未关闭 blocker + 治理回写逐项（含 pilot 出口行，本会话自携）。任一缺失即未完成。
