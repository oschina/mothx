# 工具系统参考指南

MothX 提供了一套功能强大且可扩展的内置工具，用于文件操作、代码库探索、Shell 执行、多 Agent 协同以及工作区交互。

---

## 1. 工具执行安全性与沙箱机制

在探索各个工具之前，首先需要了解 MothX 执行工具时的三种安全级别：

| 运行模式 | 工具修改权限 | 网络访问 | 典型用途 |
|----------|--------------|----------|----------|
| **plan** | 只读，禁止写入和修改 | 通常关闭 | 分析与规划 |
| **agent**（默认） | 可在工作区读写，危险操作需审批 | 宿主网络 | 日常开发 |
| **yolo** | 跳过常规审批，硬限制仍有效 | 宿主网络 | 明确授权的自动化任务 |
| **os** | 仅提供 Bash，沿用 YOLO 审批策略 | 宿主网络 | 仅 Shell 自动化 |

### 沙箱工作原理 (`bwrap`)
即使没有设置 `sandbox.enabled`，Agent 模式也会在标准沙盒内执行 Bash 命令。
* **允许的路径**：沙箱将系统文件夹（`/usr`, `/lib`, `/bin` 等）挂载为只读，并将当前工作空间目录挂载为读写（`standard` 模式）或只读（`strict` 模式）。
* **拒绝的路径**：敏感目录（如 `~/.ssh`, `/etc/shadow` 等）会被完全隐藏或禁止访问。
* **网络访问**沿用宿主网络。下载公开文件和向第三方发送工作区数据的审批条件不同。


## 1a. 并行工具执行

当一个 agent 回合返回多个本地函数或自定义工具调用时，MothX 可以使用有界工作池并发执行它们。由 `settings.json` 中的 `toolExecution` 设置控制：

| 设置项 | 类型 | 默认值 | 描述 |
|--------|------|--------|------|
| `mode` | string | `"parallel"` | `"parallel"` 使用有界本地 worker 并行执行；`"sequential"` 在本地逐个执行已返回的调用（不影响 provider 侧并行出参） |
| `maxConcurrency` | int | `10` | 每轮 agent 允许的最大并发工具调用数（设为 `1` 则为串行） |

调用按模型给出的顺序上报启动，后面的调用的启动绝不会早于前面的调用可见。该顺序只约束启动上报，不阻塞执行：调用之间仍然并发运行，各自独立等待审批与写入执行记录，完成顺序不受限制；因此工具完成事件可能乱序输出，但 provider 的后续消息会按原始调用顺序还原。该设置由 TUI、WebUI、Serve、channels、ACP 以及通过共享 Runtime 创建的子 Agent 统一使用。`sequential` 只改变响应到达后的本地执行顺序；provider 仍可能在一条响应中返回多个 tool call。它不控制 provider 设置中直接配置的托管工具（如 Responses Code Interpreter）内部的并发；这些调用仍由 provider 自身的编排负责。


---

## 2. 完整工具目录

| 工具名 | 分类 | 行为 | 执行安全性 | 可用范围 |
|--------|------|------|------------|----------|
| [`read`](#read---文件读取) | 文件系统 | 读取文本、图像和已授权的音视频 | 允许只读访问 | 媒体选项仅限符合条件的 Agent、Yolo 会话 |
| [`write`](#write---文件写入) | 文件系统 | 创建或覆盖文件 | 需要 Standard/Yolo | CLI, ACP, Serve, Channels |
| [`edit`](#edit---精确文件修改) | 文件系统 | 原子文本替换修改 | 需要 Standard/Yolo | CLI, ACP, Serve, Channels |
| [`insert`](#insert---结构化插入文件) | 文件系统 | 在文件的结构化位置插入内容 | 需要 Standard/Yolo | CLI, ACP, Serve, Channels |
| [`publish_artifact`](#publish_artifact---生成制品发布) | 制品 | 将完成文件复制到 Runtime 管理的附件存储 | 读取工作目录 + 私有附件写入 | 启用制品发布的会话 |
| [`ls`](#ls---列出目录内容) | 代码探索 | 列出目录下的文件和子目录 | 允许只读访问 | 所有模式 |
| [`find`](#find---文件搜索) | 代码探索 | 根据通配符匹配搜索文件 | 允许只读访问 | 所有模式 |
| [`grep`](#grep---文本内容搜索) | 代码探索 | 正则表达式搜索文件内容 | 允许只读访问 | 所有模式 |
| [`web_search`](#web_search---deepseek-或元宝网页搜索) | 网页 | 通过 DeepSeek Search 或腾讯元宝 SearchPro 搜索实时网页 | 只读网络访问 | 没有原生托管搜索的 provider（OpenAI Responses 与 Anthropic Messages 使用 provider 原生搜索） |
| [`web_fetch`](#web_fetch---deepseek-网页抓取) | 网页 | 通过 DeepSeek Fetch API 将网页抓取为 Markdown | 只读网络访问 | 由 `webSearch` 启用 |
| [`browser`](#browser---浏览器自动化) | 网页 | 通过 vibe-browser 控制 Chromium 系浏览器 | 网络 + 本地进程控制 | 由 `--browser` / 浏览器能力启用 |
| [`image_generation`](#image_generation---图像生成) | 媒体 | 根据文本提示生成图像 | Provider 请求 | 由 `imageGeneration.enabled` 启用 |
| [`bash`](#bash---命令执行) | 进程执行 | 执行 Shell 命令（支持同步与异步） | 受沙箱级别限制 | CLI, ACP, Serve, Channels |
| [`jobs`](#jobs---后台任务管理) | 进程执行 | 查询任务或清理已完成记录 | 仅可见的任务 | Agent、Yolo |
| [`write_stdin`](#write_stdin---写入任务标准输入) | 进程执行 | 写入文本或关闭输入管道 | 每次单独审批 | Linux 本机标准沙盒，Agent |
| [`kill`](#kill---终止后台任务) | 进程执行 | 终止正在运行的后台任务 | 需要 Standard/Yolo | CLI, ACP, Serve, Channels |
| [`plan`](#plan---任务计划) | 会话交互 | 更新并展示可见的阶段性任务计划 | 允许只读访问 | 所有模式 |
| [`question`](#question---用户问题澄清) | 会话交互 | 提示用户并等待多选问题输入 | Plan 与 Agent 模式 | TUI 与 ACP |
| [`memory`](#memory---持久记忆) | 工作流 | 读写持久化记忆文件 `memory.md` | 会话级读写 | 仅限 Serve 模式 |
| [`cron`](#cron---定时后台任务) | 工作流 | 通过子 Agent 调度定时后台任务 | 会话级调度 | Channels 与多 Agent 模式 |
| [`subagent_spawn`](#subagent_---子-agent-委托) | 多 Agent | 派生出完全隔离的子 Agent | 子 Agent 级权限限制 | 仅多 Agent 模式 |
| [`subagent_status`](#subagent_---子-agent-委托) | 多 Agent | 查询子 Agent 执行状态与结果 | 只读 | 仅多 Agent 模式 |
| [`subagent_send`](#subagent_---子-agent-委托) | 多 Agent | 向子 Agent 发送后续追问或指令 | 发送消息 | 仅多 Agent 模式 |
| [`subagent_wait`](#subagent_---子-agent-委托) | 多 Agent | 关键路径被阻塞时等待成员活动 | 有界等待（2.5s-120s） | 仅多 Agent 模式 |
| [`subagent_answer`](#subagent_---子-agent-委托) | 多 Agent | 回答成员的阻塞提问，让其继续执行 | 提问作用域 | 仅多 Agent 模式 |
| [`subagent_destroy`](#subagent_---子-agent-委托) | 多 Agent | 销毁子 Agent 释放其上下文资源 | 销毁释放 | 仅多 Agent 模式 |
| [`workflow_run`](#workflow_run---动态-javascript-workflow) | Workflow | 执行 JavaScript workflow 并编排 worker agent | 子 Agent 级权限限制 | 仅 Workflow 模式 |
| [`workflow_lint`](#workflow_lint---workflow-校验) | Workflow | 在不运行 worker 的情况下校验 workflow JavaScript | 只读 | 仅 Workflow 模式 |
| [`workflow_status`](#workflow_status---workflow-运行状态) | Workflow | 查询 workflow 运行记录与结果 | 只读 | 仅 Workflow 模式 |
| [`workflow_cancel`](#workflow_cancel---workflow-取消) | Workflow | 取消运行中的 workflow | 仅当前进程 active run | 仅 Workflow 模式 |
| [`a2a_dispatch`](#a2a_dispatch---远程-agent-分发) | 多 Agent | 向配置的远程 A2A Agent 节点发送任务 | 发起网络请求 | 仅 A2A Master 模式 |
| [`skill_ref`](#skill_ref---加载技能引用) | 技能系统 | 动态加载外部技能定义的参考文档 | 只读 | 所有模式 |

---

## 3. 工具详细说明与参数

### read - 文件读取

读取指定路径的文件内容，内置分页功能（非常适合在不撑爆大模型上下文窗口的前提下读取超大文件），并提供对图像多模态读取的支持。

#### 参数：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `path` | string | ✓ | 目标文件路径。 |
| `offset` | integer | - | 起始行号（从 1 开始）。 |
| `limit` | integer | - | 最大读取的行数。 |

#### 图像文件支持：
若读取的文件路径具有常见的图像后缀名（如 `.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`），该工具会自动将图像转为 Base64 编码，并返回包含对应 MIME 类型的富文本块，以便支持多模态的大模型直接进行视觉分析。

#### 文本读取示例：
```json
{
  "path": "src/main.go",
  "offset": 120,
  "limit": 50
}
```

#### 按需检查音视频

提交音视频附件时，无需另开客户端选项。MothX 按本次选中的供应商、模型及其 API 协议实际支持的输入类型处理附件。模型支持原生 `audio` 或 `video` 且格式和大小符合要求时，优先直传对应的原件。不能直传时：

- 支持 `image`：可以看视频帧，或用 `scenes` 查找画面变化。
- 支持 `audio`：可以听录音或视频音轨，或用 `silence` 查找静音和有声区间。
- 同时支持 `image` 和 `audio`：还可以用 `timeline` 联合定位画面和声音变化。
- 没有可用的输入类型：只列出附件的工作区路径，不向模型发送媒体内容。

在 Agent 或 Yolo 模式下，主 Agent 可用 `read` 按需解码本次提交的附件。已有的项目文件需要在提交 Run 时用 `workspaceMediaPaths` 明确列出；仅在消息中提到路径不会授权解码。按需读取需要支持标准输入的本地 Linux 沙箱，以及支持 `cache` 协议的 FFmpeg 和 FFprobe。

仅传 `path` 可查看时长、画面尺寸和音轨。`start` 和 `end` 使用原播放时间轴的秒数，含起点、不含终点。指定视频区间时默认取画面；如果模型只支持读取音轨，则默认取音频。两者都支持时，用 `mediaMode: "audio"` 指定音轨。

例如，想找出录屏中一闪而过的弹窗，支持图像输入的模型可以先用 `read` 扫描画面变化：

```json
{"path":"clips/demo.mp4","mediaMode":"scenes","start":0,"end":30}
```

扫描使用 FFmpeg 的 `scdet` 滤镜比较缩小后的相邻 RGB 帧，只返回文字。每次最多扫描 120 秒、14,400 帧。候选超过 12 个时，将请求区间均分为 12 段，每段只列出最强的一次变化。运动或闪光也会触发检测，淡入淡出或局部小变化可能漏检。没有候选不代表画面静止。

如果返回 `1.300000` 和 `1.400000`，可从第一个时间点起精读，避免等间隔取样恰好错过那一帧：

```json
{"path":"clips/demo.mp4","mediaMode":"video","start":1.3,"end":1.4,"frames":1,"imageMode":"detail"}
```

普通视频读取仍按 `frames` 等分时间区间，返回每个非空区间的第一帧（默认 1，最多 4）。

#### 定位静音与有声片段

支持音频输入的模型可以先扫描录音或视频音轨，再选择要听的片段。例如，查看一段录屏的第二条音轨：

```json
{"path":"clips/demo.mp4","mediaMode":"silence","track":1,"start":0,"end":300}
```

扫描最多 300 秒，只返回实际解码范围和近似的 `quiet`（静音）、`sound`（有声）区间，不发送音频。`track` 默认 0。省略 `channel` 时，只要任一声道达到阈值就算有声，不会先混音。也可以指定单个声道。两者均从 0 开始。

扫描使用 FFmpeg 的 `astats` 滤镜，按约 20 毫秒的窗口检测峰值是否达到 −45 dBFS，并合并间隔不足 0.5 秒的有声片段。噪声也可能超过阈值，轻声说话则可能低于阈值，结果不能用来判断是否有人说话。每次最多列出 12 段有声区间，每段不超过 60 秒；若有省略，结果会给出继续扫描的起点。

例如，若结果包含 `sound [3.650000,3.850000)`，可保持音轨和声道选择不变，按原时间回听：

```json
{"path":"clips/demo.mp4","mediaMode":"audio","track":1,"start":3.65,"end":3.85}
```

`audioMode` 只用于回听，默认 `speech` 输出 16 kHz 单声道，`detail` 保留源采样率和单声道或立体声。场景扫描、静音扫描、抽帧和音频读取共享每个 Run 的 16 次解码预算；相同请求命中缓存后不重复解码。纯文字扫描不占用 16 MiB 媒体输出额度。

#### 联合定位画面与声音变化

要找出录屏中提示音和画面切换相近的片段，可以用 `mediaMode: "timeline"` 扫描带音轨的视频。模型须同时支持图像和音频输入。一次最多扫描 120 秒，可选 `track` 和 `channel`，不接受 `frames`、`crop` 或 `audioMode` 等回看、回听参数。

```json
{"path":"clips/demo.mp4","mediaMode":"timeline","track":1,"channel":0,"start":2.25,"end":7.25}
```

结果只含文字。先列出相距不超过 250 毫秒的画面变化和声音起止，按时间差从小到大一对一匹配，再按时间列出未配对的变化，共最多 12 条。先匹配再截断；变化密集时可缩小区间重查。扫描或音轨的边界不会自动算作声音起止。时间接近不代表存在因果关系。

例如，画面在 3.20 秒切换，声音约在 3.25 秒开始。可从 3.20 秒用 `video` 回看，再用 `audio` 按提示回听 `[2.70,3.75)`，保持相同的音轨和声道。没有音轨时，改用 `scenes`。

首次联合扫描在一个 FFmpeg 进程内完成，画面和声音各计一次解码。与 `scenes`、`silence` 共享当前 Run 的扫描缓存：同一文件和时间区间只更换音轨或声道时，命中缓存的画面无需重新解码。

---

### write - 文件写入

创建一个新文件，或者完全覆盖一个已有的文件。此操作是原子性的（即先写入临时文件，成功后再重命名覆盖），能有效防止因进程突然中断导致的文件损坏。

#### 参数：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `path` | string | ✓ | 写入的文件路径。 |
| `content` | string | ✓ | 写入的完整文本内容。 |

#### 示例载荷：
```json
{
  "path": "config.json",
  "content": "{\n  \"port\": 8080,\n  \"debug\": true\n}"
}
```

---

### edit - 精确文件修改

`edit` 工具在目标文件上执行极其精准的 **原子化批量文本替换**。深刻理解该工具底层的执行机制对正确使用它非常重要：

#### 修改生命周期与安全校验规则：
1. **预检校验**：在进行任何修改前，MothX 首先读取文件，并在文件中查找 `edits[]` 中定义的每一个 `oldText` 文本块。
2. **唯一性检查**：每一个 `oldText` 匹配模式在目标文件中 **必须且仅出现一次**。如果发现某个匹配模式不存在，或者匹配到了多处（非唯一），**整批修改会立即被全部中止并报错**，文件保持完全不变。
3. **冲突重叠检查**：MothX 会按照原文件中的索引位置对修改进行排序，检查多个修改之间是否发生交叉或重叠。一旦发现重叠，立刻报错拦截，防止生成混乱的修改。
4. **原子应用**：所有校验通过后，按顺序在内存中替换完毕，最终通过原子写入机制更新到宿主机文件。没有半完成的中间状态。

#### 参数：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `path` | string | ✓ | 要修改的文件路径。 |
| `edits` | array of objects | ✓ | 替换操作块列表。 |

**Edit 对象结构：**

| 属性名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `oldText` | string | ✓ | 文件中等待被替换的精准原文内容。 |
| `newText` | string | ✓ | 替换后的新文本内容。 |

#### 示例载荷：
```json
{
  "path": "server.go",
  "edits": [
    {
      "oldText": "func Start() {\n\tlog.Println(\"Starting server...\")",
      "newText": "func Start() {\n\tlog.Println(\"Booting microservice...\")"
    }
  ]
}
```

---

### insert - 结构化插入文件

把 UTF-8 文本插入到文件的唯一结构化位置：文件头、文件尾、从 1 开始计数的第 N 行之前或之后。位置是结构性的、没有唯一文本锚点时使用它。精确文本替换、删除或按文本匹配插入请用 `edit`；创建或完整重写文件请用 `write`。

#### 参数：

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `path` | string | ✓ | 要修改的文件。 |
| `content` | string | ✓ | 要插入的 UTF-8 文本，不能为空。 |
| `position` | object | ✓ | `{ "type": "head"\|"tail"\|"before_line"\|"after_line", "line": <从 1 开始的行号> }`；`before_line` 与 `after_line` 必须提供 `line`。 |
| `create_if_missing` | bool | - | 文件不存在时创建，仅支持 `head` / `tail`，默认 `false`。 |
| `ensure_newline` | bool | - | 确保插入内容以换行结尾，默认 `true`。 |
| `dedupe` | object | - | 可选的 `{ "enabled": true, "mode": "exact"\|"trimmed"\|"line" }` 去重检查，命中时跳过插入。 |
| `dry_run` | bool | - | 只报告 diff 不写入，默认 `false`。 |

按文本匹配的参数（`match`、`match_mode`、`occurrence`）会被明确拒绝，这些语义应使用 `edit`。

#### 示例 payload：
```json
{
  "path": "internal/tools/registry.go",
  "content": "\tregistry.Register(NewMyTool(registry))\n",
  "position": { "type": "after_line", "line": 42 },
  "dedupe": { "enabled": true, "mode": "exact" }
}
```

---

### bash - 命令执行

启用 [SSH 按需执行](security.md#ssh-按需执行实验性) 或 [SSH 会话常驻](security.md#ssh-会话常驻实验性) 后，命令固定从远端工作区根目录启动。仅接受 `command`、`timeout` 和 `yieldTimeMs`，可用 `jobs` 读取输出、`kill` 停止任务。没有远端输入管道、持久 Shell 或文件同步。文件工具仍操作本地工作区。

启用[本地托管](security.md#启用本地托管实验性)后，仅支持当前工作区内的同步命令和 `yieldTimeMs` 任务，时限为 1–600 秒。仍用 `jobs`、`kill`、`write_stdin`，按任务 ID 操作，不暴露宿主 PID。托管时不提供 `async` 或 `additionalWritablePaths`，不能使用尾随 `&`。

执行同步或后台 Shell 命令。Windows 沙盒由 `mothx-runner` 优先探测 PowerShell 7（`pwsh.exe`）、Windows PowerShell（`powershell.exe`），均不可用时回退到内置 `busybox.exe sh`（支持的架构）。在 PowerShell 内可直接用 `busybox.exe ls`，也可用 `& $env:MOTHX_BUSYBOX ls`。命令本身失败不会换 Shell 重跑。

#### 参数：

| 参数名 | 类型 | 必填 | 默认值 | 描述 |
|--------|------|------|--------|------|
| `command` | string | ✓ | - | 要执行的完整 Shell 命令。 |
| `workDir` | string | - | 当前工作目录 | 已存在的目录。用户明确要求操作另一项目时，用绝对路径申请本次命令的目录写权限，见[跨目录审批](security.md#跨目录审批)。 |
| `additionalWritablePaths` | string[] | - | `[]` | 本次命令还需写入的已有目录，最多 8 个规范绝对路径。只列用户授权的最小范围，不与 Git 元数据写入合并。 |
| `timeout` | integer | - | 45 | 单位秒，最大 600；0 表示不设工具层时限。例外：跨目录后台任务仅在当前 Run 内有效，省略或设为 0 时最多运行 600 秒。 |
| `async` | boolean | - | false | 如果设为 `true`（或者命令以 `&` 结尾），进程将进入后台异步执行，并立即返回一个 `jobId`。 |
| `yieldTimeMs` | integer | - | 不启用 | 等待 0–30000 毫秒。需要当前 Run 支持 `jobs`；不与 `async`、尾随 `&` 或单次增权并用。 |
| `stdin` | boolean | - | false | 显式打开标准输入，默认用管道。需同时指定 `yieldTimeMs`，且本次 Run 提供 `write_stdin`。 |
| `pty` | boolean | - | false | 仅在[本地 PTY](security.md#本地-pty-逐行交互实验性) 启用时提供。需要 `stdin:true` 和 `yieldTimeMs`，合并输出，可能回显。 |

例如 `{"command":"go test ./...","yieldTimeMs":1000,"timeout":120}`。命令在 1 秒内完成且输出能放进一页时，返回普通结果；否则返回 `jobId` 和第一页。用 `jobs` 继续读取，**不要重发命令**。等待结束不改变 120 秒执行时限。任务只能在本次 Run 中查询、停止；Run 结束会取消进程。申请写 Git 元数据的命令必须同步执行。

Runner 执行失败时，`[execution_diagnostic]` 可包含原因、后端、实际隔离程度与缺口。`permissionSignal` 是权限线索，不代表已确认沙盒拦截。先检查原因和已有副作用；不会自动增权、取消隔离或重跑。

当 Runner 返回 `nonzero-exit` 时，Bash 和 `jobs` 会从有限的标准错误输出中识别常见 Docker、Podman 连接报错。`service` 标明服务，`serviceSignal` 为 `access-denied`（访问被拒）或 `unreachable`（连接失败）。这是文本线索，不是服务探测或授权。请核对**执行目标**上的服务状态、端点配置和已有访问权限，不要申请写入管理套接字所在目录。PTY 合并输出不参与识别。

托管握手失败时，命令尚未发送，诊断为 `backend-unavailable`。若无法确认托管命令或标准输入是否送达，诊断为 `delivery-unknown`，且 `retrySafe` 为 `false`。命令可能已经执行，输入可能已被读取。先检查目标工作区和服务状态，不要重发。输入写入失败后该任务的输入通道关闭。

**已确认启动，未确认退出**：如果读取输出或等待退出回执时断线，`delivery-unknown` 会带 `exitUnconfirmed: true`。同步命令显示 `[exit_code]` 为 `unknown`。已收到的输出可能不完整，不能据此判断进程已停止。即使用 `yieldTimeMs` 等待期间就发生断线，错误结果也会保留 `jobId` 和游标。用 `jobs` 读完缓存，再到原执行目标核实进程与文件变更。不要重跑命令。

如果已经收到有效退出状态，仅缺少任务清理回执，诊断会保留退出码和隔离结果，并标记 `releaseUnconfirmed: true`。不要因此重跑命令。

#### 同步调用示例：
```json
{
  "command": "go test -v ./internal/provider/...",
  "timeout": 60
}
```

#### 跨目录复制示例（在当前项目执行）：
```json
{
  "command": "make build && cp dist/app /work/B/bin/ && cp dist/app /work/C/bin/",
  "additionalWritablePaths": ["/work/B/bin", "/work/C/bin"]
}
```

#### 异步调用示例（例如启动长驻服务）：
```json
{
  "command": "npm run dev",
  "async": true
}
```

---

### jobs - 后台任务管理

用 `{}` 列出可见的 `bash` 任务，包括 `async` 和 `yieldTimeMs` 返回的任务。按 ID 读取实时输出，不会启动新进程。

`exit unconfirmed` 表示本地已停止收集输出。此时 `[more]` 只表示是否还有缓存页。即使 SSH 常驻服务离线，原 Run 的同一 Agent 在目标、工作区和策略不变时仍可读取本地缓存。读取不会重连，清理记录后无法再读。

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `jobId` | integer | - | 查询指定任务的状态、已用时间和一页标准输出、标准错误。 |
| `cursor` | integer | - | 上次返回的字节游标，默认 0。需要 `jobId`。 |
| `yieldTimeMs` | integer | - | 无新输出时等待新数据或任务结束，0–30000 毫秒，默认 0。需要 `jobId`。 |
| `cleanup` | boolean | - | 单独使用 `true`，移除可见的已完成任务。 |

示例：`{"jobId":1,"cursor":256,"yieldTimeMs":1000}`。stdout 和 stderr 共用一个字节游标，合计保留最近收到的 1 MiB，每页最多 16 KiB。实时读取时，跨写入的 UTF-8 字符等同一路输出补齐后再返回。

遇到托管端输出缺口时，先返回缺口前可读的内容。下一页的 `[dropped_bytes]` 表示从请求游标到本页起点跳过的字节数，包含托管端丢失和本地缓存过期的部分。**直接使用返回的 `[cursor]`，不要再加上丢失量**。任务仍在运行或 `[more]` 为 `true` 时继续读取，即使上一页内容不足 16 KiB。

---

### write_stdin - 写入任务标准输入

**PTY 示例**：用 `bash` 执行 `{"command":"read -r line && echo \"$line\"","stdin":true,"pty":true,"yieldTimeMs":0}`。用实际返回的编号调用 `write_stdin`，例如 `{"jobId":1,"inputIndex":1,"text":"你好\n"}`。每次仅限一行可打印 UTF-8 文本，必须以 LF 结尾，含 LF 最多 2048 字节。不支持 EOF、控制键和窗口调整。用 `jobs` 查看合并输出，必要时用 `kill` 停止。下文的 EOF 示例仅用于普通管道。

仅在 Linux 本机标准沙盒的 Agent 模式可用。默认不打开输入管道。打开管道、每次写入及单独发送 EOF 都需单次审批，沿用当前的 AI 代审或人工审批设置。不能用于普通后台服务、跨目录临时授权或 Git 写授权。

1. 用 `bash` 执行 `{"command":"cat","stdin":true,"yieldTimeMs":0}`，读取返回的 `[jobId]` 和 `[inputIndex]`。
2. 假设两者都是 1，用 `write_stdin` 发送 `{"jobId":1,"inputIndex":1,"text":"你好\n","eof":true}`。文本原样写入，不自动加换行；每次最多 2048 个 UTF-8 字节，不接受 NUL。单独关闭用 `{"jobId":1,"inputIndex":1,"eof":true}`。
3. 用 `jobs` 查询输出和状态。未关闭时，下次写入必须使用最新的 `[inputIndex]`，它与输出游标 `[cursor]` 无关。拒绝不会消耗序号。写入成功只说明数据进入管道，不表示程序已处理。

只有原 Run、原 Agent 和相同策略能继续写入。关闭后不可重开。单次写入阻塞超过 2 秒会关闭管道；结果不确定时先核对状态和副作用，不要重发。输入可能出现在工具记录和审批界面中，**不要发送密码、令牌或其他秘密**。进程提示不是用户授权。

---

### kill - 终止后台任务

请求停止通过 `bash` 启动的后台任务。托管任务返回取消请求后，用 `jobs` 核实退出状态。断线后若退出状态未知，`kill` 无法确认停止，请在原执行目标检查进程。

#### 参数：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `jobId` | integer | ✓ | 需要被强制终止的目标任务 ID。 |

#### 示例载荷：
```json
{
  "jobId": 1
}
```

---

### ls - 列出目录内容

列出目标目录下的子文件与目录，提供精准的文件大小、修改状态及类型区分。

#### 参数：

| 参数名 | 类型 | 必填 | 默认值 | 描述 |
|--------|------|------|--------|------|
| `path` | string | - | `.` | 待列出的目录路径。 |

#### 示例载荷：
```json
{
  "path": "./internal"
}
```

---

### find - 文件搜索

根据通配符模式搜索匹配的文件。该工具在进程内运行纯 Go 的 `go-fd` 引擎，并遵守 ignore 文件。

#### 参数：

| 参数名 | 类型 | 必填 | 默认值 | 描述 |
|--------|------|------|--------|------|
| `pattern` | string | ✓ | - | 文件名匹配通配符（如 `*.go`, `*test*`）。 |
| `path` | string | - | `.` | 搜索的根目录起点。 |
| `maxDepth` | integer | - | - | 搜索的最大目录深度限制。 |
| `maxResults`| integer | - | 100 | 返回的最大结果数量。 |

#### 示例载荷：
```json
{
  "pattern": "*_test.go",
  "path": "internal/provider",
  "maxDepth": 3
}
```

---

### grep - 文本内容搜索

使用正则表达式搜索代码库文件内容。该工具在进程内运行纯 Go 的 `go-ripgrep` 引擎，并遵守 ignore 文件。如果模式不是合法正则表达式，搜索会自动回退为字面量匹配，并在结果中注明。

#### 参数：

| 参数名 | 类型 | 必填 | 默认值 | 描述 |
|--------|------|------|--------|------|
| `pattern` | string | ✓ | - | 正则表达式匹配模式。非法正则表达式会自动回退为字面量搜索。 |
| `path` | string | - | `.` | 搜索的目录或文件路径。 |
| `include` | string | - | - | 限制匹配的文件后缀通配符（如 `*.go`）。 |
| `maxResults`| integer | - | 100 | 返回的匹配行数限制。 |

#### 示例载荷：
```json
{
  "pattern": "type ProviderConfig struct",
  "include": "*.go"
}
```

---

### web_search - DeepSeek 或元宝网页搜索

通过所选本地后端搜索实时网页。`webSearch.backend = "deepseek"` 时调用 DeepSeek 官方 Search API（`POST /v1/tools/search`），使用 `webSearch.baseUrl`/`token` 或所选 provider 凭证；`backend = "yuanbao"` 时调用腾讯元宝 SearchPro（`POST /SearchPro`），发送 `{"Query": ...}`，密钥来自 `webSearch.token` 或 `${TENCENTCLOUD_WSA_APIKEY}`。结果包含排序分数、标题、URL、短摘要、长摘要、可选正文、站点信息、发布时间与权威性。当聊天 provider 具备原生托管搜索（OpenAI Responses）时，MothX 会优先使用托管搜索并省略该本地工具。

#### 参数：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `query` | string | 是 | 搜索词（1–128 字符），支持 `site:`、`-site:`、`lang:`、`after:`、`before:`、`-词` 与精确短语。 |
| `count` | integer | 否 | 返回条数，1–50，默认 10。 |
| `ori_question` | string | 否 | 触发搜索的用户原始问题，有助于理解搜索意图。 |
| `localization` | string | 否 | 用于优先返回本地化结果的 IP 地址。 |
| `need_content` | boolean | 否 | 是否在 `content` 中返回网页正文。 |

#### 示例载荷：
```json
{
  "query": "DeepSeek V4 site:github.com OR site:huggingface.co lang:zh after:2025",
  "count": 5,
  "need_content": true
}
```

---

### web_fetch - DeepSeek 网页抓取

通过 DeepSeek 官方 Fetch API（`POST /v1/tools/fetch`）抓取单个网页并返回 Markdown 正文。目标必须是带 host 且不含用户名/密码的 HTTP/HTTPS URL。

#### 参数：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `url` | string | 是 | 网页 URL（最长 8192 字符）。 |

#### 示例载荷：
```json
{
  "url": "https://example.com/article"
}
```

---

### browser - 浏览器自动化

基于 `vibe-browser` SDK 的可选浏览器控制能力。TUI/CLI 使用 `--browser` 启用；Serve、ACP、Desktop 通过对应的会话能力启用。该工具通过结构化 action 控制 Chromium 系浏览器，而不是执行 Shell 命令。

典型流程：先 `open`/`navigate` 到 URL，再调用 `snapshot` 获得有依据的 selector/ref，然后执行 `click`、`fill`、`type`、`press`、`select`、`check`；最后用 `get_text`、`get_html` 或 `screenshot` 验证。导航或交互之后，应等待 selector/text/url 或重新 snapshot 再报告成功。

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `action` | string | ✓ | 要执行的动作。常用值：`open`、`navigate`、`back`、`forward`、`reload`、`snapshot`、`click`、`fill`、`type`、`press`、`select`、`get_text`、`get_html`、`get_value`、`screenshot`、`wait_for_selector`、`wait_for_text`、`wait_for_url`、`tab_new`、`tab_close`、`close`。 |
| `url` | string | - | `open` / `navigate` 的目标 URL。 |
| `selector` | string | - | 对应动作的元素目标：`snapshot` 返回的引用（`@3`）、普通 CSS（取第一个匹配）、严格 `loc=css:...`、`xpath=...`、`loc=href:...`，或 `loc=role:button[name="Save"]`。 |
| `snapshot` 选项 | bool / integer | - | `interactive`、`compact`、`depth`、`urls` 与 `locators` 控制无障碍快照；`locators` 会在带引用的行后追加稳定的角色/名称定位器。 |
| `timeout` | integer | - | `wait_for_selector`、`wait_for_text` 与 `wait_for_url` 的等待超时（毫秒）；`0` 使用默认 30 秒。 |
| `value` / `text` / `key` | string | - | 对应动作的输入值、目标文本或按键。 |
| `outputPath` | string | - | `screenshot` 输出的项目相对路径。 |
| `format` / `quality` | string / integer | - | 截图编码（`png`、`jpeg`、`webp`）与质量。 |
| `fullPage` | bool | - | 截取完整可滚动页面。 |
| `imageMode` / `maxLongEdge` | string / integer | - | 返回截图的处理模式与最大长边。 |

返回的截图是模型可见图像，可用 `imageMode` 与 `maxLongEdge` 限制体积与分辨率。

---

### image_generation - 图像生成

使用独立的 `imageGeneration` 配置，根据文本提示生成一张或多张图像。只有 `imageGeneration.enabled` 为 `true` 时才注册该工具。

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `prompt` | string | ✓ | 图像生成提示词。 |
| `size` | string | - | 目标尺寸，例如 `1024x1024`。 |
| `quality` | string | - | `low`、`medium`、`high` 或 `auto`。 |
| `n` | integer | - | 生成数量，1-4。 |

端点与凭证字段会回退到所选 provider；`apiType` 可选 `openai-images`（默认）或 `openai-responses`。见[配置文档](configuration.md#imagegeneration)。

---

### publish_artifact - 生成制品发布

Agent 声明“完成文件可作为交付制品”的唯一入口。它会先解析符号链接，拒绝目录以及任何逃逸会话工作目录的路径，成功前再把文件复制到 Runtime 管理的附件存储，因此后续写入不会改变即将交付的内容。制品发布默认关闭，并按终端（`enableArtifact`）、ACP/Native（`enableACPArtifact`）与 Serve/渠道会话分别配置。

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `path` | string | ✓ | 当前工作目录相对路径下的完成普通文件。 |
| `filename` | string | - | 面向用户的附件文件名。 |
| `kind` | string | - | `auto`、`image`、`file`、`audio` 或 `video`；`auto` 会根据字节内容识别图像。 |

不要仅仅因为提到过文件路径就声称文件可交付。应通过该工具（或授权的 provider attachment resolver）发布，让 Runtime 拥有附件记录与投递状态。

---

### plan - 任务计划

在 TUI 中渲染多步骤任务清单面板，并持久化当前计划状态。TUI 还会把未完成步骤显示为 sticky todo list，让用户在 transcript 持续流式输出时仍能跟踪当前进度。

#### 参数：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `steps` | array of objects | ✓ | 有序任务步骤。 |
| `title` | string | - | 计划任务的标题。 |
| `note` | string | - | 可选：当前的风险提示、阻塞条件或备注。 |

**Step 对象的具体属性：**

| 属性名 | 类型 | 必填 | 允许的值 | 描述 |
|--------|------|------|----------|------|
| `title` | string | ✓ | - | 简洁的步骤描述。 |
| `status` | string | ✓ | `pending`, `running`, `done`, `failed` | 执行状态。 |

#### 示例载荷：
```json
{
  "title": "数据库迁移校验",
  "steps": [
    { "title": "检查当前数据库 Schema", "status": "done" },
    { "title": "执行数据结构变更脚本", "status": "running" },
    { "title": "校验数据一致性与回滚验证", "status": "pending" }
  ]
}
```

---

### question - 用户问题澄清

助手可以暂停工作，并弹出一个多选交互菜单向用户提出提问，以便精确澄清需求细节。在 TUI 和 ACP 会话的 `plan` 和 `agent` 模式下可用。用户可以直接在 TUI 终端中使用上下键导航并选中特定选项，极其便捷。

#### 参数：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `question` | string | ✓ | 具体的提问问题文本。 |
| `options` | array of strings | ✓ | 呈现给用户选择的候选项列表。 |

#### 示例载荷：
```json
{
  "question": "您希望为前端组件使用哪种样式方案？",
  "options": [
    "Tailwind CSS",
    "Styled Components",
    "原生 CSS / CSS Modules"
  ]
}
```

---

### memory - 持久记忆

在 Channels 聊天机器人模式下，助手可以在 `.mothx/memory.md` 中记录用户的个人偏好、专属工程实践规定或通用教训。该文件在每次新会话启动时都会被自动读入作为前置提示。

#### 参数：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `action` | string | ✓ | 执行的操作：`read`（读取）, `add`（新增）, `update`（更新）, `delete`（删除）。 |
| `section` | string | - | 标题分组（如 `User Profile`, `Project Rules`）。 |
| `content` | string | - | 写入或匹配的文本内容。 |
| `old` | string | - | 供更新替换的原文（在 `update` 时使用）。 |
| `new` | string | - | 新替换的新内容（在 `update` 时使用）。 |

#### 示例载荷：
```json
{
  "action": "add",
  "section": "Project Rules",
  "content": "所有的 API 接口都必须提供 OpenAPI 3.0 格式的文档描述。"
}
```

---

### cron - 定时后台任务

允许主会话创建并配置一类定时任务。这类任务将在后台由子 Agent 在特定的时刻定时触发并自动运行。

此外，Runtime 自身会调度一个维护任务（`mothx-maintenance:artifact-storage`，每日一次），复用同一个调度器回收已无引用的附件存储。它是主机维护而非用户任务，因此不会出现在 `list`、名称查找、Web UI 与 Desktop 自动化面板中；只要 cron 调度器启动就会自动创建。回收规则与按需清扫见 [`mothx pure`](cli-reference.md#pure---归档会话数据库)。

#### 参数：

| 参数名 | 类型 | 必填 | 默认值 | 描述 |
|--------|------|------|--------|------|
| `action` | string | ✓ | - | 任务操作：`list`, `create`, `enable`, `disable`, `remove`, `run`。 |
| `id` | string | - | - | 任务 ID（对编辑/启用/禁用/移除等行为必填）。 |
| `name` | string | - | - | 定时任务的简短代号。 |
| `prompt` | string | - | - | 定时触发后，发送给子 Agent 调度的提示词。 |
| `schedule` | string | - | - | Cron 标准表达式或定期间隔（如 `@daily`, `@every 15m`）。 |
| `oneshot` | boolean | - | false | 若设为 `true`，触发并成功执行一次后该任务会自动禁用。 |
| `mode` | string | - | `yolo` | 子 Agent 运行的模式选择（`agent` 或 `yolo`）。 |

#### 示例载荷：
```json
{
  "action": "create",
  "name": "daily-git-pull",
  "prompt": "同步拉取最新的上游主分支代码，并验证整个项目能否成功编译编译。",
  "schedule": "@daily",
  "mode": "yolo"
}
```

---

### subagent_* - 子 Agent 委托

当 MothX 启用多 Agent 运行模式（使用 `--subagent` 参数启动）时，主 Agent 可以动态派生出完全隔离的子 Agent 来并行承担不同的开发或审查工作。子 Agent 拥有完全独立的消息上下行、临时环境、独立日志和 Session。

在所有能派生成员的会话中，成员的提问与完成通知都会通过会话邮箱（以 steering 消息）投递给活跃的 lead；只有绑定了主角团（team）的会话才会在收尾轮为仍在运行的成员保持 run 打开，其他会话正常结束本轮，并在下一个迭代或下一次 run 时看到该通知。

#### `subagent_spawn`
异步派生一个全新的子 Agent，并接收一个独立的作业 ID：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `task` | string | ✓ | 描述让子 Agent 具体去完成的任务。 |
| `mode` | string | - | 可选 `plan`、`agent`、`yolo` 或 `os`。默认继承父模式，否则回退到 `agent`。 |
| `work_dir` | string | - | 限定子 Agent 的运行工作子目录。 |
| `tools` | array of strings | - | 允许子 Agent 调用的工具白名单。 |
| `max_iterations` | integer | - | 大模型循环周期的最大限制次数。 |

#### `subagent_status`
查询子任务的执行进度并返回最终成果报告。
```json
{ "handle": "subagent-job-1" }
```

#### `subagent_send`
按接收顺序排队处理追加消息。同一句柄每次只执行一轮。
```json
{ "handle": "subagent-job-1", "message": "同时请把 helper_test.go 里的包引入路径修复一下。" }
```

#### `subagent_wait`
省略句柄时返回邮箱的 `pending` 摘要，完成内容在下一轮迭代开始时投递。指定句柄时返回子任务的终态和结果或错误；如果子任务正在提问，则返回 `status: question` 和 `question_id`。等待超时返回 `timed_out: true`，子任务继续运行。

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `timeout_ms` | integer | - | 最长等待毫秒数，限制在 2500-120000（默认 30000）。 |
| `handle` | string | - | 等待指定子任务。 |

#### `subagent_answer`
回答运行中成员向 lead（而不是向用户）提出的阻塞提问。提问以 `[MEMBER_QUESTION]` steering 消息或 `subagent_wait` 中 `status: question` 的待处理条目送达；在回答之前该成员一直阻塞。

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `handle` | string | ✓ | 提问成员的处理句柄。 |
| `question_id` | string | ✓ | 来自 `[MEMBER_QUESTION]` 消息或等待摘要的提问 ID。 |
| `answer` | string | ✓ | 成员继续执行所需的回答。 |

若提问已不在待处理状态（已回答、已过期或属于其他成员），工具会返回错误而不是静默成功。

#### `subagent_destroy`
销毁该子 Agent 的运行时上下文并彻底回收一切临时资源。
```json
{ "handle": "subagent-job-1" }
```

---

### workflow_lint - Workflow 校验

在不运行 worker agent 的情况下校验 workflow 脚本，检查 JavaScript 语法、`workflow`/`phase`/`agent` 结构、agent 选项拼写、必填 prompt，以及 `result`/`resultKey`/`resultLatest`/`results` 引用。对于非平凡的生成或修改后的 workflow，应先运行它再调用 `workflow_run`。

| 参数 | 类型 | 必填 | 说明 |
|------|------|------|------|
| `source` | string | ✓ | 完整的原始 JavaScript workflow DSL 源码，不要传入 Markdown 代码围栏。 |

---

### workflow_run - 动态 JavaScript Workflow

当 MothX 使用 Workflow 模式启动（`--workflows`）后，主 Agent 可以运行一段普通 JavaScript workflow 脚本，将任务拆成多个 phase，并在 phase 内调度 worker agent。Workflow 模式与 `--subagent` 独立：启用 workflow 只暴露 `workflow_*` 工具，不会暴露 `subagent_*` 工具。

Workflow 脚本必须使用受支持的 JavaScript DSL。不要用 JSON DSL 描述 workflow 结构。

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `source` | string | ✓ | JavaScript workflow 源码。顶层表单应为 `workflow("name", body)`。 |
| `timeoutSeconds` | integer | - | 整个 workflow run 的工具级超时。省略时使用默认工具超时；有明确上限的长 workflow 可设置正数秒数；只有确实需要持续运行、且不希望有 agent 级 deadline 时才设置为 `0`。 |

请求示例：
```json
{
  "source": "workflow(\"auth audit\", {concurrency: 2, phases: [phase(\"scan\", parallel(agent(\"api\", {mode: \"plan\", tools: [\"read\", \"grep\"], maxIterations: 100, prompt: \"审计 internal/serve/openaiapi 的认证风险\"}), agent(\"channels\", {mode: \"plan\", tools: [\"read\", \"grep\"], maxIterations: 100, prompt: \"审计 internal/serve/channels 的认证风险\"}))), phase(\"verify\", agent(\"cross-check\", {mode: \"plan\", tools: [\"read\", \"grep\"], maxIterations: 80, prompt: results(\"scan\") + \"\\n交叉验证结论并列出具体风险。\"}))]});",
  "timeoutSeconds": 900
}
```

当前支持的 workflow builtin 包括 `workflow`、`phase`、`parallel`、`series`、`agent`、`concurrency`、`result`、`resultKey`、`resultLatest`、`results` 和 `log`。Worker agent 通过任务 prompt 接收动态 workflow 上下文，因此父 Agent 的 system prompt 和 tool definitions 在构造后保持冻结。

重要默认值：`concurrency` 默认 5；`mode` 默认继承父 agent mode；省略 `tools` 时使用该 worker mode 的默认工具集；省略、`0` 或负数的 `maxIterations` 默认 100 次 worker-agent 循环。循环中重复的逻辑 agent 应使用 `key`，keyed 结果会保存为 `phase.agent[key]`，可用 `resultKey` 或 `resultLatest` 读取。Worker agent 不能 spawn 子 agent、delegate 或启动嵌套 workflow；DSL 也没有 per-worker `:timeout`、`model`、`:thinking-level` 或 `:max-tokens` 选项。

更多 workflow 模式的详细用法和最佳实践请参考 [Workflow 模式](workflow.md) 文档。

### workflow_status - Workflow 运行状态

列出最近的 workflow run，或返回指定 run 的完整持久化状态。

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `id` | string | - | Workflow run ID。省略时列出最近运行记录。 |

### workflow_cancel - Workflow 取消

取消当前 MothX 进程内仍在运行的 workflow run。已经完成的 run、其他进程中的 run，以及重启前遗留的 run 不再是 active 状态，不能按 ID 取消。

---

### a2a_dispatch - 远程 Agent 分发

此工具仅在 A2A Master Mode 模式下注册生效。它用于通过标准 HTTP A2A 协议向远程注册列表中的协同 Agent 分发并接收特定指令成果。

#### 参数：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `agent_name` | string | ✓ | 注册于配置文件中的远程 Agent 别名。 |
| `message` | string | ✓ | 发送给目标 Agent 运行处理的详尽提示词或任务。 |

#### 示例载荷：
```json
{
  "agent_name": "kubernetes-deployer",
  "message": "Deploy image tag v1.2.3 to development namespace."
}
```

---

### skill_ref - 加载技能引用

从加载的特定本地技能（Skill）中提取其静态说明、公共契约或 API 原型参考。这能有效保证大量的开发规范和多行的格式模式不会在前置提示词中常驻，而是直到 Agent 具体需要时才被精准加载检索。

#### 参数：

| 参数名 | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `skill` | string | ✓ | 本地加载的技能名（技能对应的目录名称）。 |
| `ref` | string | ✓ | 技能目录下的具体参考规范文件相对路径。 |

#### 示例载荷：
```json
{
  "skill": "kubernetes-skill",
  "ref": "references/helm-deployment.md"
}
```

---

## 4. 最佳开发实践与原则

为了使 MothX 在自动化开发生命周期中发挥出最完美的威力，请确保遵守以下工程指导：

1. **先读后改（Read-Before-Modify）原则**：在指挥或让模型使用 `edit` 修改目标文件前，务必保证之前运行过 `read` 读入该文件。只有完全掌握原文件的准确文本排版与格式，`edit` 工具的 `oldText` 唯一匹配逻辑才能够百分之百吻合，防止任何因格式或换行差异导致的修改报错。
2. **减少用 Bash 工具来进行静态信息检索**：绝大多数静态查询指令（如使用 Bash 运行 `cat`, `grep`, `find`, `ls`）均可用 MothX 内置的高性能工具直接完成。内置的 `read` / `grep` / `find` 会对结果进行专门的内存分页、截断优化，具有极高的处理速度和极低的模型上下文开销，且不受系统沙箱的外部隔离限制。
3. **妥善打理长驻进程**：若通过 `bash` 的 `async=true` 启动了编译服务器、实时监控器或开发后台，请定时在会话中指示执行 `jobs` 工具（并开启 `cleanup=true` 参数）来关闭并打理那些已经崩溃或执行完毕的子任务记录，以释放系统内存开销；若对应长驻服务已不再有用，直接使用 `kill` 任务彻底终止它们。
