# contracts/ai 草稿绑定登记（T010/T011）

| 项 | 值 |
|---|---|
| draft branch | mall-ai `0041-ai-stream-v2` |
| draft snapshot SHA（C-B 内容 + payload_json regen） | `e52bc1c`（**FROZEN**） |
| 计划正式版本 | contracts/ai v1.1.0（随契约 PR 合 main 时打 tag） |
| 状态 | **FROZEN 2027-01-01**（human T011 裁决：批准草案含 summary≤256/usage 字段/降级策略/场景集；冻结 SHA e52bc1c；计划正式版本 contracts/ai v1.1.0） |
| provider 绑定（mall-ai 实现切片） | **已绑定**：mall-ai 分支 `0041-ai-stream-v2`，Phase 4 开工记录（commit eedea64 起）；go.mod require 伪版本 `v1.0.1-0.20270101073409-e52bc1ceb10b` + `replace → ./contracts/ai`（仅开发分支，main 由 `scripts/pre-main-guard.sh`/T019 拦截，T031 换正式 tag） |
| consumer 绑定（gin） | 0042 packet 已建骨架：gin 分支 `0042-ai-bff-event-v2`，绑定 `e52bc1c`（frozen）；重绑状态由 gin 会话更新本行 |

规则：草稿 SHA 不得进任何 main（pre-main guard，T019/T025）；重绑/作废按 L1.4/L1.5 由契约 owner 通知已绑定方。
