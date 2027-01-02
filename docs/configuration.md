# mall-ai 配置面与 Redis 键所有权（迁入自 gin `docs/ai-design.md` §Configuration 与试点方案 §9.1）

> 权威实现以本仓 `internal/platform/config`、`cmd/ai` 与 ai 服务代码为准；本文件是迁入时点的配置/键面清单，随行为变更同步。密钥不入库。

## 环境变量（AI service）

| Env | 默认 | 含义 |
|---|---|---|
| `AI_ENABLED` | `false` | 功能开关；false 返回 Unavailable |
| `AI_PROVIDER` | `mock` | `mock` 或 `deepseek` |
| `AI_RUNTIME_NS` | `d` | 会话 scope 命名空间（SPEC-0043 D3 runtime_ns）；变更=新命名空间，历史随悬崖一次性作废（披露见包 contracts/state-keys.md） |
| `DEEPSEEK_API_KEY` | 空 | 生产 `deepseek` 必需（fail-closed） |
| `DEEPSEEK_BASE_URL` | `https://api.deepseek.com` | OpenAI-compatible endpoint |
| `AI_MODEL` | `deepseek-chat` | 模型 id |
| `AI_MAX_TOKENS` | `1024` | 输出 token 上限 |
| `AI_TIMEOUT` | `30s` | 单次模型调用超时 |
| `AI_RATE_LIMIT` / `AI_RATE_WINDOW` | `20` / `10m` | 每用户请求配额（**两项分开**；`AI_RATE_LIMIT` 为纯整数，旧文档 "20/10m" 简写系误导，闸②真栈实测纠错） |
| `AI_DAILY_TOKEN_BUDGET` | `0`（禁用） | 每用户 UTC 日 token 预算 |
| `AI_GLOBAL_DAILY_TOKEN_BUDGET` | `0`（禁用） | 全局日 token 预算 |
| `AI_CIRCUIT_FAILURES` / `AI_CIRCUIT_COOLDOWN` | `5` / `60s` | 连续失败熔断 |
| `AI_PRICE_*_CENTS_PER_1K` | `0` | 成本指标可选价格（非计费） |
| `AI_RAG_ENABLED` | `true` | Redis Search 检索开关 |
| `AI_AGENT_SPLIT` | **`true`**（0047 B1-a 翻正） | SPEC-0046 域拆分拓扑：官方三轮达标后默认 ON（题级错域 0/15×3；放大 0.78–0.79×/1.34–1.61××3；pref run-中位 4）；回退位 `false`=0045 flat 形态逐字段等价锚不变（`TestSplitOffEquivalence`+双 digest）；发布观察项=rescued/denied 首周关注 |
| `AI_PREROUTE` | 未设=启用 | SPEC-0047 确定性预路由（split-ON 内的首跳锁：词表单源+锁执行+turn-notes）；`off/false/0`=回 0046 ON 原形（除 turn-notes，Q1-i 范围）；三态计数 `mall_ai_agent_preroute_total{outcome}` |
| `AI_MISROUTE_MAX` | 未设=1 | 错域单跳重路由上限：显式 `0`=禁用重路由网（操作者选择）；非法/越界值（>3 或不可解析）**回落 1**——不得静默禁用（T002/MN-3 语义，单测钉死） |
| `AI_AGENT_*` 上界（非 env，代码单源） | 8/45s/90s/12 | 子 agent MaxIterations≤8、子 wall-clock 45s、entry 总封顶 90s（=45×2 最坏重路由路径 ≤ kratos 120s）、entry 路由轮 EntryMaxIter≤12；数值 plan 定死（D-5），改值回 plan；wall-clock 执行=ctx 传播协作取消 |
| `ai:rag:*` 键面 + `ai_kb*` 索引面（非 env） | query cache 5m / semantic cache 10m TTL；pointer 无 TTL | RAG（**SPEC-0048 起默认启用**）：版本化索引 `ai_kb_v<unixnano>` + alias `ai_kb_current` + pointer `ai:rag:current`（Prefix 携版本身份）+ **`ai:rag:retired` ZSET（member=版本，score=降级时刻，唯一写入方=build Job，0008 §5 承接行）**；**回收宽限窗=max(2×RAG_ALIAS_REFRESH, 10m)** 锚=降级时刻（代码单源 `ragRecycleGrace`，SPEC-0048 Q2 零保留裁决）；回收六集护栏宁漏删（`mall_ai_rag_recycled_total{deleted\|skipped\|failed}`）；sweep 仅 build Job，ai 进程零删除 |
| `ai:hitl:*` 键面（非 env） | 30m TTL | HITL：checkpoint（**SPEC-0045 起值=完整 agent 态**，64KiB 上限双向 fail-closed，实测基线 26.9KiB；含框定草案正文副本，敏感度同 action payload 域）/meta（权威：state/draft_hash/绑定/**review_version=v2 悬崖主判**/reason_code）/owner。旧形态 checkpoint 在 version 主判下拒恢复（等价过期不存在） |
| `AI_GRPC_REQUEST_TIMEOUT` | `120s` | gRPC unary 服务器超时（kratos 内置默认 1s 会掐死模型驱动 Start/Resume；流式不受该中间件约束） |
| `AI_GUARDRAILS_ENABLED` | `true` | SPEC-0044 护栏链（输入框定/输出脱敏/动作 gate）总开关；关闭=回退阶段 2 直通行为（toolAwareModel 构造包装），等价由 `TestNormalizeParity` + 双 digest 锚定。开启面语义：输出尾窗≤48 rune（短流终帧冲刷、TTFB 按设计后移，E2E 不变）；非命中回合审计行按 turn_id 确定性 1/64 采样；审计只落规则 id/tool/turn，不落原文 |
| `EMBEDDING_PROVIDER` | `hash` | `hash`（dev fallback）或 OpenAI-compatible |
| `EMBEDDING_BASE_URL` / `EMBEDDING_MODEL` / `EMBEDDING_DIM` | 见代码默认 | embedding endpoint/model/dim |
| `RAG_INDEX` | 空（`ai_kb`） | 索引基础名；非默认基址的指针键带命名空间 |
| `RAG_ALIAS_REFRESH` | `1m` | AI Pod 重读 published alias 周期 |
| `RAG_BUILD_MAX_AGE` | `24h` | build Job 新鲜度；`0` 总是重建 |
| `RAG_BUILD_FORCE` | `false` | 忽略新鲜度强制重建 |
| `OPS_BRIEF_WEBHOOK_URL` | 空 | ops brief 投递端点 |
| `OPS_BRIEF_WEBHOOK_SECRET` | 空 | URL 配置时必需（>=16 字符，HMAC-SHA256） |

`AI_PROVIDER=mock` 确定性运行：默认剧本由 runtime 内嵌场景文件驱动（SPEC-0041 Q5，`internal/ai/runtime/mockdata/`），本地/CI 无需 API key。

## Redis 键所有权（阶段 3 后 29 个命名空间：`ai:sess:v2:*` 窗/idx 替代旧 `ai:sess:*`，新增 by-sid 反查索引与 smap 映射；旧键不迁不删自然蒸发，清单=specs/0043-session-scope-v2/contracts/state-keys.md）

`ai:sess:*`、`ai:turn:{user}:active/done:*`、`ai:action:*`、`ai:cart:draft/done/recent:*`、`ai:hitl:cp/meta/owner:*`、`ai:prefs:*` + `ai:prefs:applied:*`、`ai:feedback:*`、`ai:ops:brief/lock/latest/feedback*`、`ai:rag:current/q:/sem:/versions`、`ai:rl:*`、`ai:usage:*`。

- **数据不迁**：本仓只承接键命名空间所有权与语义；切换/清理遵循提案与试点的悬崖披露，不做长期新旧并行。
- 键的写入/读取实现位于 `internal/services/ai/`（会话、turn/action、cart draft、HITL checkpoint、preferences、feedback、ops brief、RAG 索引指针/版本、限流、用量等）。
