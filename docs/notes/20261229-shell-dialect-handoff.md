# 2026-12-29 Shell 多方言审核交接

**已完成第 01、02 项。下次从第 03 项 PowerShell 独立语法模块继续。** 先在两个仓库执行 `git status -sb`，核对下列工作区变更是否已带到当前机器。

## 版本和工作区

- MothX 当前基线为 `58c402ed`。第 01、02 项的 6 个文件尚未提交，换机器时需同步 `go.mod`、`go.sum`、`internal/agentruntime/shell_ast_test.go`、`internal/agentruntime/shell_dialect_linux_test.go` 和中英文 `docs/{zh,en}/changelog.md`，另带上本交接文档。
- `../mothx-ast` 已发布 `v0.0.5`，远端标签与提交 `bf3192a` 一致，Schema 1.3.0。MothX 已通过 Go Modules 接入正式版本。AST 侧记录见 `docs/notes/2026-12-29-20-fish-ksh-literals.md`。
- 历史提交 `d05d66ad` 引入单次调用的 ShellAnalysis、执行前复验和阻塞定位，`2bfeac64` 修复多方言普通命令重复审批。`58c402ed` 修复压缩用量测试的固定阈值和邮箱测试的双重超时竞争，两项均已通过全量回归。

## 已验证的基线

第 01 项的 `TestShellDialectWorkflowMatrix` 覆盖七种方言，每种 9 个日常场景。测试分别记录 Agent 审核和 CLI 硬拦截，并检查 Cron、微信、飞书、Unknown。审核次数包含可交给独立审核器的请求。

| 方言 | v0.0.4 需审核 | v0.0.5 需审核 | v0.0.5 CLI 拦截 |
|---|---:|---:|---:|
| Bash、Sh、Ash、Zsh（各） | 0 | 0 | 0 |
| Fish、Ksh（各） | 6 | 3 | 3 |
| PowerShell | 3 | 3 | 3 |

第 02 项为 Fish 增加独立字面量解码，Ksh 复用 POSIX 引号规则。带引号的 Go 测试筛选参数、空格文件名和中文路径已通过。两种方言的变量、命令替换和通配符继续按动态行为处理。剩余三类场景是只读管道、工作区输出重定向、切换目录后列文件。

- AST 的 `make release-check` 通过，覆盖 1095/1095 条语句、1435 棵 AST、80216 次 fuzz。
- MothX 的 `go mod verify`、架构检查、定向竞态测试和根模块 `make test` 通过。Linux 标准沙盒实际验证 PowerShell 7.7.1、Fish 4.0.2、Ksh 93u+m，覆盖普通读取、读取 `项目 说明.txt`、成功链和失败短路。Windows PowerShell 5.1、Windows 原生 PowerShell 7、macOS、SSH 和 exec-server 多方言仍待专项验证。

## 第 03 项接手步骤

1. 在 `../mothx-ast` 阅读 AGENTS.md、powershell.go、dialect.go、command.go、word.go 和 powershell_test.go。现有模块已识别调用运算符、点源、引号、部分转义、参数展开和停止解析标记。
2. 先补管道和 ScriptBlock 的解析用例。以 `Get-ChildItem ./src | Where-Object { $_.Extension -eq '.go' } | Select-Object Name` 为只读样例，另将末段换成 `Remove-Item` 作为静态审核对照。检查嵌套操作 ID、作用域、原文范围和动态目标。带删除影响的样例仅用作测试数据。
3. 在 AST 侧区分命令参数模式和表达式模式，逐步补齐 ScriptBlock、对象管道、命名参数、位置参数、开关参数和 Provider 路径。结构变动同步 Schema、版本、双语说明和测试。运行 `make release-check` 后按已有授权发布 mothx-ast。
4. 在 MothX 的 `internal/agentruntime/shell_ast.go` 和 `tool_policy.go` 消费结构化事实。核对 `routineDialectCommand`、`simplePowerShellRead`、`shellGuard` 及独立审核证据。仅在验证具体场景后更新矩阵预期。

每个工具调用由原生 Shell 完整执行一次。AST 静态分析潜在操作，Runtime 按操作核对授权并对整次调用做决定。保留条件短路、管道、工作目录和环境依赖。执行前拒绝时由 Agent 重新规划。TUI 只显示真实执行状态，Runner 不拆分命令或生成逐段执行事件。保持现有隔离、网络和一次性授权边界。

## 复测与后续顺序

在 MothX 根目录运行以下检查，确认本机安装的解释器对应子测试实际运行。

```sh
go test -race -count=1 -v -run 'TestShellDialect|TestInstalledShellDialects|TestPowerShellApproval|TestShellAST' ./internal/agentruntime
go test ./internal/architecture
make test
```

后续按原计划推进。04 统一 AST 语义输出，05 完善操作影响识别，06 优化日常操作审批，07 改善无人值守任务恢复，08 完善依赖与结构化恢复信息，09 优化 TUI 长命令和历史回放，10 补齐多平台真机回归。
