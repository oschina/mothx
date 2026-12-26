# Tool System Reference Guide

MothX provides a powerful and extensible set of built-in tools for file operations, codebase exploration, shell execution, multi-agent coordination, and workspace interaction.

---

## 1. Tool Execution Safety and Sandboxing

Before exploring individual tools, it is crucial to understand the three run modes under which MothX can execute tools:

| Run Mode | Tool Modification Privileges | Network Access | Typical Use |
|----------|------------------------------|----------------|-------------|
| **plan** | Read-only; writes and modifications are denied | Usually disabled | Analysis and planning |
| **agent** (default) | Workspace reads and writes with approval for risky operations | Host network | Daily development |
| **yolo** | Skips routine approval and retains hard restrictions | Host network | Explicitly authorized automation |
| **os** | Bash only with YOLO approval rules | Host network | Shell-only automation |

### Sandbox Mechanics (`bwrap`)
Agent mode uses the standard sandbox for Bash even when `sandbox.enabled` is unset.
* **Allowed Paths**: The sandbox mounts system folders (`/usr`, `/lib`, `/bin`, etc.) as read-only, and mounts the active workspace directory as read-write (`standard`) or read-only (`strict`).
* **Denied Paths**: Sensitive directories (like `~/.ssh`, `/etc/shadow`, etc.) are completely hidden or blocked.
* **Network access** remains available. Downloading public files and sending workspace data to a third party have different approval requirements.


## 1a. Parallel Tool Execution

When an agent turn returns multiple local function or custom tool calls, MothX can execute them concurrently using a bounded worker pool. This is controlled by the `toolExecution` setting in `settings.json`:

| Setting | Type | Default | Description |
|---------|------|---------|-------------|
| `mode` | string | `"parallel"` | `"parallel"` uses bounded local workers; `"sequential"` executes returned calls one at a time locally (provider-side parallel output is unaffected) |
| `maxConcurrency` | int | `10` | Maximum concurrent tool calls per agent turn (set to `1` for serial execution) |

Calls report their start in the order the model emitted them, so a later call's start is never visible before an earlier call's. This ordering never blocks execution: calls still run concurrently, each waits for its own approvals and durable execution record independently, and they may finish in any order — tool completion events may therefore stream out of order, while provider continuation messages are restored in the original call order. The setting is shared by TUI, WebUI, Serve, channels, ACP, and sub-agents built through the common runtime. `sequential` only changes local execution after a response arrives; a provider may still return multiple tool calls in one response. It does not control concurrency inside provider-hosted tools configured directly in provider settings (for example Responses Code Interpreter); those calls remain under the provider's own orchestration.


---

## 2. Comprehensive Tool Directory

| Tool | Category | Action | Execution Security | Availability |
|------|----------|--------|-------------------|--------------|
| [`read`](#read---file-reading) | File System | Read text, images and authorized audio or video | Read-only access allowed | Media options only in eligible Agent and Yolo sessions |
| [`write`](#write---file-writing) | File System | Create or overwrite files | Requires Standard/Yolo | CLI, ACP, Serve, Channels |
| [`edit`](#edit---precise-file-modification) | File System | Atomic text replacements | Requires Standard/Yolo | CLI, ACP, Serve, Channels |
| [`insert`](#insert---structural-file-insertion) | File System | Insert content at a structural file position | Requires Standard/Yolo | CLI, ACP, Serve, Channels |
| [`publish_artifact`](#publish_artifact---generated-artifact-publishing) | Artifact | Copy a completed file into Runtime-owned attachment storage | Read workdir + private attachment write | Artifact-enabled sessions |
| [`ls`](#ls---directory-listing) | Exploration | List directory contents | Read-only access allowed | All modes |
| [`find`](#find---file-search) | Exploration | Search for files by pattern | Read-only access allowed | All modes |
| [`grep`](#grep---text-content-search) | Exploration | Regex search within files | Read-only access allowed | All modes |
| [`web_search`](#web-search---deepseek-or-yuanbao-web-search) | Web | Search the live web via DeepSeek Search or Tencent Yuanbao SearchPro | Read-only network access | Providers without native hosted search (OpenAI Responses and Anthropic Messages use provider-native search) |
| [`web_fetch`](#web-fetch---deepseek-web-fetch) | Web | Fetch one page as Markdown via the DeepSeek Fetch API | Read-only network access | Enabled by `webSearch` |
| [`browser`](#browser---browser-automation) | Web | Control a Chromium-family browser through vibe-browser | Network + local process control | Enabled by `--browser` / browser capability |
| [`image_generation`](#image_generation---image-generation) | Media | Generate images from a text prompt | Provider request | Enabled by `imageGeneration.enabled` |
| [`bash`](#bash---command-execution) | Execution | Run shell commands (supports sync & async) | Subject to Sandbox Level | CLI, ACP, Serve, Channels |
| [`jobs`](#jobs---background-job-management) | Execution | Inspect jobs or clear finished records | Visible jobs only | Agent, Yolo |
| [`write_stdin`](#write_stdin---write-to-job-stdin) | Execution | Write text or close the input pipe | One approval per call | Local Linux standard sandbox, Agent |
| [`kill`](#kill---stop-background-job) | Execution | Stop a running background job | Requires Standard/Yolo | CLI, ACP, Serve, Channels |
| [`plan`](#plan---task-planning) | Session | Update a visible progress/task plan | Read-only access allowed | All modes |
| [`question`](#question---user-clarification) | Session | Prompt user for multiple-choice input | Plan & Agent mode | TUI & ACP |
| [`memory`](#memory---persistent-memory) | Workflow | Read/write to persistent `memory.md` | Session-scoped read/write | Serve Mode |
| [`cron`](#cron---scheduled-background-tasks) | Workflow | Schedule background tasks via sub-agents | Session-scoped scheduling | Channels & Multi-Agent |
| [`subagent_spawn`](#subagent_---delegated-work) | Multi-Agent | Spawn isolated sub-agents | Sub-agent scoped limits | Multi-Agent Mode |
| [`subagent_status`](#subagent_---delegated-work) | Multi-Agent | Query sub-agent status | Read-only | Multi-Agent Mode |
| [`subagent_send`](#subagent_---delegated-work) | Multi-Agent | Send commands to sub-agents | Send message | Multi-Agent Mode |
| [`subagent_wait`](#subagent_---delegated-work) | Multi-Agent | Wait for member activity when the critical path is blocked | Bounded wait (2.5s-120s) | Multi-Agent Mode |
| [`subagent_answer`](#subagent_---delegated-work) | Multi-Agent | Answer a member's blocking question so it can continue | Question scoped | Multi-Agent Mode |
| [`subagent_destroy`](#subagent_---delegated-work) | Multi-Agent | Remove sub-agents & clean up | Destroy | Multi-Agent Mode |
| [`workflow_run`](#workflow_run---dynamic-javascript-workflows) | Workflow | Run a JavaScript workflow with worker agents | Worker-agent scoped limits | Workflow Mode |
| [`workflow_lint`](#workflow_lint---workflow-validation) | Workflow | Validate workflow JavaScript without running workers | Read-only | Workflow Mode |
| [`workflow_status`](#workflow_status---workflow-run-status) | Workflow | Inspect workflow runs and results | Read-only | Workflow Mode |
| [`workflow_cancel`](#workflow_cancel---workflow-cancellation) | Workflow | Cancel an active workflow run | In-process active run only | Workflow Mode |
| [`a2a_dispatch`](#a2a_dispatch---remote-agent-dispatch) | Multi-Agent | Dispatch tasks to a remote A2A agent | Network request | A2A Master Mode |
| [`skill_ref`](#skill_ref---skill-reference-loading) | Skills | Load external skill documentation | Read-only | All modes |

---

## 3. Tool Details & Parameters

### read - File Reading

Read file contents with support for pagination (vital for handling large source files without blowing up the context window) and image rendering.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `path` | string | ✓ | Path to the file. |
| `offset` | integer | - | Starting line number (1-indexed). |
| `limit` | integer | - | Maximum number of lines to read. |

#### Image File Support:
If the file path ends with a supported image extension (`.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`), the tool automatically encodes the image content in Base64 and returns a rich content block with its MIME type, which enables multimodal models to "see" the image.

#### Text example:
```json
{
  "path": "src/main.go",
  "offset": 120,
  "limit": 50
}
```

#### Inspect audio and video on demand

There is no client switch for audio or video attachments. MothX uses the input types supported by the provider, model and API protocol selected for this Run. It sends compatible `audio` or `video` originals directly when they fit the size limits. When direct input is unavailable:

- `image` lets the model inspect video frames and use `scenes` to locate visual changes.
- `audio` lets it listen to recordings or video soundtracks and use `silence` to locate quiet and audible ranges.
- Both `image` and `audio` also enable `timeline` to match visual and sound changes.
- With no compatible input type, the model receives only a workspace file reference, not the media content.

In Agent or Yolo mode, the lead agent can use `read` to decode attachments submitted for this Run. For existing project files, explicitly list them in `workspaceMediaPaths` when submitting the Run. Mentioning a path in a message does not authorize decoding. On-demand reads require a local Linux sandbox with stdin support and FFmpeg and FFprobe with the `cache` protocol.

Pass just `path` to check duration, dimensions and audio tracks. `start` and `end` are seconds on the original playback timeline, start inclusive and end exclusive. A video range defaults to frames, or to the soundtrack if only audio reads are supported. When both are available, use `mediaMode: "audio"` for the soundtrack.

For example, to find a dialog that flashed briefly in a screen recording, an image-capable model can first scan for visual changes with `read`:

```json
{"path":"clips/demo.mp4","mediaMode":"scenes","start":0,"end":30}
```

The scan uses FFmpeg's `scdet` filter to compare adjacent downscaled RGB frames and returns text only. Each scan covers up to 120 seconds and 14,400 frames. If there are more than 12 candidates, the scan divides the requested range into 12 equal bins and lists the strongest change per occupied bin. Motion or flashes can trigger detection, while fades or small changes can go undetected. No candidates does not mean the picture was static.

If the scan reports `1.300000` and `1.400000`, inspect the frame starting at the first timestamp rather than relying on uniform sampling to catch it:

```json
{"path":"clips/demo.mp4","mediaMode":"video","start":1.3,"end":1.4,"frames":1,"imageMode":"detail"}
```

Regular video reads still divide the range into `frames` equal bins and return the first frame in each nonempty bin (default 1, maximum 4).

#### Locate quiet and audible ranges

Audio-capable models can scan a recording or video soundtrack before choosing which clips to hear. For example, inspect the second audio track of a screen recording:

```json
{"path":"clips/demo.mp4","mediaMode":"silence","track":1,"start":0,"end":300}
```

Scan up to 300 seconds at a time. The text result lists actual decoded coverage and approximate `quiet` and `sound` intervals, without sending audio. `track` defaults to 0. Without `channel`, a peak on any channel counts as sound, with no downmix. You can also isolate one channel. Both indices are zero-based.

The scan uses FFmpeg's `astats` filter to detect peaks at or above −45 dBFS in roughly 20 ms windows. It joins sound separated by pauses shorter than 0.5 seconds. Noise can exceed the threshold and soft voices can fall below it; this is not speech detection. Each result lists up to 12 sound ranges of at most 60 seconds each and gives a continuation time if more remain.

For a result such as `sound [3.650000,3.850000)`, keep the same track and channel settings to listen on the original timeline:

```json
{"path":"clips/demo.mp4","mediaMode":"audio","track":1,"start":3.65,"end":3.85}
```

`audioMode` only applies to playback. The default `speech` returns mono 16 kHz audio; `detail` preserves the source rate and mono or stereo channels. Scene scans, silence scans, frame reads and audio clips share the Run's 16-decode budget. Identical cached requests require no new decode. Text-only scans do not consume the 16 MiB media output allowance.

#### Match visual and sound changes

Use `mediaMode: "timeline"` on a video with a soundtrack to find moments such as a screen change close to a notification sound. The model must accept both images and audio. Scan up to 120 seconds, optionally selecting a `track` and `channel`. Playback options such as `frames`, `crop` and `audioMode` are not accepted.

```json
{"path":"clips/demo.mp4","mediaMode":"timeline","track":1,"channel":0,"start":2.25,"end":7.25}
```

The text-only result pairs visual changes with sound starts or stops within 250 ms, closest first, using each change at most once. Unpaired changes follow in time order, up to 12 entries total. Matching happens before truncation. Narrow the interval if changes are dense. Scan and track boundaries do not count as sound changes by themselves. Timing does not establish causation.

For example, if the picture changes at 3.20 seconds and sound starts near 3.25 seconds, use `video` starting at 3.20 and `audio` for the suggested `[2.70,3.75)` clip with the same track and channel. For video without a soundtrack, use `scenes` instead.

The first joint scan runs one FFmpeg process and counts one decode per stream. It shares the Run's scan cache with `scenes` and `silence`. Switching tracks or channels for the same file and interval reuses the cached visual changes.

---

### write - File Writing

Create a new file or completely overwrite an existing file. This operation is atomic (uses a temporary file first, then renames it) to prevent corruption.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `path` | string | ✓ | Path to write. |
| `content` | string | ✓ | Full text content of the file. |

#### Example Payload:
```json
{
  "path": "config.json",
  "content": "{\n  \"port\": 8080,\n  \"debug\": true\n}"
}
```

---

### edit - Precise File Modification

The `edit` tool performs highly precise, **atomic multi-replacement operations** on a single file. Understanding how this tool operates under the hood is critical:

#### Edit Lifecycle & Safety Rules:
1. **Pre-Flight Validation**: Before any modification is made, MothX reads the file and searches for each `oldText` block in `edits[]`.
2. **Uniqueness Check**: Every `oldText` pattern **must match exactly once** in the target file. If a pattern matches 0 times or matches multiple times, the **entire** batch of edits fails immediately with an error, and the file is untouched.
3. **Overlap Resolution**: MothX sorts the matches by their start index and checks if any edit overlaps with another. If an overlap is detected, the operation aborts to prevent corrupt edits.
4. **Atomic Application**: Edits are applied in sorted order based on their indices in the original file. No partial edits are written. The file is modified atomically via a temporary file write.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `path` | string | ✓ | File to edit. |
| `edits` | array of objects | ✓ | List of replacement blocks. |

**Edit Object Structure:**

| Property | Type | Required | Description |
|----------|------|----------|-------------|
| `oldText` | string | ✓ | Exact block of text to replace. |
| `newText` | string | ✓ | The replacement text. |

#### Example Payload:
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

### insert - Structural File Insertion

Inserts UTF-8 text into an existing file at exactly one structural position: the file head, the file tail, before a 1-based line, or after a 1-based line. It is the right tool when the location is structural and no unique text anchor exists. Use `edit` for exact text replacement, deletion, or text-matched insertion, and `write` to create or completely rewrite a file.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `path` | string | ✓ | File to modify. |
| `content` | string | ✓ | UTF-8 text to insert. Must not be empty. |
| `position` | object | ✓ | `{ "type": "head"\|"tail"\|"before_line"\|"after_line", "line": <1-based integer> }`. `line` is required for `before_line` and `after_line`. |
| `create_if_missing` | bool | - | Create a missing file. Only valid with `head` or `tail`; default `false`. |
| `ensure_newline` | bool | - | Ensure the inserted content ends with a newline; default `true`. |
| `dedupe` | object | - | Optional `{ "enabled": true, "mode": "exact"\|"trimmed"\|"line" }` check that skips a byte-identical insertion. |
| `dry_run` | bool | - | Report the diff without writing; default `false`. |

Text-match parameters (`match`, `match_mode`, `occurrence`) are rejected on purpose; use `edit` for those semantics.

#### Example Payload:
```json
{
  "path": "internal/tools/registry.go",
  "content": "\tregistry.Register(NewMyTool(registry))\n",
  "position": { "type": "after_line", "line": 42 },
  "dedupe": { "enabled": true, "mode": "exact" }
}
```

---

### bash - Command Execution

With [on-demand SSH execution](security.md#on-demand-ssh-execution-experimental) or [session-resident SSH](security.md#session-resident-ssh-experimental), commands start at the fixed remote workspace root. Only `command`, `timeout` and `yieldTimeMs` are accepted. Use `jobs` to read output or `kill` to stop a job. Remote stdin, persistent shells and file synchronization are unavailable. File tools still operate on the local workspace.

With [local hosting](security.md#enable-local-hosting-experimental), only synchronous commands and `yieldTimeMs` jobs inside the current workspace are supported, with a timeout of 1–600 seconds. Use `jobs`, `kill` and `write_stdin` by job ID; host PIDs are not exposed. Hosted calls do not offer `async` or `additionalWritablePaths` and cannot end in `&`.

Runs synchronous or background shell commands. On Windows, `mothx-runner` probes PowerShell 7 (`pwsh.exe`), then Windows PowerShell (`powershell.exe`), falling back to embedded `busybox.exe sh` on supported architectures. From PowerShell, use `busybox.exe ls` or `& $env:MOTHX_BUSYBOX ls`. A failed command is not retried under another shell.

#### Parameters:

| Parameter | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `command` | string | ✓ | - | Shell command string to execute. |
| `workDir` | string | - | Current directory | Existing directory. For another project explicitly requested by the user, use its absolute path to request write access for this command. See [cross-directory approval](security.md#cross-directory-approval). |
| `additionalWritablePaths` | string[] | - | `[]` | Up to 8 existing directories as canonical absolute paths, writable for this command only. Request the smallest user-authorized scope. Do not combine with Git metadata writes. |
| `timeout` | integer | - | 45 | Seconds (max 600); 0 disables the tool deadline. Exception: external background jobs are limited to the current run and at most 600 seconds even if omitted or set to 0. |
| `async` | boolean | - | false | If `true` (or if command ends with `&`), the process starts in the background and returns a `jobId` immediately. |
| `yieldTimeMs` | integer | - | Off | Wait 0–30000 ms. Requires `jobs` in the current run. Incompatible with `async`, trailing `&`, or temporary grants. |
| `stdin` | boolean | - | false | Explicitly open input, using a pipe by default. Requires `yieldTimeMs` and `write_stdin` in this run. |
| `pty` | boolean | - | false | Available only with [local PTY](security.md#local-line-oriented-pty-experimental) enabled. Requires `stdin:true` and `yieldTimeMs`. Merged output, possible echo. |

For example, `{"command":"go test ./...","yieldTimeMs":1000,"timeout":120}` returns a normal result if the command finishes within one second and the output fits on one page. Otherwise it returns a `jobId` and the first page. Continue with `jobs`; **do not resubmit the command**. The 120-second execution deadline still applies. Only this run can read or stop the job, and ending the run cancels it. Commands requesting Git metadata writes must run synchronously.

For runner failures, `[execution_diagnostic]` can include the reason, backend, actual enforcement, and gaps. A `permissionSignal` is a clue, not proof that the sandbox blocked the command. Check the cause and any partial effects first. No automatic escalation, removal of isolation, or retry occurs.

For `nonzero-exit` results, Bash and `jobs` recognize common Docker and Podman connection errors in a bounded sample of stderr. `service` names the service and `serviceSignal` reports `access-denied` or `unreachable`. These are text clues, not a service probe or authorization. Check service availability, endpoint configuration and existing access on the **execution target**. Do not request write access to a directory containing a management socket. Merged PTY output is excluded.

A failed hosting handshake reports `backend-unavailable` before the command is sent. If delivery of a hosted command or stdin cannot be confirmed, the diagnostic reports `delivery-unknown` with `retrySafe` set to `false`. The command may have run or the process may have read the input. Check the target workspace and service state before taking further action. Do not resend. A failed write closes the job’s input channel.

**Start confirmed, exit unconfirmed**: If the connection breaks while reading output or waiting for exit status, `delivery-unknown` includes `exitUnconfirmed: true`. Synchronous commands show `unknown` under `[exit_code]`. Received output may be incomplete and does not prove the process stopped. Even if the disconnect happens during the initial `yieldTimeMs` wait, the error includes the `jobId` and cursor. Use `jobs` to read the remaining buffered output, then check the process and file changes on the original target. Do not rerun the command.

If the server confirmed the exit status but did not acknowledge job cleanup, the result keeps the exit code and enforcement details and reports `releaseUnconfirmed: true`. Do not rerun the command because of this warning.

#### Example Payload (Synchronous):
```json
{
  "command": "go test -v ./internal/provider/...",
  "timeout": 60
}
```

#### Cross-directory copy from the current project:
```json
{
  "command": "make build && cp dist/app /work/B/bin/ && cp dist/app /work/C/bin/",
  "additionalWritablePaths": ["/work/B/bin", "/work/C/bin"]
}
```

#### Example Payload (Asynchronous):
```json
{
  "command": "npm run dev",
  "async": true
}
```

---

### jobs - Background Job Management

Use `{}` to list visible `bash` jobs, including those returned by `async` and `yieldTimeMs`. Reading live output by ID does not start a new process.

`exit unconfirmed` means local output collection has stopped. In that state `[more]` only indicates remaining buffered pages. Even if the resident SSH service goes offline, the same Agent in the original run can read local buffers while the target, workspace and policy remain unchanged. Reading does not reconnect. Cleaning up the record discards its buffer.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `jobId` | integer | - | Query status, elapsed time, and one page of stdout and stderr. |
| `cursor` | integer | - | Byte cursor from the previous response, default 0. Requires `jobId`. |
| `yieldTimeMs` | integer | - | If caught up, wait for data or completion, 0–30000 ms, default 0. Requires `jobId`. |
| `cleanup` | boolean | - | Use `true` alone to remove visible finished jobs. |

Example: `{"jobId":1,"cursor":256,"yieldTimeMs":1000}`. stdout and stderr share one byte cursor and a rolling buffer holding the last 1 MiB received. Each page contains up to 16 KiB. Live reads wait for a split UTF-8 character to complete on its own stream before showing it.

If the execution host reports a gap, you get the available output before the gap first. On the next page, `[dropped_bytes]` counts bytes skipped between the requested cursor and the start of that page, including both missing host output and expired local data. **Pass the returned `[cursor]` unchanged. Do not add the dropped count.** Continue while the job is running or `[more]` is `true`, even after a short page.

---

### write_stdin - Write to Job Stdin

**PTY example**: call `bash` with `{"command":"read -r line && echo \"$line\"","stdin":true,"pty":true,"yieldTimeMs":0}`. Use the returned identifiers in `write_stdin`, for example `{"jobId":1,"inputIndex":1,"text":"hello\n"}`. Send exactly one printable UTF-8 line ending in LF, at most 2048 bytes including LF. No EOF, control keys or resizing. Use `jobs` for merged output and `kill` to stop. The EOF examples below apply only to pipes.

Available only in Agent mode with the local Linux standard sandbox. Stdin is closed by default. Opening a pipe, each write, and sending EOF alone require individual approvals under the current AI or manual review policy. Detached services and temporary external or Git write grants cannot use this feature.

1. Call `bash` with `{"command":"cat","stdin":true,"yieldTimeMs":0}` and read `[jobId]` and `[inputIndex]`.
2. If both are 1, call `write_stdin` with `{"jobId":1,"inputIndex":1,"text":"hello\n","eof":true}`. Text is literal, with no implicit newline. Send at most 2048 UTF-8 bytes per call, without NUL. To close without writing, use `{"jobId":1,"inputIndex":1,"eof":true}` instead.
3. Read status and output with `jobs`. If the pipe is still open, use the latest `[inputIndex]` for the next write. It is independent of the output `[cursor]`. Denial does not consume an index. A successful write only means that the pipe accepted the bytes, not that the program acted on them.

Only the original run and agent under the same policy can write. A closed pipe cannot be reopened. A blocked write closes the pipe after two seconds. If delivery is uncertain, inspect state and side effects rather than resending. Input can appear in tool records and approval views. **Never send passwords, tokens, or other secrets.** Process prompts do not authorize actions.

---

### kill - Stop Background Job

Request cancellation of a background job started by `bash`. For a hosted job, check `jobs` for the exit status after requesting cancellation. If a disconnect left the exit status unknown, `kill` cannot confirm termination. Check the process on the original target.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `jobId` | integer | ✓ | ID of the job to terminate. |

#### Example Payload:
```json
{
  "jobId": 1
}
```

---

### ls - Directory Listing

List files and directories inside a target path, giving exact file sizes, modification statuses, and types.

#### Parameters:

| Parameter | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `path` | string | - | `.` | Directory to list. |

#### Example Payload:
```json
{
  "path": "./internal"
}
```

---

### find - File Search

Find file paths matching glob patterns. This tool runs the pure-Go `go-fd` engine in-process and respects ignore files.

#### Parameters:

| Parameter | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `pattern` | string | ✓ | - | Glob pattern to search (e.g. `*.go`, `*test*`). |
| `path` | string | - | `.` | Root directory for search. |
| `maxDepth` | integer | - | - | Maximum search depth. |
| `maxResults`| integer | - | 100 | Limit on number of results. |

#### Example Payload:
```json
{
  "pattern": "*_test.go",
  "path": "internal/provider",
  "maxDepth": 3
}
```

---

### grep - Text Content Search

Perform fast regex-based searches across codebase files. This tool runs the pure-Go `go-ripgrep` engine in-process and respects ignore files. If the pattern is an invalid regex, the search automatically falls back to a literal match and reports that fallback in the result.

#### Parameters:

| Parameter | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `pattern` | string | ✓ | - | Regular expression pattern. Invalid regex patterns automatically fall back to literal search. |
| `path` | string | - | `.` | Directory or file path to search. |
| `include` | string | - | - | Glob pattern for files to include (e.g., `*.go`). |
| `maxResults`| integer | - | 100 | Limit on returned matches. |

#### Example Payload:
```json
{
  "pattern": "type ProviderConfig struct",
  "include": "*.go"
}
```

---

### web_search - DeepSeek or Yuanbao Web Search

Searches the live web through the selected local backend. With `webSearch.backend = "deepseek"` it calls DeepSeek's official Search API (`POST /v1/tools/search`) using `webSearch.baseUrl`/`token` or the selected provider credential. With `backend = "yuanbao"` it calls Tencent Yuanbao SearchPro (`POST /SearchPro`) with `{"Query": ...}` and an API key from `webSearch.token` or `${TENCENTCLOUD_WSA_APIKEY}`. Results are returned as ranked titles, URLs, snippets, long summaries, optional page content, site metadata, dates, and authority scores. When the chat provider has native hosted search (OpenAI Responses, or Anthropic Messages while `webSearch` is enabled), MothX uses that hosted search instead and omits this local tool.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `query` | string | Yes | Search query (1–128 characters). Supports `site:`, `-site:`, `lang:`, `after:`, `before:`, `-term`, and quoted phrases. |
| `count` | integer | No | Result count from 1 to 50 (default 10). |
| `ori_question` | string | No | Original user question to improve intent understanding. |
| `localization` | string | No | IP address used to prefer localized results. |
| `need_content` | boolean | No | Include extracted page content in `content`. |

#### Example Payload:
```json
{
  "query": "DeepSeek V4 site:github.com OR site:huggingface.co lang:zh after:2025",
  "count": 5,
  "need_content": true
}
```

---

### web_fetch - DeepSeek Web Fetch

Fetches one page through DeepSeek's official Fetch API (`POST /v1/tools/fetch`) and returns its Markdown content. The target must be an HTTP/HTTPS URL with a host and no embedded credentials.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `url` | string | Yes | Page URL (maximum 8192 characters). |

#### Example Payload:
```json
{
  "url": "https://example.com/article"
}
```

---

### browser - Browser Automation

Opt-in browser control backed by the `vibe-browser` SDK. Enable it with `--browser` for TUI/CLI or the corresponding session capability in Serve, ACP, and Desktop. The tool drives a Chromium-family browser through actions rather than shell commands.

Typical flow: `open` or `navigate` to a URL, call `snapshot` to obtain grounded selectors/refs, then `click`, `fill`, `type`, `press`, `select`, or `check`; finish with `get_text`, `get_html`, or `screenshot` for verification. After navigation or an interaction, wait for a selector/text/URL or take another snapshot before reporting success.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `action` | string | ✓ | Action to perform. Common values: `open`, `navigate`, `back`, `forward`, `reload`, `snapshot`, `click`, `fill`, `type`, `press`, `select`, `get_text`, `get_html`, `get_value`, `screenshot`, `wait_for_selector`, `wait_for_text`, `wait_for_url`, `tab_new`, `tab_close`, `close`. |
| `url` | string | - | Target URL for `open`/`navigate`. |
| `selector` | string | - | Element target for the matching actions: a `snapshot` ref (`@3`), plain CSS (first match), strict `loc=css:...`, `xpath=...`, `loc=href:...`, or `loc=role:button[name="Save"]`. |
| `snapshot` options | bool / integer | - | `interactive`, `compact`, `depth`, `urls`, and `locators` shape the accessibility snapshot; `locators` appends stable role/name locators to ref-bearing lines. |
| `timeout` | integer | - | Wait timeout in milliseconds for `wait_for_selector`, `wait_for_text`, and `wait_for_url`; `0` uses the default 30 seconds. |
| `value` / `text` / `key` | string | - | Input value, text target, or keyboard key for the matching actions. |
| `outputPath` | string | - | Project-relative path for `screenshot` output. |
| `format` / `quality` | string / integer | - | Screenshot encoding (`png`, `jpeg`, `webp`) and quality. |
| `fullPage` | bool | - | Capture the full scrollable page. |
| `imageMode` / `maxLongEdge` | string / integer | - | Returned screenshot processing mode and maximum long edge. |

Returned screenshots are model-visible images; large results can be bounded with `imageMode` and `maxLongEdge`.

---

### image_generation - Image Generation

Generates one or more images from a text prompt using the standalone `imageGeneration` configuration. The tool is registered only when `imageGeneration.enabled` is `true`.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `prompt` | string | ✓ | Image generation prompt. |
| `size` | string | - | Requested size, for example `1024x1024`. |
| `quality` | string | - | `low`, `medium`, `high`, or `auto`. |
| `n` | integer | - | Number of images, 1-4. |

Endpoint and credential fields fall back to the configured provider; `apiType` selects `openai-images` (default) or `openai-responses`. See [configuration](configuration.md#imagegeneration).

---

### publish_artifact - Generated Artifact Publishing

The only Agent-facing way to declare a completed file as a deliverable artifact. It resolves symlinks, rejects directories and any path that escapes the session work directory, then copies the file into Runtime-owned attachment storage before reporting success, so later writes cannot mutate what is delivered. Artifact publishing is opt-in and configured independently for terminal (`enableArtifact`), ACP/Native (`enableACPArtifact`), and Serve/channel sessions.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `path` | string | ✓ | Completed regular file, relative to the current working directory. |
| `filename` | string | - | User-facing attachment filename. |
| `kind` | string | - | `auto`, `image`, `file`, `audio`, or `video`; `auto` detects images from bytes. |

Do not claim a file is deliverable merely because its path was mentioned. Publish it with this tool (or an authorized provider attachment resolver) so the Runtime owns the attachment record and delivery state.

---

### plan - Task Planning

Renders a multi-step checklist panel in the TUI and persists the current plan state. The TUI also shows active non-done steps in a sticky todo list so users can keep track of progress while the transcript continues streaming.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `steps` | array of objects | ✓ | Ordered steps of the task. |
| `title` | string | - | Short descriptive title of the plan. |
| `note` | string | - | Current risk warning, blocker, or status note. |

**Step Object Structure:**

| Property | Type | Required | Allowed Values | Description |
|----------|------|----------|----------------|-------------|
| `title` | string | ✓ | - | Concise description of the step. |
| `status` | string | ✓ | `pending`, `running`, `done`, `failed` | Execution state. |

#### Example Payload:
```json
{
  "title": "Database Migration",
  "steps": [
    { "title": "Check current schema", "status": "done" },
    { "title": "Run migration script", "status": "running" },
    { "title": "Verify data consistency", "status": "pending" }
  ]
}
```

---

### question - User Clarification

The assistant can halt execution and ask the user a multiple-choice question to clarify requirements. Available in `plan` and `agent` modes inside the TUI and ACP sessions. The interactive TUI lets the user navigate options and select the correct path.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `question` | string | ✓ | The question being asked. |
| `options` | array of strings | ✓ | List of choices for the user. |

#### Example Payload:
```json
{
  "question": "Which styling library would you prefer for the frontend components?",
  "options": [
    "Tailwind CSS",
    "Styled Components",
    "Vanilla CSS / CSS Modules"
  ]
}
```

---

### memory - Persistent Memory

In Channels messaging mode, the assistant can record user preferences, decisions, and system rules in `.mothx/memory.md`. This memory is loaded at the beginning of each session.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `action` | string | ✓ | Action to take: `read`, `add`, `update`, `delete`. |
| `section` | string | - | Heading section (e.g. `Lessons Learned`, `Project Rules`). |
| `content` | string | - | Text block to write or match. |
| `old` | string | - | Target text to replace (used in `update`). |
| `new` | string | - | New replacement text (used in `update`). |

#### Example Payload (Add Memory):
```json
{
  "action": "add",
  "section": "Project Rules",
  "content": "All API endpoints must be documented in OpenAPI 3.0 format."
}
```

---

### cron - Scheduled Background Tasks

Enables creating and managing cron-like scheduled tasks that execute in the background via sub-agents. 

MothX also schedules one Runtime-owned maintenance job (`mothx-maintenance:artifact-storage`, daily) that reclaims unreferenced attachment storage through this same scheduler. It is host housekeeping rather than a user task, so it is excluded from `list`, from name resolution, and from the Web UI and Desktop automation views; it is created automatically whenever a cron scheduler starts. See [`mothx pure`](cli-reference.md#pure---archive-the-sessions-database) for the reclamation rules and the on-demand pass.

#### Parameters:

| Parameter | Type | Required | Default | Description |
|-----------|------|----------|---------|-------------|
| `action` | string | ✓ | - | Action: `list`, `create`, `enable`, `disable`, `remove`, `run`. |
| `id` | string | - | - | Job ID (required for edit/remove actions). |
| `name` | string | - | - | Short mnemonic name. |
| `prompt` | string | - | - | The prompt instruction sent to the sub-agent. |
| `schedule` | string | - | - | Cron notation or interval (e.g. `@daily`, `@every 15m`). |
| `oneshot` | boolean | - | false | Run only once and then disable itself. |
| `mode` | string | - | `yolo` | Sub-agent execution mode (`agent` or `yolo`). |

#### Example Payload:
```json
{
  "action": "create",
  "name": "daily-git-pull",
  "prompt": "Pull the latest upstream branch and verify compilation.",
  "schedule": "@daily",
  "mode": "yolo"
}
```

---

### subagent_* - Delegated Work

When MothX is launched in multi-agent mode (`--subagent`), the main agent can spin up completely separate sub-agents to parallelize work. Sub-agents run in their own session contexts, have separate memories, separate temporary files, and isolated logs.

Member questions and completions are delivered to an active lead through the session mailbox (as steering messages) in every session that can spawn members; only a session bound to an expert **team** also holds its run open for still-running members at the wrap-up turn. Other sessions end the turn normally and see the notification at their next iteration or next run.

#### `subagent_spawn`
Launches a sub-agent to handle a focused prompt task asynchronously.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `task` | string | ✓ | Prompt describing the precise task to fulfill. |
| `mode` | string | - | Run mode (`plan`, `agent`, `yolo` or `os`). Defaults to the parent mode, then `agent`. |
| `work_dir` | string | - | Specific subdirectory to run the sub-agent in. |
| `tools` | array of strings | - | Whitelist of allowed tool names (empty for all). |
| `max_iterations` | integer | - | Maximum agent loop cycles. |

#### `subagent_status`
Queries progress and returns the result once complete.
```json
{ "handle": "subagent-job-1" }
```

#### `subagent_send`
Queues follow-up messages in arrival order. Each handle runs one turn at a time.
```json
{ "handle": "subagent-job-1", "message": "Also fix imports in helper_test.go." }
```

#### `subagent_wait`
Without a handle, returns a `pending` mailbox summary. Completion content arrives at the next iteration boundary. With a handle, returns the child's terminal status and result or error, or `status: question` with `question_id`. A wait timeout returns `timed_out: true` and leaves the child running.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `timeout_ms` | integer | - | Maximum wait in milliseconds, clamped to 2500-120000 (default 30000). |
| `handle` | string | - | Wait for this child. |

#### `subagent_answer`
Answers a blocking question a running member asked the lead instead of the human. The question arrives as a `[MEMBER_QUESTION]` steering message or as a `subagent_wait` pending entry with status `question`; the member stays blocked until this tool resolves it.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `handle` | string | ✓ | Member handle that asked the question. |
| `question_id` | string | ✓ | Question ID from the `[MEMBER_QUESTION]` message or the wait summary. |
| `answer` | string | ✓ | Answer the member continues with. |

A question that is no longer pending (already answered, expired, or belonging to another member) is reported as an error instead of a silent success.

#### `subagent_destroy`
Cleans up logs and releases the sub-agent container/process context.
```json
{ "handle": "subagent-job-1" }
```

---

### workflow_lint - Workflow Validation

Validates a workflow script without invoking worker agents. It checks JavaScript syntax, `workflow`/`phase`/`agent` structure, agent option spelling, required prompts, and `result`/`resultKey`/`resultLatest`/`results` references. Run it before `workflow_run` for non-trivial generated or edited workflows.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `source` | string | ✓ | Complete raw JavaScript workflow DSL source. Do not pass Markdown fences. |

---

### workflow_run - Dynamic JavaScript Workflows

When MothX is launched with workflow mode (`--workflows`), the main agent can run a plain JavaScript workflow script that coordinates multiple worker agents across phases. Workflow mode is independent from `--subagent`: enabling workflows exposes `workflow_*` tools, not `subagent_*` tools.

Workflow scripts must use the supported JavaScript DSL. Do not describe workflow structure with a JSON DSL.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `source` | string | ✓ | JavaScript workflow source. The top-level form should be `workflow("name", body)`. |
| `timeoutSeconds` | integer | - | Tool-level timeout for the whole workflow run. Omit to use the default tool timeout, set a positive number for bounded long workflows, or set `0` only for intentional continuous workflows with no agent-level deadline. |

Example payload:
```json
{
  "source": "workflow(\"auth audit\", {concurrency: 2, phases: [phase(\"scan\", parallel(agent(\"api\", {mode: \"plan\", tools: [\"read\", \"grep\"], maxIterations: 100, prompt: \"Audit internal/serve/openaiapi auth risks\"}), agent(\"channels\", {mode: \"plan\", tools: [\"read\", \"grep\"], maxIterations: 100, prompt: \"Audit internal/serve/channels auth risks\"}))), phase(\"verify\", agent(\"cross-check\", {mode: \"plan\", tools: [\"read\", \"grep\"], maxIterations: 80, prompt: results(\"scan\") + \"\\nReconcile the findings and list concrete risks.\"}))]});",
  "timeoutSeconds": 900
}
```

Supported workflow builtins include `workflow`, `phase`, `parallel`, `series`, `agent`, `concurrency`, `result`, `resultKey`, `resultLatest`, `results`, and `log`. Worker agents receive dynamic workflow context through their task prompt, so the parent system prompt and tool definitions remain frozen after agent construction.

Important defaults: `concurrency` defaults to 5, `mode` inherits the parent agent mode, omitted `tools` uses the default tool set for the worker mode, and omitted/zero/negative `maxIterations` defaults to 100 worker-agent loop iterations. Use `key` for repeated logical agents inside loops; keyed results are stored as `phase.agent[key]` and can be read with `resultKey` or `resultLatest`. Worker agents cannot spawn subagents, delegate, or start nested workflows, and the DSL has no per-worker `:timeout`, `model`, `:thinking-level`, or `:max-tokens` options.

For detailed usage and best practices of workflow mode, see the [Workflow Mode](workflow.md) documentation.

### workflow_status - Workflow Run Status

Lists recent workflow runs, or returns the full persisted state for one run.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `id` | string | - | Workflow run ID. Omit to list recent runs. |

### workflow_cancel - Workflow Cancellation

Cancels an active workflow run in the current MothX process. Completed runs, runs from another process, and runs from before a restart are not active and cannot be canceled by ID.

---

### a2a_dispatch - Remote Agent Dispatch

Only available in A2A Master Mode. Dispatches a task request over network to a remote agent endpoint registered in the local configuration files.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `agent_name` | string | ✓ | Remote agent alias registered in `a2a-list.json`. |
| `message` | string | ✓ | Full instruction to send to the remote agent. |

#### Example Payload:
```json
{
  "agent_name": "kubernetes-deployer",
  "message": "Deploy image tag v1.2.3 to development namespace."
}
```

---

### skill_ref - Skill Reference Loading

Load reference context from a localized skill. This keeps large reference schemas, api endpoints, and documentation out of the main agent prompt until specifically requested.

#### Parameters:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `skill` | string | ✓ | Skill directory name. |
| `ref` | string | ✓ | Path of the reference file inside the skill folder. |

#### Example Payload:
```json
{
  "skill": "kubernetes-skill",
  "ref": "references/helm-deployment.md"
}
```

---

## 4. Best Practices for Developers & Users

To get the absolute best out of MothX's tool loop, keep the following principles in mind:

1. **The Read-Before-Modify Standard**: Always ensure you (or the model) call `read` on files before attempting to modify them with `edit`. Having the exact, complete block in context ensures the `oldText` parameter matches perfectly and prevents atomic editing failures.
2. **Minimize `bash` usage for exploration**: Avoid running shell commands like `grep`, `find`, or `cat` inside a bash tool. MothX's dedicated `grep`, `find`, and `read` tools are heavily optimized, parsed directly into structured data, and do not suffer from sub-shell spawn latencies or sandbox restrictions.
3. **Handle Long-Running Jobs with Care**: When spinning up servers or continuous builders using `bash` in async mode (`async=true`), regularly call `jobs` to clean up exited jobs (`cleanup=true`) to keep the system overhead down, and use `kill` to shut down background servers once they are no longer required.
