# Serve Mode

`mothx serve` is the only server entry point. It starts the unified runtime for:

- OpenAI-compatible `/v1/chat/completions` API
- Durable OpenAI Responses background-run management for providers configured with `api: "openai-responses"` and `responses.background: true`
- Web UI management panel (chat interface, session management, settings editor)
- WeChat, Feishu, QQ and WebSocket messaging channels
- Cron scheduled tasks, Memory persistent memory, Hooks
- Stats usage statistics dashboard
- Multi-Agent sub-agent support

```bash
# Start Serve (default 127.0.0.1:7872)
mothx serve

# Specify port and work directory
mothx serve --port 8080 --work-dir /path/to/project

# Bind to external interface (allow access from other machines)
mothx serve --port 0.0.0.0:8080 --work-dir /path/to/project

# Disable auth and bind to all interfaces for a trusted network
mothx serve --unsafe --work-dir /path/to/project

# Initialize configuration files
mothx serve init-config global   # generates ~/.mothx/serve.json
mothx serve init-config project  # generates .mothx/serve.json
`--unsafe` is an explicit high-risk mode: it disables authentication and changes the current process to listen on all interfaces. Do not use it on an untrusted network; prefer loopback plus Bearer-token authentication.

`/v1/chat/completions` accepts standard OpenAI Chat Completions fields and returns standard JSON/SSE data frames. VibeCoding-specific `x_*` request and response fields are not supported. WebUI session selection, runtime capabilities, skills, approvals, and run events use the structured `/api/...` endpoints and WebSocket streams instead.

## Configuration

Configuration lives in `serve.json`:

- Global: `~/.mothx/serve.json`
- Project: `.mothx/serve.json`
- Custom path: `mothx serve --config /path/to/serve.json`

The project config overlays the global config.

### Core Configuration Fields

```json
{
  "listen": "127.0.0.1:7872",
  "auth": {
    "enabled": true,
    "tokens": ["your-secret-token"]
  },
  "defaultWorkDir": "/path/to/project",
  "features": {
    "multiAgent": true
  },
  "workflows": true,
  "cors": { "enabled": false },
  "artifact": false,
  "sandbox": {
    "enabled": false
  },
  "channels": {
    "artifact": false,
    "wechat": { "enabled": false },
    "feishu": { "enabled": false }
  },
  "webUI": {
    "enabled": true
  },
  "cron": {
    "enabled": true
  },
  "memory": {
    "path": ".mothx/memory.md"
  },
  "allowedWorkDirs": ["/path/to/project"],
  "mode": "agent"
}
```

Artifact publishing is disabled by default. Top-level `artifact` controls WebUI/API sessions; `channels.artifact` independently controls WeChat, Feishu and QQ sessions.

### Configuration Hot-Reload

After saving settings via the Web UI, Serve automatically hot-reloads provider/model configuration without requiring a restart.

- Restart Serve after changing the listen address, concurrency limit, session pool limits or CORS in the Web UI. Edit WeChat and Feishu connections on the Channels page.
- Native saves the global `serve.json` through ACP for the next Serve startup. This does not change the desktop runtime. Project settings and command-line flags can still override global values.
- Cron checks for jobs every 30 seconds by default. The background polling limit (`agent.backgroundRunMaxSeconds`) is separate from channel inactivity and run duration limits.

Older files can still use `api.enableWorkflows`, `api.cors` and `api.logLevel`. Saving writes the top-level fields `workflows`, `cors` and `logLevel`.

## Network Access

To allow access from other machines, bind Serve to an external interface with `--port 0.0.0.0:8080` or set `"listen": "0.0.0.0:8080"` in `serve.json`. Enable Bearer token auth before exposing Serve beyond loopback. For trusted local networks only, `--unsafe` disables auth and binds loopback/default listens to `0.0.0.0` for the current process.

When `auth.enabled` is true, the Web UI displays a login page. Enter any value from `auth.tokens` as its password. A successful login stores an HttpOnly, SameSite-Strict browser cookie; API clients can continue using `Authorization: Bearer <token>` unchanged.

## Security

Security is controlled by three independent layers:

1. **Authentication**: `auth.enabled` and `auth.tokens` control access to Serve.
2. **Working directories**: `allowedWorkDirs` restricts selection to listed directories and their descendants. An empty list (`[]`) disables browsing and overrides. Omit the field to apply no restriction at this layer.
3. **Sandbox isolation**: follows the execution mode by default. To require isolation across modes, set `sandbox.enabled` to `true` and `sandbox.level` to `standard`.

## Web UI

Access `http://127.0.0.1:7872` to open the Web UI. When authentication is enabled, first sign in with an `auth.tokens` token. The Web UI provides:

- **Chat Interface**: Chat uses WebSocket with SSE fallback. It batches adjacent text and reasoning updates in 50 ms windows and resumes from saved event positions after a disconnect. Expand an activity summary to read the reasoning shared by the model and inspect tool calls in order. The final reply is marked when the server confirms the completed run and its saved answer. Chat also supports plan cards and a compact composer config panel that merges the current model with `plan`/`agent`/`yolo`/`os` and Work/Code display modes. Submissions preserve persisted conversation history; optional images, session tool toggles, skills, and explicit mode can be sent with a run. Runtime mode and capability changes apply immediately from the server's authoritative response, while session-list refreshes remain best-effort. The composer reflects server-side queued/running states after reconnect.
- **Dynamic Workbench**: `/chat` supports session tabs, up to four split panes, menu/drag splitting, persisted layout, and a single-pane mobile projection. Every pane owns its composer, model selection, draft, approvals, and trajectory view. Panes render the canonical `sessionRunStates` projection directly, and an all-tabs overflow menu keeps every open session reachable. The workbench toolbar also opens a read-only Plan dock that projects the focused session's latest `plan` message without adding storage, a tool, or a backend endpoint. The legacy single-session fallback and its setting/query switch have been removed; events are always consumed by the same `session-stream` dispatcher.
- **Interactive Terminal**: when `/api/status` reports `features.terminal`, the workbench toolbar can open an interactive PTY for the focused session's cwd (xterm.js over WebSocket). The terminal is a local shell with the serve process user's privileges, is not protected by the sandbox, and inherits the full serve process environment; it creates no Run, writes no transcript, and takes no Runtime lease. It is available on a loopback listener, or on a non-loopback listener when auth is enabled with a token; an unauthenticated non-loopback listener returns `terminal_unsafe`. Because `--unsafe` binds all interfaces while disabling auth, it also disables the terminal: use a loopback listener (the `make ui-dev` backend now binds `127.0.0.1:7872` without `--unsafe`) or configure auth with a token when you need the terminal during development.
- **Git Changes Panel**: the workbench toolbar can open a resizable right-side Changes dock for the focused tab — a session tab resolves its persisted cwd, a draft tab uses its chosen directory. It projects branch, Staged / Unstaged / Untracked sections with per-file `+/-` stats, and a per-file unified diff through the read-only `GET /api/git/changes` and `GET /api/git/diff` endpoints (`sessionId` or `path`). The panel shells out to `git status`/`git diff` only: it creates no Run, never stages, commits, or mutates the repository, and re-reads automatically when a run reaches its terminal state.
- **Files Panel + Preview**: the workbench toolbar can open a resizable Files rail over the same focused-tab target. The tree lazy-loads one directory at a time via `GET /api/files/list` (relative paths only, traversal/symlink-escape rejected, 2000-entry cap), shows git change badges and ancestor-dir marks from `/api/git/changes`, remembers expansion per root in localStorage, and opens an in-panel text preview via `GET /api/files/content` (2 MiB cap, binary/invalid-UTF-8 detection, line numbers). Each row's "open with" menu is gated by `GET /api/files/openers` and posts allowlisted argv to `POST /api/files/open`: reveal in the system file manager (Finder `open -R` / Explorer `/select,` / `xdg-open`), open a new system terminal in the directory (`Terminal.app`, Windows Terminal, or a detected Linux emulator), or open VS Code/VSCodium/Cursor when their binaries or apps exist. "Open in web terminal" instead routes the browsed subdirectory into the existing terminal dock through the optional `cwd` field of `POST /api/terminals`, which must resolve inside the session cwd. **External launches share the terminal's transport gate** (`EffectiveTerminalEnabled`): available on a loopback listener, on non-loopback only with auth plus a real token, and disabled together with the terminal under `--unsafe`; the menu states why launches are unavailable when gated. All file listing, preview, and external-launch actions are read-only projections outside the Runtime: they create no Run, take no lease, and launchers never go through a shell string. Layering: `internal/workspacefiles` owns the only read-only listing/reading and path containment, `internal/workspaceopen` owns the only launcher table plus the `RootResolver`/`OpenerPolicy` contracts, and serve is a thin projection; ACP reuses the same two packages rather than duplicating logic (see migration debt #5 in the unification proposal).
- **Approval Center**: Review pending requests and approval history. Approve or deny once, or remember a command or path only when the request offers that option. Taking over stops AI review and keeps the original request and deadline. It does not approve the operation.
  - When several clients connect to the same Serve session, only the first successfully committed answer takes effect. Duplicate or late answers return HTTP `409`, even if they agree. Refresh the session to check the outcome rather than resubmitting the command.
  - On reconnect, use `pendingApprovals` for the active run. The `sessionId`, `runId` and `approvalId` in approval events and replies identify the same request. An `approval_request` after takeover updates that request; it is not a new grant.
- **Session Management**: Pagination, keyboard shortcuts, historical sessions, runtime snapshots, capability toggles, and reconnect-safe approval state. Historical sessions are sorted by last-used time with the most recently replied-to session at the top; the session-management page shows each session's last reply time. Active runs remain protected after a page refresh until they reach a terminal state. `GET /api/sessions` is bounded: without `limit` it returns the first 100 sessions plus `total`, `limit`, `offset`, and `hasMore`, and `scope=active`/`/api/sessions/active` project only the in-memory session pool instead of loading all history.
- **Responses Background Runs**: When an `openai-responses` provider enables `responses.background`, Serve submits supported requests as remote background tasks, persists their response lineage and archived output, polls them through completion, resumes recoverable runs after restart, and executes local function/custom-tool calls. The authenticated run API supports `GET /api/responses/runs/{localRunID}?session_id={sessionID}` plus `cancel`, `reconnect`, `abandon`, and `recover` actions; see [Configuration](configuration.md#responses-field).
- **Settings Editor**: Provider/Model configuration, Defaults, Web Search, MCP, Context Files, Compaction, Sandbox, Retry, Approval, Provider Config. Provider, app, and Serve configuration changes refresh related status and tool availability without restarting the server. MCP settings edit the global `mcp.json`; the chat toolbar exposes project-level MCP configuration for the active session.
- **DeepSeek Web Search fallback**: when enabled, the shared Runtime registers a local `web_search` tool backed by DeepSeek's official Search API or Tencent Yuanbao SearchPro (selectable with `webSearch.backend`) for providers without native hosted search. The DeepSeek backend also registers `web_fetch`. OpenAI Responses keeps its provider-native hosted web search, and Anthropic Messages uses its provider-native hosted search while `webSearch` is enabled; both take precedence over the local `web_search` function.
- **Channel Management**: WeChat QR login and Feishu configuration
- **WebSocket streams**: `/ws/runs` and `/ws/logs` are Serve event streams used by the Web UI; they are not a separate messaging channel
- **Settings**: Memory, WorkDir, Logs, SkillHub, environment, and MCP management are available in addition to provider and agent settings
- **Serve Config**: Features, API, Cron, Memory, Security, Agent, Hooks, Channels, Lobster Mode

### Resuming remote polling after a Serve restart

If the latest Responses background request from the Web UI is still `queued` or `in_progress`, Serve can resume polling that request after taking ownership of the original Run. Automatic recovery and manual `reconnect` both check the session, working directory, execution mode, model, configured provider name, API endpoint, and remote request ID. Serve does not resume a task if the configuration no longer matches or cancellation was requested.

For the first request, no local tool may have run. After tool results have been submitted, Serve must match each round’s completed tool records to the new request ID returned by the provider when it accepted those results. Local results or older continuation records alone are not sufficient. For manual `reconnect`, use the latest request’s `localRunID`, not the first one. If confirmation is missing, check with the provider before submitting anything again.

Recovery polls for results without submitting the request again. A text reply goes into the original conversation turn. If the remote task expires, the response ID changes, or the reply requires a local tool, the original Run fails without resending the prompt, executing a command, or reusing an approval. Check the task state before deciding whether to start a new request.

### Handling unconfirmed tool calls after a Serve restart

If Serve crashes during a local tool call, a `completed` remote Responses request does not prove the tool finished. When Runtime takes over and closes the Run, it marks the Run’s outstanding tool calls as `interrupted`. It does not automatically reconnect or resend commands with uncertain side effects. A normal Run retry without confirmation returns HTTP 409 (`retry_confirmation_required`).

1. Find the `toolCallId` in the `tool_progress` event. Check the target files, processes, or external service first. An `interrupted` call may already have made changes or may still be running.
2. If no further action is needed, use `abandon` to retire the outstanding calls. This does not undo any changes.
3. To continue, wait until both the local Run and remote request are terminal, then send `{"confirm":true,"toolCallIds":["call-id"]}` to `POST /api/responses/runs/{localRunID}/recover?session_id={sessionID}`. Use the Responses record’s `localRunID`, not the parent Run ID. WebUI crash recovery requires the original provider and model to remain available.

Confirmation starts a new Run that asks the agent to check the target before repeating any operation. Confirming the same set of calls again returns the same new Run. It does not restart the old Run or carry over its approvals. Exactly-once execution of external operations is not guaranteed.

### Terminal configuration

The optional `terminal` section of `serve.json` controls the interactive terminal; omitting it keeps the automatic policy (loopback enabled; non-loopback enabled only with configured auth tokens):

```json
{
  "terminal": {
    "enabled": null,
    "shell": "",
    "maxSessions": 8,
    "maxPerSession": 2,
    "scrollbackBytes": 1048576,
    "maxOutputBytesPerSec": 1048576,
    "allowedOrigins": []
  }
}
```

An empty `allowedOrigins` means strict same-origin; reverse proxies or custom front ends must list their origin explicitly. The terminal status bar continuously shows that the shell is outside the sandbox and inherits the serve process user/environment, warns that it shares the focused session's cwd with a possibly running Agent (with a stronger notice when the canonical execution snapshot is local or in another process), surfaces the placeholder-auth-token warning reported by `/api/status`, and reports server-side output backpressure instead of treating it as a disconnect. A page reload reattaches the detached shell recorded for that tab instead of leaking it and creating a second terminal; once the shell exits or the id is lost, Reconnect creates a fresh terminal. Browser cookie sessions receive no `terminalToken` in the create response; only auth-disabled or Bearer-authenticated clients get one for non-browser WebSocket attach. Serve logs terminal lifecycle metadata only (`terminal_created`/`terminal_exited`/`terminal_killed` with id, session, cwd, and exit code), never input or output. Disabling the terminal closes existing shells and rejects new WebSocket attaches. On Linux the shell carries `Pdeathsig`, so it is terminated if the serve process dies; on Windows the backend uses ConPTY (Windows 10 1809+ or Windows 11) and older systems report `terminal_unsupported`. The terminal shares the serve auth token: holding the token is equivalent to owning that user's shell. That is the access boundary, not a UI toggle; use a separate OS user or container when stronger isolation is required instead of trimming terminal environment variables or relying on the sandbox.

### Screenshots

**Chat Interface** — SSE streaming, tool call/result rendering, plan cards, and merged model/mode config:

![Web UI Chat](assets/image/webui-chat.webp)

**Session Management** — paginated history, runtime snapshots, capability toggles:

![Web UI Sessions](assets/image/webui-sessions.webp)

**Settings Editor** — Provider/Model, Defaults, Web Search, Compaction, Sandbox, Approval:

![Web UI Settings](assets/image/webui-settings.webp)

**Skills** — browse and load project/global skills:

![Web UI Skills](assets/image/webui-skills.webp)

**Cron** — scheduled task management:

![Web UI Cron](assets/image/webui-cron.webp)

The list shows user-authored tasks only. One Runtime-owned maintenance job (`mothx-maintenance:artifact-storage`, daily) runs in the same scheduler to reclaim unreferenced attachment storage; it is hidden from this view and from name lookup, and is re-created whenever the scheduler starts. See [`mothx pure`](cli-reference.md#pure---archive-the-sessions-database).


## Messaging Channels

### WeChat

- QR code login support (scan-to-authenticate)
- Login status polling with error handling
- API endpoint: `/api/channels/wechat/login`

### Feishu

- Supports appId/appSecret/workspace/allowedUsers configuration
- Automatic message routing and session persistence

### QQ Bot

QQ supports private conversations and group messages that @mention the bot. Each conversation has its own persisted session. Incoming images, files, audio and video use shared attachment intake. Generated images, files and video can be delivered when `channels.artifact` is enabled, with a 20 MiB upload limit per file.

Create a bot on the QQ Open Platform, then enter its AppID and AppSecret in Native under Settings → Channels → QQ, or merge the following section into `serve.json`. Keep the credential values in the private configuration file.

```json
{
  "channels": {
    "qq": {
      "enabled": true,
      "appId": "YOUR_APP_ID",
      "appSecret": "YOUR_APP_SECRET",
      "workDir": "/path/to/workspace"
    }
  }
}
```

Run `mothx serve` to receive messages. Native also offers QR connection using the official connector protocol. The management endpoint `/api/channels/qq/login` supports POST to begin, GET to read the scan state and QR image, and DELETE to cancel. A completed scan saves credentials on the host and enables QQ. Gateway reconnection and durable reply delivery reuse the channel runtime. QQ-bound sessions use `yolo`, with the configured sandbox and channel command guards.

QQ's reply permissions, quotas and reply windows apply to delivery. The bot needs the corresponding private-chat or group permissions. [QQ Bot official guide](https://bot.q.qq.com/wiki/agent-qqbot/)

### WebSocket event streams

The Web UI uses authenticated `/ws/runs` and `/ws/logs` streams for run events and logs. These endpoints are not configured as a standalone messaging channel.

## Stats Dashboard

The Serve Web UI exposes usage statistics at `/stats` (for example, `http://127.0.0.1:7872/stats`). The standalone `mothx stats` command is separate and defaults to `127.0.0.1:7878`.

![Web UI Stats](assets/image/webui-stats.webp)

## CLI Flags

| Flag | Description | Default |
|------|-------------|--------|
| `--port` | Listen address (host:port) | `127.0.0.1:7872` |
| `--work-dir` | Working directory | Current directory |
| `--config` | Configuration file path | `~/.mothx/serve.json` or `.mothx/serve.json` |
| `--web-ui-dir` | Web UI static assets directory | Built-in path |
| `--unsafe` | Disable auth and bind Serve to all interfaces | Disabled |
| `--debug` | Enable pprof profiling server | Disabled |
