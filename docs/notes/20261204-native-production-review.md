# Native 生产代码审查与修复记录

日期：2026-12-04

范围：`native/` 全部生产包，包括 ACP stdio 客户端、desktop 生命周期与投影、feature 管理面板、偏好和文件处理。

## 结论

整体架构遵守纯 ACP 投影边界，feature 面板没有直接读写 Runtime 数据库或配置；异步响应普遍使用 sequence/reload generation 防止旧连接状态污染。`go test ./...`、`go vet ./...`、race test、MyGo vet 和 Windows/Darwin 交叉编译均通过。

以下问题在公开发布前修复。

## P1

### 1. 取消 RPC 失败后 UI 无法恢复

- 位置：`native/internal/desktop/app_session_flow.go`
- `session/cancel` 错误被忽略，本地已经进入 `cancelling`，失败后不会恢复 running 或提示原因。
- 修复：处理取消错误并恢复可见状态；终态仍只由 canonical 事件或成功响应投影。

### 2. 决策响应写入失败仍显示成功

- 位置：`native/internal/desktop/app_decisions.go`
- `Respond` 错误被忽略，随后无条件标记 `Resolved=true`，UI 与 Runtime 实际状态不一致。
- 修复：仅写入成功时解决决策；失败保留重试能力并显示错误。

## P2

### 3. ACP stdin 阻塞不受请求超时约束

- 位置：`native/internal/acp/client.go`
- `CallContext` 在同步 `stdin.Write` 完成后才等待 context；子进程不读 stdin 时所有请求会一起阻塞。
- 修复：写入锁获取和管道写入都使用 context/deadline；超时按不可恢复传输故障关闭连接。

### 4. 仓库二进制回退信任当前工作目录

- 位置：`native/internal/desktop/runtime_binary.go`
- PATH 找不到 mothx 时，会执行任意 cwd 上级目录中的 `bin/mothx`。
- 修复：仓库回退只在明确位于 MothX checkout 时启用，避免发布应用执行不可信目录文件。

### 5. 图片读取/解码缺少边界并阻塞 UI

- 位置：`attachment_intake.go`、`preferences.go`、`artifact_preview.go`
- 附件 Stat/Read 存在 TOCTOU；首页图片无读取上限；同步解码大图可卡死 UI。
- 修复：限制实际读取字节和图片像素，重计算移出 UI 线程。

### 6. 偏好保存失败被静默吞掉

- 位置：`native/internal/desktop/preferences.go`
- Mkdir/Write/Rename 错误均被忽略，设置页仍可能提示保存成功。
- 修复：保存返回错误，使用临时文件原子替换，显式保存操作展示失败。

### 7. initialize 未校验协议版本

- 位置：`native/internal/desktop/app_connection.go`
- 不兼容 Runtime 仍被标记为 ready。
- 修复：校验 ACP 协议版本，不兼容时明确失败。

### 8. 导出/附件保存可能破坏已有文件

- 位置：`artifact_preview.go`、`transcript_export.go`
- 直接 WriteFile 截断目标，写入中断会损坏原文件。
- 修复：同目录临时文件写入后原子替换。

## 修复实现

- ACP 写入锁改为可取消 semaphore，stdin 设置写 deadline；部分行写入失败按 `ErrStreamFailed` 关闭并重启连接。
- initialize 只接受协议版本 1。
- 取消 RPC 失败恢复 running 投影并显示错误。
- 决策仅在 Respond 成功后 Resolved；失败保留重试状态并展示错误。
- 偏好、制品和转录导出使用同目录临时文件、Sync/Close 后原子 Rename；偏好保存失败统一提示。
- 仓库二进制回退要求 cwd 祖先存在本仓库 `go.mod` 和 `native/`。
- 图片读取限制实际字节，解码前检查像素预算；附件和首页图片解码移到 worker。

## 回归验证

新增测试覆盖 stdin 阻塞超时、协议版本拒绝、取消失败恢复、决策成功/失败、偏好写入错误、原子替换、实际读取上限和 checkout 识别。

已通过 native 全量测试、race、vet、MyGo vet 和 Windows/Darwin 交叉编译。
