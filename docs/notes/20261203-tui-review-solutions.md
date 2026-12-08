# TUI 审查解决方案

- 日期：2026-12-03
- 审查范围：`internal/tui`
- 评审基准提交：`f85d9aaa`（初稿标注 `59630f1a`，行号已按前者复核）
- 说明：`/clear` 只清理 TUI 的渲染/视图状态，不改变 Agent、Run、技能、用量统计、待提交资源或持久化会话历史；第 13 项按此语义收紧实现。

## 优先级总览

1. P0：统一执行入口、修复跨进程恢复、粘贴命令识别、`/reload` 退出流程、批准工具不清空排队输入。
2. P1：修复剪贴板阻塞、环境配置覆盖、决策状态、打印队列排空。
3. P2：修复后台回放、Mailbox 会话隔离、编辑器视觉行导航、i18n 等体验问题。

## P0：正确性与架构问题

### 1. 统一 TUI 系统执行入口（Agent/compaction/ESM）

**问题**

- `/systeminit` 直接调用 `Agent.Run`。
- `/compact` 直接调用 `Agent.CompactForced`。
- ESM 自动续跑直接启动 Agent 或 Supervisor，没有经过统一 admission 和持久化 Run 生命周期。
- 用户输入与自动续跑可能并发执行，互相替换事件流。

**推荐方案**

- 不新增 `SubmitPrompt`/`SubmitCompaction`/`SubmitAutomaticContinuation` 三个并列入口，避免形成第二套提交面。现有 `SubmissionCoordinator.Submit` + `AcquireExecutionAdmission`（`submitForeground` 已在用）就是统一入口，在其上扩展 submission kind（persisted prompt / compaction / automatic continuation），让 `/systeminit`、`/compact`、ESM 复用同一路径。
- **显式决定 `/compact` 的 Run 语义**：compaction 目前以 `compacting:true` 事件流呈现、不产生 Run。统一后若它成为 canonical durable Run，会进入 Run 历史与回放，属于语义变化；需明确取舍（成为 durable Run，或显式豁免并保留现有事件投影），不能只说“统一经过”。
- TUI 只负责传入 input、渲染事件，不再直接调用：
  - `Agent.Run`
  - `Agent.RunWithUserMessage`
  - `Agent.CompactForced`
- 所有入口统一经过：
  - `SubmissionCoordinator`
  - `AcquireExecutionAdmission`
  - `ExecutionRuntime`/`RunStore`（成为 Run 时）
  - 持久化 Run（compaction 是否建 Run 以 R3 定案为准）
  - 统一取消、完成和终态语义
- ESM 自动续跑也必须进入同一准入队列；TUI 只投影 Runtime 事件。
- 范围说明：本项覆盖 TUI 的 `/systeminit`、`/compact`、ESM 续跑；A2A 的全生命周期 bypass 作为命名迁移桥接记录：owner 为 `internal/agentruntime` 执行生命周期 owner，removal condition 为 A2A 改走 `SubmissionCoordinator` + `ExecutionRuntime` 并由 architecture contract test 覆盖；移除前不得增加新 A2A 执行旁路。

**涉及位置**

- `internal/tui/input.go:1067`
- `internal/tui/input.go:1216`
- `internal/tui/esm.go:410`

**建议测试**

- `/systeminit` 与用户 Prompt 排队时严格串行。
- `/compact` 期间不能提交普通输入。
- ESM 自动续跑与排队 Prompt 不会并发。
- 凡成为 Run 的执行均产生 canonical durable Run；compaction 若走 R3 方案 B，有显式豁免测试。

---

### 2. 将孤儿 Run 的决策清理收回 Shared Runtime

**问题**

`recoverTUIOrphanedDecisions` 在检查执行租约之前，就把待处理决策写成 `cancelled` 或 `timed_out`。第二个 TUI 打开同一会话时，可能影响其他进程仍在运行的审批或问题。

**推荐方案**

- 删除 `recoverTUIOrphanedDecisions` 中提前写决策终态的逻辑。
- 区分两条共享路径：会话加载时的决策再水化沿用 ACP 模式并收进 Shared Runtime（见 R1）；Run 侧恢复仍由 admission 的 `RecoverOrphanedSessionRunContext` 负责。
- 只有在 Shared Runtime 成功取得 recovery/session mutation lease，并按 active Run 判定可清理后，才写决策终态。
- 优先复用现有 `recoveryDecisionResolutionEvents`，让决策终态和 Run 终态在一次恢复事务中完成。
- 如果需要区分 `timed_out` 和 `cancelled`，在 Shared Runtime 的恢复逻辑中处理，不放在 TUI 适配层。
- `internal/tui/decision_recovery_test.go` 钉住了现有 TUI 侧行为，落地时随语义一并重写。

**涉及位置**

- `internal/tui/run.go:358`
- `internal/agentruntime/run_recovery.go:227`

**建议测试**

- 活跃租约存在时，打开会话不得修改 pending decisions。
- 无活跃 owner 时，恢复流程一次性 terminalize Run 和 decisions。
- 已 resolved 的决策不会被 revival 或重复取消。

---

### 3. 修复多行粘贴被识别为命令的问题

**问题**

粘贴内容先展开，再按 `/` 开头识别为命令。多行文本以 `/clear`、`/quit` 或 `/reload` 开头时，可能执行命令而不是作为普通 Prompt 提交。

**推荐方案**

- 只有单行输入才允许进入命令解析。
- 多行内容即使以 `/` 开头，也作为普通 Prompt 提交。
- 增加统一判断，例如：

```go
func isCommandInput(input string) bool {
    trimmed := strings.TrimSpace(input)
    return strings.HasPrefix(trimmed, "/") &&
        !strings.ContainsAny(trimmed, "\r\n")
}
```

- 换行判断必须作用于裁剪后的字符串：否则带尾部换行的单行粘贴（`/clear\n`）会被误判为多行、不再执行命令。
- 命令建议、Tab 补全使用同一个判断条件。
- **所有**命令前缀判断点统一替换为 `isCommandInput`：除 `processInput` 的命令判定外，`preparingSession`/排队分支用 `HasPrefix(TrimSpace(input), "/")` 拒绝排队的判断同样适用——多行 `/...` 粘贴在这些分支当前会被当作命令报错而非入队。
- 保留现有 paste marker 展开逻辑，但展开后再执行命令判定。

**涉及位置**

- `internal/tui/input.go:486`
- `internal/tui/input.go:507`
- `internal/tui/input.go:527`
- `internal/tui/input.go:545`
- `internal/tui/app_paste.go:40`

**建议测试**

- 多行粘贴 `/clear ...` 作为普通文本提交。
- 多行粘贴 `/quit ...` 不退出程序。
- 单行 `/clear` 仍正常执行。
- 大粘贴 marker 展开后仍遵守单行命令限制。
- 带尾部换行的单行粘贴（`/clear\n`）仍执行命令。

---

### 4. 修复 `/reload` 退出流程

**问题**

`/reload` 只异步启动取消流程，然后立即 `tea.Quit`，没有等待持久化最终完成，也没有取消 ESM supervisor。主进程随后关闭 Runtime 和数据库，可能与后台写库竞争。

**推荐方案**

- 将 `finalizeForQuit` 泛化为 `finalizeForShutdown`，供 `/quit`、Ctrl+C、`/reload` 共用。
- `/reload` 退出前至少完成：
  - `abortActiveESMAgent`
  - 取消当前 Run
  - `waitForRunFinalization`
  - 等待 Router activation
  - 等待打印队列排空
- 然后返回 `tea.Quit`。
- 正常完成时，主进程的 `cleanup + CloseDatabases` 保持不变，但必须保证 TUI 后台写库动作已经结束；超时未完成时不得直接关库或启动 reload 子进程，处理方式见 R2。

**涉及位置**

- `internal/tui/commands.go:675`
- `internal/tui/app.go:1968`
- `cmd/mothx/main.go:1031`

**建议测试**

- `/reload` 时活跃 Run 最终为 `cancelled`。
- ESM supervisor 被取消。
- 数据库关闭前没有未完成的 terminal write。
- 打印队列排空后进程才退出。

---

### 5. 批准工具时不要取消排队输入

> 评审后从 P1 提升至 P0：静默丢失用户排队提交；修复成本极低，风险收益比最高。

**问题**

`finishApproval` 调用 `clearQueuedInput()`，而该函数现在会取消所有 Runtime 排队的提交。用户只是批准一个工具调用，排队的后续 Prompt 就会被静默删除。

**推荐方案**

- 从 `finishApproval` 移除 `clearQueuedInput()`。
- 只重置输入框和审批状态。
- 排队 Prompt 继续由 `SubmissionCoordinator` 按 FIFO 执行。
- 如果产品需要“清空队列”，做成独立命令或明确操作，不绑定审批动作。

**涉及位置**

- `internal/tui/approval.go:217`
- `internal/tui/state.go:36`

**建议测试**

- 批准工具后，排队 Prompt 仍然按顺序执行。
- 拒绝工具后，排队 Prompt 行为符合产品定义。
- 清空队列只能由显式操作触发。

## P1：数据丢失与阻塞问题

### 6. 剪贴板图片改为异步命令

**问题**

`handlePasteImageCommand` 在 Bubble Tea 主循环上同步执行会话创建和剪贴板命令，并使用没有超时的 `context.Background()`。`pngpaste`、`wl-paste`、`xclip` 或 PowerShell 卡住时，整个 TUI 无法响应。

**推荐方案**

- `handlePasteImageCommand` 返回 `tea.Cmd`，不同步执行剪贴板命令。
- 使用 `context.WithTimeout`，例如 5–10 秒。
- 执行完成后发送 `clipboardImageReadyMsg`。
- 会话创建尽量复用现有异步 session preparation 流程。
- 超时后释放资源并显示错误，不能阻塞 Bubble Tea 主循环。

**涉及位置**

- `internal/tui/clipboard_image.go:51`
- `internal/tui/clipboard_image.go:135`

**建议测试**

- 剪贴板命令超时后 TUI 仍可输入。
- 超时不会泄漏 prepared input resources。
- 成功粘贴后附件与 composer 路径一致。

---

### 7. `/env` 加载失败时禁止直接保存

**问题**

`LoadEnv` 忽略文件读取和 JSON 解析错误并返回空 map。对话框把空 map 当作当前配置，用户点击 Done 后可能覆盖原有文件。

**推荐方案**

- 增加 `LoadEnvWithError()`。
- 对话框打开时如果读取或解析失败：
  - 显示明确错误；
  - 不把空 map 当作当前配置；
  - 禁用 Done；
  - 提供“备份损坏文件并重建”或“取消”的选项。
- 只有成功加载后的配置才允许保存。

**涉及位置**

- `internal/config/env.go:19`
- `internal/tui/env_dialog.go:27`（`LoadEnv` 调用点）

**建议测试**

- 损坏 JSON 不会被空配置覆盖。
- 无权限读取时不能保存。
- 正常配置仍可编辑并原子保存。

---

### 8. 修复问题回答后的 Run 状态

**问题**

回答最后一个问题后只清理 UI 状态，没有调用 `ExecutionRuntime.Resume`。Agent 被唤醒，但 Run 可能仍停留在 `waiting_for_question`。

**推荐方案**

- 回答最后一个问题后调用 `a.run.resume()`。
- 如果还有排队问题，继续保持 `waiting_for_question`；是否仍有排队问题以 pending DecisionRecord 为准，UI 层 `questionQueue` 只是投影。
- 如果 `resume` 失败，除 R4 列举的良性竞态外，显示错误并保留可重试状态。
- 编号解析改为严格解析：先 `TrimSpace` 再 `strconv.Atoi`，避免 `1abc` 被当成选项 1（实测 `fmt.Sscanf` 对 `1abc` 返回 `1, nil`，对 `2.5` 也返回 `2, nil`）。
- 对“自定义输入”选项（UI 渲染为 `[n+1] ✍️`）提供明确的自由文本流程，而不是提交选项编号本身；现状输入 `n+1` 会把字面量 `"n+1"` 当作答案提交。

**涉及位置**

- `internal/tui/input.go:446`
- `internal/tui/input.go:463`
- `internal/tui/run.go:250`（`resume`）

**建议测试**

- 最后一个问题回答后 Run 恢复为 `running`。
- 多个问题排队时状态保持 `waiting_for_question`。
- `1abc` 作为自定义文本处理。
- 自定义输入选项不会误提交编号。

---

### 9. 决策注册改为可回滚操作

**问题**

`registerDecision` 先注册内存决策，再持久化 pending event。如果持久化失败，函数返回，但内存决策已经存在；UI 请求和响应回调没有安装，Agent 可能永久等待。

**推荐方案**

- 在 Shared Runtime 中提供事务式决策注册：
  1. 校验重复；
  2. 持久化 pending；
  3. 注册内存回调；
  4. 任一步失败则回滚。
- 优先复用 `DecisionService.ResolveWith` 已有的 persist-hook 模式：让 `Register` 同样接受持久化回调、失败即不落内存，达到同样事务语义而不新造回滚协议。
- TUI 收到失败后应明确取消或终止该 Run，或至少显示阻塞错误。
- 不能留下“Agent 等待、UI 无请求、持久化无记录”的中间状态。

**涉及位置**

- `internal/tui/run.go:45`
- `internal/tui/agent_events.go:152`
- `internal/tui/agent_events.go:199`

**建议测试**

- pending 持久化失败时 Run 不会永久等待。
- 注册失败不会留下幽灵决策。
- 重试不会产生重复 pending event。

---

### 10. 退出前等待打印队列排空

**问题**

`stopPrintLoop` 只设置停止标志并广播，不等待打印 goroutine 退出。Ctrl+C 或 `/quit` 可能在该队列排空前返回 `tea.Quit`。

**推荐方案**

- 给打印 goroutine 增加 `printDone chan struct{}`。
- `stopPrintLoop` 广播停止信号后等待 `printDone`。
- 退出路径顺序固定为：
  1. 停止接收新消息；
  2. 排空 `printQueue`；
  3. 等待打印 goroutine 退出；
  4. `tea.Quit`。
- 必须设置有界超时（见 R2），避免异常打印操作永久阻塞退出；超时路径不得再启动 reload 子进程，避免旧打印 goroutine 与新进程争用终端。

**涉及位置**

- `internal/tui/app.go:703`
- `internal/tui/app.go:737`

**建议测试**

- 队列非空时退出不会丢失最后一条 transcript。
- 打印 goroutine 在进程退出前结束。
- 超时情况下不会无限阻塞。

## P2：投影与体验问题

### 11. 后台 Run 回放按 RunID 关联

**问题**

当前回放使用“transcript 长度边界 + 第一条 Assistant 消息”的启发式方法，不校验 `RunID`。多个 Run 边界重叠时，可能重复显示一个 Run 的回答并遗漏另一个。

**推荐方案**

- 不使用 transcript 长度作为唯一归属依据。
- 从 EventStore 直接查询指定 `RunID` 的消息：已确认 `session.EventRecord` 带 `RunID`，无需 schema migration；但 `agent.Message`/`MessageEntry` 不带 RunID、`session.GetMessages()` 是扁平投影，需在 `internal/session`/`internal/dao` 层新增按 Run 查询（如 `GetRunMessages`），TUI 不得自建查询或直接触库。
- 以 RunID 查询为主；仅为缺少 RunID 关联的 legacy 数据保留起始 entry ID/游标作为降级路径。
- 如果暂时没有 RunID 关联，宁可明确提示“无法回放”，也不要错误归属消息。

**涉及位置**

- `internal/tui/background_replay.go:87`
- `internal/tui/app.go:1048`

**建议测试**

- 两个后台 Run 重叠完成时，各自回放自己的消息。
- 快速 Run 在 boundary 捕获前完成时仍能正确回放。
- 不重复显示历史消息。

---

### 12. Mailbox Wake 校验会话身份

**问题**

`startMailboxWakeRun` 只比较 RunID，没有比较 `SessionID`。旧会话的迟到消息可能安装到新会话视图。

**推荐方案**

- 处理 `mailboxWakeStartedMsg` 和 `mailboxWakeFinishedMsg` 时都比较：
  - `msg.run.SessionID`
  - 当前绑定会话 ID
- 不一致直接丢弃。
- projection generation 作为可选加固：若引入，切换会话时递增，旧会话的所有异步消息都失效；本项最小改动只需 SessionID 校验，避免扩大为全量异步消息重构。

**涉及位置**

- `internal/tui/mailbox_wake.go:93`

**建议测试**

- 旧会话 Wake 消息不会污染新会话。
- 同一会话的 Wake 消息正常投影。
- 会话切换后旧 Run 的终态消息被忽略。

---

### 13. 将 `/clear` 严格收敛为 TUI 渲染清理

**既定语义（用户确认）**

`/clear` 只清理 TUI 上已渲染的 transcript/视图状态，不是语义上的清会话：不得改变 Agent 历史、Run 状态、技能、用量统计、待提交资源或持久化消息。

当前实现明显越界：`discardPendingInput()` 丢附件、`resetAgent()` 会取消活跃 Run 并丢弃 Agent、清空 token 统计、重置 `pastes`、`SetActiveSkills(nil)`/`adoptRuntimeResources()` 改运行态。这些都不能留在 `/clear` 路径。

**推荐方案**

- 仅保留渲染动作：`resetTranscriptState()`、`updateViewportContent()`、`printedMessageIdx` 重置、状态提示。
- 已通过 `Program.Println` 进入终端 scrollback 的内容不在 `/clear` 管辖范围；它只重置 managed view。
- 删除 `/clear` 中的 `discardPendingInput()`、`resetAgent()`、用量统计重置、`pastes`/`pasteCounter` 重置、`SetActiveSkills(nil)` 及 `adoptRuntimeResources()`/`composePreSessionExtraContext()`。
- 输入框内容、待提交图片、Runtime 资源、Agent/Run、技能、用量统计均不被 `/clear` 触碰。
- 状态提示改为“TUI 视图已清理”一类措辞，避免“Conversation cleared”造成语义误解；zh/en 同步。
- 如果用户想清空草稿，使用 Esc 或独立命令；如果想语义清会话，另设明确命令，不复用 `/clear`。

**涉及位置**

- `internal/tui/commands.go:857`
- `internal/tui/state.go:12`（`resetTranscriptState`）

**建议测试**

- `/clear` 后持久化历史仍存在。
- `/clear` 不取消活跃 Run，不丢弃 Agent/历史。
- `/clear` 不丢弃 pending input resources，不修改 composer 草稿。
- `/clear` 不改变 active skills、用量统计和 paste marker 状态。
- 仅 TUI transcript/视图被清空。
- 活跃 Run/审批/问题期间 `/clear` 被现有命令门禁拒绝（`processInput` 的 `run/isThinking/hasPendingSubmissions` 分支），不会清渲染或取消 Run。

---

### 14. 编辑器区分逻辑行和视觉行

**问题**

历史导航按逻辑缓冲行判断，而编辑器按视觉行渲染。长行自动换行后，Up 可能进入历史输入，而不是移动到上一个视觉行。

**推荐方案**

- Editor 增加：
  - `CursorDisplayPosition(width)`
  - `MoveVisualUp(width)`
  - `MoveVisualDown(width)`
- 只有在“第一视觉行”时才进入输入历史。
- 自动换行内部移动时，不触发历史导航。

**涉及位置**

- `internal/tui/app.go:1280`
- `internal/tui/components/editor/editor.go:149`

**建议测试**

- 长行换行后 Up/Down 在视觉行间移动。
- 第一视觉行的 Up 才进入历史。
- 历史浏览后能恢复原草稿。

---

### 15. 其他修复

#### 在线模型请求代次

问题范围（评审收窄）：`handleOnlineModelsLoaded` 已有 `auth.Open`/`ProviderID` 守卫，关闭重开、切换 provider 的简单场景已覆盖；真实缺口是同 provider 并发重复拉取（重开后再次 fetch、A→B→A 快切时旧结果覆盖新结果）。

- 增加 `fetchGeneration`。
- 每次发起拉取、关闭对话框或切换 provider 时递增。
- `onlineModelsLoadedMsg` 携带代次，只应用当前代次结果。

涉及位置：`internal/tui/auth_online.go:18`

#### Cron 错误处理

- 检查 `cronStore.Update` 的返回值。
- 保存失败时显示错误，不输出成功状态。

涉及位置：`internal/tui/commands.go:482`、`495`、`523`（`cronStore.Update` 返回值被忽略处）

#### i18n

- 模型和环境对话框接入 translator。
- 移除硬编码英文标题、占位符、错误和键盘提示。

涉及位置：

- `internal/tui/model_dialog.go:36`
- `internal/tui/model_dialog.go:148`
- `internal/tui/env_dialog.go:145`

## 架构守卫与验证要求

- 第 1、2、9 项移动了 Run 持久化、决策和恢复边界，按 AGENTS.md 必须运行 `go test ./internal/architecture`，并补跨入口 contract tests（至少覆盖 TUI、CLI、WebUI/API、ACP、Channel，证明恢复与决策语义一致）。
- 落地范围跨包：`internal/tui`、`internal/agentruntime`、`internal/acp`、`internal/serve`、`internal/session`、`internal/dao`；R3 若采用方案 A 还涉及 `internal/stats`。
- 落地前必须全绿：`go test ./internal/tui/...`、`go test ./internal/agentruntime/...`、`go test ./internal/acp/...`、`go test ./internal/serve/...`、`go test ./internal/session/...`、`go test ./internal/dao/...`、`go test ./internal/config/...`、`go test ./cmd/mothx/...`、`go test ./internal/architecture`；R3 方案 A 另加 `go test ./internal/stats/...`。
- 对外可见的行为变化（多行粘贴、审批不清空排队输入、`/clear` 范围）需同步 `docs/en/changelog.md` 与 `docs/zh/changelog.md`。

## 负面风险应对手段

实现陷阱及其处理方式（三轮评审）。每项落地时按此执行，避免朴素实现引入回归。

### R1. P0-2 不得纯删除——改为共享层 lease-aware 再水化

纯删除会把清理推迟到首次 admission，期间僵尸 pending 决策残留。正确模式已存在于 ACP（`rehydrateSessionDecisions`，acp.go:5560），应提炼为共享 API 供所有入口复用：

1. `ExpiredDecisions` 终态化为 `timed_out`；
2. 仅在确认无活跃 Run（lease 检查）时把 pending 终态化为 `cancelled`；
3. 有活跃 Run 时只 `Rehydrate` 该 Run 的 pending records；
4. 全程持有 session mutation lease；涉及 Run 终态时复用 `ConvergeSessionRunRecoveryContext`，纯决策再水化走 session 受管事务边界。

session mutation lease 仅串行化决策再水化写入，不得作为 admission/cancellation 授权；执行所有权仍只由 fenced execution lease CAS 决定。

TUI `activateSession` 改调该 API，`recoverTUIOrphanedDecisions` 删除；Run 侧恢复仍由 admission 的 `RecoverOrphanedSessionRunContext` 负责，职责不混。ACP 的 `rehydrateSessionDecisions` 同批迁移到共享 API 并删除私有实现，避免形成两套再水化逻辑。

### R2. P0-4 所有退出等待必须有界，且超时后不得与关库/重启重叠

`waitForRunFinalization` 现为无界 `runFinalizeWG.Wait()`（input.go:262），照搬进 `/reload` 会引入挂死风险。更关键的是：`reexecFresh`（main.go:1060）是 `exec.Command` 启动子进程并 `cmd.Run()` 等待，不是 `syscall.Exec`；因此超时后若跳过关库直接 reload，旧进程仍存活并持有 DB 句柄，会与新进程重叠。

处理：

- 先让终态写本身可取消：finalization/DB 写携带 deadline，超时后返回并 join goroutine，而不是只限时等待、放弃仍在写的 goroutine；`FinishDurableWithRetry` 已接受 ctx，`tuiRun.finish` 去掉 `context.Background()` 即可接入；
- `finalizeForShutdown(reason, deadline)` 各阶段共享一个总 deadline（参照 Router 激活的 5s 有界等待），打印队列排空同样有界（P1-10）；
- `finalizeForShutdown` 只返回 `completed`/`timeout` 结果；是否关库、退出或 reexec 由 `cmd/mothx/main.go` 决定，TUI 不直接 `os.Exit`、不启动子进程，保持 shutdown/进程生命周期 owner 单一；
- 正常完成：main 沿用 `cleanup + CloseDatabases`；reload 再走 `reexecFresh`；
- 超时未完成（异常逃生通道，仅在已请求取消且写操作带 deadline 后启用）：main 跳过显式 `CloseDatabases`；`/quit` 直接退出，下次启动由 `RecoverOrphanedRuns` 兜底；`/reload` **不得启动子进程**，退出到终端并告警“reload 未完成，请手动重启”。正常路径仍必须走 `SessionRuntime.Shutdown`，不得把超时逃生通道当常规清理路径；
- `printOnce`/`printStop` 不可复位，留在旧进程会丢失滚动输出且 `finalizeForShutdown` 已清空运行态，不作为默认方案；若必须自动 reload，需平台特定的进程替换/交接（`syscall.Exec` 仅 Unix，Windows 需握手），另案实施；
- 测试钉住：超时路径不与 `CloseDatabases`/reload 子进程重叠。

### R3. P0-1 compaction/systeminit 的 Run 污染——二选一，先定案再动工

- 方案 B（本次默认，低成本）：compaction 走 admission/协调器串行化但不建 Run 行，显式豁免并文档化取消与终态语义。已确认 `SubmissionCoordinator.Submit` 只要求 runID/admit/runner，`AcquireExecutionAdmission` 只认 session lease，不要求 Run 行，方案可行。实际 `CompactForced` 调用放在 shared Runtime 的 submission runner 中，TUI 只提交 kind 并渲染事件，不得在 TUI 内直接包一个调用 Agent 的 closure。
- 方案 A（仅当产品要求 compaction 进入 Run 历史时另案实施）：`SessionRun` 现无 kind/type 字段，需 schema migration；不得复用 `Source` 承载 kind（`responses_background` 等 Source 已有恢复语义，会污染过滤）。run 列表、`internal/stats`、后台回放按 kind 排除。
- ESM 续跑默认保持 FIFO。`SubmitPolicy` 目前只有 `QueueBehindLocal`/`WaitForExternal`，没有优先级能力；若要空闲插队，需另行扩展协调器并补跨入口测试，不在本次改动内，也不得回到 check-then-act。

### R4. P1-8 resume 竞态错误分类

- `run.resume()` 错误分类：对“execution is not active / not waiting”类哨兵错误静默忽略（可定义 `ErrExecutionNotActive`），其余显示可重试；
- 与 `finishApproval` 的 `_ = a.run.resume()` 统一成同一 helper，避免两处行为漂移；
- 测试钉住：回答后立即 abort 的竞态不产生假错误。

### R5. P1-9 两步迁移，幂等注册

- 先新增 `RegisterWithPersist(request, persist)`（与 `ResolveWith` 同款 persist-hook），旧 `Register` 作为命名迁移桥接保留；owner 为 `internal/agentruntime` DecisionService owner，removal condition 为下列调用点全部迁移且 architecture guard 拒绝旧 API；
- 逐入口迁移：TUI → Serve → channels → ESM worker，每迁一个跑对应 contract test；迁完后 architecture guard 禁止新调用旧 `Register`；
- 顺序定为“先持久化、后注册内存”，失败即不注册，免去补偿 event；`session_run_events.id` 已有 UNIQUE 约束，但 `InsertRunEvent` 是普通 INSERT，重复会报错。需在 DAO/session 层补 conflict 语义：同 ID 同 payload 视为成功，同 ID 不同 payload 报错；不能只靠内存查重；
- channels `registerChannelDecision` 忽略错误的问题随迁移一并修复（错误须 log 并阻断）。

### R6. P1-6 异步结果校验会话归属

- 异步 cmd 启动时捕获 sessionID（参照 `submitForeground` 的会话身份捕获），完成消息 `clipboardImageReadyMsg` 携带，Update 中不匹配即 `DiscardInput` 释放资源；
- 会话切换路径（`dropAllQueuedInput` 所在）同时丢弃未完成的剪贴板 prepared input；
- 超时/失败分支显式关闭 clipboard stream。

### R7. P1-5 / P2-13 行为变化先定案、后落地

- 拒绝工具后排队 Prompt 继续执行（推荐，与 Serve/channels/ACP 一致），或提供“拒绝并清空队列”显式动作；不得恢复静默清空；
- `/clear` 严格只清 TUI 渲染：不取消活跃 Run、不重置 Agent/技能/用量、不丢待提交附件；可提示“仍有 N 个待提交附件”，避免用户误以为视图清理会丢掉资源；
- 两项均写入双语 changelog，测试钉住语义。

## 推荐实施顺序

1. 统一执行入口，覆盖 `/systeminit`、`/compact`、ESM（含 `/compact` 的 Run 语义决定）。
2. 修复恢复与决策生命周期，避免跨进程误取消和 Agent 卡死。
3. 修复多行粘贴命令与 `/reload` 高风险操作。
4. 先做第 5 项（批准工具不清空排队输入，一行改动），再修剪贴板、环境配置和打印退出。
5. 最后处理后台回放、Mailbox 隔离、编辑器导航和 i18n。

## 当前验证状态

- `git diff --check` 通过。
- `go test ./internal/tui/...` 已尝试。
- `internal/tui/i18n` 和 `internal/tui/statusline` 通过。
- 主 TUI 包因依赖下载超时未能完成测试，沙箱外执行不可用。
- 评审回写（2026-12-03）：15 项问题定位已逐条对照 HEAD `f85d9aaa` 核实属实；`go vet ./internal/tui/` 通过。落地前仍需补齐“架构守卫与验证要求”。
- 二次核对（2026-12-03）：15 项处理方案逐条评估通过，并回写 6 项修正——P0-3 换行判断作用于裁剪后字符串、P1-8 以 DecisionRecord 为排队判断并补实测证据、P1-9 复用 persist-hook 模式、P2-11 标注 session 层实现成本、P2-15 问题范围收窄、行号校准。
- 三轮核对（2026-12-03）：跨入口影响面（Serve/channels compaction、A2A 生命周期 bypass、决策注册多入口复制）与 7 个负面风险已核对，应对手段见“负面风险应对手段”。
- 四轮 review（2026-12-03）：修正 R2 超时后关库/reload 子进程重叠漏洞（`reexecFresh` 非 `syscall.Exec`），消除 P0-1/R3、P0-2/R1 的表述冲突，补齐跨包测试矩阵与持久化层幂等要求。
- 五轮代码核对（2026-12-03）：确认 R3 方案 B 可行、EventRecord 带 RunID、InputStream.Reader 可关闭、FinishDurableWithRetry 接受 ctx、事件 ID 有 UNIQUE；修正 R2 默认超时策略（退出而非留旧 TUI，`syscall.Exec` 仅 Unix）、R3 默认方案与 SubmitPolicy 能力、R5 conflict 语义、P2-12 终态消息校验。已知剩余代价均为显式行为取舍，无未缓解的正确性回归。
- 六轮语义确认（2026-12-03）：用户确认 `/clear` 仅用于清理 TUI 渲染，不是语义清会话；据此扩大第 13 项修复范围，移除 `resetAgent`（会取消活跃 Run）、技能/用量/paste 状态等所有运行态副作用。
- 七轮哲学核对（2026-12-03）：对照 AGENTS.md 核实 one core/one runtime、thin adapters、one owner、no compatibility bypasses、coordinated shutdown 等不变量；补 A2A/R5 迁移桥接 owner/removal、R2 main 进程生命周期归属、R3 Runtime runner 归属、R1 mutation lease 非授权说明，以及 cmd/config 测试。
- 实施回写（2026-12-03）：15 项已全部落地。统一入口：`/systeminit`、`/compact`、ESM 续跑均经 `submitAgentOperation` 走 SubmissionCoordinator+admission，系统操作与 compaction 一样不新建 Run 行（避免污染 Run 历史/统计），Serve/channels compaction 持执行租约。决策：`DecisionService.RegisterWithPersist` 落地并迁移 TUI/channels/ESM worker；Serve 因 approvalMu 自死锁约束采用“注册/持久化失败即解阻塞”的适配，未引入 persist hook；共享 `RehydrateSessionDecisions` 落地，ACP 通过 `WithWriteLease` 钩子保留 mutation lease 且仅在确有写入时获取（修复了无决策会话被误恢复的回归）。/reload：`finalizeForShutdown` 有界等待 + main 持有超时后的关库/reexec 决策。回放：新增 `session.GetRunMessages`（EventRecord.RunID）；重叠 Run 用例因 `session_runs.session_id` UNIQUE 不可构造，RunID 过滤由 session 层测试覆盖。R5 补充：`BuildDecisionEvent` 的事件 ID 每次写入新生成，DAO UNIQUE 无法承担去重，重复由 DecisionService 查重与回滚阻止，因此未新增 DAO conflict 语义。
- 验证（2026-12-03）：`go test` 全绿——internal/tui、agentruntime、acp、serve、session、dao、config、cmd/mothx、architecture（新测试文件按既有模式补文档化 allowlist 条目）。双语 changelog 已更新（Unreleased）。

## 2026-12-08 追加审查与修复

- TUI 恢复会话时按 Markdown 渲染历史回复，可立即使用 `/btw` 追问或用 `/compact` 压缩历史。`/sessions set` 和 `del` 按解析后的完整 ID 保护当前会话，帮助和补全已列出 `fork`。
- `/allowautoedit` 和 `/alloweditpath` 在保存成功后才更新生效权限，`/allowautoedit` 会拒绝无效作用域。`/cron run` 调用调度器立即执行。`/env list` 打开变量列表，`set`、`unset` 和 `clear` 可直接修改配置。
- `subagent_spawn` 在 yolo 父代理下收到 agent 模式请求时继承 yolo，专家成员声明的能力上限仍然生效。省略工作目录时优先采用成员固定目录。首轮提交失败会释放子代理名额，`subagent_wait(handle)` 在通知已读后仍可返回待回答的问题。

已补充历史 Markdown、会话 ID 前缀保护、子代理调度、权限保存失败及环境变量参数的回归用例。当前环境缺少 Go 工具链，本轮用例尚未运行。
