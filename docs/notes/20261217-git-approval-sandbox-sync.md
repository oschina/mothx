# Git 审批与沙盒重构记录

更新时间：2026-12-18

设计取舍见[关于沙盒和审批的思考](../proposal/sandbox-and-approval-philosophy.md)。目标行为见[执行模式与审批方案](../proposal/execution-mode-and-ai-approval-proposal.md)和[沙盒架构方案](../proposal/sandbox-architecture-proposal.md)。本文保留问题演变、实测结果和剩余工作。

## 2026-12-18 交接：跨目录与构建缓存

**结论：主流程已接通，方案尚未全部验收。** 正常编译测试不应为写缓存打断用户，也不应因此开放整个 Home。确需越界时，Runtime 先检查硬限制，独立审核者再按用户原始意图核对具体目标和影响，Runner 只兑现这一次的权限。拒绝后检查已有副作用，继续可独立完成的工作，不自动重跑、不降级为 Yolo。

- **发布**：`mothx-runner v0.0.2`（`9feb9ef`）已推送 GitHub、Gitee，两个远端标签一致。MothX 的 `sandbox` 分支在 `aedb8d29` 基础上接入正式版本，无本地 `replace`；Go 校验库哈希、`go mod verify` 和 CLI `version` 均已核对。
- **跨目录**：文件工具按单文件申请；在另一项目执行用 `bash.workDir`，同一命令写多个项目用 `additionalWritablePaths`（最多 8 个已有目录）。审批同时展示命令、工作目录、额外目录和后台时限。默认 AI 代审，可关闭或接管。`cd` 不扩权，不写入长期规则，不与 Git 元数据审批合并。外部工作目录不继承原项目写权限。
- **构建缓存**：Runner 为隔离任务设置 `XDG_CACHE_HOME` 和 Go、Node、Python、C/C++、Zig、NuGet HTTP 等缓存变量；单次 `WorkDir` 不改任务默认目录。MothX 在相同 Run、后端、策略下复用普通命令的任务，结束或取消后等待使用者释放再清理。临时 Git 授权、外部命令和脱离 Run 的后台命令各自独立。未开放宿主通用缓存、依赖仓库、用户配置或凭据，显式环境覆盖仍受原有文件权限约束。
- **验证**：Runner `make check race cross` 通过；Linux `selftest` 17 通过、7 跳过、0 失败。只读沙盒实跑 `go test ./internal/env`、`npm cache verify` 和 Python 写入 `PIP_CACHE_DIR`。MothX 在可写缓存环境跑 `go test ./internal/agentruntime ./internal/sandbox ./internal/tools ./internal/serve/openaiapi ./internal/agent ./internal/architecture` 全部通过。Linux 真实 bwrap 下 `TestRunnerRunCache`、`TestRunnerCommands`、`TestExternalWritablePathsInSandbox`、`TestExternalCommandInSandbox` 等定向竞态测试通过；AI 允许与拒绝使用模拟模型。

- **原问题复测**：使用正式模块构建的 Runner CLI，在 Linux bwrap、`strict`、`enforcement: full` 下以只读项目和全新任务缓存执行上述六个包（`-p 5`）。六包全部通过，退出码 0，耗时 2 分 27 秒。`go env GOCACHE` 指向 `~/.cache/mothx-runner/tasks/<任务 ID>/cache/go-build`，没有给宿主 `~/.cache/go-build` 加写权限。沿用已有模块依赖，这不是全新依赖下载测试。

- **根模块回归**：本轮 `make test` 已结束，只有 `internal/serve/channels` 的 `TestRunAgentForwardsRealSubAgentEventsWithChannelSessionID/done` 失败。未重跑，原因尚未确认；下次先复核该用例。

**下次继续，按优先级：**

1. 普通仓库 `git_access` 仍按进程关闭 `ProtectGit`，优先验证和收紧嵌套仓库、额外可写根的范围。跨目录 Git 的单仓库限制不代表此项完成。
2. Windows 当前顺序是 `pwsh.exe` → `powershell.exe` → 内置 `busybox.exe` → `cmd.exe`，PowerShell 下可直接调用 `busybox.exe`。本轮只做 Windows/amd64 交叉编译；需要 Windows 真机验证 Shell、令牌权限、缓存清理和取消，macOS 也待实测。
3. 区分编译缓存与依赖下载。新 Run 仍是冷缓存，缺少依赖或工具硬编码用户目录时仍可能失败。下一步测离线依赖、长任务磁盘占用和异常退出后的残留，不能以放开整个 `~/.cache`、`~/.cargo`、`~/.gradle` 代替隔离。
4. 补后台恢复、子任务的授权来源、跨端接管和决议重放；用真实模型测普通开发误拒率和审批后仍无法执行的比例。沙盒保留宿主网络，文件隔离不代表防止所有外发。

## 前期结论

Linux bwrap 下普通仓库的单条、复合、多行提交和真实关联工作树的暂存加提交均通过。`-P` 可以无人值守地完成允许、拒绝和无效回复处理。关闭代审后，没有人工通道的 CLI 仍明确报错。

| 议题 | 当前实现 | 重构目标 |
|---|---|---|
| 产品边界 | SDK 执行 Bash，文件工具检查路径，设置界面移除 Strict 新选项 | 保留旧只读配置，继续核对多平台隔离 |
| 默认模式 | 普通会话未指定模式时使用 Agent，保留已写入的 `yolo` 和历史会话模式 | CLI、TUI、Serve/API、Web、ACP、Native、SDK 与 Runtime 一致 |
| 审批者 | 新安装与旧配置缺字段时均开启 AI 代审，显式 `false` 保留人工审批 | 所有入口使用同一全局偏好，用户可主动接管 |
| 审查结果 | `allow`、`deny`，无效回复、缺少证据和超时拒绝本次调用。TUI 和 Web 审批历史用中英文解释原因，审计保留原因码 | 拒绝后允许继续独立工作 |
| 常见操作 | 已识别简单 HTTP(S) 读取、单次 Git 元数据授权 | 核对复杂命令、其他仓库与额外可写根 |
| 用户意图 | 记录主循环的真实用户请求及后续补充，排除系统注入消息 | 验证后台恢复和派生任务的授权来源 |

## 初始问题（修复前）

在 Agent 模式批准 `git commit` 后，Git 仍报错：

```text
fatal: Unable to create '/home/free/src/opensac/.git/index.lock': Read-only file system
```

说明审批通过了工具调用，但执行时没有把对应的 Git 元数据写权限带入沙盒。

### 最初复现

使用临时仓库在真实 Linux bwrap 沙盒中复现，未触碰用户工作区。

| 场景 | 修复前结果 |
|---|---|
| Standard + 单条 `git commit -m "single"` | 正常提交，审批为 `git_access` |
| Standard + `git add file && git commit -m "compound"` | 只触发普通 `bash` 审批，`.git` 保持只读，提交失败 |
| Standard + 多行提交说明 `git commit -m 'title\n\nbody'` | 只触发普通 `bash` 审批，`.git` 保持只读，提交失败 |
| Strict + 单条 `git commit -m "strict"` | 审批为 `git_access`，但工作区仍只读，`.git/index.lock` 创建失败 |

### 当时的根因

1. `internal/agentruntime/tool_policy.go` 只有单条且可完整解析为 `git` 的命令才标记 `GitAccess`。复合命令、带引号或换行的命令退化为普通 Bash 审批，不会解除 `.git` 保护。
2. `internal/sandbox/runner.go` 在获得 Git 授权后只关闭 `ProtectGit`，没有处理 Strict 下工作区根目录只读的问题。此前以临时开放项目根处理，重构不再沿用这一产品设计。
3. `internal/sandbox/git.go` 的旧启发式 `GitAccessRequired` 按字符串扫描，不能准确描述复合命令的操作范围。

## 早期 Codex 对照记录

以下路径相对当时参考的 Codex 源码，仅说明设计来源。

- 按 shell 控制符分别评估命令段，参见 `codex-rs/prompts/templates/permissions/approval_policy/on_request.md`。
- 普通受限沙盒中的未知命令在 `OnRequest` 下不因未识别就弹窗，参见 `codex-rs/core/src/exec_policy.rs:873-956`。
- `for_approved_command` 计算获批命令的工作区及受保护元数据写权限，同时保留显式 deny，参见 `codex-rs/protocol/src/permissions/target.rs:45-95`。
- 区分带限制的提升和完全退出沙盒，参见 `codex-rs/core/src/tools/sandboxing.rs:261-294`、`codex-rs/core/src/tools/orchestrator.rs:214-245`。
- 沙盒拒绝后按策略决定是否重新申请提升，不能静默无沙盒重跑，参见 `codex-rs/core/src/tools/orchestrator.rs:390-503`。
- `.git` 可读、写受保护时，`git status`、`git diff` 这类只读查询无需人工审批。

## 第一轮复核（重构前）

`internal/agentruntime/tool_policy.go` 已能对支持的复合命令逐段识别，处理引号与多行参数。`internal/agent/agent.go` 经调用上下文传递一次 `git_access`，普通 Bash 审批不会自行扩大沙盒权限。`internal/sandbox/runner.go` 根据本次上下文构造 SDK 策略。

| Linux bwrap 场景 | 复核结果 | 证据 |
|---|---|---|
| 普通仓库，Standard 单条、复合、多行提交 | 三项通过 | `TestApprovedGitCommitInSandbox` 的 `single`、`compound`、`multiline` |
| 普通仓库，旧 Strict 单条提交 | 通过，记录旧行为 | 同一测试的 `strict`，当前会临时开放项目根 |
| 关联工作树，Standard 获批后 `git add` | 失败，`index.lock` 所在目录只读 | 临时执行实验，外部 gitdir 未纳入可写范围 |
| 关联工作树，旧 Strict 获批后 `git add` | 失败，无法写入对象数据库 | 临时执行实验，解析 gitdir 后仍缺少共享对象目录 |

复核普通仓库使用 `go test -count=1 -v -run '^TestApprovedGitCommitInSandbox$' ./internal/agentruntime`。外层环境限制 bwrap 时，四个子用例会全部 `SKIP`，包仍可能显示通过。换到可用的 Linux bwrap 环境复跑，确认四项均实际执行。

关联工作树实验在 `/var/tmp` 下分别创建临时主仓库和外部 linked worktree，将后者作为工作区，启用 `ProtectGit`，直接向 runner 适配层传入单次 Git 授权，再暂存新文件。该实验只验证授权后的执行权限，未覆盖前端审批。临时测试未入库。现有 `TestProtectedGitPathsResolvesWorktreeGitFile` 只验证路径解析。

命令分类、审批事件与 AI 代审定向测试通过。此前开发记录还报告 `go test ./internal/agentruntime ./internal/sandbox ./internal/agent ./internal/architecture` 及 TUI、ACP、Serve 审批定向测试通过。这些结果不覆盖新方案的默认开启、失败不转人工及跨端接管语义。

## 本轮实现与验收

- [x] `TestDefaultAgentUsesSandboxAndAIReview` 验证默认构建同时使用 Agent、Standard 和 AI 代审。`TestDefaultAgentCannotDelegateWithoutApprovalPolicy` 验证普通子代理不能用 `yolo` 或 `os` 绕过父任务审批。显式选择 Yolo 的父会话仍可派生 Yolo 子代理。
- [x] Web 从 `/api/models/catalog` 显示 Serve 的默认模式。新会话未主动选择模式时，提交请求省略 `mode`，避免客户端缓存或加载失败覆盖服务端配置。已有会话使用 Runtime 返回的模式。
- [x] `TestApprovedGitCommitInSandbox` 在 Linux bwrap 实跑 `single`、`compound`、`multiline`、`worktree`，每次仅一次 `git_access`，检查提交计数。旧 Strict 用例改由 `TestRunnerPolicy` 验证不能授权写入。
- [x] `TestGitGrantMustMatchScopeAndDenyRules` 检查权限清单变化和显式 `.git` 拒绝。`TestRunSandboxFileAccess` 检查读写、递归搜索、配置保护与旧只读策略。
- [x] `TestRoutineSandboxCommands` 区分普通公开读取、上传、内网地址和混合命令。URL 形式检查不验证 DNS 或重定向目标，沙盒保留宿主网络。
- [x] `TestRunPrintAIApproval` 使用模拟模型和真实决策记录验证允许、拒绝、旧 `ask_user` 无效及硬限制先行。`TestAIReviewGlobalMigration` 覆盖新安装、旧配置和显式关闭。
- [x] `TestBackgroundApprovalReviewUsesSubmittedIntent` 验证后台任务使用本次提交的意图，没有意图时不调用模型。`TestRequestToolApprovalIDsAreUniqueAcrossAgents` 验证主任务与子任务分别收到自己的决议。`TestWorktreeStartCommandRejectsInvalidSandbox` 验证工作树启动命令不会因无效策略而直接在宿主执行。
- [x] `TestApprovalReviewReservation` 和 TUI 的 `TestManualApprovalDiscardsLateReview` 覆盖主动接管和迟到回复。设置选项和中英文用户手册已更新。
- [x] 跨目录 Git `path_access` 只以目标仓库作为可写工作区。`TestExternalCommandInSandbox` 在 Linux bwrap 用模拟代审验证真实暂存、提交、拒绝后台任务及 Run 取消。`TestExternalGitPolicyIsScopedToOneRepository` 检查嵌套仓库屏蔽、额外写根移除和下次执行恢复保护。这个范围不包含下项的普通仓库 `git_access`。
- [x] `TestExternalWritablePathsInSandbox` 在 Linux bwrap 验证单条 Bash 命令从当前工作区向两个外部目录写入、外部 `workDir` 加额外目录、拒绝时整条命令未启动与后续命令不继承写权限。`additionalWritablePaths` 不与 Git 元数据授权合并。
- [x] Linux 启动竞态：`mothx-runner` v0.0.1 的 `Start` 返回后立即停止任务，曾出现任务已结束但子进程仍延迟写文件。跨目录执行在 bwrap 内先用标准输入输出确认就绪，再按原始 argv 启动命令。`TestExternalCommandInSandbox` 对立即停止、超时、取消和 Run 自然结束检查实际延迟写入，而不只检查任务状态；修复后连续三轮通过。
- [ ] SDK 的 `ProtectGit` 对整次进程生效。普通仓库授权期间，嵌套仓库和额外可写根还缺逐仓库隔离。需继续验收并发、取消、非标准 Git 布局、macOS 和 Windows。
- [ ] 补齐后台恢复及子任务的可信意图、真实模型误判率、跨端接管与旧审计重放测试。当前模拟模型测试只验证决策协议。

## TUI 仍弹出人工审批框

修复前有两个原因。旧版加载已有全局配置时先关闭代审，导致缺少 `approval.aiAutoReview` 的用户进入人工审批。旧设置页还会按默认模式隐藏开关。另一条路径发生在已开启代审时，TUI 启动审核后仍把请求交给人工弹框，导致焦点被抢走，输入中的 `y`、`n` 或回车还可能提前决定审批。

现在三条全局配置加载路径都从相同默认值开始合并。缺少 `approval` 或 `aiAutoReview` 时启用 AI，显式 `false` 仍由用户审批。旧版若省略了关闭值，升级后需重新关闭。`defaultMode` 独立解析，只有缺失或空值采用 Agent。微信和飞书保留强制 Yolo，定时任务和知识库索引沿用各自策略。

现在 `/settings` →「默认值」始终提供「Agent AI 自动审批」，仅 Agent 模式生效。后台审核只显示工具名和 `F2` 提示。用户接管时，`DecisionService.TakeOverApprovalReview` 先取消审核并撤销已返回结果的提交资格，保留原请求等待人工决策。并发请求分别处理，审批和问题全部解决后才恢复运行。拒绝写入后保留输入草稿，写入失败显示实际错误。

在 80 列终端直接启动 `bin/mothx`，不传 `-M`，使用独立临时目录、本地模拟模型和只设置了写入确认的旧审批配置。省略 `defaultMode` 与 `approval.aiAutoReview`，验证了自动允许、关闭开关后手动拒绝、AI 拒绝、返回无效结论、超时及 `F2` 接管后拒绝六种情况。只有自动允许时生成目标文件，只有关闭开关或主动接管时出现人工框。保存开关没有改变默认模式。审核中的 `y`、`n` 留在输入框，人工拒绝后草稿仍在。

## 默认模式切换后的测试记录

Linux 上 14 个相关 Go 包、默认模式和审批的定向 `-race` 测试、Web 的 308 项单测、生产构建、端到端冒烟测试和 Native 静态检查均通过。Web 工作台标签断言和轨迹页面加载曾间歇失败，完整重跑通过。

`make -k test-all` 首次运行时，ACP 链接因临时盘空间不足失败，Serve、Terminal 有间歇性失败。切换构建临时目录后，这三个包单独运行 `-race` 均通过。Native 两项英文能力菜单测试在本次修改前后的代码上均失败，模式设置相关测试通过。

## 早期测试记录

Linux 上 11 个相关 Go 包的审批与沙盒定向 `-race` 测试、架构检查、Web 的 306 项单测、构建和端到端冒烟测试均通过。Native 设置相关测试和静态检查、npm 与 PyPI 安装包测试通过。

最后一次根模块 `go test -timeout 20m ./...` 只有 `internal/cron` 的 `TestUserVisibleJobsHidesMaintenanceFromEveryUserSurface` 因临时目录清理失败。此前渠道子任务事件测试有间歇性失败，Native 全量有两项英文能力菜单断言失败。独立导出未修改的 `HEAD` 后，Cron 清理失败、渠道事件超时和两项 Native 菜单失败都可复现。没有修改这些无关测试。

TUI 复测期间的 `make test` 仅 `internal/acp` 超过包级 10 分钟时限。当时运行的 `TestLoadLegacySessionMigratesContentStore` 与审批、审核、决策相关用例单独跑 `-race` 通过，`go test -timeout 20m ./internal/acp` 整包通过。

## 待定边界

审核提示沿用 `/rule` 对强推的禁止，允许用户委托的本地提交。明确要求整理未共享的本地提交时可以审查 `rebase`。个人远端分支是否允许强推例外仍待决定，当前未开放。提示词约束不能替代强制拦截。
