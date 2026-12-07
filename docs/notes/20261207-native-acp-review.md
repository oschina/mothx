# Native ACP 连接、审批与会话管理修复记录（2026-12-07）

| 问题与触发条件 | 解决方案 |
| --- | --- |
| **重连后可能答错审批。** ACP 请求 ID 只在单个连接内有效。旧审批卡按点击时的当前连接发送答复，新子进程若复用同一 ID，就可能把答复交给另一个请求。 | 收到反向请求时，将卡片绑定到来源连接。重连后禁用旧卡的操作，发送答复时再次校验连接，并使用卡片绑定的客户端写入。 |
| **提交或取消审批时窗口可能卡住。** UI 线程同步写入 ACP stdin，如果子进程读取缓慢，点击回调就会等待管道或写锁。 | 在后台发送答复，发送期间禁止重复提交。写入完成后回到 UI 线程更新卡片，成功才标记已处理，失败则显示错误。 |
| **子进程关闭 stdout 后，运行中的 prompt 可能永久等待。** 读循环遇到 EOF 会结束，但如果进程仍然存活，等待进程退出的逻辑不会唤醒请求，而 `session/prompt` 没有客户端超时。 | 读循环结束后给子进程两秒退出宽限期。正常退出时保留已读到的最后一条响应；超期仍存活时，以 `ErrStreamFailed` 结束挂起请求并触发现有连接恢复流程。 |
| **已提交的审批显示为“已取消”。** 子进程收到答复并立即结束任务，UI 可能先处理终态事件，再处理写入成功的回调。 | 等待写入时隐藏结果标签。同一连接的成功回调按实际发送的选项更新卡片，即使任务已经结束。 |

审批卡的连接绑定和异步回复见 [请求接收](../../native/internal/desktop/app_incoming.go)、[回复处理](../../native/internal/desktop/app_decisions.go) 和 [卡片渲染](../../native/internal/desktop/decision_view.go)。stdout 和子进程退出的协调见 [ACP 客户端](../../native/internal/acp/client.go)。

## 会话管理

| 问题与触发条件 | 解决方案 |
| --- | --- |
| **前台会话加载结果被丢弃。** 加载 B 时收到 A 的后台消息，处理完 A 后恢复的快照缺少 `loadingSession`，导致 B 的 `session/load` 回调无法通过校验。 | 在会话快照中保存并恢复 `LoadingSession`，保留前台加载请求的归属。[会话快照](../../native/internal/desktop/session_state.go) |
| **后台会话改名覆盖前台标题。** 查看 B 时收到 A 的 `session_info_update`，窗口会显示 A 的标题。 | 按会话 ID 更新列表标题，仅在处理前台事件时更新窗口标题。[会话更新处理](../../native/internal/desktop/model.go) |
| **并发重连后没有可用连接。** 两个请求分配序号和登记连接的顺序可能相反，旧请求取消新请求后，又因自身序号过期而退出。 | 在 `connectMu` 的同一临界区内分配序号并登记连接，使两者顺序一致。[连接管理](../../native/internal/desktop/app_connection.go) |
| **旧连接的终态事件关闭当前审批卡。** 重连并恢复同一会话后，UI 队列中可能还有来自旧连接的消息。 | 在 UI 回调执行时核对来源客户端，丢弃旧连接的 `session/update` 和 `_mothx/session_event`。[事件接收](../../native/internal/desktop/app_incoming.go) |

## 回归验证

- `TestDecisionResponseSuccessResolvesOnlyAfterWrite` 检查旧连接的审批卡无法提交或取消，并验证任务先结束、写入成功回调后执行时，卡片仍显示已发送的选项。见 [桌面回归测试](../../native/internal/desktop/production_regression_test.go)。
- `TestLiveChildClosingStdoutFailsPrompt` 使用关闭 stdout 后继续读取 stdin 的子进程，验证挂起的 prompt 收到 `ErrStreamFailed`。见 [ACP 客户端测试](../../native/internal/acp/client_test.go)。
- `TestBackgroundRenameDuringSessionLoad` 验证后台改名时前台标题和加载标记均正确，`TestReplacedClientQueuedSessionNotifications` 验证重连前排队的更新和终态事件无法改动当前会话。[会话回归测试](../../native/internal/desktop/main_test.go)
- 上述两个会话测试与 `TestLatestConnectRequestOwnsTheConnection` 各重复运行 30 次，全部通过。[并发重连测试](../../native/internal/desktop/connection_lifecycle_test.go)
- 修复完成后，使用 Go 1.27.4 在 `native/` 目录运行 `go test ./...`，全部通过。
