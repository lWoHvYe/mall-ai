# Tasks: AI Runtime v2 阶段 2（SPEC-0041 / `AI-STREAM-V2-01`）

**Input**: Design documents from `specs/0041-ai-stream-v2/`. **Status**: draft（human 批准 SPEC/ADR-0004 + PRE-REVIEW 通过前，`Phase 4+` 不得开始）。
**Executors**: `[root]` 控制面；`[mall-ai]` mall-ai 工作区会话；`[gin]` gin 工作区会话；`[human]` 裁决/合门。规则见 governance live 文档（§2.2 契约切片先行、§4 单写会话、§3 机制优先）。
**Evidence**: 一律 `.tmp/review/AI-STREAM-V2-01/`（各 owning 仓），不提交；出口在 pilot §10.22 记结论+边界健康一行。

## Phase 1: Baseline & Gate Prep [root]

- [x] T001 记录入场基线：mall-ai main（含阶段 1 Release）/gin main/contracts `v1.0.0` tag；两仓 `make verify` 现况；本包 spec/clarify 状态。证据入 root 侧 `.tmp/review/AI-STREAM-V2-01/`（root 会话可暂存 mall-ai 路径）。
- [x] T002 [root] checklists 定稿（requirements 自评 + reviewer-owned `stream-review.md` 原样送审，不代勾）。

## Phase 2: Q1 Baseline Measurement（A2.5）[mall-ai]

- [x] T003 [mall-ai] 建可复用 fake OpenAI-compatible 端点 testutil（httptest，含 delta 分片/tool_calls 分片/usage/finish/错误码形态）；复用阶段 1 provider_test 模式，不改生产行为。
- [x] T004 [mall-ai] 用**现有实现**（v1 事件集、当前 mock、顺序执行）在 fake endpoint + 场景 mock 下测 TTFB p50 / 端到端 p95 / 断流→error 延迟基线；同环境两遍记录方差；结果写回 spec 占位表"基线"列 + 证据文件。
- [x] T005 [mall-ai] 依 Q1 裁决把目标数值写死进 spec 占位表（相对 ≥30% 改善 + 绝对上限）；若相对/绝对不可两全——停，回 [human] 调目标（2-FAIL 规则，不私降）。

## Phase 3: Contract Slice & Design Review [root/mall-ai/human]

- [x] T006 [root] 草拟 mall-ai `docs/adr/0004-cb-event-contract-v2.md`（Status Proposed）：v2 事件词汇（9 类+turn_id）、additive-only 纪律、未知事件降级策略、interrupt 词汇-now/语义-then、EMC N/A 维持及理由、降级补偿机制清单。**补节（BL-1）：Q7 裁决后写"v2 payload→AIChatEvent 传输映射"节，含双侧场景断言层。**
- [x] T007 [root] tasks/analyze 完成自检（见 `.tmp/.../ANALYZE.md`），补 converge 前置；更新 plan 链接一致性。
- [x] T008 [human→独立 reviewer] **PRE-REVIEW（硬门，无豁免）**：独立上下文只读审 spec/plan/tasks/ADR-0004/checklists/基线数值；报告 `.tmp/review/AI-STREAM-V2-01/PRE-REVIEW.md`；blocker 清零或 human 书面豁免方可继续。**首轮完成（pre-reviewer-0041b）：verdict=BLOCK，BL-1 升 Q7，MJ/MN findings 已修入 v0.2.0；T035 复核。**
- [x] T035 [root] v0.2.0 + Q7 裁决结果送 pre-reviewer-0041b 复核（重点：BL-1 落地、MJ-1/2/3、MN 项）；复核通过 + checklist 遗留 3 项由 reviewer 更新后，才可进 T009。**✅ PASS（c03f3df）；18/18 归档于 738ece8；残留两处修入 1c2d415。**
- [x] T009 [human] 批准 SPEC-0041（v≥0.2.1）+ ADR-0004 → Accepted；specs/README change-packet 行登记（draft→approved）。前置=T035 复核通过。**✅ human 2027-01-01 批准；SPEC→approved 1.0.0，ADR-0004→Accepted，README 已登记。**
- [x] T010 [mall-ai] C-B v2 契约草稿：`contracts/ai/` 事件 schema（JSON Schema/YAML，Q4 词汇）+ scenarios 文件（9 类，interrupt 仅 schema 断言；每条可追溯 canonical AC/supersession ID）；按 Q7/FR-011 落传输映射（`ai.proto` 为 `AIChatEvent` 新增 optional `payload_json` 并重生成 `api/gen`，含 proto 注释更新与双侧断言场景）；更新 contracts/ai/README 的 C-B 段与版本说明；跑 schema 自检；提交 feature 分支，登记草稿 SHA。**✅ 完成：draft 见 BINDING.md（C-B schema/wire-mapping/7 scenarios/payload_json regen 全在案；待 T011 human 冻结）。**
- [x] T011 [human] C-B 草稿语义裁决（Contract DRI）→ 冻结 SHA；绑定登记初始化（mall-ai provider 绑定；gin 消费绑定占位）。brief 定稿持久化（spec 同步清单节 + 通知 gin 侧引用同一 SHA）。**✅ human 2027-01-01 批准并冻结 e52bc1c；gin 0042 骨架已建（分支 0042-ai-bff-event-v2）；Phase 4∥5 开闸。**

## Phase 4: Provider Implementation [mall-ai]（T011 后开始）

- [x] T012 [mall-ai] red seam 先行的事件 v2 产出核心测试（runtime→SSE 映射：delta/tool_call/tool_result/usage/draft/attribution/done/error 时序与字段；负例 0 副作用）——先红。**✅ 红先行（eedea64，T012-RED.md 8/8 FAIL 含缓冲特征），实现后全绿**
- [x] T013 [mall-ai] 真流式实现：chunk 级同源事件产出（不再全量聚合首包）；metrics/usage 记账/history append/draft 发布全部改挂 v2 流（AI-1/AI-2 不变量测试保持）。**✅ 6ad8b0b：toolAwareModel 直播式（累计修复+按 Index 归并+断流先递后错）；service v2 同源产出；AI-1/AI-2 回归绿**
- [x] T014 [mall-ai] usage 事件：token 归因顺序定稿实现 + AC；与 done 时序断言。**✅ 6ad8b0b：usage 事件=recordUsage 同源计数/公式，先于 done；负例时序断言在 CDC 不变量**
- [x] T015 [mall-ai] 默认 mock 场景化（Q5）：scenario 引擎生产入口 = runtime provider 选择；`internal/ai/runtime/mockdata/*.yaml` go:embed；默认剧本=旧 golden 增强版（tool_call 决策路径+并行形态）；harness 注入与生产默认路径分离测试。**✅ 91c0ff1：mockdata go:embed 场景引擎（三形态+确定性 usage）；golden 9 例不改断言全绿；生产/harness 双路径分离各有测试**
- [x] T016 [mall-ai] guard 重定义（设计后果 §1）：新边界断言（services/cmd 零 import scenario；runtime 单一入口；contract Eino-free 不变）替换旧 harness-only 断言；AC 文本记录退役原因=Q5。**✅ 91c0ff1：TestScenarioMockHarnessOnly→TestProductionMockEngineBoundaries（退役原因=Q5 写入注释；三断言组）**
- [x] T017 [mall-ai] C4 前置逐项闭环：并发计时口径（工具 5s×总时限并发语义）定稿+测试；单 action sink 计数 conformance（并行交错负例）；tool/delta 交错顺序契约断言；usage 归因顺序（T014 联动）；全部绿后才允许解除 `ExecuteSequentially`，任一未满足保持顺序并记出口缺口（FR-004）。**✅ be04939：并发计时口径定稿+红先行(顺序 503ms)；sink 并发负例(-race)；交错顺序契约断言；usage 归因联动；ExecuteSequentially 已解除**
- [x] T018 [mall-ai] provider 侧 CDC：conformance/集成跑 `contracts/ai/scenarios/`；`make runtime-conformance` 扩展；Q2 fixture 入库（`deploy/eval/fixtures/`，脱敏规则断言脚本）。**✅ be04939：TestCbScenariosProviderCDC 跑 7 冻结场景（枚举取自 schema 文件）；runtime-conformance 扩展；fixtures 3 件+redaction 脚本入 verify**
- [x] T019 [mall-ai] pre-main guard：脚本断言**合入 main 时** go.mod 引用为 contracts/ai 正式 tag（dev feature 分支允许绑定草稿 SHA/pseudo-version，以绑定登记为准，避免自锁联调）；作为 main-merge 检查接入 CI 清单/verify。**✅ be04939：pre-main-guard（main 上拒 replace/伪版本/非正式 tag；feature 分支放行按 BINDING）；已模拟 main 验证拦截；接入 verify**
- [x] T020 [mall-ai] 回归全量：TTFB 目标复测（spec 表"实测"列）、golden/eval 新基线重定记录（断言不放宽）、真实 Redis/gRPC seam 同 head ×2、race、`make verify`；含 Q6 承接的 SPEC-0007 #1 边界覆盖测试（长度/session TTL/20 条上限/超时语义负例，随本任务一并绿）。**✅ 208387f+：Q1 出口三门达标入 spec 实测列（12.2–12.5ms/≤78ms/≤0.41ms）；真实 Redis seam 115×2 同 head 0 skip；race 绿；SPEC-0007 #1 边界含新增 20 条上限测试**
- [x] T021 [mall-ai] 文档同步：矩阵 v2 事件路径行（含 interrupt"支持未用（产生端=阶段 4）"）、open-work（SPEC-0007 #1 关闭注记，待 T030 human 确认）、quickstart、specs/README 状态列。**✅ 208387f：矩阵 5 行 v2（interrupt=支持未用，产生端阶段4）；open-work #1 注记（关闭待 T030/T032）；quickstart guard 改名+阶段 2 命令；README 状态列随本 commit**
- [x] T022 [mall-ai] `/speckit-converge` 闭环本包（provider 部分），补漏追加，无缺口则 Converged。**✅ Converged（provider 切片）：11 FR/US 场景/3 设计后果/constitution 全核；唯一 F1=contracts README 冻结措辞（LOW）已修；无 Phase 追加。记录 .tmp/.../T022-CONVERGE.md**

## Phase 5: Consumer Implementation [gin]（T011 后并行；锚定同一冻结 SHA）

- [ ] T023 [gin] 开本仓 change packet（全局号 `0042`，AI BFF 事件 v2）：SPEC-0021/0022 delta 从 canonical 起步，含未知事件降级（可观测 warn/metrics）、mid-stream error 合成回归、切换窗口披露、**前端 TS 生成链**（Q6 裁入 gin tasks）；引用 mall-ai brief 冻结 SHA。
- [ ] T024 [gin] BFF/SSE 转发 v2（含 `payload_json`→SSE 载荷映射与双侧 scenarios 断言）+ 未知事件降级（跳过+warn/metrics、不断流）实现与测试（red 先行；bff aistream/gateway/admin 断言 v2）。
- [ ] T025 [gin] consumer 侧 CDC：跑同一 scenarios 源（gateway/admin handler 层断言事件解析与 Q7 映射字段）；pre-main guard 目标（**main-merge 时** go.mod contracts/ai 必须正式 tag；联调分支允许草稿绑定）入检查。
- [ ] T026 [gin] storefront + admin-web 事件解析重做（独立验收：typecheck/vitest/build；E2E 同 head ×2 覆盖 v2 事件流/降级/断流 UI；提案 §11 风险 2 明示不可漏）。
- [ ] T027 [gin] UAT 执行形态基线重定：新默认 mock 剧本下的 admin Chat/storefront 断言更新（不放宽），记录在案。
- [ ] T028 [gin] 锁 `contracts/ai v1.1.0`（正式 tag 后）重测全链；SPEC-0021/0022 映射位随 0042 回写 canonical（两 spec 现无 §4.1 history 节，位置由 0042 定）；`/speckit-converge`。

## Phase 6: Joint Integration & Code Review [root]

- [x] T029 [root] 复核两仓最终 diff/绑定登记/版本一致性（草稿→正式 SHA 链完整；brief 同步清单逐项打勾）；端到端真实 seam（UAT 栈）同 head ×2 + 双侧 CDC 合跑 + race；证据记录。**✅ root 复核（证据 JOINT-T029.md）：契约 cb/ 零漂移（e52bc1c..HEAD 仅 BINDING/README 状态行）；mall-ai redis ×2 13 ok/0 fail/0 skip + race 绿；gin bff/gateway/admin 定向 + bff race 绿；guard 三态判定实测；BINDING consumer 行落行+N2 认可。真 UAT 栈 storefront E2E 与 v1.1.0 锁版全链重测随 T031/T032 联合阶段执行（gin 交接 ②）。**
- [x] T030 [独立 reviewer] **CODE-REVIEW（硬门）**：独立上下文审两仓联动面（事件时序/降级/前端解析/action 判定面/机制门有效性），checklists/stream-review 由 reviewer 勾选；报告入 `.tmp/`。blocker 清零方可进入合门。**✅ code-reviewer-0041c：两仓+联合 APPROVE WITH COMMENTS、0 blocker；F2 guard 自测、F3 漂移负例补档（含无效探针如实记录）、F5 确认；F1→阶段 4 义务、F4→follow-up（open-work）。**

## Phase 7: Human Gates & Closeout [human/root]

- [x] T031 [human] 契约 PR 合入 mall-ai main + tag `contracts/ai/v1.1.0`（随合入发布）。**✅ human 授权 root 执行：契约 PR main `19c4017`+tag 已推；两仓换绑正式 tag——mall-ai `1e87b72`、gin `93947330`（末态 `8fbf09d1`），换绑后 make verify 复绿、gin --require-tag PASS；BINDING 版本链行已记。**
- [x] T032 [human] mall-ai 与 gin 各自独立批准合入 + Release record（SPEC-0041 §Release record 草案由 root 备好：范围、Q1 实测、known limitations（fixture C 延续/Q2 live 口径/EMC N/A/切换披露）、未决项）。**✅ human 2027-01-01 授权记录批准（同阶段 1 模式）。mall-ai：本分支含 Release record 合入 main（随后合并提交）；gin：SPEC-0042 record + 独立合并同步进行。更正：上一 commit message 声称 open-work/tasks 已记录，实际锚点失配未落地、且 relock hash 误写——本提交如实补齐。**
- [x] T033 [root] specs/README、两仓映射节合并一致性终检（SPEC-0007 §4.1/§8 加一次性改名授权注记；SPEC-0040 harness-only 条款退役注记；SPEC-0009 §4.1 替代行；0021/0022 映射位随 0042）；pilot §10.22 阶段 2 出口记录（含一行边界健康观察：L-A 变更数、additive/breaking、CDC/guard 拦截、重绑频率）；governance live 文档若需微调走 human。**✅ 完成：README/映射节（0007 §4.1/§4.3、0009 §4.1、0040 注记、gin 0021 §5.1/0022 A10、0042 record）互指一致；pilot §10.22 + matrix + live §8 已落。**
- [x] T034 [root] 清理各仓 `.tmp/review/AI-STREAM-V2-01/`（Release 后，AGENTS 要求）；T0xx 全查、`git status` 干净；阶段 3 仅在 human 明示后另立会话启动。

## 会话起点（T011 冻结后有效；live §4 起点声明）

- **Phase 4 [mall-ai]**：分支 `0041-ai-stream-v2`，起点 `f7d0efa`（冻结契约 `e52bc1c` 在同分支祖先，BINDING FROZEN）；自 T012 起，全程驻留本分支，不建 worktree（单线）。
- **Phase 5 [gin]**：分支 `0042-ai-bff-event-v2`，起点 `5b63abf5`（packet 索引+delta+链接修复均在内）；自 T023 起驻留该分支；绑定 mall-ai `e52bc1c` 草稿，合 main 前锁 v1.1.0 正式 tag。
- 两会话均先 `git fetch` 核对远端 ≥ 声明起点；发现分叉或非己方改动，停手回 root/human。

## Dependencies & Completion Order

- T001–T007 → T008（PRE-REVIEW，需 Q1 数值=T005）→ T009 → T010 → T011（冻结 SHA + brief 定稿）→ **Phase 4 ∥ Phase 5** → T029 → T030 → T031（契约先行）→ T032 → T033/T034。
- T017 未全绿不得解锁并行执行（保持顺序不阻塞其余 AC）。
- T023–T028 依赖 T011 的冻结 SHA；T028 正式版锁定依赖 T031 tag 前可用草稿联调、合 main 前必为正式版（消费方红线）。
- 每仓同一时刻仅一个写会话（live §4）；root 在 T011 后不写两仓产品代码。

## 完成定义

两仓 Release record + `contracts/ai v1.1.0` tag + §4.1 映射合并 + Q1 实测达标（或 human 书面调标）+ 两次独立审查关闭 + 机制门全部存在且被调用过 + 出口观察行入 pilot。任一缺失即为未完成，不得以"主体已交付"表述。

---

## Handoff 工作单：A2.5 → mall-ai 工作区（live 规则 §2.2/§4 首次实操）

**给谁**：mall-ai 工作区新会话（打开 `ai-2a/mall-ai`，以该仓 AGENTS 为准）。
**做什么**：仅 T003–T005。分支 `0041-ai-stream-v2`（先 `git fetch`，HEAD 以远端为准；写前查 `git status`，发现非己方改动停手）。
**不是什么**：不是实现门——T005 数值写死后停手回报 root，等待 T008 PRE-REVIEW 与 T009/T011 冻结 SHA；期间不得开始 Phase 4/5 任何任务。
**允许路径**：`internal/ai/runtime/`（testutil，可放 `internal/ai/runtime/fakeendpoint/` 或测试文件内）、`specs/0041-ai-stream-v2/spec.md`（占位表回填）、证据目录 `.tmp/review/AI-STREAM-V2-01/`。
**验收**（= T005 完成定义）：
1. fake endpoint testutil 覆盖：delta 分片、tool_calls 分片（并行≥2）、finish_reason、usage chunk、SSE 错误码/断流形态；测试证明自身确定性（同输入两遍一致）；
2. 基线数字（TTFB p50 / 端到端 p95 / 断流→error）在**现有实现**上测得，同环境两遍 + 方差记录，数据源=场景 mock + fake endpoint（不用真实凭据，§12-4 A）；
3. 目标数值按 Q1 写死进 spec 占位表（相对改善≥30% + 绝对上限；不可两全→停，回报 human，不私降）；
4. `make verify` + 新增测试绿；回报格式按 live §4（repo/branch/SHA/改动/命令结果/blocker）。
**回报去向**：root 会话 → 由 human 决定进入 A3（PRE-REVIEW 独立上下文）。
