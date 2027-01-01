# 跨仓 brief：admin/gateway BFF → ai 客户端超时（阶段 5 前置闸②产出，2027-01-02）

**性质**：L-A 行为耦合（HITL 可用性），改动落 gin 仓；本 brief 持久化于 owning packet（AGENTS §0.1）。
**实测事实**（本机真栈，mall-ai 侧已修服务器 1s 默认超时→120s 显式，`grpcx`；默认 120s，`AI_GRPC_REQUEST_TIMEOUT` env 可调——评审后已补齐解析）：
- admin BFF `router.go:109` 复用通用 grpc 连接调 `StartCampaignDraft` 等 **unary** RPC；kratos 客户端默认每调用 **1s** 超时。模型驱动审核运行 2–6s → 真栈 BFF 路径必 503（服务端直连 gRPC 全链已验证 OK：`hitl_direct_grpc_live_test.go`，真实 deepseek）。
- chat 流式不受影响（BFF 有 `aiStreamTimeout=120s` 专用路径，admin_handlers.go:16/40）。

**请求变更（gin）**：
1. ai 连接 dial 选项加 `client.WithTimeout(30*time.Second)`（或 Start/Check/Resume 三调用处 `context.WithTimeout(c.Request.Context(), 30s)`，与 aiStreamTimeout 同族常量化）；gateway 侧 `clients.go:119` 同理核对。
2. 验收：storefront/admin 真栈 HITL E2E（`frontend/e2e/admin-ai-turn-action.spec.ts`）同 head ×2 绿；UI 侧"发起审核"按钮建议等 done 帧再启用（本次同场发现 Start 早于 turn 完成的 409 竞态，属 UI 时序债，一并处理或留账由 root 定）。
**顺序**：mall-ai 侧无需再改（服务器超时已 ≥ 客户端）；gin 改动独立合入，不阻塞 SPEC-0046 spec 启动，但**阻塞阶段 5 的真栈 HITL 回归面**。
**合入仓库/分支建议**：gin `0045-bff-ai-timeout`，起点 origin/main；改动 ≤2 文件 + 测试。
