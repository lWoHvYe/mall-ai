# Tasks: 模型驱动 HITL interrupt/checkpoint（AI-HITL-V2-01）

**Input**: [spec.md](./spec.md) / [plan.md](./plan.md) / [research.md](./research.md) / [data-model.md](./data-model.md) / [contracts/cb-interrupt.md](./contracts/cb-interrupt.md) / [quickstart.md](./quickstart.md) / [checklists/hitl-review.md](./checklists/hitl-review.md)
**Rules**: 测试完成=已执行并转绿（非"写完"）；每条实现任务须命中目标分支；红先行；负例断言"0 副作用+状态不漂移+错误分类"；治理回写本会话自携。

## Phase 1: Setup（基线与护栏位）

[x] T001 [mall-ai] 基线定格：迁移前 HEAD 记录既有 HITL 行为对照 digest（fakeendpoint 脚本 Start/Check/Resume/Abort 事件与键面快照）入 `.tmp/review/AI-HITL-V2-01/HITL-BASELINE.md`；长期锚点若需回归复验一律入 `specs/0045-hitl-v2/baselines/`（不入 .tmp，0044 规则）。**✅ HITL-BASELINE.md（特征化运行全绿+现状事实清单）**

[x] T002 [mall-ai] `internal/platform/metrics/`：注册两族新 counter——`mall_ai_hitl_review_runs_total{outcome}`（interrupted|completed_without_interrupt|fault）、`mall_ai_hitl_validation_rejections_total{kind}`（missing|owner|oversize|corrupt|version|state）+ `mall_ai_hitl_interrupt_events_total`；单点 MustRegister（防 0044 双注册事故）；`TestHitlV2MetricsRegistered` 绿。**✅ 三族 counter 单点注册（init 单点+全包 gather 隐式保证；MN-4 修正原"独立命名测试"失实措辞）；outcome 实际 5 值 interrupted|completed_without_interrupt|fault|resumed|resume_fault（MN-2 对齐），rejections 6 kind 全发射（MJ-1：owner/missing/corrupt/state/oversize/version）**


## Phase 2: Foundational（红测试先行——全部先红后绿）

[x] T003 [mall-ai] 红灯组 A（runtime）`internal/ai/runtime/review_flow_test.go`：`TestReviewFlowInterruptsAndPersists`（模型调 `request_admin_review` → interrupt 事件+checkpoint 落 store+info 仅引用面）、`TestReviewFlowNoInterruptFailsClosed`（模型直接作答→ErrNoInterrupt 语义、store 零写入）、`TestReviewFlowSizeCapRejects`（构造 >65536 → fail-closed，kind=oversize）、`TestReviewFlowResumeReplayDeterministic`（GetInterruptState 重放分支返回 REVIEW_CONFIRMED，无二次 interrupt）。**✅ 组 A 红先行（编译红确证）→ 4/4 绿；并暴露两个框架事实：非流客户端需聚合应答、interrupt payload 走 gob 接口编码（info 定死 JSON 原语串，见 research R-1 补记）**

[x] T004 [mall-ai] 红/特征化混合组 B（services）`internal/services/ai/hitl_v2_flow_test.go`：`TestReviewAssemblySentinel`（经 NewService→buildReviewFlow 产品装配：断言审核输入含框定标记=链已挂载（BL-01 形检测；MN-1 修正：denied delta=1 为挂载存在探针而非单挂探针——单挂由 guardrailHandlers 唯一调用点结构保证+TestGuardrailChainLength 承担））、`TestHitlV2MetaVersionField`（meta 增 `review_version=v2`）、`TestHitlV2StartErrorMappingParity`（对外契约字段与错误分类现状逐形）。**红先行分类（MN-03）**：`TestReviewAssemblySentinel`/`TestHitlV2MetaVersionField` 为新增行为红先行；`TestHitlV2StartErrorMappingParity` 为**特征化锚点**（对现状即绿，声明之，禁为凑红扭曲断言）。**✅ 组 B：sentinel+version 标红→绿；Parity 特征化先绿声明（MN-03 分类执行）；T016 修注：Start 零写入断言独立成 TestHitlV2StartNoNewTurnAction（MN-7）**

[x] T005 [mall-ai] 中性载体 `internal/ai/runtime/contract/guardrails.go` 同文件族新增 `WithReviewBinding(ctx, checkpointID, draftHash)/ReviewBinding(ctx)`（无 eino 类型；审计/工具 info 引用源）。**✅ contract.WithReviewBinding 中性载体**


## Phase 3: User Story 1 — 模型驱动审核运行产生 interrupt（P1 主路径）

[x] T006 [mall-ai] `internal/ai/runtime/review_tool.go`：`request_admin_review` 工具（参数封闭集 reason∈{policy,pricing,identity,other}+可选 summary_ref（≤64 rune，canonical 出处 data-model.md §3 审核运行 + research R-3）；首跑 `tool.Interrupt(ctx, map[string]string{...})`——**原语 map，非结构体**（防类型注册面，research R-1/MJ-04）；字段取自 `contract.ReviewBinding(ctx)`，无草案正文；无需工具态持久故不用 StatefulInterrupt；resume 重放分支返回 `REVIEW_CONFIRMED`；Eino 类型不出 runtime 包）。使 T003 中断/悬挂组转绿。**✅ request_admin_review 工具（GetInterruptState 重放→REVIEW_CONFIRMED；无拒绝反馈面）**

[x] T007 [mall-ai] `internal/ai/runtime/adk_hitl.go` 重写：删 `draftReviewAgent`；`NewReviewFlow(ReviewConfig{Provider, Tools, Guardrails, Admin, Logger, MaxIterations≤8, TimeoutSec, CheckpointStore})` 内部经 `newAgentWithModel` 单点装配（T004 哨兵转绿前提）；`Start(ctx, checkpointID, reviewInput)` 驱动 iterator 至 interrupted/终局（outcome 计数）；`ErrNoInterrupt` 语义保留。**既有确定性用例迁移必须同 commit 完成**（TestDraftReviewAgentInterruptsAndResumes→ReviewFlow 形态、Incompatible→version/结构 fail-closed 形态；删除-迁移同批，防编译断裂与覆盖义务悬空）。**✅ ReviewFlow（buildChatModelAgent 单点装配共享；上限常量入码）；确定性 driver 删除与迁移用例同 commit**

[x] T008 [mall-ai] `internal/ai/runtime/guardrails/policy.go`：SurfaceAdmin 表加 `request_admin_review`（挂起语义非写）；SurfaceCustomer 明确不含（跨面=GD-AX-01 用例）。**✅ SurfaceAdmin 仅增 request_admin_review；customer 跨面被 GD-AX-01 现状覆盖**

[x] T009 [mall-ai]（依赖 T007 编译面）`internal/services/ai/review_assembly.go`：`buildReviewFlow(d Deps, provider, reviewInput)` ——复用 admin allowlist（newAdminTools）+ 审核工具 + d.Guardrails/d.Logger（唯一装配路径；无第二构造函数）；checkpoint 体积上限常量与拒写包装（oversize→错误+kind 计数）同时产出 **checkpoint 敏感度评估表**（agent 态字段×敏感度×落盘 Redis 30m 面×脱敏结论），入 `.tmp/review/AI-HITL-V2-01/SENSITIVITY.md` 并把披露行带入 Release record 预稿（提案 §10.2 义务，FR-003）。**✅ review_assembly.go 唯一装配点；上限常量+oversize 计数**

[x] T010 [mall-ai] `internal/services/ai/adk_hitl.go` StartCampaignDraft 接线：claim 后改走 `buildReviewFlow`；interrupt 观测记录（slog type=interrupt 事件行 + counter，US5 联动）；meta 写入加 `review_version`；错误映射 parity（T004 组全绿）；**Start 面 turn/action 表零写入断言**（除既有 claim 路径外无新 action/turn 记录，R1/MN-04）；悬挂面负例（V10：completed_without_interrupt 时 action 已 claim、无 meta/cp 可恢复，测试钉死现状语义并入 Release 披露）。**✅ Start 接线（reason 入 meta+审计行、错误映射 parity、turn/action 零写入断言入 e2e）**


## Phase 4: User Story 2 — Resume 双权威校验与输出抑制（P1）

[x] T011 [mall-ai] `internal/services/ai/adk_hitl.go` ResumeCampaignDraft 接线：校验链=现状 `validateDraftCheckpoint` + 新增 checkpoint 侧完备性（存在/体积/结构/`review_version`），任一失败=拒绝+kind 计数+0 执行（校验字段以 data-model.md §1（HITL meta）为 canonical：`meta.state`、`meta.draft_hash / meta.campaign_code / meta.rule_code`、`meta.turn_id / meta.action_id`、`meta.review_version`、owner 旁证（`ai:hitl:owner:*`））；**执行序按 data-model §2（SAVED 短路先行，新校验仅在 CONFIRMING 有效路径）**；通过后经 `ReviewFlow.Resume` 驱动至终态，CAS CONFIRMING→SAVED→close（现状机位与并发收敛不变）。**✅ Resume 接线（SAVED 短路先行 MJ-03 序、version 主判、oversize kind 计数）**

[x] T012 [mall-ai] 抑制面断言 `internal/services/ai/hitl_v2_flow_test.go`：resume 成功路径四观察点零增量（v2 事件 sink、turn action 表、会话历史键、审计无模型终答原文），逐项 `TestHitlV2ResumeSuppression`。**✅ TestHitlV2ResumeSuppression 四观察点绿（重排后真实前置快照，MJ-4）；"abort 不回流"专测=TestHitlV2AbortRetryInputSameShape（NEW-05 指位修正）**

[x] T013 [mall-ai] resume 续跑工具面负例：模型在 resume 段尝试越权工具（写形态参数/跨用户）→ gate denied、状态推进不受影响、denied 计数单次（含 FR-012 重放计数实测 `TestReplayCounterIdempotence`，结论二选一预备好数据供 T030 回写 open-work）。**✅ TestReplayCounterIdempotence 实测 delta=0 + TestReplayAnnotationCountersStable（GD-IN-01 delta=0，NEW-05 补记）→ 结论"维持观察、无需去重"（T028 回写 open-work）**


## Phase 5: User Story 3 — Abort 终态与 Check 权威面（P1）

[x] T014 [mall-ai] 负例回归 `TestHitlV2AbortSemantics`：FAILED 直接 Resume 拒绝（state kind）、重复 Abort 幂等现状、SAVED 不回退、Check 对 cp 内容篡改不敏感（现状）、cp 键缺失时 Check=NotFound（现状保持，NEW-01）、FAILED→CONFIRMING 重试门可用且模型输入与首确认基线归一化逐字节相等（TestHitlV2AbortRetryInputSameShape）（无拒绝反馈字段）——确认现状代码后仅补断言即绿的强化用例（若发现语义漂移即为 bug，修 services 面）。**✅ TestHitlV2AbortSemantics 绿（含现 CAS 语义修正：SAVED 后 Abort=terminal no-op success）**


## Phase 6: User Story 4 — UAT E2E 负例三件套与对抗矩阵（P1，真 Redis）

[x] T015 [mall-ai] `TestHitlV2E2E_SaveFailure`（Store.Set 故障注入→Start 无 INTERRUPTED 假象、错误如实、计数）与 `TestHitlV2E2E_DuplicateConfirm`（并发双 Resume CAS 收敛单次终态）在 `internal/services/ai/hitl_v2_e2e_test.go`（TEST_REDIS_ADDR 6380、唯一 uid、只删己键）。**✅ TestHitlV2E2E_SaveFailure（store Set 注入：Start fail-closed、UNAVAILABLE、无孤儿 ai:hitl:* 行）+ TestHitlV2DuplicateConfirmConvergence 并发单终态绿（CODE-REVIEW MJ-2 补齐原缺成员后经 override 接缝实测）**

[x] T016 [mall-ai] `TestHitlV2E2E_AbortThenResume` + V1–V6 对抗矩阵落地（篡改/ hash 不符/ cp 缺失/越权/超体积/旧版本形态样本），每行断言"拒绝+状态不漂移+0 执行+kind 计数"，含 **V11（SAVED+真删 cp→success no-op 恒成立，MN-3 保真）**与 **V12（入站 deadline=传输层观察行，注记在案）**；**TestHitlV2E2E_ResumeStoreFailure（US2#4 Get 注入，state 停 CONFIRMING）+ TestHitlV2AdversarialKindCounters（V2 corrupt/V3 missing 计数）+ V6 真实 cp 值仅剥 version（MJ-1/MJ-2 闭环）**。✅ TestHitlV2AdversarialRows（V1/V4/V6/V7/V11）绿；V12=入站 deadline 观察行（data-model 注记，客户端 UNKNOWN 属传输层）**

[x] T017 [mall-ai] 既有 HITL 族迁移**复核位**：确认迁移已随 T007 同 commit 落地（覆盖义务转移注记、确定性 agent 删除携矩阵行说明，哨兵删除规则同 0044），并复核迁移后用例仍真覆盖原断言面。**✅ 删除-迁移同 commit 复核通过（adk_hitl_test.go 注记在档；conformance interrupt 案例改走 ReviewFlow seam）**


## Phase 7: User Story 5 — interrupt 事件面兑现与 C-B additive（P2）

[x] T018 [mall-ai] `internal/services/ai` interrupt 观测面结构化：事件行字段封闭（type/checkpoint_id/draft_hash/reason_code/surface；review schema 的 `emitted_at_unix`=观测时刻、`trace_ref.draft_hash`=binding 映射，来源注记见 contracts/cb-interrupt.md 载体裁决 §2），不落草案正文；`TestHitlV2InterruptObservability`。**✅ TestHitlV2InterruptObservability 绿（审计行引用面+不落草案正文）**

[x] T019 [mall-ai] contracts/ai cb（按 contracts/cb-interrupt.md 载体裁决执行）：`events.schema.json` 仅改述 chat 分支（撤销 placeholder、保留 x-reserved=聊天流禁发）；新增 `cb/review/interrupt-event.schema.json` + `cb/review/interrupt-review-run.yaml`；新增 `TestHitlV2ReviewScenarioReplay`（internal/services/ai/hitl_v2_review_scenario_test.go，provider 侧真重放）；`interrupt-reserved-negative.yaml` 文本改述（count==7 集合与 loader **不改**——frozen set 纪律）；`wire-mapping.md` 行改述；`make api-check`/conformance 绿。**✅ cb/review 工件+events.schema chat 分支改述+wire-mapping 行；TestHitlV2ReviewScenarioReplay 重放+AI-HV 形状校验绿；frozen set/loader 零触碰实证**

[x] T020 [mall-ai] `TestV2InterruptNeverEmitted` 扩言（聊天 provider 面零 interrupt 在模型驱动形态下仍恒成立）+ 本单场景重放消费者策略不变（解析/不转发/不断流）。**✅ 聊天流零 interrupt 双锚保持（TestV2InterruptNeverEmitted 未动即成立；场景断言 chat_stream_interrupt_count=0 入重放测试）**

[x] T021 [mall-ai] contracts/ai tag：`contracts/ai/v1.3.0`（additive minor）+ BINDING.md 行（tag 绑定、消费端零必须跟进声明、**go.mod require 维持 v1.2.0 的"Go 包内容不变"注记**、gin 锁版演进为后续 change）；自携推送（fetch 先行、冲突即停上报）。**✅ tag contracts/ai/v1.3.0 已推送；BINDING 行含 go.mod 维持 v1.2.0 的"Go 包不变"注记（MN-07）**


## Phase 8: Polish & Cross-Cutting

[x] T022 [mall-ai] SPEC-0040 矩阵：C3 行按 R2 实际面改写（禁"全链路"越实词）+ 新增"模型驱动审核运行"capability 行（含 interrupt/resume 事实与哨兵引用）。**✅ 矩阵 C3+interrupt 事件行按 R2/R5 实际面改写**

[x] T023 [mall-ai] 全量回归：`make verify`（含 0044 eval 门不回退）、AI-TA-05/08/12 族、AC-AIH-08/09/10、SPEC-0032 FR-004/005/012 不变式、0040/0041/0043 族；真 Redis seam 同 head ×2 + `-race`；工件带 head 绑定入 `.tmp/review/AI-HITL-V2-01/`。**✅ 中期批：make verify rc=0（含 0044 eval 门）、双 digest 一致、真 Redis seam ×2 exit=0、-race 绿——绑定当前中间 head，终榜收口复跑仍按 T030 在最终 Release HEAD 执行**

[x] T024 [reviewer] PRE-REVIEW（终稿 spec/plan/tasks/analyze + 本清单）：独立只读上下文，findings 全关闭方可进 human 门；报告入 `.tmp`。**✅ hv2-prereview 两轮闭环（REJECT 2BLK+6MJ+8MN→修复→delta APPROVE WITH COMMENTS blocker 0→NEW-01..04 清障）；报告+关闭记录在 .tmp**

[x] T025 [human] 批准 spec（含 D4 裁决落稿核对）与实施启动。**✅ human 批准 2027-01-02（ask-question 记录）；spec Status 升 Approved 1.0.0**

[x] T026 [reviewer] CODE-REVIEW：重点=装配哨兵真实性、fail-closed 矩阵完备、抑制面无漏断言、C-A diff 空、R3/R5 口径、场景 traceability；findings 关闭后进 human 门。**✅ hv2-codereview 两轮闭环：REQUEST CHANGES（0BL/6MJ/9MN）→ f32f35c 全修 → delta APPROVE WITH COMMENTS（15 项全关，独立实跑数值吻合）→ NEW-01..05 收口于 8b11c64；哨兵/抑制/R3 归一化判据均经审方确认为真**

[x] T027 [human] 批准合入 main + Release record（含悬崖披露、known limitations、实测门槛数字）。**✅ human 批准合入+Release（2027-01-02，ask-question 记录）；main merge `289543a`（分支 HEAD `8b11c64`）；Release record 入 spec.md 文末**

[x] T028 [mall-ai] canonical 回写（自携）：SPEC-0006 v1.4.0 §4.3 `AI-HV-01..0n` + AC-AIH-06/07 §7a 措辞 supersession（old/new 对照入注）；delta 表 pending→merged；specs/README/README 状态行；docs/open-work（F1 注记无涉，本单新增：FR-012 重放计数实测结论回写、观察期继承行更新）；**docs/configuration.md** `ai:hitl:*` 键面/值形态换代披露行（AI-5 义务，MJ-01）。**✅ canonical 自携回写（本 commit 补齐 open-work/configuration/tasks 三项，前批 `018323d` 已含 SPEC-0006 v1.4.0/§4.3 AI-HV-01..06/AC-AIH-06/07 supersession/Release record/README 行；该批 message 曾超前宣称本三项，特此更正——见本 commit message）**

[x] T029 [mall-ai] mall-governance pilot §10.28 出口记录（本会话自携提交：fetch 先行、status 核对、live-§4 格式）+ 指针行同步（README/collab/ownership-matrix）。**✅ mall-governance `4a829e4`：§10.28 出口记录（含 §10.27 观察项关闭、装配哨兵正面样本、CORRECTION 纪律登记）+ 三处指针同步，已推送**

[x] T030 [mall-ai] 收口：最终 Release HEAD 复跑 T023 四件套并复验 digest 锚点；`/speckit-converge`（零发现则 tasks.md 不加段）；`.tmp/review/AI-HITL-V2-01/` 按 AGENTS §7 清理（关键结论折叠 Release record）；final report（push 状态+逐项回写状态+blockers）。**✅ 终榜 @main d7a9fe8 后批：baselines/ 落库（双 digest 复验 3b993247/b1023e30 一致）；verify rc=0、seam ×2 exit=0、race 0（CLOSEOUT.txt）；/speckit-converge 零未决发现 → Converged（tasks 除勾记外零改动）；.tmp 证据目录已按 AGENTS §7 清理（关键结论折叠 Release record/CODE-REVIEW/PRE-REVIEW 关闭记录，最终 SHA 随本条）**


## Dependencies（执行序）

**实现闸（先行）**：T001/T002 → T024（PRE-REVIEW，无豁免）→ T025（human 批准 spec）→ 方可进入红测试与实现。
执行序：T003–T005（红与载体）→ T006–T010（US1；T007 依赖 T006，T009 依赖 T007）→ T011–T013（US2）→ T014（US3）→ T015–T017（US4）→ T018–T021（US5，与 US2–US4 分文件并行）→ T022 → T023 → 终稿复核（若工件有变须重跑 /speckit-analyze + T024 delta）→ T026（CODE-REVIEW）→ T027（human Release）→ T028/T029 → T030。
并行位：T003∥T004∥T005（分文件）；T006∥T008（分文件）；T009 依赖 T007（包级编译耦合，禁提前引用 NewReviewFlow）；T018∥T019。

## Parallel Example（US1）

```text
T006 (runtime/review_tool.go) ∥ T008 (guardrails/policy.go)
→ T007 (runtime/adk_hitl.go 重写) → T009 (services/review_assembly.go) → T010 (services Start 接线)
```

## MVP Scope

US1+US2（Start 模型驱动产生 interrupt/checkpoint + Resume 校验终结）即构成行为闭环；US3/US4 为 P1 安全面必做项随批交付；US5 契约兑现随后（tag 独立可并行）。

## Implementation Strategy Notes

- 每任务转绿即单 commit 携证据（含红→绿过程与 exit 码）；推送状态逐批记录。
- 禁止第二装配路径；禁止实现期私改数值门（体积上限改动须回 plan）。
- AC-AIH-06/07 措辞变更只在 T028（Release 合并）落笔，实现期以测试锚定行为。
