# Git 审批后沙盒权限与 Codex 对照进度

更新时间：2026-12-17

## 问题现象

在 Agent 模式批准 `git commit` 后，Git 仍报错：

```text
fatal: Unable to create '/home/free/src/opensac/.git/index.lock': Read-only file system
```

说明审批通过了工具调用，但执行时没有把对应的 Git 元数据写权限带入沙盒。

## 本地复现

使用临时仓库（不触碰用户工作区）在真实 Linux bwrap 沙盒中复现，结果如下：

| 场景 | 当前结果 |
|---|---|
| Standard + 单条 `git commit -m "single"` | 正常提交，审批为 `git_access` |
| Standard + `git add file && git commit -m "compound"` | 只触发普通 `bash` 审批，`.git` 保持只读，提交失败 |
| Standard + 多行提交说明 `git commit -m 'title\n\nbody'` | 只触发普通 `bash` 审批，`.git` 保持只读，提交失败 |
| Strict + 单条 `git commit -m "strict"` | 审批为 `git_access`，但工作区仍只读，`.git/index.lock` 创建失败 |

## 根因

1. `internal/agentruntime/tool_policy.go` 只有“单条且可完整解析为 `git`”的命令才标记 `GitAccess`；复合命令、带引号/换行的命令退化为普通 Bash 审批，不会解除 `.git` 保护。
2. `internal/sandbox/runner.go` 的 `policy` 在获得 Git 授权后只关闭 `ProtectGit`，没有处理 Strict 模式下工作区根目录本身只读的问题。
3. 批准语义混在一起：
   - 普通 Bash 批准只允许调用运行，不自动扩大沙盒权限；
   - `git_access` 需要移除 `.git` 只读限制；
   - 如果当前是 Strict，还需要为该次调用临时开放工作区写权限，否则 Git 不能更新索引、对象和引用。
4. `internal/sandbox/git.go` 的旧启发式 `GitAccessRequired` 按字符串扫描，容易把 `rg git ...` 之类误判为 Git 操作，也无法准确描述复合命令。

## 对照本地 Codex（`/home/free/src/codex`）

关键结论：

- Codex 将命令拆成独立段，按 shell 控制符（`&&`、`||`、`;`、`|`、子 shell）分别评估，参见 `codex-rs/prompts/templates/permissions/approval_policy/on_request.md`。
- 普通受限沙盒中的未知命令默认直接在沙盒内运行（`OnRequest`），不因“未识别”就弹窗；危险命令、黑名单、需要权限提升的命令才请求审批，参见 `codex-rs/core/src/exec_policy.rs:873-956`。
- 获批命令的权限由沙盒策略的 `for_approved_command` 计算，而不是把审批等同于关闭整个沙盒；该函数会授予工作区根及受保护元数据（含 `.git`）写权限，同时保留显式 deny 限制，参见 `codex-rs/protocol/src/permissions/target.rs:45-95`。
- 受限命令如果请求了额外权限，`sandbox_override_for_first_attempt` 会区分“带限制的提升”和“完全绕过沙盒”；用户批准后才启用提升，参见 `codex-rs/core/src/tools/sandboxing.rs:261-294`、`codex-rs/core/src/tools/orchestrator.rs:214-245`。
- 在沙盒拒绝后，Codex 才会根据审批策略决定是否重新请求提升；在 `OnRequest` 下不会静默把失败命令无沙盒重跑，参见 `codex-rs/core/src/tools/orchestrator.rs:390-503`。
- Codex 的 `.git` 保护采用工作区只读 carveout（可读不可写），并以路径/命令段为单位评估；`git status`/`git diff` 这类只读查询无需人工审批（当元数据可读时）。

## 当前实现进度

1. **统一授权语义（已实现）**
   - 保持普通 Bash 审批不扩大沙盒权限。
   - `git_access` 授权同时携带“需要解除 `.git` 保护”和“当前沙盒下需要临时工作区写权限”的语义，不改变会话默认 sandbox。
   - 授权只作用于当前 tool call 的 context，不影响后续调用或子 Agent。
2. **修复命令识别（已实现）**
   - 对复合命令逐段识别 Git 操作；至少一段需要写 Git 元数据时进入 `git_access`，但仍保留高危命令硬保护和黑名单。
   - 正确处理单双引号与多行参数，不能仅因引号/换行把 `git commit -m 'title\n\nbody'` 退化成普通 Bash 审批；无法完整解析的命令保持保守拒绝/人工审批。
   - 替换旧的 `GitAccessRequired` 字符串启发式，避免 `rg git` 误报。
3. **修复沙盒策略（已完成基础修复）**
   - Standard：授权后关闭 `.git` 只读保护，工作区本来可写，完成 `git commit`。
   - Strict：仅对获批调用临时将当前项目根视为可写（同时保留其他受保护路径和环境限制），下一次调用恢复只读。
   - 检查 worktree 的 `.git` 文件及其指向的真实 gitdir，确保 index/objects/refs 所在目录可写，同时避免放开无关路径。
4. **审批呈现与 AI 代审（已调整）**
   - 将提示从“允许 Git 元数据访问”明确为包含实际权限范围（例如“本次允许写入 `.git`；Strict 下同时临时允许当前项目写入”）。
   - AI 代审已从“仅一次性 Git 查询”扩展为 Agent 模式下的全部审批请求（普通 Bash、单次 `git_access`、启用 `confirmBeforeWrite` 的 `write`/`edit`/`insert`）；`git commit` 等写操作仍会产生审批请求，但开启 `aiAutoReview` 时可进入 AI 代审，不再固定仅人工确认。审查只决定本次审批结论，不改变沙盒授权语义和单次授权范围。
5. **跨入口一致性（待验证）**
   - TUI/Web/Native/ACP 继续消费同一 `git_access` 决策事件，不新增 adapter-local 规则。
   - 无交互渠道继续拒绝 `git_access`。
6. **测试（基础回归已通过）**
   - 新增真实临时仓库回归：Standard 单条、Standard 复合、多行提交说明、Strict 单条、worktree、取消/拒绝后不执行、下一次调用重新保护。
   - 增加命令分类测试：`git add && git commit`、引号/换行、非 Git `rg git`、危险复合命令、黑名单覆盖。
   - 运行 `go test ./internal/agentruntime ./internal/sandbox ./internal/agent ./internal/architecture` 及相关跨入口定向测试，清理测试临时目录。

## 已有改动与状态

- `internal/agentruntime/tool_policy.go`：命令解析支持带引号内容和多行参数；复合命令逐段评估；`git` 写操作在受保护沙盒中标记 `GitAccess`，不再要求命令必须只有一个段。
- `internal/sandbox/runner.go`：`git_access` 授权会关闭 `.git` 写保护；Strict 模式下仅对该次调用临时允许当前项目根及解析到的 gitdir 写入，不改变后续命令的只读模式。
- `internal/agent/agent.go`、`internal/agent/agent_approval.go`：沿用一次 `git_access` 审批，不改变普通 Bash 审批语义；授权通过调用 context 传递，不持久化。
- `internal/agentruntime/approval_review_test.go`：新增真实 Linux bwrap 临时仓库测试，覆盖普通提交、复合命令、多行提交说明、Strict 提交，以及命令分类与沙盒审批事件。
- `internal/agent/agent_approval.go`、`internal/agentruntime/approval_review.go`：AI 代审覆盖 Agent 模式全部审批请求；审查材料包含工具名、操作、工作目录、沙盒等级和脱敏后的简短用户意图，不包含文件内容或主会话历史；审查提示与审计范围按工具名记录。
- 已运行并通过：`go test ./internal/agentruntime ./internal/sandbox ./internal/agent ./internal/architecture`（含完整 `internal/agentruntime` 测试与真实 Linux 沙盒提交用例），以及 TUI/ACP/Serve approval 定向测试。
- 仍需继续：补充 worktree `.git` 指向真实 gitdir 的回归用例、取消/拒绝后不执行与下一次调用重新保护；核对 TUI/Web/Native 的 `git_access` 文案是否明确说明 Strict 下的临时项目写权限；运行跨入口定向测试；清理 `sandbox.GitAccessRequired` 旧启发式及对应测试/文档中的遗留描述。
- 当前未启动 QEMU；测试临时目录使用 `/var/tmp` 的 `TemporaryDirectory`，结束后自动清理。
