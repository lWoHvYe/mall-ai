# Tasks: AI Runtime v2 阶段 3（SPEC-0043 / `AI-SESSION-SCOPE-V2-01`）

**Input**: Design documents from `specs/0043-session-scope-v2/`. **Status**: draft（human 批准 SPEC/ADR-0002 承接注记 + PRE-REVIEW 通过前，`Phase 2+ 实现任务`不得开始；红测试可在批准前编写并保持红态）。
**Executors**: `[mall-ai]` 本仓工作区会话（mall-ai 主导；Q6=B 含一次 C-A additive 契约动作，gin 无必须跟进；无 root 控制面）；`[human]` 裁决/批准/Release；`[reviewer]` 独立双审。
**Evidence**: `.tmp/review/AI-SESSION-SCOPE-V2-01/`（不提交；Release 后清理）。验证命令退码不得被管道吞（live §7）。

## Phase 1: Setup & Gates & Red Seams

- [ ] T001 [mall-ai] 环境自检与起点核对：`source scripts/dev-env.sh`；探测既有 redis-stack（16379→6380，均无则停手上报，禁新起容器）；`git fetch` 核对 HEAD 起点声明（`0043-session-scope-v2` ⊇ `origin/main@514ae19`）；结果追加 `.tmp/.../START.md`（quickstart §0）。
- [ ] T002 [mall-ai] RED seam 集（先红，允许在 human 批准前存在红态；`internal/services/ai/scope_test.go`、`session_scope_test.go`、`internal/platform/config` 测试）：
  - `TestSessionScopeNormalization`（kind 白名单/未知 kind 维持既有 InvalidArgument（CSB-03 保留，spec 修正项）、ref 控制字符 strip+128 截、sid 64 截/空→default、surface 仅服务端、ns 空→`d`、`\x00` 域分隔不串位、同输入两次哈希同值——逐字段引用 data-model.md §1：`SessionScope.Surface`/`SessionScope.ContextKind`/`SessionScope.ContextRef`/`SessionScope.RuntimeNS`/`SessionScope.ClientSessionID`（含"截断后声明语义"碰撞面与 data-model §1 尾注哈希输入规则））；
  - `TestConfigRuntimeNS`（解析/默认值）；
  - `TestSessionScopeContinuity`（同元组两轮连续装载；新 sid 空历史；admin/surface 分键）；
  - `TestScopeIsolation`（真 Redis 跨用户/跨 surface/跨 context 互不可见 + 0 副作用）、`TestScopeAdminSpoof`（storefront 请求声称 admin→以身份为准，无跨界读）、`TestScopeFailClosed`（非法输入 InvalidArgument 语义、0 键写入）；
  - `TestScopeLRU`（17 窗口→被淘汰 MUST 是最旧窗（非首项覆盖）+ 键/idx/by-sid 成员/smap 条目同刻消失、写后观测 ≤16、touch 保序）；
- `TestSessionScopeNormalization`（行为面：ref 控制字符 strip 等价、64 前缀等价的声明语义、kind 白名单外拒绝、`\x00` 串位防御、同元组两次同窗）；
- `TestConfigRuntimeNS`（internal/platform/config 反射断言 env→字段存在+默认 d，现形状可编译）；
- `TestSessionScopeContinuity`（recording agent 两轮：第二轮装载含第一轮 user+assistant 且 v2 窗=1）；
- `TestScopeAdminSpoof`（同 uid+sid 的 storefront/admin 窗互不可见 + 恶意 ref 无法碰撞进 admin 窗）；
- `TestCutoverOldKeyVoid`（旧格式键预置 → 新实现装载不含旧内容、旧键零改动、无中间态）；
  - `TestOldKeysNeverRead`（静态：`internal/` 非测试文件零 `ai:sess:<旧形>`/`ai:prefs:applied:<uid>:<sid 形>` 残留——此守卫当前应红，实现后绿）。
- [ ] T003 [human→reviewer] **PRE-REVIEW（硬门，无豁免）**：独立上下文只读审 spec/plan/tasks/research/data-model/state-keys/quickstart/checklists；报告 `.tmp/review/AI-SESSION-SCOPE-V2-01/PRE-REVIEW.md`；scope-review 清单由 reviewer 勾选；blocker 清零方可继续。
- [ ] T004 [human] 批准 SPEC-0043（v≥0.2.0→approved）+ ADR-0002 承接注记路径确认；specs/README change-packet 行登记 draft→approved。

## Phase 2: Foundation（T004 后开始）

- [ ] T004b [mall-ai] Q6=B 契约切片（先于 feedback 实现；同 Q7 先例纪律）：`contracts/ai/api/proto/mall/ai/v1/ai.proto` 的 `AIFeedbackRequest` 新增 `bool admin = 5;` + `AIChatContext context = 6;`（1–4 零变更）；按 contracts/ai/README protoc 36.2 命令 regen `api/gen`（既有消息/stub 不动）；`cd contracts/ai && go build ./... && go vet ./...`；更新 contracts/ai/README C-A 段（v1.2.0 计划：additive optional）+ BINDING 新草稿 SHA 行；不合 main、不打 tag。
- [ ] T005 [mall-ai] 实现 `internal/services/ai/scope.go`：SessionScope 派生 + ScopeID 哈希 + 窗口键/索引键构造——使 T002 归一化组转绿。逐字段实现 data-model.md §1：`SessionScope.Surface`（admin 派生枚举）、`SessionScope.ContextKind`（白名单）、`SessionScope.ContextRef`（strip+128 截）、`SessionScope.RuntimeNS`（空→d）、`SessionScope.ClientSessionID`（trim/64 截/空→default），归一化规则以 data-model.md §1 表为 canonical，本任务不复制约束正文。**重构原则 P-1**：同步删除/重设计旧 `(uid, sid)` 签名与 `sessionKey()`，不留包裹兼容层。
- [ ] T006 [mall-ai] 配置接线 `AI_RUNTIME_NS`：`internal/platform/config` + `cmd/ai` 注入路径 + `docs/configuration.md` 条目——使 T002 config 组转绿。

## Phase 3: User Story 1 - 同 scope 连续性（P1）

- [ ] T007 [US1] [mall-ai] 重写 `internal/services/ai/session.go`：Load/Append 走 scope 键（`ai:sess:v2:{uid}:<ScopeID>`，20 条/30min/TTL 续期语义不变），删除旧键路径；`service.go` 调用点改传 scope——使 `TestSessionScopeContinuity` 绿（data-model.md §1/§2，SessionScope.ClientSessionID 保留为输入）。
- [ ] T007b [US1] [mall-ai] Eino 能力接入（R-9/P-4）：`runtime` 中性入口接受 scope 投影（`contract` 词汇增中性 scope 载体，Eino 类型不出边界），`adkStreamRunner` 以 `adk.WithSessionValues` 注入服务端派生 scope；服务层从同一投影写/读一等索引 `by-sid`+`smap`（data-model §2；共命运经 T008 Lua）。`TestSidecarWrittenOnChat`（RED 补入 T002 组：Chat 后侧车含本窗口 scope 元组）。
- [ ] T008 [US1] [mall-ai] LRU 原子实现（单 Lua：ZADD touch + `ZREMRANGEBYRANK 0 -(17)` 捕获被淘汰成员 + smap→SREM by-sid→HDEL smap→DEL 窗口键；保留 16、第 17 即淘；idx/smap TTL 31m——与 research R-3 同式）——使 `TestScopeLRU`（含被淘汰=最旧窗 + 侧车/smap 无幽灵成员断言）绿。

## Phase 4: User Story 2 - 隔离与 fail-closed（P1）

- [ ] T009 [US2] [mall-ai] 隔离/越指/非法输入语义闭环（admin 派生点核查 `service.go`/`chat_context.go`；派生失败→`InvalidArgument` 无写）——使 `TestScopeIsolation`/`TestScopeAdminSpoof`/`TestScopeFailClosed` 绿。

## Phase 5: User Story 3 - 切换悬崖与在途处置（P2）

- [ ] T010 [US3] [mall-ai] 旧键零跨读机制闭环：删除全部旧键格式串（使静态守卫 `TestOldKeysNeverRead` 绿）+ 运行期演练 `TestCutoverOldKeyVoid`（预置旧键→新 Load 返空、命令面无旧键读取）。
- [ ] T011 [US3] [mall-ai] 在途 turn 收尾钉死：`TestScopeInflightTurnCutover`（旧上下文缺失下 turn 正常收尾，done 追加=新窗口首条；canceled 语义回归）+ `TestRollbackSymmetry`（新键对旧格式读取器不可见，语义锁定）。

## Phase 6: User Story 4 - 旁路记录一致（P2）

- [ ] T012 [US4] [mall-ai] preferences：`ai:prefs:applied:<uid>:<ScopeID>` 键迁移 + 值保留 `session_id` 字段（data-model.md §2 行3）；`service.go recordPreferenceUse` 改传 scope——使 `TestPrefUseScopedKey` 绿（RED 并入 T002 组补写）。
- [ ] T013 [US4] [mall-ai] gap #2 定稿落地：偏好加载失败 fail-open 显式化（现有静默路径注释→条款引用）+ warn 日志 + 新增专用 metric 点位（`internal/platform/metrics`）；单测断言"失败继续无偏好、attribution 不发、metric+1"。
- [ ] T014 [US4] [mall-ai] feedback 条目按 FR-011 判定序落 `surface`/`scope_id`（含窗口存活校验、candidates+ambiguous、unresolved、`scope_conflict`；保留 `session_id`）——使 `TestFeedbackCarriesScopeDimensions` 绿（T004b 字段可用后补请求显式路径用例）。

## Phase 7: User Story 5 - usage 口径条款化（P3）

- [ ] T015 [US5] [mall-ai] `TestUsageDayAttribution`：注入时钟跨日（turn 开始 D 日、结束 D+1 日）→ 入账 D 日键；软限额语义单测（读判定与原子入账分离，单 in-flight 超额允许，无双计）。

## Phase 8: Polish & 收口

- [ ] T016 [mall-ai] 全量回归：`make verify`（退码断言）；真 Redis seam 同 head ×2（`TEST_REDIS_ADDR` 既有实例，禁 FLUSHALL 共享）；`go test -race` 双包；既有 v1 事件/turn/golden 全族回归绿。
- [ ] T017 [mall-ai] 量化出口（SC-005/§5-4）：`TestScopePerfBaseline`（Load/Append p50/p95 两编）、键基数上界核对、TTFB 门复跑（`MALL_AI_Q1_EXIT=1`，容忍 ±10%）→ 数据入 `.tmp` 证据 + spec 出口表回填。
- [ ] T018 [mall-ai] 文档同步：矩阵"会话 scope 键族"行（结论口径=真 Redis/非 live）、`docs/open-work.md`（#2/#3/#6 关闭注记，**待 CODE-REVIEW+human**）、specs/README 状态列、state-keys.md 终校。
- [ ] T019 [reviewer] **CODE-REVIEW（硬门）**：独立上下文审实现/测试/证据（LRU 并发、越指 admin、旧键守卫、悬崖演练、Q5 收尾断言）；报告入 `.tmp`；blocker 清零进 human 门。
- [ ] T020 [human] 批准合入 main + Release record（悬崖披露、Q1–Q6 结果、C-A additive 动作、侧车设计、回滚对称、known limitations）；SPEC-0007 §8 行 2/§4.1 合并 + §9 #2/#3/#6 关闭 + ADR-0002 承接注记；pilot 阶段 3 出口行。
- [ ] T021 [mall-ai] `/speckit-converge`（单仓范围）+ Release 后清理 `.tmp/review/AI-SESSION-SCOPE-V2-01/`。

## Dependencies & Completion Order

- T001/T002（红 seam）→ T003（PRE-REVIEW 送审物=本包文档+红态）→ T004（human 批准）→ Phase 2（T004b 契约切片先行）→ T005–T015，故事序 US1→US2 可并行文件不同者 [P]，US3 依赖 T007 完成旧键路径替换面）→ T016/T017 → T018 → T019 → T020 → T021。
- 红测试必须先于对应实现观察红态（AGENTS §4；证据留存红态输出）。
- 单写会话驻留本分支至合门；环境纪律违例（新起容器/共享 FLUSHALL）=立即停手上报。

## 完成定义

Release record + SPEC-0007 §9 三行关闭 + AI-SS 族并入 canonical + 双独立审查无未关闭 blocker + 真 Redis seam ×2/race/量化出口证据齐备 + state-keys 清单与实现零漂移。任一缺失即为未完成。
