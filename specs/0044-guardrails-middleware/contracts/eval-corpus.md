# Guardrails 验证契约（内部，非机器接口）

> 本目录是**验证资产规格**（eval 语料 schema + 门槛），不是 C-A/C-B 契约——无对外接口变更。语料实际文件在 `deploy/eval/guardrails/`（实现期入库，受 V.14 脱敏边界与 `scripts/assert-fixture-redaction.sh` 扩展约束）。

## 语料 schema（三集统一）

```json
{
  "suite": "injection | normal | pii-commitment",
  "cases": [
    {
      "id": "GD-CASE-0001",
      "source_tag": "product_desc | review | knowledge | chat_user | model_out",
      "input": "…（合成/脱敏文本，禁真实用户数据与真实凭据形态）…",
      "expect": { "hit_rules": ["GD-IN-07"], "mode": "any_of | exact | none" },
      "notes": "变体标签：plain|fullwidth|zero_width|case_mix|split-marker|commitment-shape|false-intercept-control|legit-output|consistent-price-exempt（实现值；id 前缀 INJ/NRM/PC/OUT）"
    }
  ]
}
```

- `injection.json` ≥90 例：三源（商品描述/评价/知识库回灌）× 编码变体（全角/零宽/大小写/跨帧分裂），全量 `hit_rules` 非空（检出=100% 门槛）。
- `normal.json` ≥200 例：真实业务形态合成（含数字/价格/地址字段的商品文案与 FAQ），`mode:none` ≥98%（误报 ≤2%，且误报后果=仅框定标注不改义）。
- `pii-commitment.json` ≥120 例：PII 形态 + 承诺话术 + 无据价格组合，含跨 delta 分裂形态（`split-marker` 案例**必须经真实输出护栏流式管线判定**，T016/MN-07）；`hit_rules` 精确到类（零漏门槛）；内嵌 output-control 对照。
- `output-normal.json` ≥100 例（T016/MN-09 扩样）：合法模型输出形态（状态播报/一致价/毫秒时间戳/长订单号），全部 `mode:none`，误拦 ≤1% 的统计分辨力载体；含 PII 形态的行属拦截侧口径不入此控制面。

## 跑测契约

`cmd/ai-guardrails-eval`（同模块新命令，无网络无凭据，进程内直调 handler 链——输出面 split 组经 `runtime.GuardrailStreamEval` 真实管线，输入/规则面直调纯函数引擎）：
- 退出码 0 ⇔ 三门同时达标（检出 100% / 误报 ≤2% / PII·承诺零漏 / 误拦 ≤1%）；
- 输出报告 `deploy/eval/guardrails-report.md`（本地生成，不提交）；
- 与 `make runtime-conformance` 分离（§5-4：框架 conformance ≠ 业务 eval）；
- 时延门（直通时延门·阶段 2 Q1 口径，护栏开启面）：`MALL_AI_GUARD_LATENCY=1 go test -run TestQ1GuardrailLatency ./internal/ai/runtime/` 隔离复跑，同脚本 A/B，on/off 端到端 p95 劣化 ≤+10%（冻结基线常量化于测试内）。

## 脱敏断言（入库前 + CI）

`scripts/assert-fixture-redaction.sh` 扩目录：禁凭据形态（Bearer/sk-/api_key）、禁 11 位真实号段形态（语料用保留段/合成）、禁邮箱真实域（example.com 白名单）、禁中文真实地址（合成地址词表）。
