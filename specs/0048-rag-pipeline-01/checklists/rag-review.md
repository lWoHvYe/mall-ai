# Review Checklist: AI-RAG-PIPELINE-01（两闸共用对表）

| # | 审查点 | 判据 |
|---|---|---|
| R1 | Q1=B 承接完整：AC-RAG-03 supersession 有 canonical 落点计划、出口门原样冻结、语料先于 delta 冻结 | spec 裁决表/P3 |
| R2 | AC-RAG-01 未动：hash 确定性/dim、openai wire 形状逐字节对表；float32→64 仅边界 | P2 + diff 审 |
| R3 | delta 清单每项四要素齐（动机/预期/测试位/前后差），无主改动=红 | DELTAS.md 对表 commit |
| R4 | D6：无双栈；键面结构锚 P8；整链切换自证（新栈全量重建） | 代码+测试 |
| R5 | 回收安全：guardSet **六集**（pointer/alias/registry·lease/降级未超窗/可解析孤儿/在建）+ 降级时刻锚宽限 + 并发负例 + 宁漏删 + 执行体仅 build Job（0008 §5）；supersession 四线（§3.3/§5 注+retired 行/§7/§8）| P4/R-3 |
| R6 | §9 处置：#1/#2/#4 测试真分支命中（非 happy-path 摆拍）；#3 关闭闭环 | P5-P7 |
| R7 | 门诚实：三轮+语料基线数值全列（含失败轮）；G2b revert 记录 | EVAL-GATE |
| R8 | C-A/C-B 零 diff；契约停手线无越界痕迹 | 电池 |
| R9 | G1：commit 宣称与 `git show --stat` 逐对；G5 台账随单 | 全链 |
