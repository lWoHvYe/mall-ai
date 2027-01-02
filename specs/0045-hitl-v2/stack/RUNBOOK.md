# 真栈起停（阶段 5 前置闸②，本机一次性清偿）

> 依赖：Docker Compose ≥ v2.24（override 文件使用 `!override` YAML 标签）。

```bash
# 变量：G=../gin-kratos-gorm（main 只读构建），O=specs/0045-hitl-v2/stack/override-local.yml
cd $G/deploy/compose
docker compose -p mall -f infra.yml -f services.yml -f ../../../../mall-ai/$O build          # 全量重建（两仓当前 main）
docker compose -p mall -f infra.yml -f services.yml -f ../../../../mall-ai/$O up -d
docker compose -p mall -f infra.yml -f services.yml -f ../../../../mall-ai/$O ps            # 全 healthy 才算起栈
# eval 面注入（默认 18080/18081 为历史 VM 隧道口径；本机直连 8080/8081）
export AI_EVAL_USER_URL=http://127.0.0.1:8080 AI_EVAL_ADMIN_URL=http://127.0.0.1:8081 \
       AI_RAG_EVAL_USER_URL=http://127.0.0.1:8080 AI_RAG_EVAL_ADMIN_URL=http://127.0.0.1:8081
# 收栈（保留卷 mall_mysql-data/mall_nats-data 以便复跑；彻底清账需 human 明示）
docker compose -p mall -f infra.yml -f services.yml -f ../../../../mall-ai/$O down
```
凭据为 seed 默认（demo/user123、admin/admin123，与 eval 命令 env 默认一致）。

## 本机环境契约（2027-01-02 失败模式实测登记，阶段 5/6 沿用）
- services.yml 发布 8080/8081 为 gRPC 位；**BFF HTTP = 容器内 9100**；本机以 override
  发布 `18080:9100` / `18081:9100` 对齐历史 eval 默认 URL（18080/18081 原为 VM 隧道口径，
  非本机 compose 事实——勿再当既有契约继承）。
- macOS 宿主不可直连 docker bridge 网段；一切宿主侧访问走发布端口。
- 端口避让：mysql→13306、redis→16379、nats→14222、prometheus→19090（他项目占用）。
- infra 复用既有卷 mall_mysql-data；**catalog seed 需显式执行**（deploy/seed/catalog-demo.sql 经 compose exec mysql 导入，本卷曾缺商品行导致 ai-eval 商品类全假红）；RAG 索引换 embedding provider 后必须 FT.DROPINDEX+删键+重跑 ai-rag-build。
- `AI_RATE_LIMIT` 是**纯整数**、窗口另有 `AI_RATE_WINDOW`；`"500/10m"` 写法会静默回退默认 20（本闸实测）。
- 本机免提权跑 docker：`export DOCKER_CONFIG=<repo>/.tmp/docker-config DOCKER_HOST=unix:///Users/<user>/.docker/run/docker.sock`（CLI 写点落工作区，不再逐命令申请放行——本会话前程逐条提权系未设此配置的后果）。
- **健康旗口径（2027-01-02 OBS-W1 实测登记，pilot §10.41）**：services.yml 对 gateway/admin 的 healthcheck 探测 8080/8081，而该二位为 gRPC 语义位、BFF /healthz 实际仅在容器内 9100——此二容器健康旗恒 unhealthy，属 compose 定义与端口契约的既有错位，非栈故障。"全 healthy 才算起栈"的**功能等价判据**：`18080/healthz`、`18081/healthz`、`9111/healthz`（ai）均 200。勿因该二旗重排环境或误判"栈不可用"。
- **长跑电池预算义务（同次登记）**：三轮全电池（ON+OFF+质量面 ≈230 turn）会累计撞 `AI_DAILY_TOKEN_BUDGET=5000000`（实测 tokens=5,004,778 时 429，latency≈2ms，键 `ai:usage:<yyyymmdd>:<uid>` 哈希）——复证/回归类多轮连跑前 `redis-cli del ai:usage:<date>:*`（test-only 卫生，同 ai-eval `-reset-budget` 口径），勿把撞线 429 记成产品缺陷。
- **默认面起栈口径（0047 翻正后）**：services.yml 无 `AI_AGENT_SPLIT`；override-local 壳层插值 `:-true` 会注入字面 "true"（=opt-in 壳层态）。要跑**代码默认面**（config.go LookupEnv 空串视为未设置→默认 true）需追加薄层 `ai.environment.AI_AGENT_SPLIT: "${AI_AGENT_SPLIT:-}"`（OBS-W1 实证接线，见 pilot §10.41；OFF 臂同层 host 导出 false 即得）。
