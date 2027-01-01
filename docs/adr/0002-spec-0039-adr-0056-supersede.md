# 0002 — SPEC-0039 / gin ADR-0056 supersede（§7a 完整包）

| 项 | 值 |
|---|---|
| Status | Accepted（human 2027-01-01 批准；§7a 跨仓更新按 tasks 执行） |
| Change ID | `AI-RUNTIME-V2-01`（SPEC-0040） |
| Date | 2027-01-01 |
| Deciders | human（最终批准）；lead（作者/Orchestrator） |
| Supersedes | `gin-kratos-gorm` SPEC-0039（AI-CONTEXT-SESSION-BIND-01，已停止）与 ADR-0056 v1.1.0（历史 ADR 在 gin 保留正文，不复制） |
| Related | SPEC-0007（mall-ai）、SPEC-0032、ADR-0050、提案 §7a、mall-governance 试点 §10.12 |

## 背景

SPEC-0039/ADR-0056（AI Chat 上下文会话绑定/历史隔离）已停止并经 gin merge `a604219` 保留记录；supersede 六步处置此前未执行（试点 §9.3）。提案 §12-2 已被 human 批准按 §7a 完整包执行，不得由单一重做授权 ADR 代批。

## Decision

本 ADR 显式 supersede SPEC-0039（含 AI-CSB-01..06）与 gin ADR-0056 的会话绑定路线；按 §7a 执行完整包：

| AI-CSB | 去向（§7a-2） | 说明 |
|---|---|---|
| AI-CSB-01（同范围连续性） | 由阶段 3 D3 服务端 scope 承接（目标 SPEC-0007 新条款）；D3 生效前 SPEC-0039 停止记录保持 historical/不恢复旧路径 | stage 3 change `AI-SESSION-SCOPE-V2-01` 负责具体 AC/条款与生效；不得以本 ADR 当作行为 AC 批准 |
| AI-CSB-02（跨范围隔离） | 同上（阶段 3 D3） | scope 键/隔离边界在阶段 3 spec 定稿并测试 |
| AI-CSB-03（校验/失败关闭） | 同上（阶段 3 D3；现有上下文校验/错误语义保留） | 不得改变身份/授权边界 |
| AI-CSB-04（无上下文/admin/旧客户端/版本化范围） | 同上（阶段 3 D3） | 客户端 session_id 保留为 scope 输入之一；旧键悬崖在阶段 3 披露 |
| AI-CSB-05（Turn/Action/draft/SSE/偏好/工具只读不变） | 不 supersede 既有行为；由 SPEC-0032/SPEC-0007 既有条款继续为权威 | 该行为本就不属于 0039 新目标，标 historical mapping 保留 |
| AI-CSB-06（升级/回滚/旧 base/并发边界） | 由阶段 3 D3 承接迁移悬崖与回滚边界（目标 SPEC-0007 新条款） | D3 是等效一次性会话悬崖，不宣称相对 0039 更优；真实差异仅悬崖发生位置 |

其余 §7a 步骤（由本 change 的 US4 tasks 执行并留痕，两仓各自独立批准）：
1. 新 ADR 显式 supersede SPEC-0039/ADR-0056（本文件）；gin ADR-0056 作为历史保留正文并加状态/指针。
2. 更新 SPEC-0039 frontmatter `superseded_by` / 状态（以阶段 3 目标条款或 historical 映射；D3 行为条款生效前如实标注 pending/historical，不虚构已完成条款）。
3. 在 mall-ai SPEC-0007 §4.1 撤销两条 pending supersession 行（AC-AIC-18/20 → AI-CSB-04/06），恢复 AC-AIC-18/20 为完整 current；scope 相关变更并入阶段 3 §8 行 2 处置。
4. 在 mall-ai SPEC-0007 §9 重登记 session-reuse residual（owner lead / expiry=阶段 3 Release），覆盖窗口内无权威悬空；阶段 3 生效后按对应条款处理。
5. 索引同步：gin specs/README 补 SPEC-0039 历史行/指针、gin `docs/adr/README.md` ADR-0056 状态、roadmap-status/open-work 记停止与替代；mall-ai `specs/README.md` 与 ADR 索引同步。
6. 如实披露 D3 与 SPEC-0039 B1 等效的一次性会话悬崖及回滚边界；不采用旧稿“无迁移悬崖”表述。

## Alternatives rejected

- 不写 supersede ADR/维持 SPEC-0039 停止记录：违反 §12-2 批准与 §7a 完整包要求，权威悬空。
- 单凭重做授权 ADR-0001 代批：被 §7a 明确禁止。
- 宣称 D3 直接无悬崖迁移：不实；D3 同样有升级悬崖。
- 在本阶段（阶段 1）实施 D3 scope 键/行为：会越过阶段边界；阶段 1 只记录决策/衔接，实现由阶段 3 独立 change。

## Consequences

- SPEC-0039/ADR-0056 成为历史记录；其行为目标由阶段 3 `AI-SESSION-SCOPE-V2-01` 承接（D3 生效前不宣称已实施）。
- SPEC-0007 的两条 pending 行移除后，AC-AIC-18/20 当前条款恢复；session-reuse residual 有明确 owner/expiry。
- gin 与 mall-ai 各自独立提交/评审/人类批准；历史正文留 gin，mall-ai 只留 ADR 索引/指针。

## 阶段 3 兑现注记（2027-01-01，Release `AI-SESSION-V2-01-R1`，SPEC-0043）

上表 AI-CSB-01..06 的阶段 3 承接已全部落地：AI-SS-01..06 入 SPEC-0007 v1.4.0 §4.4（映射见其 §4.1）；scope 键/隔离边界/fail-closed/悬崖与回滚对称定稿并带真 Redis seam 测试（169 PASS ×2 + race，双独立审查 APPROVE 链见 SPEC-0043 包）。客户端 `session_id` 保留为 scope 输入（CSB-04）；既有 Turn/Action/draft/SSE/偏好行为未 supersede（CSB-05），仅 feedback 记录 additive（`contracts/ai v1.2.0`）。本 ADR 历史正文不改写，本节为完成状态追加。
