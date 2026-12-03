# MothX Native UI Tweaks PR 审查记录（2026-12-03）

- 审查对象：PR #13 `feat/ui-tweak`，合并提交 `ae949ef6`（first parent `d92ec8e0`，分支末端 `48a5d626`）
- 审查范围：`git diff ae949ef6^1 ae949ef6`，57 个文件，+2735 / −588
- 重点：拖拽附件入口、滚动自动分页、计划浮窗、弹层动效/Backdrop、侧栏 rail、Home 行为、偏好亮度
- 结论：方向和测试覆盖较好，无需回滚；本地构建与测试全绿。建议用一个 follow-up 修掉下面的 N-1、N-2、N-4，N-3/N-5 可顺带处理。

验证基线：

```text
cd native
go vet ./...                                             # 通过
go test ./...                                            # 通过（desktop 9.6s）
CGO_ENABLED=1 go test -race ./internal/desktop ./internal/kit
                                                         # 通过（desktop 61.5s）
go build -tags mygo_noinspector .                        # 通过
go tool mygo vet .                                       # 通过
gofmt -l native                                          # 仅 internal/i18n/i18n.go
```

## 修复状态（2026-12-03，未提交）

本轮小范围修复已落地，验证命令在下方“修复后验证”中。

| # | 状态 | 改动 |
|---|------|------|
| N-1 | 已修复 | `openHome()` 在 Home 草稿已显示时不再重置；新增 `TestHomeNavKeepsDraftWhileHomeIsAlreadyShowing`（去掉 guard 会失败）。 |
| N-2 | 已修复 | `autoloadOlderTranscript()` 接收 `*ui.Context`，请求启动/同步失败后调用 `c.Invalidate()`；新增 `TestAutoloadOlderTranscriptPaintsItsState`（去掉 Invalidate 会失败）。 |
| N-3 | 已修复 | 新增 `nativeTitleBarChromeHeight(bar)` 供 `titleBar()` 与 `nativePlanPanelTop()` 共用；新增 `TestTitleBarChromeHeightIncludesInsetAndBorder`。 |
| N-4 | 已修复 | `gofmt -w internal/i18n/i18n.go`；`gofmt -l native` 干净。 |
| N-5 | 已修复 | 同表面点击也把 `surfaceRow` 更新到最近点击行；新增 `TestSurfaceTransitionRemembersTheLastRowOnTheSameSurface`（去掉更新会失败）。 |

修复后验证：

```text
cd native
gofmt -l .                                               # 无输出
go test ./...                                            # 通过
go vet ./...                                             # 通过
CGO_ENABLED=1 go test -race ./internal/desktop ./internal/kit
                                                         # 通过
go build -tags mygo_noinspector .                        # 通过
go tool mygo vet .                                       # 通过
```

## 优先级总览

- P1：Home 导航重复点击清空未发送草稿/附件（用户数据丢失）。
- P2：滚动自动分页的 loading 行可能永远不显示；失败重试文案有同类风险。
- P3：计划浮窗定位少算标题栏 chrome；i18n map 未 gofmt；共享 Settings 表面的转场方向可能使用过期行号。

## 发现

| # | 级别 | 位置 | 问题 |
|---|------|------|------|
| N-1 | BUG | `native/internal/desktop/view_pages.go:31-43`、`app_session_flow.go:24-52` | `openHome()` 无条件调用 `resetNewChatDraft()`，会清空 `a.draft` 与 `a.attachments`。当用户已经在 Home 草稿里输入内容（或初始 `page==""` 的空会话草稿），再点一次已高亮的「首页」，草稿和附件直接丢失。`TestHomeNavStartsNewDraftWithoutChangingDirectory` 只覆盖了“从已有会话进入 Home 应重置”，没有覆盖重复点击。 |
| N-2 | SMALL | `native/internal/desktop/view_transcript.go:28-35,43`、`transcript_paging.go:206-230` | loading 行在 List 之前构建，而 `autoloadOlderTranscript()` 在 List 构建之后才设置 `a.transcriptLoading=true`。`List.Visible()/AtEnd()` 不会设置 `rt.consumed`，代码也没有 `c.Invalidate()`；若滚动动画恰在此帧结束，本次构建已错过 loading 行，而慢请求返回时回调先把 `transcriptLoading` 置回 false，用户可能完全看不到「正在加载更早消息…」。无客户端时同步写入的失败重试文案有同样的一帧延迟风险。 |
| N-3 | SMALL | `native/internal/desktop/view_plan.go:65-73`、`view_chrome.go:16-28` | `nativePlanPanelTop()` 在 Linux 使用 `nativeTitleBarHeightOther`（40），但标题栏实际高度是 `controlHeight + nativeResizeInset + nativeTitleBarBorder`（Linux 46、macOS 43、Windows 41）。Linux 上计划浮窗顶部会压进聊天 header 约 6px，其他平台约 1px。 |
| N-4 | SMALL | `native/internal/i18n/i18n.go` | PR 修改的 map 对齐块未按 gofmt 输出；`gofmt -l native` 只报该文件。后续 `make fmt` 会产生额外 diff。 |
| N-5 | NOTE | `native/internal/desktop/view_motion.go:131-146` | `syncSurfaceTransition()` 在 `name == surfaceKey` 时清掉 `navPress` 但不更新 `surfaceRow`。通过「应用设置」行进入 Settings 后，再在 Settings 里点「主角团」，`surfaceRow` 仍是 Settings 行；之后切去资料库时转场方向按旧行计算，与最后一次点击的行不一致。仅影响动效方向。 |

### N-1 Home 重复点击清空草稿

复现路径：

1. 启动后处于初始草稿（或显式进入 Home）。
2. 在 composer 输入文字、添加附件。
3. 点击侧栏已高亮的「首页」。

`openHome()` 仍会执行 `resetNewChatDraft(cwd)`，而后者会 `a.draft = ""`、`a.attachments = nil`。从“已有会话进入 Home 应开始新任务”的语义看，`openHome` 的重置是有意设计；但“已经停在 Home 草稿上再点 Home”没有理由重新初始化。

建议：

- 在 `openHome()` 开头判断当前是否已经显示 Home（`a.page == "home" && !a.settingsOpen && !a.historyOpen`），是则直接返回；或
- 重置前保留草稿/附件，只有离开非 Home 表面时才清空；至少补一个重复点击 Home 的测试。

### N-2 自动分页 loading 行的一帧问题

当前构建顺序：

```text
view_transcript.go
  ├─ 构建 18px 分页状态行（读 a.transcriptLoading）
  ├─ 构建 ui.List(...)
  └─ a.autoloadOlderTranscript()   // 这里才可能把 transcriptLoading 置 true
```

`transcript_paging.go` 的 `loadOlderTranscript()` 只改 shell 状态并启动 goroutine，不会请求新帧；MyGo 的 `DroppedFiles()` 会设置 `rt.consumed` 触发多 pass 重建，但 `List.Visible()/AtEnd()` 不会。于是：

- 轮盘/触控滚动若在自动加载触发后还有惯性帧，loading 行通常能显示；
- 拖动滚动条直接到顶并松手时，触发帧可能就是最后一帧，慢 RPC 返回前不会再绘制，loading 行不出现；
- 无客户端路径同步设置 `transcriptOlderFailed` 后，重试入口也可能要等下一次输入才出现。

建议：

- 给 `autoloadOlderTranscript()` 传入 `*ui.Context`，在 `loadOlderTranscript()` 真正启动请求后调用 `c.Invalidate()`；或把分页状态行改到触发逻辑之后构建。
- 补测试时不要只依赖 `ui.Tester.settle()`（它会因 toast timer 等额外多跑帧）；应断言“触发后单帧即可见 loading 行”或显式检查 `FramePending()`。

### N-3 计划浮窗顶部定位

标题栏高度由 `titleBar()` 自己计算：

```text
titleBar row height = controlHeight + top(nativeResizeInset on Linux) + nativeTitleBarBorder
Linux   = 40 + 5 + 1 = 46
Windows = 40 + 0 + 1 = 41
macOS   = max(42, bar.Height) + 1
```

`nativePlanPanelTop()` 只用了 40/42/`bar.Height`，少了 inset 与 border。建议抽一个 `nativeTitleBarChromeHeight(c)` 供 `titleBar()`、`nativePlanPanelTop()` 和 `nativePlanPanelHeight()` 共用，避免以后再次漂移。

### N-4 i18n 文件格式

`docs` 与代码行为无影响；执行 `gofmt -w native/internal/i18n/i18n.go` 即可。修改前 `ae949ef6^1` 的该文件是 gofmt clean 的，属于本次 PR 引入。

### N-5 共享 Settings 表面的方向状态

`nativeSurfaceOrder` 中 `experts`（5）与 `settings`（7）共享 Settings 表面，`navPress` 依赖点击行而不是目标表面。当前同表面点击只清 `navPress`，不刷新 `surfaceRow`，因此后续切换可能按旧行计算方向。建议在同一表面点击时也执行：

```go
if a.navPress != 0 {
    a.surfaceRow = a.navPress
    a.navPress = 0
}
```

## 复查通过 / 非问题

- 拖拽入口：`box.DroppedFiles()` 在文件 drop 时会设置 `rt.consumed`，引擎会重建 pass，附件 chip 能同帧出现，不存在“等下一次绘制”的问题。
- 文件夹拒绝、同名附件路径后缀、后到冲突重命名先前附件、删除后恢复裸名、重复路径去重、workspace 内 `resource_link` / workspace 外内嵌预算，均有针对性测试；`DroppedFiles` 自己消费事件，窗口 `OnFileDrop` 不会重复收同一 drop。
- 去除 300 条渲染窗口：MyGo `ui.List` 只构建可见行（`list.go:641+` 的 `buildList`），旧页前插通过 keyed anchor 保持阅读位置；现有 `TestScrollingToTopRequestsOlderTranscript` 验证了锚点不移动。极长会话的 `messages` 内存与 `ListState.sync` 的 O(n) 成本会随加载页数增长，但属于预期取舍，建议后续在真实超大 session 上做一次性能回归。
- `transcriptLoadingSession` / `clearTranscriptLoadingFor()` 覆盖了切换会话后迟到响应清理缓存 loading 标志；`TranscriptOlderArmed/Failed` 进入 snapshot，失败不会逐帧重试。
- Preferences 亮度：旧配置无该字段时默认为 1，读取时 clamp 到 [0,2]，保存/恢复与 veil alpha 映射均有测试。
- 10 个 `ui.DialogBase` 调用点统一迁到 `kit.Dialog`；`kit.Dialog` 用独立 scrim 层 + 弹簧缩放 + backdrop filter，关闭时退场副本仍会走 Exit，测试验证了开/关都会请求动画帧。
- `composerMenuOptions(c)` 全部调用点已更新；新文案、`向下还原`、`关闭计划进度`、分页失败文案均有英文翻译，i18n 扫描测试通过。

## Follow-up 拆分（已在本轮完成）

1. ✅ 修复 N-1，并补重复点击 Home 的回归测试。
2. ✅ 修复 N-2（invalidate），并补单帧 loading/retry 行测试。
3. ✅ 执行 `gofmt -w native/internal/i18n/i18n.go`。
4. ✅ 抽共享标题栏高度函数，修 N-3；顺手处理 N-5 的 `surfaceRow` 更新。
