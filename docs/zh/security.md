# 安全与沙箱

MothX 通过 bubblewrap (bwrap) 实现 Linux 进程级沙箱隔离，保护系统安全。

## 沙箱概述

### 什么是沙箱

MothX 沙箱限制文件访问并隔离进程，不隔离宿主网络。

```
┌─────────────────────────────────────────────────────────────┐
│                     Sandbox Overview                         │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  ┌─────────────────────────────────────────────────────────┐│
│  │                  Sandboxed Process                      ││
│  │                                                          ││
│  │   Project Directory                                      ││
│  │   ┌─────────────────────────────────────────────────┐   ││
│  │   │  RW/RO access                                   │   ││
│  │   └─────────────────────────────────────────────────┘   ││
│  │                                                          ││
│  │   System Directories                                     ││
│  │   ┌─────────────────────────────────────────────────┐   ││
│  │   │  RO access only                                 │   ││
│  │   └─────────────────────────────────────────────────┘   ││
│  │                                                          ││
│  │   Network                                                ││
│  │   ┌─────────────────────────────────────────────────┐   ││
│  │   │  Host network (not isolated)                    │   ││
│  │   └─────────────────────────────────────────────────┘   ││
│  │                                                          ││
│  └─────────────────────────────────────────────────────────┘│
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

## 沙箱级别

| 级别 | 模式 | 文件系统 | 网络 | 用途 |
|------|------|----------|------|------|
| **none** | YOLO / OS | 完全访问 | 宿主网络 | 系统管理、网络操作 |
| **standard** | Agent（默认模式） | 项目读写，系统只读 | 宿主网络 | 日常开发 |
| **strict**（旧版） | 受旧配置约束的任意模式 | 项目只读，系统只读 | 宿主网络 | 兼容已有只读限制 |

`mothx-runner` 沙箱隔离的是文件系统和进程，而不是网络：命令保留宿主机网络访问。**Strict** 是仅保留只读兼容的旧级别，新设置只提供**跟随模式**和 **Standard**。

### 详细对比

| 功能 | none | standard | strict |
|------|------|----------|--------|
| 读取项目文件 | ✓ | ✓ | ✓ |
| 写入项目文件 | ✓ | ✓ | ✗ |
| 读取系统文件 | ✓ | ✓ | ✓ |
| 写入系统文件 | ✓ | ✗ | ✗ |
| 网络访问（宿主） | ✓ | ✓ | ✓ |
| 安装软件包 | ✓ | ✗ | ✗ |
| 修改配置 | ✓ | ✗ | ✗ |

## 模式与沙箱

### 只读规划

**用途:** 保持当前执行模式的只读分析和规划

```text
/plan <任务>
```

**特性:**
- 项目目录: 只读
- 系统目录: 只读
- 网络: 宿主网络（保留）

**适用场景:**
- 代码审查
- 项目分析
- 学习代码库
- 制定开发计划

旧版 `--mode plan` 与 `strict` 沙箱级别仍按兼容方式接受并保持只读，不再作为新选项提供。

### Agent 模式 (标准沙箱)

**用途:** 标准开发任务

```bash
mothx --mode agent --sandbox
mothx -M agent --sandbox
```

**特性:**
- 项目目录: 读写
- 系统目录: 只读
- 网络: 宿主网络（保留）

**适用场景:**
- 编写代码
- 修改文件
- 运行测试
- 构建项目

### YOLO 模式

YOLO 默认不主动请求隔离。仅当设置、启动参数和部署策略都不要求隔离时，才具有下述访问范围。切换模式不能覆盖这些限制。

```bash
mothx --mode yolo
mothx -M yolo
```

**特性:**
- 项目目录: 完全访问
- 系统目录: 完全访问
- 网络: 宿主网络

**适用场景:**
- 系统管理
- 安装软件包
- 网络请求
- 跨项目操作

**风险:**
- 可能修改系统文件
- 可能执行危险命令
- 可能泄露敏感信息

## 网络服务加固

Serve、Channels 和 A2A 都可能暴露 HTTP/WebSocket 入口。当工具运行在 `agent` 或 `yolo` 模式时，应将这些服务视为远程代码执行入口来保护。

- **Serve**：对 loopback 以外地址暴露前应启用 `auth.enabled`；当 Serve 在非 loopback 地址、`yolo` 模式且未认证时，启动会输出警告。
- **A2A**：独立 A2A 默认绑定 `127.0.0.1`。只有明确需要对外暴露时才使用 `--host 0.0.0.0`，并配置 auth token。
- **Channels WebSocket**：WebSocket 握手时使用 `Authorization: Bearer <token>` 发送 token。Query-string token 仅作为兼容方式保留。
- **工作目录**：使用 `allowedWorkDirs` / `allowed_work_dirs` 限制请求级或平台级工作目录。

## 可信配置中的 Shell 命令

Provider API key 支持通过 `apiKey: "!command"` 从 shell 命令读取，但默认关闭。仅在可信本地配置中启用：

```bash
export VIBECODING_ALLOW_SHELL_CONFIG=1
```

共享配置更推荐使用 `${DEEPSEEK_API_KEY}` 这样的环境变量引用。

## 启用沙箱

### 命令行方式

```bash
# 启用沙箱
mothx --sandbox

# 结合模式使用
mothx --sandbox --mode agent
```

### 配置文件方式

```json
{
  "sandbox": {
    "enabled": true,
    "level": "standard",
    "protectGit": true
  }
}
```

### 设置何时生效

成功刷新设置后，已打开会话的下一次本地 Run 也会使用新的路径限制和级别。TUI、ACP（含 Native）和 WebUI 使用同一套 Runtime 策略。已受理的 Run 保留原后端；若需立即收紧，请显式停止该 Run。这不表示后台会监听文件变化。

`--sandbox` 和 Serve 强制隔离规定最低级别。关闭设置中的强制要求只是恢复跟随模式，不一定是直接执行。Agent 至少使用 Standard。后端不可用时阻止命令，不改在宿主重试。Agent 创建工作树时，启动命令也使用子任务的隔离策略；不使用托管后端初始化本地工作树。

## bubblewrap (bwrap)

### 什么是 bwrap

bubblewrap 是一个轻量级的 Linux 沙箱工具，使用 Linux namespaces 实现进程隔离。

### 安装 bwrap

```bash
# Debian/Ubuntu
sudo apt install bubblewrap

# Fedora/RHEL
sudo dnf install bubblewrap

# Arch Linux
sudo pacman -S bubblewrap

# 验证安装
bwrap --version
```

### bwrap 工作原理

```
┌─────────────────────────────────────────────────────────────┐
│                    bwrap Namespaces                          │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  ┌─────────────────────────────────────────────────────────┐│
│  │                    Mount Namespace                       ││
│  │  /project    → RW/RO (depending on level)              ││
│  │  /usr        → RO                                       ││
│  │  /lib        → RO                                       ││
│  │  /etc        → RO                                       ││
│  └─────────────────────────────────────────────────────────┘│
│                                                              │
│  ┌─────────────────────────────────────────────────────────┐│
│  │                    Network Namespace                     ││
│  │  Host network (not isolated)                            ││
│  └─────────────────────────────────────────────────────────┘│
│                                                              │
│  ┌─────────────────────────────────────────────────────────┐│
│  │                    PID Namespace                         ││
│  │  Process isolation                                      ││
│  └─────────────────────────────────────────────────────────┘│
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

### 沙箱配置

支持的字段和平台默认值见[沙箱设置](configuration.md#sandbox)。用 `deniedPaths` 拒绝路径，用 `allowedWrite` 设置明确授权的额外可写目录。相对路径以工作区为基准。无效策略不授予权限。`allowNetwork` 已弃用，不能关闭宿主网络。

## 安全最佳实践

### 1. 默认启用沙箱

```bash
# 在 shell 配置中设置别名
alias mothx='mothx --sandbox'
```

### 2. 根据任务选择模式

| 任务 | 推荐模式 | 原因 |
|------|----------|------|
| 阅读代码 | `/plan` | 只读规划，不切换执行模式 |
| 修改代码 | Agent | 可读写项目 |
| 运行测试 | Agent | 需要执行权限 |
| 安装项目依赖 | Agent | 可访问网络，写入受沙盒约束 |
| 系统管理 | YOLO | 需要完整权限 |

### 3. 审查高风险操作

以下操作需要审查（默认由 AI 审查者决定；关闭 AI 代审后由用户决定）:

- 删除文件
- 修改系统配置
- 执行未知脚本
- 访问敏感数据

### 4. 使用版本控制

```bash
# 定期提交
git add .
git commit -m "save progress"

# 使用分支
git checkout -b feature/new-feature
```

### 5. 限制项目目录

```bash
# 在项目根目录运行
cd /home/user/project
mothx --sandbox
```

## 沙箱限制

### 不支持的操作

| 操作 | none | standard | strict |
|------|------|----------|--------|
| 安装系统软件 | ✓ | ✗ | ✗ |
| 修改系统文件 | ✓ | ✗ | ✗ |
| 访问其他项目 | ✓ | ✗ | ✗ |
| Docker 操作 | ✓ | ✗ | ✗ |

### 性能影响

- 启动时间: 增加约 10-50ms
- 内存开销: 可忽略不计
- I/O 性能: 基本无影响

### 平台支持

| 平台 | 支持 |
|------|------|
| Linux | bubblewrap（bwrap），用 `mothx doctor` 检查可用性 |
| macOS | 通过 `sandbox-exec` 使用 Seatbelt，需在目标机器验证 |
| Windows | Windows Runner 后端，需在目标机器验证 |

## 安全风险

### 即使有沙箱仍存在的风险

1. **项目内文件损坏**: Agent 模式下可以修改项目文件
2. **符号链接攻击**: 项目中的符号链接可能指向外部
3. **资源耗尽**: 可能消耗过多 CPU/内存
4. **信息泄露**: 项目文件可能包含敏感信息

### 缓解措施

```bash
# 1. 使用版本控制
git init
git add .
git commit -m "initial"

# 2. 定期备份
cp -r project project.backup

# 3. 限制资源
timeout 300 mothx --sandbox

# 4. 检查符号链接
find . -type l -ls
```

## 审批机制

MothX 使用多层审批系统保障 Agent 模式安全。常规操作直接执行，不弹窗也不调用 AI 审查；只有需要额外权限或命中风险规则的操作才会产生审批请求。

### 工作原理

在 Agent 模式下，执行 bash 命令依次经过以下检查：

1. 来源限制、只读任务和沙盒硬限制优先。审批不能取消这些限制。
2. Runtime 逐段解析命令，支持引号、常见重定向、管道、连续命令、环境变量赋值和 `env`、`command`、`timeout`、`xargs`、`nice` 等透明包装。沙盒内的普通 Shell 命令（文件操作、构建、测试、脚本、搜索等）直接执行，不会仅因命令不常见而要求审批。`git status`、`git diff` 和简单公开下载如 `curl -fsSL https://example.org/file` 也直接执行。匹配 `bashBlacklist`、破坏性或提权命令、上传、推送、发布和其他风险操作需要审批。URL 检查无法保证 DNS 解析或重定向后的目的地。
3. 需要写入受保护元数据的 `git add`、`git commit` 只申请一次 `git_access`。这次调用不继承额外可写目录。执行前会屏蔽工作区内已有的嵌套仓库 `.git`，关联工作树只补充经验证的必要元数据路径。请把非 Git 命令与这类写操作分开执行。
4. 子 Shell、命令替换、反引号、heredoc 和引号不闭合等无法静态判定的形式保留审批请求。项目 `bashCommands`、`bashPrefixes` 和全局 `bashWhitelist` 只能免除单个非高风险命令的审批；它们不能覆盖黑名单或高风险命令、复合命令行或显式的写入确认。

**Git 目录变化的限制**：Linux 本地 SDK 的单次 `git_access` 保持源码只读，检测到关键元数据变化会中止本次命令，不能回滚已发生的写入。普通 Standard 命令则保留工作区写权限：Runner v0.0.5 在启动时识别已有的 `.git`，不能保证运行中新增或替换的仓库立即受到保护。请先停止相关命令（包括后台任务），再创建、移动或替换仓库，完成后启动新命令。不要让不受信任的任务与仓库布局变更共用可写工作区。

TUI 和 WebUI 不为 SSH、交互输入或命中上述强制审批条件的 Bash 请求保存项目规则。TUI 保存普通命令规则时，队列中的单次请求仍需分别审批。ACP 和 Native 的权限选项仅对当前请求生效。

**已批准的 Git 推送仍然失败？** 本地 Agent 的 `git_access` 只授权本次 Git 操作，不授予 SSH 凭据，也不会自动重试。先看 Git 最后一行之前的 SSH 报错：

- `No user exists for uid`：SSH 在认证前无法查到本地用户。Linux 会自动兼容两版旧默认列表。若仍出现此错误，请检查[自定义拒绝路径](configuration.md#deniedpaths-平台默认值)和执行主机的用户查询服务。
- `Permission denied (publickey)`：检查执行环境能否非交互认证。Linux 默认不传入 `SSH_AUTH_SOCK`。沙盒使用独立的 `/tmp`，只传变量也无法访问宿主 `/tmp` 下的套接字。不要把私钥交给 Agent 或授权整个 `~/.ssh` 目录。
- `Host key verification failed.`：请在执行环境中独立核实主机指纹，不要关闭主机密钥检查。

### AI 自动审批（`aiAutoReview`）

TUI、WebUI 和 Native 的默认值页可设置 Agent AI 自动审批，即使默认模式是 Yolo 或 OS。开关仅影响 Agent 模式，不为其他模式启用代审。

`approval.aiAutoReview` 默认开启，包括旧配置省略该字段的情况。若旧版保存时省略了 `false`，升级后需要重新关闭代审。显式保存的 `false` 会继续生效。

开启后，Agent 模式下所有审批请求都交给短生命周期的 `approval-review` Agent 代审，包括普通 Bash 审批、单次 Git 元数据访问（`git_access`），以及启用 `confirmBeforeWrite` 时的 `write`/`edit`/`insert` 确认。硬性的能力限制和无人值守拒绝发生在审批请求产生之前，不交给 AI。

审查 Agent 收到工具名、操作（命令或目标路径）、文件写入/编辑的有界脱敏变更摘要、工作目录、当前沙盒等级和脱敏后的简短用户请求。代审沿用主 Agent 的输出预算和推理等级，最多 10 轮。每轮可用 `inspect_approval_target` 核实信息，或通过 `submit_approval_review` 提交结论并立即结束。最后一轮仅可提交。纯文字或空回复可在预算内纠正一次。MCP 调查只读取当前工具的缓存信息，包括服务名、工具名、脱敏描述、能力提示和部分参数类型。能力提示仅供参考。对本地操作，调查工具对本次目标和简单命令的字面路径按现有路径策略核实类型、大小或目录是否为空，不返回文件正文、目录清单，也不执行命令或访问网络。无法核实的信息保持未知，SSH 和托管命令不查询本机路径。

中低风险默认允许，工作区外路径、重试或未逐项点名本身不提高风险。明确禁令、恶意注入、过宽授权及要求明确同意的操作优先于默认规则。高风险要求范围受限且至少有实质授权；极高风险拒绝。缺少可靠能力描述的 MCP 工具和有副作用的浏览器操作在 Agent 模式下同样需要审批；只读的 MCP 资源/提示词投影和只读浏览器操作不需要。待决审批会在命令/目标、工作目录、沙盒或审批策略变化时重新校验。结论只能是允许或拒绝，且只对本次生效。审查最多 90 秒且不延长原审批期限；审查失败、超时或证据不足时拒绝本次调用，绝不自动转人工。用户可以随时回答未决请求主动接管，先到且有效的决议生效并取消 AI 审查。审计记录保存审查模型、风险、授权程度、限制项、结论、原因码、授权范围、耗时和 token 用量。

`mothx -M agent -P "执行任务"` 同样使用代审。关闭代审后，非交互命令遇到审批请求会报错。需要手动审批时使用交互入口。

### 跨目录审批

目录授权不能代替 Docker 或 Podman 服务授权。非 Windows 平台在审批前和执行前检查申请的外部工作目录及额外写目录；如果直属的 `docker.sock` 或 `podman.sock` 是 Unix 套接字（包括指向套接字的符号链接），整次申请会被拒绝。此检查不递归扫描，不覆盖其他名称、网络端点或执行期间新建的套接字，不保证服务隔离。不要把管理通道当作只读查询授权给 Agent。

在标准沙盒的 Agent 模式下，可以直接说：“修改 `/work/lib/version.go` 的版本号，然后在 `/work/lib` 运行 `go test ./...`。”主 Agent 可以为 `read`、`write`、`edit`、`insert` 申请单文件访问。每次 `path_access` 审批只覆盖一个文件操作或一条命令，不改变会话根目录、不保存允许规则，也不传给子 Agent。

如果需要同时写入多个项目，可以说：“在当前项目构建，把产物复制到 `/work/B/bin` 和 `/work/C/bin`。”Agent 用 `bash.additionalWritablePaths` 列出需要写入的已有目录（最多 8 个规范绝对路径），将完整命令、工作目录和全部新增目录交给同一次审批。任一目录不合规或整次申请被拒绝，命令都不会启动。该授权不解锁 Git 元数据。

- **在当前工作区执行**：省略 `workDir` 或指定工作区内的目录，保留原有可写范围，只在这条命令中增加获批的目录树。
- **切换到外部项目执行**：用 `workDir` 指定外部目录，只有该目录树和明确列出的获批目录可作为可写工作区，不继承原项目、其他工作区或 `sandbox.allowedWrite` 的写权限。
- **权限错误**：`cd` 和命令中的路径本身不申请权限。遇到权限错误时先检查已经完成的步骤，只为尚未完成的操作申请必要目录，不自动重跑原命令。

- **后台任务**：使用 `async=true` 或命令末尾的 `&`。审批会显示时限；获准后，凭返回的 `jobId` 用 `jobs` 查看或用 `kill` 停止。当前 Run 结束、取消或达到时限时会停止任务。默认和上限均为 600 秒，可设更短的正整数 `timeout`；设为 0 不解除上限。
- **本地 Git**：用户明确要求在目标仓库暂存或提交时，可在带独立 `.git` 目录的仓库根目录同步执行 `git add`、`git commit`，或在支持的 Shell 中组合为 `git add version.go && git commit -m 'Update version'`。一次审批同时列出命令和 Git 元数据范围。该授权不涵盖推送、混入其他命令、后台 Git 写入、`git -C` 或链接工作树。

默认由独立 AI 核对用户请求、目标和实际影响；关闭 `approval.aiAutoReview` 后由交互端人工确认。授权不明确或审查失败会拒绝本次操作。禁止路径、受保护配置、只读限制、Serve 的 `allowedWorkDirs` 和 ACP 协商的工作区边界仍然生效。长期额外的命令写权限由用户配置 `sandbox.allowedWrite`，不等于把目录加入文件工具的工作区。

### 交互式审批对话框

在 `/settings` → **默认值** → **Agent AI 自动审批** 选择审批者。AI 审查期间输入框保持可用。可按 `F2` 或在 Web、支持接管的 Native 客户端接管当前请求。接管后仍须在原期限内作答，迟到的 AI 结果无效，后续请求仍按原设置处理。

Serve 恢复 Responses 后台工具请求时，匹配的人工接管保留原 ID 和截止时间。操作或策略变化后不能复用旧批准。已批准的 Git 和跨目录权限不会自动重放。从另一进程重连不代表取得该任务的执行权。

当用户是审批者时（关闭了 AI 代审，或主动接管了未决请求），TUI 会显示对话框，提供以下选项：

- **审批一次** — 仅此次执行该命令。
- **拒绝** — 拒绝该命令。
- **始终允许此命令** — 将精确命令持久化到 `.mothx/allow.json` 并批准。
- **始终允许命令前缀** — 将命令前缀（如 `go test `）持久化到 `.mothx/allow.json` 并批准。

导航方式：↑/↓ 移动、Enter 选择、y 批准、n 拒绝、Esc 中止。

### 项目级允许规则（`allow.json`）

项目允许规则保存在 `.mothx/allow.json` 中，支持：

- `bashCommands`：自动批准的精确命令字符串。
- `bashPrefixes`：自动批准的命令前缀。尾部空格有效。
- 兼容读取 `autoEdit` 与 `editPaths`。显式开启 `confirmBeforeWrite` 后，项目规则不能跳过写入确认。

```json
{
  "bashCommands": ["make test"],
  "bashPrefixes": ["go test ", "go build "]
}
```

### 配置示例

```json
{
  "approval": {
    "aiAutoReview": true,
    "bashWhitelist": [],
    "bashBlacklist": ["rm -rf", "sudo"]
  }
}
```

默认的额外白名单为空。Runtime 会直接识别常规开发命令，无需允许整个解释器或工具链。

### 审批流程图

```
┌─────────────────────────────────────────────────────────────┐
│                    审批流程                                    │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  Agent 请求执行 bash 命令                                    │
│  │                                                           │
│  ▼                                                           │
│  检查模式                                                    │
│  ├─ 只读规划 → 拒绝写入 (只读)                                │
│  ├─ Agent 模式 → 继续检查                                    │
│  └─ YOLO 模式 → 自动批准（黑名单除外）                         │
│                                                              │
│  黑名单检查（最高优先级）：                                     │
│  ├─ 匹配黑名单 → 需要审批                                     │
│  └─ 否则继续                                                 │
│                                                              │
│  Agent 模式下（有沙盒）:                                     │
│  ├─ 风险、额外权限或无法解析的 Shell → 交给审批者              │
│  └─ 沙盒内普通命令 → 直接执行                                 │
│                                                              │
│  Agent 模式下（无沙盒）:                                     │
│  ├─ 匹配允许规则或白名单 → 直接执行                            │
│  └─ 否则 → 交给选定的审批者                                   │
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

### 安全建议

1. **限制白名单范围**：只添加必要且具体的命令前缀。
2. **添加黑名单**: 对于危险命令如 `rm -rf`、`sudo` 等添加到黑名单
3. **使用项目允许规则**: 优先使用 `.mothx/allow.json` 而非全局白名单管理项目特定命令
4. **定期审查**: 检查审批日志，了解 Agent 执行的命令
5. **结合沙箱**: 使用 `--sandbox` 限制文件系统访问

## 审计和日志

### 启用调试日志

```bash
mothx --debug
```

### 查看执行的命令

调试模式下，所有执行的命令都会输出到 stderr:

```
[DEBUG] Executing: go build ./...
[DEBUG] Sandbox: bwrap --ro-bind /usr /usr ...
[DEBUG] Exit code: 0
```

### 日志记录

```bash
# 保存日志
mothx --debug 2>mothx.log

# 分析日志
grep "Executing:" mothx.log
```

## 故障排除

### bwrap 未安装

```
错误: bwrap: command not found
```

**解决方案:**

```bash
# 安装 bwrap
sudo apt install bubblewrap

# 检查后端是否可用
mothx doctor
```

### 权限问题

```
错误: bwrap: Permission denied
```

**解决方案:**

1. 检查 bwrap 是否正确安装
2. 确认用户有权限执行 bwrap
3. 检查文件系统权限

### 网络访问

沙箱保留宿主网络访问，沙箱内命令保持正常网络连通；`allowNetwork` 已弃用，不再控制该行为。如果网络操作仍然失败，请检查是否有审批或允许规则拦截（例如需要单次授权的上传或远端变更），以及目标端点本身在宿主机上是否可达。

### 文件访问失败

```
错误: Read-only file system
```

**解决方案:**

1. 先区分失败的是构建缓存、依赖下载还是项目输出。沙盒默认将 `XDG_CACHE_HOME`、`GOCACHE`、`npm_config_cache`、`PIP_CACHE_DIR` 等指向任务自己的可写目录。同一轮、相同策略的普通命令可以复用缓存；跨目录授权、Git 授权和独立后台任务不共享该缓存。
2. 如果仍指向宿主只读目录，检查显式环境变量和工具配置。模块仓库、凭据和用户配置不会自动变成可写。优先把可再生文件放在任务缓存或项目输出目录，不要为此关闭沙盒。
3. 若任务需要向项目外写入，按[跨目录审批](#跨目录审批)申请最小范围，并检查前面的步骤是否已产生副作用。

`mothx doctor` 的 `sandbox.cache` 显示 Runner 任务总数和占用字节数，包含活跃任务，默认不删除。异常退出后可运行 `mothx doctor --clean-sandbox-cache` 清理残留。仅处理目录身份匹配、归属标记已满一小时且能取得独占锁的 MothX 任务。仍在持锁、没有标记或旧版本创建的任务会保留。报告显示清理前的统计和本次删除数量。

### 查看服务能力

运行 `mothx doctor --json`，在 `checks` 中查找 `id` 为 `sandbox.services` 的条目。`services.diagnostics` 中的 `docker` 和 `podman` 表示能识别这两类命令的常见连接报错。`services.queries: []` 表示没有启用专用服务查询。`status: "skip"` 表示没有连接服务，不表示服务已经启动或不可用。

这项检查不读取容器清单，也不授予套接字访问权限。`--probe-hosting` 只验证托管通道。即使握手通过，仍不能据此判断 Docker 或 Podman 是否可用。

#### 不连接服务，检查受管配置

在配置绑定的工作区运行（程序须安装在工作区外）：

```sh
MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx mothx doctor --check-readiness --json
```

在 `checks` 中查看 `sandbox.readiness`。`readiness.code` 为 `valid` 时，`readiness.configured` 列出受管 v2 文件配置的服务名。**只表示检查当时配置有效**，不表示握手成功、服务就绪或已获授权。检查不启动 exec-server、不连接 SSH 或容器套接字、不清理文件，`sandbox.services.queries` 仍为空。默认诊断不会读该配置。此选项与 `--probe-hosting`、`--exec-server` 互斥。

失败时查看 `fix`。`unsupported_host` 表示需要 Linux 本地按需托管、真实程序路径且关闭 PTY；`hosting_unavailable` 请先检查 `sandbox.hosting`。`profile_missing` 表示缺少配置；`unsafe_directory` 和 `unsafe_profile` 提示核对安装目录和私有文件。`profile_rejected` 表示 Runner 无法确认受管配置或目标：请核对管理器是否存活、目录链权限、工作区与监听器身份。不要手改、覆盖或降级配置。

### 单次服务就绪查询（Linux 实验性）

`service_readiness` 默认关闭，仅支持 Linux 本地按需托管、标准 bwrap 沙盒和 Agent 主会话。`doctor` 不读取会话开关、不探测容器服务。SSH、常驻、PTY、子代理和普通 SDK 执行不提供此查询。

1. 将受信程序装在工作区外，使用无符号链接的绝对路径。服务管理器用 Runner SDK v0.0.5 的 `PublishExecReadiness` 为当前工作区发布受管 v2 配置，位置固定为程序真实路径加 `.readiness.json`。例如 `/opt/mothx/bin/mothx.readiness.json`。文件为 0600，需能由 MothX 读取；配置和服务套接字的直接父目录不允许组或其他用户写入。不要手写配置或把部署目录放进可写授权范围。
2. 管理器须持续持有发布句柄，在服务停止、重启或重载前先调用 `Revoke`，再重新发布。异常退出后由管理器确认旧实例已停止，再用 `InspectStaleReadiness` 显式清理。参见 [Runner 生命周期说明](https://github.com/startvibecoding/mothx-runner/blob/v0.0.5/examples/exec-server/README.md)。文件锁不能防御同 UID 的不受信写入者，无法保证这些条件时不要启用。
3. 在绑定工作区启动 MothX，例如：

```sh
MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx mothx -M agent --service-readiness builder:docker
```

`builder` 是审批中显示的本地别名，不是主机地址。可选 `docker`、`podman` 或 `docker,podman`。只开放请求与受管配置的交集。无交集、配置无效或握手失败会阻止本次启动；没有开关则不加载配置。切换会话、服务轮换或端点替换后需重新启动 MothX 协商，旧审批不能复用。

审批前不连接服务。每次须人工或独立 AI 审批，`-P` 不支持人工交互。获批后复核目标和对端 PID、UID，只发一次 `GET /_ping`，超时或断线不重试。只返回别名和状态，不列出容器、读取日志或向 Shell 授予管理套接字权限。普通命令审批、白名单和目录授权均不能开启查询。当前仅用临时 Unix 套接字模拟验证，未连接真实服务。

#### 受信服务管理器示例

以下 Go 片段运行在管理器中，不在模型或命令工具内执行。`binaryPath` 和 `workspace` 是已核实的绝对路径。服务开始监听后，从管理器独立掌握的启动信息取得套接字路径、监听进程 UID（`uint32`）和 PID（`int32`）。`waitForStopOrReload` 只等待请求，不执行重启。

```go
services := runner.ReadinessServices{
    Docker: &runner.ReadinessService{Socket: socketPath, UID: listenerUID, PID: listenerPID},
}
publication, err := runner.PublishExecReadiness(binaryPath+".readiness.json", workspace, services)
if err != nil {
    return err
}
if err := waitForStopOrReload(); err != nil {
    return errors.Join(err, publication.Revoke())
}
return publication.Revoke()
```

只有成功撤销后才能停止或重载服务。发布或撤销失败时停止自动轮换，人工核对文件和管理器状态；不可自动覆盖配置或改用旧格式。每次重新发布都要求新协商和审批。客户端和管理器须能看到同一 PID 命名空间及 Linux procfs。

### 诊断当前托管配置

运行 `mothx doctor --json`，查看 `sandbox.hosting`。默认只检查当前目录在 Agent 模式下的配置，显示进程内 SDK、本地或 SSH 托管及是否常驻。不会启动托管程序或连接 SSH。`configuration only` 表示未验证握手。`sandbox` 仍是独立的本机后端检查，不代表远端 bwrap 的状态。

确认宿主环境变量指向可信程序或目标后，可运行 `mothx doctor --json --probe-hosting`。这会启动指定的本地程序或连接配置的 SSH 子系统，用独立临时连接验证绑定、工作区、常驻标识和沙盒能力，再关闭连接。不会发送工作区命令、转发命令环境变量值或复用已有会话。握手通过不代表具体命令获批或网络隔离。失败时查看该项的 `detail` 与 `fix`，不会重试或改用其他目标。此选项与 `--exec-server` 互斥。

### 单文件部署 exec-server（Linux 实验性）

在 MothX 仓库根目录运行 `make build`。Linux 的 `bin/mothx` 默认内置 Runner SDK v0.0.5 的 `exec-server`，不需要额外构建标签或相邻源码仓库。部署时只需要 MothX 和可用的 bwrap，无需另装 `mothx-runner`。可运行 `mothx exec-server --help` 查看参数。非 Linux 平台不支持该服务端，调用会退出并返回 125。

将程序安装在工作区外可信路径，例如 `/opt/mothx/bin/mothx`。本机可设置 `MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx`，再执行 `mothx doctor --json --probe-hosting`。远端由管理员在下文的 SSH 子系统配置中使用同一程序。按需或常驻只改变进程生命周期，不更改审批和沙盒规则。`exec-server` 仅使用私有连接，不启动 `mothx serve` 或监听网络端口。

### 检查本地 exec-server（实验性）

Linux 上可显式运行 `mothx doctor --json --exec-server /opt/mothx/bin/mothx`。该选项会以当前用户身份启动指定程序，请只传入工作区外可信安装的绝对路径。程序不能允许同组或其他用户写入。需要支持 exec-server v1 的 Runner 和可用的 bwrap。

`sandbox.exec_server` 只检查当前工作区的握手。MothX 使用临时状态目录和精简环境，只发送一次 `hello`，然后关闭连接。成功不代表完整策略兼容或网络隔离，也不会将 `bash` 切到托管执行。失败不切换目标、不重试。

### 启用本地托管（实验性）

默认仍在进程内使用 Runner SDK。仅在 Linux 的 Agent 模式下，可在**启动 MothX 的宿主终端**中显式指定支持 `exec-server --bound` 的可信 Runner：

```sh
MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx mothx
```

Runner 程序必须在工作区外，不能对组或其他用户开放写权限。不要从项目脚本加载路径。项目设置、工具参数和 `env.json` 不能选择程序。要求 bwrap、标准沙盒、Git 保护、单工作区，以及 `/bin` 或 `/usr/bin` 下的 sh、bash 或 zsh。基础 doctor 握手通过并不保证支持绑定配置。

只设置这个变量时，每个 Run 的每个 Agent 按需启动一个子进程，在私有管道中绑定工作区、凭据掩码、环境白名单和审批策略。同一连接共享任务缓存，不共享 Shell。标准输入及 EOF 保留逐次审批。网络未隔离。此本地托管模式不支持额外写根、临时 Git 或跨目录命令授权、独立后台服务、跨连接续跑或 SSH。配置不匹配或连接中断时拒绝继续托管，不切换到 SDK 或原生执行，也不重投命令。结果不确定时先检查已有副作用。要恢复默认路径，移除宿主变量并重新启动 MothX。

#### 在同一会话内复用 Runner 进程

要减少反复启动 Runner 的开销，可在上述条件下改用支持 `exec-server --resident` 的版本：

```sh
MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx MOTHX_EXEC_SERVER_RESIDENT=1 mothx
```

首条托管命令启动服务。服务只属于当前会话，不监听端口或文件路径。每个 Run/Agent 仍使用独立的连接、任务、缓存与审批，不能访问其他连接的任务。Run 结束后不保留命令或 Shell。切换、解绑或关闭会话会停止服务。

同一服务最多同时接收 8 条连接，累计接收 4096 个不同的 Run/Agent 身份。达到限制、配置不兼容或服务退出时不会自动重启、重投或切换到其他执行方式。若要变更 Runner 或工作区策略，请先检查已有副作用，再关闭会话并用新配置启动。关闭常驻模式请取消设置 `MOTHX_EXEC_SERVER_RESIDENT`，不要设为 `0`；恢复默认 SDK 需同时取消两个变量。

#### 本地 PTY 逐行交互（实验性）

仅支持 Linux Agent 本地标准沙盒，需要本轮支持 PTY 绑定的 Runner 和可用的 bwrap。先在启动 MothX 的宿主终端设置：

```sh
export MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx
export MOTHX_EXEC_SERVER_PTY=1
mothx doctor --json --probe-hosting
```

检查 `sandbox.hosting` 中的 `pty=line` 和握手结果。握手验证协议，实际分配发生在命令启动时。可配合本地常驻模式，不能和 SSH 混用。移除 PTY 变量并重启即可关闭。旧版 Runner 或终端分配失败时不改用普通管道重试。

每条显式申请的命令独占 80×24 伪终端，标准输出和错误合并。初始关闭回显，但程序可以重新开启。不要发送密码、令牌等敏感内容。仅支持逐行输入，不保证控制终端、作业控制或全屏程序可用。打开终端和每次输入分别审批。终端随任务结束或 Run 取消关闭。

### SSH 按需执行（实验性）

仅适用于 Linux 宿主、Linux 远端和 Agent 模式。远端管理员需要为受信任的非 root 专用账户部署单文件版 MothX 或兼容的独立 Runner，以及 bwrap。以下使用单文件版；独立部署时将程序路径换成 `/opt/mothx/bin/mothx-runner`。配置固定的 OpenSSH 子系统：

```text
Subsystem mothx-exec-v1 /opt/mothx/bin/mothx exec-server --ssh-target build@lab.example --workspace /srv/app
```

子系统定义本身不会限制 SSH 账户的其他用途。管理员应独立限制登录、转发与账户权限，确保程序、环境和路径由管理员控制。目标中的用户名必须与实际账户一致，目录必须已存在且为规范绝对路径。仅支持没有根级 .git 或 .git 为普通目录的工作区。不支持链接工作树。请先在宿主确认主机密钥，并准备好非交互认证。

```sh
MOTHX_SSH_TARGET=build@lab.example MOTHX_SSH_WORKSPACE=/srv/app mothx
```

不要同时设置本地托管变量。宿主使用 /usr/bin/ssh、默认端口、严格主机密钥检查和固定子系统，不读取 SSH 配置别名、不转发本机代理、不传递本机命令环境。目标必须是小写的 user@host，路径限字母、数字、斜线、点、下划线和连字符。两端名称和目录必须完全匹配。服务按 Run 和 Agent 启动，远端策略固定为标准沙盒、Git 保护和默认系统敏感路径掩码，网络未隔离。自定义拒绝路径和额外写根不兼容。

仅命令远程执行，文件工具仍在本机，**不自动同步文件**。每条命令单次审批，不继承本地白名单或恢复时的旧批准。断线或服务不兼容时不重投、不回退本机。结果不确定时先人工检查远端副作用。当前仅通过模拟传输验证，尚未验收真实 SSH。

### SSH 会话常驻（实验性）

沿用上述账户和沙盒要求。管理员另行配置固定子系统：

```text
Subsystem mothx-exec-resident-v1 /opt/mothx/bin/mothx exec-server --resident --ssh-target build@lab.example --workspace /srv/app
```

在宿主启用：

```sh
MOTHX_SSH_TARGET=build@lab.example MOTHX_SSH_WORKSPACE=/srv/app MOTHX_SSH_RESIDENT=1 mothx
```

首次命令才启动远端服务。同一会话复用私有 SSH 连接，最多同时 8 个 Run/Agent 通道、累计 4096 个身份。每个通道独立审批、任务、缓存和输出，工作区文件仍共享。通道关闭回收所属任务；切换或关闭会话时关闭连接。宿主每 15 秒发心跳，远端连续 60 秒未收到完整帧则结束服务并取消所有任务。网络故障时回收可能延迟，硬崩溃不保证清理。不自动重连或切换到按需模式，不支持脱离会话运行。取消常驻请移除 `MOTHX_SSH_RESIDENT` 并重启。

## 参考资料

- [bubblewrap GitHub](https://github.com/containers/bubblewrap)
- [Linux Namespaces](https://man7.org/linux/man-pages/man7/namespaces.7.html)
- [seccomp](https://man7.org/linux/man-pages/man2/seccomp.2.html)
- [Security Best Practices](https://owasp.org/www-project-developer-guide/)
