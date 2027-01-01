# 真栈起停（阶段 5 前置闸②，本机一次性清偿）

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
