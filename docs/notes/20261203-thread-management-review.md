# goroutine / 线程生命周期管理审查（2026-12-03）

- 日期：2026-12-03
- 范围：`internal/` 与 `native/` 生产代码中的全部 `go func` / 后台循环 / WaitGroup / ticker / 生命周期收口
- 方式：逐处核对「谁启动、谁取消、谁等待、失败/超时后谁清理」，并对照 AGENTS.md 的
  「避免无界 goroutine」「长任务连续性」「单 owner」不变量
- 验证基线：`go vet ./internal/agent ./internal/agentruntime ./internal/serve/openaiapi ./internal/session ./internal/acp ./internal/serve/channels` 通过（无输出）
- 状态标记：`BUG` 需修复；`SMALL` 小问题；`NOTE` 观察/建议

## 总览

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| T-1 | BUG | `internal/agent/bridge.go:459-465`、`:762-770` | abort 桥接 goroutine 在正常完成后永久驻留；公开 SDK provider 路径每次模型调用泄漏一个 |
| T-2 | BUG/SMALL | `internal/serve/openaiapi/session_mgr.go:594-610`、`:690-699` | `poolTaskContext` 的 cancel 从未调用，每个 `GoCtx` 任务常驻一个等待 goroutine 直到进程 shutdown |
| T-3 | SMALL | `internal/serve/openaiapi/websocket.go:105-111` | 每次 subscribe/重订阅新增一个 resync watcher，普通 unsubscribe 不关闭它，直到 WebSocket 断开 |
| T-4 | SMALL | `internal/session/database_recovery_notice.go:67-75` | 未认证 UDP rebuild 通知在 `IsCached` 检查之前就 `go`，可被伪造/风暴放大成无界 goroutine |
| T-5 | SMALL | `internal/acp/acp.go:1513-1526` | `manageAsyncMethods` 每个请求直接起 goroutine，无并发上限 |
| T-6 | SMALL | `internal/cron/scheduler.go:239-254`、`:572-577` | 到期任务每个都起 goroutine（并且是完整 Agent Run），没有 scheduler 级并发上限 |
| T-7 | NOTE | `internal/agentruntime/knowledge_index_job.go:165-176` | 索引任务使用 `context.Background()`，无 service 级取消/等待/关闭 owner，可越过调用方和服务生命周期 |
| T-8 | NOTE | `internal/serve/hooks/hooks.go:120-124`；`internal/serve/openaiapi/handler_chat.go:487`、`:965`；`internal/serve/openaiapi/run_executor.go:89-92` | 若干 fire-and-forget / 排空 goroutine 无跟踪，依赖被调用方自行结束 |
| T-9 | NOTE | `native/internal/desktop/app_session_catalog.go:58` + `task_tree.go:342` | 每次会话刷新派生一次项目刷新 goroutine；有 seq 丢弃但无 in-flight 合并 |
| T-10 | NOTE | `internal/serve/openaiapi/session_mgr.go:1009`；`internal/agentruntime/submission_coordinator.go:651`；`internal/tui/input.go:274` | 带超时的 WaitGroup 等待每次起一个 waiter；超时后 waiter 仍存活到真实结束（通常可接受） |

## T-1 abort 桥接 goroutine 泄漏（BUG）

`ChatParamsFromPublic` / `ChatParamsToPublic` 在 `Abort != nil` 时都创建一个中间 channel 并起
goroutine：

```go
go func() {
    <-p.Abort
    close(abort)
}()
```

问题不在“桥接”本身，而在生命周期：`Agent.Abort()` 是 one-shot，**正常运行结束不会关闭
`a.abort`**。因此每次 `ProviderAdapter.Chat` / `PublicProviderAdapter.Chat` 转换都会留下一个
阻塞在 `<-p.Abort` 的 goroutine，直到该 Agent 被显式 Abort（可能永远不）。Agent loop 每个迭代
调用一次 provider，长 run 会按迭代数线性累积。

影响面：公开 SDK 的 `agent.Provider` 路径（`internal/agent/factory.go:555` 使用
`NewProviderAdapter`）以及任何使用公开 provider 的嵌入方；产品内建 provider 不经过此处。

建议：

1. `ChatParamsFromPublic` 直接赋值即可：公开 `Abort` 是 `chan struct{}`，内部字段是
   `<-chan struct{}`，可直接赋给内部参数，无需 goroutine。
2. 反向 `ChatParamsToPublic` 需要把接收方向翻成双向 channel。可选最小改动：
   - 把内部 `provider.ChatParams.Abort` 改为 `chan struct{}`（内部消费方只读，行为不变），
     两个方向都可以直接赋值；或
   - 把公开 `agent.ChatParams.Abort` 改为 `<-chan struct{}`（对外只读语义更准确，普通
     `Abort: ch` 赋值源码兼容），同样可去掉桥接。
3. 无论选哪种，补一个测试断言“正常 provider 调用结束后不再有桥接 goroutine”；当前
   `bridge_test.go` 只验证转换字段，未覆盖生命周期。

## T-2 `poolTaskContext` 每任务泄漏一个等待 goroutine（BUG/SMALL）

```go
func poolTaskContext(stopCh <-chan struct{}) context.Context {
    ctx, cancel := context.WithCancel(context.Background())
    go func() {
        select {
        case <-stopCh:
            cancel()
        case <-ctx.Done():
        }
    }()
    return ctx // cancel 丢失
}
```

`GoCtx` 只把 ctx 传给任务，任务返回后没有任何路径调用 `cancel`。因此每个 `GoCtx` 调用都会把
一个 goroutine 停到 `stopCh` 关闭为止；`Serve` 常驻时，每生成一次会话标题、每完成一次可选的
后台任务就多一个。虽然单 goroutine 很便宜，但这是无界线性增长，且与池的“任务已 drain”语义
不一致。

建议：让 `poolTaskContext` 返回 `(context.Context, context.CancelFunc)`，`GoCtx` 的包装
goroutine 内 `defer cancel()`；watcher 随后从 `ctx.Done()` 退出。或者用
`context.WithCancelCause` + 显式 stop，避免为每个任务额外起 watcher：

```go
go func() {
    defer p.backgroundWG.Done()
    defer cancel()
    fn(ctx)
}()
```

测试可用：任务返回后 `ctx.Done()` 必须关闭，不需要依赖 `runtime.NumGoroutine`。

## T-3 WebSocket resync watcher 泄漏（SMALL）

```go
go func(resync <-chan struct{}) {
    select {
    case <-resync:
        _ = ws.Close()
    case <-socketDone:
    }
}(resync)
```

`resync` 只在 broker overflow 时关闭；普通 unsubscribe（`sub.cancel()`）以及同一 session 的
重订阅（`old.cancel()`）都不会关闭它，`socketDone` 只在整条连接结束时关闭。于是每次
subscribe/重订阅都留下一个 watcher，直到连接断开。一个 WebUI 客户端可以在同一 socket 内
反复切换订阅，数量无界。

建议：给每个 subscription 增加独立的 `done` channel，unsubscribe 时关闭并让 watcher 监听；
保留 `resync` 与“普通退订不请求重连”的既有语义（`event_broker_test.go` 已在锁定该语义）。

## T-4 UDP rebuild 通知先起 goroutine、后做缓存检查（SMALL）

```go
func WatchDatabaseRebuilds(onNotice func(DatabaseRecovery)) func() {
    return SubscribeRuntimeLeaseNotifications(func(notification RuntimeLeaseNotification) {
        if notification.Type != runtimeLeaseBusDatabaseRebuilt { return }
        go handlePeerDatabaseRebuilt(notification.Path, onNotice)
    })
}
```

`handlePeerDatabaseRebuilt` 内部才检查 `database.IsCached(path)`。总线是未认证的 loopback
UDP（文档已声明可伪造），因此任意本地进程可以高频发送 `database_rebuilt`，每个包都创建
一个 goroutine，即使路径从未被本进程打开。`Close`/checkpoint 也可能很慢，进一步放大。

建议：把 `IsCached` 检查放到 `go` 之前；再按 path 做单飞/合并（同一路径同时只保留一个
close 任务），或用一个很小的有界 worker。这样既保留“close 不阻塞总线读者”，也消除伪造
放大面。

## T-5 ACP 异步 manage 方法无并发上限（SMALL）

`go s.handleManageRequest(req)` 是为避免慢 upstream 阻塞读循环的合理设计，但每个请求都直接
起 goroutine。read-only 方法可能包含 `providers/test`、`providers/discover`、SkillHub 网络
探测，单个客户端可以在读循环上快速堆积大量并发请求与 goroutine。

建议：保留 off-read-loop 语义，但增加每方法/全局小信号量（例如 4–8），超额请求返回结构化
busy 错误或排队；不要退回同步执行，否则会重新引入 `$/cancel_request` 不可达的 HOL 问题。

## T-6 Cron 任务 goroutine 无并发上限（SMALL）

`checkAndRun` 和 `RunJob` 都是“claim 成功即 `jobWG.Add(1); go executeJob`”。`jobWG` 只负责
Stop 时等待，不限制并发。若大量任务同时到期（或手工批量触发），会同时创建多个完整 Agent
Run；每个 Run 还会持有 session lease、provider 流和工具资源。不同 session 之间没有互斥，
故 goroutine / 内存 / provider 并发都无界。

建议：在 `Scheduler` 增加 `MaxConcurrentJobs`（或 semaphore）并把它作为 scheduler 级策略，
而不是在 adapter 层另起队列；超额到期任务保持未 claim 或进入下一 tick，继续由 SQLite claim
保证跨进程唯一。

## T-7 知识库索引任务没有生命周期 owner（NOTE）

`startIndexJobLocked`：

```go
go func() {
    snapshot, indexErr := s.IndexDurableWithProgress(context.Background(), ...)
    job.finish(snapshot, indexErr)
    s.afterIndexJob(knowledgeBaseID)
}()
```

任务故意不继承 ACP 请求 ctx（长任务），但也没有 service 级 ctx、WaitGroup 或 Close：进程退出
/数据库关闭时它仍可能写 per-base DB；`afterIndexJob` 的合并 follow-up 同样无法取消。当前
`KnowledgeBaseService` 也没有 shutdown API。

建议：给 service 增加 `Close()`/根 ctx，任务在其中运行并登记 wg；`SessionRuntime.Shutdown`
或 serve/ACP 的宿主 shutdown 负责等待/取消。至少保证“关闭后不再启动 follow-up”，并让
`IndexDurableWithProgress` 在根 ctx 取消时返回。

## T-8 其余 fire-and-forget / 排空路径（NOTE）

- `hooks.PostToolCall` 每个工具调用起一个脚本 goroutine，脚本有内部 timeout 但无并发上限/
  跟踪。工具调用速率受 Agent loop 限制，风险较低；若 hook 是慢脚本，建议加小信号量。
- `handler_chat.go` 的 executor goroutine 使用 `context.Background()`；SSE handler 也不监听
  `r.Context()`。客户端断开后 handler/executor 会继续到 Run 结束。这是“Run 继续”的语义，
  但需要在文档中明确：断开不等于取消，取消必须走 session cancel。
- `run_executor.go` 取消后遗留的 `for range eventCh` 排空 goroutine依赖 Agent 最终关闭
  channel；若 provider 无视取消，它会长期存在。它与 TUI 的 `retireEventStream` 是同一类
  有意设计，建议在 Agent Core 的取消保证处集中说明/测试。
- 频道 wechat/feishu 每条入站消息起一个 handler goroutine；由上游速率和 admission 约束，
  不是新泄漏，但没有 per-channel 并发预算。

## T-9 Native 项目刷新没有 in-flight 合并（NOTE）

`refreshSessions` 每次调用都会 `go a.refreshProjectsWith(features)`，后者再为每个请求起一个
goroutine。会话刷新本身有 `refreshing` 合并，项目刷新只有 `projectsSeq` 丢弃过期结果，没有
“已有一个请求在飞”的合并。频繁刷新（多个 session/load、任务树操作）会产生多个重叠的
`mothx/projects/list` 调用。建议给项目刷新复用同样的 in-flight + trailing 语义，或在
`refreshSessions` 已合并的 refresh 内只触发一次项目刷新。

## T-10 带超时 WaitGroup waiter（NOTE）

`SessionPool.waitBackground`、`SubmissionCoordinator.close`、TUI
`waitForRunFinalization` 都是“起一个 goroutine 等 WaitGroup，再 select ctx”。正常路径下 waiter
随 WaitGroup 结束；ctx 先超时则 waiter 继续存活到真实结束。它们不是泄漏（底层任务结束即退出），
但会短暂多一个 goroutine。若追求严格收口，可复用同一个 done channel，而不是每次调用新建
waiter。

## 已复查通过的生命周期设计

- **租约心跳调度器**：每个 canonical session dir 唯一一个 scheduler；`retire` 在 scheduler map
  锁内复检租约快照，只有成功摘除注册表才停止，避免“已停止但仍在注册表”的饥饿态。
  `renew` 的数据库失败按可用性重试，只以 fenced CAS 0 行判定丢失。
- **SessionWakeCoalescer**：同一 session 同时最多一个 handler，额外 wake 合并为一次尾部重跑；
  bus 无状态，handler 必须重读 SQLite。
- **RecoveryCoordinator**：固定 8 worker、结果按 index 保序、所有 worker 等待；Start/Stop 幂等，
  循环退出时注销注册表。
- **SessionPool 后台任务**：Reserve→Launch 的 drain slot 连续移交；panic 也释放 slot；
  shutdown 有界等待。
- **ExecutionRuntime**：terminal persistence retry 单实例；`watchLeaseLost` 在 done/lost 任一关闭
  后退出；`ShutdownContext` 有界避免被 terminal I/O 卡死。
- **WorktreeManager**：异步 populate 有 WaitGroup 和 `Wait`；file lock heartbeat 在 release 时
  close(stop) 并等待 `stopped`。
- **有界并行**：`BoundedParallel`、grep worker pool、event store 扫描 ≤4、列表预览 ≤8 均有
  固定上限和完整等待。
- **DB startup check**：check goroutine 完成/取消后从 registry 移除，`done` 先关闭再发布报告。

## 处理结果（2026-12-03）

| # | 状态 | 修复 |
|---|------|------|
| T-1 | 已修复 | 内部 `provider.ChatParams.Abort` 改为双向 channel，公开/内部参数直接传递；删除两处 abort 桥接 goroutine。公开 SDK API 不变。 |
| T-2 | 已修复 | `poolTaskContext` 返回 cancel，`GoCtx` 任务结束时 `defer cancel()`，watcher 随 ctx 退出。 |
| T-3 | 已修复 | 每个 WebSocket subscription 有独立 done；unsubscribe/重订阅/回放失败/断连都会停止 resync watcher。 |
| T-4 | 已加固 | rebuild 通知先做 `IsCached` 检查，再按 watcher+path 合并，最多一个 close 任务/路径。 |
| T-5 | 已修复 | ACP 异步 manage 请求增加 4 槽信号量；满额返回结构化 `manage request busy`，不阻塞读循环。 |
| T-6 | 已修复 | Cron 增加 scheduler 级执行槽（默认 4，可 `SetMaxConcurrentJobs`）；到期任务无槽时不 claim，手工任务无槽时返回 `ErrSchedulerBusy`。 |
| T-7–T-10 | 暂未处理 | 知识库索引 service 生命周期、fire-and-forget 路径、Native 项目刷新合并、超时 waiter 仍为观察项。 |

验证：

```text
go test -count=1 ./internal/agent ./internal/provider/... ./bootstrap \
  ./internal/serve/openaiapi ./internal/session ./internal/acp ./internal/cron \
  ./internal/architecture
go vet ./internal/agent ./internal/provider/... ./bootstrap \
  ./internal/serve/openaiapi ./internal/session ./internal/acp ./internal/cron
```

全部通过。

## 复现验证（已执行）

为避免只靠静态阅读下结论，使用 Go `-overlay` 注入临时测试文件（未修改仓库生产代码），
对 T-1/T-2/T-3 做了确定性复现：

```text
go test -overlay=/tmp/mothx-thread-review/overlay.json -run 'TestThreadReview' -count=1 \
  ./internal/agent ./internal/serve/openaiapi
```

结果：

- T-1：创建 100 个只带 `Abort` 的 `ChatParamsToPublic` 转换后，goroutine stack 中可稳定
  找到 100 个停在 `ChatParamsToPublic.func1` 的桥接 goroutine；正常完成路径没有关闭 abort。
- T-2：`GoCtx` 的空任务返回后，`poolTaskContext.func1` watcher 仍存在；调用
  `SessionPool.Shutdown` 关闭 stopCh 后该 watcher 才退出。
- T-3：WebSocket subscribe→unsubscribe 后 `runWebSocketLoop.func3`（resync watcher）
  数量不降；再次 subscribe 数量 +1，直到 socket 关闭。

上述三项是已复现的实际生命周期问题。T-4/T-5/T-6 是“外部输入直接触发无界派生”的结构性
风险（不是每个请求都永久泄漏），严重度低于 T-1/T-2；是否达到生产问题取决于是否允许
恶意/异常流量放大。T-7–T-10 为建议/观察项。

## 建议的后续验证

1. `internal/agent`：覆盖公开 provider 转换在正常完成后的 goroutine 收口（T-1）。
2. `internal/serve/openaiapi`：`GoCtx` 任务结束后 ctx 必须 Done（T-2）；WebSocket
   subscribe→unsubscribe→resubscribe 后旧 watcher 必须退出（T-3）。
3. `internal/session`：批量发送 uncached `database_rebuilt` 通知，断言不随包数增长 goroutine
   （T-4）。
4. `internal/acp` / `internal/cron`：并发风暴测试，断言在飞请求/任务不超过配置上限（T-5/T-6）。
5. `internal/agentruntime`：知识库索引在 service close 后不再启动 follow-up（T-7）。

整体判断：核心 Runtime 的租约/恢复/提交/收口设计是可靠的；当前问题集中在**适配器层的
“启动后无人取消”小 goroutine**，以及少数由外部输入直接触发的无界派生。优先修 T-1、T-2，
其余按上表收紧即可。
</content>
</invoke>
