# 阶段 5 前置闸记录（pilot §10.29 ①+②，2027-01-02）

## 闸①：eval 基线冻结 —— DONE（human 已批数字）
- 冻结件：`contracts/eval-freeze.md`（数据集/指标/容差三元组 + token 放大 1.5×/2.5× + usage 基线）；数据集锚 8 项 `baselines/eval-datasets.sha256`。
- 实测环境：本机真栈（真实 deepseek-chat + qwen3.7-text-embedding dim=1024，25 SKU seed）。
- 三面终值：ai-eval **27/30=90%**（容差 ≥80%，结构组零容忍全过）；rag hit@5 **5/5**（≥80%）；pref **3/5**（≥3/5）；guardrails 维持 Q6=a。
- live 口径修订（human 批准）：由"live N/A"→"**本机真栈 live 基线已冻结；VM/云侧仍未验证**"。

## 闸②：真栈验证 pass —— 完成（含 3 处真栈独获缺陷）

| 项 | 结果 | 证据 |
|---|---|---|
| HITL 真栈全链（chat→suspend→agent-state checkpoint→check→resume→SAVED） | **PASS ×2**（真实模型；reason 由模型给出） | `hitl_direct_grpc_live_test.go`（live tag，TEST_AI_DIRECT）；快照 `GATE2-GUARDRAIL-SNAPSHOT.txt`（interrupt=1，runs{interrupted}=1，runs{resumed}=1） |
| 护栏误拦抽查（B4 观察期） | **PASS**：30 轮真栈回答零误脱敏工件、无围栏泄漏；benign 流量（价格/政策）无误拦计数 | EVAL-AI-LIVE6 grep 0/0；TestGateTrafficSpotCheck 绿 |
| 双侧 CDC 真链合跑 | **PASS**：provider 面（mall-ai TestCbScenariosProviderCDC，随全量绿）+ consumer 面（gin `internal/platform/bff` @66358e9b 绿） | 本会话实跑 exit=0×2 |
| storefront/admin 真栈 E2E 重定 | **部分**（见债单） | admin turn-action UI：发现两墙（下）；storefront-ai-context：Nuxt SSR fetch 绕过 page.route mock=既有测试环境契约缺口，留账 |

### 真栈独获缺陷（单测/VM 口径均不可见——本闸价值实证）
1. **mall-ai 服务器 1s 默认超时**（kratos 内置 unary 超时，源码实证默认值；真栈观测 Start 于 ~1s 截断）。已修：`grpcx` 显式服务器超时（默认 120s=`config.DefaultGRPCRequestTimeout` 单一来源；`AI_GRPC_REQUEST_TIMEOUT` env 可调，评审后补齐解析）+ 直连/live 双证。**本批修复**。
2. **审核运行工具身份缺失**：确定性 agent 从不走工具，live 模型调 preview_campaign 报 "authenticated user is required"。已修：withUserID 注入 Start/Resume rctx + `TestReviewRunToolAuth` 锚定。**本批修复**。
3. **Start 语义缺口**：live 模型可"直接批准"导致不挂起→fail-closed（防线正确、产品语义错位）。已修：审核指令定死"挂起为唯一终局动作，模型裁量仅在理由码/只读核对"。**本批修复**。
4. **BFF→ai 客户端 1s 默认超时**（gin kratos client）——跨仓，**brief 已立**：`cross-repo/bff-ai-timeout.md`（含 UI Start 早于 turn done 的 409 竞态处置）。

## 运营债清单（§10.29"归零或显式留账"）
- **归零**：真栈起停/环境契约入库（`stack/` RUNBOOK+override：9100=HTTP、seed 义务、索引重建、纯整数限流、免提权 docker 配置）；闸②HITL/CDC/护栏抽查三件清偿。
- **显式留账**：① gin BFF 超时+UI 时序（brief 交 root，owner gin，expiry=阶段 5 出口前）；② storefront-ai-context 的 SSR-mock 边界测试环境债（owner gin/frontend，阶段 5 出口 E2E 面重定一并处理）；③ stream-v2 第 3 例依赖 mock 剧本专属工具调用（spec 自注"属联合阶段 re-baseline"）；④ VM/云侧仍未验证（本机不冒充）。
- **纪律登记**：本会话前期 docker 逐命令提权系未设 `DOCKER_CONFIG` 工作区化的后果；密钥两行经 awk 误入会话日志——**建议轮换**（human 处置）。

## 修复批评审
- 本批三处产品修复（1/2/3）另走轻量 delta 评审（独立审查者），结论登记于 §10.30。

## 过程复盘（本闸五条教训，供 §10.30 与后续 change 引制）

1. **环境契约禁止继承默认值**。eval 的 18080/18081 是历史 VM 隧道口径，被当作本机 compose 既有事实直接采用，触发整轮排障。反制已落地：`stack/RUNBOOK.md` 把失败模式（9100=HTTP、seed 义务、索引重建、限流纯整数、免提权 docker 配置）写成仓内正本；后续 change 触碰真栈一律先读该文件再动命令。
2. **跨层默认值是单测的系统性盲区**。三堵墙（kratos server 1s、BFF client 1s、UI Start 早于 turn done 竞态）全部位于"层间默认"，单元/服务级测试结构上不可见——这正是 §10.29 设真栈闸的价值实证，闸不是形式。
3. **提权风暴 = 流程设计失误的信号**。前段每个 docker 命令都申请放行（约 10 次），根因是未先设置 `DOCKER_CONFIG` 到工作区。解法已入 RUNBOOK；下一个跑栈的会话必须开局即用。
4. **"超前宣称"同物种第四次出现**（0044 BL-01、0045 哨兵措辞、本闸 brief env 失实、T028 批次 message 超前）。根因共性：脚本中断后外层链照跑、宣称先于核验。机制化对策（拟交 live §3）：**commit message 生成前必须核 `git show --stat`；patch 脚本失败必须使同批提交整体中止**，不允许"部分成功照提"。
5. **密钥卫生**。审计脚本一次 awk 误把两行 apiKey 带入会话日志（非落仓）——已建议 human 轮换；`stack.env`/`.admintk` 属运行时凭证文件，收口清理必须删除（含在 §7 清理义务内）。

另：首任评审者 429 折损后重派成功，"正常重派、如实记录、不盲 loop"纪律再次有效。
