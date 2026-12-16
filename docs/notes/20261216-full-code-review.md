## 全仓代码审查（2026-12-16）

- 审查对象：HEAD `b1c407e1`，工作区干净；只读审查，审查阶段未修改代码
- 基线：`go vet ./...`、native `go vet`、`go test ./internal/{session,agentruntime,acp,serve/...,provider/...,tools/...,config/...}`、`go test ./internal/architecture/...`、`ui npm test`（305/305）均通过；`gofmt -l` 仅 `internal/config/allow.go` 未格式化；本机 staticcheck 过旧无法运行
- 状态标记：`[ ]` 待修，`[~]` 修复中，`[x]` 已修复并验证

### P0 安全

- [x] S1 项目级 `.mothx/mcp.json` 自动启动任意 stdio 进程并继承完整宿主环境
  - `internal/mcp/config.go:15-37`、`internal/config/mcp.go:43-44,160-162`、`internal/mcp/mcp.go:556-610,642-674`、`internal/agentruntime/registry.go:161-177`
  - 修复：项目级 MCP 默认需显式信任/批准；stdio server 环境改为最小白名单（仅显式 env，不默认继承 os.Environ 的敏感变量）；保留系统必需变量白名单。
- [x] S2 符号链接逃逸读取宿主文件
  - `internal/skills/skills.go:442-504,590-606`、`internal/contextfiles/contextfiles.go:70-147`、`internal/expert/bundle.go:60-62,282-314`、`internal/tools/grep.go:326-413`
  - 修复：统一 root 包含 + `EvalSymlinks`/`Lstat` 校验，拒绝越界 symlink；grep 遍历跳过 symlink 文件/目录。
- [x] S3 Serve 默认无 Host/Origin 校验与认证，可被 DNS rebinding/CSRF 驱动 yolo Agent
  - `internal/serve/openaiapi/server.go:459-481`、`auth.go:26-45`、`config.go:81-91`、`handler_chat.go:33-61`
  - 修复：校验 Host 仅允许本机/配置 host；拒绝带外部 Origin/Referer 的请求；状态变更接口强制 JSON Content-Type。
- [x] S4 Serve 管理接口与 ACP MCP 管理接口明文返回凭据
  - `internal/serve/run.go:1153-1156,2790-2796,2825`、`internal/serve/mcp_api.go:24-38`、`internal/serve/config_mapping.go:265-370`、`internal/acp/manage.go:1383-1424`
  - 修复：统一脱敏投影（掩码/configured 标志），密钥 write-only，保留写入语义；与 ACP settings 掩码语义一致。
- [x] S5 Provider 探测接口 SSRF
  - `internal/serve/openaiapi/handler_provider_tools.go:29-114`、`server.go:630-631`
  - 修复：限制探测 URL scheme/host，拒绝 loopback/私网/link-local/云元数据地址（本地显式白名单除外），禁用或逐跳校验重定向。
- [x] S6 安装/发布脚本破坏性删除与命令注入
  - `packaging/windows/self-extract/uninstall.bat.tmpl:4,14,55`、`install.bat.tmpl:5-15`、`install.sh:5,97-99`、`scripts/sync-npm-version.sh:31-77`、`scripts/build-npm-packages.sh:203-222`
  - 修复：校验 `--target`/`MOTHX_NODE_HOME` 为安全安装目录；避免可预测临时脚本；用 argv/env 向 node 传值；补充 Node 下载校验（如可用）。
- [x] S7 高危 bash 硬拦截仅渠道强制模式生效
  - `internal/agentruntime/tool_policy.go:25-39`、`policy.go:70-97`、`internal/agent/agent_approval.go:42-44`、`internal/cron/scheduler.go:414-432`
  - 修复：硬高危拦截对所有无人值守/强制 source 生效，与交互审批解耦。
- [x] S8 SkillHub/图像生成令牌外泄
  - `internal/skillhub/factory.go:90-105`、`internal/tools/image_generation.go:161-210`
  - 修复：仅对同源发送 Authorization，拒绝跨源重定向；强制 HTTPS（loopback 例外）；限制响应体与参数上限。

### P0 运行时正确性

- [x] R1 lease watcher 旧代信号误杀新 Run
  - `internal/agentruntime/execution.go:218-245`、`execution_persistence.go:831-845`、`internal/session/runtime_lock.go:604-609`
  - 修复：watcher 捕获被监视 runID/generation，锁内校验一致后才处理；区分主动释放与 fenced 丢失。
- [x] R2 DecisionService ClearRun/Resolve 并发破坏 first-response-wins
  - `internal/agentruntime/decision.go:236-349`
  - 修复：清理路径尊重 `resolving`；提交前锁内复核 pending；禁止重复 resolver。
- [x] R3 流失败固定重试 2 次终止 Run（违反 §4.5）
  - `internal/agent/agent.go:1625-1626,1951-1955`、`agent_context.go:1262-1271`、`agent_test.go:3790-3837`
  - 修复：移除固定小上限，持续退避恢复直到显式取消/丢锁/不可恢复错误；同步测试。
- [x] R4 RuntimeOwnsTurnEnd + follow-up 丢失中间 assistant 持久化
  - `internal/agent/agent.go:2090-2117,2468-2490`、`agentruntime/execution_observation.go:104-113`
  - 修复：follow-up 继续前提交本轮 assistant entry，或多段原子提交。
- [x] R5 Cron Stop 阻塞 24h、RunNow/WaitGroup 竞态、FinishDurable 失败被吞
  - `internal/cron/scheduler.go:211-231,455,468-492,580-641`
  - 修复：Stop 有界等待；RunNow 持生命周期锁/检查 running；使用 FinishDurableWithRetry 并反映失败。
- [x] R6 SSE/Broker 溢出忙等 + 客户端断开不取消 Run
  - `internal/serve/openaiapi/handler_chat.go:470-528,959+`、`event_broker.go:139-149`、`streaming.go:43-56,202-207`
  - 修复：关闭 channel 后停止空转；监听 r.Context().Done()；传播写错误。
- [x] R7 WebSocket 回放 200 条截断与 boundary 竞态
  - `internal/serve/openaiapi/websocket.go:108-143,210-254`
  - 修复：分页回放或返回 truncated/nextCursor；以实际回放最大 seq 为过滤下界。

### P1 数据一致性/持久化

- [x] D1 resolveEntryWriteTarget 打开/关闭 DB 文件剥离 POSIX 锁
  - `internal/session/session.go:3577-3588`、`internal/db/driver_features.go:27-35`
- [x] D2 配置读改写无锁 + Serve 全量 PUT 覆盖与应用失败不回滚
  - `internal/config/settings.go:1747-1782,1938-1995`、`internal/serve/run.go:2797-2825`、`internal/acp/manage.go:658-817`
- [x] D3 doctor 只读检查走 OpenRootDB 触发迁移/重建
  - `internal/doctor/doctor.go:437-525`、`internal/session/content_store_adoption.go:227-272`
- [x] D4 删除会话漏删 session_child_runs；EventStore 清理失败不可重试
  - `internal/session/session.go:2438-2487,2582-2590`、`schema.go:512`
- [x] D5 配置/状态文件非原子写入与固定临时文件
  - `internal/config/allow.go:304-364`、`env.go:150-154`、`settings.go:1609-1627`、`internal/serve/config.go:160-173`、`internal/a2a/config.go:69-78`
- [x] D6 Schema 前进兼容缺失、migration 22 非幂等、requiredSchema 忽略 rows.Err、失败重建空库
  - `internal/session/migrations.go:16,559-571,1219-1253`、`schema.go:574-609`、`internal/db/db.go:258-290`
- [x] D7 EventStore.Append manifest fsync 失败状态不自洽
  - `internal/session/event_store.go:334-361,252-254`、`event_intents.go:208-216`
- [x] D8 知识库 legacy 迁移无跨进程锁与旧表残留
  - `internal/session/knowledge_bases.go:1029-1155`、`internal/dao/knowledge_bases.go:225-238`
- [x] D9 知识库后台索引 goroutine 无法取消
  - `internal/agentruntime/knowledge_index_job.go:140-177`、`knowledgebase.go:147-291`
- [x] D10 SessionRuntime Shutdown/Close 双重释放 SubmissionCoordinator
  - `internal/agentruntime/session_runtime.go:241-302`、`submission_coordinator.go:334-355`
- [x] D11 BeforeToolExecute 阻止后 ToolExecutionRecord 卡在 running
  - `internal/agent/agent.go:2949-2997`
- [x] D12 ownership cache originSeq/uncertain 无界增长
  - `internal/session/runtime_ownership_cache.go:70-75,121-137,269-290`
- [x] D13 ArtifactCollector Register/Close 竞态孤儿 artifact
  - `internal/agentruntime/artifact.go:129-207`

### P1 API/协议/客户端

- [x] A1 ACP manage/mcp/set 读循环内同步重载
  - `internal/acp/manage.go:1510-1740`、`internal/acp/acp.go:1553-1590`
- [x] A2 macOS Seatbelt 只读路径与 ~/.mothx 被授予读写
  - `internal/sandbox/mac.go:161-206`
- [~] A3 HTTP 请求体与轨迹导出无上限
  - `internal/serve/openaiapi/handler_run_submit.go:284-286`、`internal/serve/run.go:1156-1161,2797-2801,2860-2866`、`cron.go:107-110,179-181`、`run_api.go:199-200`、`responses_run_api.go:164`、`handler_session_trajectory.go:87,214-225`
- [x] A4 files/git 草稿 path 绕过 allowedWorkDirs
  - `internal/serve/workspace_target.go:25-48`、`internal/serve/files_api.go:35-69`、`git_changes.go:56-78`
- [x] A5 HTTP WriteTimeout/ReadTimeout 未对 SSE/WS 放宽；CORS 被 Auth 包裹导致预检 401
  - `internal/serve/openaiapi/server.go:459-481`、`auth.go:26-45`
- [x] A6 Native 退出依赖延时 goroutine 强杀 ACP，可能孤儿
  - `native/internal/acp/client.go:476-533`、`desktop/run.go:93-95`、`desktop/app.go:447-452`
- [x] A7 Native 忽略 $/cancel_request 导致决策卡片永久待决
  - `native/internal/desktop/app_incoming.go:54-55`
- [x] A8 Native 协议版本不兼容未触发回滚
  - `native/internal/desktop/app_connection.go:327-337`
- [x] A9 Native 新建会话失败可能丢草稿/附件
  - `native/internal/desktop/app_composer.go:89-105,251-286`、`app_session_flow.go:195-219`
- [x] A10 ACP provider discover 错误未脱敏
  - `internal/acp/manage.go:1125-1157`
- [x] A11 MCP 子进程组未回收、分页累计无上限、取消通知缺失
  - `internal/mcp/mcp.go:72-74,570-610,861-981,999-1083,1437-1457`、`internal/mcp/server.go:77-103`
- [~] A12 Provider 重试策略过宽/无 jitter/不读 Retry-After
  - `internal/provider/retry.go:34-49,152-161`
- [x] A13 SSE 解析兼容性与长度限制
  - `internal/provider/openai/provider.go:821-873`、`anthropic/provider.go:780-831`、`google/provider.go:624-663`、`openai/responses_codec.go:67-115`
- [x] A14 Cron 表达式 DOM+DOW 同时限制时忽略月份
  - `internal/cron/schedule.go:118-129`
- [x] A15 Worktree 跨进程锁回收竞态
  - `internal/worktree/lock.go:43-100`

### P2 低优先级/工程卫生

- [x] L1 `RunInTx` commit 失败不 rollback（`internal/db/busy.go:235-251`）
- [x] L2 DAO 动态标识符与 LIKE 前缀未转义（`internal/dao/run.go:208-210`、`internal/dao/session.go:274-377,554-557`）
- [x] L3 `gofmt`：`internal/config/allow.go:261`
- [x] L4 遗留 `[diag-submit]` 日志（`internal/serve/openaiapi/handler_run_submit.go:261`）
- [x] L5 渠道日志打印用户消息全文（`internal/serve/channels/dispatcher.go:1125`）
- [x] L6 ACP `truncateTitle` 按字节截断 UTF-8（`internal/acp/acp.go:6693-6701`）
- [x] L7 stats pageSize 无上限/独立 stats server 无鉴权（`internal/serve/run.go:1105-1110`、`internal/stats/server.go:190-193`）
- [x] L8 Docker runtime 以 root 运行
- [~] L9 测试缺口：Cron/Decision/lease/session delete 等并发与完整性回归；`TestStreamFailureRetriesThenErrors` 固化违规行为


---

### 修复记录（2026-12-16）

- [x] S1：新增 `internal/config/mcp_trust.go`（项目级 `.mothx/mcp.json` 内容摘要批准账本，管理保存自动批准，文件变更失效）；`LoadConfiguredServers` 默认跳过未批准项目配置；stdio 子进程环境改为最小白名单（仅继承 PATH/HOME/TEMP 等非敏感变量，显式 env 追加）。
- [x] S2：新增 `util.ReadFileWithin`；skills/contextfiles/expert/grep 统一 symlink 围栏；补充 symlink 逃逸回归测试。
- [x] S3：新增 `RequestGuardMiddleware`（loopback Host 校验、Origin/Referer + WebSocket 校验、状态变更 JSON Content-Type 校验）；CORS 移到 Auth 外层。
- [x] S4：新增 `config.MaskSecret`/`MaskedSettingsForAPI`/`MergeMaskedSettingsSecrets` 与 Serve/ACP 配置、MCP env/headers 掩码与写回保留；GET 不再返回明文凭据；补充往返测试。
- [x] S5：新增 `provider.ValidateProbeEndpoint` + 拨号/重定向守卫，阻断云元数据/link-local 地址；Probe 端点与 ACP discover 启用。
- [x] S6：Windows uninstall 改为 PowerShell 内校验目标（必须像 MothX 安装目录、拒绝 root/用户目录）并通过环境变量安全清理；install.bat 改用 GUID 临时名；install.sh 限制 `MOTHX_NODE_HOME` 在 `$HOME/.mothx` 下并校验 Node 压缩包 SHA-256；npm 脚本改用 env/argv 传值并通过 semver 校验。
- [x] S7：`RequiresHardCommandGuard` 覆盖渠道/Cron/CLI/未知来源；AgentFactory 对子代理/辅助角色/子运行统一安装硬拦截；补充来源测试。
- [x] S8：SkillHub tokenTransport 仅对配置 origin 的 HTTPS（或 loopback）附加 Bearer，跨域重定向不带凭据；image_generation 下载限制同源并校验重定向、响应体限长、n 取 1-4。
- [x] R1：`watchLeaseLost` 捕获 runID/done 身份并在 `transitionMu` 内复核后取消/回收；旧租约信号不再杀新 Run；回归测试。
- [x] R2：DecisionService 清理/丢弃路径尊重 `resolving`，提交后复核 pending，避免重复 resolver / 覆盖终态；并发回归测试。
- [x] R3：`maxStreamFailureRetries` 改为 0（持续恢复直到取消/丢锁/不可恢复错误）；更新测试并新增持续重试与取消测试。
- [x] R4：RuntimeOwnsTurnEnd + follow-up 时先持久化中间 assistant entry 并清空 lastAssistant 暂存；回归测试。
- [x] R5：Cron `Stop` 只等待 loop、移除 `jobWG` 避免 Add/Wait 竞态；`RunNow` 不再等待；`FinishDurableWithRetry` 失败反映到作业状态；admission 早退也 completeJob；schedule 混合 DOM/DOW 月份约束修正。
- [x] R6：Broker 关闭后置 nil 停止自旋；SSE/非流式执行传入请求上下文；`RunExecutor` 等待事件时响应 ctx；SSEWriter 记录写错误；客户端断开可取消并释放。
- [x] R7：WebSocket 回放按 500 分页读取全部三类事件；EventBroker 新增原子 `SubscribeWithResyncAndSeq` 消除 boundary 竞态；补充 510 条回放分页测试。
- [x] D1：移除 `resolveEntryWriteTarget` 的 open/close 探测，改为文件权限位检查；保留只读 DB 错误行为。
- [x] D2：配置写入统一进程内互斥 + 同目录 0600 临时文件原子替换，并新增跨进程 flock/LockFileEx 文件锁（`config/file_lock_unix.go`、`file_lock_windows.go`，锁文件放临时目录按路径哈希）；Serve `/api/settings` PUT 改为按请求出现的顶层键做稀疏 patch，保留未知字段与未修改设置，限制 4MiB，失败回滚；补充稀疏 PUT 回归测试。
- [x] D3：`ListSplitContentStoreSessions` / `ListUnmappedTurnBoundarySessions` 改用只读 standalone 连接。
- [x] D4：`session_child_runs` 加入删除表清单并补充完整性测试；session 已不存在时重试清理 EventStore 再删 handle。
- [x] D5：新增 `config.WritePrivateFileAtomic` 并用于 settings/allow/env/serve/a2a 配置；env 去除固定 `.tmp`，ensureConfigExists 使用 O_EXCL；allow 损坏 JSON 不再静默覆盖。
- [x] D6：新增 schema 前进兼容拒绝（`errSchemaFromFuture`，不触发重建）、migration 22 幂等化、requiredSchema 检查 `rows.Err`；新增 `isSchemaMigrationIncompatibility`，仅 no such table/column、duplicate column、already exists、has no column named 等 schema 形状错误触发兼容重建，I/O/锁/取消等错误原样返回；补充分类测试。
- [x] D7：manifest 写入失败改为可重建提示不再使 Append 失败（保留新 segment 到 manifest 布局），避免 intent 卡 prepared/重复 batch 假象。
- [x] D8：DeleteBase 显式级联清理全部 knowledge_* 子表并删除 snapshot/FTS（不再依赖 sessions.db 外键）；legacy 迁移增加进程内互斥与跨进程 flock/LockFileEx 锁（`.knowledge-migration.lock`）。
- [x] D9：`KnowledgeBaseService.Close` 增加生命周期 ctx、取消并等待后台 job、禁止关闭后 follow-up；Serve/ACP 关闭路径接入。
- [x] D10：Shutdown 仅释放自己清空的那次 SubmissionCoordinator；`releaseSubmissionCoordinator` 校验 `entries[key] == c` 再删除。
- [x] D11：BeforeToolExecute 阻止调用时将已 claim 记录更新为 interrupted + 原因 + 完成时间。
- [x] D12：ownership cache 增加 originSeen + 上限淘汰（1024）并定期清理；补充有界测试。
- [x] D13：ArtifactCollector.Register 全程持锁避免 Close 竞态；SetStatus 失败时删除 attachment 行和私有文件（新增 DAO Delete / discardArtifact）。
- [x] A1：`manage/mcp/set` 改为后台异步重载，每 session 15s 超时，响应立即返回（不再携带同步 reloadedSessions）。
- [x] A2：macOS Seatbelt 分离只读/读写路径，移除 `~/.mothx`，`AllowedRead`/`ReadOnlyPaths` 仅授予读。
- [~] A3：主要 JSON/配置/提交请求体已加 MaxBytesReader/LimitReader（run submit 16MiB、settings 4MiB、其余 1MiB 等）；轨迹 Get 改为按 sum 常数 limit+1 的窗口查询（消息/run 事件/capability 事件分页 + highWater SQL 查询），补充分页测试。EventStore 后端消息窗口仍复用现有读取路径，单会话历史极大时仍会重放该会话事件日志。
- [x] A4：files/git 的 draft `path` 目标校验 `allowedWorkDirs`（API/security 两套配置），session 目标保持 canonical。
- [x] A5：CORS 置于认证外层修复预检 401；SSE/WebSocket 显式清除继承 HTTP 写/读 deadline。
- [x] A6：Native ACP Client 新增 `Shutdown(timeout)` 同步等待子进程退出/超时强杀并 Wait；app.shutdown 使用；Linux 增加 Pdeathsig。
- [x] A7：Native 处理 `$/cancel_request`，将匹配 requestId 的可见与缓存 session decision 卡片置为已取消并禁用。
- [x] A8：Native 协议版本不兼容时若存在待决二进制回滚则立即触发回滚（不自动重试当前不兼容二进制）。
- [x] A9：creatingSession 期间禁止 `selectSession`，避免新建失败时草稿/附件丢失。
- [x] A10：ACP provider discovery 失败消息对传入 APIKey/解析后的密钥/已配置密钥脱敏。
- [x] A11：MCP stdio 子进程 Unix 独立进程组并整组终止（Cancel/Close）；列表分页累计字节/条目上限与重复 cursor 检测；客户端发送 `notifications/cancelled`；stdio 服务端读循环异步执行 `tools/call` 并支持取消。
- [~] A12：新增 `RetryDelayWithJitter`（大退避 ±20% jitter，小延迟保持不变）与 `RetryAfterDelay`（seconds/HTTP-date，上限 1 分钟）并接入三条 provider 重试路径；补充测试。4xx 可重试范围按现有测试/产品约定保持不变。
- [x] A13：SSE `data:` 支持无空格形式；新增 `SSEDataReader` 支持多行 data 聚合、兼容 gateway 单行一事件、16MiB 单行上限与非法 JSON 返回错误；Responses 解码改用 `ReadLineWithin` 限制单行；补充单元测试。
- [x] A14：cron DOM+DOW 同时限制时 OR 分支补上月份匹配；回归测试。
- [x] A15：worktree 锁增加随机 token、owned() 校验后心跳/释放，回收使用原子 rename 到唯一名称避免误删新锁。
- [x] L1：RunInTx 仅 Commit 成功后置 done，Commit 失败显式 Rollback。
- [x] L2：RunDAO.UpdateJSON 列名白名单；PrefixIDs 转义 LIKE 元字符并 ESCAPE。
- [x] L3：gofmt 全仓通过（修复 `internal/config/allow.go`）。
- [x] L4：移除 `[diag-submit]` 高频日志。
- [x] L5：渠道入口日志不再打印用户消息正文，仅记录长度。
- [x] L6：ACP `truncateTitle` 改为按 rune 截断。
- [x] L7：stats `pageSize` 在 DB/HTTP/独立 server 统一限制 <= 200。
- [x] L8：Docker 所有 runtime stage 改为非 root 用户 `mothx` 并 chown `/workspace`。
- [~] L9：已补 MCP 信任、symlink、凭据掩码、SSE 守卫、决策并发、lease watcher、WS 分页、cron 调度/Stop、session 删除完整性、native cancel 等回归测试；race 全量并发测试待补。
