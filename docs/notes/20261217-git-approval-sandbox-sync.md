# Git 审批与沙盒重构记录

更新时间：2026-12-22

设计取舍见[关于沙盒和审批的思考](../proposal/sandbox-and-approval-philosophy.md)。目标行为见[执行模式与审批方案](../proposal/execution-mode-and-ai-approval-proposal.md)和[沙盒架构方案](../proposal/sandbox-architecture-proposal.md)。本文保留问题演变、实测结果和剩余工作。

## 2026-12-22 Linux 本地 Git 推送与 SSH 身份解析

- **复现**：Agent 模式经模拟 AI 代审一次批准 `git_access`，实际 bwrap 中的 `ssh -F /dev/null -T -G` 返回 `No user exists for uid`，Git 退出 128。屏蔽 `/etc/passwd` 导致 OpenSSH 在认证前就无法解析 UID，不能据此判断私钥是否可用。
- **迁移**：Linux 读取完整配置时精确识别[两版旧默认拒绝列表](../zh/configuration.md#deniedpaths-平台默认值)，不再默认屏蔽 `/etc/passwd` 和 `/home`，保留 `/etc/shadow`、`/etc/gshadow` 和 `/root`。不改写原文件，不对自定义列表做逐项删除，SSH 托管远端策略不变。
- **目录**：`allowedRead` 是兼容字段，不是沙盒读白名单。过去其父目录与拒绝子路径重叠时所有命令都无法启动。现在只对目标执行拒绝。`TestRunnerWorkspaceDirectoryPolicy` 在实际 bwrap 中核对系统只读、工作区和配置的输出目录可写、局部屏蔽及元数据保护。涉及额外写权限的配置冲突仍拒绝。
- **验证**：`TestApprovedGitPushInSandbox` 使用临时仓库、真实 OpenSSH 离线配置检查和沙盒临时目录中的 `git receive-pack`，确认新旧默认配置均能更新跟踪引用，自定义屏蔽仍然生效。未连接真实 SSH 服务，也未验证远端仓库权限。
- **网络**：与 Codex `workspace-write` 默认限制网络不同，MothX 固定保留执行宿主网络。`TestRunnerPreservesHostNetwork` 在 Linux 的 Standard、旧配置显式启用、只读和单次 Git 授权场景核对网络命名空间并连接宿主回环监听端口。此项不代表真实远端可达或 SSH 认证成功。

## 2026-12-21 本地主线：独立代审分级、调查与反馈

- **裁决**：共享 Runtime 将实际风险、用户授权和限制项分开判断。中低风险默认允许，不因外部路径、未逐项点名或重试本身提高风险。明确禁令、恶意注入、过宽权限及必须明确授权的效果优先；高风险需范围受限且至少实质授权，极高风险拒绝。原有硬拦截、人工接管和一次授权不变。
- **调查**：独立审查可直接提交，或先用一次无参数的 `inspect_approval_target` 核实本次目标和简单命令字面路径的元数据。不提供文件正文、目录列表、网络、Shell 或远端同名本机路径。总预算从 15 秒改为 90 秒，已有更短期限和取消仍优先。
- **执行反馈**：拒绝决议生效后，原工具调用收到原因、有效分级和固定调整建议。可识别的提交、推送、发布等操作标注命令段。技术失败不视为用户拒绝或授权，不回传模型自由文本，不自动解除沙盒重试。
- **主代理与审查代理交接**：最新指令和续做背景分开，纯续做不能恢复已用授权。审核方可给出问题类别和命令段编号，Runtime 校验后生成固定建议。`MOTHX_LIVE_APPROVAL_REPLAY=1 go test -count=1 -p=1 -run '^TestLiveApprovalReplay$' ./internal/agentruntime` 用已配置模型回放合成请求，会产生模型调用费用，默认跳过。待审命令不执行，续做测试只注册 Bash 替身。
- **本机验证**：Linux 串行通过架构检查、Agent/Runtime 审批专项竞态测试、工具与 CLI、TUI、ACP、Serve/Web API 定向回归、Native 审批投影测试和 `native-vet`。真实模型回放曾出现撤回后误放行、摘要超长和单命令编号无效。拆分指令、明确摘要长度并对单命令编号后，9 个场景一轮通过，含拒绝后只继续测试；该样本不代表真实误拒率。Native 全量运行因桌面测试内存持续增长主动停止，未跑根模块全量竞态。真实 SSH、Windows 和 macOS 仍待环境。

## 2026-12-20 本地主线：Git 动态目录变化与非标准仓库布局

- **复现**：Linux 本地 SDK，Git 2.47.3、bwrap 0.12.0、Runner v0.0.5。命令启动后由宿主新增嵌套仓库或换掉根 `.git`。修复前项目与外部仓库各有两个未批准的索引写入，关联工作树下还有一个。另在普通仓库中同名替换 `objects`、`refs`、`logs`，仅增加子目录可写挂载仍会写入替换目录。原先已拒绝未注册的独立 gitdir，但放行了裸仓库根、备用对象库和部分符号链接。
- **执行范围**：见[沙盒实施边界](../proposal/sandbox-architecture-proposal.md#实施边界2026-12-19)。仅 Linux 本地 SDK 的单次 Git 元数据授权使用只读工作区和明确的可写目录。普通命令的工作区可写性、查询直通、单次审批、禁止降级及托管限制不变。启动复查测试改用标准输出标记，避免源码只读让错误执行的命令也写不出标记。
- **磁盘核对**：上述 5 个目标均未产生索引；新增嵌套仓库后，原普通仓库及外部仓库仍能正常暂存。核对了已有配置、钩子、`objects/info`、共享文件及工作树注册文件只读。真实首次提交创建索引和日志成功，普通、复合、多行、关联工作树及跨目录提交通过。项目与跨目录分别检查 20 种拒绝布局，包括备用对象库、关键路径符号链接和模拟的 `reftable` 目录。
- **中止而非回滚**：命令已启动且停在写入前时，逐项替换关键目录或配置、新增 `modules` 或 `alternates`、改写关联工作树注册文件，均在等待点终止并报告 `git-scope-changed`。短命令自己创建 `reftable` 目录后退出，结果仍报告授权变化，磁盘上的目录仍在。说明通知不是原子拦截，不能承诺可写父目录内的任意替换都零写入。先检查仓库，不自动重试。普通取消仍报告 `canceled`。
- **普通命令对照（未解决）**：另用正式 Runner v0.0.5 CLI 在临时工作区测试 `standard`、`protectGit: true`、`failMode: require`，不申请 `git_access`。只探测可写性：已存在的 `.git` 不可写，运行时宿主新增的嵌套仓库 `.git` 显示可写，下一次启动同一探测则显示不可写。未对该目标执行写入。应在 Runner 文件系统边界处理，不靠扩大审批、解析命令或全局改为只读。当前建议见[安全说明](../zh/security.md#工作原理)。
- **回归**：沙盒 Git 相关 23 个顶层测试连续 3 轮 `-race` 通过。Runtime 专项和使用独立 0700 Runner 的沙盒整包 `-race` 共 71 项通过，无跳过（含本地托管、模拟 SSH）。架构测试、沙盒 `go vet` 及 Windows amd64、Darwin arm64 沙盒测试交叉编译通过，串行验证峰值约 584 MiB，无 OOM。交叉编译不代表目标平台运行。

- **低内存全量**：两轮根模块 `make -j1 test`（`-race`），两个逻辑核、包并行度 1，内存软限 1800 MiB、硬限 2400 MiB。首轮 58 包通过（26 包缓存），`TestMCPServerSSECallFlow` 在 `callSSE` 等待回复超过 10 分钟，手动中止该测试进程并保留栈，整轮退出码 2。未改 MCP；该用例独立竞态复跑 3 次通过，第二轮全量 59 包通过（57 包缓存，MCP 和架构实跑）。峰值约 1.43 GiB、282 MiB，均无 OOM。首次阻塞原因未确认。

## 2026-12-20 本地主线：Serve 双客户端审批、接管和重连

- **复现**：同一审批正文带有 Run ID，首个 WebSocket 信封却没有。Serve 向同一订阅重复发布了事件。另用旧投影模拟状态切换，复现 Runtime 已决后重连仍见待决项、快照混入另一个 Run 的请求，以及恢复时未拒绝答复中显式冲突的 Run ID。
- **修复**：沿用 `DecisionService`。在线答复必须赢得仍待决的请求，内部幂等重试保持不变。审批答复与实时事件带回原 Run ID，旧记录缺少该字段仍可核验。统一事件分发；接管更新原请求而不重置期限，保留 `approval_response` 和 `approval_resolved` 两种通知。见[多端协议](../proposal/execution-mode-and-ai-approval-proposal.md#83-多端协议)。
- **验收**：`TestServeHTTPProcessApprovalClients` 在 Linux 上启动独立 Serve 进程，使用 bwrap 和本机模拟的 Responses 上游。两个独立 HTTP/WebSocket 客户端订阅同一会话；一端断开，另一端接管，确认代审请求被取消。重连后只能单次批准或拒绝，重复接管和记忆规则均被拒绝。相反答复、双批准、双拒绝三组均只有一个 `200` 和一个 `409`。批准只追加一次标记，拒绝不创建文件。原 Run 继续完成，审计只有一条终态，再次重连没有待决项。
- **专项**：Serve、OpenAI API、Runtime、ACP、TUI 和消息渠道六包 `-race` 专项共 52 个顶层测试通过，峰值约 565 MiB。架构检查和 Runtime、Serve、OpenAI API 三包 `go vet` 通过。
- **取消交错**：首轮全量启动后补的 `TestClearSessionApprovalsDuringDelivery` 单跑复现：答复已落库、工具回调尚未返回时清理 Run，工具只收到一次批准，但客户端依次收到 `cancelled`、`resolved`，审计多了一条取消记录。Serve 改为只对 `ClearRunWithValue` 实际清除的请求记录和推送取消，与 TUI、ACP 一致。该用例连续三次竞态复跑和最终全量均通过。
- **低内存回归**：Linux 串行 `make -j1 test`（根模块、`-race`），两轮均通过 59 包，分别有 34、55 包使用缓存，最终轮 Serve 和 OpenAI API 均实跑。测试组使用两个逻辑核，内存软限 1800 MiB、硬限 2400 MiB；两轮峰值约 1.76 GiB、1.26 GiB，均无 OOM。

## 2026-12-20 本地主线：WebUI 工具结果提交后的 Responses 恢复

- **复现**：独立 Serve 进程、本机 HTTP 模拟上游和 Linux bwrap。首轮 Bash 追加一次标记，第二次 POST 携带匹配的 `previous_response_id`、调用 ID 和工具输出。新请求首次 GET 后强制结束 Serve，原目录重启。修复前三个首轮任务恢复查询，续调任务却失败，原会话仅有三条消息。
- **修复**：沿用原 Run、原会话轮次和恢复租约。逐轮核对上游受理记录与已持久化的工具结果，只轮询最新请求。身份变化、缺少受理记录、回放或未确认副作用不自动续跑。记录不含工具参数、结果正文或可复用授权。见[恢复边界](../proposal/sandbox-architecture-proposal.md)和[操作说明](../zh/serve.md#serve-重启后继续查询远端任务)。
- **复验**：4 个任务、4 次首轮提交、1 次工具结果提交，重启后只有 4 次 GET。标记文件只追加一次，原会话保留工具交互并只增加一条最终回复。手动重连缺少确认或请求旧 ID 均返回 409，最新已确认请求返回 202 并完成。三轮、并行、跨轮同名调用、替换请求、父 ID 冲突、缺少结果及工具执行中断均有独立测试。
- **低内存回归**：Linux 使用 `GOMAXPROCS=2 GOMEMLIMIT=850MiB GOFLAGS="-p=1 -timeout=25m"` 串行执行，内存软限 1800 MiB、硬限 2400 MiB。架构、provider 测试和相关 6 包 `go vet` 通过。首次 `make -j1 test` 通过 58 包，`TestServeHTTPProcessCrashDuringResponsesTool` 在显式确认后的新 Run 等待 10 秒仍为 `queued`。仅增加失败诊断，原期限和断言不变。该用例独立竞态复跑 3 次通过，再次 `make -j1 test` 通过 59 包（57 包缓存，Serve 实跑），两轮全量峰值约 1.60 GiB、1.30 GiB，均无 OOM。首次超时原因尚未确认，不视为已修复。

## 2026-12-20 本地主线：当前 Run 只读权限

- **来源**：沿用本次受理时的策略，不改准入、决议、撤销或执行。Runtime 提供 `RunPermissions`；DAO 仅按会话和活动 Run 联查意图的模式与策略列，核对来源、模型、工作目录和模式，不读请求正文。不同版本、关键字段缺失、错配或结束时不补造摘要。
- **展示**：TUI 内置页脚、ACP `runPermissions`、Native 任务监视器、WebUI 聊天页和配置面板。区分本次模式与下次选择、默认审批者与单次接管。执行目标只显示本地或 SSH，不向界面复制原始能力对象。详见[多端协议](../proposal/execution-mode-and-ai-approval-proposal.md#83-多端协议)。

- **交接复验**：WebUI 在新任务已提交但尚未拿到 Run ID、任务已完成但会话快照尚未刷新时，曾继续显示上次权限。修复后只在匹配的活动 Run 显示，两个过渡期都隐藏。ACP v1 真实 stdio 进程的开始、重连和结束、Native 会话切换、TUI 窄屏显示均已验证。
- **低内存回归**：Linux 串行执行，内存软限 1900 MiB、硬限 2600 MiB。`make -j1 test-all` 在 Native 桌面整包持续接近软限时主动停止（退出码 2，无 OOM）。改为同一测试二进制每批最多 16 项，33 批串行通过，名单核对 521/521，峰值约 647 MiB。Native 其余 15 包、根模块竞态 59 包（含缓存）、Web 最终 337 项及构建、3 组 Chromium 冒烟、npm 3 项、PyPI 10 项、相关 Go vet 和 Native vet 均通过。

## 2026-12-20 本地主线：Git 单次授权与启动复查

- **合并**：`sandbox` 提交 `a7183fb1`（105 个文件，含下文列出的 4 个新增测试），本地 `main` 从 `4b7891e6` 快进到该提交。合并时 `origin/main` 为 `b487f206`，本地领先 14、落后 0。未推送、未发布。下述修复在快进后进行，不属于该提交。
- **复现**：相同内容替换关联工作树的 `commondir` 或 `gitdir` 后，旧授权仍有效。普通和外部仓库误接受带重定向的 `.git` 目录。Linux bwrap 就绪后替换 `.git/modules`、`.git/worktrees` 或 `nested/.git`，三次测试命令均写出了标记文件。外部仓库嵌套的 `.git` 指针同名替换也未使授权失效。
- **修复**：见[沙盒实施边界](../proposal/sandbox-architecture-proposal.md#实施边界2026-12-19)。将关联工作树注册文件、共享目录和嵌套屏蔽目标纳入同一摘要。拒绝含糊的指针格式和无法核实的布局，不放宽可写清单。扫描随调用取消。
- **专项结果**：上述三种启动期替换及原有根 `.git` 替换均未执行标记命令。真实 Git 工作树在等待审批时替换回指文件，批准后仍在暂存前被拒绝，原提交数未变。普通、复合、多行、关联工作树及外部仓库提交通过。双向相对路径、含空格目录、CRLF 和原地改写为临时布局测试，不代表所有 Git 版本或平台实测。
- **主线修复后回归**：Linux 下 `GOWORK=off GOFLAGS="-timeout=25m -p=3" make test` 通过（根模块竞态 59 包，含缓存）。另以独立的 0700 测试程序运行 5 包托管竞态专项，25 个顶层测试通过、无跳过，含按需、常驻与模拟 SSH。相关 4 包 `go vet`、Windows amd64 和 Darwin arm64 交叉编译通过。真实 SSH、Windows 和 macOS 执行仍待环境。

## 2026-12-20 收敛核对：TUI、ACP、Native、WebUI

**结论：Linux 主路径已有实现，尚不能按全平台、全入口验收完成。** 以[沙盒方案现行部分](../proposal/sandbox-architecture-proposal.md#权限契约与验收)和[多端协议](../proposal/execution-mode-and-ai-approval-proposal.md#83-多端协议)为准。下方按时间保留的“下一步”不是同时存在的缺口。依赖为正式 `mothx-runner v0.0.5`，未修改 Runner。

| 验收项 | TUI | ACP | Native | WebUI |
|---|---|---|---|---|
| 普通默认模式、只读规划 | Agent，`/plan` | Runtime 配置选项 | 使用 ACP 选项 | Agent，`/plan`，选择器使用 `/api/capabilities` 的 `modes` |
| 保存后刷新 | 拒绝路径、代审偏好与空闲页脚 | 跳过运行中会话，下次提交刷新；保留 `--sandbox` | 仅经 ACP | 同步 API 和 WebUI 均覆盖新旧会话；已受理的本地 Run 不换后端 |
| AI 代审偏好 | 默认值页可改 | 应用设置投影，保留显式 false | 不再依赖默认模式；旧端无字段不写入 | 不再依赖默认模式；旧端无字段不写入 |
| 接管与单次审批 | F2，记忆规则不能批量放行单次请求 | `approvalTakeover`、`allow_once`、`reject_once` | 按 ACP 能力接管，沿用请求 ID | `take_over`，仅按服务端提供的动作记忆规则 |
| 当前 Run 只读权限 | 内置页脚用受理快照 | `run_status` 和 v1 加载、恢复 | 能力门控，任务监视器显示 | 会话 Runtime 投影，标题摘要及输入框配置面板 |
| 托管与诊断 | 可显式启用就绪查询 | `mothx/doctor` 默认离线 | 复用 ACP 诊断 | 不开放就绪查询；独立终端不是 Agent 沙盒 |

**合回主线前复验（2026-12-20）**

- 同级更新 `deniedPaths` 后，旧会话的 Agent、Yolo、OS 都曾接受新拒绝路径。移除 Serve 强制要求后，旧会话仍沿用 Standard。另以不经 WebUI 工具刷新的同步 API 复现了撤销应用设置后残留旧级别。修复后分别核对新旧会话的实际文件访问、普通源码可写、清除额外写目录、Strict 只读、无效设置、失败回滚和启动参数。
- 工作树实测：强制隔离不可用时，独立创建和请求复用但首次检出的两条子任务路径原先都写出了标记文件。改用子任务沙盒解析器后，两条路径均标记启动失败，文件均未创建。未改变独立 CLI 命令的默认工作树策略。
- 热更新不影响已受理的本地 Run。测试覆盖提交后撤销强制要求、跨 Run 使用、二次消费、从持久化记录重建授权和重试策略冲突。规则见[配置刷新与本地 Run](../proposal/sandbox-architecture-proposal.md#配置刷新与本地-run2026-12-20)。WebUI 仅在旧端缺失模式字段或能力尚未加载时沿用旧选项，显式空列表不回填。
- 合并前基线：只读核对远端 `main` 为 `b487f206`，`sandbox` 为 `b55a4d9e`，提交差为 `0 / 13`。当时尚未跟踪的 `internal/agentruntime/exec_disconnect_linux_test.go`、`internal/doctor/readiness_linux_test.go`、`internal/serve/response_crash_linux_test.go`、`internal/tools/job_output_linux_test.go` 已随 `a7183fb1` 合入本地主线。

**本次复验结果**：最终 `GOWORK=off GOFLAGS="-timeout=25m -p=3" make test-all` 退出码 0（含缓存）。根模块竞态 59 包，含架构守卫、审批并发先答生效、ACP 设置刷新、同步 API、工作树实测和 Serve 进程崩溃恢复。Web 320 项、Native 16 包、npm 3 项、PyPI 10 项通过。`make native-vet`、相关 Go 包 `go vet`、Web 生产构建及 3 个冒烟脚本、Windows amd64 和 Darwin arm64 的 CLI/Serve 交叉构建通过。交叉构建不代表目标平台运行通过。

**托管必须单独验收**：常规全量测试不会自动提供托管测试程序。专项首次捕获了按需及常驻两条路径误接受过期管理器的问题；保持原有拒绝条件，增加对旧管理器失败时文件限制、正式刷新后恢复托管和新拒绝路径的断言。最终在独立目录以 0700 的服务程序和发布器运行 5 包竞态专项，25 个顶层测试通过、无跳过，包含本地按需及常驻、模拟 SSH、PTY、审批绑定、断线、输出缺口与服务就绪。真实 SSH 仍待测。

**前轮复现与修复**

- 配置无效时，强制 Standard 的 Serve 新旧会话在 Yolo/OS 下均返回 `NoneSandbox`，工作区重绑也会丢失原级别。管理器现保留不可执行的 Standard 文件策略。测试检查 Agent/Yolo/OS、重绑、受保护文件及真实 Bash 标记文件未创建。用户明确选择无隔离的模式默认行为不变。
- 原 TUI 前缀规则把 5 个请求全部记为批准。修复后只批准普通请求，SSH、stdin、PTY 和需审批的复合命令 4 项仍待决。这里验证的是决议，不等于此前已经执行了 5 条命令。Agent 标注不可记忆的请求，TUI、WebUI 共用判断；Git 增权、单次 Bash 不查旧批准。
- WebUI/ACP 原先逐字段复制沙盒，缺失执行能力和工作目录，ACP 还遗漏后端错误。三条提交路径使用 `PolicySnapshot.IntentFields`，TUI 解析失败不再写简化策略。Native 随 ACP 持久化；落库不等于每端都有完整详情页。

**前轮验证**：Linux 首轮并发回归有 4 项失败（知识库定时任务、跨进程投递、托管断线、Cron 等锁）；未放宽断言，4 项单独复跑均通过，限制包并发为 3 后全量通过。临时二进制允许组写入时被拒绝，收紧为 0700 后托管专项通过。

**尚待收口**

1. 已接入四端只读权限摘要，同一 Serve 进程的双客户端接管、重连与并发答复已验收。尚未用多个真实图形客户端或真实模型联调；本次测试不代表 TUI、ACP、Native 和 WebUI 能跨进程共同控制同一请求。
2. Linux 本地 Git 单次授权已验证启动复查、新增嵌套仓库和关键元数据变更中止。普通 Standard 命令运行时新增的 `.git` 仍可能可写，可写父目录内部也没有逐写入的原子身份核验；未覆盖的布局、挂载变化和文件系统不能按已验收处理。已覆盖的热更新不表示所有设置、所有来源及外部手工编辑配置都能即时生效。
3. Windows、macOS、真实 SSH 按需及常驻待真机。模拟 SSH 不替代服务器部署验收。服务就绪查询限 Linux CLI/TUI 本地按需托管、禁止取消沙盒重试、远程不自动同步文件均为既定边界，不算漏接。

## 2026-12-20 续记：WebUI 首轮 Responses 重启后只恢复轮询

- **复现**：WebUI 提交的任务来源是 `webui`，旧代码只自动挂接 `responses_background`。使用独立 Serve 进程，首次轮询后强制结束并原目录重启。修复前两个请求重启后均未再轮询，排队任务被记为失败，只剩用户消息。
- **修复**：Runtime 在恢复租约下校验请求意图、打开的会话轮次、最新远端记录和启动事件。Serve 只处理 Runtime 保留的任务，不再截取会话最早 100 条记录猜测当前任务。复核工作目录、模式、provider、端点摘要、模型及后台开关。见[恢复方案](../proposal/sandbox-architecture-proposal.md#交付顺序与验收)。
- **防重**：只恢复尚未调用本地工具的首轮 `queued` 或 `in_progress` 请求。回复由原 Run 终态事务写入原会话轮次。重启后上游返回工具请求、任务过期或响应 ID 改变时，不重放、不启动 Agent、不执行新工具。旧版后台任务保留既有恢复能力，未确认副作用仍阻止重新挂接。
- **复测**：`GOWORK=off go test -race -count=2 -v -run '^Test(ServeHTTPProcessResumesPendingWebUIResponses|ServeHTTPProcessCrashDuringResponsesTool|RecoveryWebUIResponses|ResponsesRunAPIReconnect|ResponsesRunManagerRejects)' ./internal/serve ./internal/agentruntime ./internal/serve/openaiapi ./internal/provider/openai`。独立进程测试使用 Linux bwrap 与本机 HTTP 模拟上游，不需要真实凭据。
- **验证结果**：强制结束 Serve 后原目录重启，三项任务共提交 3 次，重启后只发出 3 次查询。原轮次只写入一条文本回复；返回工具请求的任务未创建命令标记文件，过期任务未重放。重新挂接时，执行租约与恢复记录在同一事务内更新，`detached_remote` 转为 `completed` 表示挂接完成，不代表远端请求已结束。两轮定向竞态、架构与 provider 测试、`go vet`、根模块 `make test`（59 个包）及 Linux amd64、Windows amd64、Darwin arm64 构建通过。
- **下一步**：验证已完成并持久化的工具结果提交给上游后，后续远端轮次在轮询时崩溃的恢复边界。没有已确认的续调记录不得重新提交结果或重做工具。真实 SSH、Windows 与 macOS 真机仍后置。

## 2026-12-20 续记：Serve 执行中崩溃与显式恢复

- **复现**：Linux bwrap 下启动独立 Serve 进程，使用本机 HTTP 模拟 Responses 上游。从 WebUI 提交 Agent 命令，看到标记文件写入后强制结束 Serve，在同一会话目录重启。修复前只写入一次，但事件从 `tool_progress/running` 直接跳到 `recovered/failed`，工具没有中断记录。
- **恢复事务**：共享 Runtime 取得恢复租约后，按会话、Run 和实际 Responses 轮次定位执行记录。本地终态事务将 `running` 更新为 `interrupted`，写入中断事件、Run 终态、会话轮次结束和恢复结果。终态写入失败全部回滚；不改动已完成、已放弃、已确认重试或其他轮次的记录。
- **防重**：未知副作用阻止远端自动挂接和手动重连，普通重试未确认时返回 `409 retry_confirmation_required`。旧版 `responses_background` 的只读任务仍按原策略恢复。`reconnect` 先查本地归档，未取得执行权不轮询上游。
- **显式确认**：真实 WebUI 保存的是 `webui` 来源，之前找不到父 Run；自定义 provider 又被归档成协议名 `openai`。现保留配置名，并核验终态父 Run、恢复记录、请求意图和当前 provider/模型。经 `recover` 显式确认后使用新的本地 Agent Run，重复确认返回相同 Run ID。模拟上游返回无需重做，原标记仍仅写入一次。不能由此推断外部副作用具有恰好一次保证。见[操作说明](../zh/serve.md#serve-重启后处理未确认的工具调用)与[恢复方案](../proposal/sandbox-architecture-proposal.md#交付顺序与验收)。
- **复测**：`GOWORK=off go test -race -count=2 -v -run '^Test(ServeHTTPProcess|RecoveryBlocksUnconfirmedResponseTools|RecoverySQLiteTerminalWriteFailure|ResponsesRunAPIReconnect|ResponsesRunAPIRecover)' ./internal/serve ./internal/agentruntime ./internal/serve/openaiapi`。进程用例需要可用的 Linux bwrap；未使用真实 SSH、真实模型或非 Linux 真机。
- **验证结果**：最终版两轮定向竞态测试通过，独立进程崩溃、事务回滚、重连拒绝、配置变更拒绝和重复确认均实际执行。Linux 独立临时配置下 `GOWORK=off GOFLAGS="-timeout=25m -p=4" make test` 退出码 0，共 59 个包通过（含缓存）。架构检查、provider 全包、相关六包 vet、Linux 构建及 Windows amd64、macOS arm64 交叉构建通过。
- **下一步**：验证 WebUI 在远端仍在排队或执行、尚未调用本地工具时的重启恢复。当前仅保留原有可验证的远端挂接路径，不因来源是 `webui` 就自动续跑。应区分远端轮询与本地命令重发，并校验最后有效的远端轮次。

## 2026-12-20 续记：托管中途断线与退出回执

- **复现**：Linux 子进程运行 Runner v0.0.5 的 `RunExecServerCLI`，只在测试输出端注入故障。分别在返回首段 stdout 后断开和丢弃退出回执。原实现保留了已收到的输出，但同步命令和 `jobs` 误报退出码 -1，`kill` 误报已经结束。短输出任务在 `yieldTimeMs` 等待期间遇到断线还会被提前清理。
- **修复**：已启动但未确认退出时保留 `delivery-unknown` 和 `retrySafe: false`，增加 `exitUnconfirmed: true`。同步命令报告未知退出码。yield 首次返回时若已知断线，错误中带任务编号、缓存页和游标，后续可用 `jobs` 继续读取。收到退出状态，仅清理回执丢失时仍保留真实退出码。参见[工具说明](../zh/tools.md#bash---命令执行)和[连接与恢复方案](../proposal/sandbox-architecture-proposal.md#交付顺序与验收)。
- **防重与权限**：两个子进程用例均通过 Agent 的恢复入口重放同一工具执行键，复用持久结果。检查服务启动记录与工作区标记均仅写入一次。SSH 常驻服务离线时允许 `jobs` 按原归属检查缓存，不重新连接。独立测试覆盖目标变更拒绝、原审批摘要不可用于执行、模拟 SSH 收到输出后关闭常驻连接。未接入真实 SSH。
- **验证**：断线专项 2 轮竞态与 3 轮普通复测通过。使用内置服务端的四包托管专项、架构检查、四包 vet、Linux 构建、Windows amd64 与 macOS arm64 交叉构建通过。Windows、macOS 真机验收后置。
- **根模块回归**：Linux 独立临时配置下 `GOWORK=off GOFLAGS="-timeout=25m -p=4" make test` 退出码 0，共 59 个包通过（含缓存）。进程断线、SSH 离线权限、三种回执和 yield 任务保留用例均实际执行并通过。
- **下一步**：用独立进程验证 Serve 在命令产生副作用后异常退出、重启恢复的链路，检查未完成的执行记录是否阻止重复投递。与本轮仅断开托管连接的测试分开验收。

本地断线复测（Linux，需 bwrap）：

```sh
export GOWORK=off
go test -race -count=2 -v -run '^Test(ExecHostDisconnect$|SSHResidentOfflineJobs|ExecLost|JobYieldExitUnconfirmed)' ./internal/agentruntime ./internal/sandbox ./internal/tools
make build
MOTHX_TEST_EXEC_SERVER="$PWD/bin/mothx" go test -race -count=1 -v -run '^TestSSHTransport$' ./internal/sandbox
```

## 2026-12-20 续记：托管输出缺口与实时分页

- **P1–P3 共用的输出链路**：Runner v0.0.5 按流保留头尾。原先 `jobs` 只记最后一个缺口的位置，导致欠读时连缺口前已收到的另一流也跳过。复现中两路共收到 15 字节，丢失 55 字节，旧实现只返回最后 3 字节并报丢失 67 字节。现按实际收到的数据滚动保留 1 MiB，跨缺口分三页返回全部 15 字节，分别报告 0、52、3 字节丢失。对外仍为单游标。见[工具说明](../zh/tools.md#jobs---后台任务管理)与[分阶段方案](../proposal/sandbox-architecture-proposal.md#执行扩展路线图分阶段实施)。
- **P1 实时读取**：stdout 和 stderr 独立暂存未完成的 UTF-8 字符，另一流不必等待。覆盖逐字节写入、跨页、缓存回卷、相邻缺口、流末缺口、结束时残留字节、取消与多个等待者。
- **P0 服务诊断**：从缓存末尾提取最近连续的 stderr，最多 16 KiB。stdout 缺口或大量输出不影响仍在缓存的 stderr，stderr 自身有缺口时不跨缺口推断服务错误。保持原退出原因及审批规则。
- **验证**：Linux bwrap 与内置 `mothx exec-server` 下，2 MiB 输出从 `bash.yieldTimeMs` 启动后逐页用 `jobs` 读取。验证每页至多 16 KiB、总计保留 1 MiB、丢失 1 MiB、最终游标 2097152。输出和诊断专项连续 3 轮竞态通过。另有四包共 36 项定向竞态测试通过，涵盖本地按需、常驻、PTY、模拟 SSH 两种模式、审批与投递回执。架构检查、工具包 vet、Linux 构建、Windows amd64 与 macOS arm64 交叉构建通过。
- **根模块回归**：Linux 独立临时配置下 `GOWORK=off GOFLAGS="-timeout=25m -p=4" make test` 退出码 0，59 个包通过（含缓存）。需要显式指定 `MOTHX_TEST_EXEC_SERVER` 的集成测试在上述专项中实际执行。
- **下一步**：用本地进程边界测试验证托管任务已有部分输出时连接断开，检查保留的输出、终态诊断和单次投递。真实 SSH、Windows 与 macOS 真机、真实容器服务仍待环境。

复测输出与诊断（Linux，需 bwrap）：

```sh
export GOWORK=off
make build
MOTHX_TEST_EXEC_SERVER="$PWD/bin/mothx" go test -race -count=3 -run '^Test(HostedJobOutput|JobOutput|JobServiceSignal)' ./internal/tools
```

## 2026-12-20 续记：受管配置离线诊断与 Serve 子代理测试

- **入口**：`mothx doctor --check-readiness --json` 仅增加 `sandbox.readiness`。复用 Runtime 托管解析与 Runner v0.0.5 的 `LoadManagedExecReadiness`，不开查询连接、不注册工具、不清理文件。默认 CLI/ACP 不读取受管配置。参见[诊断说明](../zh/security.md#不连接服务检查受管配置)与[方案](../proposal/sandbox-architecture-proposal.md#服务能力诊断与查询分离)。
- **诊断边界**：`valid` 仅列配置中的服务名，不能推出服务已就绪或查询已获批。托管不适用、托管不可用、目录不安全、文件缺失、文件不安全、SDK 校验失败分别报告。SDK 无法细分的失败统一为 `profile_rejected`，不猜测是管理器退出还是端点替换。程序目录组可写实测为 `unsafe_directory`，换到独立 0700 安装目录且未发布配置时为 `profile_missing`。
- **Serve**：`TestRunWiresSubAgentObserverThroughRealServeRuntime` 的 HTTP 模拟提供方原按全局请求序号回复，可能将子任务结果交给父任务，父任务提前结束后子任务随 Run 被取消。本轮修改前 5 次未复现，上一轮 3 次中 1 次失败。改为按消息和工具调用 ID 区分请求，父任务用真实 `handle` 调用 `subagent_wait` 并检查结果。分别断言父回复及子任务消息与终态，失败路径也关闭服务。修改后连续 10 次竞态测试通过，未更改生产生命周期或增加等待时限。
- **验证**：带启动标记的临时程序无调用，临时 Unix 监听器无连接；覆盖配置拒绝、目录权限、工作区不匹配、撤销、服务名、CLI 参数互斥和默认关闭。内置服务端就绪查询回归、架构检查、相关 vet、Linux 构建、Windows amd64 和 macOS arm64 交叉构建通过。未连接真实 SSH 或容器服务，未做非 Linux 真机验证。

- **全量回归**：Linux 独立临时配置下 `GOWORK=off GOFLAGS="-timeout=25m -p=4" make test` 退出码 0，共 59 个包通过（含缓存）。本次新增诊断与 Serve 集成用例均实际执行并通过。

## 2026-12-20 续记：Runner v0.0.5 发布和本地按需查询接入

- **发布**：GitHub 和 Gitee 的 `master` 与 `v0.0.5` 均为 `ac9ae6cdb0c6de19b3ede4eedcf1e18f2f4bd0d2`。MothX 使用正式模块，`GOWORK=off` 下通过 Go 校验库、`go mod verify` 和 `make build`，`go version -m bin/mothx` 确认链接 v0.0.5。
- **显式开启**：见[部署说明](../zh/security.md#单次服务就绪查询linux-实验性)与[方案](../proposal/sandbox-architecture-proposal.md#服务能力诊断与查询分离)。仅 CLI/TUI 本地按需、标准 bwrap、Agent 主会话；默认关闭。受信管理器须在程序旁发布受管 v2。父子进程独立核对身份，查询专线不接受命令。未开放 SSH、常驻或 PTY 查询，不授予原生执行。
- **验收**：Runner 全量、核心竞态、vet、七平台构建通过；Linux bwrap 自测 17 通过、0 失败、7 跳过。MothX 内置服务端配临时 Unix 监听器，覆盖 CLI 模拟 AI 拒绝零请求、允许一次、审核中撤销重发配置后旧调用失效、重新启动协商后恢复。覆盖 v1 拒绝、目录改权、服务交集、TUI 延迟绑定、切换会话及中英文审批提示。独立模拟宿主覆盖人工审批、异常退出和旧版拒绝。已通过本地、常驻、模拟 SSH、PTY 专项、架构检查和相关 vet。
- **主仓回归**：正式独立 Runner 和内置服务端均通过 `TestManagedReadinessCLI` 竞态测试。非 Agent 启动拒绝、Windows amd64 与 macOS arm64 交叉构建通过。最后一轮 `GOFLAGS="-timeout=25m -p=4" make test` 共 59 个包通过（含缓存）。前一轮 `internal/serve` 的 `TestRunWiresSubAgentObserverThroughRealServeRuntime` 把期望完成的子代理报告为取消；单独 `-race -count=3` 复现 1 次，原因未确认，不能视为已修复。
- **后续**：已补充管理器 SDK 示例；下一步可增加不连接服务的受管配置诊断，并单独排查 Serve 子代理取消。真实 SSH、Docker/Podman 与 Windows/macOS 真机验收后置，不把模拟结果当作真实服务验收。

正式模块复测（Linux，需 bwrap；不访问真实服务）：

```sh
export GOWORK=off
make build
MOTHX_TEST_EXEC_SERVER="$PWD/bin/mothx" go test -race -count=1 -v -run '^TestManagedReadinessCLI$' ./cmd/mothx
work=$(mktemp -d)
go build -o "$work/server" ./internal/agentruntime/testdata/readiness
go build -o "$work/publisher" github.com/startvibecoding/mothx-runner/examples/exec-server/testdata/publisher
chmod 700 "$work/server" "$work/publisher"
MOTHX_TEST_READINESS_SERVER="$work/server" MOTHX_TEST_READINESS_PUBLISHER="$work/publisher" go test -race -count=1 -v -run '^TestServiceReadiness' ./internal/agentruntime
```

## 2026-12-20 续记：受管配置异常退出与显式恢复

- **Runner 开发版**：`PublishExecReadiness` 改用受管配置 v2，只在文件和目录同步成功后持有 Linux OFD 写锁。`Revoke` 先释放锁再尝试删除。发布者异常退出且最后一个文件描述符关闭后，即便服务仍在监听，残留文件也不能授权。管理器须全程保留发布句柄，禁止传递文件描述符。详见[恢复方案](../proposal/sandbox-architecture-proposal.md#服务能力诊断与查询分离)。
- **清理边界**：确认旧管理器退出后才允许 `InspectStaleReadiness`，再显式 `Revoke`。不自动覆盖或删除，活动锁、文件替换、v1 和无效文件均拒绝。处理同步失败时需重新核实磁盘状态。
- **验收**：终止独立发布进程后，审批中的旧请求未到达仍存活的模拟服务；清理、重新发布和重新审批后恢复。文件同步、发布及撤销目录同步故障采用注入验证，非真实断电。Runner 相关专项连续五轮竞态、全量测试、核心包竞态、vet、七平台构建通过。Linux bwrap 自测 17 通过、0 失败、7 跳过。MothX 五项专项竞态、架构检查和 Runtime vet 通过。生产查询仍关闭，主仓依赖 v0.0.4，未发布新版本。

## 2026-12-20 续记：服务重启、撤销与重新审批

- **Runner 开发版**：`PublishExecReadiness` 为受信宿主生成新实例，校验后原子发布，拒绝覆盖已有文件。`Revoke` 核对文件身份与内容，成功后重复调用无副作用。管理器在重载前撤销，停机不依赖服务仍存活。此接口尚未发布，MothX 读取端继续使用正式 v0.0.4。
- **跨仓验收**：独立发布进程与临时 Unix 服务模拟保留监听器重载、同路径重新绑定。撤销窗口不接受握手，旧审批和旧调用 ID 均不能请求新服务。重建 Agent 后审批摘要变化，新调用拒绝零请求，重新批准后只请求一次。未访问真实服务或 SSH，未开启生产查询。
- **验证**：Runner 发布专项连续五轮竞态、全量测试、核心包竞态、vet 和七平台构建通过；Linux bwrap 自测 17 通过、0 失败、7 跳过。MothX 就绪查询五项竞态、架构检查和 Runtime vet 通过。见[生命周期方案](../proposal/sandbox-architecture-proposal.md#服务能力诊断与查询分离)。
- **跨仓复测**：现已改为上节正式 v0.0.5 命令。若需验证旧版拒绝 v2，可额外设置 `MOTHX_TEST_READINESS_LEGACY_SERVER` 指向升级前用 v0.0.4 构建的模拟宿主；不要用当前模块重新构建旧版。

## 2026-12-20 续记：受信宿主目标配置与 Runner v0.0.4

- **发布**：GitHub、Gitee 的 `master` 与 `v0.0.4` 标签均为 `56e58d4`。MothX 升级正式依赖，关闭 Go 工作区后，`go mod verify`、`make build` 通过。`go version -m` 确认 MothX 和模拟宿主都链接正式 v0.0.4。
- **授权边界**：`LoadExecReadiness` 检查配置、目录链、套接字、工作区、进程和服务实例身份。配置撤销、目录改权、同 UID 替换端点、错误 PID、进程退出或实例变化均阻断旧授权。保留监听器或进程内重载时，管理器必须先撤销配置，再用新实例标识原子发布。详见[受信目标方案](../proposal/sandbox-architecture-proposal.md#服务能力诊断与查询分离)。
- **验收**：Runner 全量测试、核心包竞态、vet、七平台交叉构建通过，Linux bwrap 自测 17 通过、0 失败、7 跳过。MothX 五项就绪查询竞态，以及本地按需、常驻、模拟 SSH、PTY、CLI、架构检查和相关 vet 通过。MothX 生产入口未开放服务查询；没有连接真实容器服务或 SSH，Windows 和 macOS 真机仍待验证。
- **正式模块复测**：从 MothX 根目录执行，无需相邻 Runner 仓库。

```sh
work=$(mktemp -d)
GOWORK=off go build -o "$work/readiness-server" ./internal/agentruntime/testdata/readiness
chmod 700 "$work/readiness-server"
GOWORK=off MOTHX_TEST_READINESS_SERVER="$work/readiness-server" go test -race -count=1 -v -run '^TestServiceReadiness' ./internal/agentruntime
```

## 2026-12-19 续记：固定 Unix 就绪探针

- **已实现**：Runner 开发版 `NewUnixReadinessProbe` 固定套接字身份和预期 UID。注册只取元数据，获批后单次 `GET /_ping`，3 秒内最多读取 8 KiB 响应和 64 字节正文。拒绝符号链接、端点替换、对端 UID 不匹配和超限响应。见[服务能力方案](../proposal/sandbox-architecture-proposal.md#服务能力诊断与查询分离)。
- **验收**：MothX 测试宿主改用临时 Unix 套接字，按实际收到的请求计数。五项就绪查询竞态测试通过，覆盖人工和模拟 AI 拒绝零请求、允许一次、超限脱敏、超时与断线不重投。沿用下方跨仓复测命令，需包含 `NewUnixReadinessProbe` 的 Runner 开发版。Runner 全量、核心包竞态、vet、七平台交叉构建通过，Linux bwrap 自测 17 通过、0 失败、7 跳过。
- **下一步**：设计受信宿主的目标配置和目录校验，处理服务重启与既有授权失效。生产依赖保持 v0.0.3，未连接真实容器服务或 SSH，未做 Windows/macOS 真机测试。

## 2026-12-19 续记：就绪查询本地托管联调

- **已实现**：Linux 按需客户端先用 `hello` 比对预设的服务目标身份和版本，获批后通过独立短连接复查完整声明。与命令连接分开取消，不传命令环境。测试宿主显式注册，正式依赖仍为 v0.0.3，生产 `queries: []`。
- **联调发现并修复**：超时或断线后重建 Agent，已执行的调用虽然不会重发，却仍会请求审批。现用同一持久执行键在审批前只读检查，执行前保留原子认领。五项就绪查询竞态测试通过，包括人工和模拟 AI 允许/拒绝、拒绝零调用、身份或能力变更阻断、超时和断线后重建不再审批或重投。架构检查及四包 vet 通过。
- **全量回归**：Linux 独立配置、关闭 Go 工作区，`GOFLAGS='-timeout=25m -p=4' make test` 退出码 0，根模块 59 个包竞态通过。跨仓模拟宿主专项另行运行。
- **复测**：在 Linux bwrap 可用、两个仓库相邻且 Runner 开发版包含 `ExecReadiness` 时，从 MothX 根目录执行以下命令。模拟程序只用测试临时目录；不修改模块依赖。

```sh
work=$(mktemp -d)
GOWORK=off go -C ../mothx-runner build -o "$work/readiness-server" "$PWD/internal/agentruntime/testdata/readiness/main.go"
chmod 700 "$work/readiness-server"
GOWORK=off MOTHX_TEST_READINESS_SERVER="$work/readiness-server" go test -race -count=1 -v -run '^TestServiceReadiness' ./internal/agentruntime
```

- **下一步**：用模拟 Unix 套接字验证固定就绪检查，暂不连接真实 Docker、Podman、SSH 或 Windows/macOS 真机。见[服务能力方案](../proposal/sandbox-architecture-proposal.md#服务能力诊断与查询分离)。

## 2026-12-19 续记：Runner 就绪查询目标端，跨进程模拟验收

- **目标端**：Runner 开发版在 Linux bwrap 标准沙盒、本地按需 `ServeBoundExec` 中允许受信宿主注入固定检查函数。`readiness.v1` 只接受绑定目标上的白名单服务，返回四种状态之一。未注入时不声明能力。审批仍归 MothX，不向命令开放管理套接字。见[服务能力方案](../proposal/sandbox-architecture-proposal.md#服务能力诊断与查询分离)。
- **验证**：独立子进程覆盖默认关闭、握手、版本与身份不符、服务白名单、拒绝附加命令、重复请求只执行一次、断线取消和重连拒绝旧实例。单元测试覆盖工作区变更、异常结果过滤和 3 秒超时。Runner 全量测试、核心包竞态、vet、七平台构建通过；Linux bwrap 自测 17 通过、0 失败、7 跳过。MothX 内存审批专项竞态通过。
- **下一步**：联调 MothX 本地按需托管客户端、单次人工或 AI 审批和模拟目标端，验证拒绝零调用、超时或重连不重投。此次未发布 Runner 新版本，MothX 仍依赖 v0.0.3，生产 `queries: []`。没有连接真实 Docker、Podman 或 SSH，Windows/macOS 真机待测。

## 2026-12-19 续记：Linux 单文件 exec-server

- **两个仓库**：Runner SDK 提供 `RunExecServerCLI`，独立 Runner 和 `mothx exec-server` 共用参数校验、信号处理和服务端。Linux 本地和 SSH 两种托管都支持按需与会话常驻。单文件版不依赖独立 Runner 程序，仍需要 bwrap，不启动 HTTP 服务，不改变审批规则。
- **正式依赖**：Runner v0.0.3（`6a61315`）已发布到 GitHub 和 Gitee。MothX 已升级正式模块，移除临时 Go 工作区、专用构建标签和构建目标。Linux 上普通 `make build` 即生成带 `exec-server` 的 `bin/mothx`，移除同组和其他用户的写权限。托管仍须显式启用；非 Linux 调用服务端返回 125。见[部署说明](../zh/security.md#单文件部署-exec-serverlinux-实验性)。
- **升级复测**：关闭 Go 工作区后构建，`go mod verify` 通过，`go version -m bin/mothx` 确认链接 v0.0.3。使用该产物完成两种本地握手、按需及常驻托管、模拟 SSH、PTY、审批和会话生命周期竞态测试。Windows 和 macOS amd64 的 CLI 测试包交叉编译通过，真机及真实 SSH 仍待验证。
- **验证**：同一份 Linux `mothx` 作为客户端及本机服务端，按需、会话常驻两种 `doctor --probe-hosting` 握手通过。跨仓竞态测试覆盖模拟 SSH 两种托管、本地执行、会话绑定、PTY、审批及生命周期。MothX CLI 竞态、架构检查、两种构建的 vet 通过。Runner 全量测试、核心包竞态、vet、Linux 构建和 Windows、macOS、FreeBSD 交叉构建通过；Linux bwrap selftest 17 通过、0 失败、7 跳过。未测试真实 SSH、Windows 或 macOS 真机。

## 2026-12-19 续记：受限服务就绪查询，内存端点验收

- **已实现**：只在测试宿主注册 `service_readiness`。Runtime 按来源、模式、标准沙盒、目标身份、受信白名单和版本化后端声明筛选服务。模型只能选择服务名，返回仅含目标别名和四种状态之一。当前 Runner、SSH、常驻托管仍不开放查询，`doctor` 保持 `queries: []`。见[服务能力方案](../proposal/sandbox-architecture-proposal.md#服务能力诊断与查询分离)。
- **审批与执行**：复用 `DecisionService` 的单次人工或独立 AI 审查，绑定 Run、Agent、调用、审批策略与目标。执行前复查，沿用持久执行记录和 Run 租约校验。拒绝审批不联系服务；目标拒绝访问返回 `access-denied`。3 秒执行超时、断线、取消或异常响应不重发，不返回底层错误或响应正文。
- **专项验证**：未配置、旧后端、未知操作、目标与参数篡改、历史审批隔离、人工与 AI 允许/拒绝、审计、取消、超时、恢复以及重建 Agent 后换服务重复调用均已覆盖。CLI 和 Web 审批投影、六包 `go vet`、架构检查通过。
- **全量验证**：Linux 独立配置下 `GOFLAGS='-timeout=25m -p=4' make test` 退出码 0，根模块 59 包竞态通过。sandbox、tools、agent、agentruntime、serve/openaiapi、cmd/mothx 六个包的 Windows 和 macOS amd64 测试交叉编译通过，不代表真机运行结果。
- **下一步**：在 mothx-runner 侧用进程间模拟端点验证固定操作与响应约束。未连接真实容器服务、SSH，Windows/macOS 真机仍待远程环境。

## 2026-12-19 续记：服务能力显式声明，主动查询未开放

- **已实现**：可用的 Runner SDK、本地托管和 SSH 托管统一声明 `services.diagnostics: ["docker","podman"]`、`services.queries: []`。策略快照复制服务列表和 SSH 目标，能力进入策略与审批摘要。未声明能力的后端不推断支持查询。
- **查看方式**：`mothx doctor --json` 和 ACP 的 `mothx/doctor` 返回同一项 `sandbox.services`，Native 沿用既有诊断面板。`skip` 表示没有连接容器服务，不表示服务是否就绪。见[工具说明](../zh/security.md#查看服务能力)。
- **提案，未启用**：首个候选操作是对预配置目标做一次就绪检查，仅返回状态枚举。目标端必须独立限制操作和返回字段；不提供容器列表、日志、任意请求或管理套接字。保留人工或 AI 单次审批，不接受 Bash、目录、历史或跨目标授权。见[服务能力方案](../proposal/sandbox-architecture-proposal.md#服务能力诊断与查询分离)。
- **专项验证**：CLI 实际输出、ACP 进程测试、Native 诊断投影、策略快照、本地按需及常驻、模拟 SSH 审批测试通过。六个根模块包 vet 通过，Windows 和 macOS amd64 的 sandbox、tools、doctor、agentruntime 测试包交叉编译通过。未连接真实容器服务或 SSH。
- **Native 菜单**：首次全量回归重现两项英文菜单测试失败。按执行模式方案，能力菜单只显示浏览器与 Web 搜索。改用浏览器选项打开菜单，并验证即使收到旧 `sandbox` 选项也不展示独立沙盒开关；未改客户端生产逻辑。
- **全量验证**：Linux 独立配置下重跑 `GOFLAGS='-timeout=25m -p=4' make test-all` 通过（根模块竞态 59 包、Web 314 项、Native 16 包、npm 3 项、PyPI 10 项），`make native-vet` 通过。

## 2026-12-19 续记：EventStore 读取与后台追加交叉

- **发现**：本轮首次全量回归 58 包通过，`TestSubmitRunPersistsFinalAssistantMessage` 读取最终回复时与自动标题写入交叉。读取先扫描物理批次，再查询 SQLite；两者之间新追加的批次可能只出现在较新的意图记录里，误报 `appended event intent has no event batch`。
- **修复**：Session 层只在 `appended` 或 `committed` 意图缺失对应物理批次时重新扫描并核对一次。保留原有规范读取和列表投影各自的校验方式。正常打开仍只扫描一次；真实缺失、孤立批次、摘要损坏仍拒绝，未提交内容不参与重放。不执行修复写入，不重投工具调用。
- **专项**：确定性测试在首次扫描与意图查询之间追加批次，分别覆盖已追加和已提交状态。原失败的 Serve 用例连续 20 轮竞态通过；缺失、恢复、孤立批次、并发追加和单次扫描约束复测通过。

- **最终回归**：加入读取复查与服务访问测试后，Linux 独立配置下重新运行 `GOFLAGS='-timeout=25m -p=4' make test`，根模块 59 包通过，退出码 0，包含架构、Session、Serve、Runtime、Agent、沙盒和工具。五个涉及生产代码的包均通过 `go vet`。

## 2026-12-19 续记：Docker / Podman 服务访问诊断与目录审批

- **复现**：模拟 Docker 服务连接被拒时，Agent 原先会建议申请额外写目录。临时目录获批后新增 `docker.sock`，原有目录身份检查也不会拒绝。
- **诊断**：同步 Bash、快速返回和分页 `jobs` 对 Runner 的 `nonzero-exit` 结果共用标准错误识别逻辑。`serviceSignal` 区分 `access-denied` 和 `unreachable`，仅作线索，不覆盖退出码、沙盒违规或超时，不复制端点到诊断字段。命中时不再建议目录增权。不主动连接容器服务，不重试，不改变审批权限。合并输出的 PTY 不作识别。
- **边界**：非 Windows 的单次外部工作目录及额外写目录，在审批前和执行前检查直属 `docker.sock`、`podman.sock`，包括指向套接字的符号链接。命中则整组拒绝。AI 审核指引同步明确管理通道不能作为目录授权。非递归检查不覆盖其他路径、网络端点和执行期间的变化，不代表完整服务隔离；没有新增服务授权入口。
- **定向验收**：Linux 临时 Unix 套接字与真实标准沙盒模拟报错，五项策略和诊断测试各通过 20 轮竞态；补充符号链接、同步及延迟返回、审批前整组拒绝后，五项相关测试各通过 3 轮竞态。四包 vet 通过，Windows、macOS amd64 四包测试交叉编译通过。未使用真实容器服务、SSH 或其他平台真机。

## 2026-12-19 续记：托管命令和输入的投递诊断

- **问题**：托管启动请求发出后，连接中断或回执无效会被 Bash 的结构化诊断归为 `launch-failed`，容易被误读为命令未执行。标准输入失败此前只给出文本提示。
- **修复**：握手阶段的传输失败归入 `backend-unavailable`；命令或输入的投递结果无法确认时报告 `delivery-unknown` 和 `retrySafe: false`。输入失败后关闭通道。保留原审批和隔离，不重发、不回退本机。详见[工具说明](../zh/tools.md)。
- **清理回执**：已验证终态后，如果释放任务的回执丢失，保留成功或非零退出码和实际隔离结果，另报 `releaseUnconfirmed: true`。此时不应重跑命令。
- **验证**：Linux 管道模拟启动回执丢失，验证只发送一次；握手拒绝、输入关闭、阻塞取消、诊断分类和清理回执共 7 项通过 20 轮竞态测试。最终代码通过 sandbox、tools 和 architecture 整包竞态测试、Runtime 托管专项及 sandbox、tools 的 vet。使用两仓工作树版本验证本地按需、常驻、PTY 审批和模拟 SSH 两种托管方式，均通过。Windows、macOS amd64 完成 sandbox 和 tools 测试包交叉编译，真机和真实 SSH 仍待提供环境。

- **根模块回归**：Linux 独立临时配置下运行 `GOFLAGS='-timeout=25m -p=4' make test`，59 个包通过，退出码 0。全量测试在补充清理回执处理前启动，最后这项改动以上述整包和专项复测为准。

## 2026-12-19 续记：Responses 重复恢复与 Channels 子任务等待

- **Responses**：测试持有会话变更租约时，旧实现稳定返回 409。现在遇到租约占用或活跃 Run 时，只有所选调用全部已有 `retry_requested` 记录才进入只读核对。复用正常提交的幂等键和请求指纹；命中返回原 `runId`、`idempotent: true`、`newlyRequested: 0`。未命中、仅部分确认均拒绝，不创建新 Run，不执行工具。首次恢复仍须获得变更租约。
- **Channels**：测试提供方原先派发后立即结束父任务，可能按正常生命周期取消子任务。现在使用 `subagent_spawn` 返回的句柄调用 `subagent_wait`，再结束父任务。只调整测试，不改变生产环境的任务取消或事件转发行为。
- **定向验证**：恢复测试改为等待 Runtime 的 `Completion(runId)` 并检查持久化终态，避免依赖两秒内的模型调用次数。恢复、Channels 事件转发和外部子代理投影三项集成测试各通过 10 轮竞态检测；架构测试、相关包 vet 通过。

- **全量验证**：Linux 使用独立临时 `MOTHX_DIR` 运行 `GOFLAGS='-timeout=25m -p=4' make test`，根模块 59 个包通过，退出码 0。此前失败的 Responses 恢复、Channels 子代理事件和 WebUI 跨轮历史用例均通过。

## 2026-12-19 续记：Serve 跨轮提交与后台标题写入

- **根因**：Linux 单跑 `TestServeRunSubmitRetainsHistoryAcrossTurns` 加竞态检测，插桩后 18 次中 4 次第二轮提交返回 `500 run_persistence_failed`。上一轮后台标题可借用同进程下一轮的准入租约，在 EventStore 批次尚未提交时与新一轮写入交叉；后者看到 `reconciling` 后拒绝追加。
- **修复**：Serve 和 TUI 的后台标题共用 Runtime 持久化入口。模型生成不持有写租约；落盘前独立申请空闲会话的变更租约，复查标题和取消状态，写入成功后才投影。会话忙则跳过，后续成功轮次仍可生成。不触发孤儿 Run 恢复，不改 EventStore 健康检查，不重投已受理的 Run。
- **回归**：新增 `TestSessionTitleDoesNotBorrowRunAdmission`，验证准入期间不写、释放后可写；原跨轮测试按返回的 `runId` 等待 Runtime 完成并核对终态，只在第二轮主请求中检查首轮历史。
- **沙盒进度**：P0 诊断、P1 本地作业与逐行交互、P2 本地托管和 P3 SSH 按需及会话常驻已在两仓工作树实现。真实 SSH、Windows 和 macOS 验收待提供环境。常驻绑定当前会话，不含断线认领、远端文件同步或远端 PTY。AI 仅可代审沙盒内单次有限增权，不可批准脱离沙盒。

- **验证**：两项回归测试分别通过 `go test -race -count=20`，并在 Linux 根模块 `GOFLAGS='-timeout=25m -p=4' make test` 中通过。架构测试及 Runtime、OpenAI API、TUI 的 vet 通过。
- **全量未通过**：57 包通过，2 包失败。`TestResponsesRunAPIRecoverStartsFreshAgentLoopAndPreservesTerminalParent` 在后台写标题期间重复恢复返回 409，恢复入口先申请变更租约再核对提交幂等性，需进一步验证冲突来源。`TestRunAgentForwardsRealSubAgentEventsWithChannelSessionID/done` 中父任务结束时子代理被取消，未观察到完成事件。两项分别单跑 3 轮竞态均通过，不视为已修复。

## 2026-12-19 续记：Linux 本地 PTY 逐行交互

- **范围**：Agent 标准沙盒、本地按需或常驻 Runner，需同时设置 `MOTHX_EXEC_SERVER` 和 `MOTHX_EXEC_SERVER_PTY=1`。两仓工作树版本尚未发布，默认 SDK、普通管道和 SSH 不增加 PTY。详见[启用说明](../zh/security.md#本地-pty-逐行交互实验性)及 Runner 设计 §8.2.6。
- **协商与审批**：开关进入策略摘要和首帧绑定，校验 hello 和 start 回执。不兼容或分配失败不重试。每条命令独占 80×24 终端，需要 `pty:true`、`stdin:true` 和 `yieldTimeMs`。打开及每行输入沿用人工或 AI 单次审批，拒绝不消耗输入序号。仅支持末尾一个 LF 的可打印 UTF-8，最多 2048 字节，不支持控制键、EOF、窗口调整或临时写授权。
- **生命周期**：沿用 bwrap 和 Job，标准输出与错误合并，可能回显；输出按字节限量，跨页保留 UTF-8，显示时过滤控制字符。超时、取消及任务结束关闭终端，服务常驻不保留终端。
- **专项验收**：Linux 真实 PTY 与 bwrap 连续 10 轮竞态、Runner 全量竞态和 vet 通过，selftest 17 通过、0 失败、7 跳过。主仓八包定向竞态、架构和 vet 通过，覆盖两种本地托管、逐次审批、非法输入、过期序号、合并输出、跨页中文和 TUI、ACP、Web 投影。Windows/macOS amd64 交叉编译通过，Runner 另通过 FreeBSD amd64 构建。未连接真实 SSH 主机。

- **根模块回归**：Linux 使用独立临时 `MOTHX_DIR` 和 `GOFLAGS='-timeout=25m -p=4' make test`，58 包通过。仅 `internal/serve/openaiapi` 的 `TestServeRunSubmitRetainsHistoryAcrossTurns` 失败；同一临时配置下单独运行 `go test -race -count=3` 三次均通过。全量失败原因尚未确认。另测 PTY 握手缺失、未协商和管道版拒绝，以及 doctor 在本地按需和常驻两种模式下启用与关闭 PTY，均通过。

## 2026-12-19 续记：托管能力诊断

- **默认诊断**：CLI 和 ACP 的 `sandbox.hosting` 复用 Runtime 的 Agent 模式解析，区分进程内 SDK、本地与 SSH 托管以及是否常驻。只检查配置，不启动托管程序或连接 SSH。`sandbox` 仍表示本机后端状态。
- **显式探测**：`mothx doctor --json --probe-hosting` 用独立连接检查所配置目标的绑定、工作区、常驻标识和沙盒能力，随后关闭。不发送工作区命令或命令环境值，不占用现有会话身份，不重试或降级。旧 `--exec-server PATH` 仅检查基础协议，两项互斥。详见[诊断说明](../zh/security.md#诊断当前托管配置)。
- **专项验收**：本地按需和常驻使用工作树构建的 Runner；两种 SSH 模式使用模拟传输和 Linux Runner。CLI、Doctor、Runtime、sandbox、ACP 五包定向竞态通过，覆盖默认不启动、错误脱敏、显式探测、参数冲突和 ACP 不接受主动探测。ACP 版本测试改用独立临时目录，避免扫描宿主会话库。架构检查、四包 vet 和 Windows/macOS amd64 测试包交叉编译通过。未连接真实 SSH 主机。

- **根模块回归**：Linux `GOFLAGS=-timeout=25m make test` 有 57 个包通过，Serve 和 OpenAI API 两包失败。按包单独用 `go test -race -count=1` 重跑 `TestRunWiresSubAgentObserverThroughRealServeRuntime`、`TestListPersistedSessionsSearchUsesOneScan` 和 `TestResponsesRunAPIRecoverStartsFreshAgentLoopAndPreservesTerminalParent` 均通过。全量失败原因尚未确认，不能视为全量通过。

## 2026-12-19 续记：SSH 会话常驻（P3 第二阶段）

- **选择方式**：沿用按需 SSH 的两项配置，另外设置 `MOTHX_SSH_RESIDENT=1`。管理员为同一专用账户与工作区另配 `mothx-exec-resident-v1` 子系统。两仓工作树版本未发布，不替换正式 SDK。详见[启用说明](../zh/security.md#ssh-会话常驻实验性)和 Runner 设计 §8.2.5。
- **所有权与审批**：SessionRuntime 按需持有一条私有 SSH 连接。每个 Run/Agent 独立通道、实例、绑定、Task 和缓存，工作区文件仍共享。服务最多同时 8 条通道、累计 4096 个身份，拒绝复用。常驻模式进入策略摘要和人工、AI 单次审批材料。沿用远端 bwrap、Git 保护和最小环境；不增加文件同步、输入或沙盒外执行。
- **回收**：关闭通道取消所属任务，关闭或切换会话回收服务。每 15 秒心跳，远端连续 60 秒无完整帧结束服务并收回任务；不重连、不重投、不降级。仅为会话常驻，不提供脱离 SSH 的共享守护进程。
- **验证**：Linux 模拟 SSH 传输与真实 bwrap 联调，按需和常驻连续 15 轮竞态通过，覆盖跨 Run 复用、拒绝重复身份、关闭单通道不影响其他任务、会话关闭与审批后变更。主仓七包定向竞态、架构检查、sandbox 和 agentruntime 的 vet 及 Windows/macOS amd64 测试包交叉编译通过。Runner 全量竞态、vet、Windows/macOS/FreeBSD amd64 交叉构建通过，含半帧失联、心跳、通道上限和工作区替换测试。未连接真实 SSH 主机。
- **后续**：先补本地可验证的托管能力诊断与故障提示；SSH 真机的主机密钥、子系统启动、断网回收和 Windows/macOS 实机验收等待用户提供环境。

## 2026-12-19 续记：按需 SSH（P3 第一阶段）

- **启用范围**：Linux Agent 标准沙盒显式设置 `MOTHX_SSH_TARGET` 和 `MOTHX_SSH_WORKSPACE`，与本地托管互斥。远端管理员固定非 root 专用账户、目标和工作区，部署 Runner 子系统 `mothx-exec-v1`。两仓工作树版本未发布，主仓仍使用正式 SDK v0.0.2。见[启用说明](../zh/security.md#ssh-按需执行实验性)及 Runner 设计 §8.2.4。
- **执行与审批**：每个 Run/Agent 独立连接，使用系统 SSH 客户端和严格主机密钥校验。远端固定 bwrap、Git 保护、敏感路径掩码和命令环境；网络未隔离。每条命令绑定目标和远端目录，由人工或 AI 单次审批，不继承本地白名单或历史批准。支持同步、yield、jobs 和 kill，不传本地命令环境、不开放 stdin。文件工具仍在本地，不自动同步。配置错误、连接中断或结果不确定时不重投、不回退本机或取消沙盒。
- **联调**：模拟 SSH 传输，启动真实 Linux Runner 和 bwrap；覆盖账户及目录约束、Git 身份、命令环境、取消和断线、旧版拒绝、错误配置不回退、审批后目标变化、TUI/ACP/Web 审批与恢复。未连接真实 SSH 主机。
- **验收**：Runner 全量、核心包竞态、vet 和 Windows/macOS/FreeBSD amd64 交叉构建通过。主仓七包跨仓定向竞态、vet、架构检查、Windows/macOS amd64 测试包交叉编译和 `make native-vet` 通过。`make native-test` 的 `TestEnglishComposerMenusHaveNoUntranslatedChinese` 单跑仍失败：仅给 sandbox 选项时未展示 Capabilities，未修改 Native。
- **主仓回归**：Linux `GOFLAGS=-timeout=25m make test` 根模块 59 包竞态通过。SSH 初始化改为独立检查文件策略、补充 AI 代审目标要求和错误配置用例后，另跑七包定向竞态、架构检查及 sandbox、agentruntime 的 vet，均通过。
- **下一步**：先确定远端常驻的账户与连接身份、工作区和策略上限、租期与断线清理，再接入可选常驻服务。真实 SSH、Windows 与 macOS 验收等用户提供环境。

## 2026-12-19 续记：本机会话常驻（P2 第三阶段）

- **选择方式**：Linux Agent 标准沙盒在第二阶段的可信程序绝对路径之外，再显式设置 `MOTHX_EXEC_SERVER_RESIDENT=1`。需要两仓本轮工作树版本，未发布；主仓仍依赖正式 SDK v0.0.2。只指定程序时仍按 Run/Agent 启动子进程，两个变量都不设时继续用进程内 SDK。详见[启用说明](../zh/security.md#启用本地托管实验性)。
- **隔离与生命周期**：Runner 设计 §8.2.3。共享 Runtime 按需启动一个子进程，只用继承的匿名控制连接传递独立流端点，不监听本地路径或网络端口。每个 Run/Agent 仍有独立实例、绑定、任务、输入、缓存和审批；同一会话重绑保留进程，切换、解绑、关闭或控制连接断开时回收。不共享 Shell，不保留脱离 Run 的命令，不重连、不重投、不放宽隔离。服务最多 8 条并发连接、4096 个身份，满额不驱逐旧记录。
- **Runner 验收**：Linux bwrap 验证非法控制消息、重复身份、跨连接句柄拒绝、策略上限、并发上限、控制端关闭回收活动与等待绑定的连接。常驻定向竞态连续 10 轮通过。全量测试、执行/策略/SDK 竞态、build、vet、doctor 通过，selftest 17 通过、0 失败、7 跳过，Windows、macOS、FreeBSD amd64 交叉构建通过。
- **主仓验收**：Linux `GOFLAGS=-timeout=25m make test` 根模块 59 包竞态通过。会话切换与服务可用性检查补齐后另跑跨仓定向竞态，验证两种托管模式的审批、输入、结束回收、跨 Run 服务复用、任务及缓存隔离、旧连接拒绝、故障不重启。CLI、ACP、Runtime、TUI、Serve、OpenAI API 六包定向竞态，架构检查、四个核心包 vet 和 Windows/macOS amd64 测试包交叉编译通过。
- **下一步**：P3 先设计预配置 SSH 目标、独立远端策略上限和目标感知审批，再接按需启动与模拟传输验证；不将开发验证工具当产品端点。远端常驻、文件同步与 PTY 尚未接入，真实 Windows/macOS 等远程环境。

## 2026-12-19 续记：本地 exec-server 执行接入（P2 第二阶段）

- **启用范围**：默认仍用正式 SDK `v0.0.2`，无依赖替换。仅 Linux Agent 模式标准沙盒、单工作区、Git 保护和可用的 bwrap；在宿主终端设置 `MOTHX_EXEC_SERVER` 为工作区外可信程序的绝对路径。需要本次 Runner 工作树构建的 `exec-server --bound`，尚未发布。普通 doctor 探测不能替代绑定校验。详见[安全说明](../zh/security.md#启用本地托管实验性)。
- **执行与审批**：共享 Runtime 选择后端。每个 Run 的每个 Agent 按需复用一条私有连接，固定工作区、命令环境、Shell、掩码、Git 保护和缓存边界。托管目标进入策略与审批摘要，执行栅栏后复核参数并使用核对过的环境。需要审批的命令不复用缺少目标绑定的旧批准。沿用原人工及 AI 代审；打开输入、每次写入和 EOF 单独审批。支持同步、yield、jobs 和 kill，不开放额外写根、临时 Git 写入、独立后台或无沙盒重试。断连不重连、不切换目标、不重投。
- **联调**：Linux 真实 bwrap 验证工作区和环境限制、Git/敏感路径、同 Agent 缓存复用及跨 Agent 隔离、增量输出、非零退出、主动停止、Run 结束回收、断连与旧版拒绝。模拟审批验证输入允许/拒绝、审批后参数或环境变化均不执行。Runner 全量、核心三包竞态、build、vet、doctor 通过，selftest 17 通过、0 失败、7 跳过，Windows、macOS、FreeBSD amd64 交叉构建通过。
- **主仓回归**：Linux `GOFLAGS=-timeout=25m make test` 通过，根模块 59 个包竞态回归成功。审批环境快照、回执校验和工具参数收紧后，另跑 agent、tools、sandbox 三包整包竞态，使用 `MOTHX_TEST_EXEC_SERVER` 指向本次构建的二进制重跑跨仓定向竞态，均通过。四个核心包 vet、架构检查及 Windows、macOS amd64 测试包交叉编译通过。
- **下一步**：P2 常驻服务先明确本机连接身份、工作区和策略上限、租期与清理，再实现跨连接的服务复用；服务常驻不等于允许进程脱离 Run。P3 先接 SSH 按需启动，之后再接远程常驻。PTY、Windows 与 macOS 真机验收仍待后续。

## 2026-12-19 续记：本地 exec-server 协议与握手（P2 第一阶段）

- **Runner**：新增 Linux 私有 stdio v1，单连接绑定 Run、工作区和固定上限，复用 SDK Task/Job。支持握手、幂等启动、标准流分页、按序写入和 EOF、状态、取消、释放。断连回收，去重记录不驱逐，断线后不能重投。协议和限制见 Runner 仓库 `examples/exec-server/README.md`。
- **MothX**：仅 `doctor --json --exec-server /绝对路径/mothx-runner` 新增 `sandbox.exec_server` 检查。指定程序须可信且位于工作区外。只发 hello，不发送命令，不持久化设置。默认诊断、工具执行及审批不变，依赖仍为正式 SDK v0.0.2，Runner 新协议未发布。
- **验收**：Linux bwrap 实测独立连接、严格模式只读、工作区替换、重复启动与写入、分页、退出、超时和断连回收。Runner 全量测试、核心三包竞态、build、vet、doctor 通过；selftest 17 通过、0 失败、7 跳过；Windows、macOS、FreeBSD amd64 交叉编译通过。MothX 以本次 Runner 二进制完成跨仓握手，定向竞态、sandbox/doctor/architecture/CLI 整包及相关 vet 通过；sandbox、doctor 完成 Windows 和 macOS amd64 交叉编译。 另验证 4096 条记录满额后保留原结果及查询、释放能力，响应阻塞时取消仍能回收。主仓 `GOFLAGS=-timeout=25m make test` 通过，根模块 59 个包竞态回归成功。
- **下一步**：按[接入门槛](../proposal/sandbox-architecture-proposal.md#执行扩展路线图分阶段实施)补齐策略等价性和逐操作审批绑定，再让 Runtime 显式选择托管。尚未开放托管 bash、跨连接常驻、PTY 或 SSH。Windows、macOS 真机等远程环境。

## 2026-12-19 续记：本地标准输入（P1）

- **接口**：仅 Linux 本机标准沙盒、Agent 模式并且同时具备 `bash`、`jobs` 和 `write_stdin` 时开放。使用正式 Runner SDK v0.0.2 的 `Request.Stdin` 和独立 OS 管道，不依赖未发布 SDK。默认关闭；启动时显式请求 `stdin:true` 和 `yieldTimeMs`。不能与独立后台、单次 Git 或跨目录授权叠加。用法见[工具说明](../zh/tools.md#write_stdin---写入任务标准输入)。
- **授权**：打开管道、写入及关闭分别审批。实际命令、工作目录、任务、输入序号、文本和 EOF 一起提交审核。AI 代审沿用原 DecisionService，手动接管不提供持久允许选项。执行前复核 Run、Agent、策略摘要、任务与原始参数，不接受恢复时复用批准。输入属于有副作用的独立工具，不改变 `jobs` 的读取语义。
- **实测**：Linux bwrap 运行真实 `cat`；模拟审核模型拒绝、允许、重复写入、EOF 后检查宿主文件，最终只有获准文本。验证无隐式换行、跨 Run/Agent/策略拒绝、同序号并发只写一次、阻塞写取消、任务结束关闭、TUI/Web 单次选项及后台恢复不复用。工具、沙盒、Agent、Runtime、TUI、OpenAI API 和 ACP 七包定向竞态通过；相关六包 vet 通过。Windows、macOS 仅交叉编译，不代表已在这些平台开放输入。
- **回归**：`GOFLAGS=-timeout=25m make test` 在 Linux 上通过，覆盖根模块 `go test -v -race ./...`；ACP 整包用时 668.816 秒，超过上次的默认 10 分钟。未修改仓库测试时限。审批上下文收紧后另跑七包定向竞态、架构及四个核心包整包测试，均通过。tools、sandbox、agent、agentruntime 测试包均完成 Windows、macOS amd64 交叉编译。
- **余项**：服务级权限与诊断、PTY、可选本地 exec-server 和远端 SSH 托管尚未启用。继续等待 Windows、macOS 真实 SSH 环境。

## 2026-12-19 续记：本地能力诊断和增量输出（P0/P1 首批）

- **策略与结果**：本地后端的平台、写范围、拒绝项、进程树及输出能力进入策略和审批摘要。Runner 启动失败与普通非零退出分开；错误文本只记为权限信号，有实际违规归因才能报告沙盒违规。失败不自动取消沙盒、不重放。临时笔记内容已并入方案，原文件已删除。
- **任务**：`bash.yieldTimeMs` 独立于执行超时，调用返回后能用 `jobs` 等待和增量读取，`kill` 可停止任务。每个任务两路合计保留最近 1 MiB，每页 16 KiB，游标过期报告丢失字节数。快速完成且单页可容纳时返回普通结果，不保留记录。只有本 Run 可以访问此类任务，结束即取消。普通 `async` 服务不变；跨目录后台任务仍有 Run 和时间限制；Git 单次写授权只允许同步执行。
- **验证**：Linux 上模拟模型发起真实沙盒命令，跨工具轮次读到运行中输出，Run 结束后任务退出。覆盖隔离、取消、超时、过期游标、并发读和权限误判。Runner 构建、vet、全量测试和执行/策略/SDK 竞态测试通过，Linux selftest 17 通过、0 失败、7 跳过。Runner 完成 Windows、macOS、FreeBSD amd64 交叉构建；MothX 的 tools 和 sandbox 测试包完成 Windows、macOS amd64 交叉编译，非真机验收。
- **MothX 回归**：tools、agent、agentruntime、sandbox、architecture、serve/openaiapi 六包常规测试通过；tools、sandbox、architecture 整包和 Agent/Runtime 相关定向竞态测试通过。`make test` 在 ACP 包累计 10 分钟后超时，当时 `TestACPStdioProcessSessionMetaProjectsAndFork` 执行约 5 秒，该例单独 `-race` 复测通过。不能视为全量竞态通过。
- **首批结束时未完成**：Runner 新增 `doctor.sdkJobs` 仍在工作树，主仓继续使用正式 SDK v0.0.2。服务级权限与诊断、交互输入、PTY、本地 exec-server 和 SSH 托管尚未启用；Windows、macOS 真机待提供 SSH。

## 2026-12-19 计划补充：执行目标与进程托管

**审批边界已确认：允许 AI 代审沙盒内的单次增权，不允许 AI 批准取消沙盒。** 当前不开放 Agent 单次原生执行，不自动取消隔离或重放命令。将来是否提供仅人工确认的入口另议。

已纳入[执行扩展路线图](../proposal/sandbox-architecture-proposal.md#执行扩展路线图分阶段实施)。先统一能力诊断和本地进程交互，再做可选本地 exec-server，随后复用协议支持远端按需启动或常驻托管。Runner 仓库已有远程验证工具 `hack/tasker`，不等于 MothX 已接入生产级远程 Job。Windows/macOS 真机仍等 SSH。

## 2026-12-19 续记：启动校验、恢复与缓存清理

- **Git**：授权摘要绑定工作区和元数据文件身份，已验证缺失变存在、同名目录替换及无效 `commondir` 不再沿用授权。Linux 在 bwrap 就绪后、放行原命令前复核策略。真实启动握手中替换 `.git` 后，原命令未执行。普通仓库屏蔽已有 `.git/modules` 和 `.git/worktrees`；不支持的工作区内嵌套 gitdir 拒绝执行。关联工作树共享 `config`、`packed-refs` 可读不可写，真实 Git 打包引用后暂存、提交通过。
- **审批**：首个终态不可逆，重复 pending 不延长原期限或撤销接管。双进程测试验证另一进程可重放同 ID 的人工请求，但不能越过执行租约代答；持有者答复后再次刷新移除旧投影。孤儿 Run 恢复在原事务中把超时请求标为 `timed_out` 并保留接管审计。
- **后台恢复**：Serve 的 Responses 恢复读取 Runtime 决策记录，核对调用、参数、策略摘要及决议身份。可确认的人工接管重新绑定到原 ID，保留原期限，不再启动 AI；已决 Git 与跨目录授权不自动复用。模拟审批覆盖匹配、摘要或参数变化、空调用 ID、错配决议、后续取消、人工接管、已过期和等待中超时。另用本地模拟上游验证 Responses 续跑，未连接真实模型。
- **缓存**：`mothx doctor` 默认只读展示 Runner 任务数及字节数。显式 `--clean-sandbox-cache` 只回收带本版标记、目录身份匹配、标记满一小时且可独占加锁的残留。测试只使用临时目录，验证活跃子进程、陌生任务及被替换目录不会被误删，持有进程退出未清理后可回收。Linux 已实跑无外部依赖的离线 Go 编译及新 Run 冷缓存。

**回归结果**：Linux 上 `internal/agent`、`internal/agentruntime`、`internal/sandbox`、`internal/serve/openaiapi`、`internal/doctor`、`cmd/mothx`、`internal/architecture` 七包完整测试联合复跑通过。首次联合运行中 OpenAI API 包失败，单独复跑和再次联合运行均通过，首次失败原因未定位。沙盒、诊断、架构整包及其余四包相关定向 `-race` 通过。

**剩余验收：**

1. SDK 仍是进程级 `ProtectGit`，启动前复核不等于运行中动态逐仓库保护。保留其他非标准布局和运行期间目录变化的验证项。
2. 待测真实后台服务异常退出到重启的完整链路、外部委派、真实模型误拒率，以及有第三方依赖的离线构建与长时间磁盘占用。双进程观察与租约拒绝不代表已实现跨进程远程代答。
3. Windows、macOS 仅做沙盒测试包交叉编译，不算真机验收。按用户安排，等待 SSH 后再测 Shell、权限、取消和缓存清理。

## 2026-12-18 续记：Git 隔离、审批接管与规划快照

- **普通仓库**：`git_access` 不继承配置和会话额外写根。关联工作树仅补回验证过的元数据路径。普通、关联和跨目录 Git 共用嵌套 `.git` 屏蔽。Linux bwrap 已验证同一 Run 内并发普通命令和后续命令不能写入受保护元数据；测试检查宿主文件，不把进程内临时掩码目录当作宿主写入。
- **接管**：TUI `F2`、Web `take_over` 和 ACP `mothx/approval/takeover` 都由 `DecisionService` 仲裁。Native 按 `approvalTakeover` 能力显示入口。接管写入带 `manualTakeover` 的 pending 记录，保留 ID、原期限及请求投影。写入失败不撤销审核；成功后迟到的 AI 允许、拒绝和自动兜底都不能关闭人工请求。Native 不再把 AI 已决后的协议清理显示成取消。
- **授权依据**：本地受管子代理从父任务取得用户请求与补充，以子代理自身的工具目标、工作目录和策略审查，子任务指令不能自行授权。后台恢复测试重新打开已落盘的会话，在模拟模型收到的材料中核对最近真实用户请求，排除旧请求、系统注入和工具结果。
- **只读规划**：TUI、Web 和 ACP 提交快照与执行共用规划判断和只读工具过滤，记录版本并计入策略摘要。讨论中不显示可写根和审批者；前台退出、失效确认不开放工具。远端后台请求不能确认执行。非交互入口不声明接管能力。
- **复测**：Linux 相关七个 Go 包的定向 `-race`、架构检查、ACP stdio 进程测试、Web 314 项单测、构建、端到端冒烟、Native 审批定向竞态测试和 `native-vet` 通过。`make -k test-all` 中 ACP 整包超过 10 分钟；单独 `go test -timeout 20m -count=1 ./internal/acp` 通过（非竞态）。Native 全量仍失败于既有 `TestEnglishComposerMenusHaveNoUntranslatedChinese`、`TestEnglishCapabilityFallbackNamesHaveNoUntranslatedChinese`。渠道 `done` 子用例单独竞态复跑 5 次通过，本次全量未复现，原超时原因未定。

**当时剩余工作（最新状态见文首）：**

1. 验收非标准 Git 布局和启动前后目录变化。`mothx-runner v0.0.2` 的 `ProtectGit` 仍按进程生效，预先枚举不等于动态逐仓库保护。
2. 验收多进程断线重连与并发接管、真实后台服务恢复、外部委派和真实模型误拒率。当前并发测试在同一决策服务内竞争，模型为模拟实现。沙盒保留宿主网络。
3. 验收离线依赖、新 Run 冷缓存、长任务磁盘占用和异常退出残留。不以放开宿主缓存或 Home 代替隔离。
4. **按用户安排暂缓** Windows 和 macOS 真机验收，等提供 SSH 后再测。Windows 当前顺序为 `pwsh.exe` → `powershell.exe` → 内置 `busybox.exe` → `cmd.exe`，需核对 Shell、令牌权限、缓存清理和取消。既往交叉编译不算真机验收。

## 2026-12-18 前次交接：跨目录与构建缓存

**结论：主流程已接通，方案尚未全部验收。** 正常编译测试不应为写缓存打断用户，也不应因此开放整个 Home。确需越界时，Runtime 先检查硬限制，独立审核者再按用户原始意图核对具体目标和影响，Runner 只兑现这一次的权限。拒绝后检查已有副作用，继续可独立完成的工作，不自动重跑、不降级为 Yolo。

- **发布**：`mothx-runner v0.0.2`（`9feb9ef`）已推送 GitHub、Gitee，两个远端标签一致。MothX 的 `sandbox` 分支在 `aedb8d29` 基础上接入正式版本，无本地 `replace`；Go 校验库哈希、`go mod verify` 和 CLI `version` 均已核对。
- **跨目录**：文件工具按单文件申请；在另一项目执行用 `bash.workDir`，同一命令写多个项目用 `additionalWritablePaths`（最多 8 个已有目录）。审批同时展示命令、工作目录、额外目录和后台时限。默认 AI 代审，可关闭或接管。`cd` 不扩权，不写入长期规则，不与 Git 元数据审批合并。外部工作目录不继承原项目写权限。
- **构建缓存**：Runner 为隔离任务设置 `XDG_CACHE_HOME` 和 Go、Node、Python、C/C++、Zig、NuGet HTTP 等缓存变量；单次 `WorkDir` 不改任务默认目录。MothX 在相同 Run、后端、策略下复用普通命令的任务，结束或取消后等待使用者释放再清理。临时 Git 授权、外部命令和脱离 Run 的后台命令各自独立。未开放宿主通用缓存、依赖仓库、用户配置或凭据，显式环境覆盖仍受原有文件权限约束。
- **验证**：Runner `make check race cross` 通过；Linux `selftest` 17 通过、7 跳过、0 失败。只读沙盒实跑 `go test ./internal/env`、`npm cache verify` 和 Python 写入 `PIP_CACHE_DIR`。MothX 在可写缓存环境跑 `go test ./internal/agentruntime ./internal/sandbox ./internal/tools ./internal/serve/openaiapi ./internal/agent ./internal/architecture` 全部通过。Linux 真实 bwrap 下 `TestRunnerRunCache`、`TestRunnerCommands`、`TestExternalWritablePathsInSandbox`、`TestExternalCommandInSandbox` 等定向竞态测试通过；AI 允许与拒绝使用模拟模型。

- **原问题复测**：使用正式模块构建的 Runner CLI，在 Linux bwrap、`strict`、`enforcement: full` 下以只读项目和全新任务缓存执行上述六个包（`-p 5`）。六包全部通过，退出码 0，耗时 2 分 27 秒。`go env GOCACHE` 指向 `~/.cache/mothx-runner/tasks/<任务 ID>/cache/go-build`，没有给宿主 `~/.cache/go-build` 加写权限。沿用已有模块依赖，这不是全新依赖下载测试。

- **根模块回归**：前次 `make test` 只有 `internal/serve/channels` 的 `TestRunAgentForwardsRealSubAgentEventsWithChannelSessionID/done` 失败。复测结果见本文开头。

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
- [x] `TestProjectGitGrantIsolation` 验证普通仓库额外写根移除、已有嵌套仓库屏蔽、取消、同一 Run 并发及后续保护。
- [x] `TestBackgroundApprovalReviewRecoversIntentFromHistory`、`TestSubAgentReviewUsesParentIntentAndChildWorkspace` 核对恢复和本地子任务审核材料。
- [x] `TestTakeoverCompetesWithReviewCommit`、`TestTakeoverReplayKeepsDeadlineAndRequest`、`TestLegacyReviewReplayPreservesHumanDecision` 覆盖并发仲裁、写入失败、恢复与历史 `ask_user` 审计。`TestWebTakeoverRetainsPendingApproval`、`TestACPApprovalTakeoverWireAndReplay` 覆盖 Web 和 ACP 投影。
- [x] `TestPlanVersionConfirmationSurvivesReload` 对比三个交互来源的策略与 Agent 工具，`TestSubmitRunPolicyRecordsReadOnlyPlan` 检查 Web 持久化快照的序列化结果。

## TUI 仍弹出人工审批框

修复前有两个原因。旧版加载已有全局配置时先关闭代审，导致缺少 `approval.aiAutoReview` 的用户进入人工审批。旧设置页还会按默认模式隐藏开关。另一条路径发生在已开启代审时，TUI 启动审核后仍把请求交给人工弹框，导致焦点被抢走，输入中的 `y`、`n` 或回车还可能提前决定审批。

现在三条全局配置加载路径都从相同默认值开始合并。缺少 `approval` 或 `aiAutoReview` 时启用 AI，显式 `false` 仍由用户审批。旧版若省略了关闭值，升级后需重新关闭。`defaultMode` 独立解析，只有缺失或空值采用 Agent。微信和飞书保留强制 Yolo，定时任务和知识库索引沿用各自策略。

现在 `/settings` →「默认值」始终提供「Agent AI 自动审批」，仅 Agent 模式生效。后台审核只显示工具名和 `F2` 提示。用户接管时，`DecisionService.TakeOverApprovalReviewWithStore` 记录接管后取消审核并撤销已返回结果的提交资格，保留原请求等待人工决策。并发请求分别处理，审批和问题全部解决后才恢复运行。拒绝写入后保留输入草稿，写入失败显示实际错误。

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
