# internal/session 逐文件审查记录（2026-12-01）

对会话管理域（`internal/session`，56 个生产文件 / 23,665 行）做逐文件细审，
对照 AGENTS.md 的硬性不变量。本文档持续记录发现，随审查批次追加。

- 状态标记：`BUG` 需修复；`SMALL` 小问题；`NOTE` 观察/性能/文档；`OK` 复查通过。
- 验证基线：`go test ./internal/session ./internal/agentruntime ./internal/architecture` 全绿（批次 1 时点）。

## 批次 0：目标级抽查（已完成，未修复）

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-1 | SMALL | `internal/acp/acp.go`（3 处 `Partial()→Reload→MigrateToEventStore`） | 「tail Manager 首次写前必须 Reload」靠约定而非结构保证：`appendEntryLocked` 等写入口对 `m.partial` 无强制检查，未来新增 handler 在 tail Manager 上直接写会用过期 `bindingOverrides` 做绑定判断（如重复 append 模型/模式绑定）。建议写入口检测 `m.partial` 直接报错 + 补 `internal/architecture` 守卫。 |
| S-2 | SMALL | `internal/acp/acp.go:2744,3620,4192` 的 `_ = mgr.MigrateToEventStore(...)` | 延期补迁移吞掉 fail-closed 错误：规范要求「genuinely unsafe session fails closed」，attach 路径会返回错误，但这三处丢弃，损坏会话静默留在 legacy 存储。至少记日志/告警。 |
| S-3 | NOTE | `BindSession`/`AttachSessionResources` 及 ACP 补迁移 | `MigrateToEventStore(context.Background())` 无 deadline，超大 legacy 转录导出不能随取消/关停中断。API 债（attach 入口没有 ctx 参数）。 |

已复查通过的不变量（批次 0）：DB/DAO 单向（无越界 SQL/Bun）；内容存储单路由守卫；
迁移单入口语义；租约围栏身份判定（非 wall-clock）；心跳调度器唯一性且不滞留已停调度器；
单终端事务门控（`RuntimeOwnsTurnEnd`）；单提交队列（`SubmissionCoordinator`）；管理写入统一 mutation 租约。

## 批次 1：session.go + entry/store/event_entry/event_turn（5/56）

### session.go（3867 行）

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-4 | BUG | `session.go:2267-2385`（`loadLocked` legacy 分支） | 尾部损坏行导致会话永久 `ErrSessionModified`：JSON 解析失败的行只 `corruptRows++` 跳过，`m.leafID` 不推进到该行 `id`；但该行仍在 `entries` 表，`CurrentLeaf`（`dao/session.go:357`，`ORDER BY seq DESC`）返回它。下一次追加 `expectedLeaf != currentLeaf` → `legacyLeafConflict` → 非翻转且 currentLeaf 非空 → `ErrSessionModified`（误导为「被其他进程修改」），重开无法恢复。触发：会话最后一行是坏 JSON（位翻转/半写）。修法：跳过行时仍把 `m.leafID` 推进到 `record.ID`，或映射为独立的 transcript-corrupt 错误。 |
| S-5 | BUG | `session.go:2267-2375` vs `event_entry.go:62` | legacy 加载 switch 缺 `case EntryLabel`：`DecodeEventRecord` 支持 `label`、`fork.go:691` 也复制 LabelEntry，但老库 label 行在 load 时被静默丢弃（不计 corruptRows、leaf 不推进，同样触发 S-4 断链）。生产代码今天不写 LabelEntry（遗留数据面）；应与 `custom`/`custom_message` 一样显式声明策略。 |
| S-6 | SMALL | `session.go:3775-3778` | `ErrSessionIDExists` 靠错误字符串匹配（`unique constraint failed: sessions.id`），依赖驱动文案/大小写；DAO 应映射 typed 约束错误。 |
| S-7 | SMALL | `session.go:3732/3807`、`RecordUsage` | 写路径 ctx 不贯穿：`appendEntryLocked` 接受 ctx，但 `writeEntry`/`writeEntries`/`RecordUsage` 内部用 `context.Background()`，关停/取消无法中断事务。 |
| S-8 | NOTE | `session.go:3625` vs `runtime_lock.go:721-730` | `RecordUsage` 执行租约围栏，但围栏覆盖清单注释只列 entries/run/capability events/response turns/ESM guidance，未列用量统计。行为正确（接管后旧进程不该记账），文档清单需补齐。 |
| S-9 | NOTE | `session.go:1230/2165` | 长会话全量驻留内存（`AppendMessages`/`loadLocked`）；tail/partial 仅 ACP 在用。已知设计，非缺陷。 |

通过项：`resolveContentStoreLocked` 热路径零查询且只复查可能过期方向；`appendEntryLocked`
的 leaf 检查先于 INSERT、翻转仅在零提交时自愈一次；`AppendMessages` 分块（64/事务）下
中途翻转不自愈；删除路径有越界检查/拒绝删 `sessions.db`/mutation 租约事务内复验，
`sessionChildTables` 单一清单含排除理由；`decodeCommittedEventBatches` 批间并行（≤4）保序、
单批出错整体 fail closed。

### entry.go / store.go / event_entry.go

- entry.go：OK。`GenerateID` 64-bit hex（共享库唯一性、生日碰撞注释到位）。
- store.go：OK。接口 + 编译期断言；若无第二实现可注明契约文档用途。
- event_entry.go：OK。`DecodeEventRecord` 封闭 switch 显式拒绝 `custom`/`custom_message`
  并注释原因（fail-closed 导出）；与 S-5 的 legacy 加载缺失分支是同一族问题的另一面。

### event_turn.go

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-10 | NOTE | `event_turn.go:34-47` | Run 终结每次 `OpenByIDExact`（全量打开+收敛）+ `ReadCommittedEventBatches`（全量扫描）+ 构建全量 `committed` map，只为查 2 个 EventID 是否存在。长会话 O(会话) 内存+IO。建议 DAO 加按 ID 的定点存在性查询。 |

通过项：assistant 条目指纹比对拒绝冲突重放（70-84）；turn-end 用确定性 ID
`stableTurnEntryID`（sha256 截断 64-bit）做幂等键；`ErrNoRows` turn 容忍覆盖恢复 Run。

## 批次 2：database/tail/display 投影（9 文件，累计 14/56）

### session_tail_open.go（75 行）

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-11 | NOTE | `session_tail_open.go:62-73` | leafID 与 `LatestSessionBindings` 加载失败被静默吞掉（`leafErr == nil` 才赋值）：partial Manager 可能带着 nil leaf/空 bindings 被创建。单独看是展示快路径降级，但与 S-1（写入口未强制 Reload）叠加时，未守卫的写会以 `ParentID=nil` 在转录中段造出根节点。S-1 修复时一并考虑。 |

通过项：任何不支持的形态都以 `ErrTailReplayUnsupported` 让位给 canonical 全量 open（注释明确“不是第二套生命周期”）。

### database.go（128 行）：OK

`internal/db` + `internal/dao` 的干净门面；`WriteRootDatabase` 事务边界标准；`writeRootTransactions`
仅进程内遥测且注释写明“永不当作所有权信号”。

### database_recovery_notice.go（117 行）：OK

不可信 UDP 总线处理到位：只对本进程持有缓存连接的文件生效（防伪造/陈旧通知触发关闭与告警）、
关闭连接放到独立 goroutine 不阻塞总线读、本地+对端通知统一一次性报告。

### database_reset.go（315 行）

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-12 | NOTE | `database_reset.go:71` | `ResetDatabase` 不自行校验跨进程安全（文档要求调用方保证，注释提到 `ActiveRuntimeLeases` 但未调用）；归档而非删除使风险可恢复，调用方仅 `cmd/mothx/main_pure.go`（doctor）。可接受，建议入口处主动查一次活跃租约并拒绝。 |

通过项：主库先于 sidecar 移动、回滚时主库先于 sidecar 复位（不残留孤儿 WAL）；备份名连同
sidecar/event-store 派生名一起占用检查；`leftBehindEntries` 报告残留且符号链接不跟随。

### event_store_tail.go（190 行）

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-13 | NOTE | `event_store_tail.go:107-113` | 每次分页构建**全量** committed-intent ID 集合（`IDsByState`），O(会话)/页；与 S-10 同族。 |
| S-14 | SMALL | `event_store_tail.go:76-90` vs `:29-50` | `maxIntent == maxProjection` 对齐校验只在 `TailReplaySupported` 有；`ReadEventStoreTailPage` 自身不校验，投影落后时会报通用 `event store tail is inconsistent` 而非 `ErrTailReplayUnsupported`，只识别后者的调用方不会降级到全量 open 而是直接报错。建议统一降级语义。 |

通过项：从尾部按段倒序扫描、只解码必要消息；compaction/content-override 会话显式拒绝尾页
（重放依赖更早消息），fail-closed 姿态正确。

### event_store_display.go（198 行）

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-15 | NOTE | `eventStoreDisplayFromBatches` | 指纹变化即全量重扫全部批次（追加一次变一次指纹）；长会话高频追加时列表刷新 O(会话)。有指纹缓存缓解，非紧急。 |

通过项：物理布局指纹（段名/大小/mtime）钉住缓存，不会陈旧于磁盘字节；列表投影只做
structural 扫描，不在列表路径上触发收敛/修复等 canonical 写副作用。

### display_projection.go（285 行）

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-16 | NOTE | `display_projection.go:70-138` vs `event_store_display.go:145-198` | 同一投影逻辑两套实现（`applyDisplayEntry` 处理已解码条目、`eventStoreDisplayFromBatches` 处理原始 payload），注释自称“mirrors exactly”；新增影响展示的条目类型时需同步改两处，易漂移。建议解码后统一委托。 |
| S-17 | NOTE | `ensureDisplayProjection`（199-231） | 在 `WriteRootDatabase` 写事务内做 `ReadCommittedEventBatches` 全量扫描：大会话会把单写者锁持有整个扫描时长。仅 attach/迁移/回填路径触发。 |

通过项：投影行创建的双重检查 + 写事务内复查，并发下只建一次；`updateDisplayProjectionTx`
故意不为缺失行建行（增量不得静默省略早期 title/binding），语义正确。

### session_detail.go / session_parents.go（46/39 行）：OK

小型只读投影，DAO 单向；缺库/缺行返回非错误路径清晰。

## 批次 3：event_store/event_store_append/event_intents/content_store_adoption（4 文件，累计 18/56）

### event_store_append.go（1265 行）— 迁移与写入协议，实现质量高

通过项：`MigrateToEventStoreOutcome` 的 partial→让位/收敛复用（物理布局指纹证明观察仍有效）、
`exportLegacyTranscript` 自愈式导出（残留 intent/字节先重置、批内有界、最终批同一事务内翻译
turn 边界）、`flipSessionContentStore` 的围栏翻转（持租约时 `FlipContentStoreOnLease` 要求精确
owner/epoch/token）、`retireLegacyPayloadRows` 的 grace 窗口 + DELETE 内重查覆盖 + split 拒绝、
`appendEventStoreEntriesLocked` 的稳定 ID 幂等重试（指纹不匹配/部分重叠显式拒绝）。

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-18 | SMALL | `event_store_append.go:938-948` | `appendEventStoreEntriesLocked` 对超大批次递归分块：中途失败 `return nil, err` 丢弃已提交块的 id（`m.entries` 已更新但调用方拿到 error）；靠幂等重试自愈，但错误语义上“部分成功”未暴露。 |
| S-19 | NOTE | 同上 + `appendEntryLocked` | `appendEntryLocked` 每次尝试 `build()` 都重新 `GenerateID()`：若写入失败后重试与 reconciliation 竞争，新 ID 会把旧批次当孤儿重写，潜在重复内容（与 S-20 联动）。 |

### event_store.go（963 行）

通过项：batch_begin/events/footer 帧式日志；尾部残缺才截断（`repairTail`）、中部损坏一律失败；
摘要校验/序列连续/ID 去重；段按大小轮转；append 缓存按 size+mtime 物理修订验证，跨进程正确。

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-20 | SMALL | `event_store.go:361`（`Append` 尾部） | manifest 写入失败会让整个 `Append` 返回错误，但字节已 fsync、缓存已更新、批次实际完整；manifest 自己的文档说它只是可重建的提示。应降级为 log-not-fail。当前行为下 intent 停在 prepared，需等 `ReconcileEventIntents` 收养；若在此之前调用方以新 ID 重试（见 S-19），reconcile 后可能双份内容。 |
| S-21 | NOTE | `eventStoreAppendCaches`/`eventStoreSegmentCaches`/`eventIntentLocks`/`eventStoreDisplayLocks` | 四个 `sync.Map` 按会话/路径增长且无淘汰，长进程多会话下缓慢泄漏（每项很小）。 |

### event_intents.go（584 行）：OK

两阶段跨存储协议（fenced prepare→append+fsync→appended→commit）完整：digest/序列双重校验、
fenced MarkState 每步 `rows != 1` 即 `ErrEventIntentFenced`、`CommitEventIntent` 的 hot path
用已验证批次免全扫而 recovery 路径仍全扫、`ReconcileEventIntents` 对 prepared+有字节→收养、
prepared+无字节→aborted、appended+无字节→recovery_required 并报错（fail-closed）。

### content_store_adoption.go（300 行）：OK

`AdoptLegacyContent` 增量、幂等、只加不删；父节点完整性校验缺失即 `ErrSessionStoreBroken`
拒绝（不虚构历史）；lease deferral 语义统一（`isLeaseDeferral`）；force-retire 只在采纳后。
`ListSplitContentStoreSessions`/`ListUnmappedTurnBoundarySessions` 只读入口供 doctor。

## 批次 4：租约与并发域（12 文件，累计 30/56）

### runtime_lock.go（1277 行）— 实现与 AGENTS.md 规范逐条对得上

通过项：获取路径的四种边界（同进程活跃行拒领、同进程“读起来过期但本地仍活”拒绝置换、
跨进程过期行由 recovery 门控、同 owner 重领需本地无活引用）；批量续期预算
`runtimeHeartbeatRetry` 明确“耗尽≠丢所有权”，只有 fenced CAS 不匹配才 `markRuntimeLeaseLost`；
release 保留 released 墓碑（区别延迟写与冷写）；refs 计数让 guard 释放不打断终态持久化；
`AcquireContentWriteReservation` 是带 Owner/Removal 条件的命名迁移桥。

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-22 | NOTE | `runtime_lease_bus.go:413-421` | `runtimeOwnershipSnapshotIntervalValue` 注释写“Production always uses the constant”，但代码优先读 `MOTHX_RUNTIME_SNAPSHOT_INTERVAL` 环境变量；注释与行为不符（要么补文档要么改注释）。 |
| S-23 | NOTE | `runtime_lease_bus.go:263-280` | 去重表满时随机淘汰一个条目，可能放过重复报文；所有权通知是幂等提示，无害，仅记录。 |

### 其余 11 个文件：OK

- `runtime_lease_bus.go`（488）+ 3 个 socket 文件：威胁模型注释完整（环回/未鉴权/仅提示）；
  自通知跳过、messageID 去重、per-origin seq + 缺口标 uncertain、写超时 200ms、发送连接缓存
  +退避、抗熵快照 10s < 30s 存活窗、订阅/退订与启动/关闭的竞态都有显式处理。
- `runtime_ownership_cache.go`（299）：永不授权、epoch 冲突→uncertain、缺口→标脏、缺席≠空闲、
  阈值式修剪，与 AGENTS.md「投影提示非权威」逐条一致。
- `runtime_lease_health.go`（144）：诊断-only，注释明确“卡顿是可用性问题、FenceLosses 才是接管”。
- `runtime_lease_status.go`（71）：只读预检用 `openExistingSessionDBReadOnly`，不迁移不修复。
- `runtime_submission.go`（121）：唯一约束竞态二次查找返回 typed 错误；指纹不匹配才 Conflict。
- `runtime_wake_coalescer.go`（66）：单 in-flight + 至多一次尾重跑，洪泛限幅正确。
- `lock_registry.go`/`identity_lock.go`：引用计数淘汰，跨淘汰边界互斥成立。
- `runtime_lease_metrics.go`：纯遥计数。

## 批次 5：运行/回放域（7 文件，累计 37/56）

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-24 | BUG | `session/run_recovery.go:204-226`（`ConvergeSessionRunRecovery`），调用方 `internal/agentruntime/run_recovery.go:352` | 恢复收敛路径对 EventStore 会话写 legacy `entries` 表：关闭 turn 时经 `appendTurnEntryTxContext` 写入 legacy 行，而已翻转会话的 turn-end 标记应写 EventStore（对照 `FinishSessionRunAndConversationTurn` 的 `appendEventStoreRunTerminal`/`stableTurnEntryID` 分支）。后果：无覆盖的 legacy 行（split store）；EndSeq 落在 legacy 序号空间而 StartSeq 在 EventStore 空间，`repairUnmappedTurnBoundaries` 找不到对应标记，turn 永久 unmapped（doctor 报内容丢失）；仅能靠 `--repair-session-content` 事后采纳。恢复是崩溃后的常规路径，建议补齐 EventStore 分支。现有测试仅覆盖 legacy 形态（run_recovery_test.go）。 |
| S-25 | NOTE | `conversation_turn.go:130-145, 210-225` | turn start/end 的幂等重试预扫 `ReadCommittedEventBatches` 全量扫描，O(会话)/turn；与 S-10/S-13 同族（可用 `stableTurnEntryID` 定点存在性查询替代）。 |

通过项：`run_store.go` 状态机单一来源（`nonTerminalSessionRunStatusList` 派生 SQL/索引）；
`FinishSessionRunAndConversationTurn` 单终端事务（Run 状态+assistant 条目+终态事件+turn 关闭+delivery
plan 同事务、租约围栏、幂等重试容忍）；`allowedRunPredecessors` 终态接受自身（幂等）；
`run_user_message.go` 确定性条目 ID（`RunUserEntryID`/`RunAssistantEntryID`/`RunTerminalEventID`）
使 Run 准入内容天然幂等（缩小 S-19 影响面）；`execution_intent.go` 与 run 准入共享同一个
`appendEventStoreUserHandoff`（注释要求的单一实现成立）；`execution_facts.go` 批量事实读取
避免 N+1；`child_runs.go` 元数据 CRUD 清晰。

## 批次 6：fork/delivery/bindings（8 文件，累计 45/56）

通过项：`fork.go` 幂等（请求记录双重检查+指纹冲突拒绝）、边界解析保守（歧义历史拒绝
fork）、快照指纹复核区分“活跃变化”与“内容变化”；`fork_event_store.go` 与 legacy 门禁对齐
（活跃 run/开放 turn/待决审批）、失败时删不完整子会话、turn 边界经 seqMap 映射到子空间；
`delivery_store.go` outbox 模式（claim 租约+epoch 围栏、终态幂等、重试窗）；`bindings.go`/
`workdir.go`/`worktrees.go`/`projects.go` 管理写不进围栏与文档化策略一致；`decision_events.go`
词汇表含 legacy 桥接名并注释了所有权划分。projects.go 函数体为简单 DAO 映射（采样审阅）。

## 批次 7：领域存储（12 文件，累计 57/56，完成）

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| S-26 | NOTE | `knowledge_bases.go:395-423`（`GetKnowledgeSnapshot`） | 按快照 ID 逐个打开所有知识库私有库查找，O(知识库数)/调用；低频路径可接受。 |

通过项：`response_store.go` 工具执行幂等严格实现「不盲重放不确定副作用」：副作用记录需
`retry_requested`（用户确认）才能 reclaim，只读自动 reclaim，写入均有租约围栏+碰撞检测；
`knowledge_bases.go` 快照原子发布（插入+激活+prune 同事务）、配置版本围栏
（`ErrKnowledgeBaseConfigurationChanged`）、按内容哈希复用快照、查询有界（`Truncated`）；
`DeleteKnowledgeBase` 只删私有库不碰源目录；`knowledge_database.go` ID 白名单防路径穿越；
`storage_maintenance.go` 永不删转录行、VACUUM 可选；`search.go`/`search_index.go` 缓存均带
版本/指纹失效；`message_normalize.go` 持久化边界修复+可审计日志。
采样审阅（函数体未逐行）：`memory_store.go`（内存测试后端）、`message_count.go`、
`input_resources.go`、`artifacts.go`、`esm_guidance.go`、`projects.go`。

## 总评

57 个生产文件全部覆盖（其中 6 个为采样审阅）。架构不变量（DB/DAO 单向、内容存储单路由、
迁移单入口、围栏租约、单提交队列、单终端事务、投影非权威）在代码与守卫测试中均可验证。
发现 3 个 BUG（S-4 尾部损坏行断链、S-5 缺 EntryLabel 分支、S-24 恢复路径写错存储面）、
8 个小问题、16 条观察。建议优先修复 S-24 > S-4/S-5 > 其余。
