# Reviewer-owned Checklist: AI-GUARDRAILS-01（送审原样，reviewer 勾选，作者不代勾）

## 裁决折叠与完备性
- [ ] Q1–Q6 逐项 ask-question 裁决回写 spec 与 data-model/research 无漂移（Q5 按 FR-008 默认的定稿是否被如实记录）。
- [ ] 三护栏面+两还债+F1 全部有 AC 与测试锚点；Out of Scope 对齐 §10.26（阶段 4 HITL/B1/B2 无渗漏）。
- [ ] eval 门槛数值在实际持有者（spec Q6/FR-006、contracts/eval-corpus、quickstart §4、tasks T013）一致（100%/≤2%/零漏/≤1%/+10%；data-model 不持数值——PRE-REVIEW MN-2 修正）。

## 边界与框架纪律
- [ ] 只用 `Handlers`（ChatModelAgentMiddleware），零处使用 deprecated `Middlewares`；Eino 类型不出 runtime（contract 中性配置面核）。
- [ ] 输入面单点唯一（BeforeModelRewriteState），WrapToolCall 无二次检测代码路径；幂等框定不叠框。
- [ ] 输出面唯一链在 WrapModel（Generate/Stream 双分支），事件/历史/usage 同源无分叉；fail-open 有异常注入测试；尾窗 error 路径冲刷不吞终态。
- [ ] 动作 gate：全工具覆盖含 Streamable 防御面；denied 不消费 endpoint（0 副作用实证）；写候选面额外规则；越面负例；Enhanced 未挂有记录（防死代码质疑）。
- [ ] handler 链顺序断言存在（归一化→框定→gate→输出过滤互不踩踏），与 R-2 链序一致。

## 还债
- [ ] toolAwareModel 迁移等价门证据齐（conformance/golden/事件时序/Q1 ±10%），基线对照快照留档；Q4 停单路径未被绕过（无静默行为漂移）。
- [ ] 还债 B 双形态用例真实执行（非 mock 断言），矩阵行结论三选一落位、无"待验证"残留；对本仓/阶段 4 影响按 Q5 路径处置。
- [ ] F1 关闭：GD-SM 白名单 + 伪造 summary 负例；open-work 注记与 Release 同步。

## 安全与合规
- [ ] 归一化（NFKC/零宽/折叠）绕过负例：全角、零宽插入、大小写、跨帧分裂各有用例；x/text 依赖决定与论据在 PRE-REVIEW 材料内（非新增栈论断成立）。
- [ ] 审计不落用户原文/敏感样本原文（日志行与 metric label 基数审查）；语料脱敏脚本覆盖 guardrails 目录。
- [ ] `AI_GUARDRAILS_ENABLED` 默认 true；显式关闭路径有 Release record 义务（配置事件不可静默）。
- [ ] 写边界 AI-2 只紧不松：denied 面覆盖既有工具内校验之外的新增形态（越用户探测/参数畸形）。

## 验证与纪律
- [ ] 红先行留档（红态输出在未实现前捕获）；真 Redis seam 同 head ×2 + race + make verify（退码进 artifact 不进管道）。
- [ ] 起点声明/驻留：`0044-guardrails-middleware @ origin/main e5a9dc4`；无 worktree 漂移。
- [ ] 治理回写自携清单完成状态逐项（SPEC-0006 映射/open-work/README/pilot 出口行）——§10.26 教训项，缺任一即交接不完整。
- [ ] 证据仅 `.tmp/review/AI-GUARDRAILS-01/`，不提交。

## Notes
- PRE-REVIEW / CODE-REVIEW 双硬门均无豁免（中高+安全入口按本单令）。
- 任何"data-model 与实现不符"按 canonical 优先修实现，不得反向放宽。
