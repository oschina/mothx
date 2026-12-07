# Native ACP 连接与审批修复记录（2026-12-07）

| 问题与触发条件 | 解决方案 |
| --- | --- |
| **重连后可能答错审批。** ACP 请求 ID 只在单个连接内有效。旧审批卡按点击时的当前连接发送答复，新子进程若复用同一 ID，就可能把答复交给另一个请求。 | 收到反向请求时，将卡片绑定到来源连接。重连后禁用旧卡的操作，发送答复时再次校验连接，并使用卡片绑定的客户端写入。 |
| **提交或取消审批时窗口可能卡住。** UI 线程同步写入 ACP stdin，如果子进程读取缓慢，点击回调就会等待管道或写锁。 | 在后台发送答复，发送期间禁止重复提交。写入完成后回到 UI 线程更新卡片，成功才标记已处理，失败则显示错误。 |
| **子进程关闭 stdout 后，运行中的 prompt 可能永久等待。** 读循环遇到 EOF 会结束，但如果进程仍然存活，等待进程退出的逻辑不会唤醒请求，而 `session/prompt` 没有客户端超时。 | 读循环结束后给子进程两秒退出宽限期。正常退出时保留已读到的最后一条响应；超期仍存活时，以 `ErrStreamFailed` 结束挂起请求并触发现有连接恢复流程。 |

审批卡的连接绑定和异步回复见 [请求接收](../../native/internal/desktop/app_incoming.go)、[回复处理](../../native/internal/desktop/app_decisions.go) 和 [卡片渲染](../../native/internal/desktop/decision_view.go)。stdout 和子进程退出的协调见 [ACP 客户端](../../native/internal/acp/client.go)。

## 回归验证

- `TestDecisionResponseSuccessResolvesOnlyAfterWrite` 检查旧连接的审批卡无法提交或取消，并验证当前连接的答复从发送中转为已处理。见 [桌面回归测试](../../native/internal/desktop/production_regression_test.go)。
- `TestLiveChildClosingStdoutFailsPrompt` 使用关闭 stdout 后继续读取 stdin 的子进程，验证挂起的 prompt 收到 `ErrStreamFailed`。见 [ACP 客户端测试](../../native/internal/acp/client_test.go)。
- 修复完成后，使用 Go 1.27.4 在 `native/` 目录运行 `go test ./...`，全部通过。
