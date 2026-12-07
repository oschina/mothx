# TUI 输入框移动光标时出现重复行

## 现象与原因

在 TUI 输入框内按上、下、左、右方向键移动光标时，屏幕上可能残留多行相同的输入文字。

`App.View()` 原先用 `lipgloss.JoinVertical` 拼接主视图。只要会话输出等组件中有一行超过终端宽度，拼接时输入框的每一行也会被补齐到同样的宽度。终端会把这些行再次折行，实际占用的屏幕行数就可能超过渲染器按换行符计算的行数。方向键触发局部重绘时，旧输入行因此可能留在屏幕上。

## 修复

在 `internal/tui/app.go` 的 `App.View()` 中，用换行符拼接组件，让各组件保留自己的行宽。终端宽度已知时，用 `xansi.StringWidth` 计算每行占用的终端列数，只对超宽行调用 `xansi.Hardwrap` 显式换行。这样，中文宽字符和 ANSI 样式都按显示宽度处理，渲染器也能看到折行后增加的行。

## 回归验证

`internal/tui/cache_test.go` 中的 `TestCursorRedrawWithWideTranscript` 使用 32 列视口、超宽中文会话输出和两行中文输入。它依次发送左、上、右、下方向键，每次都检查整帧各行宽度没有超过 32 列，且两行输入文字各出现一次。

运行命令为 `go test ./internal/tui -run '^TestCursorRedrawWithWideTranscript$'`。修复时 `git diff --check` 已通过。当前环境缺少 Go 工具链，回归测试和真实终端复测均待完成。
