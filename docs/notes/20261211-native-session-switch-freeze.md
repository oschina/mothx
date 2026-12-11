# MothX Native 连续切换会话卡死排查（2026-12-11）

> 症状：在 Native 中连续切换多个会话后，整个窗口卡死，界面不再响应。
> 范围：`native/internal/desktop` 侧栏分页投影；不改 ACP/Runtime 语义。

## 复现与根因

`sidebarView -> sessionList` 每帧都会调用 `ensureUngroupedPageLoaded()`，项目分支展开时
`projectBranchRow` 每帧调用 `ensureProjectPageLoaded()`。这两个 helper 的判定是：

```go
if page.Loaded || page.Loading { return }
go a.loadSessionScopePage(...)
```

而 `loadSessionScopePage` 失败时只清 `Loading`，**从不设置 `Loaded`**：

```go
page.Loading = false
page.Err = "读取会话分页失败：" + err.Error()
a.setSessionPage(page)
```

于是失败一次之后：

1. 下一帧 `Loaded=false && Loading=false` → 再次发起 `mothx/session/listAll`；
2. 该请求快速失败（ACP 子进程未连上/已退出/请求被拒都走这条路径）；
3. 失败回调 `dispatch` 里调用的 `repaint()` 让根视图再重建一帧 → 回到第 1 步。

这是逐帧自我重触发的重绘风暴。用无窗口 Tester 复现，一个纯本地失败页每帧都会再发一次请求：

```
iter 0: frame=2.6ms   repaints=5
iter 1: frame=669ms   repaints=1068
iter 2: frame=863ms   repaints=2091
...
iter 7: frame=2.3s    repaints=7682
```

每帧耗时随积压回调线性增长，主线程持续被占满，表现就是“切换几个会话后整窗卡死”。
切换会话本身只是让侧栏/会话目录反复重建，从而放大这个每帧重试；它并非触发条件本身。

## 修复

一次失败对该分支是**终止状态**，与转录「更早消息」失败的处理一致：

- `loadSessionScopePage` 的失败分支（请求错误、响应解码失败）额外设置 `Loaded = true`，
  保留 `Err` 供分支内显示；`client == nil` 也走同样的终止投影
  （`failSessionScopePage`）。自动补齐因此不会再重试。
- 新增 `retrySessionScopePage(key)`：显式重试。它会清空 `Err`、保持 `Loaded` 不变
  （避免和自动补齐竞争），并按失败的是首页还是追加页决定重取第一页还是同一个 cursor，
  已加载的行不会丢。
- 侧栏 `sessionPageFooter` 在出现 `Err` 时渲染「重试」按钮，并 `return`，不再同时显示
  “加载更多”，避免同一次失败对应两个入口。
- 增补英文翻译 `重试加载会话分页`。

## 回归防护

`native/internal/desktop/session_paging_failure_test.go`：

- `TestFailedSidebarPageRequestDisarmsAutomaticFill`：失败页必须是 `Loaded` 且保留错误，
  连续 10 帧的重绘次数保持在个位数量级；把 `page.Loaded = true` 去掉后该用例失败。
- `TestRetrySessionScopePageReArmsTheBranch`：显式重试清空终止错误。
- `TestFailedPageRendersRetryAction`：失败分支只渲染「重试」入口，点击后失败状态被清除。

## 验证

```text
cd native
go test ./internal/desktop -run 'TestFailedSidebarPageRequestDisarmsAutomaticFill|TestRetrySessionScopePageReArmsTheBranch|TestFailedPageRendersRetryAction' -count=1
go test ./...            # 全部通过（desktop 约 61s）
go vet ./...             # 通过
gofmt -l internal        # 干净
```
