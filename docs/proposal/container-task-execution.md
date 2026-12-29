# 长任务中的受控宿主执行与容器验证

用户把修复任务交给 MothX 后可以离开。Agent 负责修复、验证和继续推进，Runtime 决定每一步可用的执行能力。mothx-runner 统一实现执行策略、任务监督与资源回收。Runner 的 exec-server 负责在宿主进程中承接需要引擎管理权限的操作。首个操作是用本机 Docker 或 Podman 的现有镜像运行一次项目测试。[产品哲学](sandbox-and-approval-philosophy.md) · [沙盒架构](sandbox-architecture-proposal.md)

## 当前验证范围（2026-12-29）

Linux 上已用本地 rootless Podman 和现有 Alpine 镜像跑通 Runner SDK 的 ServeBoundExec。测试通过独占管道重复提交同一请求，取得同一任务句柄。容器内脚本读取归档输入、写入临时文件并返回预设退出码 7。引擎确认删除容器，随后释放句柄。复测入口为 mothx-runner 的 TestPodmanLocalContainer，使用 MOTHX_RUNNER_TEST_PODMAN_IMAGE_ID 指定本地镜像完整 ID。

镜像要求无额外入口和声明卷。连接关闭时 Runner 取消并等待任务。创建回执丢失时清理状态仍待确认。本机 Docker 服务拒绝连接，Docker 真机验证待完成。

受信宿主在 Builder.Build 的 RegistryHooks 中传入 LocalContainerTest。固定测试通过计划摘要选择。动态测试由宿主绑定引擎端点和对端身份。Agent 将项目给出的镜像引用提交给 run_container_test。Runner 通过 Docker 或 Podman 的 inspect 接口解析该引用，审批同时展示原引用和引擎返回的完整 ID，执行使用该 ID。引擎负责管理本地镜像库。

    {"image":"localhost/alpine:latest","argv":["./test.sh"],"inputs":["test.sh","marker"]}

Runtime 在审批前按工作区相对路径读取清单中的普通文件，冻结内容和可执行位。Linux 通过 openat2 限制路径解析，拒绝跨挂载点、符号链接、硬链接、隐藏路径、策略拒绝路径和常见密钥文件。输入上限为 128 项，文件名数组的 JSON 最多 512 字节，命令数组最多 2048 字节，归档受 Runner 的 32 MiB 预算限制。审批展示引擎、镜像、命令、输入清单、计划摘要、宿主网络和临时写入范围。容器在 /workspace 使用审批时的快照，验证后工作区的新改动需要另一次调用。

MothX 的 Linux 联调测试 TestContainerPodmanRuntime 在审批期间将工作区脚本的退出码从 7 改为 9。模拟独立审核批准后，真实 Podman 返回退出码 7 和清理确认，临时输出仅保存在容器中。重复调用同一 ID 时，Runtime 拦截执行。

当前容器 exec-server 在 Bash 沙盒外，由 MothX 宿主进程内的 Runner SDK 通过私有管道处理请求。联调需要在 Go 工作区同时引入两仓并启用 mothx_runner_container 构建标签。正式依赖 v0.0.5 只提供已有执行接口。下文的按需子进程、普通 CLI 绑定容器执行端点、日志读取和断线后独立监督仍待接入。

### 原生权限边界

Docker、Podman 和 Compose 提供程序负责客户端配置、镜像解析、鉴权、服务依赖和资源生命周期。MothX 审批限定本次任务可以请求的效果，Runner 只在绑定目标上调用原生接口。实际操作同时受任务授权和引擎权限约束。引擎返回 401 或 403 时结束该操作，向 Agent 返回固定拒绝原因，继续独立工作。执行期间已创建的资源按原计划回收并单独记录结果。更换目标、账户、凭据或修改权限属于新的用户决策。

### 原生客户端与 Compose

Linux 联调构建在本地 CLI、TUI 的标准沙盒 Agent 模式注册客户端查询。Agent 指定 docker 或 podman，Runner 在私有工作目录调用系统客户端，客户端选择 Compose 提供程序。运行时沿用宿主网络。查询只需要系统客户端，工作区文件经快照通过标准输入提供。

    {"engine":"podman","operation":"compose config --services","file":"compose.yaml"}
    {"engine":"docker","operation":"--version"}

| 操作 | 返回给 Agent 的内容 |
| --- | --- |
| compose config | 单文件校验结果，完整配置仅供原生提供程序处理 |
| compose config --services、--images | 提供程序支持时返回服务名或镜像引用 |
| --version、compose version、各命令组 --help | 本机客户端版本和使用说明 |

Compose 文件上限 1 MiB，按审批时的内容解析。多文件覆盖、项目环境文件和相对引用需要扩展输入快照。提供程序缺失、参数不支持和配置错误分别给出下一步线索。本机已验证 Podman 服务列表和 Docker 客户端版本。

涉及项目生命周期的操作按资源归属扩展。由原生 Compose 解析最终配置，审批绑定项目、服务、镜像、挂载、端口和写入。up、run、exec 需要运行期约束和任务资源记录。ps、logs 使用记录中的项目范围，down 核对资源归属和删除效果。配置校验只能证明快照可解析，启动成功另需服务运行和健康状态证据。

## 1. 一次无人值守的修复

用户要求“修好解析器，用 Podman 的 localhost/alpine:latest 跑 ./test.sh”。从任务提交到用户回来，界面保留同一个 Run，按实际完成的步骤更新进度。

| 发生的事 | MothX 的动作 | 用户回来能核对的证据 |
| --- | --- | --- |
| Agent 读取项目，修改代码 | 普通 Bash 和文件工具使用当前项目沙盒。Runtime 已知存在匹配操作时直接准备容器测试 | 修改清单、选定引擎与镜像 |
| 需要宿主管理容器 | 按实际效果判断权限。常规已授权操作直接执行，需要审查时默认由独立审核处理 | 实际执行计划、决定与目标 |
| 测试返回 1 | 根据失败用例继续修复，用新输入生成新的调用并重新验证 | 两次测试分别对应的输入、日志和退出码 |
| 用户关闭展示页面 | 活跃 Runtime 继续处理任务，重新打开时按会话事件恢复同一进度 | 连续日志和原调用 ID |
| 最后一次验证通过 | 核对工作区版本和清理回执，汇总已完成与受阻的部分 | 实际镜像 ID、验证版本、退出状态与清理结果 |

用户看到的结果示例是“已修复解析器。Podman 中首次验证发现空值用例失败，修复后 ./test.sh 通过。临时容器已回收。”若运行期间用户又修改了相关文件，Agent 在任务授权范围内验证新输入，无法完成时明确标出已验证的版本。

### 1.1 默认体验与部署

拟议的单文件部署流程

```text
用户安装 mothx
        │
        ▼
   使用 Agent 模式
        │
        ├── 日常开发 ──→ Runner SDK ──→ 沙盒内执行
        │
        └── 受控宿主操作
                 │
                 ▼
          按需启动内置 exec-server
                 │
                 ▼
          Runner 管理执行和回收
```

现有 Linux 单文件已经包含 mothx exec-server 入口。提议由 Runtime 在需要宿主操作时按需拉起同一受信安装中的子进程，通过 Runner SDK 在现有绑定协议上协商容器操作。用户沿用现有引擎和工作区。显式配置的执行目标优先，远端任务只在已绑定的远端解析能力。普通 Shell 仍按原策略运行。当前托管要求显式配置，内置按需启动属于需要同步修改架构契约和跨入口测试的新行为。[部署现状](sandbox-architecture-proposal.md)

首次使用由受信组件核对本地引擎身份、工作区和可执行的操作。首版只接入可验证身份和资源归属的本地实例。管理员已有受管策略作为权限上限。未能确认目标、镜像或操作时，工具结果给出具体缺口，Agent 继续可独立执行的检查。只有用户主动要求检查服务响应时才使用已有 readiness 查询。

### 1.2 怎样从项目脚本继续

如果 make test 已完成数据库初始化，随后 Podman 创建映射失败，Agent 先核对已执行的步骤和后续测试需要的输入。能够精确表达剩余测试时，以新的调用 ID 提交容器操作，保留前面步骤的结果。依赖未捕获的 Shell 状态、特殊挂载或 Compose 编排时，标记原入口尚待验证。用户明确要求原命令通过时，单独运行的脚本只计作部分证据。

权限拒绝后跳过被拒效果。审核超时或无效时记录审核失败并推进独立步骤。用户主动接管沿用原请求和期限。显式关闭自动审核时使用手动通道。人工审批卡展示引擎、目标、实际参数、输入范围、写入位置、数据去向和清理范围。用户只需决定这次具体操作。

## 2. 普通命令失败后，保留能指导下一步的证据

### 2.1 先修输出截断差异

同步 Bash 的 limitedBuffer.Write 只保留前 1 MiB，addServiceSignal 再从这里截取 16 KiB。后台的 stderrTail 从混合环形缓冲区反向提取，超长 stdout 可能挤掉 stderr。两个路径都会漏掉有效线索。[同步输出](../../internal/tools/bash.go) · [后台输出](../../internal/tools/job_output.go)

- 在 internal/tools 增加固定 16 KiB 的 stderrTailBuffer，提供 Write、DropBytes、Tail。只存最近一段连续 stderr。写入跨块时保留连续内容。丢失字节时清空之前的证据，截断的首行标记为不完整。stdout 的正常写入不占用这块预算。
- 同步路径给 StartCommand 的 stderr writer 同时写入原 limitedBuffer 和尾部缓冲，保留 Runner 对 DropBytes 的接口检测。后台路径在 jobOutput 持锁追加和记录 gap 时同步更新同一类型的尾部缓冲。读取时复制，Wait 完成后只分类一次。原始日志展示仍走既有分页。
- 在 bash_job.go 将两个调用点统一为 classifyExecutionStderr(diagnostic, tail)。仅处理 Reason=nonzero-exit 且 ReleaseUnconfirmed=false 的结果。先保留现有 Docker/Podman 服务匹配，再执行下表。新增字段 ExecutionDiagnostic.ContainerSignal 使用 JSON containerSignal,omitempty。保留已有退出原因、权限标记和服务信号。

### 2.2 按实验原文建立表驱动用例

| 同一连续错误块中的证据 | 输出枚举 | Agent 提示 |
| --- | --- | --- |
| Failed to obtain podman configuration 与 mkdir、/libpod、read-only file system 同行 | runtime-dir-readonly | Podman 创建运行目录失败 |
| running 后出现 newuidmap，接下来两行内有 newuidmap、write to uid_map failed 和 Operation not permitted | id-map-denied | 用户映射写入被拒，目录授权无法解决 |
| 对应的 newgidmap 与 gid_map 组合 | id-map-denied | 用户组映射写入被拒 |
| 容器存储初始化错误与 /containers/storage 路径及 read-only file system 同块 | storage-readonly | 容器存储只读，保留现有镜像 |
| database run root 与 does not match our run root 同行 | runroot-mismatch | 运行目录与数据库记录冲突 |
| database graph driver 与 does not match our graph driver 同行 | driver-mismatch | 存储驱动与数据库记录冲突 |

连续块最多三行，遇空行或传输缺口结束。扫描时忽略大小写和行末 CR，按最近完整匹配返回一项。映射工具可能由其他程序调用，因此仅标识映射阶段，界面根据调用上下文决定能否写出 Podman。单独的 EPERM、Dockerfile 访问错误、仅 stdout、SIGKILL、超时、投递未知均保持新字段为空。错误文字只影响解释和抑制误导建议。

withDiagnostic 生成固定的 [container_hint]，后台 formatJobDetail 已调用该函数。在 internal/agent/agent.go 的外部路径建议分支提取 hasNonPathDiagnostic，判断现有 ServiceSignal 或已知 ContainerSignal。普通目录权限错误仍可申请。对相同 Run、目标、枚举折叠展示，原调用各自保留结果。分类器只能返回枚举，服务调用次数、重放次数和自动授权次数均为零。

## 3. MothX 与 Runner 的具体分工

```mermaid
flowchart TD
    U[用户] --> A[MothX Agent Core]
    A --> R[MothX Runtime]
    R --> P[策略判断与按需审批]
    P --> SDK[mothx-runner SDK]
    SDK --> B[沙盒命令执行]
    SDK --> E[exec-server 受控宿主执行]
    B --> L[Linux Bubblewrap]
    B --> M[macOS Seatbelt]
    B --> W[Windows 受限令牌与 Job Object]
    E --> C[原生客户端查询]
    C --> CP[Compose 提供程序解析快照]
    CP --> J
    E --> D[Docker]
    E --> PD[Podman]
    L --> J[统一 Task / Job 生命周期]
    M --> J
    W --> J
    D --> J
    PD --> J
    J -->|进度、执行结果与清理状态| R
```

### 3.1 先在 mothx-runner 实现一次

MothX Runtime 把用户意图、有效策略、目标和获批计划交给 Runner。Runner SDK 提供类型化容器操作，exec-server 将绑定请求交给相同的任务实现。MothX 的单文件入口继续调用 Runner 的 RunExecServerCLI。首版 MothX 通过本机按需 exec-server 使用该能力。

| mothx-runner 改动位置 | 实施内容 | 契约测试 |
| --- | --- | --- |
| runner/runner.go、拟新增 runner/container.go | 在 Task 上提供 PrepareContainerTest 和 StartContainerTest，返回公开计划类型及任务句柄。复用 Job 的等待、输出、取消和审计语义 | SDK 与托管入口对相同输入给出相同计划、退出码和清理状态 |
| runner/exec_server_binding.go | ServeBoundExec 绑定工作区、引擎身份、策略上限、操作版本及允许的生命周期 | 更换工作区或引擎实例后旧计划失效 |
| runner/exec_server.go、runner/exec_server_job.go | 扩展严格请求解码和 dispatch。容器启动返回已有风格的 handle，read 按流和 cursor 读日志，status 查看阶段和终态，cancel 停止，release 释放回执 | 旧版帧兼容，跨任务句柄拒绝，重复启动最多创建一个容器 |
| 拟新增 internal/container | Docker、Podman 适配器负责引擎调用、输入副本、资源限额、停止和回收。对外返回执行证据和能力缺口 | 模拟引擎逐步注入故障，真机按引擎分别验收 |

跨仓开发先在临时 Go workspace 联调两个本地模块。Runner 通过 SDK 和协议契约测试后，MothX 再升级正式模块依赖。客户端根据协商结果开放工具，旧版本可用普通命令诊断。

### 3.2 握手兼容性

当前依赖 mothx-runner v0.0.5。validateServices 严格拒绝未知字段，要求 queries 长度为 1 到 2。直接把 operations 加进现有 hello.services 会破坏旧客户端。exchangeReadiness 每次打开管道，绑定超时 3 秒，取消时可能结束按需进程。长任务需要跨管道保存执行身份。[依赖版本](../../go.mod) · [握手代码](../../internal/sandbox/exec_readiness_linux.go)

拟在 Runner SDK 增加 container-tests.v1 操作扩展。双方通过受信启动参数协商版本，只有显式协商新版本的连接才返回 hello.containerTests。旧连接沿用原消息格式。容器声明可以单独存在。应用侧验证后投影至 ServiceCapabilities.Operations，按字典序排序、去重前拒绝重复，限制最多两个已知操作。绑定不一致时关闭本次容器能力并给出原因。

    {"containerTests":{"version":1,"hostIdentity":"H1","instance":"I1","operations":["podman.run-test.v1"],"profileRevision":"P1"}}

这里及下文的 H1、I1 等是协议样例占位值。实际消息使用现有认证绑定，界面只展示别名。每次连接重验 exec-server 实例、工作区和策略。策略撤销同步撤销新任务准入。已启动任务仍由原实例负责回收。

### 3.3 从模型参数到一次性授权

后续支持子目录执行时，计划将 run_container_test 扩展为下列形式。当前联调参数见文首。

    {"engine":"podman","image":"localhost/alpine:latest","cwd":".","argv":["./test.sh"]}

engine 必须属于本次绑定。image 在绑定的引擎中按指定引用精确解析，受管部署额外核对允许清单。cwd 为项目内已存在的相对目录，拒绝绝对路径和上跳。argv 取 1 到 128 项，总长最多 32 KiB，首项非空，拒绝 NUL、未知字段和重复键。参数作为数组传递。使用镜像原有 ENTRYPOINT，argv 替换 CMD，展示解析后的最终进程参数。原始要求涉及其他引擎选项时返回 unsupported-semantics。

| 位置 | 拟改动 | 可观测结果 |
| --- | --- | --- |
| internal/agentruntime/mode_sandbox.go、session_runtime.go | 解析绑定，Run 开始时冻结，切换会话、目录或模式时失效 | 能力与工作区对应 |
| internal/sandbox/sandbox.go、policy_snapshot.go（agentruntime） | 深复制 operations，将目标、版本、引擎策略修订和有效工具纳入摘要 | 审批后换目标触发 plan-changed |
| internal/tools/tool.go 与 agent_build.go（agentruntime） | 将 RunToolsWithReadiness 的工具集合计算扩展为一次解析受管工具，展示与执行共用 | 规划、只读恢复、子会话和缺少操作的目标看不到工具 |
| internal/agent/agent.go | 在 prepareReadiness 同层生成计划，校验审批前后参数，排除历史批准复用，执行前领取持久调用记录 | 同一调用 ID 最多一次执行 |
| internal/agentruntime/approval_review.go、tool_fence.go | 要求明确目标与操作，匹配 Run 和调用 ID。标记 side-effecting，缺失活动 Run 时拒绝，执行前复核租约 | 取消、接管期间旧授权、目标变化均无法创建任务 |
| internal/sandbox/exec_container_linux.go（新增） | 将已有执行接口映射到 Runner SDK 的类型化请求和结果，区分请求未发出、已接收与交付未知 | 故障恢复依据目标回执 |

### 3.4 目标端请求与状态

Runner 的容器适配器由 exec-server 调用，通过 Docker Engine API 或 Podman 本地服务 API 完成检查、创建、等待、停止和回收。宿主端只接受表内操作。项目提供的 argv 只在容器内执行。管理通道由适配器独占。MothX 的既有工具执行记录负责授权与恢复，目标端仅保留操作关联的资源归属和回执。

| 请求 | 允许的效果 | 响应与失败处理 |
| --- | --- | --- |
| container.prepare.v1 | 校验指定本地镜像、计算输入清单、生成临时副本 | planDigest、文件数、字节数、有效入口、平台、资源上限。拒绝、超时或取消由 exec-server 释放副本 |
| container.start.v1 | 一次性授权、计划、工作区与实例一致后创建并启动 | 首先持久记录接收，再创建。返回 accepted 和调用标识 |
| status、read | 查询同一授权调用的状态与增量输出 | 阶段、可选终态、分流日志及缺口。恢复时按每个流最后确认的 cursor 续读 |
| cancel | 停止本调用的进程并释放临时资源 | 幂等返回当前状态。目标确认停止后再显示已取消 |
| container.discard.v1 | 释放尚未启动的准备副本 | 已启动时返回当前状态，避免误删运行中资源 |

每个请求都绑定数据库作用域、sessionID、runID、toolCallID、目标与实例。以会话作用域、Run 和调用 ID 为幂等键。计划摘要绑定引擎实例、工作区身份、输入摘要、镜像 ID、平台、最终 argv、cwd、有效用户、网络、资源上限和策略摘要。相同键与不同摘要返回 call-conflict。审批结果只经已验证的受管通道传递。

正常状态为 prepared → accepted → created → running → exited → cleaning → finished。日志和阶段复用工具事件，按调用 ID 和 seq 去重。该序列表示目标操作进度，Run 的终态由 ExecutionRuntime 提交。下面是测试失败且成功清理的响应。

    {"seq":12,"phase":"finished","started":true,"exitCode":1,"cleanup":"confirmed","input":"S1","imageID":"M1","workspaceChanged":false}

## 4. 引擎侧如何执行 ./test.sh

1. **准备副本。** 在与本次沙盒相同的可读视图中枚举项目，纳入允许的未跟踪文件和未提交修改。跳过受保护配置、凭据、套接字、设备与引擎管理目录。按相对路径排序，记录文件类型、可执行位、内容摘要及内部相对链接。通过受限目录句柄读取，遇路径越界、目录替换或读取中变化返回 input-changed。超出有效资源预算时报告计数与限额。工作区外的任务私有目录存放副本，exec-server 只接受本次准备生成的句柄。
2. **固定输入。** 审批期间只保留准备副本。启动前比对同一规则生成的清单、目标身份和镜像 ID。发生变化时释放旧副本，返回 plan-changed。Agent 可以按新输入重新制定计划。运行中源文件变化时继续使用已批准副本，最终显示“测试通过，验证的是修改前的快照”。
3. **创建。** 引擎适配器按不可变 ID 创建容器，工作目录设为 /workspace 加 cwd。项目副本是唯一项目挂载，按镜像有效用户映射准备写权限。保留镜像内文件属主。适配器固定任务私有临时目录、现有宿主网络、资源限制和受限权限。禁止宿主凭据、服务管理端点、额外设备、特权与宿主进程命名空间。镜像隐式卷、入口或 UID 无法满足计划时，在启动前返回对应缺口。引擎只使用本地镜像，保留用户原有镜像库。
4. **执行。** 先记录引擎资源 ID 再启动。采集 stdout、stderr 和 wait 结果。复用现有分页与日志脱敏。脚本退出 1 保留失败输出，启动失败使用 stage 和错误码，exitCode 留空。OOM 与主动取消分别标识。测试命令退出 0 时可报告命令成功，测试数量只引用实际测试报告。
5. **回收。** 按已登记的引擎实例、资源 ID 和任务归属核对后回收本次容器、临时卷与副本。清理失败保留退出码并显示“测试通过，临时资源清理待确认”。文件交付沿用 publish_artifact，首版任务只返回测试输出。

### 4.1 故障点决定恢复动作

Runner v0.0.5 的 ServeExec 在退出时调用 cancel()，随后 server.close() 等待已托管 Job 并关闭 Task。当前 calls 和 records 保存在连接实例内。首版需要在 Runner 增加显式的任务监督能力，只有支持独立监督、恢复和回收的目标才能声明长任务操作。

在 Runner 中将容器监督上下文绑定到任务及其受信宿主进程，连接上下文只管理请求读写。连接关闭时停止接收新请求，已启动的任务由原监督者等待、记录并回收。恢复连接通过原调用身份取得只读回执。显式取消须重新校验当前控制权并送达原监督者，无法送达时显示取消待确认。普通命令继续遵循连接所属 Task 的关闭契约。

区分三类断开。展示端离线只停止订阅。控制管道断开时，目标端把调用归属、最后确认的序号、退出结果和清理状态写入受保护的任务回执，日志采用有界留存。新连接核对原执行目标、任务归属和当前读取权限后才能读取回执，缺失日志标明缺口。整个 Runtime 退出时，由现有恢复流程先取得会话所有权，再核对原调用。只有原始执行证据能支持继续验证。

| 中断位置 | 恢复动作 | 用户状态 |
| --- | --- | --- |
| prepare 后拒绝或审核过期 | discard，exec-server 按准备期限兜底回收 | 已跳过，测试未运行 |
| accepted 后创建响应丢失 | 按预先登记的任务唯一资源名与所有权核对引擎资源，只查询和回收 | 结果待确认 |
| 已创建但缺少启动回执 | 查询原资源运行状态与退出记录，禁止再次 start | 正在核对原任务 |
| 控制管道断开 | 原进程继续监督已启动的任务并在结束后回收。Runtime 恢复时通过新受信管道核对原回执，按游标补读日志。用户主动取消走 cancel | 运行中或停止中 |
| exec-server 重启 | 先按受保护的原资源记录核对并回收遗留任务，新实例拒绝旧执行授权 | 原结果无法确认时保留未知 |
| 已退出但清理失败 | 按原 ID 重试清理，身份冲突时停下并报告 | 退出结果与清理状态分别展示 |

exec-server 接受任务前登记资源归属和回收期限，运行中按有效任务续期。控制连接短暂断开期间保留任务。原任务仍受监督时沿用任务本身的期限。控制方失联后按资源回收策略处理孤立任务。会话租约续期仍按 Runtime 现有规则处理。断线后的状态查询只读取原操作，后台恢复创建次数为零。

## 5. 长任务验收

先交付一个贯通 Runtime、exec-server 和模拟引擎的完整测试。固定第一次脚本失败、Agent 修复、第二次通过的场景。默认 AI 审核下预期强制人工等待零次，两个不同输入各启动一次，最终会话只产生一个 Run 终态。再逐项注入故障。

| 改动 | 测试入口与输入 | 必须观察到的结果 |
| --- | --- | --- |
| 1. MothX 错误分类 | internal/tools/job_output_test.go、service_access_linux_test.go，分别走同步、yield、后台 jobs。先输出 1 MiB + 1 字节，再分两次写入映射错误 | 三条路径得到同一枚举。两段之间插入 DropBytes 后枚举为空。已有 Docker 服务提示和普通目录授权用例通过 |
| 2. Runner SDK 与 exec-server | 用本地模拟引擎记录 prepare、create、start、wait、remove 调用次数，在每一次返回前断开连接 | 同一任务创建和启动各至多一次，恢复只读原回执。取消一个任务后并发任务仍运行 |
| 3. MothX 绑定 | 参照 internal/agentruntime/readiness_linux_test.go 的发布和子进程夹具，组合旧客户端、新服务端、仅查询、仅操作、重复声明及身份切换 | 旧握手字节级兼容。目标切换后旧计划失效。仅操作目标可运行测试 |
| 4. 审批与恢复 | 模拟批准、拒绝、审核响应无效、过期、人工接管、取消、租约被接管、修改 argv 和替换镜像 | 仅有效授权对应一次创建。其余创建为零。原请求和决议各一次，独立任务可以继续 |
| 5. 用户入口 | 同一任务分别通过 CLI 与 TUI 提交，重放终态，再测试清理失败和输出缺口 | 调用 ID、事件顺序、退出码与清理状态一致。每次调用一条结果，交互次数等于实际需要人工决定的次数 |

### 真机夹具

在临时工作树中将 tracked.txt 由 old 改为 new，创建未跟踪的 extra.txt，内容为 extra。给 test.sh 设置可执行位。预置标准 Alpine 镜像，记录引擎、平台与镜像 ID。脚本内容如下。

    #!/bin/sh
    set -eu
    test "$(cat tracked.txt)" = new
    test "$(cat extra.txt)" = extra
    printf '%s\n' generated > result.tmp
    printf '%s\n' snapshot-ok

Docker 与 rootless Podman 分别执行。核对 stdout 含 snapshot-ok，退出码 0，宿主工作树仍为原两项修改，宿主缺少 result.tmp，任务资源计数归零，镜像 ID 一致。再以带非 root 用户和多个文件属主的镜像验证有效 UID 与文件属主。将脚本末尾改为 exit 7 验证退出码传播。最后在脚本运行期间修改 tracked.txt、取消以及中断控制连接，分别核对旧快照提示、清理回执与创建次数。

实施时先跑聚焦用例，再跑 go test ./internal/architecture 和 make test。真实引擎的验收记录须包含目标、镜像 ID、输入摘要、退出码和清理状态。按引擎独立启用已通过的能力。
