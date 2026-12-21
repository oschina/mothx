# 沙盒架构方案：MothX 与 mothx-runner 的职责

2026-12-20 修订。已接入独立的 `mothx-runner` SDK，产品策略和验收仍在重构。设计依据见[关于沙盒和审批的思考](sandbox-and-approval-philosophy.md)，模式、决策和迁移以[执行模式与审批方案](execution-mode-and-ai-approval-proposal.md)为准。实测结果见[Git 与沙盒验证记录](../notes/20261217-git-approval-sandbox-sync.md)。

## 本轮重构的边界

| 归属 | 职责 |
|---|---|
| `internal/agentruntime` | 从来源、模式、任务和用户意图生成有效策略，选择审批者，通过原 `DecisionService` 仲裁。对同一调用只作一次决定 |
| Agent Core 与工具 | 执行前核验冻结的权限和调用身份。进程内文件工具也遵守只读任务、工作区边界、显式拒绝和受保护路径 |
| `internal/sandbox` | 将有效权限映射到 SDK，检查可用性，传递本次授权，返回真实执行结果。不能自行选择审批者或放宽权限 |
| `mothx-runner` | 负责平台后端、进程隔离、路径保护、能力探测与任务清理。平台内部实现归独立库维护 |
| TUI、Web、ACP、Native 等 | 展示同一有效权限、审批状态和原因，提交用户响应或主动接管，不在客户端重新分类 |

## 权限契约与验收

四端状态见[收敛核对](../notes/20261217-git-approval-sandbox-sync.md#2026-12-20-收敛核对tuiacpnativewebui)。Standard 后端不可用时，管理器保留不可启动命令的文件策略，工作区重绑不改变隔离要求。TUI、ACP（含 Native）和 WebUI 通过 `PolicySnapshot.IntentFields` 写入执行意图，保留实际能力、后端错误和工作目录。记录、客户端展示和真机验证分别验收。

1. **项目可写，系统受保护。** MothX 移除产品层 Strict。Agent 正常使用工作区可写的隔离环境，保留宿主、凭据、项目外资源和安全配置的保护。旧只读意图、只读规划和更严格的来源限制不能静默放宽。独立库支持的级别无需全部暴露给产品。
2. **目录按读、写、拒绝分别处理。** 参考 Codex `workspace-write` 的文件系统分层，不采用其默认禁网策略。本地 Linux Shell 默认只读挂载宿主目录，普通命令可写项目和明确授权的目录，使用任务临时空间。`.git` 和项目治理文件保留写保护。`allowedRead` 不授予写权限，也不与局部屏蔽冲突；`deniedPaths` 优先，涉及工作区根或与额外写授权冲突时仍拒绝。进程内文件工具和跨工作区操作仍按各自的已授权范围执行。
3. **保证日常 Git 可用。** 默认允许读取必要的元数据。正常 `git add`、`git commit` 需要临时写权限时，仅授权本次调用所需的仓库范围。解析普通仓库与 linked worktree 的 `.git`、gitdir 和共享目录，验证仓库归属、规范化位置及实际写入目标。项目文件中的路径声明本身不构成授权。不能为一次提交开放无关仓库或整个外部父目录。
4. **按完整效果审批。** 复合命令的所有段共享这次进程权限，不能让一个 Git 子命令替其他段取得无关权限。无法限制时拆分并重新评估，不能自动重放已有副作用的操作。授权与真实命令、cwd、目标和权限摘要绑定。拒绝、取消、并发调用、后续命令和子 Agent 均不得继承。
5. **不隔离网络。** 所有模式、执行后端和单次授权都保留执行宿主的网络，不设置禁网开关，不因联网本身单独审批。`allowNetwork` 仅供旧配置兼容，取值不改变网络行为。上传、远端修改与敏感数据外发另按实际影响判断。连接能力不授予凭据或宿主套接字访问权。部署侧网络限制由执行环境实施，MothX 不绕过这些限制。Linux 验收须核对宿主网络命名空间并实测本机 TCP 连接。
6. **不依赖人工在线。** Agent 默认由独立 AI 代审，关闭后才由用户自行审批。用户可主动中断或接管。AI 审查不可用、超时或证据不足时本次不授权，不自动改为等待人工。

验收按平台检查真实效果。普通仓库及关联工作树都要验证获准后能完成提交、下一次调用恢复保护。文件工具与 Shell 对同一受保护目标应得出一致结论。不能用策略字段断言或跳过的集成测试代替验收。

### 配置刷新与本地 Run（2026-12-20）

- Linux 在配置合并后、构建策略前识别[两版历史默认拒绝列表](../zh/configuration.md#deniedpaths-平台默认值)，不在 Git 审批或 Runner 启动时移除限制。旧配置没有记录列表来源，按完整内容和顺序精确匹配。自定义的拒绝规则和直接传给 SDK 的策略不因 Git 获批而放宽。无法执行时不降级、不重放。
- 部署要求与用户设置分开保存。Runtime 取来源、模式、启动参数、部署要求和当前设置中更严格的限制。更新可变偏好不移除部署要求；显式撤销部署要求也不移除 Agent 的最低隔离或仍有效的旧 Strict。
- 同一工作目录、同一级别不足以复用后端。须按当前工作区重新规范化并核对路径、Git 保护、环境等选项。失效时不能复用旧的可写根。无效策略和托管错误不能转为直接执行。Serve 在发布前校验各会话的沙盒；刷新不意味着持续监听配置文件。
- WebUI、本地 Chat 和 ACP（含 Native）将提交时的后端或失败原因与 Run、会话、注册表、工作目录和模式一起绑定，构建时只消费一次。仅可序列化的策略事实进入意图记录，重试和恢复不能从中取回一次性授权。TUI 先构建 Agent，再记录其实际后端。明确撤销正在执行的任务仍需取消该 Run。
- 由 Agent 请求的工作树，其启动命令同样使用子任务的沙盒解析路径。创建和复用请求触发的新检出均适用。要求托管时不使用宿主 Shell 初始化本地工作树。独立的工作树管理操作仍由工作树管理器按应用设置执行，不等于 Agent 工具授权。

## 执行扩展路线图（分阶段实施）

把三个问题分开：**在哪台机器执行、谁持有进程、这次允许什么操作**。默认仍是本机、进程内 SDK、按当前策略隔离。远程不代表原生执行，服务常驻不代表 Shell 常驻。任何目标不可用都不自动切到另一台机器、另一份工作区或更宽权限。

### 两仓现状与分工

- MothX 的 `internal/agentruntime` 仍是 Run、执行租约、审批和恢复的唯一所有者。沿用工具层的 `JobManager` 投影进程状态，不让托管端建立第二套 Agent、会话队列或审批记录。前端只展示 Runtime 授予的能力。
- MothX 使用正式 `mothx-runner v0.0.5`。默认通过 SDK 的 `Task.Start`、标准流、Job 等待和取消接口管理进程。Linux 可显式启用同一 SDK 提供的 `exec-server`。Runner 的 `doctor.sdkJobs` 只报告 SDK 能力，托管能力还须按部署方式协商。开发验证工具 `hack/tasker` 不参与产品执行。

**基础能力（P0/P1）**：本机后端探测结果进入策略与审批摘要。执行结果单独报告实际隔离与缺口，权限文本仅作线索，不据此自动重试。`bash.yieldTimeMs` 在同一 Run 内交还控制权，`jobs` 按字节游标读取有限输出；任务到时、被停止或 Run 结束时取消。单次 Git 元数据写入只允许同步调用，跨目录授权不能使用 `yieldTimeMs`。普通 `async` 服务保留原生命周期。

**增量输出（P1–P3）**：托管协议按 stdout、stderr 分别读页。工具层保留一个 `jobs` 游标，两路共享最近收到的 1 MiB，每页最多 16 KiB。缺口只推进逻辑游标。先交付缺口前的缓存，下一页再报告跳过量，每页的游标增量等于两路原始数据字节数加 `dropped_bytes`。同一路跨写入的 UTF-8 前缀最多暂存 3 字节，其他流照常可读。该路发生丢失时，未补齐的前缀计入缺口。进程结束时剩余字节按原样交给平台解码。服务错误线索只取本地保留的最近连续 stderr，最多 16 KiB，不跨 stderr 缺口拼接。

**本地管道（P1）**：首版仅开放 Linux 本机标准沙盒的 Agent 模式。Runtime 根据本次执行后端及工具清单同时开放 `bash.stdin` 与有副作用的 `write_stdin`；`jobs` 不负责写入。使用 SDK 的 `Request.Stdin`，每个 Job 一个独立管道，不复用 Shell。打开管道必须显式指定 `yieldTimeMs` 并单次审批，禁止与临时写授权或独立后台服务叠加。每次输入与 EOF 按实际命令、cwd、原 Agent、Run、策略摘要、任务和输入序号重新审批；并发同序号至多一次写入。默认不打开管道；任务结束或写入结果不确定时关闭，不自动重传。

**托管诊断**：`sandbox.hosting` 复用 Runtime 的 Agent 模式托管选择和权限校验。默认 CLI 与 ACP 仅检查配置，不启动服务、不建立 SSH 连接。CLI 显式指定 `--probe-hosting` 时，使用独立连接和精简绑定，验证所选按需或常驻模式的 hello，不传命令环境值、不发送 start、不占用已有会话身份。与仅探测指定本地程序基础协议的 `--exec-server` 互斥。握手成功不是执行授权；失败不重试、不回退。

**本地 PTY 逐行交互**：仅在显式选择本地托管并启用 `MOTHX_EXEC_SERVER_PTY=1` 时协商 Runner §8.2.6。协商进入策略摘要，失败不回退。`bash` 需同时指定 `pty:true`、`stdin:true` 和 `yieldTimeMs`，不得追加临时授权。打开及每次 `write_stdin` 分别走单次审批，标明合并输出和可能回显；仅支持一行可打印文本加 LF，不支持 EOF、控制键或调整窗口。终端随命令或 Run 回收；不提供交互登录、共享 Shell 或远端 PTY。

**本地托管协议（P2 第一阶段）**：Linux 单连接 stdio v1（Runner 设计 §8.2.1）。`doctor --exec-server /绝对路径/mothx` 可探测内置或独立的服务端。该探测只发送 hello，不发命令，不改变执行后端。握手证明的是对端当前声明的能力，不是本次工具授权，也不能证明支持第二阶段的绑定配置。

**接入门槛**：普通 v1 的固定 clean 环境不足以表达 MothX 的限制。第二阶段使用 `--bound`（Runner 设计 §8.2.2），将工作区、deny、凭据掩码、Git 保护、cwd、环境与缓存约束绑定到可强制执行的策略，并在启动和写入时核验 Run、Agent、工具调用与适用的单次审批。约束无法等价表达时拒绝托管，不忽略限制、不重试、不改用默认 SDK 或原生执行。

**P2 第二阶段范围**：仅从宿主进程环境的 `MOTHX_EXEC_SERVER` 显式选择工作区外的可信绝对路径，不能由项目、工具参数、env.json 或 PATH 指定。共享 Runtime 固定后端并将托管身份纳入策略摘要。仅支持 Linux Agent 标准沙盒、受保护 Git、单根、同步或 Run 内 yield 任务。父进程在独占管道发送一次受限配置，核对绑定摘要后才可下发已通过原审批和执行栅栏的工具调用；每个 Run/Agent 复用同一连接，不跨策略共享缓存。断线、审批上下文变更、无法表达的策略、独立后台和临时写授权均拒绝，不自动重连。默认进程内 SDK 保留原有授权能力。

**P2 第三阶段：本机会话常驻**。在宿主已指定 Runner 绝对路径时，额外设置 `MOTHX_EXEC_SERVER_RESIDENT=1`。SessionRuntime 持有一个按需启动的服务，首个托管任务锁定程序、工作区身份与策略上限。通过独占匿名控制连接为每个 Run/Agent 传入私有管道，沿用相同的绑定、审批与回执。连接结束即取消对应 Job；同一会话重绑保留服务，切换会话、解绑或关闭则停止服务并回收所有剩余任务。常驻不复用 Shell、Task 或跨连接缓存，不监听端口，不续跑、不自动重启。此阶段不含 SSH 传输或独立部署的共享服务。

**P3 第一阶段：SSH 按需启动**。Linux 宿主通过 MOTHX_SSH_TARGET 与 MOTHX_SSH_WORKSPACE 显式指定已配置的 SSH 目标和固定远端目录，不能同时选本地托管。只用系统 SSH 客户端和固定子系统 mothx-exec-v1，严格校验主机密钥、无交互、无转发、无连接复用。远端独立固定同一目标、工作区与标准沙盒，拒绝策略不兼容、目录或 Git 身份变化。首版只允许标准默认拒绝路径、Git 保护、同步或 Run 内 yield、jobs 和 kill，不传本机环境，不开放 stdin。命令必须逐次审批，展示目标、远端 cwd 和限制，不能从本机白名单或历史批准推导授权。文件工具仍作用于本地。SSH 不可用或回执不确定不重投、不转本机。远端常驻另行验收。

**P3 第二阶段：SSH 会话常驻**。仅在已配置 SSH 目标时显式启用 `MOTHX_SSH_RESIDENT=1`，独立子系统 `mothx-exec-resident-v1`，不混用本机托管。沿用 SessionRuntime 的会话常驻所有权与关闭时机；同一连接串行交换控制帧，作业可以并发。每个 Run/Agent 独立通道、审批、工作区身份校验和任务状态，常驻标识进入授权摘要和展示。每 15 秒心跳，远端 60 秒无完整帧收回租期；关闭通道取消所属任务，关闭会话取消全部任务。连接损坏不重连、不重放、不降级。详见 Runner 设计 §8.2.5。

### 交付顺序与验收

| 阶段 | MothX | mothx-runner | 验收门槛 |
|---|---|---|---|
| P0 能力与诊断 | 冻结执行目标、工作区、策略摘要、能力与限制；区分策略拒绝、启动失败、服务不可用和普通非零退出 | 结构化报告实际平台、隔离强度、缺口、标准流及进程控制能力 | 未知原因不推断为可升级；失败不重跑。旧版只开放已确认的能力 |
| P1 本地进程交互 | 扩展 `bash` 的等待时长和 `jobs` 的增量输出，按能力开放输入与停止。等待返回不等于执行超时 | 复用 Job 与标准流；管道和 PTY 分开协商 | 同策略可复用缓存但不共享 Shell。输出有界，游标过期可见，跨 Run 操作拒绝；后续输入不得继承一次性扩权 |
| P2 可选本地 exec-server | 默认直连 SDK；显式选托管后沿用同一工具与事件契约 | 先做本地受控连接，托管独立进程树；提供能力查询、启动、读输出、写输入、状态和取消 | 服务可常驻，进程默认随所属连接或 Run 结束。重复启动请求不重复执行；无权连接不能观察或控制其他任务 |
| P3 远程执行 | 只选管理员或用户预配置的目标和工作区，审批展示目标、远端 cwd 和实际权限；首版仅远程命令，不承诺自动同步文件 | 同一托管协议先经 SSH 标准流按需启动，再支持连接已部署的常驻服务。远端独立校验本机策略上限 | 两端取更严格约束；远端解析路径和 Git 身份，工作区、环境和缓存按目标分离。断线、版本不兼容、策略变化均不回退本机 |
| 贯穿 P0–P3：沙盒内增权 | 允许独立 AI 代审单次增权，用户可接管 | 仅兑现被批准且能强制限定的范围 | 拒绝、取消、目标变化或能力不足时不执行；后续命令不继承。禁止 AI 批准原生执行 |

**连接和恢复。** 每次启动绑定目标、工作区、Run、工具调用和幂等请求 ID。进程句柄只在对应身份与服务实例内有效，不能用裸 PID 授权。仅在原连接可用时查询状态。断线不重连、不自动投递，恢复相同工具执行键时沿用原记录。禁止将审批凭据、宿主完整环境或连接密钥写入模型上下文和日志。

| 最后确认的阶段 | 客户端结果 |
|---|---|
| 发出启动请求，未确认启动 | `delivery-unknown`，不推断命令未执行 |
| 已确认启动，未取得有效退出状态 | `delivery-unknown`、`exitUnconfirmed: true`、`retrySafe: false`。仅停止本地收集，不宣称进程已退出或已取消。同步命令显示 `unknown`，yield 任务保留 `jobId`、游标和缓存 |
| 已确认退出，仅缺清理回执 | 保留退出码和隔离证据，另报 `releaseUnconfirmed: true` |

**Serve 进程崩溃。** 区别于连接断开，Serve 异常退出时可能没有任何退出回执或可用缓存。仅当 Runtime 取得该 Run 的恢复租约并复核所有权后，才处理同会话、同 Responses 归档轮次（`runID` 或 `runID:…`）的工具调用。已归档的远端 `completed` 不能证明本地调用成功。对结果未知的有副作用调用，禁止自动挂接，手动 `reconnect` 也不能代替确认。仍可恢复的纯只读远程任务保持原有策略。

**WebUI 仅恢复轮询。** 本地 Run 仍在运行、原意图与打开的会话轮次一致、最新远端记录为 `queued` 或 `in_progress` 且未请求取消时，才考虑继续查询。Runtime 在同一快照中按归档创建顺序与事件序号逐轮核对，首个请求对应 `remote_started`。没有续调时，不允许存在本地工具执行记录。

每次上游接受工具结果并返回新响应 ID 后，`remote_continuation` 记录前后两轮的本地 ID、远端 ID、provider、端点摘要、状态和工具调用标识，不复制参数、结果正文或审批。每个前序请求必须已完成，已提交的调用与同轮持久化的完成记录及结果一一匹配。最新请求不得已有工具执行。缺失确认、身份矛盾、状态回放或新请求尚无远端 ID 时，不回退到旧请求。此规则同样适用于手动 `reconnect`。

Serve 复查 provider 配置名、API、原模型、后台开关及端点摘要。摘要只用于识别已配置的 API 基址是否改变，不是服务器实例证明或执行授权。恢复沿用原 Run 和会话轮次，不构建 Agent，不做状态回放或工具续调。获得文本后交给 Runtime 的终态事务提交；工具请求、过期和响应身份冲突均不触发重发。详见[操作说明](../zh/serve.md#serve-重启后继续查询远端任务)。

本地收尾时，在同一事务内将仍为 `running` 的执行记录改成 `interrupted`，先写 `tool_progress`，再写 Run 终态、关闭会话轮次和完成恢复；任一步失败则整笔回滚。未知副作用标记 `retrySafe: false`、`sideEffectState: unknown` 和 `retryMode: decision_required`。不重放原命令、不撤销沙盒、不自动生成 `retry_requested`。WebUI 经验证的终态记录允许[显式确认恢复](../zh/serve.md#serve-重启后处理未确认的工具调用)，以新 Run 重新检查实际状态和执行权限。去重范围限于本地执行键和恢复提交键，不承诺外部副作用恰好一次。

**离线缓存。** `jobs` 仍按原 Run、Agent 和策略摘要检查归属。仅当 SSH 常驻服务不可用且目标配置仍匹配时，允许 `jobs` 使用原目标信息核验本地缓存。该路径不提供命令环境授权，不放宽 Bash、输入或停止的检查。`more: false` 仅说明可读数据已取尽。断线续跑、重新认领和跨 Run 缓存不在本阶段范围内。

**远程工作区。** 首版明确区分本地文件工具和远端命令；没有映射或同步证明时不能将本地编辑描述为已经在远端生效。远程文件工具、产物取回和自动同步另行设计，产物仍通过 Runtime 发布。先以 Linux 本地子进程与模拟传输做契约测试，再验收真实 SSH；Windows、macOS 按用户安排后置。

**单文件部署。** Linux 版 `mothx exec-server` 与独立 `mothx-runner exec-server` 共用 Runner SDK 的 `RunExecServerCLI`。MothX 只转交参数、标准流和退出状态，不另写协议或审批逻辑。宿主仍显式选择程序或 SSH 子系统，默认不启动服务。Linux 的 `make build` 直接链接正式 SDK v0.0.5，无需本地替换或专用构建标签。见[部署说明](../zh/security.md#单文件部署-exec-serverlinux-实验性)。

### 单次增权与原生执行的边界（2026-12-19 决定）

**允许 AI 代审沙盒内的单次增权，不允许 AI 批准取消沙盒。** 当前不开放 Agent 单次原生执行入口。将来是否增加仅限人工逐次确认的入口，另行评审，不阻塞进程交互、远程执行或常驻托管。

1. 主 Agent 可以在执行前直接申请最小范围，不必先制造失败。Runtime 先核对来源、只读约束、显式拒绝和后端能力，再交给 `DecisionService`。审核者只决定是否同意已列明的范围，不能自行扩大它。
2. 现有范围包括单次 Git 元数据写入、外部文件、跨项目工作目录和额外写目录。未来的服务能力只有在后端能强制限定操作和目标时才可纳入。Docker/Podman 的完整管理通道不等于只读查询，不能按普通目录增权处理。
3. 审批绑定实际操作、执行目标、工作目录、权限差异、调用身份和策略摘要。变更后原授权失效，不得通过交互输入、任务复用、远端或托管服务延续。执行失败先检查副作用，不自动重试，不切换 Yolo，不调用 Runner 的无沙盒升级路径。

**服务诊断与目录授权（P0）**：仅从 Runner 普通非零退出时的有界 stderr 提取 Docker、Podman 连接线索。保留原始退出原因和已有隔离证据，不推断可升级、不探测端点。非 Windows 上的单次外部命令目录授权拒绝直属 `docker.sock`、`podman.sock` 套接字，审批前和执行前复查。此项只防止将已识别的管理端点误当作普通目录申请，不提供完整服务隔离。服务的只读查询仍需独立、可强制限制目标和操作的后端能力。

### 服务能力：诊断与查询分离

**已实现的声明**。策略快照中的 `sandbox.capabilities.services` 描述 MothX 对本次 Runner 的支持，不是目标机器上已安装的服务清单。可用的 SDK、本地托管、SSH（含两种常驻模式）默认均为 `{"diagnostics":["docker","podman"],"queries":[]}`。能力随策略与审批摘要冻结。旧后端没有声明时不得假设有查询能力。`doctor` 的 `sandbox.services` 报告本版本支持范围，`skip` 表示未尝试连接；托管握手成功也不代表服务可访问。

**受管配置诊断**：仅显式 `doctor --check-readiness` 增加 `sandbox.readiness`，与两种主动握手选项互斥。Runtime 复用 Agent 标准托管解析；本地按需、无 PTY 时由沙盒层调用与协商相同的 `LoadManagedExecReadiness`。仅 SDK 成功才报告配置有效；失败时文件元数据只用于解释错误，绝不推导授权。v0.0.5 将发布锁、目标、目录链等校验失败合并返回，不能可靠区分时统一报告 `profile_rejected`。不调用探针、启动托管进程、注册工具或尝试清理；不输出路径、身份摘要、PID、UID 或原始错误。配置列表不写入 `sandbox.services.queries`。默认 CLI 与 ACP 不读受管配置。

**首个操作（本地按需托管显式开启）**：`service_readiness` 只问「指定执行目标上，预配置的容器服务能否响应就绪检查？」。例如用户问“构建机上的 Docker 能用吗”，最多返回目标别名和 `ready`、`unreachable`、`access-denied` 或 `unknown`。`ready` 不表示允许构建或管理容器。列出容器、读取日志、检查环境、执行命令、修改状态均不属于这个操作。

1. **准入**：只考虑标准沙盒 Agent 模式。以受信宿主配置、目标端明确声明的操作和 Runtime 来源策略的交集为准。没有专用后端、版本不匹配、目标不明确或无法限制返回值时不提供工具，不进入审批。不能从报错文本、工作区配置、模型参数、目录写权限或普通 Bash 批准推导能力。
2. **一次决策**：Runtime 解析固定目标与服务别名，绑定目标身份、服务、操作、结果字段、Run、Agent、调用 ID 和策略摘要。沿用 `DecisionService` 单次人工或独立 AI 审查；执行前重新校验。授权不跨调用、会话、任务或常驻连接复用。
3. **目标端执行**：仅允许受信服务代理实现固定的就绪检查，独立核对目标与操作。调用方不能指定 URL、套接字、路径、HTTP 方法、请求头、命令行或任意参数。不得把管理端点或凭据交给 Shell。受限查询不是挂载只读套接字，也不是通用 HTTP 转发。
4. **返回与审计**：只向上层返回枚举和脱敏的目标别名，不返回原始响应、版本、容器名称或地址。拒绝审批与目标服务拒绝访问分别记录。取消、超时、断线或异常响应不得重发、转本机、转 Bash 或取消沙盒。

**当前实现**：CLI/TUI 启动时可显式传入 `--service-readiness builder:docker,podman`。别名只用于展示，不用于寻址，服务名单只能缩小受管声明。Runtime 要求后端实现 `ReadinessBackend`，且目标身份匹配并声明 `docker.readiness.v1` 或 `podman.readiness.v1`。只给允许外部单次审查的标准沙盒 Agent 主会话提供交集中的服务；模型只填 `service`。审批通过后，复查参数、策略摘要、目标与 Run 所有权，执行阶段限时 3 秒。后端须遵守上下文取消。Agent 拦截本 Run 内重复调用 ID，持久执行记录按会话、Run 和调用 ID 拦截重建后的重复执行，即使更换服务也不重投。后台恢复不重新发起检查。

**Runner 目标端（v0.0.5，独立模拟）**：受信宿主可在本地按需 `ServeBoundExec` 中预置身份和检查函数，要求 Linux bwrap、标准沙盒。`hello.result.services` 声明目标身份与版本化查询；未注入则省略。`readiness.v1` 复核 Run、实例、绑定、身份、服务和工作区，复用现有请求去重和调用冲突记录，仅返回状态。超时或取消后本连接停止受理新查询。没有默认容器客户端，不从请求、环境或工作区接收端点。

**本地按需客户端**：`NegotiateManagedReadiness` 由父进程独立加载受管配置，绝不从子进程握手推断期望身份。首次连接只做绑定和 `hello`，校验身份和版本，将目标身份与原有二进制、沙盒策略身份合并，冻结查询列表。审批前查询持久执行键，已执行或状态不明时不再弹窗；执行前仍原子认领。单次查询另开短连接，绑定 Run、Agent、策略摘要与调用 ID，重新核对完整声明；不转发命令环境或复用 Bash 连接。目标变化、异常响应、超时或断线不重发。跨进程测试覆盖人工及模拟 AI 审批、拒绝零调用和重建 Agent 后防重。

**查询专线（v0.0.5）**：要求 `MOTHX_EXEC_SERVER` 指向工作区外的真实安装路径，禁用 SSH、常驻和 PTY。父进程和 `exec-server --bound --managed-readiness` 各自调用 `LoadManagedExecReadiness`，只读取程序真实路径加 `.readiness.json` 的受管 v2 文件。声明必须与配置完全一致，启动失败不降级。普通命令连接不加载该文件，查询专线禁止命令环境、任务操作和第二个新查询。Runtime 首次协商后固定二进制、策略、工作区和受管目标。后续按当前策略重建沙盒再核对身份；变化时隐藏工具，绝不自动接受新目标。首次延迟绑定同一工作区可沿用协商，切换或解绑会话则撤销工具注册。重新启用需要重启客户端并单独审批。

**固定 Unix 探针（v0.0.5，模拟联调通过）**：Linux 受信宿主显式提供已存在的绝对套接字路径和预期 UID。注册不连接；将路径、设备、inode、变更时间、预期 UID 纳入目标摘要。查询时 `openat2` 禁止符号链接，经固定文件描述符连接，`SO_PEERCRED` 核对 UID 后只发一次 `GET /_ping`。不跟随重定向，不传凭据。总时限 3 秒，整条响应最多 8 KiB，正文最多 64 字节。仅 200 且正文严格为 `OK` 判定就绪。401/403 或权限错误映射为 `access-denied`，已注册端点消失或拒绝连接映射为 `unreachable`，其余有效响应为 `unknown`。无效响应、超限和身份变更直接失败，不转发原文。

**受信目标配置（Runner v0.0.5）**：仅自定义兼容宿主允许调用 `LoadExecReadiness(configPath, workspace)`。只接受工作区外、单硬链接、私有普通文件（最多 4 KiB）。配置、套接字和逐级目录须由 root 或宿主用户所有。拒绝符号链接及组或其他用户可写目录，仅对非直接父目录的 root 所有 sticky 共享目录例外。禁止从握手、项目文件或报错自动信任目标。

工作区、配置、目录链、套接字、系统启动 ID、进程启动时间及实例标识共同决定目标身份。执行前、连接后和返回结果前复查，另用 `SO_PEERCRED` 比对 PID 和 UID。受管目标缺失或变更直接拒绝旧授权。若服务管理器保留监听器或进程内重载，必须在重启前撤销配置，启动后用新的随机实例标识原子发布配置，重新协商和审批。无法保证轮换时不得启用。

**服务管理器生命周期（Runner v0.0.5，模拟联调通过）**：受信管理器先调用发布句柄的 `Revoke`，成功后才能重启或重载。`PublishExecReadiness` 为每个服务生成新随机实例标识，同目录暂存、同步和验证私有文件，再以 `RENAME_NOREPLACE` 原子发布并同步目录。管理器共用目录锁；撤销句柄核对文件身份与内容，不删除其他实例。配置存在或发布状态不明时停止自动轮换，不覆盖、不自动清理。撤销与发布之间允许不可用，不允许复用旧授权。

已验证保留监听器重载和同路径重新绑定两种情况：撤销窗口握手失败，旧请求不能到达新服务。父进程独立重读身份、重新协商并重建 Agent 后，旧调用 ID 仍不能重投；新调用单独拒绝时零请求，单独批准后只发送一次。

**异常退出与同步失败（Runner v0.0.5）**：受管配置 v2 仅在文件与父目录同步成功后持有 Linux OFD 写锁。每次读取及查询复查锁；撤销先释放锁再删除文件。管理器必须保留发布句柄且不得传递描述符，进程异常退出、最后一个引用关闭后，配置即使残留也不再生效。文件锁只用于检测受信管理器存活，不能认证同 UID 的不受信写入者。目录同步失败时不推断文件是否存在，不自动覆盖或回退。

**恢复**：受信管理器独立确认旧发布者退出后，使用 `InspectStaleReadiness` 获取无锁 v2 配置的清理句柄，再显式 `Revoke`。拒绝活动文件、身份已变化的文件、未知格式和 v1。重新发布后必须重新协商并审批。正式 v0.0.4 不支持 v2，手工 v1 不具备管理器异常退出保护，不能自动降级。受管 v2 在发布时固定工作区设备和 inode、启动 ID、进程启动时间及套接字身份。即便在第一次协商前发生替换，也不能用旧文件注册新目标。

## 实施边界（2026-12-19）

文件工具在进程内核对工作区根、显式拒绝和受保护路径。Bash 由独立 runner 执行。后端不可用时保留文件策略，阻止需要隔离的 Bash。旧 Strict 只读配置不再通过审批临时开放整个项目。

**Git 单次写授权（2026-12-20）**。普通仓库须有独立的 `.git` 目录；关联工作树须核实 `.git`、`commondir`、`gitdir` 双向注册关系，且只申请本工作树的元数据目录与共享 `objects`、`refs`、已有的 `logs`。跨目录 Git 写入只接受独立仓库根。要求工作树的 `HEAD` 为普通文件，公共目录的 `objects`、`refs` 为目录。拒绝缺少目标、裸仓库根、未注册的独立 gitdir、公共根重定向、`reftable` 目录、`objects/info/{alternates,http-alternates}` 及关键条目类型不符（含符号链接）。这些结构检查不等于完整解析仓库配置或验证全部对象。

申请前、启动前共用授权范围解析逻辑。摘要绑定工作区、关键元数据、共享文件和嵌套屏蔽目标的文件身份；对 Git 注册指针另绑定原始内容。屏蔽路径及指针内容不加入审批中的写入清单。扫描响应调用取消，不能核实时不授权。

- **Linux 本地 SDK 的写入边界**：只为这一次 `git_access` 使用 Runner 的只读工作区挂载（内部 `ModeStrict`），保持 `ProtectGit`，只将核准的元数据目录加入 `ExtraWritable`，不继承配置或会话的其他可写根。已有 `config`、`config.worktree`、`hooks`、`objects/info`、`packed-refs` 和关联注册文件保持只读。新增嵌套仓库不能从工作区继承写权限。这不是恢复产品级 Strict；普通命令仍按原策略执行。需要修改源文件的 Git 操作可能失败。
- **变更检测**：启动 bwrap 前仅对本次授权的关键目录和文件安装 inotify 监测，不递归监听整棵工作区。就绪后、执行前再核对摘要、策略和已排队事件。无法监测或复核失败则不放行。允许正常更新索引、引用和首次创建日志。运行中发现受监测目标变化或监测丢失时终止本次进程树；退出时检查未消费事件。结果报告 `git-scope-changed`，不可自动重试，不取消整个 Run。
- **限制**：目录挂载与事件通知是不同的保证。可写父目录内的同名替换可能早于中止产生副作用；通知不提供原子拦截、快照或回滚。以上运行期措施仅适用于 Linux 本地 SDK 的单次授权，不外推至其他平台、普通命令或托管目标。
- **Runner 待验收项**：普通 Standard 命令启动后新增的 `.git` 在 Linux 上仍可能可写，下一次启动才重新识别。需要在后端验证新建、移入、同名替换时的实际写权限，覆盖同步和后台任务，并保留普通源码写入能力。不可用全局只读或增加 AI 审批代替隔离。

同一 Run、后端和策略的普通命令复用任务缓存。正常结束时等待使用者退出再关闭任务。异常退出后，显式 `doctor --clean-sandbox-cache` 按任务 ID、目录身份、标记时间和非阻塞独占锁核验归属，再调用 SDK 的 `DeleteTask`。不能用 SDK 的全目录按年龄清扫代替跨进程活跃性检查。标记创建不足一小时、仍持锁或归属不明时不清理。

正式 SDK `mothx-runner v0.0.5` 的 `ProtectGit` 仍是进程级开关。普通仓库、关联工作树和跨目录 Git 共用执行前的嵌套 `.git` 枚举与屏蔽，枚举失败则不启动。不能把受保护的 Git 写操作和非 Git 操作放进同一授权。尚未提供任意目录变化下的逐写入身份核验。

---

## 历史方案存档（2026-07-16）

**以下第 1 节至文末保留当时的设计与审查记录。** 其中原有 Strict 产品模式、`.git` 全拒绝、默认断网、仅限人工升级及在 MothX 内实现平台后端的设想均已被本轮方案取代。原章节中的「当前」「已确认」「未完成」仅指 7 月时点，不作为本轮实施清单。

## 1. 摘要

MothX 已有 Bubblewrap（Linux）、Seatbelt（macOS）和基础 Windows backend；v1.1.68 已接入部分 `settings.sandbox` 配置，并修复 API 多工作目录及 Channels 子 Agent 没有继承 sandbox manager 的问题。

不过当前实现的本质仍是“根据 mode 选择 backend，再拼装命令参数”。它缺少统一、不可变、可验证的权限策略模型；`deniedPaths` 不能覆盖已经 broad-bind 的项目根；跨平台能力与 UI 状态不一致；审批和 sandbox 扩权尚未形成统一边界。

本方案确定采用 Codex 的核心设计思想：**逻辑权限策略与平台执行后端分离**。MothX 需要先生成一个按 workDir 固化的 `EffectiveProfile`，再将它编译为 Linux Bubblewrap、macOS Seatbelt 或 Windows backend 的实际执行方案。每一次命令、主 Agent、sub-agent、workflow 与 cron 都只能使用所属 session/run 的同一 profile snapshot。

本文不按 Phase 划分；第 9 节列出完整开发范围、依赖、验收标准和提交约束，实施时可以拆分 PR，但每一项均属于目标架构的一部分。

## 2. 已确认的产品决策

| 主题 | 决策 |
|---|---|
| CLI 与 Serve 的 backend 不可用行为 | 统一 fail-closed：用户显式启用 sandbox 而 backend/profile 不可执行时，CLI、ACP、OpenAI API、Channels 都返回错误，不得自动退化为 `NoneSandbox`。关闭 sandbox 或 yolo 模式是显式选择。 |
| `deniedPaths` | 定义为**完全拒绝**：禁止读取、写入、创建、删除、重命名、执行及作为 cwd/挂载目标使用。它优先于允许/可写规则。 |
| `.git` | 默认受到完整拒绝保护；读、写或作为 Git 工作目录访问都必须经过一次明确的升级权限申请。升级只对该 command/调用有效，不改变 session 基础 profile。yolo 不受此限制。 |
| `.mothx` | 不作为默认 protected path；遵循普通 profile 和用户显式路径规则。 |
| Windows | 单独形成 Windows sandbox proposal，参考 Codex 的 elevated runner / ACL / WFP 思路；实现仅使用 Go 与 `golang.org/x/sys/windows`，不使用 CGO。当前 env-only backend 不得宣称具有 filesystem sandbox 能力。 |
| Windows 可用模式 | 仅在 Elevated backend setup 已就绪时开放 Windows strict/standard sandbox；Restricted Token 不作为用户可选模式或安全承诺。 |
| 网络禁用 | `NetworkDisabled` 阻断外部网络，但保留 localhost / loopback；未来本地受控代理也通过 loopback 接入。 |
| 实现组织 | 不采用按版本分期的产品承诺；用完整架构设计和可独立审查的开发工作项推进。 |

## 3. 目标、非目标与安全边界

### 3.1 目标

1. 建立独立于 bwrap、Seatbelt、Windows API 的 `EffectiveProfile` 权限模型。
2. 全部运行入口使用相同、不可变、按 `workDir` 实例化的 profile snapshot。
3. 以 fail-closed 规则实现可验证的 allow / deny / nested-path 语义。
4. 将 `.git` 的基础拒绝与按命令升级审批整合，且 yolo 可明确跳过这一层。
5. 每个 backend 只报告实际具备的能力；不允许 no-op 或 env filter 被标记为 strict/standard filesystem sandbox。
6. 通过执行级集成测试证明读、写、删除、执行、网络、子 Agent 继承和升级边界。

### 3.2 非目标

- 本方案不将 sandbox 视为认证、授权、MCP server 安全或恶意宿主代码防护的替代品。
- 第一版网络只要求 `disabled` / `full`；保留受控代理模式的模型位置，但不实现域名 allowlist。
- 不直接移植 Codex Rust helper 或其 bundled Bubblewrap；参考其架构和安全语义。
- 不改变 yolo 的语义：yolo 允许无 outer sandbox，且 `.git` 不触发 sandbox 升级申请。现有 bash 黑名单等独立审批规则仍按自身规则工作。
- 不改变已有 `settings.json` 字段的既有含义；新增字段必须 optional 且有迁移说明。

### 3.3 威胁模型

防护对象是 Agent 通过内建 `bash` 工具派生的子进程及其后代。目标是限制它们访问未授权的文件、网络与敏感元数据。

不保证防护：

- MothX 进程本身、已获宿主同等权限的恶意插件/MCP server；
- 用户在 yolo 或升级审批中明确授权后的访问；
- 已被合法读取后通过模型输出、网络或侧信道泄露的数据；
- kernel/backend 漏洞、具有管理员/root 权限的攻击者。

## 4. 当前状态与主要不足

### 4.1 当前实现

- `internal/sandbox/sandbox.go`：`strict`、`standard`、`none` level 与 `Manager`。
- `internal/sandbox/bwrap.go`：Linux bwrap 创建 PID / IPC / UTS / network namespace，并挂载项目、系统路径、`/proc`、`/dev`、`/tmp`。
- `internal/sandbox/mac.go`：临时 Seatbelt profile。
- `internal/sandbox/windows.go`：环境变量收缩；没有 filesystem/network isolation。
- v1.1.68：`SandboxSettings.Options()`、OpenAI API per-workDir manager、Channels session manager 复用、额外 allow path 的基本 denied 检查。

### 4.2 缺口

| 优先级 | 缺口 | 风险 |
|---|---|---|
| P0 | 项目 root 已被 bind 后，项目内 `deniedPaths` 仍可见 | secret / `.git` 配置产生错误安全感 |
| P0 | `deniedPaths` 当前只是 allow path 的跳过逻辑，不是完整拒绝 | 可读、可写、可执行与 path overlap 语义缺失 |
| P0 | macOS 未消费统一 options，strict 仍授予真实 home 中 `.config` / `.cache` / `.mothx` 写权限 | 同一设置跨平台行为不同 |
| P0 | Windows env filtering `IsAvailable=true` | 用户/API 误以为拥有 filesystem sandbox |
| P1 | 路径缺少一致 canonicalization、symlink 与不存在目标规则 | mount 逃逸、错误拒绝或入口不一致 |
| P1 | bwrap capability 只做最小 probe，未验证所需隔离 flags | 在 container/root/distro 环境中能力被高估 |
| P1 | sandbox 与审批未形成 command 级升级模型 | `.git` 操作只能永久放开或永久拒绝 |
| P1 | 测试主要检查 command 构造，不证明权限实际生效 | 回归难以发现 |
| P2 | `VIBECODING_SANDBOX_PASS_ENV` 是 settings 之外的隐式扩权 | 策略来源与 UI 不一致 |
| P2 | session/runtime settings 切换的 profile 生命周期不清晰 | 主/子 Agent 的权限可能漂移 |

## 5. Codex 对标结论

调研基于本机 Codex 源码：

- `codex-rs/protocol/src/models.rs` 用 `PermissionProfile::{Managed, Disabled, External}` 作为逻辑权限源。
- `codex-rs/protocol/src/permissions.rs` 将文件系统条目和 access mode 建模为 restricted/unrestricted/external 策略。
- `codex-rs/linux-sandbox/src/bwrap.rs` 从文件系统策略生成 mount，处理 broad root、writable root、deny carveout、protected metadata、symlink 与 missing targets。
- `codex-rs/linux-sandbox/src/landlock.rs` 在适用时配置 `PR_SET_NO_NEW_PRIVS` 和 seccomp 网络限制。
- `codex-rs/sandboxing/src/seatbelt.rs` 固定使用 `/usr/bin/sandbox-exec`，规范化路径，并独立编译 filesystem/network policy。
- Codex 把 approval 与 sandbox 分离：command 获得批准不等于无条件取消 sandbox；deny restriction 不能因“升级”被隐式丢失。

MothX 应借鉴上述结构，而不复制 Codex 的 Rust helper、内部协议或网络代理实现。

## 6. 目标架构

```text
settings + mode + workDir + request/session override + approval grant
                              │
                              ▼
                      Policy Resolver
          validate / canonicalize / conflict detection / fingerprint
                              │
                              ▼
                 immutable EffectiveProfile snapshot
         filesystem / network / env / temp / protected metadata
                              │
          ┌───────────────────┼────────────────────┐
          ▼                   ▼                    ▼
   Linux profile compiler  macOS compiler     Windows compiler
       bwrap + hardening      Seatbelt       restricted-token / unavailable
          │                   │                    │
          └───────────────────┴────────────────────┘
                              ▼
       PreparedCommand + EffectiveSandboxInfo + cleanup
                              ▼
 bash / async jobs / main agent / sub-agent / workflow / cron
```

### 6.1 核心类型

```go
type AccessMode string

const (
    AccessReadOnly  AccessMode = "read_only"
    AccessReadWrite AccessMode = "read_write"
    AccessDeny      AccessMode = "deny"
)

type NetworkMode string

const (
    NetworkDisabled NetworkMode = "disabled"
    NetworkFull     NetworkMode = "full"
)

type PathRule struct {
    Path       string
    Access     AccessMode
    Provenance RuleProvenance // project, settings, platform-default, approval
}

type EffectiveProfile struct {
    WorkDir            string
    Filesystem         []PathRule
    Network            NetworkMode
    Environment        EnvironmentPolicy
    TemporaryFS        TemporaryFSPolicy
    ProtectGit         bool
    ProfileFingerprint string // redacted, stable hash
    Sources            []ProfileSource
}

type BackendCapabilities struct {
    FilesystemIsolation bool
    NetworkIsolation    bool
    DenyAccess          bool
    ProcessHardening    bool
    GitEscalation       bool
    Reason              string
}
```

`EffectiveProfile` 是 immutable。session 创建、恢复或 workDir 改变时重新解析；每一个 Agent、registry、sub-agent、workflow、cron 使用同一 snapshot 或其仅用于本次 command 的短暂升级副本。

### 6.2 配置兼容映射

| 现有字段 | 目标 profile 映射 |
|---|---|
| `enabled` / `level` | 选择 base profile；strict=项目只读，standard=项目可写，none=disabled |
| `allowNetwork` | `NetworkFull`；否则 `NetworkDisabled` |
| `allowedRead` | `AccessReadOnly` roots |
| `allowedWrite` | `AccessReadWrite` roots |
| `deniedPaths` | `AccessDeny` roots，完整拒绝 |
| `passEnv` | allowlist environment policy |
| `tmpSize` | isolated temporary filesystem policy |
| `bwrapPath` | Linux backend implementation option，不写入逻辑 profile |

建议新增可选字段：

```json
"sandbox": {
  "protectGit": true,
  "fallback": "error",
  "diagnostics": true
}
```

这里 `fallback` 只允许 `error`。保留字段是为了表达与旧项目配置兼容的显式策略，而不是恢复 silent fallback；不支持的旧值加载时应返回迁移错误。

### 6.3 路径解析、冲突和全拒绝语义

所有 path rule 在 profile 解析时完成：

1. 配置中的相对路径相对 session 的 `workDir` 展开；runtime 内部不保留相对路径。
2. 已存在路径使用 `EvalSymlinks` canonicalize；不存在路径使用最长存在父目录 canonicalize 后拼接剩余 component。
3. Windows 使用 volume-aware、case-insensitive 的 canonical comparison；Unix 使用 component-aware comparison。
4. 任何无法绝对化、规范化、stat/解析出安全含义的路径均使 profile 构造失败。
5. `deny` 优先于所有 read/write/platform default 规则。
6. 第一版禁止任意规则冲突：deny root 与 read/write root 存在祖先/后代重叠时，profile 构造失败并给出两条规则和规范化路径。后续若确有需求，再显式实现“deny parent 下 reopen child”的特殊语法；不能靠规则顺序猜测。
7. `workDir`、command cwd、shell executable、所需 runtime library 等若落入 deny，profile 构造失败；不得通过 unsandboxed fallback 继续。
8. deny 对现有目录、现有文件和未来创建路径均有效：禁止 read/write/execute/delete/rename/create/chdir/bind mount。

### 6.4 `.git` 保护与升级审批

#### 基础规则

当 sandbox 已启用且 mode 不是 yolo：

- 每个 workspace root 自动附加 `<root>/.git` 的 `AccessDeny` 规则；
- 对 git worktree 的 `.git` 文件和它指向的真实 git dir 也解析后加入 deny；
- `.git` 的 directory traversal、读取、写入、删除、执行 hook、`git -C ...` / `--git-dir` 访问都应被拒绝；
- 不能通过 symlink、alternate object directory、`GIT_DIR` / `GIT_WORK_TREE` 或 nested worktree 绕过。识别不到的非标准 Git layout 应 fail-closed，提示用户批准明确升级或关闭保护。

#### 升级触发

在 agent/plan 模式中，bash tool 在 profile resolver 后、执行前分析命令和环境：

1. 当 command 需要 `.git` 访问，产生 `GitAccessEscalationRequest`。
2. 请求 UI/API 展示：命令、workDir、被访问的 git root、推断操作类型（read/write/unknown）、为何需要解除保护。
3. 用户可选择：`Allow once` 或 `Deny`。不提供“本 session 永久允许”，避免 `.git` 基础保护被悄然失效。
4. `Allow once` 仅为当前 command 创建 `EscalatedProfile`：只将本 command 所需的 canonical git root 从 deny 集移除，并根据实际 profile 允许只读或读写；不改变 session snapshot，不影响并发 command 与 sub-agent。
5. 若 command 同时需要 profile 之外的 write/network 权限，必须分别走对应升级审批；Git 升级不自动授予其他 root 或网络。
6. yolo 不注入 `.git` deny，因此不请求 Git escalation。

#### 命令识别原则

不能把安全性建立在对 `git` 字符串的完整解析上。命令分类仅用于改善审批文案；真正安全边界仍由基础 deny rule 和批准后的最小 profile 决定。任何不确定的 shell 复合命令都显示 `unknown Git access` 并仅允许用户单次明确升级。

### 6.5 审批、升级和 sandbox 的关系

- 审批决定**该 tool call 是否运行**。
- profile 决定**该 tool call 运行时的实际权限**。
- 升级为一次性、最小范围的 profile transform，带 `callID`、profile fingerprint、原因和过期时间。
- 存在 deny rule 时，任何普通“command approved”均不得自动转为 `NoneSandbox`。
- yolo 是唯一可通过 mode 明确跳过 outer sandbox 的路径；它不从 agent-mode 的批准缓存间接获得同等效果。
- Serve/Channels 没有交互审批能力时，遇到 `.git` escalation 必须拒绝该 command，并返回结构化说明；不能自动允许。后续可考虑只由管理员预配置精确 allow rule。

### 6.6 Backend contract 与真实能力

```go
type Backend interface {
    Name() string
    Probe(context.Context) BackendCapabilities
    Compile(ctx context.Context, profile EffectiveProfile, req CommandRequest) (PreparedCommand, error)
}
```

`PreparedCommand` 包含 argv、env、cwd、cleanup、实际 profile fingerprint、backend capabilities 和可安全记录的 diagnostic summary。

每个入口在创建 session 时 probe 并冻结实际 backend/capability；profile 无法由该 backend 表达时返回 error。CLI、ACP、OpenAI API、Channels 行为一致：**显式启用 sandbox 即 fail-closed**。无论从 settings 还是 CLI flag 启用，都不得静默回退。

`FormatSandboxInfo`、TUI、Serve startup 与 API status 必须展示：请求 profile、实际 backend、filesystem/network/deny capability、是否有 process hardening，以及失败原因；不只展示 `strict` / `standard` 文案。

## 7. 各平台后端要求

### 7.1 Linux / Bubblewrap

1. 使用 capability probe 验证所需 `bwrap` 功能和实际 namespace 创建：至少检查 `--unshare-user`、`--unshare-pid`、`--new-session`、`--die-with-parent`、`--proc`、tmpfs、ro-bind/bind 和网络 namespace。
2. 使用 `--unshare-user`、`--unshare-pid`、`--new-session`、`--die-with-parent`；保留 IPC/UTS 和 network isolation。
3. filesystem 编译顺序：只读基线 → platform defaults → 读路径 → 可写路径 → deny masks → cwd；deny 必须在所有 broad bind 后重新施加。
4. `AccessDeny` 目录通过空 mount/mask 隐藏；文件通过空只读 file/data bind 隐藏；缺失目标需在安全父路径下创建临时 mount target 并在 process 退出后做 inode-safe cleanup。
5. 对 symlink 的 source/target 进行 canonical policy 比较，禁止通过 writable symlink target 穿透 deny。
6. 评估 Go 实现中的 `PR_SET_NO_NEW_PRIVS`；若增加 seccomp，必须有独立 syscall allow/deny 设计、架构覆盖和执行级测试，不能将“尝试设置”宣传为完整进程安全。
7. 移除 `VIBECODING_SANDBOX_PASS_ENV` 的运行时扩权语义；所有 pass-through 仅来源于 profile env allowlist。
8. 网络 disabled 使用 network namespace 隔离；full network 不 unshare network。未来 proxy-only 需要独立本地 bridge，不能仅依赖 `HTTP_PROXY`。

### 7.2 macOS / Seatbelt

1. 固定使用 `/usr/bin/sandbox-exec`，不从 PATH 解析。
2. `EffectiveProfile` 编译为 profile；filesystem、network、temporary home 独立表达。
3. strict/standard 不再对真实 `~/.config`、`~/.cache`、`~/.mothx` 给予默认写权限；使用 sandbox-local HOME、XDG config/cache 与临时目录。
4. `NetworkDisabled` 显式 deny；`NetworkFull` 按 Seatbelt 能力允许，而非当前无条件 deny。
5. `.git` deny 与一次性 Git escalation 必须生成对应 profile carveout；临时 profile 文件权限、生命周期和 cleanup 可审计。
6. 在真实 Darwin runner 做 command-level 测试；sandbox-exec 不可用时 profile 不可用，统一 fail-closed。

### 7.3 Windows

详细实施参见 `docs/proposal/windows-sandbox-proposal.md`。在其完成前：

- 当前 `winSandbox` 更名/标记为 environment restriction，`FilesystemIsolation=false`、`NetworkIsolation=false`、`DenyAccess=false`；
- strict/standard 请求不能返回“sandbox available”；
- 显式 sandbox 启动必须返回 Windows backend unavailable，而非执行 env-only 伪 sandbox；
- yolo/明确关闭 sandbox 仍正常运行。

## 8. 完整开发工作项

### 8.1 策略与生命周期

- [ ] 新增 `internal/sandbox/policy.go`：profile 类型、rule provenance、profile fingerprint、resolver。
- [ ] 新增 `internal/sandbox/path.go`：跨平台 canonicalization、ancestor/descendant/overlap 比较、缺失路径解析。
- [ ] 新增 profile validation：deny precedence、冲突拒绝、cwd/shell/runtime 可达性校验、Git worktree 解析。
- [ ] 将 `SandboxSettings` 映射为 profile input；分离 backend options（如 bwrap binary）和 logical permission rules。
- [ ] Session 创建/恢复、API workDir override、Channels session、ACP、CLI、factory/sub-agent、cron/workflow 统一创建并传递 snapshot。
- `/home` 兼容语义：Linux bwrap 会先将真实用户 home 隔离为 tmpfs，因此历史默认 `deniedPaths: ["/home"]` 在项目位于 `/home/...` 时视为冗余并自动忽略；其他用户明确配置的 deny 规则仍继续 fail-closed。

### 8.2 执行与升级

- [ ] 将 `Sandbox` 接口从直接 `WrapCommand` 扩展为 profile-aware `Compile` / `PreparedCommand`；保留兼容适配层直到所有工具迁移。
- [ ] Bash/job manager 记录 command 的 effective fingerprint 和 backend；async process cleanup 持有 profile resources。
- [ ] 新增 `GitAccessEscalationRequest`、approval UI/API payload、single-call grant 和失效机制。
- [ ] 在 TUI 支持 Allow once / Deny；ACP 通过 permission channel 传递；Serve/Channels 结构化拒绝。
- [ ] yolo 显式跳过 Git deny 注入和 Git escalation。

### 8.3 Linux backend

- [x] bwrap capability probe 已验证 `--unshare-user`、`--new-session`、`--die-with-parent`、`--proc`、tmpfs、bind/ro-bind 和 network namespace flags；命令已显式加入 `--unshare-user` 与 `--new-session`。
- [x] `/proc` 默认通过 `--proc /proc` 挂载，提供 sandbox 内独立 proc namespace 和只读信息访问；不使用 `--remount-ro`，因为 bwrap 需要先初始化 `/proc/<pid>`，过早 remount 会导致命令启动失败。
- [x] mount compiler、deny file/dir masks、缺失 target 基础 mask 和 Git/worktree 保护已实现；inode-safe cleanup、复杂 symlink 防绕过仍待完善。
- [x] user namespace/new session/process tree hardening 的 bwrap flags 已加入；`no_new_privs`/seccomp 仍待评估。
- [ ] env allowlist 收口并删除隐式环境变量扩权。
- [ ] no_new_privs/seccomp 的可行性验证及独立实现/测试（若决定纳入）。

### 8.4 macOS backend

- [ ] profile compiler 与 Linux 语义对齐。
- [ ] sandbox-local home/cache/config 与 profile cleanup。
- [ ] network mode、Git deny/upgrade、固定 binary、Darwin integration test。

### 8.5 Windows backend

- [ ] 立即修正 capability 报告和 fail-closed 行为。
- [ ] 按 Windows 专项 proposal 实现受限 token/capability/ACL/runner/WFP 方案。

### 8.6 可观测性、文档和迁移

- [ ] 实现 `EffectiveSandboxInfo`，在 TUI、doctor、CLI startup、Serve status 与 API session status 中一致输出。
- [ ] 记录无 secret 的 profile fingerprint、backend、capabilities、升级 reason/outcome；不记录完整 env 或 token。
- [ ] 更新 settings UI：只展示当前 OS/backend 实际支持的项；不允许保存不可表达的 profile。
- [ ] 更新用户文档：威胁模型、fail-closed 行为、`.git` 单次审批、yolo 例外、平台能力矩阵。
- [ ] 增加 config migration/validation errors 的可操作文案和示例。

## 9. 测试、验收与质量门槛

### 9.1 单元测试

- profile 默认值、mode/settings/override 优先级、fingerprint 稳定性；
- path normalization：相对路径、symlink、broken symlink、missing child、Windows case/volume；
- conflict detection：deny/read/write overlap、deny cwd、deny shell/runtime；
- `.git`：普通 repo、worktree、`.git` file、nested repo、`GIT_DIR` 解析；
- backend compiler：mount/profile 顺序、deny 最后施加、env 去重、network mode；
- capability probe 和 unavailable reason；
- grant scope/TTL/callID 匹配，确保升级不能复用到另一次调用。

### 9.2 Linux 执行级集成测试

测试仅使用临时目录和 localhost，不依赖公共网络：

| 场景 | 必须断言 |
|---|---|
| strict | 可读普通项目文件；不可创建、修改、删除、rename 项目文件；无网络 |
| standard | 可读写普通项目文件；不可写 profile 外路径；无网络 |
| deny file | `cat`、shell redirection、rename、remove、execute 均失败 |
| deny directory | traversal、read、create、delete 均失败 |
| symlink | 项目内 symlink 指向 deny path 时访问失败 |
| `.git` 基础 profile | `git status` / `.git` read 均因 deny 失败 |
| `.git` Allow once | 单次批准 command 可完成；下一条 `.git` command 再次需要审批 |
| Linux proc | sandbox 内 `/proc` 可读取，PID namespace 隔离；不强制 remount-ro，以避免破坏 bwrap PID 初始化 |
| full network | local listener 可达；disabled network 不可达 |
| proc | `/proc/self/status` 和 `/proc/1` 可读，且 `ps` 能正常工作；proc 写保护不由 remount-ro 提供 |
| async job | 启动、取消、cleanup 后临时资源正确清理，profile 不漂移 |

bwrap 不可用时 integration test 应显式 skip 并输出原因；产品运行在 sandbox enabled 时仍 fail-closed，不能把 test skip 当作 runtime fallback。

### 9.3 macOS / Windows 执行级测试

- macOS：在真实 Darwin CI runner 验证同一 matrix 的 filesystem/network/Git 语义。
- Windows：按 Windows 专项方案在真实 runner 验证 restricted token、ACL deny、network enforcement、runner 进程树和 setup/refresh 行为。
- CI 必须标识“未运行该 OS backend 测试”，不得以 Linux unit test 替代跨平台 enforcement 验证。

### 9.4 审查质量门槛

- 不接受只修改提示文本或 command argv 的安全修复；必须有执行级回归测试。
- 所有新增 profile 字段必须说明默认值、序列化、兼容性和跨平台能力。
- 任何 permission broadening 需要 threat-model 说明和至少一条否定测试。
- 不允许 silent fallback、path canonicalization error ignore、或 deny rule 被 approval/none backend 隐式绕过。

## 10. 迁移风险与处理

1. **历史配置 overlap**：新 resolver 应返回规范化后冲突路径和对应字段；用户必须拆分规则或删除冲突，不能靠加载顺序猜测。
2. **工具依赖真实 home/cache**：macOS 应提供 sandbox-local HOME/XDG，而不是恢复真实 home 写权限。
3. **Git 工作流摩擦**：默认保护 `.git` 会让 `git status` 等命令申请一次性升级。这是明确的产品取舍；TUI 必须让请求内容清晰、操作快速。
4. **受限 container 中 bwrap 不可用**：所有显式 sandbox 入口统一报错，doctor 提供安装/内核配置诊断；不得运行无隔离工具调用。
5. **性能**：profile 在 session/run 创建时解析并缓存；Git layout 与 canonical paths 缓存需以 workDir metadata 失效；glob deny（未来）必须有上限并 fail-closed。
6. **外部工具**：MCP / browser / 其他独立进程不应因 profile 声明而被误认为已被 bwrap 限制；状态需分别展示其是否受 sandbox 管理。

## 11. 仍待确认的设计细节

已确认的产品决策见第 2 节。实施前仍需确认以下技术细节：

1. Git escalation 的 command scope 是否仅允许单个 tool call（本方案建议是），以及 ACP 是否暴露 Allow once 的完整交互。
2. `.git` baseline deny 是否覆盖 bare repo/worktree 外部 git dir；建议覆盖解析到的实际 git dir，但若路径在 workspace 外，审批 UI 必须额外警告。
3. Linux `no_new_privs` 和 seccomp 是否纳入首批 backend hardening；建议 no_new_privs 优先，seccomp 在 syscall 审计后决定。
4. 是否在未来引入 `proxy_only` network mode；当前仅在数据模型预留，不新增用户配置。网络禁用的 loopback 保留规则已确认。
5. Windows 实现语言已确定为纯 Go + `golang.org/x/sys/windows`，不使用 CGO；strict/standard 仅在 Elevated backend ready 后开放，Restricted Token 不作为产品模式。
6. private desktop 默认关闭；是否保留为高级选项及其默认值变更条件仍可在实现设计中确认。

## 13. 实施完成度审查（2026-07-16）

本节根据当前仓库代码复核 proposal，不代表目标设计已经全部落地。

### 13.1 已完成

- [x] CLI、ACP、OpenAI API 在 sandbox enabled 且 backend 不可用时 fail-closed。
- [x] Channels 创建 session 时启用 sandbox 失败会返回错误；无 sandbox 时显式使用 `LevelNone`。
- [x] Linux options 接入：bwrap path、network、allow read/write、deny paths、pass env、tmp size、protectGit。
- [x] 基础路径绝对化、symlink 解析、缺失路径父级规范化和 allow/deny overlap 拒绝。
- [x] Linux broad bind 后对现有 deny 目录/文件执行 mask；缺失 deny 目录使用 `--dir` + `--tmpfs`。
- [x] 项目 `.git` 和 worktree `.git` 文件指向的真实 gitdir 解析与保护。
- [x] TUI/ACP 复用现有 approval 机制触发 `git_access`，Allow once 不写入持久 allow 规则。
- [x] Channels 对无交互 `git_access` 明确拒绝；yolo 不触发 Git sandbox upgrade。
- [x] 目标包测试和 Linux bwrap 执行级基础测试已通过。

### 13.2 部分完成 / 存在偏差

- [ ] 当前仍没有统一的 `EffectiveProfile`、`BackendCapabilities`、`PreparedCommand` 和 profile fingerprint；Options 仍是 backend-oriented。
- [ ] Git Allow once 目前只在 Linux `BwrapSandbox` 有实际 transform；macOS/Windows 尚无对应实现。
- [ ] Git 命令识别仍是保守正则提示，不解析 shell AST、环境中的 `GIT_DIR`、`GIT_WORK_TREE` 或完整外部 bare repo；不能宣称已覆盖主方案 §6.4 的全部 fail-closed 语义。
- [ ] deny mask 对 symlink/junction、复杂 nested carveout、删除/rename/execute 的跨平台执行验证不完整。
- [x] bwrap capability probe、`--unshare-user`、`--new-session` 已实现；`PR_SET_NO_NEW_PRIVS`/seccomp 仍待评估。
- [ ] `VIBECODING_SANDBOX_PASS_ENV` 仍然可以扩展环境白名单，尚未移除隐式扩权入口。
- [ ] Effective sandbox 状态、能力和失败原因尚未统一输出到 TUI、doctor、Serve status/API session status。
- [x] Channels 的全局 sub-agent factory 现在复用 dispatcher 的 sandbox manager，并在创建时设置 standard/none level。
- [x] Public AgentFactory 在 `cfg.SandboxEnabled` 时按 mode 设置 strict/standard/none level，并在不可用时返回错误。

### 13.3 未完成

- [ ] macOS profile 与统一 options 对齐、sandbox-local HOME/XDG、NetworkFull、Git transform 和 Darwin integration tests。
- [ ] Windows 纯 Go Elevated runner、ACL、capability SID、WFP、setup/readiness/repair/teardown、IPC、Job Object。
- [ ] Windows localhost 保留、外部网络阻断和真实 Windows CI 验证。
- [ ] 完整 Git escalation payload（root、operation、scope、callID、TTL、fingerprint）及 ACP 专用权限类型。
- [ ] CLI/Serve/Channels/ACP/factory/sub-agent/workflow/cron 全链路 immutable profile snapshot。
- [ ] 完整 Linux deny 测试矩阵：symlink、delete、rename、execute、未来创建、local listener network、sub-agent/profile consistency。

### 13.4 审查结论

当前实现可称为：**Linux bwrap 基础隔离 + 项目 Git deny/交互式单次放行的实验性实现**，不能称为 proposal 中定义的跨平台完整 Sandbox 方案，也不能宣称 Windows/macOS 已达到目标安全语义。

下一步应继续统一 EffectiveProfile 和 backend capability contract；Channels 全局 sub-agent manager 与 public AgentFactory 的已知旁路已修复。


本方案完成的最低定义不是“有一个新的 sandbox 包”，而是：

- 启用 sandbox 的 CLI、ACP、Serve、Channels 均 fail-closed；
- strict/standard 的实际 filesystem/network/deny 结果可由执行级测试证明；
- `.git` 在非-yolo profile 下默认完整拒绝，且仅通过单次、最小范围升级访问；
- 主 Agent、sub-agent、workflow、cron 不存在 profile 漂移或无 sandbox 旁路；
- Linux/macOS/Windows 的 UI 与 API 只报告真实能力；未实现平台明确 unavailable；
- settings、doctor、日志和用户文档都能解释“请求了什么、实际生效什么、为什么失败或需要升级”。
