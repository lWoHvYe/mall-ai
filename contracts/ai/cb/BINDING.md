# contracts/ai 草稿绑定登记（T010/T011）

| 项 | 值 |
|---|---|
| draft branch | mall-ai `0041-ai-stream-v2` |
| draft snapshot SHA（C-B 内容 + payload_json regen） | `e52bc1c`（**FROZEN**） |
| 计划正式版本 | **已发布：契约 PR 合 mall-ai main（19c4017）+ tag `contracts/ai/v1.1.0`（2027-01-01，human T031a 授权）** |
| 状态 | **FROZEN 2027-01-01**（human T011 裁决：批准草案含 summary≤256/usage 字段/降级策略/场景集；冻结 SHA e52bc1c；计划正式版本 contracts/ai v1.1.0） |
| provider 绑定（mall-ai 实现切片） | **已绑定**：mall-ai 分支 `0041-ai-stream-v2`，Phase 4 开工记录（commit eedea64 起）；go.mod require 伪版本 `v1.0.1-0.20270101073409-e52bc1ceb10b` + `replace → ./contracts/ai`（仅开发分支，main 由 `scripts/pre-main-guard.sh`/T019 拦截，T031 换正式 tag） |
| consumer 绑定（gin） | **已绑定**：gin 分支 `0042-ai-bff-event-v2` @ `dd3c5231`（远端已同步，root 落行）；go.mod 伪版本 `v1.0.1-…-e52bc1ceb10b`=FROZEN `e52bc1c`，仅联调分支；`scripts/check-contracts-ai.sh --require-tag` 入 make verify；合 main 红线=锁 `v1.1.0` 正式 tag。**root 契约侧认可 N2 从严**：异常 `interrupt`（provider 违反 reserved）按 已知类型解析+独立 kind warn+**不向 SSE 转发**+不断流处理——不改契约文本，属 consumer 对违规的稳健策略，与 `interrupt-reserved-negative.yaml` 全局断言一致 |

版本链：draft `e52bc1c`（FROZEN）→ formal `contracts/ai v1.1.0` @ tag（内容 = 冻结点 + BINDING/README 登记行）。mall-ai `0041-ai-stream-v2` 已换正式 require 去 replace（verify 绿）。规则：草稿引用不得进任何 main（pre-main guard T019/T025）；重绑/作废按 L1.4/L1.5 通知。


## C-A v1.2.0 草稿绑定（SPEC-0043 Q6=B，T004b）

| 项 | 值 |
|---|---|
| 内容 commit（proto+regen） | `5889b794f6894d5fb09c2a2da5927da6240570ac` |
| go.mod 绑定（feature branch） | require `v1.1.1-0.20270101113845-5889b794f689` + `replace → ./contracts/ai` |
| 正式版本 | **contracts/ai v1.2.0 已发布**（tag @ febda8c，随 merge 17525f2 入 main，2027-01-01，SPEC-0043 T020 程序步骤 A） |
| 计划正式版本（历史行） | contracts/ai **v1.2.0**（C-A additive minor：仅 AIFeedbackRequest +optional admin(5)/context(6)；既有字段/消息/stub 零变更，grpc.pb 未随本地插件版本漂移重生成） |
| 消费方 | mall-ai feedback 实现（T014）；gin 无必须跟进（字段 optional；BFF 填充属可选后续 change） |
| 状态 | **已随 SPEC-0043 契约切片合 main 并打 tag**；mall-ai go.mod 已 relock v1.2.0（去 replace） |

## SPEC-0045 增补（2027-01-02，additive minor → `contracts/ai/v1.3.0`）

| 项 | 值 |
|---|---|
| 变更性质 | C-B additive：①chat envelope 结构不变，`interrupt` 分支撤销 payload placeholder、保留 `x-reserved`（语义改述为 **聊天流禁发**，SPEC-0045 R5）；②新增**审核运行观测面工件** `cb/review/interrupt-event.schema.json` + 场景 `cb/review/interrupt-review-run.yaml`（provider 观测面，非 SSE；无 turn_id 为语义正确）；③`wire-mapping.md` interrupt 行改述。无新事件类型/无字段删除/无既有类型语义变化 → minor。 |
| 形式版本 | tag `contracts/ai/v1.3.0` @ 契约提交（human T027 前由本会话自携，登记于此） |
| 消费端影响 | **零必须跟进**：gin 既有"已知类型解析+warn+不向 SSE 转发+不断流"策略对 v1.1.0 冻结集行为逐字不变；review 工件不在其消费路径。gin 锁版升级属后续 change。 |
| 主模块 require | mall-ai go.mod 维持 `contracts/ai v1.2.0`——**本次为 schema/docs 内容变更，Go 包不变**（MN-07 防漂移误读；require 升级随未来需要时另行锁定+重测）。 |
| 执行义务 | `internal/services/ai/hitl_v2_review_scenario_test.go::TestHitlV2ReviewScenarioReplay` 对 review 工件做真重放校验（contracts README §6 可执行义务）；`scenarios/` 顶层 frozen set（count==7）与 loader 未触碰。 |

> **NEW-03 登记（收口批注）**：tag `contracts/ai/v1.3.0` 锚定 `bd23e3b`；其后的
> `interrupt-reserved-negative.yaml` **措辞改述**（聊天面零漂移守卫语义，零结构/零计数变更）
> 落在分支后续 commit——发布快照与分支现文存在**纯注释性差异**，按纪律**不回改已推 tag**；
> 该差异随 0045 合入 main 后由下一次契约 tag（未来 v1.3.1+）自然吸收，消费端零影响
> （场景 yaml 非 Go 包内容，gin 绑定行为不变）。


## C-B v1.4.0（SPEC-0046 观测面 + SPEC-0047 载体，human 0047-B2，2027-01-02）

| 项 | 值 |
|---|---|
| 载体内容 | `cb/split/agent-attribution.json`（新目录，**不触** v1.1.0 冻结 7 场景/loader）+ `cb/wire-mapping.md` agent 行 + README 版本行；`events.schema.json` additive：`tool_call/tool_result` 结构化 payload 分支各增 **optional** `agent` 枚举属性（无 required 变化、无 additionalProperties 收紧；draft/usage/error 分支零触碰）——delta 自由形状仍由 wire-mapping/scenario 承载 |
| 语义来源 | 0046 Q2=A（human）、Release record B4 追认（draft/usage 不归因，action_type 封闭映射恢复）、0047 Q1-i（turn-notes 范围） |
| 消费者影响 | additive minor（L1.4 通知义务）：gin 零必须改动（未知/缺失字段忽略降级兜底已 CDC 实证 @0046 S9）；UI 分组显示属后续 change |
| 默认面 | `AI_AGENT_SPLIT` 默认 true（0047 B1-a）后归因字段随默认面出厂；`false` 回退位保留（S8① 锚不变） |
