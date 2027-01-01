# contracts/ai 草稿绑定登记（T010/T011）

| 项 | 值 |
|---|---|
| draft branch | mall-ai `0041-ai-stream-v2` |
| draft snapshot SHA（C-B 内容 + payload_json regen） | `e52bc1c` |
| 计划正式版本 | contracts/ai v1.1.0（随契约 PR 合 main 时打 tag） |
| 状态 | **DRAFT — 未冻结**；待 T011 human 语义裁决后冻结，再供消费方绑定 |
| provider 绑定（mall-ai 实现切片） | 待 Phase 4 开工时记录（分支/SHA） |
| consumer 绑定（gin） | 待 T011 冻结通知后由 gin 0042 packet 登记（分支+SHA+重绑状态） |

规则：草稿 SHA 不得进任何 main（pre-main guard，T019/T025）；重绑/作废按 L1.4/L1.5 由契约 owner 通知已绑定方。
