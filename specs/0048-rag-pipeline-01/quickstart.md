# Quickstart: 验证 AI-RAG-PIPELINE-01

> 环境口径沿用（GOCACHE/…/TEST_REDIS_ADDR=127.0.0.1:6380；`-run` 静默坑自检 `--- PASS` 行数）。

## 0. 基线采样（先于任何 delta）

```bash
go test -count=1 ./internal/services/ai/ -run 'TestRAGCorpusShape|TestRAGPipelineParity' -v   # P1/P2/P4-P8 离线面
# live 基线（旧实现 HEAD=main）：栈起后
make ai-rag-eval                                   # frozen 5 题
go run ./cmd/ai-rag-eval -cases deploy/eval/rag-pipeline-cases.yaml   # 语料基线 → BASELINE.md
```

## 1. 迁移与 delta（每项独立 commit + 清单行）

```bash
go test -count=1 ./internal/services/ai/ -run 'TestRAG' -v           # 全 rag 族含 P3 逐项
go test -count=1 -race ./internal/services/ai/ ./internal/ai/runtime/
```

## 2. 官方三轮门（R-7）

```bash
# RAG 全清重建（本会话已验证流程）：del ai_kb* + del ai:rag:current + FT.DROPINDEX 全列
# -> docker compose run --rm ai-rag-build（embedding_provider=openai dim 核对）
make ai-rag-eval        # 5/5 x3 轮（同轮跑语料对照 >= 基线）
```

## 3. 回归/电池

`make verify` + 0046/0047 族全绿 + CDC + 双 digest + seam×2 + `-race` + `git diff origin/main..HEAD -- contracts/ai/api contracts/ai/proto` 恒空；工件 `.tmp/review/AI-RAG-PIPELINE-01/`（BASELINE.md/EVAL-GATE.md/DELTAS.md/FINAL-HEAD.txt）。
