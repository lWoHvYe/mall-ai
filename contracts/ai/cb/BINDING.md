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
