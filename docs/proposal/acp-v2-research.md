# ACP v2 调研与 MothX 现状差距分析

> 日期：2026-12-05
> 状态：调研结论，未修改生产代码
> 关联：`docs/proposal/acp-session-model-config-options-proposal.md`（该方案明确把 v2 排除在 v1 兼容工作之外）
> 结论一句话：**ACP v2 不是 v1 的增量字段升级，而是提示词生命周期、事件模型、权限模型和会话模型的一代式变更；MothX 当前是纯 v1 实现，v2-only 客户端会在 `initialize` 就失败，MothX 的 Router worker 客户端也无法连接 v2-only Agent。**

## 1. 调研方法与资料来源

`agentclientprotocol.com` 在当前环境不可直连（DNS 可解析，443 连接超时）；npm registry 与 GitCode 可访问。因此本次采用官方发布物与官方仓库镜像，而不是网页抓取：

- 官方仓库镜像 `https://gitcode.com/gh_mirrors/ag/agent-client-protocol`，HEAD `69b215b`（2026-12-04），包含：
  - `docs/get-started/introduction.mdx`（本次要求 review 的 Introduction 页面）
  - `docs/protocol/v2/*.mdx`（overview、initialization、prompt-lifecycle、session-setup、tool-calls、cancellation、session-config-options、subagents、error、extensibility、transports）
  - `docs/protocol/v2/migration.mdx`（官方的 v1 → v2 迁移指南与双栈建议）
- `@agentclientprotocol/sdk@2.12.1`（2026-12-03 发布，官方 TypeScript 实现）
  - `schema/v1/schema.json`、`schema/v1/schema.unstable.json`
  - `schema/v2/schema.json`、`schema/v2/schema.unstable.json`
  - `dist/v2/bindings.js`（`PROTOCOL_VERSION = 2`、初始化版本协商实现）
  - `README.md` 与 `MIGRATION_STABLE_UNSTABLE.md`（v2 仍为 Preview，默认入口仍是 v1）
- MothX 代码：`internal/acp/`、`internal/acp/client/`、`internal/agentruntime/`、`native/internal/acp/`。

关键官方页面：

- <https://agentclientprotocol.com/get-started/introduction>
- <https://agentclientprotocol.com/protocol/v2/overview>
- <https://agentclientprotocol.com/protocol/v2/initialization>
- <https://agentclientprotocol.com/protocol/v2/prompt-lifecycle>
- <https://agentclientprotocol.com/protocol/v2/session-setup>
- <https://agentclientprotocol.com/protocol/v2/tool-calls>
- <https://agentclientprotocol.com/protocol/v2/cancellation>
- <https://agentclientprotocol.com/protocol/v2/session-config-options>
- <https://agentclientprotocol.com/protocol/v2/subagents>
- <https://agentclientprotocol.com/protocol/v2/transports>
- <https://agentclientprotocol.com/protocol/v2/error>
- <https://agentclientprotocol.com/protocol/v2/extensibility>
- <https://agentclientprotocol.com/protocol/v2/migration>

官方文档比 schema 多出的关键结论（本文需要直接引用的部分）：

- Introduction 明确 ACP 同时面向本地（stdio 子进程）与远程（HTTP/WebSocket）场景，但远程传输仍是 WIP。
- 迁移指南明确建议 **v1 与 v2 双栈**：按连接协商版本，保留 v1，不丢现有客户端/Agent。
- `session/prompt` 的响应只表示 **用户消息已插入**，不再表示轮次结束；完成必须通过 idle `state_update`。
- v2 的 baseline session 方法是一组 **强制能力**：只要声明 `capabilities.session`，就必须实现 `session/new`、`session/list`、`session/resume`、`session/close`、`session/prompt`、`session/cancel`、`session/update`。

需要强调的事实：

1. wire 版本号是整数：**v1 = 1，v2 = 2**。schema artifact 版本与 wire 版本不是一回事。
2. v2 仍处于 **Preview**，官方 SDK 明确写了 “ready to build on, not frozen”，v2 的 wire 与 SDK API 仍可能不兼容变更；SDK 默认导入仍然是 v1。
3. v2 的 schema 同时有 stable 与 unstable 两层。本文的“v2 标准”指 stable 层；unstable 层（fork、archive、status、providers、auth status、MCP-over-ACP、cursor 等）单独标注。

## 2. v2 相比 v1 的核心变化

### 2.1 初始化与能力协商

| 项目 | v1 | v2 |
| --- | --- | --- |
| 请求字段 | `protocolVersion`、`clientCapabilities`、`clientInfo` | `protocolVersion`、`capabilities`、`info` |
| 响应字段 | `agentCapabilities`、`agentInfo`、`authMethods` | `capabilities`、`info`、`authMethods` |
| 版本不匹配 | 无统一错误数据；MothX 用 `-32602` | `-32022` + `{requested, supported}`；Agent 返回“≤ 请求版本的最高支持版本” |
| Agent 能力形态 | `loadSession`、`promptCapabilities`、`mcpCapabilities`、`sessionCapabilities`、`auth` | `session`（存在即支持基线 session 方法）、`auth`；提示词/MCP/delete/systemPrompt 等收进 `session.*` |
| 布尔能力 | 多数为 `true/false` | 多数改为“出现 `{}` 即支持”的对象能力（image/audio/embeddedContext、stdio/http、systemPrompt 等） |
| Client 能力 | `fs`、`terminal`、`session`、`subagents`、`plan`、`auth`、`elicitation` | 只保留 `auth`、`elicitation`；**删除 `fs`/`terminal` client 能力** |
| 重复 initialize | 未规定 | 在发送其他请求前允许重试 initialize |

直接后果：v2 客户端会把 MothX 的 `agentCapabilities` / `agentInfo` / `protocolVersion: 1` 判为不合法；MothX 也会把 v2 的 `capabilities` / `info` 当成未知字段。

### 2.2 Prompt 生命周期：从“同步阻塞”变成“接受 + 状态”

这是 v2 最大的变化，也是迁移成本最高的一处。

v1：

- `session/prompt` 请求一直挂起，直到整轮结束；
- 响应是 `{ "stopReason": "end_turn" | "max_tokens" | ... }`；
- 完成信号只来自这个响应。

v2：

- `session/prompt` 只表示“用户消息已插入会话”，响应是 `{ "messageId": "..." }`；
- **完成通过 `session/update` 的 `state_update` 报告**：
  - `running`：前台工作开始；
  - `requires_action`：前台工作整体阻塞在用户操作上（权限、elicitation）；
  - `idle`：前台工作结束，`stopReason` 携带 `end_turn` / `max_tokens` / `max_turn_requests` / `refusal` / `cancelled` / `error`；
  - `unknown`：Agent 暂时无法观察前台状态（客户端不能当成 idle）；
- `idle.stopReason = error` 携带 `ErrorStopReason { error: JSON-RPC error }`；
- 请求本身只承担“是否插入成功”：参数错误、空 prompt、会话不存在等返回 RPC 错误；**接受后的执行失败属于状态事件，不再回写 prompt RPC 错误**；
- 支持 `idempotencyKey`（1–255 字符）：同一提交重试必须返回原 `messageId`，不得重复插入；只要保留该消息（可跨连接/重启）就必须识别 key；
- Agent 可以主动开始前台工作（不需要 prompt），例如后台任务唤醒；
- 允许 prompt 排队：尚未插入的 prompt 在 `session/close` 时以 `-32800`（Request cancelled）结束。

对 MothX 的影响不是“改一个返回值”，而是要把 Runtime 的 **Run 已插入 / 正在执行 / 等待决策 / 已完成** 生命周期投影成 ACP 的 `state_update`，并且 `messageId`、幂等键、取消和关闭语义都要落到持久层。

补充取消/关闭的强制语义：

- `session/cancel` 必须对属于被取消前台工作的待审批/elicitation 逐个发 `$/cancel_request`；取消完成后先发最终 update，再发 `idle stopReason:"cancelled"`。
- 已插入的 prompt 在取消后**不能**回 `-32800`，只能回 `messageId`；未插入/被 held 的 prompt 才回 `-32800`。
- `session/close` 与 cancel 一样，并额外停止 `background` 列表中的工作和所有子会话；关闭前必须取消待审批/elicitation。

### 2.3 事件模型（`session/update`）

v2 stable 的 update 变体：

- 消息：`user_message` / `user_message_chunk`、`agent_message` / `agent_message_chunk`、`agent_thought` / `agent_thought_chunk`
- 状态：`state_update`
- 工具：`tool_call_update`（**新建也用它**）、`tool_call_content_chunk`
- 终端：`terminal_update`、`terminal_output_chunk`
- 计划：`plan_update`、`plan_removed`
- 命令：`available_commands_update`
- 配置：`config_option_update`
- 会话信息：`session_info_update`
- 用量：`usage_update`
- 提示：`notice`
- 压缩：`compaction_update`、`compaction_summary_chunk`
- 重放：`replay_complete`
- 子会话：`subagent_update`
- 跨会话消息：`session_message`、`session_message_chunk`
- 自定义：`other`（未知变体；`_` 前缀保留给实现）

与 v1 的关键差异：

1. **删除 `tool_call` 变体**：v2 只允许 `tool_call_update`，首次出现某个 `toolCallId` 即创建工具调用；MothX 目前先发 `tool_call`。
2. **删除 legacy `plan`**：v2 只有带 `planId` 的 `plan_update` / `plan_removed`；MothX 发的是 v1 的 `plan` + `entries`。
3. **新增 `state_update`**：v1 的 `StateUpdate` 只嵌在 `SubagentUpdate` 里表达子会话工作状态；v2 把它提升为每个会话的前台状态。
4. **新增 `notice`、`compaction_update`、`session_message`、`subagent_update`**：MothX 目前用 `_mothx/session_event` 扩展投影这些信息。
5. **新增内容块级流式**：`tool_call_content_chunk`、`compaction_summary_chunk`、`session_message_chunk`。
6. **补丁语义统一**：消息、工具调用、终端、`_meta` 都是 patch/upsert；`_meta` 为对象时按顶层 key patch 而不是整体替换。

### 2.4 工具调用、Diff 与终端

| 项目 | v1 | v2 |
| --- | --- | --- |
| 工具创建 | `tool_call` 变体 | 首次 `tool_call_update` |
| 状态 | `pending/in_progress/completed/failed` | 增加 `paused`、`cancelled` |
| 工具取消 | 无 | `tool_call/cancel`，工具调用通过 `capabilities.cancel` 声明可取消 |
| 内容流 | `tool_call_update.content` 整体替换 | `tool_call_content_chunk` 追加；整体替换仍可用 |
| Diff | `{ path, oldText, newText }` | `{ changes: DiffChange[], patch?: { format, text } }`，`changes` 描述 add/delete/modify/move，`patch` 是可渲染文本 |
| 终端 | 客户端拥有，Agent 通过 `terminal/create/output/wait_for_exit/kill/release` 反向调用 | **Agent 拥有终端**，通过 `terminal_update` / `terminal_output_chunk` 投影；`terminal/cancel` 由 Client 请求取消；`ToolCallContent.terminal` 只是 display-only 引用 |
| 后台工作 | 无统一模型 | `state_update.background`：terminal / tool_call / subagent / other |

MothX 的工具本身由 Runtime/Agent 执行，不依赖客户端文件系统或终端，所以 v2 删除 client-owned `fs/*`、`terminal/*` 对 MothX 的执行模型反而是对齐的；但 Diff wire shape、工具创建方式和取消能力需要重写投影。

### 2.5 权限请求

v1：

```json
{ "sessionId": "...", "toolCall": { ... }, "options": [ ... ] }
```

v2：

```json
{
  "sessionId": "...",
  "title": "...",
  "description": "...",
  "subject": {
    "type": "tool_call",
    "toolCall": { "toolCallId": "...", "title": "...", ... }
  },
  "options": [ ... ]
}
```

- `title` 必填；`subject` 可选，支持 `tool_call` 与 `command` 两类；
- `subject.toolCall` 按 `tool_call_update` 的补丁语义应用到客户端已存的工具调用；
- `command` subject 用于“即将运行某命令”的审批，包含 `command`、`cwd`、可选 `toolCallId`/`terminalId`；
- 响应 `outcome` 仍是 `selected` / `cancelled`，kind 仍为 `allow_once/allow_always/reject_once/reject_always`；
- 取消语义：Agent 停止等待时应向 Client 发 `$/cancel_request`；Client 可以用 `cancelled` outcome 结束请求。

MothX 目前只有 v1 的 `toolCall` 顶层字段，v2 客户端会拿不到待审批对象，且缺少必填 `title`。

### 2.6 会话生命周期

| 方法/能力 | v1 | v2 |
| --- | --- | --- |
| `session/new` | `cwd`、`additionalDirectories`、`mcpServers` | 增加 `systemPrompt`；`cwd` 必须绝对路径；`mcpServers` 可选；结果只有 `sessionId`、`configOptions`、`availableCommands` |
| setup 响应 | `configOptions` 可选，命令通过通知下发 | **必须**在 `session/new`/`session/resume` 响应中返回当前 `configOptions` 和 `availableCommands`；响应会替换客户端已持有的列表 |
| `session/load` | 存在 | **删除**；由 `session/resume` + replay 取代 |
| `session/resume` | 恢复会话，可返回 config options | 增加 `replayFrom`（stable 只定义 `{type:"start"}`）；重放结束后必须发一次 `replay_complete`，再发当前 `state_update`，最后返回 |
| `session/close` | 取消并释放 | 必须取消前台工作、停止后台工作和所有子会话；用 `$/cancel_request` 取消待审批/elicitation；有前台工作时先发最终 update 和 `idle stopReason:"cancelled"`；未插入的 prompt 以 `-32800` 结束；未知会话关闭视为成功 |
| `session/delete` | v1 已有能力 | 保留，但仅在 `session.delete` 能力下可用；删除活动会话时先取消其工作，之后对该会话的请求（含 resume）返回 `-32002` |
| `session/list` | `cwd` 过滤 + cursor | 只保留 `cwd` 过滤 + cursor；`SessionInfo` 报告 `additionalDirectories`、`title`、`updatedAt` |
| `session/set_mode` | 存在 | **删除**；模式并入 config option（category = `mode`） |
| `session/set_config_option` | 值可为裸字符串/布尔 | 值改为 `{ type: "id" | "boolean" | other, value: ... }`；option 的键从 `id` 改为 `configId` |
| `mcpServers` | stdio/http/sse | 只保留 stdio/http；stdio `command` 必须绝对路径、`name` 唯一、`args`/`env` 可省略 |

### 2.7 子会话与跨会话消息（v2 标准化）

v1 已有可选的 `subagents` client capability 与 `subagent_update`、`session_message`；v2 把它们纳入基线式的会话模型：

- 父会话收到 `subagent_update`：announce 子会话、标题、描述、能力、工作状态、cwd、additionalDirectories；
- 子会话事件自动送达，不需要单独 resume/subscribe；
- 子会话默认只读，`cancel` 等修改必须由 `SubagentSessionCapabilities` 显式授予；
- `session_message` / `session_message_chunk` 表达父/子会话之间的定向消息（sender/recipient messageId 双向映射）。

MothX 目前用 `_mothx/session_event` 的 `subagent` 事件 + `mothx/subagent/*` 扩展投影，Native 依赖这些扩展；v2 客户端不会理解。

### 2.8 认证

- v1：`authMethods` + `authenticate` / `logout`。
- v2：`authMethods` + `auth/login` / `auth/logout`；AuthMethod 是 `terminal` / `agent` 的类型化联合；Client 通过 `auth.terminal` 能力声明是否能启动交互式终端认证。
- 空 `authMethods` 表示不支持登录；MothX 当前是空数组，这一点在 v2 下仍然合法。

### 2.9 错误码

v2 定义了结构化错误数据：

- `-32022` Unsupported protocol version，data `{requested, supported}`
- `-32002` Resource not found / SessionNotFound，data `{sessionId}`
- `-32800` Request cancelled
- `-32602` Invalid params

MothX 目前版本不匹配用 `-32602`，未知会话大量使用 `-32000`，没有 `-32022`/`-32800` 的 v2 语义。v2 客户端会按错误码和 data 做恢复/提示，不能只靠 message 文本。

### 2.10 扩展与未知变体

- `_meta` 仍是唯一推荐扩展点；v2 明确了 metadata patch 规则。
- 自定义方法/内容/更新以 `_` 前缀保留；非 `_` 前缀的未知值保留给未来 ACP 变体。
- v2 的所有可扩展联合都接受未知变体；接收方应保留原始 payload 以便存储/重放/代理。
- MothX 的 `sessionUpdate: "artifact"` 不属于任何 v1/v2 已知变体，也没有 `_` 前缀；严格客户端可能拒绝。应改为 `_mothx_artifact` 一类的自定义变体，或把 artifact 信息放进标准工具调用的 `_meta`。

## 3. 方法集差异（stable v2）

v2 stable 方法：

- Agent 侧：`initialize`、`auth/login`、`auth/logout`、`session/new`、`session/list`、`session/resume`、`session/close`、`session/delete`、`session/prompt`、`session/set_config_option`、`session/cancel`（通知）、`tool_call/cancel`、`terminal/cancel`
- Client 侧：`session/update`（通知）、`session/request_permission`、`elicitation/create`、`elicitation/complete`（通知）
- 协议侧：`$/cancel_request`（通知）

v2 删除的 v1 方法：

- `session/load`
- `session/set_mode`
- `authenticate`、`logout`（由 `auth/login`、`auth/logout` 取代）
- `fs/read_text_file`、`fs/write_text_file`
- `terminal/create`、`terminal/output`、`terminal/wait_for_exit`、`terminal/kill`、`terminal/release`

v2 unstable 额外方法（不属于本文的 stable 目标，仅记录）：

- `auth/status`、`providers/list|set|disable`
- `session/fork`、`session/archive|unarchive`、`session/status`、`session/options`、`session/set_title`
- `mcp/message`（MCP-over-ACP）
- cursor / prompt suggestions / skills / proxy successor 等

## 4. MothX 现状（v1 only）

### 4.1 ACP Server

- `protocolVersion = 1` 硬编码，`initialize` 只接受 `1`，否则 `-32602`（`internal/acp/acp.go:42`、`:2085`）。
- 返回 `agentCapabilities`、`agentInfo`、v1 形态的 `promptCapabilities/sessionCapabilities/mcpCapabilities`（`:2210` 附近）。
- `session/new` 返回 `sessionId + modes + configOptions`；`session/resume` 不处理 `replayFrom`，不做历史重放，也不发状态快照（`:2596`、`:2822`）。
- `session/load` 仍是主要的历史重放入口（v2 已删除）。
- `session/prompt` 是同步阻塞：整个 Run 结束后才回 `{stopReason}`（`:3770`）；没有 `messageId` 响应、`idempotencyKey`、`state_update`。
- 更新模型是 v1：`tool_call` 创建（`:4769`）、legacy `plan`（`:4834`）、v1 Diff（`path/oldText/newText`）、`current_mode_update`。
- 权限请求是 v1 顶层 `toolCall` 形态（`:910`、`:5807` 附近）。
- Config option 用 v1 的 `id` 字段（`internal/agentruntime/session_options.go:15`），`set_config_option` 接受裸值；v2 的 `configId` + `{type,value}` 不兼容（`:2992`）。
- 模式既走 `modes` / `session/set_mode`，也走 `configOptions[category=mode]`；v2 只保留后者。
- 关闭：`session/close` 会 cancel + shutdown + 级联关闭子会话，但不发 v2 要求的最终 update / `idle stopReason:"cancelled"`（`:3925`）。
- `session/delete` 拒绝删除活动会话（`:4083`）；v2 要求先像 close 一样取消其工作。
- `session/cancel` / `session/close` 只在本地 `DecisionService` 清空待审批/问题状态，不向 Client 发 `$/cancel_request`（`:5618`）；v2 明确要求取消这些反向请求。
- `available_commands_update` 只在 `session/new` / `session/resume` 之后异步发送（`:3244`），没有放进 setup 响应；v2 要求 setup 响应返回完整列表。
- `initialize` 成功后再次调用直接 `-32600`（`:2101`）；v2 允许在首个其他请求前重复 initialize。
- `validRPCID` 把 `id: null` 当作合法请求 ID（`:6505`）；v2 要求带 method 且 id 为 null 时回 `-32600`。
- 未知会话常用 `-32000`；版本错误没有 `-32022`。
- 扩展面：`mothx/*`、`_mothx/session_event`、`mothx.dev` features、`artifact` update；其中 `artifact` 的 update 类型不符合标准变体命名约定（`:2297`），且 config option 的 `category: "provider"` 不是 ACP 保留类别，也不是 `_` 自定义类别。

### 4.2 ACP Client（Router worker）

- `internal/acp/client/protocol.go` 是明确的 v1 客户端：`clientCapabilities` / `clientInfo` / `agentCapabilities` / `agentInfo`（`:21`），`Prompt` 等待 `stopReason`（`:543`）。
- 支持 stdio 与远程 HTTP/WebSocket transport（Runtime 自有）。
- 会话恢复：`session/load` + `session/resume`；v2 没有 `session/load`。
- 初始化只接受 `result.ProtocolVersion == 1`，v2-only Agent 会把 `1` 判为不支持版本，MothX worker 无法接入。

### 4.3 Native / Desktop

- Native 是纯 ACP 客户端，但自身也是 v1：`"protocolVersion": 1`（`native/internal/desktop/app_connection.go:269`），响应类型读 `agentInfo` / `agentCapabilities`（`native/internal/acp/types.go:15`）。
- Native 依赖 MothX 扩展（features、`_mothx/session_event`、`mothx/manage/*`）。Server 若切 v2，必须同步修改 Native，否则内部投影立即断链。

## 5. 差距矩阵

严重度定义：P0 = v2 互通阻塞；P1 = v2 行为不正确/降级；P2 = 可选增强或 unstable。

| # | v2 要求 | MothX 现状 | 严重度 | 需要改动 |
| --- | --- | --- | --- | --- |
| 1 | 版本协商，v2 返回 2，错误 `-32022` | 只接受 1，`-32602` | P0 | ACP 适配器握手 + 版本矩阵 |
| 2 | v2 `capabilities` / `info` 字段与能力形态 | v1 `agentCapabilities` / `agentInfo` | P0 | 按连接版本序列化两套 payload |
| 3 | `session/prompt` 立即返回 `{messageId}` | 整轮结束才返回 `{stopReason}` | P0 | 拆分“接受/插入”和“执行/完成” |
| 4 | `state_update` running/idle(+stopReason)/requires_action/unknown | 无 | P0 | 从 Runtime Run/Decision 生命周期投影，禁止适配器自建状态机 |
| 5 | `idempotencyKey` 持久去重 | Runtime 已有 durable submission（`RuntimeSubmission`/`FindIdempotentRun`，channels/API 在用）；ACP 未接线 | P0 | 复用共享提交存储，scope=`acp` |
| 6 | 工具创建只用 `tool_call_update`；新增 status/chunk/cancel | 使用 v1 `tool_call` | P0（v2 连接） | 事件投影按版本分支 |
| 7 | v2 Diff `changes`/`patch` | `path/oldText/newText` | P1 | Diff 结构转换 |
| 8 | v2 `plan_update`/`plan_removed` + `planId` | legacy `plan` | P1 | 计划投影 |
| 9 | 权限请求 `title` + `subject` | 顶层 `toolCall` | P0 | 请求/持久化记录/回放三处一起改 |
| 10 | config option 用 `configId`，值用 `{type,value}` | `id`、裸值 | P0 | option 编码 + set 解码 + update |
| 11 | mode 只通过 config option | 另有 `modes`/`set_mode` | P1 | v2 连接不发送 `modes`；`set_mode` 仅 v1 |
| 12 | `session/resume` 支持 `replayFrom`、`replay_complete`、状态快照 | 不重放、无状态 | P0 | 复用 EventStore replay + 状态投影 |
| 13 | `session/close` 发最终 update + idle cancelled | 直接 shutdown | P1 | 关闭路径的终态投影与顺序 |
| 14 | `session/load` 删除 | 存在 | 不影响 v2（可保留给 v1） | 按版本暴露 |
| 15 | v2 错误码 `-32002` / `-32800` / `-32022` | `-32000` / `-32602` | P1 | 错误映射（同时不破坏 v1） |
| 16 | v2 `available_commands` 需要 `type` 判别 | 无 `type` | P2 | 命令编码 |
| 17 | v2 `subagent_update` / `session_message` | `_mothx/session_event` + `mothx/subagent/*` | P1（若 v2 客户端要子代理面板） | 标准事件投影，Native 需要能力门控 |
| 18 | `notice` / `compaction_update` | 扩展 session_event | P2 | 标准事件可逐步替换扩展 |
| 19 | `systemPrompt`（append/override） | 无 | P2（需安全评估） | 只支持 append，禁止覆盖安全指令 |
| 20 | MCP 只 stdio/http；stdio command 绝对、name 唯一 | 支持 v1 的 http/sse；连接时已做 name 去重，但协议入口未强制 command 绝对路径 | P2 | v2 连接拒绝 sse，补绝对路径校验 |
| 21 | 后台工作 `state_update.background` | 无统一投影 | P2 | ESM/cron/subagent 状态映射 |
| 22 | v2 unstable：fork/status/archive/providers/MCP-over-ACP | 部分已有 `mothx/*` 扩展 | P2 | 等 unstable 稳定后再对齐 |
| 23 | 远程 transport server | 只有 stdio server；client 有 remote | P2 | 如产品需要远程 Agent 再补 |
| 24 | 自定义 update 使用 `_` 前缀 | `artifact` 无前缀 | P1（扩展卫生） | 改名或迁移到 `_meta` |
| 25 | `session/delete` 删除活动会话时先取消其工作 | 直接拒绝删除活动会话 | P1 | 删除前走 close/取消路径 |
| 26 | `session/cancel`、`session/close` 用 `$/cancel_request` 取消待审批/elicitation | 只在本进程清空 DecisionService，不通知 Client | P1 | 反向请求取消，复用 DecisionService |
| 27 | `session/new` / `session/resume` 响应必须带 `availableCommands` | 只在响应之后发 `available_commands_update` | P1 | 在 setup 响应中返回完整命令列表 |
| 28 | 发送其他请求前允许重复 `initialize` | 第二次 initialize 直接 `-32600` | P2 | 允许“无其他请求前”的重协商 |
| 29 | 请求 ID 不能为 `null`；带 method + id:null 回 `-32600` | `validRPCID` 把 `null` 当合法 ID | P2 | 收紧 JSON-RPC envelope |
| 30 | config option 非 ACP 类别必须 `_` 前缀 | `Category: "provider"` | P2 | 改为 `_provider` 或省略 |

注：v2 要求父会话关闭时停止任意深度的子会话；MothX 的 `sessionCascadeIDs` 已对齐这一点，仍缺的是标准 `subagent_update` 关联和 `$/cancel_request` 顺序。

### 5.1 当前 v1 也有增量缺口

官方 v1 stable schema 本身仍在通过 capability 演进，MothX 的 v1 实现停留在较早的基线。以下不是 v2 迁移的阻塞，但属于 v1 维护项：

- `plan_update` / `plan_removed`（v1 已加入，legacy `plan` 仍在）
- `notice`
- `compaction_update` / `compaction_summary_chunk`
- `subagent_update` / `session_message` / `session_message_chunk`（需 client `subagents` 能力）
- `tool_call_content_chunk`
- auth 能力对象化
- `session/list` 的 cursor 语义、`SessionInfo.additionalDirectories`
- `clientCapabilities.subagents/plan` 能力协商（MothX 目前不看这些能力就发扩展，标准客户端会忽略，但不算严格兼容）

如果只做 v2，而不处理 v1 的这些增量，MothX 仍会在最新 v1 客户端上丢失标准子代理/计划/压缩/提示能力。

## 6. 架构映射与设计约束

以下建议必须遵守仓库的“一核心、一 Runtime、薄适配器”约束。官方迁移指南也明确：两个版本应各自拥有协议层、共享应用逻辑，按连接选择版本；不要做通用的 v1↔v2 结构体转换，因为会丢失生命周期差异和不可表达的状态。这与仓库的薄适配器原则一致。

1. **握手/编码属于适配器，版本决策属于 Runtime。** `initialize` 的字段序列化可以按连接版本分支；但支持哪些能力、当前 mode/model/沙盒/审批策略必须来自 `ResolveSource`/`ResolvePolicy`/`ConfigSnapshot`，不能在 ACP 里另算一套。
2. **Prompt 接受是 Runtime 事实，不是适配器状态。** `ExecutionRuntime.BeginIntentDurable` 已经持久化 run、intent、user entry 和 conversation turn；v2 的 `messageId` 应该取这个持久事实（例如 user entry ID），而不是另生成一个只存在于内存的 ID。
3. **`state_update` 必须是 Run/Decision 生命周期的一次投影。** 建议在 `internal/agentruntime` 增加一个只读 projection（类似现有 `SessionExecutionSnapshot`），输入是 canonical Run 状态、待审批/待问题决策、前台活动与后台工作，输出 running/requires_action/idle(+stopReason)/unknown。ACP、WebUI、TUI 可以各自渲染，但不得各自推导。
4. **完成仍走“一个终态事务”。** `RuntimeOwnsTurnEnd` 下，ACP 只能在 canonical terminal 事件上投影 `idle`，不能在 prompt goroutine 里自行结束或另写 terminal。`Completion` 是下一个提交的准入证明，也适用于 v2 的排队语义。
5. **幂等键必须有唯一持久 owner。** 需要新的 DAO 记录（session-scoped key → messageId → run id），并在 durable begin 内原子写入；跨重启识别。官方建议把 key 与消息同一步写入，甚至用 key 的 UUIDv5 派生 messageId。不能放 `internal/acp` 的内存 map，也不能靠 request fingerprint 猜。保留期跟随消息保留期；会话删除/压缩时一并清理。
6. **`session/resume` 重放复用现有 replay。** MothX 的 EventStore/`Manager` 已能生成完整历史；v2 只需在 `replayFrom=start` 时把 replay 投影为 `session/update`，发一次 `replay_complete`，再发状态快照，最后回响应。不要新增第二套历史读取。
7. **关闭顺序必须与 Runtime 的取消语义一致。** `SessionRuntime.Shutdown` 是唯一协调关闭边界；ACP 负责在关闭前/后投影最终 update 与 idle。v2 明确要求父会话关闭时停止任意深度的子会话，MothX 的 `sessionCascadeIDs` 已对齐；还需补标准 `subagent_update` 关联和 `$/cancel_request`。
8. **子代理/消息应优先使用标准事件。** v2 的 `subagent_update` + `session_message` 与 MothX 已有的 mailbox/child run 概念天然可映射。建议在 v2 连接下发送标准事件，并把 `_mothx/session_event` 保留为 Native 的私有投影；Native 通过协商的能力决定用哪套，而不是让 Server 为 Native 特判。
9. **`systemPrompt` 需要安全边界。** 如果支持，只声明/实现 `append`，并把 client 提供的系统指令当作不可覆盖安全策略的补充；`override` 不应由 MothX 声明，除非 Runtime 有明确的策略隔离。
10. **v2 Preview 不应成为默认。** 建议以连接版本 opt-in：v1 连接保持今天的 wire；v2 连接走 v2 编码。Native 继续 v1，直到 v2 稳定或确有收益。

## 7. 建议路线图

### 阶段 0：契约与测试基座（先做，不改变行为）

- 把官方 `schema/v1/schema.json` 与 `schema/v2/schema.json`（含版本号、来源 URL、发布日期、checksum）作为测试 fixture 入库，仅测试使用，不进入生产依赖。
- 增加一个“wire conformance”测试矩阵：同一 Runtime 场景分别跑 v1 与 v2 编码，断言字段、错误码、事件顺序、终态。
- 用 Go 原生 NDJSON client 做进程级测试；可选的手工 Node SDK harness 只用于互操作抽查，不进入默认 CI。

### 阶段 1：Server 双栈握手与静态 payload

- `initialize` 按请求版本返回 1/2；实现 `-32022` + `{requested, supported}`。
- v2 能力树：`capabilities.session`（含 prompt/mcp/delete/additionalDirectories）、`capabilities.info`。
- v2 的 `session/new`/`list`/`close`/`delete`/`set_config_option` 编码；`configId`、`{type,value}`、`available_commands.type`。
- v2 权限请求 `title` + `subject`，同时保留 DecisionService 的持久记录（payload 按版本标记，避免重连回放出错）。
- v2 Diff/plan/tool update 的版本化编码；`tool_call` 只在 v1 连接发送。
- 错误码映射：v2 用 `-32002`/`-32800`/`-32022`；v1 保持现状。

### 阶段 2：Prompt 生命周期（核心）

- `session/prompt` 在接受并持久化后立即返回 `{messageId}`。
- 从 canonical Run 状态投影 `state_update`：开始（running）、等待审批/问题（requires_action）、恢复（running）、终态（idle + stopReason）。
- 接受后的执行错误投影为 `idle.stopReason=error` + `ErrorStopReason`，不再试图回写已完成的 RPC。
- `idempotencyKey` 持久去重（DAO + migration + durable begin 原子写入）。
- `session/cancel` 与 `session/close` 的终态/`-32800` 顺序。

### 阶段 3：Resume/Replay/子会话

- `session/resume` 支持 `replayFrom=start`、`replay_complete`、状态快照；不支持 cursor 返回 `-32602`。
- v2 连接下投影 `subagent_update`、`session_message(_chunk)`、`compaction_update`、`notice`；Native 继续用扩展或按能力切换。
- 关闭时对子会话的停止与 `$/cancel_request` 顺序用契约测试固化。

### 阶段 4：Client（Router worker）

- 初始化协商：请求 2，接受 2 或回退 1；按版本解码 `capabilities`/`agentCapabilities`。
- v2 Prompt：等待 `state_update.idle` 而不是 `PromptResult.stopReason`；处理 `messageId`、`error` stop reason、`$/cancel_request`。
- v2 权限 `subject` 解码；v2 Diff/plan/tool 事件解码。
- `session/resume` 替代 `session/load`；如果 Agent 是 v2-only，则不能走 load。

### 阶段 5：Native 与扩展收敛

- Native 保持 v1 优先；若要 v2，先让 Server 双栈稳定，再按 capability 逐步启用。
- 把非标准 `sessionUpdate: "artifact"` 改为 `_` 前缀的自定义变体或标准工具调用 `_meta`。
- 管理面继续 `mothx/manage/*`；等 v2 unstable 的 providers/session status 稳定后再考虑对齐，不要现在把 unstable 当契约。

工作量粗估（不含 Native 全量迁移）：

- 阶段 0：S
- 阶段 1：M
- 阶段 2：L（幂等 + 状态投影是主要成本）
- 阶段 3：M
- 阶段 4：L
- 阶段 5：M

## 8. 待确认问题

1. **驱动力**：是否有真实的 v2-only 客户端/Agent（例如某个编辑器或 Router worker）需要在近期互通？如果没有，是否只做调研与契约基座，等 v2 冻结？
2. **是否双栈**：推荐双栈、按 `protocolVersion` opt-in。是否接受为了 v2 在 `internal/acp` 中保留版本分支（同时用测试确保两套 wire 不漂移）？
3. **`messageId` 身份**：用 canonical user entry ID，还是保留现有 `acp_<session>_<prompt>_user`？前者更稳，后者需要持久化映射。
4. **幂等键保留期**：跟随消息保留期还是固定 TTL？跨重启识别要求持久化，清理策略必须与 session 删除/压缩一致。
5. **`systemPrompt`**：只支持 `append` 是否足够？`override` 会触碰安全边界，是否永久不声明？
6. **子会话标准事件**：是否把 `_mothx/session_event` 的子代理/压缩事件迁移到 `subagent_update`/`compaction_update`，让 Native 也改为标准投影？
7. **后台工作**：ESM、cron、detached subagent 是否需要进入 `state_update.background`？如果不需要，可以省略该字段（规范允许“不报告”，但不能把空数组当成“没在跑”）。
8. **活动会话删除**：v2 要求 `session/delete` 先取消活动会话而不是拒绝；MothX 当前明确拒绝，是否改变产品语义？
9. **远程 transport**：MothX 作为 v2 Server 是否需要 HTTP/WebSocket transport？目前只有 stdio；client 侧已有远程实现。
10. **v1 增量**：是否顺手补齐 v1 的 `plan_update`/`notice`/`compaction_update`/`subagents`，还是只做 v2 分支？

## 9. 结论

- **现状**：MothX ACP 是一套完整、经过大量测试的 v1 实现，扩展面丰富；但与 v2 在握手、prompt 生命周期、工具/计划/Diff、权限、配置键、会话恢复和错误码上均不兼容。v2-only 对端今天无法互通。
- **v2 的实质**：把“一次 prompt 一个阻塞响应”改成“接受消息 + 状态机 + 事件流”，并把执行资源（文件、终端、子会话）收归 Agent 所有。它更接近 MothX 现有 Runtime 的真实形态，但要求 Runtime 暴露“已插入/执行中/等待决策/完成”的统一投影。
- **建议**：不要默认切 v2。官方迁移指南本身也推荐**双栈**（按连接协商版本，保留 v1），因此建议先做契约 fixture 和双栈握手；按“静态 payload → prompt 生命周期 → resume/replay → client → Native”的顺序推进。最大的设计风险是幂等键和状态投影，必须落在 `internal/agentruntime`/DAO，而不是 ACP 适配器。
- **官方明确要求**：只要声明 `capabilities.session`，就必须实现 `session/new`、`session/list`、`session/resume`、`session/close`、`session/prompt`、`session/cancel`、`session/update` 这组 baseline，并支持 `idempotencyKey`。这不是可选增强。
- **当前最值得先做的两件事**：① 用官方 v2 schema 建立 conformance 测试基座；② 把 v2 的 `state_update` 需求映射到现有 `ExecutionRuntime`/`DecisionService`，先产出 Runtime-owned projection 设计，再动 `internal/acp` 的 wire。

## 附录 A：v2 stable 关键结构速查

- `InitializeRequest`: `protocolVersion`, `info`, `capabilities`, `_meta`
- `InitializeResponse`: `protocolVersion`, `info`, `capabilities`, `authMethods`, `_meta`
- `AgentCapabilities`: `session` (`prompt`, `mcp`, `delete`, `additionalDirectories`, `systemPrompt`), `auth`, `_meta`
- `ClientCapabilities`: `auth` (`terminal`), `elicitation` (`form`, `url`), `_meta`
- `PromptRequest`: `sessionId`, `prompt` (min 1), `idempotencyKey`, `_meta`
- `PromptResponse`: `messageId`, `_meta`
- `StateUpdate`: `state` ∈ `running|idle|requires_action|unknown`, 可带 `background`；idle 可带 `stopReason`
- `ToolCallUpdate`: `toolCallId` + patch 字段（`name/title/kind/status/content/locations/rawInput/rawOutput/capabilities`）
- `ToolCallContent`: `content` | `diff` (`changes`+`patch`) | `terminal` | `session` | other
- `RequestPermissionRequest`: `sessionId`, `title`, `description?`, `subject?` (`tool_call`/`command`), `options` (min 1)
- `ResumeSessionRequest`: `sessionId`, `cwd`, `additionalDirectories?`, `mcpServers?`, `replayFrom?` (start), `systemPrompt?`
- `ResumeSessionResponse`: `configOptions?`, `availableCommands?`
- `CloseSessionRequest`: `sessionId`；关闭前发最终 updates + idle `cancelled`
- `SetSessionConfigOptionRequest`: `sessionId`, `configId`, `{type,value}`
- `McpServer`: `stdio` (`name`, `command` 绝对路径, `args?`, `env?`) | `http` (`name`, `url`, `headers?`)
- 错误：`-32022` 版本、`-32002` 会话不存在、`-32800` 取消、`-32602` 参数

## 附录 B：本次资料的具体版本

- 官方仓库镜像：`gitcode.com/gh_mirrors/ag/agent-client-protocol`，HEAD `69b215b`（2026-12-04）；文档路径 `docs/get-started/introduction.mdx`、`docs/protocol/v2/*`
- SDK 包：`@agentclientprotocol/sdk@2.12.1`
- 发布/更新时间：2026-12-03（npm registry metadata）
- `PROTOCOL_VERSION`：v1 目录 = 1；v2 目录 = 2
- schema 文件：
  - `schema/v1/schema.json`（约 302 KB）
  - `schema/v2/schema.json`（约 404 KB）
- 重要提示：v2 仍在 Preview，官方 README 明确说明 wire/SDK API 可能发生不兼容变化；不要把 v2 字段直接混入 v1 连接或默认路径。

## 10. 实施进展（2026-12-05）

本次已按建议完成阶段 0、Runtime 投影，并落地了 v2 双栈服务端的核心路径：

**已完成**

- **契约基座**：官方 `schema/v1/schema.json` 与 `schema/v2/schema.json` 作为只读测试 fixture 入库（`internal/acp/testdata/schema/`，含来源与校验和 README），并新增 stdlib-only 的 schema 结构检查器与 v1/v2 wire 一致性测试（`internal/acp/schema_conform_test.go`）。
- **Runtime 前台状态投影**：`internal/agentruntime/foreground_state.go` 提供唯一的 `ProjectForegroundState`（`running`/`requires_action`/`idle`/`unknown`）与 `ForegroundStopReasonForRunStatus`，不确定状态永不投影为 idle。
- **ACP v2 双栈服务端**（`internal/acp/acp_v2.go` + `acp.go` 接线）：
  - `initialize` 版本协商（v1/v2 同端点，`-32022` + `{requested, supported}`，允许首个其他请求前重复 initialize）；
  - v2 `capabilities`/`info` 握手与 v2 会话建立响应（`configId` 配置项、`type` 命令、`availableCommands` 进 setup 响应）；
  - v2 prompt 生命周期：插入后返回 `{messageId}`（canonical user entry ID），`running`/`requires_action`/`idle(+stopReason/error)` 状态投影；
  - `idempotencyKey` 复用共享 durable submission（scope `acp`），重试返回原始 `messageId`；
  - 事件按连接翻译：`tool_call`→`tool_call_update`、`plan`→`plan_update(planId)`、结构化 diff `changes`、`configId`/`groupId` 类别清洗（`provider`→`_provider`）、artifact→`_mothx_artifact`、`current_mode_update` 在 v2 上丢弃；
  - `session/resume` 支持 `replayFrom: {"type":"start"}`（重放 + `replay_complete` + 当前状态快照），不支持的 cursor 返回 `-32602`；
  - `session/cancel`/`session/close` 对待决审批/elicitation 发 `$/cancel_request`，关闭时补 `idle(cancelled)`；
  - **工具内容流**：`tool_call_content_chunk` 追加式流式（部分结果与最终内容分块），最终 `tool_call_update` 不带 `content` 以免覆盖已流式内容；
  - **终端投影**：execute 类工具（bash）映射为 Agent 自有 display terminal（`terminal_update` 命令/cwd/输出快照 + `terminal_output_chunk` 字节 + `exitStatus`），并通过 `ToolCallContent.terminal` 引用；
  - **标准子代理事件**：`subagent_update` 在父会话 announce 子代理（title/description/capabilities）并镜像其 `state`（running/idle+stopReason）；
  - **held prompt `-32800`**：`session/cancel`、`session/close`、`$/cancel_request` 丢弃尚未插入的 prompt，v2 回 `-32800`（close 在入队 lane 前同步丢弃，避免 lane 串行化让 held prompt 跑完）；
  - **错误码对齐**：v2 会话不存在返回 `-32002` + `data.sessionId`（v1 保持 `-32000`）；`method` + `id: null` 的消息按 JSON-RPC 规则回 `-32600` 且 `id: null`，不当作 notification；
  - **replay 用户消息 ID 一致**：v2 重放保留用户消息时复用 `session/prompt` 返回的 canonical user entry ID（`RunUserEntryID`），满足 v2「retained user message 必须复用 prompt 返回 ID」；
  - **子代理按 child sessionId 路由**：v2 连接下子代理的标准内容事件（文本/思考/工具/计划）投递到其 `subagent_update` announce 的 child sessionId，带独立的子代理 turn 分段 message ID；v1 保持父会话单流不变；
  - **`state_update.background`**：每个 v2 状态快照携带 `background` 列表。异步 bash job（`registry.JobManager()`）投影为 Agent 自有 terminal（`{type:"terminal", terminalId}`，running 时 `terminal_update` announce、完成时先报 `exitStatus` 再移出）；子代理（`{type:"subagent", sessionId}`）仅在前台 idle 时作为后台工作列出。
  - **错误码边角对齐**：`session/resume`、`mothx/session/history` 等会话不存在场景也返回 v2 `-32002` + `data.sessionId`。
  - **ESM 合成 tool-call**：未完成的监督目标（ESM objective）在前台 idle 时作为合成 `background.tool_call`（`esm_<ESMID>`，可运行→`pending`、暂停/受阻→`paused`），先 `tool_call_update` announce 再列入；运行中的续跑仍属前台。
  - **`-32601` 显式能力门控**：能力门控方法（如 `session/delete` 需 `session.delete`）在未 advertise 对应能力时回 `-32601`，与 initialize 声明的能力一致（`advertisedV2Caps`/`requireV2Capability`）。

**测试**

- `go test ./internal/acp ./internal/agentruntime ./internal/architecture` 全部通过。
- 新增 `internal/acp/acp_v2_test.go`（握手协商、版本错误、翻译器、状态更新、权限 subject 形状）与 `internal/agentruntime/foreground_state_test.go`。

**尚未完成（后续迭代）**

1. ACP worker 客户端（`internal/acp/client`）v2 支持：初始化协商、`state_update` 驱动的完成判定（Router 对接 v2-only Agent 需要）。
2. Native 迁移到 v2（当前保持 v1，行为不变）。
3. `-32601` 能力门控扩展到更多方法（`tool_call/cancel`/`terminal/cancel` 等；当前未 advertise cancel，故客户端不应调用，未知方法默认已回 `-32601`）。
