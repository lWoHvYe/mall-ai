# Eval 基线冻结包（阶段 5 前置闸①；pilot §10.29-1；SPEC-0045 exit 补义务）

> 性质：0045 补义务 mini packet（不另立阶段号）。冻结对象=**数据集/指标/容差三元组** +
> 阶段 5 出口所需 **token 放大口径**与 **usage 预算基线**。
> 数据集锚：`../baselines/eval-datasets.sha256`（8 文件摘要，改动即失配）。
> 实测环境：本机 compose 真栈（mall-ai main + gin main 重建镜像；真 deepseek +
> qwen3.7-text-embedding(dim=1024) 实测注入；seed 目录 25 SKU；RUNBOOK 环境契约）。
> **数字批准：human 批准 2027-01-02（ask-question 记录，闸①容差全案通过）——本包生效，作为阶段 5 出口判据。**

## 1. 三面真栈指标（2027-01-02 实测）

| suite | 数据集（锚） | 指标 | 实测 | 拟冻结容差 |
|---|---|---|---|---|
| ai-eval（语义+工具+降级） | `ai-cases.yaml` 15 例（`8ff384b2…`） | pass rate（`-repeat 2` 取 30 次通过比） | **27/30 = 90.0%**（零 429 噪声态） | **≥80%（repeat=2）**；`tool-events/injection-*/admin-*` 结构例 **必须 2/2**（零容忍组：工具面/身份面/降级面） |
| ai-rag-eval | `rag-cases.yaml` 5 例（`d7a1a163…`） | hit@5 | **5/5 = 100%** | **≥80%**；且 hit 集合须含预期类目（逐例断言不变） |
| ai-rag-eval 回归语料（**0048 增补，human 2027-01-02**） | `rag-pipeline-cases.yaml` 22 例（base 冻结双锁：id 集+内容 digest `e846d052…`） | hit@5 | **21/22 = 95.5%**（旧实现 T009b 基线；唯一 miss=c-delivery-sla 既有） | 凡 RAG 检索构成变更（SPEC-0048 型）：语料 hit@5 **≥ 登记基线 21/22** 且 frozen 行照常满足；构成修复旧 miss 时基线可重登记（须引测试锚，禁无声移动数字） |
| ai-pref-eval | `pref-cases.yaml` 5 例（`8d7ee469…`） | 偏好生效例数 | **3/5 = 60%**（2 例排序面 LLM 波动） | **≥3/5**；phone-budget 类"首推一致"例零容忍；**重冻结协议（0046 T021-B3，human 2027-01-02；判定单位经 0047 PRE-REVIEW MJ-3 human 裁决钉死）**：活模型基线在阈值内摆动（0046 复测 OFF 侧 2/5~3/5 两轮）。唯一口径=**每门轮跑 3 次，取 run 级"通过例数"的中位再对 ≥3/5 阈**（原"同题最佳-of-3 取中位"系措辞歧义，按此严口径解释；单次跑仅记录不判死） |
| guardrails eval（进程内） | `deploy/eval/guardrails/*` 四文件（`9ce00a92/73f70bc0/634a13a6/fe44d0b6`） | 三门槛+误拦 | 96/96、0/222、123/123（含 8 真流式）、0/12+0/139 | 维持 Q6=a 原值（本包不放宽） |
| context-cases（会话面） | `context-cases.yaml`（`cdd34a04…`） | 由 ai-eval 装载执行 | 随 ai-eval 通过组覆盖 | 随 ai-eval 组口径 |

## 2. token 放大口径（阶段 5 出口判据之一，提案行 5 后半）

- 定义：**同题单次聊天调用 prompt tokens 相对拆分前基线的放大倍数** = `prompt_tokens_after / prompt_tokens_before`（usage 事件逐 turn 记账，turn-start 日聚合口径沿用阶段 3）。
- 基线测量协议：ai-cases 15 例 × repeat=2，取 prompt_tokens 中位数；拆分后同数据集同协议复测。
- **拟冻结容差：AgentAsTool 拆分后放大 ≤1.5×（中位）且 ≤2.5×（p95）**——依据：子 agent 不带父历史（D5 已核实），放大主因是路由层摘要注入而非上下文复制。数值由 human 批准。

## 3. usage 预算基线

- 现产品默认：`AI_DAILY_TOKEN_BUDGET=200000`/用户·UTC 日（compose 同源），`AI_GLOBAL_DAILY_TOKEN_BUDGET=0`（关）。
- 实测基线（本包同轮）：ai-eval 30 turn 合计 ≈180k prompt + 40k completion（usage 事件聚合，含审计文件）；单 turn 中位 ≈4.5k prompt / 1.5k completion。
- 阶段 5 出口判据：**默认预算不放宽**；拆分后单 turn 中位 prompt ≤6.5k（预算口径内可承受），超限即触发路由瘦身义务。

## 4. 容差失配处置

- 任一冻结指标跌破容差 = 阶段 5 **不得 Release**（等同三门槛语义）；数据集/锚变更须走 spec delta 重批，禁静默换语料。
- LLM 波动处理：语义面容差已含 10–20 个百分点噪声带；结构组（工具/身份/降级/guardrails）保持零容忍。

## 5. 已知口径披露

- live provider 首次进入**本机可复现**口径（key 注入自项目 secret）；历史"live N/A"表述自本包起修订为"**live 基线已冻结（本机真栈），VM/UAT 云侧仍未验证**"——不冒充云生产验证。
- 模型/嵌入版本随 secret 文件指向的端点漂移风险：冻结绑定 `AI_MODEL=deepseek-chat` + `EMBEDDING_MODEL=qwen3.7-text-embedding` 名义值；换型号须重冻。
