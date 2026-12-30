# 2026-12-29 Shell 多方言审核交接

**第 01、02 项已提交。第 03 至 10 项在 MothX 工作区，已接入正式版 `mothx-ast v0.0.6`。** 第 10 项记录各主机实际运行的检查。第 01 至 06 项保留当时的基线与候选版对照数据。

## 版本和工作区

- MothX 第 01、02 项和首版交接记录已随 `8474709d` 提交。第 03 项开发时主仓基线为 `89005aa0`。换机器前检查 `git status -sb`，保留 `internal/agentruntime/`、`internal/sandbox/` 和 `internal/tui/` 的新文件。
- [mothx-ast v0.0.6](https://github.com/startvibecoding/mothx-ast/tree/v0.0.6) 对应 `b974293`，Schema 1.4.0。后续 `3857a2f` 补充按已发布标签复测的工作流。MothX 已更新 `go.mod`、`go.sum`，移除 Schema 1.3.0 控制输入与 CR 兼容分支。以下主仓复测均使用 `GOWORK=off`。
- 历史提交 `d05d66ad` 引入单次调用的 ShellAnalysis、执行前复验和阻塞定位，`2bfeac64` 修复多方言普通命令重复审批。`58c402ed` 修复压缩用量测试的固定阈值和邮箱测试的双重超时竞争，两项均已通过全量回归。

## 第 01、02 项的历史基线

第 01 项的 `TestShellDialectWorkflowMatrix` 覆盖七种方言，每种 9 个日常场景。测试分别记录 Agent 审核和 CLI 硬拦截，并检查 Cron、微信、飞书、Unknown。审核次数包含可交给独立审核器的请求。

| 方言 | v0.0.4 需审核 | v0.0.5 需审核 | v0.0.5 CLI 拦截 |
|---|---:|---:|---:|
| Bash、Sh、Ash、Zsh（各） | 0 | 0 | 0 |
| Fish、Ksh（各） | 6 | 3 | 3 |
| PowerShell | 3 | 3 | 3 |

第 02 项为 Fish 增加独立字面量解码，Ksh 复用 POSIX 引号规则。带引号的 Go 测试筛选参数、空格文件名和中文路径已通过。两种方言的变量、命令替换和通配符继续按动态行为处理。剩余三类场景是只读管道、工作区输出重定向、切换目录后列文件。

- AST 的 `make release-check` 通过，覆盖 1095/1095 条语句、1435 棵 AST、80216 次 fuzz。
- MothX 的 `go mod verify`、架构检查、定向竞态测试和根模块 `make test` 通过。Linux 标准沙盒实际验证 PowerShell 7.7.1、Fish 4.0.2、Ksh 93u+m，覆盖普通读取、读取 `项目 说明.txt`、成功链和失败短路。后续平台验证见第 10 项。

## 第 03 项 PowerShell 解析与审核

1. 默认依赖与本地候选版均支持 `Get-Content README.md | Select-String install` 和 `Get-ChildItem ./src | Select-Object Name`。矩阵中每种方言各 9 个日常场景，PowerShell 需审核和 CLI 拦截均从 3 次降到 2 次，剩下工作区输出重定向、切换目录后列文件。Fish、Ksh 各为 3/3，Bash、Sh、Ash、Zsh 各为 0/0。
2. 本地 `mothx-ast` 候选版使用 Schema 1.4.0。解析器区分参数和简单表达式，标记常见参数、开关及路径形态，遍历 ScriptBlock 时保留原文范围、父子 ID 和作用域。详见 AST 仓库 `docs/notes/2026-12-29-21-powershell-script-blocks.md`。
3. 联调版在标准沙盒中通过 `Get-ChildItem ./src | Where-Object { $_.Extension -eq '.go' } | Select-Object Name`。Runtime 只认可已知来源、单个文件属性与带引号静态值的 `-eq` 或 `-ne` 比较。动态路径、额外命令、重定向、未知参数及其他复杂表达式继续审核。正式依赖在花括号处报告语法不支持，Agent 送审，CLI 执行前拦截。
4. 将上例末段换成 `Remove-Item` 的静态对照中，联调版把 `filesystem.delete` 定位到 `op-1.3`，并将管道传入的目标标为动态。Agent 送审，CLI 执行前拦截。审核证据保留筛选表达式及其父级，展示截断到 16 项后仍核对全部嵌套操作的授权。删除和推送样例仅作静态测试数据。
5. 复测发现单独的 CR 会让旧解析器漏掉注释后的命令。Runtime 在 Schema 1.3.0 下将这种输入送审，候选版能按实际命令逐项评估。两版都通过 CRLF 只读管道用例。

每个工具调用由原生 Shell 完整执行一次。AST 静态分析潜在操作，Runtime 按操作核对授权并对整次调用做决定。保留条件短路、管道、工作目录和环境依赖。执行前拒绝时由 Agent 重新规划。TUI 只显示真实执行状态，Runner 不拆分命令或生成逐段执行事件。保持现有隔离、网络和一次性授权边界。

### 第 03 项验证与复测

- AST 仓库 `make release-check` 通过。主仓 `GOWORK=off go mod verify`、`go vet ./internal/agentruntime` 和 `go test ./internal/architecture` 通过。两种依赖下的定向竞态测试均通过。Linux 标准沙盒实际运行 PowerShell 7.6.11（默认依赖 5 个场景，候选版 6 个）、Fish 4.0.2 和 Ksh93 1.0.10（各 4 个）。对象筛选测试验证只输出匹配的 Go 文件，每次调用各有一对开始和结束事件。
- 联调版根模块 `make test` 首次以 `-p=3` 运行时，`internal/serve/openaiapi` 在 `TestSubmitRunRejectsWhenSharedRuntimeLockIsHeld` 期间出现 `fatal error: fault`。该用例单独带竞态检测连跑 3 次通过，改用 `-p=2` 重跑全量 59 个包通过，部分命中缓存。崩溃原因尚未确定。
- 补齐行尾处理后，联调版 CLI 构建通过。再次并行回归时，Cron 的 `TestUserVisibleJobsHidesMaintenanceFromEveryUserSurface` 在清理临时目录时报告目录非空，Serve 的 `TestListPersistedSessionsSearchReadsEventStoreOnce` 期间出现 Go 进程段错误。两个用例分别带竞态检测连跑 3 次通过，两个包串行复测均通过。最终 `GOFLAGS=-p=1 make test` 通过 59 个包，56 个命中缓存。上述间歇性故障原因待查。

## 第 04 项七种方言的语义输出

- 候选版的 `Analyze` 和 `WalkOperations` 共用操作编号和动态值判定。摘要中的 `ID`、`ParentID` 可定位到同一棵树上的管道、命令、重定向和替换。变量、循环输入、分支匹配对象以及无法静态解码的命令词和普通重定向目标均保留不确定性。详见 AST 仓库 `docs/notes/2026-12-29-22-review-semantics.md`。
- Runtime 在两种依赖下都为 `shellSyntax.actions` 补充命令段 `segment`、管道位置 `stage`、前置连接符 `connector` 和调用或重定向操作符 `operator`。前两个字段从 1 开始计数。单命令的连接符附在该操作上，多命令的连接符附在管道上。审核器通过 `dynamicCommand` 区分命令名和参数的不确定性。结构化证据只保留定位信息、语法和状态，具体参数从原始请求读取。
- 七种方言都验证了嵌套管道、UTF-8 范围、条件连接及重定向。静态样例中，第 18 个命令段的受保护操作仍可定位到 `op-17.2`，即使审核展示只保留前 16 项。PowerShell 只读筛选表达式保留作用域，末段的删除对照仍对应第三段。日常场景审核与 CLI 拦截计数见第 03 项。
- `make release-check` 通过，覆盖 1170/1170 条生产语句，校验 1438 棵 AST，模糊测试执行 24435 次。两种依赖下的定向竞态测试及联调版 `go vet ./internal/agentruntime` 均通过。Linux 标准沙盒实际运行了 PowerShell、Fish、Ksh。
- 主仓 `GOWORK=off go mod verify`、联调版 CLI 构建和 `go test ./internal/architecture` 通过。联调版根模块使用 `GOFLAGS=-p=1 make test` 串行跑竞态回归，59 个包通过，其中 46 个命中缓存。Runtime、Cron、Serve、消息渠道、OpenAI API 和 TUI 均实际运行通过。

## 第 05 项操作影响识别（2026-12-30）

- Runtime 在 `shell_impact.go` 生成 `shellSyntax.impacts`。同一 `operationId` 可关联多个潜在影响。每项以 UTF-8 字节范围 `[start,end)` 指向原始参数或整个命令。以 `cp -- '中文 源' '目标 文件'` 为例，审核器分别看到源文件读取和目标写入。`mv` 标记源路径删除和目标写入。遇到无法确定参数归属的文件选项时，审核器会看到整段范围和动态标记。
- `<` 标记读取，`<>` 同时标记读写，PowerShell `*>` 和 `*>>` 标记写入。每项关联重定向自身的操作 ID。文件描述符复制、关闭、here-document 和 here-string 只保留语法证据。
- `inputOperationId` 指向同一管道的直接上游。候选版中 `Get-ChildItem ./src | Where-Object { $_.Extension -eq '.go' } | Remove-Item` 的删除操作为 `op-1.3`，动态目标来自 `op-1.2`。两版均验证了 `xargs`、`tee`、标准输入上传、输入重定向和嵌套后台管道。审核证据最多展示 16 项影响，超限时继续逐项核对受保护操作和审计 ID。
- Git 沿用 `gitInspection` 和 `commandEffect`。常见本地变更标为 `git.write`，`fetch`、`pull`、`clone` 同时标出潜在传输。`curl`、`wget` 和 PowerShell Web 请求可分别标记文件读取、上传和响应写入。删除、上传和推送示例使用静态命令文本验证。
- 修复了 `find . '(' -type f ')' -delete` 在无人值守检查中漏掉删除动作的问题。检查范围覆盖 AST 划定的整条命令。CLI、Cron、微信、飞书和 Unknown 的执行前拦截记录与审核证据指向同一操作 ID。
- 默认依赖和候选版均通过 Shell 定向竞态测试，包括 73 个操作影响表驱动子用例，以及后台管道、分组删除拦截、证据截断和审核请求序列化测试。Linux 标准沙盒在两版下实际运行了 PowerShell、Fish 和 Ksh。9 个日常场景中，Fish、Ksh 各需审核和 CLI 拦截 3 次，PowerShell 各 2 次，其余四种方言均为 0 次。
- 默认依赖下 `internal/agent`、`internal/tools`、`internal/agentruntime` 的审批、策略和沙盒定向竞态回归通过，覆盖过期、接管、取消、一次性授权、策略与目标变化、拒绝后继续执行。`go test ./internal/architecture`、联调版 `go vet ./internal/agentruntime` 和 `git diff --check` 通过。本轮验证范围为定向回归，根模块全量结果见第 04 项。

## 第 06 项优化日常操作审批（2026-12-30）

`TestShellDialectWorkflowMatrix` 在每种方言下校验 9 个日常场景，覆盖 Agent 审核和 CLI、Cron、微信、飞书、Unknown 的执行前检查。表中每格依次记录需审核次数和 CLI 拦截次数。

| 方言 | 第 05 项 | 第 06 项 |
|---|---:|---:|
| Bash、Sh、Ash、Zsh（各） | 0 / 0 | 0 / 0 |
| Fish、Ksh（各） | 3 / 3 | 0 / 0 |
| PowerShell | 2 / 2 | 0 / 0 |

- Runtime 在 `shell_routine.go` 按完整 AST 逐段核对命令。Fish、Ksh 支持 `cat README.md | grep install`，后续 `grep` 仅从管道读取，使用静态模式和已知开关。
- Fish、Ksh 和 PowerShell 支持将常规 Go 构建或测试输出重定向到单个静态相对路径。切换目录只覆盖成功后列出该目录的两步调用，例如 `cd src && ls`、`Set-Location src && Get-ChildItem`。路径检查只使用参数文本，执行主机的沙盒负责实际文件访问控制。
- 新增场景在 Agent 模式下需要启用隔离才可跳过审核。测试覆盖显式黑名单、动态和越界目标、受保护目录、额外写入、删除、上传和推送。即使前 16 项已占满审核展示，后续 `git push` 的执行前拦截与受保护操作仍指向同一个操作 ID。
- `v0.0.5` 和本地 `v0.0.6` 候选版均通过定向竞态测试。Linux 标准沙盒实际运行了 PowerShell、Fish 和 Ksh，验证管道输出、带中文和空格的日志文件内容、子目录列表和每次调用的一对起止事件。默认依赖下 `internal/agent`、`internal/tools`、`internal/agentruntime` 的审批、策略和沙盒定向竞态回归通过。`go test ./internal/architecture` 和候选版 `go vet ./internal/agentruntime` 通过。

## 第 07 项无人值守安全续做（2026-12-30）

- CLI、Cron、微信、飞书和 Unknown 使用同一套执行前反馈。`TestShellUnattendedContinuation` 用模拟模型和工具核对含删除操作的调用，整条命令启动次数为零，随后独立测试执行一次，Run 正常结束。执行错误需要核对可能已产生的影响。
- 独立审核提交明确拒绝后，Agent 在当前 Run 内按解释器、策略、工作目录和参数摘要识别重复请求。重复请求收到单独的 `repeated_block`。超时或无效审核保留自己的原因。新用户指令清除记录，成员通知保留记录。`TestApprovalReviewSafeContinuation` 覆盖一次审核、重复提交和单独测试。

## 第 08 项依赖与结构化恢复（2026-12-30）

- Runtime 从同一棵 AST 提取 `execution_block.plan`。`segment` 从 1 开始，`start` 与 `end` 按分析源码的 UTF-8 字节范围 `[start,end)` 定位。最多返回 16 步，优先保留命中操作附近的步骤。`total` 和 `truncated` 提示展示范围。
- `conditionOn` 指向条件链前一个管道，`inputOperationId` 指向直接输入，输入重定向会覆盖管道输入。`cwdFrom`、`envFrom` 标记可能影响后续工作的状态变更，另标嵌套和后台步骤。这些字段仅供重新规划，后续调用单独核对权限。真实执行仍由原生解释器处理整条命令。

## 第 09 项 TUI 长命令与历史回放（2026-12-30）

- 长命令保留首尾和被拦截行附近的上下文。长管道可以按字节范围定位被拦截的阶段，展开详情和审批保留完整原文。中英文界面均覆盖多行、中文宽度及长管道。
- 会话通过独立的 `shellDialect`、`executionBlock` 记录方言与拦截状态。回放按同一批次内的调用 ID 配对。旧记录按已有结果展示，输出中的同名标记当作普通文本。历史行与新调用的 ID 匹配分离。

## 第 10 项多平台验证（2026-12-30）

| 环境 | 实际检查和结果 |
|---|---|
| Linux 标准沙盒 | Bash、Sh、BusyBox Ash、Zsh 5.9、Fish、Ksh、PowerShell 7.6.11 共 50 次命令调用通过，覆盖中文路径、短路、管道、重定向、切换目录、PowerShell 对象筛选及成对的起止事件。 |
| Linux 本地 exec-server | Runner v0.0.5 的按需和驻留模式下，系统 Bash、Sh 各通过 7 项。协议另接受系统路径的 Zsh。本机临时路径 Zsh、Ash、Fish、Ksh、PowerShell 均在绑定握手处被拒，工作区标记文件不存在。另验证了 PTY 审批和断线处理。 |
| Linux OpenSSH 回环 | 临时密钥、严格主机校验、固定子系统和真实 Runner。按需、驻留两种模式都使用 `/bin/sh`，覆盖中文路径、管道、Git 保护、取消、断线与防止重放。客户端与服务器运行在同一台机器。 |
| Windows 托管主机 | 检出 `b974293`，解析库 Go 测试及 Windows PowerShell 5.1、PowerShell 7 原生语法解析通过，分别验证 `&&` 的版本差异。 |
| macOS 15 Intel 托管主机 | 检出 `b974293`，解析库 Go 测试及系统 Zsh 5.9 的 `-fn` 静态语法检查通过。 |

AST 发布前 `make release-check` 覆盖 1170/1170 条生产语句、1438 棵 AST、65825 次 fuzz。初次标签工作流两次因 macOS ARM 主机容量不足取消。改用 Intel 主机后的 Windows 和 macOS 回归覆盖解析库与本机语法。MothX 端到端沙盒实测平台为 Linux。[原始标签检查](https://github.com/startvibecoding/mothx-ast/actions/runs/52579321591) · [正式标签原生复测](https://github.com/startvibecoding/mothx-ast/actions/runs/52586325871) · [主分支检查](https://github.com/startvibecoding/mothx-ast/actions/runs/52586326343)

### 主仓验收结果

- 七种方言各 9 个日常场景均为 0 次额外审核、0 次 CLI 拦截。五个无人值守入口的模拟续做、审批和沙盒定向竞态检查通过。使用本地 Runner 单独复测了 PTY、exec-server 和 OpenSSH 回环。
- 首轮竞态检查发现接收追加消息时重新赋值 `runCtx` 与取消监听冲突。修复后只在收到真实用户消息时清空本轮拒绝记录。渠道自定义钩子的原始反馈和托管执行的授权失效提示均通过复测。
- Go 1.27.5 下 `go mod verify`、`make build`、架构测试、Provider 测试、改动包的 `go vet` 与 `git diff --check` 通过。`go version -m bin/mothx` 确认构建使用 `mothx-ast v0.0.6`。根模块 `make test` 带竞态检测连续两轮通过 59 个包，最后一轮 56 个包命中缓存，TUI 重新运行并覆盖长命令摘要。

## 正式依赖复测命令

在 MothX 根目录运行。Linux 上将可用解释器加入 PATH。使用 `-v` 区分实际通过和因主机缺少能力跳过的用例。

```sh
export GOWORK=off
go mod verify
go test -race -count=1 -p=1 -v -run 'Shell|BashCommand|ApprovalReviewSafeContinuation|LoadHistoryMessages' ./internal/agent ./internal/agentruntime ./internal/tui
go test ./internal/architecture ./internal/provider/...
GOFLAGS=-p=2 make test
```

以下专项需要 Linux 非特权账户、可用的标准沙盒、OpenSSH 客户端、sshd 和私有运行时目录。二进制仅用于本地回归。

```sh
runnerDir=$(mktemp -d)
go build -o "$runnerDir/mothx-runner" github.com/startvibecoding/mothx-runner/cmd/mothx-runner
chmod 700 "$runnerDir/mothx-runner"
MOTHX_TEST_EXEC_SERVER="$runnerDir/mothx-runner" MOTHX_TEST_SSH_LOOPBACK=1 \
  go test -race -count=1 -p=1 -v -run 'TestInstalledShellDialects|TestExecServerShellDialects|TestPTYApproval|TestSSHTransport|TestExecServerRunnerIntegration|TestExecHost|TestSSHTarget' ./internal/sandbox ./internal/agentruntime
```
