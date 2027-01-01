# SPEC-0045 长期锚点（AGENTS §7：测试与收口不依赖 .tmp）

- `guard-digest-recheck.txt` / golden（0044 入库锚点同值）：阶段 4 切换后复验记录——
  **3b993247cfbdfaff / b1023e30cea87bcd 双 digest 于 Release 收口批复跑一致**
  （normalize/直通面与 golden 服务面零漂移；MALL_AI_GUARD_VERIFY=1 实跑）。
- HITL 行为基线不另立 digest：特征化锚点即 `TestHitlV2StartErrorMappingParity`
  与 V1..V12 用例族（代码内长期在案）；实测 checkpoint 宽度 26,878 B 记录于
  open-work/Release record 与 `TestReviewFlowInterruptsAndPersists` 的 MEASURED 行。
