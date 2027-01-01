# Tasks: AI Runtime v2 阶段 3（SPEC-0043 / `AI-SESSION-SCOPE-V2-01`）

**Input**: Design documents from `specs/0043-session-scope-v2/`. **Status**: draft（human 批准 SPEC/ADR-0002 承接注记 + PRE-REVIEW 通过前，`Phase 2+ 实现任务`不得开始；红测试可在批准前编写并保持红态）。
**Executors**: `[mall-ai]` 本仓工作区会话（mall-ai 主导；Q6=B 含一次 C-A additive 契约动作，gin 无必须跟进；无 root 控制面）；`[human]` 裁决/批准/Release；`[reviewer]` 独立双审。
**Evidence**: `.tmp/review/AI-SESSION-SCOPE-V2-01/`（不提交；Release 后清理）。验证命令退码不得被管道吞（live §7）。

## Phase 1: Setup & Gates & Red Seams

- [x] T001 [mall-ai] 环境自检与起点核对：`source scripts/dev-env.sh`；探测既有 redis-stack（16379 closed→6380 PONG，search 模块在位）；`git fetch` 核对 HEAD ⊇ 起点声明 `origin/main@514ae19`；结果入 `.tmp/.../START.md`。✅
- [x] T002 [mall-ai] RED seam 集（先红、只经现有 seam 可编译；`internal/services/ai/session_scope_test.go` + `internal/platform/config/scope_ns_test.go`）：**13 项红/1 项双侧不变量绿**（T002-RED.md，116 既有测试零附带）：
  `TestSessionScopeWritesV2Keys`；`TestScopeIsolationAcrossSurfacesContexts`（内容互斥级）；`TestSessionScopeContinuity`（recording agent 两轮装载 + v2 窗=1）；`TestSessionScopeNormalization`（strip 等价/64 截声明等价/未知 kind 维持 InvalidArgument(CSB-03)/重复元组 determinism 真断言）；`TestScopeFailClosedInvalidInput`（错误文本钉死；双侧不变量，设计注记）；`TestScopeAdminSpoof`（surface 分窗互不可见 + 恶意 ref 不入 admin 窗）；`TestCutoverOldKeyVoid`（旧键不跨读/不变异/新窗干净）；`TestScopeLRUBound`（最旧淘汰非首项 + idx 基数 + by-sid 幽灵 + smap⊆存活）；`TestSidecarWrittenOnChat`（set 语义 SMembers）；`TestPrefUseRecordIsScoped`；`TestFeedbackCarriesScopeDimensions`（侧车反查路径）；`TestUsageDayAttribution`（注入时钟跨日=开始日归属）；`TestOldKeysNeverRead_StaticGuard`；`TestConfigRuntimeNS`（config 包反射）。✅
- [x] T003 [reviewer] **PRE-REVIEW（硬门，无豁免）**：独立上下文两轮（pr0043）。首轮 BLOCK（BL-1 红集缺五项 + MJ-1..5）→ 全量折叠；复审 **APPROVE WITH COMMENTS**，剩余 MJ-R1/R2a-c、MN-R1..4 本批清零，MJ-R2d（continuity 新 sid 子项）移交 CODE-REVIEW 关注点。报告 `.tmp/.../PRE-REVIEW.md`（verdict 原文未改）。✅
- [x] T004 [human] 批准 SPEC-0043 → **approved 1.0.0**（2027-01-01，ask-question；批准前抽查项无）；ADR-0002 承接路径确认；README 行登记。**Phase 2+ 解锁，T004b 先行**。✅

## Phase 2: Foundation（T004 后开始）

- [x] T004b [mall-ai] Q6=B 契约切片（先于 feedback 实现；同 Q7 先例纪律）：`contracts/ai/api/proto/mall/ai/v1/ai.proto` 的 `AIFeedbackRequest` 新增 `bool admin = 5;` + `AIChatContext context = 6;`（1–4 零变更）；按 contracts/ai/README protoc 36.2 命令 regen `api/gen`（既有消息/stub 不动）；`cd contracts/ai && go build ./... && go vet ./...`；更新 contracts/ai/README C-A 段（v1.2.0 计划：additive optional）+ BINDING 新草稿 SHA 行；不合 main、不打 tag。**✅ 5889b79 + 登记 commit：grpc stub 经人工回退避免本地插件 1.6.2 vs 钉版 1.5.1 churn；双模块 build/vet 绿；go.mod 绑定 pseudo+replace（feature 分支，pre-main-guard 把关）**
[x] T005 [mall-ai] 实现 `internal/services/ai/scope.go`：SessionScope 派生 + ScopeID 哈希 + 窗口键/索引键构造——使 T002 归一化组转绿。逐字段实现 data-model.md §1：`SessionScope.Surface`（admin 派生枚举）、`SessionScope.ContextKind`（白名单）、`SessionScope.ContextRef`（strip+128 截）、`SessionScope.RuntimeNS`（空→d）、`SessionScope.ClientSessionID`（trim/64 截/空→default），归一化规则以 data-model.md §1 表为 canonical，本任务不复制约束正文。**重构原则 P-1**：同步删除/重设计旧 `(uid, sid)` 签名与 `sessionKey()`，不留包裹兼容层。**✅ scope.go：一等值对象+deriveSessionScope 单一入口；旧签名删除（P-1）**

[x] T006 [mall-ai] 配置接线 `AI_RUNTIME_NS`：`internal/platform/config` + `cmd/ai` 注入路径 + `docs/configuration.md` 条目——使 T002 config 组转绿。**✅ AIRuntimeNS env→Config→cmd/ai→service Config.RuntimeNS；反射测试绿**


## Phase 3: User Story 1 - 同 scope 连续性（P1）

[x] T007 [US1] [mall-ai] 重写 `internal/services/ai/session.go`：Load/Append 走 scope 键（`ai:sess:v2:{uid}:<ScopeID>`，20 条/30min/TTL 续期语义不变），删除旧键路径；`service.go` 调用点改传 scope——使 `TestSessionScopeContinuity` 绿（data-model.md §1/§2，SessionScope.ClientSessionID 保留为输入）。**✅ v2 键族+nil-context 保持；Continuity/Isolation/Cutover 绿**

[x] T007b [US1] [mall-ai] Eino 能力接入（R-9 定级修正见 MN-3；P-4）：服务层从单一 derive 入口写/读一等索引 `by-sid`+`smap`（data-model §2；共命运经 T008 Lua）。`TestSidecarWrittenOnChat`（RED 补入 T002 组：Chat 后侧车含本窗口 scope 元组）。**✅ 侧车一等索引（by-sid+smap）+存活校验；Sidecar 绿。注：CODE-REVIEW MN-3 判定=合理 YAGNI 收敛；R-9 已定级修正，Release record 须显式记载该降级**

[x] T008 [US1] [mall-ai] LRU 原子实现（单 Lua：ZADD touch + `ZREMRANGEBYRANK 0 -(17)` 捕获被淘汰成员 + smap→SREM by-sid→HDEL smap→DEL 窗口键；保留 16、第 17 即淘；idx/smap TTL 31m——与 research R-3 同式）——使 `TestScopeLRU`（含被淘汰=最旧窗 + 侧车/smap 无幽灵成员断言）绿。**✅ 单 Lua 全链（HSET smap/SADD by-sid/淘汰 SREM→HDEL→DEL）；ms 评分修正平票淘错窗；LRU 绿**


## Phase 4: User Story 2 - 隔离与 fail-closed（P1）

[x] T009 [US2] [mall-ai] 隔离/越指/非法输入语义闭环（admin 派生点核查 `service.go`/`chat_context.go`；派生失败→`InvalidArgument` 无写）——使 `TestScopeIsolation`/`TestScopeAdminSpoof`/`TestScopeFailClosed` 绿。**✅ AdminSpoof/FailClosed 绿（内容互斥+恶意 ref 不入 admin 窗）**


## Phase 5: User Story 3 - 切换悬崖与在途处置（P2）

[x] T010 [US3] [mall-ai] 旧键零跨读机制闭环：删除全部旧键格式串（使静态守卫 `TestOldKeysNeverRead` 绿）+ 运行期演练 `TestCutoverOldKeyVoid`（预置旧键→新 Load 返空、命令面无旧键读取）。**✅ 静态守卫绿（旧格式串物理删除）**

[x] T011 [US3] [mall-ai] 在途 turn 收尾钉死：`TestScopeInflightTurnCutover`（旧上下文缺失下 turn 正常收尾，done 追加=新窗口首条；canceled 语义回归）+ `TestRollbackSymmetry`（新键对旧格式读取器不可见，语义锁定）。**✅ InflightTurnFirstEntry + RollbackSymmetry 绿**


## Phase 6: User Story 4 - 旁路记录一致（P2）

[x] T012 [US4] [mall-ai] preferences：`ai:prefs:applied:<uid>:<ScopeID>` 键迁移 + 值保留 `session_id` 字段（data-model.md §2 行3）；`service.go recordPreferenceUse` 改传 scope——使 `TestPrefUseScopedKey` 绿（RED 并入 T002 组补写）。**✅ prefs applied→ScopeID**

[x] T013 [US4] [mall-ai] gap #2 定稿落地：偏好加载失败 fail-open 显式化（现有静默路径注释→条款引用）+ warn 日志 + 新增专用 metric 点位（`internal/platform/metrics`）；单测断言"失败继续无偏好、attribution 不发、metric+1"。**✅ fail-open 契约+mall_ai_preference_load_failures_total+warn；WRONGTYPE 注入测试绿**

[x] T014 [US4] [mall-ai] feedback 条目按 FR-011 判定序落 `surface`/`scope_id`（含窗口存活校验、candidates+ambiguous、unresolved、`scope_conflict`；保留 `session_id`）——使 `TestFeedbackCarriesScopeDimensions` 绿（T004b 字段可用后补请求显式路径用例）。**✅ resolveFeedbackScope 判定序（显式→存活侧车→unresolved，conflict 记录）**


## Phase 7: User Story 5 - usage 口径条款化（P3）

[x] T015 [US5] [mall-ai] `TestUsageDayAttribution`：注入时钟跨日（turn 开始 D 日、结束 D+1 日）→ 入账 D 日键；软限额语义单测（读判定与原子入账分离，单 in-flight 超额允许，无双计）。**✅ usageStore.Add/AddGlobal 显式 day+CurrentDay；跨日归属开始日**


## Phase 8: Polish & 收口

[x] T016 [mall-ai] 全量回归：`make verify`（退码断言）；真 Redis seam 同 head ×2（`TEST_REDIS_ADDR` 既有实例，禁 FLUSHALL 共享）；`go test -race` 双包；既有 v1 事件/turn/golden 全族回归绿。**✅ SCOPE-REDIS-RUN1/2.md：162 PASS/0 FAIL/1 合法 etcd-skip ×2；race 绿；make verify rc=0（VERIFY-FINAL.md）**

[x] T017 [mall-ai] 量化出口（SC-005/§5-4）：`TestScopePerfBaseline`（Load/Append p50/p95 两编）、键基数上界核对、TTFB 门复跑（`MALL_AI_Q1_EXIT=1`，容忍 ±10%）→ 数据入 `.tmp` 证据 + spec 出口表回填。**✅ SCOPE-EXIT.json：Append p50 0.69/p95 1.08ms，Load p50 1.14/p95 1.71ms，windows 10/16；TTFB 门复跑绿（Q1 gate ok）**

[x] T018 [mall-ai] 文档同步：矩阵"会话 scope 键族"行（结论口径=真 Redis/非 live）、`docs/open-work.md`（#2/#3/#6 关闭注记，**待 CODE-REVIEW+human**）、specs/README 状态列、state-keys.md 终校。**✅ 矩阵行/configuration/open-work #2/#3/#6 注记/README 状态**

- [x] T019 [reviewer] **CODE-REVIEW（硬门）**：独立上下文审实现/测试/证据（LRU 并发、越指 admin、旧键守卫、悬崖演练、Q5 收尾断言）；报告入 `.tmp`；blocker 清零进 human 门。**✅ 两轮完成（cr0043）：首轮 APPROVE WITH COMMENTS（BL 0，MJ×3/MN×9）→ 全量处置（6805c2e：MJ-2 幽灵根治、MJ-1 四分支钉死、MJ-3 证据重造）→ 复审 APPROVE。收口程序条件：最终 HEAD 复跑 seam ×2+race（artifact head 严格一致）——见下方 T021 后的收口注记。**
- [ ] T020 [human] 批准合入 main + Release record（悬崖披露、Q1–Q6 结果、C-A additive 动作、侧车设计、回滚对称、known limitations；须含 CODE-REVIEW MN-8 两条：admin+非法 context 由忽略变拒绝、多字节 sid 截断改 rune 口径声明）；SPEC-0007 §8 行 2/§4.1 合并 + §9 #2/#3/#6 关闭 + ADR-0002 承接注记；pilot 阶段 3 出口行。
- [x] T021 [mall-ai] `/speckit-converge`（单仓范围）+ Release 后清理 `.tmp/review/AI-SESSION-SCOPE-V2-01/`。**✅ Converged（实现面）：FR-001..011/SC/设计后果/constitution 全核零追加缺口；godebug indirect 为既有图自动补标（go mod why=不需包、main go.sum 已含，非新栈）；canonical 未提前改；收口复跑为 T020 前最后一步（本 commit 后 HEAD 冻结）。**

## Dependencies & Completion Order

- T001/T002（红 seam）→ T003（PRE-REVIEW 送审物=本包文档+红态）→ T004（human 批准）→ Phase 2（T004b 契约切片先行）→ T005–T015，故事序 US1→US2 可并行文件不同者 [P]，US3 依赖 T007 完成旧键路径替换面）→ T016/T017 → T018 → T019 → T020 → T021。
- 红测试必须先于对应实现观察红态（AGENTS §4；证据留存红态输出）。
- 单写会话驻留本分支至合门；环境纪律违例（新起容器/共享 FLUSHALL）=立即停手上报。

## 完成定义

Release record + SPEC-0007 §9 三行关闭 + AI-SS 族并入 canonical + 双独立审查无未关闭 blocker + 真 Redis seam ×2/race/量化出口证据齐备 + state-keys 清单与实现零漂移。任一缺失即为未完成。
