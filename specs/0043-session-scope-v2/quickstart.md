# Quickstart: 阶段 3 会话 scope 迁移验证

**Prereq**: Go（dev-env 环境，GOPROXY=off），既有 redis-stack 实例（探测序 `127.0.0.1:16379`→`127.0.0.1:6380`，禁新起容器/禁共享 FLUSHALL，见 FR-010/R-8）。

## 0. 环境自检（不达标即停手上报）

```bash
source scripts/dev-env.sh
for p in 16379 6380; do
  (exec 3<>/dev/tcp/127.0.0.1/$p && printf 'PING\r\n' >&3 && head -1 <&3 | grep -q PONG && echo "port $p: PONG" && exec 3<&-) 2>/dev/null || echo "port $p: -"
done
# 期望至少一个 PONG；都无 → 上报，不新建容器
```

## 1. 核心 seam 红/绿

```bash
TEST_REDIS_ADDR=127.0.0.1:6380 go test -count=1 -run 'TestSessionScope|TestScopeLRU|TestScopeIsolation|TestOldKeysNeverRead' ./internal/services/ai/ -v
# 期望：连续性/隔离/fail-closed/LRU 原子/旧键跨读守卫/回滚对称全绿
```

## 2. 真 Redis seam 同 head ×2 + race（FR-008）

```bash
export GOCACHE="$PWD/.tmp/gocache" GOMODCACHE="$PWD/.tmp/modcache" GOPATH="$PWD/.tmp/gopath" GOTMPDIR="$PWD/.tmp/gotmp" GOFLAGS=-mod=readonly GOSUMDB=off GOPROXY=off TEST_REDIS_ADDR=127.0.0.1:6380
go test -count=1 ./internal/services/ai/; echo "run1=${PIPESTATUS[0]}"
go test -count=1 ./internal/services/ai/; echo "run2=${PIPESTATUS[0]}"
go test -count=1 -race ./internal/services/ai/ ./internal/ai/runtime/; echo "race=$?"
# 期望：三次 exit=0；退码不被管道吞（PIPESTATUS，live §7）
```

## 3. 切换悬崖演练（一次性作废语义）

```bash
# 旧键写入（模拟部署前遗留）→ 新实现 Load 必须返空、且无旧键读命令
TEST_REDIS_ADDR=127.0.0.1:6380 go test -count=1 -run 'TestCutoverOldKeyVoid' ./internal/services/ai/ -v
```

## 4. 量化出口（§5-4 / SC-005）

```bash
TEST_REDIS_ADDR=127.0.0.1:6380 go test -count=1 -run 'TestScopePerfBaseline' ./internal/services/ai/ -v
# 记录：Load/Append p50/p95、并存窗口基数（≤16/用户）、TTFB 门复跑（MALL_AI_Q1_EXIT=1）不回退
```

## 5. 全量门

```bash
make verify; echo "verify=${PIPESTATUS[0]}"
```

**期望**：§1–§5 全绿；`.tmp/review/AI-SESSION-SCOPE-V2-01/` 有 seam ×2/race/量化出口与键基数记录；Release record 含悬崖与回滚对称披露。
