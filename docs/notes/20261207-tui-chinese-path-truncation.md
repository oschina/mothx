# TUI 截断中文路径时出现乱码

## 现象与原因

状态栏显示较长的中文工作目录时，省略号后可能出现 `�`。原实现按 30 个字节判断路径是否过长，再截取最后 27 个字节。截取起点可能落在汉字的 UTF-8 编码中间，留下无效字节。一个常用汉字通常占 3 个字节、2 个终端显示列，因此恰好能放下的目录也可能被提前截断。

补全列表也有类似问题。可用宽度最多为 3 列时，原实现直接按字节截取行首，可能切断中文文件名。宽度更大时则按 Unicode 码点数截断，低估了汉字占用的列数。

## 修复

- 状态栏在 `internal/tui/render.go` 中按终端列宽判断。路径超过 30 列时，从左侧逐个移除完整字素簇，直到剩余路径最多占 27 列，再加上前缀 `...`。这样既能看清末尾目录名，也能保留完整字符。
- 补全列表在 `internal/tui/components/suggest/suggest.go` 中使用 `xansi.Truncate` 按显示列宽保留行首。需要截断时，宽度超过 3 列才添加后缀 `...`，更窄时直接显示能放下的完整字符。

## 回归验证

`TestFooterChineseDirectory` 覆盖恰好占满 30 列的中文目录，以及超宽后需要保留 `/a` 结尾的路径。`TestTruncateChineseFilename` 验证 `目录/文件名` 在 2 列和 7 列宽度下分别显示为 `目` 和 `目录...`。两个测试均已通过，可用以下命令复测。

```sh
go test ./internal/tui ./internal/tui/components/suggest -run '^(TestFooterChineseDirectory|TestTruncateChineseFilename)$'
```
