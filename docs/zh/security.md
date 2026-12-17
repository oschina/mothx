# 安全与沙箱

MothX 通过 bubblewrap (bwrap) 实现 Linux 进程级沙箱隔离，保护系统安全。

## 沙箱概述

### 什么是沙箱

沙箱是一种安全机制，限制程序的文件系统和网络访问权限。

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
│  │   │  Blocked (standard/strict)                      │   ││
│  │   └─────────────────────────────────────────────────┘   ││
│  │                                                          ││
│  └─────────────────────────────────────────────────────────┘│
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

## 沙箱级别

| 级别 | 模式 | 文件系统 | 网络 | 用途 |
|------|------|----------|------|------|
| **none** | YOLO | 完全访问 | 允许 | 系统管理、网络操作 |
| **standard** | Agent | 项目读写，系统只读 | 禁止 | 日常开发 |
| **strict** | Plan | 项目只读，系统只读 | 禁止 | 代码审查、分析 |

### 详细对比

| 功能 | none | standard | strict |
|------|------|----------|--------|
| 读取项目文件 | ✓ | ✓ | ✓ |
| 写入项目文件 | ✓ | ✓ | ✗ |
| 读取系统文件 | ✓ | ✓ | ✓ |
| 写入系统文件 | ✓ | ✗ | ✗ |
| 网络访问 | ✓ | ✗ | ✗ |
| 安装软件包 | ✓ | ✗ | ✗ |
| 修改配置 | ✓ | ✗ | ✗ |

## 模式与沙箱

### Plan 模式 (严格沙箱)

**用途:** 只读分析和规划

```bash
mothx --mode plan
mothx -M plan
```

**特性:**
- 项目目录: 只读
- 系统目录: 只读
- 网络: 禁止

**适用场景:**
- 代码审查
- 项目分析
- 学习代码库
- 制定开发计划

### Agent 模式 (标准沙箱)

**用途:** 标准开发任务

```bash
mothx --mode agent --sandbox
mothx -M agent --sandbox
```

**特性:**
- 项目目录: 读写
- 系统目录: 只读
- 网络: 禁止

**适用场景:**
- 编写代码
- 修改文件
- 运行测试
- 构建项目

### YOLO 模式 (无沙箱)

**用途:** 完全访问

```bash
mothx --mode yolo
mothx -M yolo
```

**特性:**
- 项目目录: 完全访问
- 系统目录: 完全访问
- 网络: 允许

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

# 禁用沙箱
mothx --no-sandbox

# 结合模式使用
mothx --sandbox --mode plan
```

### 配置文件方式

```json
{
  "sandbox": {
    "enabled": true,
    "level": "standard",
    "allowNetwork": false
  }
}
```

### 环境变量

```bash
export VIBECODING_SANDBOX=true
```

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
│  │  No network access (standard/strict)                    ││
│  └─────────────────────────────────────────────────────────┘│
│                                                              │
│  ┌─────────────────────────────────────────────────────────┐│
│  │                    PID Namespace                         ││
│  │  Process isolation                                      ││
│  └─────────────────────────────────────────────────────────┘│
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

### bwrap 命令示例

```bash
# 标准沙箱
bwrap \
  --ro-bind /usr /usr \
  --ro-bind /lib /lib \
  --ro-bind /lib64 /lib64 \
  --ro-bind /bin /bin \
  --ro-bind /etc /etc \
  --bind /home/user/project /home/user/project \
  --tmpdir /tmp \
  --proc /proc \
  --dev /dev \
  --chdir /home/user/project \
  --unshare-net \
  --unshare-pid \
  --die-with-parent \
  -- sh -c "go build ./..."

# 严格沙箱
bwrap \
  --ro-bind /usr /usr \
  --ro-bind /lib /lib \
  --ro-bind /home/user/project /home/user/project \
  --tmpdir /tmp \
  --proc /proc \
  --dev /dev \
  --chdir /home/user/project \
  --unshare-net \
  --unshare-pid \
  --die-with-parent \
  -- sh -c "go vet ./..."
```

## 沙箱配置详解

### SandboxManager

```go
type Manager struct {
    level       Level
    workdir     string
    allowNetwork bool
}

type Level int

const (
    LevelNone     Level = iota  // 无限制
    LevelStandard               // 标准沙箱
    LevelStrict                 // 严格沙箱
)
```

### 配置选项

```json
{
  "sandbox": {
    "enabled": true,
    "level": "standard",
    "allowNetwork": false,
    "allowDevices": false,
    "extraBinds": [
      "/path/to/extra:/mnt/extra"
    ]
  }
}
```

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `enabled` | bool | false | 启用沙箱 |
| `level` | string | "standard" | 沙箱级别 |
| `allowNetwork` | bool | false | 允许网络 |
| `allowDevices` | bool | false | 允许设备访问 |
| `extraBinds` | []string | [] | 额外绑定挂载 |

## 安全最佳实践

### 1. 默认启用沙箱

```bash
# 在 shell 配置中设置别名
alias mothx='mothx --sandbox'
```

### 2. 根据任务选择模式

| 任务 | 推荐模式 | 原因 |
|------|----------|------|
| 阅读代码 | Plan | 只读，最安全 |
| 修改代码 | Agent | 读写项目，无网络 |
| 运行测试 | Agent | 需要执行权限 |
| 安装依赖 | YOLO | 需要网络 |
| 系统管理 | YOLO | 需要完整权限 |

### 3. 审查高风险操作

对于以下操作，建议人工审查:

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
| 访问网络 | ✓ | ✗ | ✗ |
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
| Linux | ✓ 完全支持 |
| macOS | ✗ 不支持 |
| Windows | ✗ 不支持 (WSL 可用) |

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

MothX 使用多层审批系统保障 Agent 模式安全。

### 工作原理

在 Agent 模式下，执行 bash 命令依次经过以下检查：

1. **黑名单检查（最高优先级）**：命令前缀匹配 `bashBlacklist` → 始终需要审批，即使项目允许规则匹配。
2. **项目允许规则**：命令匹配 `.mothx/allow.json` 中的 `bashCommands`（精确）或 `bashPrefixes`（前缀）→ 自动批准。
3. **设置白名单**：命令前缀匹配 `settings.json` 中的 `bashWhitelist` → 自动批准。
4. **默认行为**：非白名单命令 → 通过交互式对话框请求用户审批。开启 `approval.aiAutoReview` 后，Agent 模式下的所有审批请求会先交给独立审查 Agent；上下文不足、超时、无效响应或缺少用户意图时回退到人工审批。

### AI 自动审批（`aiAutoReview`）

`approval.aiAutoReview` 是全局开关（默认 `false`）。开启后，Agent 模式下所有审批请求都交给短生命周期的 `approval-review` Agent 代审：普通 Bash 审批、单次 Git 元数据访问（`git_access`），以及启用 `confirmBeforeWrite` 时的 `write`/`edit`/`insert` 确认。硬性的能力限制和无人值守拒绝发生在审批请求产生之前，不交给 AI。

审查 Agent 收到工具名、操作（命令或目标路径）、工作目录、当前沙盒等级和脱敏后的简短用户请求；它没有文件或 Shell 工具，唯一可调用的是 `submit_approval_review`。审查最多 15 秒且不延长原审批期限；允许或拒绝只对本次生效，人工接管会取消 AI 审查，审计记录保存审查模型、结论、原因码、授权范围、耗时和 token 用量。关闭开关后，所有请求恢复人工审批。

### 交互式审批对话框

当命令需要审批时，TUI 会显示对话框，提供以下选项：

- **审批一次** — 仅此次执行该命令。
- **拒绝** — 拒绝该命令。
- **始终允许此命令** — 将精确命令持久化到 `.mothx/allow.json` 并批准。
- **始终允许命令前缀** — 将命令前缀（如 `go test `）持久化到 `.mothx/allow.json` 并批准。

导航方式：↑/↓ 移动、Enter 选择、y 批准、n 拒绝、Esc 中止。

### 项目级允许规则（`allow.json`）

项目允许规则保存在 `.mothx/allow.json` 中，支持：

- `bashCommands`：自动批准的精确命令字符串。
- `bashPrefixes`：自动批准的命令前缀。尾部空格有效。
- `autoEdit`：自动批准 write/edit 工具（文件不存在时默认为 `true`）。
- `editPaths`：自动批准路径的 glob 模式。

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
    "bashWhitelist": ["go ", "make ", "git ", "npm ", "yarn "],
    "bashBlacklist": ["rm -rf", "sudo"]
  }
}
```

### 默认白名单

```json
[
  "go ",
  "make ",
  "git ",
  "npm ",
  "yarn ",
  "node ",
  "python ",
  "pip "
]
```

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
│  ├─ Plan 模式 → 拒绝 (只读)                                  │
│  ├─ Agent 模式 → 继续检查                                    │
│  └─ YOLO 模式 → 自动批准（黑名单除外）                         │
│                                                              │
│  黑名单检查（最高优先级）：                                     │
│  ├─ 匹配黑名单 → 需要审批                                     │
│  └─ 否则继续                                                 │
│                                                              │
│  Agent 模式下:                                               │
│  ├─ 匹配项目 allow.json → 自动批准                            │
│  ├─ 匹配设置白名单 → 自动批准                                  │
│  └─ 否则 → 开启时 AI 代审 → 交互式审批对话框                   │
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

### 安全建议

1. **保持默认白名单**: 仅允许常见的安全命令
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

# 或禁用沙箱
mothx --no-sandbox
```

### 权限问题

```
错误: bwrap: Permission denied
```

**解决方案:**

1. 检查 bwrap 是否正确安装
2. 确认用户有权限执行 bwrap
3. 检查文件系统权限

### 网络访问失败

```
错误: network is unreachable
```

**解决方案:**

1. 使用 YOLO 模式
2. 或配置 `allowNetwork: true`

### 文件访问失败

```
错误: Read-only file system
```

**解决方案:**

1. 使用 Agent 模式 (standard)
2. 或使用 YOLO 模式 (none)
3. 检查文件权限

## 参考资料

- [bubblewrap GitHub](https://github.com/containers/bubblewrap)
- [Linux Namespaces](https://man7.org/linux/man-pages/man7/namespaces.7.html)
- [seccomp](https://man7.org/linux/man-pages/man2/seccomp.2.html)
- [Security Best Practices](https://owasp.org/www-project-developer-guide/)
