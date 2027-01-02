# Changelog

## Unreleased

- Native now supports `/browser`, `/subagent` and `/esm`, so browser and sub-agent capabilities can be toggled from the conversation and an ESM objective can be created, edited, paused, resumed, cleared or guided. The sub-agent capability is persisted per session and a bound expert team still forces it on. ESM reuses the same core as TUI and WebUI, records a durable Run for every role, and refuses pause, resume and clear while a run is active.

- Added QQ Bot private-chat and group-mention messaging, QR connection, shared attachment intake and durable text/media delivery. Native Channels now configures QQ alongside WeChat and Feishu, controls the shared channel service over ACP, displays connection status and supports WeChat/QQ QR login.

- Fixed cross-platform misdelivery, duplicate sends during recovery, stale channel routes after cross-process session rotation, missed deliveries in long histories, and interrupted queue notices. WeChat saves its polling cursor after reliable message acceptance and replaces its receiver after a same-path login. Feishu reports online status after its connection handshake.
- Channel replies now persist text chunk progress and stable message IDs. WeChat reserves sends for final replies and supports `/more` continuation after a restart when the reply quota is exhausted. Responses background tasks save delivery plans together with terminal run state, preserving the original destination and reply context during recovery. Recovered results in an empty EventStore also use the canonical content store.

- Context compaction and AI approval review now use only their private tools and require a completed model response before accepting a submission. Compaction can page through long checkpoints and repetitive user messages, resume interrupted reads, and run during read-only planning. After compaction, Responses starts from the saved checkpoint to avoid repeating a context overflow.

- Run `make native-install` to install `mothx-native` and its matching runtime under Go's binary directory.

- MothX Native now shows a white tile with the full-colour MothX mark as its app icon in the Dock, taskbar and window switcher, and the same white tile with the full-colour mark in the system tray at the top right (the macOS menu bar): clicking the tray icon brings the main window forward, and its menu offers Show Window and Quit. At startup it sets `resources/icon.png` (white rounded tile plus full-colour mark) as the app and main-window icon; on Linux without an installed desktop entry (source runs or `make native-install`) it writes a hidden user-level entry so taskbars that resolve icons through `StartupWMClass`, such as Xfce's docklike, show the icon too. Task-completion reminders use the same app icon.

- TUI, Native and WebUI now send a system reminder when a task completes, fails, or is incomplete. The reminder shows the task title with the MothX logo and the outcome. The new global `taskNotifications` setting is on by default and can be disabled in TUI `/settings`, Native, or WebUI settings. TUI prefers system notification utilities (`osascript`, `notify-send`, `kdialog`, `zenity`, or PowerShell) and falls back to terminal OSC notifications or the bell, Native uses OS notifications with click-to-open, and WebUI uses the browser Notification API.

- Sandboxed Agent runs skip review for routine inline Python and Node.js edits and literal here-documents. Commands with signs of deletion, uploads or subprocess execution still go to review.

- TUI `/auth` and the WebUI and Native provider settings support Moark browser sign-in, personal and organization spaces, existing or new API keys, and local disconnect. Users who saved an API key with the previous Moark preset can switch directly to browser sign-in. TUI and Web/Native share one OAuth flow; the TUI can paste the final localhost callback link for authorization on another machine. Concurrent settings edits are preserved during sign-in, uncertain key creation can be restored or explicitly dismissed, and replacing OAuth with a manual key removes the local OAuth credential.

- The Moark authorization result page embeds the original MothX and Moark SVG logos, uses Native’s light and dark colors, and shows Chinese and English instructions separately.

- AI review inherits the active output budget and reasoning level and can take up to 10 turns. Reviewers can check cached MCP tool descriptions and parameter types. An identical MCP call skips repeat review after a failed or timed-out review within the same task until new user input. The TUI explains how to take over.

- Fixed IME candidate window positioning in the TUI prompt, including wrapped lines and wide characters. Updated the terminal dependency to `github.com/startvibecoding/mothx-tui` v0.0.6.

- Fixed extra blank lines between short branches in TUI Bash command trees when a long command wraps.

- Native Appearance settings now have three tabs. Use Theme & language, Fonts and scaling, or Home & background to jump to the controls you need. You can choose separate system fonts and sizes for the interface and chat. Automatic 4K scaling accounts for system scaling and can be switched off.

- Automatic session titles for providers without native title generation now start when the first user message is admitted, alongside the Run, and appear as soon as the title is persisted. TUI redraws when ready and WebUI publishes `title_updated` immediately instead of waiting for the Run to finish. Provider-native inline titles are unchanged.

- Fixed the MothX logo on the TUI startup screen. All five rows now share the same teal color as the information panel border.

- Fixed a jump at the end of a streamed reply that left only the input box visible. The final lines now stay above the prompt as you continue typing.

- Continuous typing, Backspace and cursor movement now update the prompt while you hold a key. The terminal redraws fewer rows during editing and reuses the visible part of long replies between updates.

- The terminal interface now uses MothX UI. Long replies enter scrollback once, typed text stays ahead of a subsequent paste, and pasting `y` or `n` in bracketed paste mode leaves approval requests pending.

- Updated MothX Native to MyGo `v1.0.0-beta.18`. Dragging files over the composer highlights the drop target. Hover over a clipped attachment name, artifact name, or tool title to see the full text. Chat Markdown now underlines links and adds space inside inline code backgrounds.

- Updated the JavaScript workflow engine `goja` to `bc4beeab621b`. This fixes array operations when callbacks modify the array and adds a regular expression nesting limit through `regexp2` v2.19.0.

- Upgraded `go-ripgrep` to v0.1.10 and `vibe-browser` to v0.1.9. Timeouts for `waitUntil` navigation and waits for selectors, text, or URLs now cover the underlying browser commands, even when they stall.

- The TUI shows the session name and project directory in the terminal title. A spinner marks active work, and a blinking indicator signals a pending approval or question.

- When a shell call is blocked before launch, unattended agents can see which operation was blocked, which steps depend on pipelines, conditions, directories or environment changes, and that no step ran. They can continue independent authorized work. Repeating an identical request denied by review in the same turn stops before launch.

- The TUI keeps the blocked operation and nearby steps visible when folding long commands. Expand details for the full command. Reopening a session restores command results and recorded reasons for blocks.

- Fish and Ksh now recognize read-only pipelines such as `cat README.md | grep install`. In the standard sandbox, Fish, Ksh and PowerShell also need fewer approval prompts when saving Go test output to a workspace log or listing files after changing to a subdirectory.

- Shell reviews now identify which files a copy, move or redirection may read, write or delete. They trace targets and upload data back to the preceding pipeline stage and distinguish common Git changes from read-only queries. Unattended runs now block `find -delete` even when it follows grouped conditions.

- Shell approval reviews now link commands to their pipeline positions, preceding connectors and redirection operators across Bash, Sh, Ash, Zsh, Ksh, Fish and PowerShell. The reviewer can distinguish an unresolved command name from an unresolved argument.

- Upgraded to `mothx-ast v0.0.6`. PowerShell can run read-only pipelines such as `Get-Content README.md | Select-String install` and `Get-ChildItem ./src | Select-Object Name` with fewer approval prompts. Review recognizes simple `Where-Object` file filters and identifies downstream deletion targets supplied by the pipeline.

- Fish and Ksh now recognize quoted literal arguments, reducing approval prompts for filenames with spaces or Chinese characters and for Go test name filters.

- Fixed repeated approval requests for routine queries and tests in PowerShell, Fish and Ksh. PowerShell analysis recognizes common read-only cmdlets, invocation operators and dynamic arguments.

- Shell calls recheck the interpreter, working directory, arguments and authorization scope before launch. Review matches commits, pushes and publishes by operation ID. The TUI marks the blocking operation and explains why the entire call was skipped. Approved commands run in a single native shell, preserving conditionals, pipelines and directory changes.

- The TUI displays compound Bash commands as a tree in execution history and approvals, preserving operators, quotes and pipelines. Parallel calls each have their own branch with commands nested beneath it.
- Shell review checks background lists, branches and nested substitutions. It verifies each commit, push and publish in a compound command and stops the entire command before execution if any effect is denied.
- TUI job checks now show the Bash description, a single-line command, job ID, status and elapsed time.

- Linux integration builds resolve image references through Docker or Podman and show the immutable image ID for review. CLI and TUI can validate a single Compose file, list services and query client versions through the native tools.
- Bash now identifies container runtime directory, ID mapping and storage errors, retains diagnostic stderr after long output, and skips unrelated directory permission prompts.

- Fixed Native approval cards keeping stale controls after a manual answer, takeover, cancellation, or AI verdict, and kept expanded activity groups mounted while assistant replies stream.

- Added [local compatibility checks](development.md#native-desktop-checks) and a clean-profile ACP smoke test for host-compatible bundled runtimes in existing Native release jobs.
- Fixed Native ACP initialization on systems where stdin pipes do not support write deadlines. First-time users can connect and open settings without configuring an API key beforehand.
- Native desktop tests now close headless windows and release their repaint subscriptions between cases. The [Native test targets](development.md#native-desktop-checks) run serially and require verified cgroup limits on Linux.
- `read` now supports `mediaMode: "timeline"` for authorized videos. It prioritizes visual changes within 250 ms of sound starts or stops, suggests listening intervals, and reuses scene and silence scans in the same Run. See [Match visual and sound changes](tools.md#match-visual-and-sound-changes).
- `read` now supports `mediaMode: "silence"` on authorized recordings and video soundtracks. Scan up to five minutes, optionally isolating a channel, then use the text timeline to select clips for `mediaMode: "audio"`. This detects sound levels, not speech. See [Locate quiet and audible ranges](tools.md#locate-quiet-and-audible-ranges).
- `read` now accepts `mediaMode: "scenes"` for authorized videos. Scan up to 120 seconds for visual changes, get up to 12 candidate timestamps as text, then inspect them with `mediaMode: "video"`. Default uniform sampling is unchanged. See [Inspect audio and video on demand](tools.md#inspect-audio-and-video-on-demand).
- When context or image limits are exceeded, older `read` media results are omitted as whole groups before newer ones. Descriptions, time ranges and an omission notice stay in the request, without rewriting history. Compaction keeps audio/video markers and image dimensions without passing media payloads to the summarizer.
- Video reads support `crop` in source frame pixels before resizing with `maxLongEdge`, `width` and `imageMode`. Use `detail` for small text in screen recordings. `raw` returns the extracted JPEG without further resizing and cannot be combined with crop or size options. Model and Run byte limits still apply.
- Audio and video attachments now follow the selected provider, model and API protocol automatically, replacing the per-message Web checkbox. Compatible originals are sent directly first. In Agent and Yolo modes the lead can use `read` for frames (`image`) or soundtracks (`audio`). Video ranges default to the soundtrack for audio-only models. Unsupported attachments stay in the workspace with only a path reference.
- Run submissions can specify `workspaceMediaPaths: ["clips/demo.mp4"]` to let `read` decode selected project files on demand without uploading attachments. Only non-hidden regular media files in the primary workspace are accepted, without symlinks (up to 16 files, 50 MiB each by default). Originals are not automatically inlined, and paths in message text do not grant access. Since project files can change, submit the paths again in a new Run instead of retrying.
- Fixed attachment identity collisions across successive Chat Completions requests, Web submissions without an idempotency key, and ACP prompts that reuse a request ID.
- `read` exposes media options according to model support. `frames` samples 1–4 equal time bins in one decoding pass; `width` limits frame width. Each image is labeled with its timestamp and interval (start inclusive, end exclusive). Missing timestamps are marked unknown and empty bins are not filled with neighboring frames. Samples do not cover the full video.
- For audio files and video soundtracks (`mediaMode: "audio"`), select a zero-based `track` and optionally isolate one zero-based `channel`. The default `audioMode: "speech"` returns mono 16 kHz audio. `detail` preserves the source sample rate and mono or stereo channels; select one channel for sources with more than two. Both return up to 60 seconds of 16-bit PCM WAV. Oversized requests prompt a shorter interval instead of silently reducing quality.
- Within a Run, `read` reuses media metadata and identically requested clips and frames. Each read still verifies the source and charges returned media against the output budget. The in-memory result cache holds up to 16 entries and 8 MiB of encoded data, evicting least recently used results first.
- `read` can seek into long audio and video files, including MP4s with the index at the end. It seeks two seconds before the requested interval when possible, then trims on the original playback timeline. This skips decoding earlier frames but still reads and verifies the source. Files without a usable index may still be slow. Duration estimates for standalone AAC, MP3 and AMR streams no longer truncate requests.
- Media tools use `/usr/bin/ffmpeg` and `/usr/bin/ffprobe` with the `cache` protocol only inside a local Linux sandbox supporting stdin. They buffer verified input in temporary sandbox storage, without opening the original path. Each call has 20 seconds; a Run allows up to 16 probes, 16 decodes and 16 MiB of returned media. Unavailable durations are marked unknown. Originals stay intact. There is no unsandboxed retry.
- When direct input and on-demand tools are unavailable, compatible sandboxes can generate a preview in the model's supported formats (up to four encoding keyframes and the first three minutes of audio). Up to three files share a 20-second preview budget per message.
- Click ∞ in the Web or Native composer, or use `/endless`, to toggle unlimited main agent iterations for the current session. Use `/endless on`, `/endless off` or `/endless status` for explicit control. It defaults to off and preserves time limits and sub-agent limits.

- Preview audio and video in the Web composer. Switching models updates the hints for direct input, frames, soundtracks and workspace-only files. Oversized requests no longer clear the draft or existing attachments.
- Gemini presets on Google AI and Vertex AI now accept audio and video. MothX inlines up to 11 MiB of raw media per request, prioritizing newer messages and then attachment order. Skipped files stay in the workspace and history remains intact. Other media-capable protocols retain the 7 MiB per-file limit.
- Web and Chat Completions requests now share a 16 MiB body limit including Base64 encoding and message text. Anthropic Messages connections, including the default MiniMax connection, do not send native audio or video. Image-capable models can still inspect video frames.
- Use `/mode` to switch execution modes in the TUI. Tab now only completes commands and arguments in the prompt.
- Fixed approved Git pushes failing before SSH authentication because the Linux sandbox blocked UID lookup. Both legacy default deny lists are recognized automatically. Other custom lists are unchanged. Git failures now distinguish user lookup, public key authentication and host key verification errors.
- Overlaps between legacy `allowedRead` and `deniedPaths` now mask the denied paths without blocking unrelated commands.
- Agent AI review now allows low- and medium-risk operations by default and assesses external paths by their actual effects. Reviews can check target metadata once, read-only, with a 90-second review budget. The executing agent receives corrective guidance and can identify a blocked step in a compound command. “Continue” does not renew earlier grants.
- Agent mode now asks for a short description of each Bash command's purpose and expected effects. AI reviewers receive it alongside the command. The TUI, Native and Web UI show the description during approval and before the command in the transcript.
- The Web UI workbench now offers shortcuts to start a task or reopen a conversation. New chats prompt you to select a working directory before showing suggested tasks. Settings are grouped by purpose, with consistent buttons and selection highlights in both themes.
- Fixed the background preview overflowing its card and sliders losing track of the pointer during a drag in Native appearance settings. Backgrounds retain the original image colors at 100% opacity, 100% brightness, and zero blur.
- Upgraded MyGo in the Native desktop client from `v1.0.0-beta.12` to `v1.0.0-beta.14`. Chat now lets you quote selected Markdown in the composer and makes reasoning and activity toggles easier to click. Sidebar and History searches highlight matching text.
- Web UI and Native chat now group consecutive reasoning and tool calls in expandable summaries. Web UI batches streaming updates, resumes long conversations after a disconnect and marks the saved final reply for each successful run.
- Fixed Serve settings reverting after a Web UI save or restart, including workflows and CORS. An empty working directory allowlist continues to block overrides.
- Native and Web UI settings now open on providers and models. TUI `/settings` groups less common options in submenus while keeping Advanced security at the top level. Configure the terminal status line under Advanced settings in the TUI, and WeChat and Feishu on the Channels page.
- Fixed duplicate approval events, missing run IDs and stale requests on reconnect in Serve. When clients answer concurrently, only the first successfully committed answer takes effect.
- TUI, Native and Web UI now show read-only permissions for the active run and distinguish its mode from the next selection. ACP exposes the same summary through the discoverable `runPermissions` extension.
- Fixed one-time Git write grants remaining valid after a linked worktree registration file or a protected nested repository directory was replaced at the same path. Unverified Git layouts no longer qualify for ordinary repository grants.
- On Linux, local one-time Git write grants no longer cover source files or newly created nested repositories. A detected change to critical metadata stops that command and prompts a repository check without an automatic retry. Unsupported layouts such as bare repositories and alternate object stores are refused.
- Fixed open sessions retaining stale sandbox paths or levels after a settings refresh. Locally admitted Runs retain their backend, and agent-created worktree startup commands honor the child policy. The Web UI mode picker uses the server’s advertised modes.

- Preserved required Standard isolation across Serve sessions and workspace changes when the backend is unavailable. Remembering a command in the TUI no longer approves queued one-time requests. TUI, ACP, and Web UI now record the same sandbox capability fields. Web UI and Native show the Agent AI review preference regardless of the default mode.
- After a restart, Serve can resume polling a Web UI Responses request, including a continuation confirmed by the provider after tool results were submitted. Recovery verifies the original endpoint and request history without resubmitting results or running commands.
- Fixed Responses tool calls remaining marked as running after Serve crashed and closed the Run on restart. Unconfirmed side effects block automatic reconnection. Explicit API confirmation can start a new Run for a WebUI session using the original configured provider name.
- Hosted commands distinguish lost start, exit and cleanup acknowledgements. When the exit is unconfirmed, `jobs` can still read buffered output and `kill` no longer reports that the process finished.
- Fixed `jobs` skipping buffered output when the execution host reported a gap and splitting UTF-8 characters during live reads. Large stdout bursts no longer hide service connection errors still buffered on stderr.
- Added `mothx doctor --check-readiness` to validate managed v2 profiles and suggest fixes without launching exec-server or contacting container services.
- Updated to `mothx-runner v0.0.5`. The Linux build includes `mothx exec-server` for on-demand or session-resident hosting locally and over SSH. It needs bwrap but no separate Runner executable. Local on-demand Agent sessions can opt into separately approved Docker or Podman readiness checks against a supervisor-managed target.
- Sandboxed builds use writable task caches shared by ordinary commands under the same policy within a run. Changing the working directory affects only that command.
- Bash accepts `additionalWritablePaths`. In a standard sandbox the agent can request write access to several directories for one command without changing session or global settings. Permission errors do not trigger automatic retries.
- Standard Agent sandboxes now support one-time review for external file operations and commands with an explicit `workDir`. Background jobs are limited to the current run and 600 seconds. For explicitly requested local staging or commits, one review covers the synchronous command and the target repository’s Git metadata.
- Windows sandbox commands prefer PowerShell, with embedded `busybox.exe` available both as a utility and a fallback shell.

- Approval hardening now revalidates pending confirmations when the working directory, sandbox or approval policy changes, includes a bounded redacted change summary in AI file reviews, and sends unknown MCP tools and side-effecting browser actions through Agent-mode approval. Project `allow.json`/`bashWhitelist` rules work again for single non-hard-risk commands without covering blacklisted, high-risk or compound commands. Linked worktree Git grants include the shared config/packed-refs needed for commits, and unattended high-risk blocking parses quoted/comment text with the shared shell parser. Yolo/OS UI copy now warns about host process access outside the workspace. A unified resolved policy snapshot now carries source/mode reason, sandbox roots, effective tools, approval/reviewer state, interaction capability, policy version and digest across BuildAgent and Serve/ACP/TUI run intents. ACP settings patches and Native Serve/knowledge selectors no longer offer or accept legacy `plan` as a new selectable default; existing runtime compatibility remains read-only.
- Agent-mode Bash approval parses ordinary shell forms (quotes, redirects, pipes, assignments, keywords and wrappers such as `env`/`timeout`/`xargs`) and runs non-risky sandboxed commands directly instead of treating every unfamiliar command as approval-worthy. Risky commands, writes to dangerous devices and unparseable shell constructs still require approval, and `/dev/null` redirects no longer trigger the high-risk guard.

- The TUI and Web approval history explain AI review decisions in the selected language. Native translates known ACP startup errors and fixes.

- ACP stays available when individual runs fail to recover. It retries recovery in the background and no longer reports these failures as invalid configuration.

- New sessions default to `agent` with the standard sandbox. Explicit `yolo` settings, saved session modes and the forced WeChat and Feishu modes are preserved. Serve/API reads the top-level `mode` from `serve.json`.

- Agent mode now uses AI review when older settings omit `approval.aiAutoReview`. An explicit `false` remains in effect. If a previous version omitted the disabled value when saving, turn off AI review again after upgrading.

- The TUI always shows **Agent AI approval review** under `/settings` → **Defaults**. When enabled, reviews run in the background in Agent mode. Press `F2` to take over one request. Web and Native show the switch when Agent is the default mode. Advanced security groups a single sandbox selector with write confirmation and Bash prefixes.

- Agent checks each step of shell pipelines and command chains. Routine searches, focused Go tests and Git inspections run inside the built-in sandbox without approval.

- The mode picker now offers Agent, Yolo, and OS. Agent runs routine Bash commands in a sandbox by default and supports optional AI review of every approval request in global settings. `/plan` supports read-only discussion, session replay and version-specific confirmation.

### 💥 Behavior Changes

- **The built-in `deepseek-openai` provider now defaults to the OpenAI Responses API.** Its preset uses `api: "openai-responses"` against `https://api.deepseek.com` instead of Chat Completions, so new and default configurations use the Responses endpoint (`/responses`). MothX applies DeepSeek's documented stateless compatibility profile: `store`, `conversation`, `previous_response_id`, `include`, prompt-cache fields, `service_tier`, `safety_identifier`, and `truncation` are omitted, configured stateful modes (`previous_response_id`, `conversation`) and background runs are rejected during request validation instead of silently losing context, assistant images and unsupported file references are removed from input, and only function, `apply_patch`, and supported web tools are sent. Both official presets (`deepseek-openai` and `deepseek-anthropic`) now list only the currently documented `deepseek-flash` (text and image input) and `deepseek-v4-pro` (text) models; `deepseek-v4-flash` and `deepseek-v4-flash-vision-exp` were removed, and the default model is now `deepseek-flash`. Requests from sessions still carrying those retired Responses model ids are mapped to `deepseek-flash`, so existing configurations keep working instead of receiving a 400 from DeepSeek. Both official channels declare DeepSeek's hosted `deepseek_web_search` and `deepseek_read_url` tools by default, map `safety_check: {"level":"high"}`, and parse `usage.server_tool_use` counters. When the hosted tools conflict with names DeepSeek reserves (such as `find`) or with custom tools, the sanitizer keeps hosted search, aliases conflicting client functions to provider-safe wire names (for example `find` → `find_files`) consistently across the request, prompt, tool list, and execution/history mapping, and removes only names without a safe alias instead of silently dropping the hosted capability or advertising unavailable tools; local `web_fetch` is omitted when the hosted `deepseek_read_url` tool is declared. Provider presets also accept optional `stopSequences`, `userId`, and `safetyCheck` request defaults. Set `api: "openai-chat"` explicitly to keep the Chat Completions endpoint.

- **SQLite connections now take Linux OFD locks and open in defensive mode.** A POSIX record lock belongs to the (process, inode) pair, so any `close(2)` of any descriptor of a database file drops every lock this process holds on it; MothX opens the session database with a plain `os.OpenFile` (the write-permission probe on the entry-write path and the migration-failure snapshot copy), which silently stripped SQLite's writer lock and left the database unprotected against the other MothX processes sharing one session directory. Database files now use Open File Description locks, which survive such a close, and a process still using POSIX locks keeps conflicting with them, so a directory shared with an older build stays mutually exclusive. The driver also rejects a `_pragma` DSN value holding more than one SQL statement, and every connection opens with SQLite's defensive mode, which turns `PRAGMA writable_schema=ON`, `PRAGMA journal_mode=OFF` and `PRAGMA schema_version=N` into no-ops and refuses direct writes to a virtual table's shadow tables and to `sqlite_dbpage`; FTS5 content written through the virtual table, WAL, `REINDEX`, `quick_check` and `VACUUM INTO` are unaffected. Set `MOTHX_SQLITE_OFD_LOCK=0`, `MOTHX_SQLITE_STRICT_PRAGMAS=0` or `MOTHX_SQLITE_DEFENSIVE=0` to fall back, and `MOTHX_SQLITE_FDATASYNC=1` to opt into committing with `fdatasync(2)`; `mothx doctor` reports the modes in effect.

- **The `gitee` provider preset is removed; use `moark`.** Gitee AI's endpoint now redirects to Moark, so the duplicate `gitee` preset is gone and `moark` is the single Gitee-hosted gateway. Existing `gitee` entries in `settings.json` still work as custom provider configurations, `ai.gitee.com` base URLs are still detected as the `moark` vendor, and the shared vendor adapter is renamed from `gitee` to `moark`.

- **DeepSeek's Anthropic endpoint now uses the official model catalog.** The built-in `deepseek-anthropic` preset exposes `deepseek-flash` (text+image input) and `deepseek-v4-pro` (text-only) instead of the undocumented `deepseek-v4-flash` and `deepseek-v4-flash-vision-exp` ids. Requests from sessions still carrying those retired ids are mapped to `deepseek-flash`, so older configurations keep working instead of receiving a 400 from DeepSeek.

- **Context compaction now triggers on the full request budget and uses new defaults.** Automatic compaction runs when the frozen system prompt, tool definitions, session information and messages to replay reach `compaction.threshold` (default `0.65` of the model context window; output reservation and the tool-result guard can trigger it earlier) instead of about 80%. Planning uses `compaction.targetRatio` (default `0.35`) and `compaction.keepRecentTokens` (default `0` derives a budget from 20% of the window clamped to 4096–65536 tokens and adjusted for fixed costs), preserves the current user message and recent complete tool exchanges, and skips summarization when no safe cut exists; explicit forced compaction can still produce a summary-only checkpoint. Text is estimated with the embedded DeepSeek V3 tokenizer, and `compaction.template` defaults to `auto`, selecting a focus from recent requests and tool results (or `default`, `code`, `conversation`, `review`, `debug`, `architecture`, `task`, `team`, `research`).

- **Project-level `.mothx/mcp.json` servers require explicit trust, and stdio servers no longer inherit host credentials.** Servers declared by a project configuration are skipped until that configuration is trusted; the trust ledger stores a content digest (saving through the management UI approves the new content automatically) so editing the file invalidates approval. MCP stdio servers now inherit only a non-secret base environment allowlist (such as PATH, HOME, locale, temporary-directory and OS/shell variables) plus the server's explicit `env` entries instead of all of `os.Environ()`.

- **Serve endpoints no longer return plaintext credentials and apply local request guards.** `GET /api/settings` and `GET /api/serve/config` return masked secret references/values; sending a masked value back preserves the stored secret, while authentication tokens are scoped to the running server process and must be reloaded after a restart or token removal. `PUT /api/settings` is a sparse patch of the submitted top-level keys that preserves unknown fields and rolls back if applying the settings fails, with a 4 MiB body limit. The OpenAI-compatible Serve API validates loopback Host headers, rejects foreign Origin/Referer on state-changing and WebSocket requests, requires JSON Content-Type for state-changing bodies, and serves CORS preflight outside authentication. ACP `mothx/manage/mcp/set` now returns immediately and reloads MCP servers asynchronously (each session bounded by 15 seconds); its response no longer includes `reloadedSessions`.

- **The high-risk bash guard applies to every unattended or forced source.** The hard block on dangerous commands is no longer limited to channel-enforced mode: channel, Cron, CLI and unknown-source runs are covered, and subtrees, helper roles and child runs inherit the guard. Interactive approval remains independent.

- **macOS Seatbelt separates read-only and read-write paths, and the container images run as non-root.** The sandbox profile no longer grants write access to `~/.mothx` and applies read-only rules to `AllowedRead`/`ReadOnlyPaths`; all Docker runtime stages now run as the non-root user `mothx` and own `/workspace`.

### ✨ New Features

- **TUI `/model` and `/defaultModel` walk one picker flow and continue into `/think`.** Both commands use the same provider → model picker over the factory-resolved catalog, so `/model` switches the provider too; confirming applies the choice to the running process only for `/model`, while `/defaultModel [project|global]` persists it to the scoped `settings.json`, and `/model <id>` keeps its direct switch. Whenever the chosen model supports reasoning, the thinking-level dialog follows every model change: `/model` keeps the confirmed level in this process, `/defaultModel` saves it as the scoped `defaultThinkingLevel`, Esc at the thinking step skips the level while keeping the model change, and a non-reasoning model ends the flow after the model step. The old single-list `/model` dialog is gone.

- **`mothx acp` now speaks ACP v1 and ACP v2 on one endpoint.** The connection negotiates its wire version during `initialize`: v1 clients keep today's behavior unchanged, while v2 clients get the v2 initialize shape (`capabilities`/`info`, `-32022` version errors), v2 session setup responses (`configId` config options, `type`-tagged slash commands), the v2 prompt lifecycle (`session/prompt` acknowledges the inserted user message with `{messageId}` and reports completion as a `state_update` carrying `stopReason`, including `error` after insertion), `requires_action` state while an approval or question blocks the run, `$/cancel_request` cancellation for pending decisions on `session/cancel`/`session/close`, `session/resume` history replay via `replayFrom` with `replay_complete` plus a current-state snapshot, and v2 tool-call/plan/diff/config/permission translations. v2 prompts honor `idempotencyKey` through the shared durable submission store, so a retry returns the original `messageId` instead of inserting twice. The MothX artifact projection becomes the `_mothx_artifact` custom update on v2 connections. Tool content streams as `tool_call_content_chunk`, execute-kind tools (bash) project as Agent-owned display terminals (`terminal_update` + `terminal_output_chunk` + `exitStatus`) referenced via `ToolCallContent.terminal`, subagents use the standard `subagent_update` on the parent session, and a prompt whose user message was not yet inserted is answered with `-32800` on cancel/close. Session-not-found errors use `-32002` with `data.sessionId` on v2, a `method` message carrying `id: null` is rejected with `-32600`, and replayed user messages reuse the prompt's `messageId`. Subagent content events are delivered on the child's announced `sessionId`, and `state_update.background` lists child agents still running while the session foreground is idle, plus async bash jobs projected as Agent-owned terminals. Session-not-found errors use `-32002` with `data.sessionId` across session-scoped requests, unfinished supervised (ESM) objectives appear as synthetic `esm_<id>` tool calls in the background list, and a capability-gated method returns `-32601` when its capability was not advertised. Vendored ACP v1/v2 schema fixtures and wire-conformance tests pin both encodings.

- **New Moark Model: `deepseek-v4.1-flash-1214`**
  - Added `deepseek-v4.1-flash-1214` to the `moark` provider at the top of the preset list, with the same parameters as the other DeepSeek V4.1 Flash entries: a 1M context window, reasoning support, and text+image input; no default max_tokens is sent. Because preset order is also the fallback when no default model is configured, an unconfigured Moark session now defaults to `deepseek-v4.1-flash-1214`.

- **New Moark Model: `qwen4-35b-a3b`**
  - Added `qwen4-35b-a3b` to the `moark` provider: a multimodal reasoning model with a 1M context window, text+image input, a 65,536-token output ceiling, and the endpoint's thinking switch (no `reasoning_effort`) for thinking levels.

- **New Moark Model: `MiniMax-M4`**
  - Added `MiniMax-M4` to the `moark` provider: MiniMax's multimodal reasoning model with a live-verified 1,048,576-token context window, a 262,144-token output ceiling, and text+image+video input. Thinking strength uses the verified `reasoning_effort` parameter with MiniMax's documented `low`/`medium`/`high`/`xhigh`/`max` scale (MothX's `minimal` folds onto `low`); MiniMax-M4 always reasons (adaptive thinking), so an explicit off leaves the endpoint's default enabled mode.

- **New Moark Model: `kimi-k3.2-flash`**
  - Added `kimi-k3.2-flash` to the `moark` provider: a multimodal reasoning model with a 1M-token context window, a 262,144-token output ceiling, and text+image input. Thinking strength uses the verified `reasoning_effort` parameter through the `kimi` thinking format (`low`/`high`/`max`; MothX's `minimal`/`low` map to `low`, `medium`/`high` to `high`, and `xhigh`/`max` to `max`).

- **New MiniMax Model: `MiniMax-M4`**
  - Added `MiniMax-M4` to the official `minimax` provider (Anthropic-compatible endpoint) with the same model-side parameters verified live for the Moark entry: a 1,048,576-token context window, a 262,144-token output ceiling, and text+image+video input. Thinking is enabled by default and intensity rides the adaptive `output_config.effort` format, whose `low`/`medium`/`high`/`xhigh`/`max` scale matches MiniMax-M4's documented effort levels (MothX's `minimal` folds onto `low`).

- **New Volcengine Model: `minimax-m4`**
  - Added `minimax-m4` to the `volcengine`, `volcengine-agentplan`, and `volcengine-codingplan` presets: MiniMax's reasoning model with a 1,048,576-token context window and text+image input. The standard channel declares the verified 262,144-token output ceiling, while the plan channels use their shared 100,000-token output cap.

- **New Volcengine Models: `doubao-seed-2-2-turbo-261215`, `coze-2-2-turbo-261215`, `doubao-seed-2.2-turbo`, `coze-2.2-turbo`**
  - Added `doubao-seed-2-2-turbo-261215` and `coze-2-2-turbo-261215` to the standard `volcengine` preset, and `doubao-seed-2.2-turbo` and `coze-2.2-turbo` to the `volcengine-agentplan` and `volcengine-codingplan` presets. All four are reasoning models with a 1,048,576-token context window and text+image input. The standard channel declares a 262,144-token output cap, while the plan channels keep their shared 100,000-token cap.
  - `doubao-seed-2.2` and `doubao-seed-2-2` model IDs now also use the Doubao Seed `minimal`/`low`/`medium`/`high` thinking-effort scale.

- **Adaptive context compaction for histories larger than the context window.** Each summary request runs in an isolated transient agent that inherits no parent system prompt, session metadata or tools; when the selected material fits, it has up to 10 turns and only `submit_checkpoint({"summary":"..."})`. If the request is estimated over the window or the provider rejects its size, the agent receives an overview plus read-only `context_read` and `context_search` tools over the selected history in memory, can keep bounded work notes between pages, and gets a reading budget scaled from 10 to 100 turns (only submission is available on the last turn). Transport retries do not consume turns; if the budget is exhausted or the material still does not fit, MothX splits it at safe message boundaries and carries the summary forward. Only a successfully submitted checkpoint replaces history, and cancellation or failure never commits a partial summary.

### 🔧 Improvements

- **TUI Ctrl+O details modal no longer re-wraps the whole transcript on every event.** The modal now caches the wrapped form of each detail block (one transcript message, one tool result, one sub-agent activity log) and re-wraps only the blocks whose source text changed, so a streaming delta or a new tool result no longer re-wraps every line of a large detail view. The assembled view is still dropped while the modal is closed and on close, the tab targets and the message→tool-result lookup are cached per content version instead of being rebuilt on every frame, the footer is no longer rendered a second time just to measure its height, and the plain-text path of the shared ANSI wrapper skips the ANSI parser it does not need. A 40-result / ~8000-line detail view renders a streaming delta in ~0.4 ms instead of ~23 ms, with ~0.3 MB of allocation instead of ~14 MB. Behavior and rendered output are unchanged.

- **`modernc.org/sqlite` upgraded from v1.55.0 to v1.64.0** (SQLite 3.53.3 → 3.54.1, with `modernc.org/libc` v1.74.1 → v1.80.1). Connections open with `SQLITE_OPEN_NOMUTEX`, statements prepared with `Prepare` use `SQLITE_PREPARE_PERSISTENT`, and on Go 1.27 numbers scan straight into their destinations instead of boxing every value; prepared statements are no longer re-planned on every execution, and binding many parameters is no longer quadratic. A zero-length BLOB now reads as an empty `[]byte` instead of nil, and closing a connection finalizes the statements it still has open.

- **MothX Native runs on MyGo v1.0.0-beta.12.** The upgrade from v1.0.0-beta.10 brings the beta.11/beta.12 UI fixes (list scroll retention across rebuilds, arrow-key focus navigation and Escape focus handling, Linux PRIMARY selection with middle-click paste, glyph raster stability) into the Native client. Assistant transcript markdown now preserves soft line breaks like the TUI instead of collapsing them into spaces, and the Linux/macOS release builds carry `mygo_nowebview` — the tag now works on those platforms — so a Native-only binary no longer links or loads WebKit.

- **`make npm-publish-all` reuses only a current local build.** Publishing no longer recompiles every platform unconditionally, and it can no longer ship stale binaries: `build-all` stamps `bin/.build-provenance` with the version (including `git describe`'s dirty marker) and git revision, and publishing reuses the artifacts only when that stamp matches the current release and no Go/embedded build input is newer than the oldest binary. A different commit, a new tag, a dirty tree that no longer matches the stamped version, source edited after the build, or a missing artifact triggers a full rebuild. Set `NPM_FORCE_BUILD=1` to force a rebuild before publishing.

- **GoStreamingMarkdown v0.1.8**
  - Upgraded the streaming Markdown renderer from `v0.0.6` to `v0.1.8` for print mode, the local TUI, and the Channels remote TUI. `<br>`, `<br/>`, and `<br />` now start a new line in paragraphs and table cells (tag names are case-insensitive), including when a streaming tag arrives split across chunks, and multi-line table cells wrap by line instead of overflowing. Indented table examples stay literal code, `\(...\)` formulas may span lines, a `\$` inside a formula is preserved, emphasis next to full-width CJK punctuation keeps the punctuation outside the emphasis, a closing code fence may be longer than the opening one, escaped asterisks inside emphasis render literally, list continuations keep multi-line formulas, a streaming line starting with `|` is held as a candidate table header until the next line decides, a backslash before a CJK character is preserved, and narrow widths wrap by character instead of overflowing. `gsm.NewStream`/`gsm.Render` keep their signatures and `nil` still selects the default dark theme.

- **vibe-browser v0.1.8**
  - Upgraded the browser automation SDK with live accessibility-snapshot refs (`@N` plus strict `loc=css:`, `xpath=`, `loc=href:`, and `loc=role:` targets), `snapshot locators=true` output for stable role/name locators, and serialized direct-mode SDK commands so concurrent callers cannot interleave a navigation with an action. It also adds configurable wait timeouts for selector/text/URL waits, navigation `waitUntil` waits that follow the navigated frame's lifecycle events instead of any load event, direct connection to a DevTools page WebSocket endpoint, and the `PUT /json/new` target creation newer Chromium requires. The browser tool forwards the `locators` snapshot option and an optional `timeout` (milliseconds, default 30 seconds) for `wait_for_selector`, `wait_for_text`, and `wait_for_url`; every selector field accepts the v0.1.7 target forms, and the built-in `vibe-browser` Skill and tool docs document both.

- **Configuration persistence is atomic and cross-process safe.** Settings, `env.json`, allow-lists, Serve and A2A configuration writes use a shared 0600 atomic-replace writer with a process mutex and OS file lock (Unix flock / Windows LockFileEx); default settings creation uses `O_EXCL`, and a corrupt `allow.json` is no longer silently overwritten. Sparse settings patches keep unknown fields, and an apply failure restores the previous file.

- **MCP client and server lifecycles are bounded and cancellable.** Unix stdio servers run in their own process group and Cancel/Close terminates the whole group; clients send `notifications/cancelled` for abandoned requests; the stdio server handles `tools/call` asynchronously and supports cancellation. Tool/resource/prompt pagination caps cumulative entries (5000), total bytes (32 MiB) and rejects repeated cursors.

- **Provider retries honor `Retry-After` and jitter, and SSE parsing is more tolerant.** OpenAI, Anthropic and Google retries wait for the `Retry-After` header (seconds or HTTP date, capped at one minute) and add ±20% jitter to larger backoffs. The shared SSE reader accepts `data:` without a space, aggregates multi-line data frames, supports gateways that put one complete event per line, limits a single line to 16 MiB, and reports invalid JSON instead of silently dropping it.

- **Serve streaming, replay and trajectory requests no longer load or block without bound.** WebSocket replay paginates all three event streams in 500-event pages instead of truncating at 200, and the broker's atomic subscribe+resync+seq API removes the replay boundary race. Session trajectory reads fetch a bounded window per stream (with SQL high-water queries) instead of the entire history; request bodies are limited (16 MiB run submission, 4 MiB settings, 10 MiB chat, 1 MiB for most JSON endpoints); SSE/non-streaming runs observe client disconnects, the broker stops spinning after close, and SSE write errors are propagated.

- **MothX Native ACP lifecycle fixes.** The ACP client has a synchronous `Shutdown(timeout)` that waits for process exit and escalates to kill, and Linux children request parent-death signals; `$/cancel_request` cancels matching pending decision cards, an incompatible protocol version triggers an immediate rollback when one is pending, and selecting another session is blocked while a new session is being created so drafts and attachments are not lost.

- **Smaller hardening and cleanup.** HTTP stats `pageSize` is capped at 200 in the DB, HTTP and standalone server; installers validate their target directory (Windows uninstall only removes a real MothX install via PowerShell, `install.sh` bounds `MOTHX_NODE_HOME` under `$HOME/.mothx` and verifies the Node.js archive SHA-256), Windows temp script names use a GUID, npm scripts pass values via argv/env and validate semver, channel logs record message length instead of content, ACP titles truncate by rune, the `[diag-submit]` log is removed, and the repository is `gofmt`-clean.

### 🐛 Bug Fixes

- **DeepSeek Anthropic streaming now follows the documented compatibility rules.** The final `message_delta.usage` is authoritative instead of "first value wins", including explicit zeros and `server_tool_use` search counters; the nameless `data: {"error":...}` wait-timeout frame is preserved and retried before any visible output; `tool_choice` maps `none`/`required`/`function` (forcing is downgraded to `auto` while thinking, where DeepSeek rejects it); DeepSeek thinking keeps a requested `top_p` while dropping `temperature`; assistant images are replaced with `[Unsupported Image]` instead of causing a 400; and user/tool-result files map to document blocks, with text decoded inline and Files API references carrying the required beta header.

- **DeepSeek Anthropic advanced request features are now mapped instead of dropped.** `ChatParams` carries `stop_sequences` (16 sequences / 512 bytes enforced), Anthropic `metadata.user_id`, DeepSeek's `safety_check: {"level":"high"}`, and per-tool `defer_loading`; an all-deferred request keeps the first client tool loaded as the API requires. Tool-search `tool_reference`/`tool_addition` blocks can be sent and replayed; DeepSeek tool results carry image and tool-reference blocks inside `tool_result.content` while other Anthropic-compatible endpoints keep their historical top-level media layout, and hosted `server_tool_use`/web-result blocks preserve their streamed input and original wire JSON across turns. DeepSeek's official Anthropic channel now enables `deepseek_web_search` and `deepseek_read_url` by default, never mixes in another server tool, clears client `defer_loading` because DeepSeek forbids lazy tools alongside those hosted tools, and aliases client declarations whose names collide with DeepSeek's reserved web actions such as `find` (`find` → `find_files`) instead of dropping them.

- Restored TUI sessions render assistant replies as Markdown and support `/btw` and `/compact` immediately. `/sessions set` and `del` check the resolved session ID when protecting the current session. Help and completion now include `fork`.
- `/allowautoedit` and `/alloweditpath` apply permission changes after a successful save. `/allowautoedit` rejects invalid scopes. `/cron run` requests immediate execution from the scheduler. `/env list` opens the variable list, and `set`, `unset`, and `clear` update the configuration directly.
- Under a yolo parent, `subagent_spawn` inherits yolo for an agent-mode request, subject to declared member capability limits. Omitting the working directory honors the member’s fixed directory. A failed first submission releases the child slot, and `subagent_wait(handle)` can report an unanswered question after its notification has been read.
- **ESM lifecycle, ownership, and steering are now consistent across TUI and WebUI.** WebUI acquires a separate canonical execution lease for each worker/critic/audit/recovery Role instead of reusing one lease across different RunIDs. ESM objectives now carry a stable revision, so editing or replacing a target discards stale Role results instead of completing the new target with old evidence; Role state writes are fenced by the active execution lease. Usage accounting no longer re-injects unchanged steering, guidance cannot cross objective edits/replacement, and ESM completion/admission failures are surfaced instead of silently dropped.
- **TUI `/browser` no longer fails with "session runtime lease was lost" after a completed run.** Capability changes now re-reserve an idle session through the shared mutation lease before persisting, so the released execution-lease tombstone from the previous Run no longer rejects the change as a delayed write. Runtime capability state is only updated after the durable write succeeds, which also covers ACP `session/set_config_option` and every other Runtime capability toggle.
- **Moark `qwen4-35b-a3b` no longer sends an unsupported `reasoning_effort`.** The model preset now declares the endpoint's thinking-only format, so the first request uses the thinking switch instead of failing with a 400 and an extra retry before the same behavior settled in.
- **TUI execution correctness and lifecycle hardening.** System-initiated work (`/systeminit`, `/compact`, ESM automatic continuations) now goes through the shared `SubmissionCoordinator` and execution admission instead of calling the Agent directly, so it can no longer replace a queued prompt's event stream; `/compact` also takes the session execution lease in Serve and channels. Answering the last pending question resumes the durable run from `waiting_for_question`, strict numeric parsing no longer turns `1abc` into option 1, and the custom-input option enters a real free-text flow. Tool approvals no longer silently cancel queued follow-up prompts. Multi-line pastes that start with a command name are submitted as prompt text rather than executed. `/clear` is view-only: it resets the TUI transcript rendering without cancelling runs, discarding the agent, resetting usage, or dropping pending attachments and active skills. Session-load decision recovery is owned by the shared Runtime and uses durable execution facts, so opening a session cannot terminalize another live process's pending approvals/questions; decision registration rolls back when the pending record cannot be persisted. `/reload` shares the bounded shutdown path (ESM abort, run finalization, print-queue drain) and, on a shutdown timeout, never closes databases or spawns the reload child on top of an in-flight write. Clipboard image reads run asynchronously with a deadline and discard results that arrive after a session switch. Background-run replay attributes messages by RunID through the canonical EventStore instead of transcript-length heuristics, mailbox-wake projections verify the session identity, and editor Up/Down navigate wrapped visual lines before falling back to input history.
- **Configuration safety and dialog polish.** The `/env` dialog no longer overwrites a corrupt or unreadable `env.json` with an empty configuration: load failures block saving and offer an explicit back-up-and-rebuild path. `/cron enable|disable|run` now surface update failures instead of printing success. Model and environment dialogs are fully translated, and stale online-model discovery results are dropped by fetch generation.
- **Bounded goroutine lifecycles across adapters.** The public SDK provider bridge no longer leaks one abort-watcher goroutine per model call: internal `provider.ChatParams.Abort` is now a bidirectional channel and both conversion directions pass it through directly, preserving the public `agent.ChatParams` API. Serve `SessionPool.GoCtx` cancels its shutdown-context watcher when a background task returns instead of leaving it parked until process shutdown. WebUI WebSocket subscriptions retire their resync watcher on unsubscribe, re-subscription, replay failure, and disconnect. Unauthenticated UDP `database_rebuilt` notices are checked against the cached connection set before spawning work and coalesced per watcher/path. ACP read-only `mothx/manage/*` probes and Cron scheduled/manual jobs now have bounded concurrency (4 slots each; a full pool returns a structured busy error, and due jobs without a slot stay unclaimed for the next tick). Focused regression tests and a review note cover all six paths.
- **MothX Native's "Home only" background now covers the composer.** With the background scope set to Home only, the image and its theme veil span the whole Home body (empty state and composer) instead of stopping above the input box; the input box keeps the translucent over-image surface it has with the app-wide scope, and the band below it shows the background instead of a flat shell color, so the Home page looks the same in both scopes.
- **Polished MothX Native's task-monitor session-info and conversation-summary cards.** The two cards keep clear spacing instead of stacking flush; the session title clamps at two lines, and the model/usage lines share one icon-plus-ellipsized-line anatomy so nothing rides into the card padding. Each expanded me/AI digest turn is left-aligned and full-width: short turns no longer indent through centering and long lines ellipsize inside the padding instead of being cut at the card border; the card height now derives from its content, so the collapsed card keeps its bottom padding and the expanded card leaves no dead space. The question pip rail beside the transcript now makes room for the task-monitor dock instead of floating over its cards.
- **Git command discovery now works on Windows/macOS/Linux.** Every path that shells out to git (the task-monitor worktree changes, Serve change/diff, worktree apply and changesets) resolves the binary through one shared lookup: PATH first (PATHEXT-aware on Windows), then the well-known install locations per platform (Git for Windows under Program Files or the user profile, Homebrew/MacPorts, /usr/bin, /snap), so a Finder-launched macOS app without a Homebrew PATH still finds git. The Windows probe does not depend on Unix execute bits (stat carries none there), and an unresolved lookup keeps the bare `git` name so spawn errors stay familiar.
- **Fixed the task monitor's Changes section misreporting "not a git repository".** The monitor ran git status in the launch-time quick-start scratch (never a repository) instead of the session's real working directory; one shared resolver now decides the working directory (open session's canonical cwd > visible workspace > launch directory, the same priority worktree isolation uses), so Changes reads, skills/MCP queries, and the environment display all follow the session's real cwd and a real repo is never misclassified.
- **Removed the task monitor's Sources and Web pages sections.** The dock now shows session info, the conversation digest, environment, sub-agents, background processes, skills & MCP, artifacts, and changes; the Sources attachment fetch and the Web pages tool projection are gone with them, so no management requests are made for the removed sections.
- **MothX Native's task monitor reads working-tree changes from Git.** The per-session file-effect ledger and its `mothx/session/file-effects` ACP projection were removed; the monitor's 变更 section now runs `git status --porcelain` in the session working directory, so it reflects the live worktree (including files produced by shell commands) instead of persisted run snapshots.
- **The TUI no longer prints a long submitted line twice.** Transcript lines queued for Bubble Tea's unmanaged print path are hard-wrapped one cell narrower than the terminal. The print path is the only one that does not clamp its lines to the terminal width (the managed frame runs every line through `ansi.Truncate`), and Bubble Tea only erases the rest of a printed row for lines narrower than the terminal: a row that reaches or exceeds the last column therefore wraps in the terminal and either leaves the tail of its last physical row holding stale content from the previously rendered frame (the input box's own wrapped line, reading as the submitted input printed twice) or leaves an extra row between the wrapped rows. Thinking and assistant blocks hit this structurally, because their first row is the prefix plus a full wrap width, i.e. exactly the terminal width. The one-cell margin keeps every printed row inside the terminal, so the renderer always erases the rest of the row, nothing depends on the terminal's last-column behaviour, and the common case of East Asian Ambiguous punctuation (… — “ ” · →) that terminals render one cell wider than the width calculation is absorbed.
- **The TUI no longer lets split-paste coalescing swallow a real Enter.** An Enter is only deferred and coalesced into a paste when it still belongs to the same machine-speed burst as the preceding input events (a real split paste). When the user presses Enter and keeps typing, the Enter submits immediately and the following keys start the next input, instead of being appended to the still-unsubmitted input as a pasted newline (which showed an extra line of the input content in the input box, missing its first character). Batches whose timestamps are distorted because the update loop stalled while keys piled up are treated as submits too.
- **TUI sessions now generate and show titles for every provider.** A successful Run starts one Runtime-owned, best-effort title request after the submission completion barrier, using the provider and model that executed the Run; DeepSeek's in-band title still wins when present, while providers without that extension use a Runtime-built transient title subagent: it has no session manager, persists no messages/reasoning/tool results, registers only `read`, `ls`, and an in-memory `set_title` tool, accepts a title only through a `set_title` tool call, and inherits the main Agent's thinking level and effective max tokens. A missing native title, assistant text without `set_title`, or a failed subagent leaves the session untitled for a later retry instead of persisting the first user message as if it were AI-generated. Existing titles are never overwritten, one request is serialized per session, and cancellation cannot leave a late durable write. The footer truncates only when the complete `mode | model | path | title` first row exceeds the terminal width; it truncates (and, if necessary, omits) the title before the path, and the second-row status column no longer reduces the first row's available width. The TUI title path emits no process-log lines, so best-effort title work cannot corrupt the managed terminal UI.

- **Security hardening across file access, probes and token handling.** Skills, context files, expert bundles and grep resolve symlinks within their root (`util.ReadFileWithin` with `EvalSymlinks`/`Lstat`) and grep skips symlinks instead of reading host files. Provider probe endpoints validate scheme/host and block loopback, private, link-local and cloud-metadata addresses while validating redirects; ACP provider discovery redacts API keys from errors. SkillHub sends its bearer token only to the configured HTTPS (or loopback) origin and drops it across cross-origin redirects; image generation downloads from the same origin only, validates redirects, caps the response body, and limits `n` to 1–4. Install/uninstall scripts no longer pass untrusted values to shell deletion or predictable temp paths.

- **Runtime correctness and lifecycle fixes.** Lease-loss watchers capture the watched run/generation and re-check under the transition lock so an old generation's signal cannot cancel a new Run; decision cleanup respects `resolving`, re-checks pending state, and rejects duplicate resolvers. Stream failures now retry with backoff until cancellation, lease loss or an unrecoverable error instead of stopping after a fixed two retries. Follow-up runs persist the intermediate assistant entry before continuing; blocked tool calls mark their execution record interrupted; the artifact collector holds its lock across Register/Close and cleans up failed status writes; Shutdown releases only the SubmissionCoordinator it cleared; the ownership cache evicts entries at a 1024 bound; Cron `Stop` waits boundedly, `RunNow` no longer races the WaitGroup, durable completion failures surface on the job, and DOM+DOW schedules honor the month constraint.

- **Session and knowledge-base persistence fixes.** The entry-write path checks permissions instead of opening and closing the database file (which stripped POSIX locks); session deletion removes `session_child_runs` and can retry EventStore cleanup after the session is gone; a schema newer than the build is rejected without rebuilding, migration 22 is idempotent, `requiredSchema` checks `rows.Err`, and compatibility rebuilds only trigger on schema-shape errors. EventStore manifest failures leave a recoverable layout instead of failing the append after partial state; knowledge-base deletion cascades through all `knowledge_*` tables and snapshots/FTS, legacy migration takes a cross-process lock, and background index jobs are cancelled and awaited on close. `RunInTx` rolls back when commit fails, and DAO dynamic identifiers are whitelisted while LIKE prefixes escape metacharacters.

- **Serve, ACP and client fixes.** Draft `path` targets in files/git APIs are checked against `allowedWorkDirs`; ACP `manage/mcp/set` avoids synchronous reload stalls in its read loop; ACP read-only probes and Cron jobs stay bounded; macOS Seatbelt read-only paths remain read-only; SSE/WebSocket requests clear inherited HTTP timeouts and CORS preflight no longer gets a 401; the trajectory and provider tool endpoints enforce their limits; native shutdown, cancellation and session-creation flows no longer orphan ACP processes or lose input.

## v1.3.109

### 💥 Behavior Changes

- **Desktop (Electron) is deprecated; MothX Native is the primary desktop client.** The `desktop-release.yml` workflow no longer runs on version tags and remains only as a manual compatibility bridge that can never mark a release as latest; `native-release.yml` is the sole automatic publisher of desktop artifacts (Linux binary/deb/tar.gz/PKGBUILD, macOS dmg, Windows exe/setup). The root Makefile help lists Native first and marks the Desktop targets deprecated. New bilingual guides (`docs/en/native.md`, `docs/zh/native.md`) cover installation, the feature surface, and migration; `desktop.md` carries a deprecation banner with a named removal condition (delete `desktop/` and its entry points once a full release cycle ships no Desktop assets and no manual compatibility build was needed). No canonical data moves: sessions, transcripts, and configuration stay in the shared Runtime, so Desktop users switch shells without migration.

### ✨ New Features

- **A Router ACP profile can set the external worker's default model.** `acpAgents` now accepts an optional `model` field, applied by the Runtime when it creates the remote worker session. MothX uses the standard ACP `configOptions` model option (`category: "model"`) and falls back to the deprecated `models`/`session/set_model` wire only for a worker that advertises no modern option. Leaving `model` empty preserves the third-party Agent's own default behavior. A configured model that the worker does not offer fails the delegation with the available choices instead of silently running a different model, and a resumed session with no returned catalog keeps the Agent's persisted selection. The profile's model is editable from the TUI `/router` panel, the WebUI Router Worker settings, and Desktop Router Workers, and is projected in the shared Runtime catalog.
- **Router now has one worker-management signature and a loopback MCP bridge.** Router mode registers exactly one tool, `delegate_worker_mgr`, whose `delegate`/`spawn`/`status`/`list`/`send`/`wait`/`destroy`/`integrate`/`answer` actions cover the whole external ACP worker lifecycle; the local `delegate_subagent` and `subagent_*` tools no longer appear in Router and no longer advertise Router-only fields. A local stdio worker can receive one MCP server, `mothx-worker`, in `session/new|load|resume`, authenticated by an in-memory per-child bearer token. Its single `worker_mgr` tool supports `context`, `report` (notice/progress/finding), and `ask` (durable `DecisionQuestion` answered by the lead through `delegate_worker_mgr(action=answer)`), with bounded bodies, per-child rate limiting, dedupe keys, and session-scoped JSONL evidence (`worker-messages/<sessionId>/worker_messages.jsonl`, removed with the session). Findings enter lead context as `[WORKER_FINDING]` and may wake an idle lead; notice/progress never do. The bridge binds `tcp4 127.0.0.1:0` lazily, never uses stdio/SSE/public URLs, projects `mcpBridge=unavailable|unreachable|disabled` without blocking a task, including when bridge registration or listener startup fails. A token lives for the worker's remote session, not one turn: a post-terminal bridge call returns a `child_terminal` MCP tool error and the next `send` re-enables the same credential, while destroy/close, session shutdown, or process exit revokes it. The `delegate_worker_mgr` description publishes a capability summary derived from the same resolved state (report/ask, attachments, write, terminal, resume) and names why the bridge is unavailable. Worker activity is projected read-only in the TUI `/router` panel, ACP `mothx/worker/messages`, WebUI `GET /api/sessions/<id>/router`, and the Desktop Router composer; only the lead can answer a question. Profile `driver`, `mcpBridge`, and `capabilityOverrides` are editable from the TUI panel, WebUI Router Worker settings (`PATCH /api/acp/profiles`), and Desktop Router Workers settings (`mothx/manage/acp/profiles/patch`). `mothx doctor` now also verifies that the listener closes after its last token. See `docs/en/tools.md` and `docs/en/configuration.md`.

- **MothX Native accepts files dragged from another application as composer attachments.** Dropping images, video, audio, or documents anywhere in the window (or on the composer, which highlights while files are over it) routes through the same Native intake as the file picker: workspace files travel as `resource_link`s, outside files and clipboard images are embedded within the request budget, and duplicates are ignored. Folders are rejected rather than walked, because expanding an arbitrary tree could attach credentials, dotfiles, or other files the person never chose; open the folder and drop the files you mean. Two dropped files that share a base name keep the shortest distinguishing path suffix (for example `a/foo.jpg` and `b/foo.jpg`) so the prompt and the chip retain the path information a bare file name loses; a collision introduced by a later drop renames the earlier attachment too, and removing it restores the bare name.
- **MothX Native's floating surfaces share a nonlinear popup motion and a backdrop filter.** Every drawn dialog, the plan-progress floating panel, and every drawn popover/context menu (including the composer attachment menu) now enters oversized on a non-linear spring and closes by shrinking directly. Dialogs and menus are filled with a blurred, tinted backdrop filter instead of an opaque surface, while the modal scrim fades under the panel that scales.
- **MothX Native project branches now expand and collapse on a non-linear spring.** Clicking a sidebar project drives the branch height with a critically damped spring while its sessions are clipped and faded into view, so the task tree below makes room smoothly; the chevron turns a quarter turn along the same progress instead of swapping icons. The expanded set stays a Native presentation preference, and the spring jumps straight to its target when the desktop asks for reduced motion.
- **MothX Native's sidebar and task-monitor dock now spring between widths.** Opening or closing the sidebar drives the left column between 220 and 52 DIPs on a critically damped spring, so the workspace follows without a jump; the full sidebar is revealed by the growing clip and fades out to hand over to the icon rail, never showing an empty strip. Closing the right task-monitor dock likewise slides its panel out before it leaves. The spring jumps straight to its target when the desktop asks for reduced motion.
- **MothX Native's Settings view now animates selection and page changes.** The active pill in the Settings category and section rails slides between rows on a spring, and the icon and label accent follows it instead of switching in one frame; a category change fades the new section list in, while the detail pane slides and fades in the direction of the selected row. Selecting a section animates only the detail pane, and a primary sidebar tab change slides 10 DIPs from the clicked direction and fades in from 0.88. Reduced motion jumps straight to the target.

- **New Gitee/Moark Model: `hy4`**
  - Added `hy4` to the `gitee` and `moark` providers: a reasoning model with a 1M context window and text-only input, using the `deepseek-v4.1` reasoning-effort scale with no default max_tokens.

- **New Gitee/Moark Model: `step-5`**
  - Added `step-5` to the `gitee` and `moark` providers: StepFun's flagship reasoning model with a 1M-token context window, a 64K-token output ceiling, and text+image+video input. Thinking strength uses the verified `reasoning_effort` parameter with StepFun's documented `low`/`medium`/`high`/`xhigh`/`max` scale (MothX's `minimal` folds onto `low`); Step 5 always reasons, so an explicit off leaves the endpoint's default enabled mode.

- **New Xiaomi MiMo Token Plan Model: `mimo-v2.6-pro-ultraspeed`**
  - Added `mimo-v2.6-pro-ultraspeed` to all three MiMo token-plan channels (`xiaomi-token-plan-ams`, `xiaomi-token-plan-cn`, `xiaomi-token-plan-sgp`). The faster variant of `mimo-v2.6-pro` keeps a 1M-token context window, a 128K-token maximum output, reasoning support, and multimodal (`text,image`) input.

- **New Volcengine Model: `deepseek-v4.1-flash-economy`**
  - Added `deepseek-v4.1-flash-economy` to all three Volcengine providers — `volcengine`, `volcengine-agentplan`, and `volcengine-codingplan` — with a 1M context window, reasoning support, and text+image input. The standard channel sends 262K max_tokens; the two plan channels send 100K.

- **New Volcengine Model: `glm-5.4`**
  - Added `glm-5.4` to all three Volcengine providers — `volcengine`, `volcengine-agentplan`, and `volcengine-codingplan` — with a 1M context window, reasoning support, and text+image input; it sends no default max_tokens, so the provider default applies.

- **New Gitee/Moark Model: `glm-5.4`**
  - Added `glm-5.4` to the `gitee` and `moark` providers: a reasoning model with a 1M context window, text+image input, and a 131,072-token output ceiling.

- **New Gitee/Moark Model: `mimo-v2.6-pro-ultraspeed`**
  - Added `mimo-v2.6-pro-ultraspeed` to the `gitee` and `moark` providers: the faster variant of `mimo-v2.6-pro` keeps a 1M-token context window, a 128K-token maximum output, reasoning support, and multimodal (`text,image`) input.

- **The Tencent Cloud plan now exposes only `hy4` and `hy4-flash`.**
  - The `tencent-hy-plan` and `tencent-hy-plan-anthropic` presets now list `hy4` and `hy4-flash` instead of `hy3`. `hy4` is text-only and `hy4-flash` accepts text and images; both support reasoning, carry a 1M context window, and keep a 65,536-token output ceiling.

- **The Alibaba Cloud Token Plan preset now targets the Qwen AI endpoint and a refreshed catalog.**
  - `alibaba-token-plan` now uses `https://token-plan.maas.qianwenaiapi.com/compatible-mode/v1` and ships `auto`, `qwen4-max`, `qwen3.8-max`, `qwen3.8-flash`, `deepseek-v4.1-flash-1017`, `deepseek-v4.1-flash`, and `glm-5.3` instead of the previous Qwen/Kimi/DeepSeek/GLM/MiniMax list. The Qwen and DeepSeek entries accept text and image input with a 1M context window, `qwen4-max` uses the native Qwen thinking switch, and `glm-5.3` keeps a 131,072-token output ceiling. The built-in `bailian` vendor adapter also detects the new domain automatically.

- **DeepSeek sessions can use native conversation titles.** When the resolved provider targets `api.deepseek.com`, the first model request of a titleless session now opts into DeepSeek's in-band `title` extension across the Chat Completions, Responses, and Anthropic Messages protocols. Agent Core captures the returned title (or falls back to the first user message when a refusal or error omits it), and the shared Runtime persists it once as an `auto` session title. Serve publishes `title_updated`; TUI, CLI, WebUI/API, ACP/Desktop, channels, and the public SDK all reuse the same Runtime path, so no adapter gains a second title request or generator. Serve keeps its existing separate title call for providers without the extension.

- **MothX Native closes the remaining Desktop parity gaps and fixes background layering.** Native now projects the canonical `subagent` lifecycle events into inline child cards, a per-session live roster (bounded at 200, running children kept) with a running/total header count and failure dot, and re-reads the authoritative `mothx/subagent/list` on terminal events and session load; background teams keep updating their own cached session. Plans carry the Runtime's `mothx.dev` title/note annotation into the side panel, card, and export; a collapsed streaming thought shows a compact live tail preview; tool text/diff ingestion is bounded like Desktop (20k/40k chars). Appearance gains the app-wide/home-only background scope with a readable theme veil, the launch quick-start scratch directory plus recent-directory picker history in the composer workspace menu, and automatic rollback when a user-selected runtime binary fails to start or initialize. Acceptance renders over a busy photo-like background caught and fixed a paint-order bug (MyGo paints absolute children above flow siblings, so the background layer hid the whole shell); negative ZIndex layering plus pixel-probe and headless regressions now pin image/veil/shell order in both themes and scopes.
- **MothX Native matches Desktop's New Task directory contract and completes elicitation forms.** A New Task draft no longer inherits the previous directory: it stays unset until the native picker (or a worktree action) supplies one, the shell asks at creation and again at send time, and cancelling keeps the draft instead of sending into an unknown cwd; the launch quick-start scratch remains the only no-ask default. While the draft has no directory, the provider/model menu is projected from `mothx/manage/providers/list` (configured providers first, catalog order kept, draft > existing > default preference) because `draft-config-options` requires a cwd. Multi-property `elicitation/create` schemas now render one input/enum field per property and answer with content keyed by property name; single-property and replayed object-enum schemas keep working, and an empty form declines.

### ♻️ Runtime and Architecture

- **The startup SQLite integrity check no longer blocks a large session database.** `internal/db` ran `PRAGMA quick_check` before the database could be used, and on a large store that scan dominated startup: a 1.24 GB `sessions.db` kept `mothx acp` from answering `initialize` for about 17 seconds, almost all of it re-verifying the trigram search index. The open now waits at most one second for the verdict and otherwise keeps the check running in the background, so the same database starts in about one second. Nothing about the verdict changed: a stale secondary index is rebuilt, table damage is never touched, and `MOTHX_SQLITE_QUICK_CHECK=sync` restores the fully blocking check (`async` never waits; `off` still skips it). Because a background verdict can no longer fail the open, it is reported instead: the TUI shows a notice, one-shot commands print it, and ACP sends the additive `mothx/database/integrity` notification (feature key `databaseIntegrity`), which Native renders as a system line for damage and for an index it could not rebuild. A schema migration that fails while the check is still running waits for the verdict first, so a damaged database fails the open instead of being backed up and rebuilt, and closing a connection interrupts the check instead of waiting for it.

- **ACP worker capabilities are now a typed, resolved model.** `internal/agentruntime/workerdriver` owns `WorkerCapabilities`, an explicit `generic-acp` adapter, and the profile ∩ advertised ∩ policy resolver; business code reads capabilities instead of probing raw `agentCapabilities` maps. Profiles gain optional `driver`, `mcpBridge`, and tighten-only `capabilityOverrides`. Resolved capabilities, degradations, and bridge state are persisted on `session_child_runs` (migration 58) and projected in child metadata. `mothx doctor` now checks loopback `tcp4` bindability and profile driver/bridge/override validity. `internal/architecture` guards the workerdriver leaf boundary and forbids driver-identity branches in business code. Real interop on 2026-11-10 verified OpenCode 2.0.16 and codex-acp 0.16.0 against the loopback bridge (OpenCode produced a real `worker_mgr` finding, codex-acp completed the MCP handshake); both were described by `generic-acp`, so no unverified flavor was added.

### 🐛 Bug Fixes

- **MothX Native stays responsive after switching through several sessions instead of freezing the whole window.** The sidebar's Ungrouped branch and each project branch check on every rebuilt frame whether their first page still needs loading, and a failed request (an ACP child that is not connected yet, has exited, or rejected the call) only cleared the loading flag while keeping `Loaded=false`: the next frame started another request, and its failure repainted the shell into another frame, an unbounded repaint storm that kept the main thread busy and read as a frozen window. A failure is now terminal for that branch (the error stays visible, exactly like a failed older-messages page), so the automatic fill cannot retry it; the branch shows a retry button as the only explicit way back, and a retry keeps the rows already loaded and refetches only the page that failed.

- **MothX Native loads older messages when the transcript is scrolled to the top.** The "load earlier messages" button is gone: reaching the first loaded row requests the next Runtime history page by itself, and the virtualized keyed list keeps the rows being read where they are as the page is prepended. One scroll gesture loads one page (a transcript shorter than its view keeps filling until the pages cover it), loaded pages stay in the transcript instead of falling outside a 300-message render window, and the only remaining paging UI is a muted "loading older messages" line while a request is in flight. A failed page no longer retries on every frame when a short transcript keeps auto-filling: the failure disarms automatic loading, shows a retry action, and only an explicit retry or scrolling away and back requests the page again; a missing ACP client disarms the same way instead of retriggering every frame, and a response cursor that does not advance is treated as the end of history. A page response that arrives after switching tasks clears that task's cached loading flag, so returning to it cannot leave the loading line stuck.

- **MothX Native keeps the model chosen in a new-task draft.** Choosing a model in the composer before the first message could still start the run on another model: the draft menu and model picker sent a raw model ID to `session/set_config_option`, while that option's value is provider-qualified. A raw ID that itself contains slashes (aggregator gateways such as Magpie expose `vendor/model`) was then read as a provider qualifier and switched the session to another provider/model, or failed and left the previous (default) model. Draft provider/model options now always project the canonical `provider/model` value, the picker qualifies its selection, and a late no-directory provider projection can no longer overwrite the directory-aware draft options after a workspace was picked.

- **Models whose IDs contain slashes load again on aggregator providers.** A session bound to a gateway such as `magpie` that exposes upstream models as `vendor/model` (for example `mygensou/deepseek/deepseek-v4.1-flash` with the gateway's "Provider Name" option enabled) could not be loaded after a restart: the stored model ID was read as a `provider/model` qualifier and rejected with `model "mygensou/deepseek/deepseek-v4.1-flash" belongs to provider "mygensou", current provider is "magpie"`. Provider/model resolution is now split by meaning: persisted bindings, derived-role models, and runtime catalog refreshes resolve raw model IDs without interpreting slashes, while the ACP `model` config option resolves `provider/model` explicitly. An aggregate model keeps its upstream prefix (`magpie/openai/gpt-4o` stays on Magpie), a genuine `provider/model` value still switches providers (`openai/gpt-4o` selects the OpenAI provider), and a foreign provider prefix is still rejected. This also avoids letting an aggregate model named `openai/gpt-4o` hide a real `openai` provider selection.

- **Gateway-hosted MiMo models replay `reasoning_content` with tool calls.** MiMo requires an assistant message that carries `tool_calls` to replay its `reasoning_content` on the next request. The requirement was previously detected only from the `xiaomimimo` base URL, so `mimo-*` models served by aggregators (B.AI, Gitee/Moark, OpenRouter, ...) could omit the field when the session had no recorded reasoning. MiMo model IDs are now recognized too, even when the gateway catalog does not list the model, and replayed assistant messages receive an empty `reasoning_content` placeholder when no reasoning was recorded.

- **Thinking switches and reasoning effort now match each vendor's documented contract.** An explicit thinking-off now sends `thinking: {type: "disabled"}` for DeepSeek Chat Completions/Anthropic Messages and `enable_thinking: false` for Qwen hybrid models instead of silently leaving thinking on, DeepSeek V4.1 uses `reasoning_effort: "none"` on the Responses API, and GLM effort maps to `low`/`high`/`max` so `medium` is never sent. DeepSeek effort follows its documented scale (`minimal`/`low` → `low`, `medium`/`high`/`xhigh` → `high`, `max` → `max`), gateway Qwen3.5+ and GLM model IDs are detected for thinking-format resolution, and a configured model list no longer inherits `compat` from the built-in preset at the same slice index.

- **MothX Native run and transport reliability fixes.** Session load and session-list responses now carry a connection generation, so a slow or failed load for a session the user already left cannot clear another session or reuse its cached transcript, and a session-list refresh requested while one is in flight is re-queued instead of silently dropped. The ACP client stores its child pointer atomically, bounds ordinary requests with a 5-minute deadline (`session/prompt` stays unbounded), and closes the child through the owned `os.Process` handle so a reused PID cannot be killed. Stale provider/draft-config responses are ignored after reconnect, and SkillHub icon fetches reject loopback/private/link-local targets at both URL validation and dial time. Native feature packages gained guard tests, and a cross-module wire test now executes the real management handlers and checks that every Native response key still matches the Runtime contract.

- **MothX Native ACP transport and connection lifecycle fixes.** The ACP client now owns its child's stdout/stderr pipes and lets the reader drain them before pending calls fail, so a response the Runtime writes just before exiting is no longer lost (it was lost in about a third of exits on a multi-core machine). A line longer than the reader accepts fails the connection and goes through the normal restart path instead of silently leaving a live child that nothing reads. Connection attempts are serialized: a request that arrives while another attempt is still handshaking supersedes it, a superseded attempt's failure can no longer turn a healthy connection into an error card or schedule a restart, and a replaced child is always stopped instead of outliving its connection with the Runtime scheduler still running in it.

- **MothX Native transcript and prompt fixes.** Live text chunks always append, so a code fence or a repeated token is no longer corrupted by a prefix heuristic; a history replay is merged into the task's cached transcript instead of appending a second copy of every turn that streamed live while the task was open. A prompt's completion and failure apply only to the task it was sent from, so a long run that ends after the user switched tasks no longer marks the open task idle or writes into its transcript, and a cancelled run's late answer cannot end the run that followed it. A session created from a draft no longer pulls the shell back when the person already opened another task, and a failed send returns the unsent text and attachments to an empty composer instead of losing them. Pending decision cards close when their run ends, an attachment without a caption can be sent as it can on Desktop, and reconnecting while a diagnosis is running no longer leaves the button busy.

- **MothX Native settings and management fixes.** Saving application settings keeps the exact text of approval and path entries: an allow prefix such as `go ` is no longer widened to `go`, and an untouched list is no longer reported as changed. MCP arguments round-trip through a quote-aware field instead of being split on whitespace, so an argument that contains a space survives an edit. Embedded attachments stay under the Runtime's 10 MiB request limit; a larger prompt used to wait forever for an answer that never came. Superseded provider, cron, and knowledge-base actions release their busy flags instead of leaving buttons disabled until the panel was reopened, connection diagnostics carry identifiers rather than Chinese display text, and the native release workflow injects the version into the symbol the binary reads.

- **TUI queued prompts now have one scheduler and a stable session binding.** The TUI no longer keeps a second queue/scheduler next to Runtime's `SubmissionCoordinator`: every interactive prompt is registered synchronously before the run starts, prompts staged during the first-session bootstrap are flushed into the coordinator once the session activates, slash commands are rejected while busy instead of being queued and sent to the model as text, and staged attachments stay with the prompt that owned them. A session change retires the old coordinator and clears its projections, so a queued prompt can never run in a different session.

- **Opening the Cron panel no longer errors before a provider is configured.** The ACP scheduler needs a resolved provider to execute jobs, so `mothx/manage/cron/list` previously answered `-32000 "cron runtime prerequisites are unavailable"` even though `initialize` advertised `manageCron`, and the panel showed an error card instead of an empty list. The list now answers an empty job array with `ready: false` and a `cron_unavailable` reason, and the panel shows an empty state with a hint; create, update, and delete still fail until a provider is configured.

## v1.3.108

### 💥 Behavior Changes

- **Router no longer uses profile-level `roles` or `writeRoots`.** Role is now an optional per-delegation semantic hint (default: `investigate`), and `write_scope` is optional task metadata used for prompting, audit, and overlap checks. A write role no longer requires a scope, but MothX's optional `fs/write_text_file` bridge is offered only when a task declares a non-empty scope. This is a correctness fix, not a claim of containment: an external ACP Agent runs its own tools, so neither setting can confine its writes. Managed per-child worktrees plus `subagent_integrate` remain the real write-isolation path, and base-workspace parallelism remains explicit operator trust. Existing `settings.json` values still parse but are ignored and no longer appear in the TUI, Runtime catalog, WebUI, or Desktop. A MothX self-ACP worker can now be configured with just its command, enabled flag, and permission policy.
- **The lead agent loop's iteration budget starts at 400 turns and can be renewed up to 600.** The main loop's default initial iteration limit is now 400 (previously 200) and its renewal ceiling is 600, so a long task that keeps making progress runs twice as long before the budget-pressure notice appears. The `extend_budget` policy keeps two grants, and the per-grant step is now derived from the Soft->Hard headroom so the grants exactly fill it (400 -> 500 -> 600); a run that never renews simply stops at 400. The companion limits scale with it: the stuck-detection silent-turn threshold is now 195 (was 95), channel runs default to `maxTurns` 180 (was 90), and sub-agent / workflow-worker `max_iterations` defaults to 100 (was 50). A caller that supplies an explicit soft limit still gets the conventional 2x hard ceiling.

### ✨ New Features

- **Twelve role-based expert teams now ship as built-in bundles.** The built-in catalog now includes backend-platform, web-frontend, mobile-crossplatform, systems-lowlevel, enterprise-jvm-dotnet, qa-testing, security-compliance, devops-sre, data-ml-ai, product-architecture, docs-research, and agent-platform, adding 58 duty-named roles (for example `Backend Lead` or `Database & Migration Lead`) alongside the existing software-company and frontend-developer bundles. Each team lead receives the same roster and scheduling discipline as the original software team; member display names use duty labels rather than personal names. The embedded assets add roughly 142 KB to the binary, and no ECC skill scripts are copied: each team ships one original, focused `SKILL.md` distilled from the same practices, while role guidance lives in bounded personas. The WebUI also localizes the built-in category labels used by these bundles.
- **Added the SenseNova (商汤日日新) provider.** The built-in `sensenova` preset targets the SenseNova token-plan endpoint `https://token.sensenova.cn/v1` with the OpenAI-compatible `openai-chat` API, reads `${SENSENOVA_API_KEY}`, registers a `sensenova` vendor adapter for `sensenova.cn` base-URL auto-detection, and ships `sensenova-6.8-flash` and `sensenova-6.8-flash-lite`, each with a 1,000,000-token context window, a 131,072-token output ceiling, reasoning support, and `text`/`image` multimodal input.
- **Router mode is still a beta (preview) mode.** Router and the `acpAgents` profiles that feed it are evaluation features, not a production contract: the tool surface, the profile schema, and the lifecycle may change in any release without a compatibility migration path, and Router stays deliberately excluded from `defaultMode` (a stray `defaultMode: router` still resolves to read-only `plan`). Use Router to try external ACP workers on a scratch session, and do not depend on it for unattended or production workflows. The TUI, CLI, WebUI, and Desktop entry points all project the same Runtime-owned behavior, so the evaluation covers every entry point equally. Every Router surface now says so: the TUI status bar, mode cycle, `/router` panel, and `/mode` output, plus the WebUI and Desktop composers, all carry a beta / preview marker.

- **Desktop can now enter Router mode.** The composer gained a Router control that lists the configured external ACP workers and binds the selected ones to the session. Desktop stays a pure ACP projection: the catalog comes from the existing `mothx/manage/acp/profiles/list` and the activation from the new additive `mothx/manage/router/activate`, both of which delegate to the shared Runtime activation path, so Desktop cannot reach a Router state the TUI, CLI, or WebUI could not. The control is gated on the new `manageRouter` feature key and the selection never enters Electron-owned storage.
- **The WebUI can now enter Router mode.** The composer gained a Router button that lists the configured external ACP workers and binds the selected ones to the session. The catalog comes from `GET /api/acp/profiles`, which is the same Runtime catalog the TUI panel renders, so eligibility and the validation verdict stay one fact instead of being recomputed in the browser. Activation goes through `POST /api/sessions/<id>/router`, which delegates to the shared Runtime activation path, so the WebUI cannot reach a Router state the TUI or CLI could not: the profile validation, the non-blocking approval strategy, the idle fence, the source policy, and the durable mode entry all stay Runtime-owned. Channel sessions remain excluded by design, because WeChat and Feishu are source-forced to yolo and can never select Router.
- **A Router profile can opt into parallel base-workspace writers.** An ACP profile may set `allowParallelBaseWorkspaceWrites` to let write-role workers that target the session workspace run concurrently instead of taking it exclusively. The default stays exclusive, so every existing `settings.json` profile keeps its current behavior. This is explicit executable trust rather than a performance default: an external ACP Agent runs its own tools, so MothX cannot confine its writes to the declared `write_scope` and two workers can still touch the same file. The configured `maxConcurrentChildren` ceiling still applies, the Runtime still refuses a parallel writer whose declared `write_scope` overlaps a live base writer because that overlap is statically visible, and `mothx doctor` and the `/router` panel report the opt-in so the residual risk stays visible. Per-child worktrees plus `subagent_integrate` remain the safer default.
- **Router mode can now be activated from the TUI and CLI for a configured external ACP worker.** `/router` opens the ACP worker panel (list, add, edit, delete, and activate profiles); `/router <profile>` and `mothx --router --acp-agent <profile>` activate directly, and all of them call the same Runtime activation path: the profile must exist in `acpAgents`, be enabled, and use a non-interactive permission policy; the session must be idle and not source-forced to yolo; and the Router binding is persisted before the mode entry, so a failed activation leaves a non-Router session. The panel writes only through the single `config.SaveACPAgentProfiles` validator/owner, so an empty `command[0]`, duplicate ID, or malformed transport/URL is rejected before anything is stored. Activation only names the worker; Runtime records the non-blocking approval strategy from the profile and rejects a contradictory one. A hand-edited or legacy `defaultMode: router` is normalized to the read-only `plan` mode at load and resolution time instead of failing every new session's Agent construction; the fallback never widens to full access. A generic mode switch cannot select `router` without that binding: `router` is excluded from the Tab mode cycle and the `defaultMode` cycle, and Agent construction fails closed if a Router lead would be built with no eligible binding, so a persisted default or stale adapter value cannot produce a Router tool surface whose delegation can only fail. Every TUI mode write (`/mode`, the Tab cycle, `/systeminit`, a `defaultMode` settings change) now goes through the shared Runtime, so the adapter can no longer switch locally and then replay the old mode on reopen. A session reopened from another adapter or resumed without a mode flag replays its persisted mode, including Router. Editing `settings.json` remains supported and equally deliberate; external delegation is available through Router.

- **Router mode can delegate to a configured external ACP coding agent.** A Router-bound `delegate_subagent` launches one blocking external worker through the shared Runtime: Agent Core gets only an event/input proxy, while the Runtime owns profile policy, the bounded task contract, the single terminal event, and process containment. The Router lead sees streamed text, thought, tool, plan, and usage projections with `agent` identity; the blocking result carries bounded `worker` metadata labeled `worker-reported`, while the live child event projection keeps the complete streamed text and the lead receives only a bounded envelope. Remote `session/request_permission` requests are recorded through the shared decision ledger and answered immediately with the profile's `auto_allow_once`/`auto_reject` strategy, selecting only an offered one-time option. Cancellation sends `session/cancel`, answers pending requests as cancelled, and reaps the entire process tree (Unix process group, Windows Job Object). The external child transport has no persistence, provider, or adapter dependencies, and `mothx doctor` now validates profile shape and executable availability without launching a worker. An ACP profile's `maxConcurrentChildren` is enforced per session: read-only roles may fan out up to the configured ceiling, while an `implement` worker in a Runtime-managed per-child worktree may coexist with readers; a base-workspace writer remains exclusive. `mothx doctor` and the `/router` panel report the configured and enforced ceilings.

- **Router mode now supports asynchronous external ACP workers.** In addition to blocking `delegate_subagent`, Router exposes `subagent_spawn`, `subagent_status`, `subagent_wait`, `subagent_send`, and `subagent_destroy`. Spawn accepts the same bound `agent` allowlist and bounded role/scope/deliverable/verification contract and returns a manager handle immediately. The Runtime reserves the role-aware permit during child construction, so a spawn that conflicts with a live writer, or a writer that conflicts with any live reader, fails synchronously; read-only workers fan out to the profile ceiling. `subagent_wait(handle: ...)` waits on the existing manager status rather than requiring a team mailbox, and `subagent_send` continues the same remote session with one follow-up turn. External completions also enter the session mailbox keyed by the child handle. Local-only parameters (`member`, `mode`, `work_dir`, `worktree`, `tools`, `max_iterations`) are rejected; `subagent_answer` remains unavailable because ACP decisions use the parent `DecisionService`. Router and an Expert Team are mutually exclusive; a solo expert remains compatible.
- **Idle sessions now wake automatically when external workers complete.** The Runtime coalesces a burst of mailbox completions into one canonical lead Run (25ms debounce, 500ms cap), admits it through the shared submission coordinator and `ExecutionRuntime`, and seeds it with system-injected context instead of a fake user message. TUI, ACP, and Serve/WebUI project the same Run events; the Runtime writes the wake Run's terminal state once, and cancellation, approvals, and questions continue through the existing execution/decision paths. No adapter-local queue, timer, or event stream is created.
- **A Router session can bind an ordered allowlist of external ACP workers.** `/router id1,id2` and `mothx --router --acp-agent id1,id2` persist every selected profile with its own non-blocking approval strategy; the first profile is the default target. `delegate_subagent` and `subagent_spawn` accept any bound ID (a single worker remains a schema `const`, multiple workers become a schema `enum`), while configured-but-unbound profiles are rejected with correction context. `ACPChildBackend` resolves the requested profile instead of assuming the primary one, and the task contract records the actually selected target.
- **Router reuses one ACP process across isolated remote sessions, negotiates attachments, and exposes bounded filesystem/terminal bridges.** The Runtime connection pool initializes at most one process per profile/workdir and creates independent remote sessions, routing `session/update` and reverse permission requests by `sessionId`; shutdown closes the pool exactly once. Router tools accept Runtime input resource IDs in `attachments`; the Runtime verifies ownership, size, and SHA-256 before sending ACP image, audio, or embedded-resource blocks only when the Agent advertised the matching `promptCapabilities`. Embedded resources carry an opaque Runtime URN, never a `file://` path into a worktree that does not contain the session attachment. Unsupported content is disclosed with its Runtime resource ID and session-relative path instead of being silently dropped. When a Runtime Registry is attached, the client advertises `fs.readTextFile` and serves bounded UTF-8 reads through the same workspace-root and symlink fence as local read tools. A write-role task with a non-empty `write_scope` may use `fs/write_text_file`; profiles with `"terminal": true` get the contained terminal bridge. `additionalDirectories` is sent only when the Agent advertises that session capability.
- **ACP transport correctness and child history are now uniform.** Reverse `$/cancel_request` notifications cancel only the matching in-flight request and return ACP's `-32800`; `session/close` treats an already-closed/unknown session as success. `session/resume` is preferred for reconnect when advertised, with `session/load` as the history-replay fallback. Local child backends now persist to the same `session_child_runs` record as ACP children, including transcript, parent Run, workdir, status, and timestamps.
- **External ACP workers can use the standard remote transport.** An `acpAgents` profile may set `transport` to `websocket` or `http` and provide one administrator-configured `url`; omitting it keeps the existing contained stdio launch. The transport-only ACP client supports the remote RFD's cookie affinity, HTTP/2 requirement for `https://`, synchronous `initialize` plus asynchronous POST responses, one connection-scoped and one session-scoped SSE stream, `Acp-Connection-Id`/`Acp-Session-Id` routing (including reverse-request responses), bounded frames, JSON-RPC batch rejection, and DELETE shutdown. Remote profiles reject `command`, `environment`, embedded credentials, and scheme mismatches. The Runtime connection pool keys by transport and endpoint, so remote sessions reuse one initialized connection without sharing stdio workers; policy, decisions, child identity, canonical events, and terminalization stay Runtime-owned.
- **One ACP connection now serves read-only and write-role sessions together.** The pool no longer keys by the per-task write flag. A Registry-backed connection advertises `fs.writeTextFile` as part of its capability union even when the first task is read-only, while each session handler independently enforces its own task role, non-empty write scope, workspace fence, and symlink-resolved path. The same applies to terminal/read capabilities: the connection advertises what the Runtime can enforce, while a session that is not allowed to use it receives `-32601`. This preserves ACP's normal one-process/one-connection, many-isolated-sessions model instead of starting another worker for each role.
- **External ACP workers now honor managed per-child worktrees and retain bounded change sets.** A worktree resolved by `AgentManager` is passed to the ACP backend as trusted construction metadata instead of being ignored in favor of the session directory. The worker's `fs/read_text_file`, scoped `fs/write_text_file`, and `terminal/*` bridges use an isolated registry and sandbox rooted at that worktree, so they cannot read or write the main session workspace; the shared file lock and atomic write path remain in force. On every terminal path the Runtime captures a bounded snapshot with base/head revisions, changed-path statuses, a unified/binary patch, and bounded untracked content with SHA-256 digests. Migration 56 persists `worktree_id`, `base_revision`, `change_set_json`, and `change_set_error` in `session_child_runs`; truncated or failed snapshots are explicit and are never silently integrated. Router's `subagent_integrate` applies selected snapshots through one exclusive Runtime lane: it re-verifies the digest, successful terminal status, truncation state, and managed-worktree identity before applying the tracked patch and untracked bytes, returns git conflicts as structured evidence, and records `integration_id`, `integration_digest`, `integration_status`, `integration_error`, and `integrated_at` (migration 57). A multi-selection is transactional: when a later snapshot conflicts, snapshots applied by the same request are reversed and their evidence is updated. Uncapturable untracked entries (symlinks, special files, unreadable paths) mark the snapshot truncated instead of being silently omitted. Repeated `{handle, digest}` selections are idempotent.


- **Serve Web UI gains a dynamic multi-session workbench.** `/chat` now supports session tabs, up to four split panes with menu/drag splitting, per-pane composers and model/draft state, persisted layout, and a single-pane mobile projection. A single app-wide `session-stream` dispatcher is the only `/ws/runs` consumer and owns the SSE fallback, so background sessions keep streaming when another pane is closed. Panes render canonical `sessionRunStates` directly, and overflowing tabs are reachable through an explicit all-tabs menu; approvals and questions resolve in their owning pane's overlay, while background decisions surface only as tab and global attention badges without stealing focus; layout changes beyond the four-pane or tab limit are rejected with a visible reason. The legacy single-session fallback and its `?workbench=0`/Settings switch have been removed; `/chat` is always the workbench. A read-only Plan dock projects the focused session's latest plan message without adding storage, a tool, or a backend endpoint. Composer text survives tab switches; attachments with a `providerRef` are restored after a refresh, while dataUrl-only attachments prompt the user to select them again. Tab-strip dragging now reorders tabs instead of being mistaken for an edge split, and a second browser tab restores the shared last layout with last-write-wins recovery. Per-session scroll positions survive tab switches, and closing a tab whose task is still running shows a one-time background notice instead of silently dropping it. The workbench tab strip and icon-only toolbar are now compact and theme-aware, and the composer mirrors Desktop: the collapsed model+mode entry expands to plan/agent/yolo/os mode, Work/Code display mode, and provider/model/expert selection, while the session workdir sits in the chat header.

- **Serve gains an authenticated interactive terminal.** `features.terminal` exposes an xterm.js PTY panel backed by `internal/terminal` (creack/pty on Unix, ConPTY on Windows) over `/api/terminals` and `/ws/terminals/`. Terminals bind to the focused session's cwd, inherit the serve environment, support resize/replay/takeover, and are gated by loopback-or-authenticated-listener policy; they create no Run, transcript entry, or Runtime lease and remain outside the sandbox. On Linux the shell also carries `Pdeathsig`, so it cannot outlive the serve process, and a Windows-only ConPTY round-trip test is the real-runner gate. Terminal settings round-trip through `serve.json` saves, including an explicit `enabled: false`, shell, limits, and allowed origins. The status bar surfaces server-side output backpressure instead of treating it as a disconnect, and serve logs only terminal lifecycle metadata (create/exit/kill), never input or output.

- **The TUI status bar reports live generation speed.** While an agent streams, the footer now shows an estimated `tok/s` rate next to the elapsed time. The reading is derived from streamed output deltas over a short rolling window and disappears when no tokens are arriving, for example while a tool runs or an approval is pending. The loading line also shows the run's estimated generated-token total.

- **The TUI gains an in-place MCP manager, and remote MCP follows the current Streamable HTTP revision.** `/mcpmgr [project|global]` opens a panel over the scoped `mcp.json` that adds, edits, deletes, enables, and disables servers one field at a time (transport first, then name, endpoint or command, args, env, headers, and enabled state), replacing the previous `/init_mcp` and `/mcps` commands; changes are configuration-only and take effect after `/reload`. HTTP MCP clients now negotiate the protocol revision during `initialize`, send it in `MCP-Protocol-Version`, advertise `Accept: application/json, text/event-stream`, reject responses that are neither JSON nor `text/event-stream`, and no longer follow redirects on a configured endpoint, so credentials and request bodies cannot leak to another origin. `tools/call` results preserve `structuredContent` plus standard `resource`/`resource_link` blocks as model-readable text instead of dropping them.

### 🐛 Bug Fixes

- **Toggling default-off switches in the TUI `/settings` panel now sticks.** The panel cycled optional booleans through an "auto" (`nil`) state, but `config.LoadSettings()` materializes a missing value from `DefaultSettings`, so the first toggle wrote `nil` and reloaded as the default `false`. `webSearch.enabled` (and the same-shaped `imageGeneration.enabled` and `enableArtifact`) could therefore never be turned on from the TUI. Each toggle now flips the effective value and always persists an explicit boolean.
- **Activating a Router ACP profile no longer freezes the TUI.** Activation previously ran `SessionRuntime.ActivateRouter` inline on the Bubble Tea update loop, so the Runtime's pre-activation session reload and the binding/mode writes blocked input, rendering, and cancellation for the whole reload — seconds on a large `sessions.db`. Activation now runs as a `tea.Cmd`: the update loop stays responsive, the panel shows an in-flight state, other panel keys and concurrent submissions are rejected until the result lands, and the adapter applies the Runtime-resolved mode and tool surface only through the completion message. Runtime remains the sole owner of validation, the idle fence, source policy, persistence, and write ordering.
- **A Router session can now spawn an external ACP worker.** The lead agent was only registered into the `AgentManager` when the adapter's multi-agent, delegate, or workflow capability was enabled, but Router mode installs the same delegation surface without any of those flags. Every spawn therefore failed with `create sub-agent: parent agent agent-master not found`, so a correctly configured and activated worker was never reached. The Runtime now owns the decision through `ManagerBackedToolsEnabled`, which counts Router alongside the ordinary capabilities, and every entry point (TUI, CLI, WebUI/API, ACP/Desktop) registers the lead through it. The TUI, WebUI, and ACP tool-group synchronization also resolve the mode from the Runtime instead of the adapter's own field, so a resumed or freshly activated Router session installs the Router delegation surface rather than the wrong one, and a Router session in ACP/Desktop gets the session-scoped manager its per-session worker binding requires.
- **Manager creation and tool-group synchronization after activation now have one Runtime entry point.** TUI, CLI, WebUI/API, ACP, and channels each open-coded the same "decide whether a manager is needed, build or reuse it, then install/remove the manager-backed tool groups" sequence, so a newly activated Router session could install `delegate_subagent` without a manager that owned the session (or reuse a stale manager after an expert transition). `SessionRuntime.ReconcileManagerBackedTools` now owns that whole decision: it applies the shared capability predicate (including a bound team and Router), builds only when required or explicitly rebuilt, preserves the current handle when construction fails, and reconciles the tool groups against the exact returned manager. Adapters supply only their capability policy, current handle, and construction factory; the TUI/CLI keep a manager for root-agent, ESM, and cron bookkeeping through an explicit `RequireManager` policy rather than a second implementation.
- **The TUI `/browser` command now actually enables browser automation.** The command previously only mutated the TUI-local tool registry, so the browser tool was silently removed again as soon as the first prompt created and bound a session: the shared Runtime reloaded its resources from the stale capability state and unregistered the tool before the Agent was built. The command now goes through the Runtime's own capability path, so the tool, its skill prompt, and the persisted session capability stay one fact. The Runtime also keeps the browser capability consistent across build, attach, capability updates, and resource refresh, and a browser toggle applied before the first prompt is persisted onto the session that prompt creates, so reopening that session keeps browser support enabled.
- **MCP servers no longer require a client restart, and a remote server pinned to an older protocol revision now connects.** Registering or editing an MCP server previously only wrote `mcp.json`, so the change reached the Agent only after a full client restart; the TUI `/mcpmgr` panel, the Serve Web UI `/api/mcp` endpoint, and the ACP `mothx/manage/mcp/set` method now reconnect the affected servers in place through the shared Runtime. MCP tools are owned by their server, so a reconnect replaces exactly that server's tool surface and removes the tools of a server that was deleted or disabled, without disturbing other servers' tools or the built-in ones. A run that is already in flight keeps the tool set it froze at build time, and the change applies to the next run. A failed reload leaves the previous working configuration connected instead of tearing it down. The protocol negotiation also no longer requires the newest revision: a server that answers `initialize` with `2025-06-18`, `2025-03-26`, or `2024-11-05` is accepted, and the `MCP-Protocol-Version` header is only sent for the revisions that define it. An unknown revision is still refused rather than falsely claimed as compatible.
- **Router's external ACP worker path is hardened.** The ACP client no longer closes its notification channel while a transport reader may be sending, so a worker exit or cancellation cannot panic on a concurrent send; the final response is also preferred over the transport's terminal error when both become ready together. Inbound frames are read in bounded fragments, rejecting an oversized line before allocating the whole payload. A single Router worker remains a schema `const`; a multi-worker binding becomes a bound-only `enum`. Local-child parameters (`mode`, `work_dir`, `worktree`, `tools`, `max_iterations`) are rejected instead of silently ignored. ACP permission cancellation now goes through `DecisionService`, failed resolution commits discard the in-memory pending row after recording a terminal one, output truncation preserves UTF-8, and Windows workers start suspended until they join the Job Object.
- **An asynchronously spawned external worker is no longer cancelled with the lead turn that created it.** A worker started through `subagent_spawn` derived its run context from the spawning lead's run, and that context is cancelled when the lead run reaches its terminal state. Every spawned worker was therefore cancelled the moment the lead finished its own turn, so a fan-out never actually ran to completion and the workers reported `canceled` instead of their result. The spawned worker now runs on a context detached from the lead's cancellation while keeping its values, and it stays cancellable through the manager, so `subagent_destroy` and Runtime shutdown still reach it. The blocking `delegate_subagent` path is unchanged: it is meant to end with the lead turn. This affects every entry point, because the lifecycle lives in the shared Agent Core rather than in one adapter.
- **External worker completions now carry their canonical child handle in the session mailbox.** A spawned ACP worker previously enqueued a completion with an empty member ID, making the mailbox item unactionable and its error hint point at a nonexistent local member. The completion now uses the child handle, is marked external, and points follow-up guidance at `subagent_status`/`subagent_send`; it still flows through the existing manager monitor and mailbox drain without a second child state machine.
- **External worker terminal metadata is no longer stale.** `subagent_status` and `subagent_wait` previously projected metadata captured when the child was created, so a finished worker never showed its `changeSetDigest`, truncation flag, or change-set capture error. The shared manager now refreshes backend metadata on status transitions, letting `subagent_integrate` use the exact evidence without relying only on the blocking delegate envelope.
- **TUI cancellation and quit paths no longer duplicate an automatic continuation's terminal state.** The Runtime owns the terminal transaction for a mailbox-wake Run, so the adapter's `finish` projection is now a no-op for that Run even when `abortPendingRequest`/`finalizeForQuit` reach it through `resetAgent`. Cancellation still stops the same `ExecutionRuntime` Run; only the second terminal write is removed.

- **ESM objective edits survive concurrent coordinator writes, and orphaned runs no longer block controls.** All ESM objective read-modify-write paths now run in `BEGIN IMMEDIATE` transactions, so a worker-progress write can no longer restore the objective text it read before a user edit committed. Pause/resume/clear also tolerate a canonical Run that has no live lease and is waiting for recovery, so an interrupted local admission can no longer leave an objective permanently uncontrollable. Terminal controls additionally report unsupported platforms as `501 terminal_unsupported` instead of `terminal_disabled`, and the Unix PTY build tag now matches the supported platform set so `aix` and other unsupported targets compile to the explicit `ErrUnsupported` implementation.

- **Interactive terminal lifecycle is race-free, follows focus, and always shows its safety boundary.** PTY read/wait loops now receive their handle at creation and the finish path clears the terminal handle under lock, eliminating both the data race and a nil-handle window that could panic when a short-lived shell exited during startup; listing/attaching a terminal reads its geometry through the locked `Size()` accessor instead of unsynchronized fields. Switching the focused workbench session now releases the old session's shell and creates one for the new cwd instead of leaving a stale terminal bound to the previous session, and a lost terminal id (for example after a serve restart) stops retrying and lets Reconnect create a fresh shell. The terminal status bar now continuously states that the shell is outside the sandbox and inherits the serve process user/environment, and surfaces the placeholder-auth-token warning reported by `/api/status`; the browser smoke test asserts the notices and the focus rebind. Closing a live shell now waits for the process to exit and only escalates to SIGKILL after the grace period instead of always sleeping two seconds, cookie-authenticated browsers no longer receive a long-lived terminal token, a rejected config update no longer applies terminal limits or kills shells before it rolls back, and the Windows ConPTY wrapper now closes handles exactly once and assigns the shell to a kill-on-close Job Object so background descendants cannot outlive the terminal.

- **Interactive terminal recovery, focus, and warnings are now complete.** The terminal dock always discloses that it shares the focused session's cwd with a possibly running Agent, and escalates the warning when the canonical execution snapshot is running locally or in another process. A page reload reattaches the detached shell recorded for that tab instead of leaking it and creating a second terminal, while an exited or lost terminal lets Reconnect create a fresh one. xterm's stylesheet is loaded, `@xterm/xterm`/`@xterm/addon-fit` are pinned exactly, and the PTY read loop waits for `cmd.Wait` before publishing an exit frame so a non-zero exit code is not reported as 0. Workbench tests also gained a 1000-operation property test, which fixed draft trajectory-mode persistence, focus repair after group removal/preset changes, exact split-weight clamping, paginated session-tab reconciliation, duplicate command-suggestion DOM ids, and mobile context-menu targeting.

- **A Draft created outside `/chat` survives the workbench remount.** Workbench hydration is now a one-shot startup step instead of re-reading `localStorage` whenever the lazily loaded Chat view mounts. A new Draft created from Sidebar/Sessions before the 300 ms persistence debounce fired could previously be replaced by the older stored layout; the in-memory workbench is now authoritative once the app has started, while a newly opened page still inherits the shared last layout. Browser and unit regression tests cover the remount and delayed-hydration paths.

- **Session content writes now have one authority, and split stores are repairable without data loss.** Every transcript write — messages, tool results, mode/thinking/title changes, and conversation turn boundaries — now resolves the persisted `sessions.content_store` instead of trusting this handle's in-memory mode, so a process that opened a session before another process migrated it adopts the committed event log instead of writing into the retired SQLite transcript or raising a false `session was modified by another process`. Opening a session is read-only: it no longer retires legacy payload rows, flips the store, or resets the log; legacy duplicate rows are removed only by a fenced, coverage-checked retire under a content lease, after a post-flip grace window. Rows a legacy build appends after the flip are detected as a split store and preserved. `mothx doctor` reports split sessions and, separately, sessions whose event-store turn boundaries address no matching turn marker (content lost before the event log owned it: those turns still read but cannot be forked, and `doctor` says so instead of reporting a clean store). `mothx doctor --repair-session-content [all|SESSION_ID]` adopts the uncovered delta, translates turn boundaries, and then retires the covered duplicate idempotently; `--json` reports per-session results. Architecture guards now reject a second content-store router, an open that reaches a store mutation, and any write branch on the in-memory mode. **Upgrade every MothX binary together and restart every running process (TUI, serve, and Desktop's bundled `mothx acp`) before repairing.** A mixed-build window cannot be prevented from the new build, but it no longer loses content: the new build keeps both stores until the repair entry adopts the difference.

- **MothX Native's Linux window no longer shows a second title bar, or a transparent shadow ring around the page.** The client asked for a hidden title bar, so on Wayland GTK decorated the window itself — an invisible header bar that drew its client-side shadow and border around the page, so the window resized from just outside it — while some window managers still added their own decoration, and the app-drawn title bar was then drawn on top of both. A Linux window is now frameless with the GTK shadow off: a Wayland compositor is told the app decorates itself and adds no title bar, GTK draws no client-side decoration, and the app draws the only one. A frameless Linux window resizes from its outermost 5 px, so the drawn controls and drag area now keep that strip clear (the bar is 5 px taller and the window controls sit inside it) instead of having clicks on the minimize, maximize, and close buttons resize the window. macOS and Windows keep their existing hidden-title-bar behavior; the bar also reserves its own bottom rule, which previously overlapped macOS's controls by a pixel.

- **MothX Native inline images and artifact previews no longer overflow or collapse.** Inline chat images stay at or below their intrinsic size and are bounded by the available bubble/card width, and image blocks carried by assistant messages now render at all. With the plan panel open the transcript column gets a definite height, so virtualized rows no longer collapse or clip image content. Artifact previews fit inside the window without upscaling, the home logo shows in full, and the app background veil is skipped at zero opacity.

## v1.3.107

### ✨ New Features

- **源盾 (Yuandun) is now the default SkillHub marketplace.** MothX adds a native 源盾 client for search, detail, files, security audit, and downloads, registers it ahead of SkillHub.cn and ClawHub.ai, and migrates the legacy `skillhub.cn` default. The market is projected through ACP, Serve, the TUI, the Web UI, and Desktop, which also gain a refreshed marketplace layout and a right-side detail drawer. Downloads identify MothX with `X-Client-Source: MothX`, and archives carrying `X-Skill-SHA256` are verified before extraction. Suspected (not confirmed) security findings use an amber warning tone so they stay distinct from risky results.

- **`mothx maintenance` inspects and compacts the session database.** `status` reports transcript/tool-record counts, database size, and reclaimable free pages; `vacuum` runs SQLite VACUUM and reports the result, with `--dry-run` to preview. The command never deletes messages or prunes tool-execution records; the scheduled maintenance job remains the only path that can bound terminal tool records and backfill the search index.

- **New Gitee/Moark Models: `kimi-k3.1-pro` and `kimi-k3.1-pro-highspeed`**
  - Added `kimi-k3.1-pro` and `kimi-k3.1-pro-highspeed` to the `gitee` and `moark` providers: thinking is enabled by default with Kimi's `low`/`high`/`max` effort scale (MothX's `minimal`/`low` map to `low`, `medium`/`high` to `high`, and `xhigh`/`max` to `max`), a 1M context window, and text+image input. Both use the verified `reasoning_effort` parameter through the `kimi` thinking format.

- **New Gitee/Moark Model: `MiniMax-M3.1-Flash`**
  - Added `MiniMax-M3.1-Flash` to the `gitee` and `moark` providers: thinking is enabled by default through the standard `reasoning_effort` parameter, with a 1M context window and text+image+video input; no default max_tokens is sent.

### 💥 Behavior Changes

- **Gitee/Moark model lists are reordered for discoverability.** The `gitee` and `moark` presets now lead with `deepseek-v4.1-flash-1017` and `deepseek-v4.1-flash`, followed by `qwen3.8-flash`, `qwen3.8-max`, `glm-5.3-flash`, `glm-5.3`, `MiniMax-M3.1-Flash`, `step-3.7-flash`, and `auto`; the remaining models follow in natural alphabetical order. Because preset order is also the fallback when no default model is configured, an unconfigured Gitee/Moark session now defaults to `deepseek-v4.1-flash-1017`.

- **The Serve session list is bounded by default.** `/api/sessions` without `limit` now returns the first 100 sessions plus `total`, `limit`, `offset`, and `hasMore`; pass `limit`/`offset` to page through history. `scope=active` and `/api/sessions/active` project only the in-memory session pool instead of loading all history, and per-session MCP configuration resolves its working directory by ID.

- **Session storage maintenance is scheduled without deleting transcript messages.** MothX now projects a daily `mothx-maintenance:session-storage` job that preserves every `entries`/`sub_entries` transcript row forever. It may prune only completed/abandoned `tool_execution_records` older than `maintenance.toolExecutionRetentionDays` (default `0`, keep forever), always keeps running/interrupted/retry-requested records so uncertain tool side effects stay fenced, runs `PRAGMA optimize`, and optionally runs `VACUUM` when `maintenance.vacuumSessionStorage` is enabled.

- **SQLite startup integrity checks are now explicitly opt-out.** MothX keeps running `PRAGMA quick_check` by default before using the session database. Very large databases can skip the fixed opening cost with `MOTHX_SQLITE_QUICK_CHECK=off`; `mothx doctor` still runs an on-demand read-only integrity check and reports `sessions.integrity`.

- **Non-hosted web search now uses DeepSeek Search/Fetch.** The old `webSearch` provider/type/model configuration that registered a provider-backed search tool was replaced by local `web_search` and `web_fetch` tools backed by DeepSeek's official `POST /v1/tools/search` and `POST /v1/tools/fetch` endpoints. Provider-native hosted search for OpenAI Responses is unchanged, and Anthropic Messages uses its native hosted search while `webSearch` is enabled; both take precedence over the local `web_search` function. `webSearch` now configures `provider`, `baseUrl`, and `token` (with the provider API key as fallback); both tools are read-only and available in plan mode.

- **Tencent Yuanbao search backend added.** `webSearch.backend` selects `deepseek` (official Search/Fetch APIs) or `yuanbao` (Tencent Yuanbao SearchPro at `POST /SearchPro`). The Yuanbao backend sends `{"Query": ...}`, normalizes the returned `Pages` into title/URL/site/date/score/passage results, authenticates with `webSearch.token` or `${TENCENTCLOUD_WSA_APIKEY}`, and currently provides search only, so `web_fetch` remains available only with the DeepSeek backend.

### ⚡ Performance

- **Opening and listing sessions no longer rescans the whole store.** A current database reads its migration ledger once and opens without a write transaction or writer lock; EventStore inspection is reused per open; execution facts, list metadata, and message counts are batched; cascade, export, and stats projections stop opening every session; and search uses one read-only scan that preserves compaction and content-override semantics.

- **User background mode lowers large-area backdrop blur.** When a user background image is active, the app surface veil, control/titlebar surfaces, composer, and home quick cards use smaller blur radii, reducing continuous GPU compositing cost while keeping the semi-transparent surfaces readable.

- **Repeated searches reuse unchanged EventStore projections.** A fingerprint-keyed, byte-bounded cache avoids replaying the same EventStore session on every search; an append or segment rotation invalidates it.

- **Repeated session searches reuse the completed page.** A query/page cache sits in front of the candidate scan, so a repeated Desktop/WebUI history query performs no list query and no content replay. Cache entries are keyed by the durable store-wide write version, which SQLite triggers bump on session, legacy payload, EventStore projection, and project-membership writes; an append, title/binding/cwd change, delete, or write from another process invalidates the page instead of serving stale results.

- **Session list rows no longer scan the EventStore at startup.** First-user preview, latest title, and binding metadata are persisted in a small SQLite display projection, written with each committed batch, copied on fork, rebuilt with the event projection, and backfilled by maintenance. List and bindings reads use the row when present and fall back to the canonical EventStore scan when it is missing.

- **Desktop settings panels no longer re-render on every background chunk.** All 16 settings panels now select only the connection/store fields they display instead of subscribing to the whole app state.

- **Session content search now narrows work through a derived FTS5 index.** Searches ask a trigram full-text index for candidate sessions before replaying anything; the canonical replay still decides the final match, so compaction-discarded content and content overrides keep their exact semantics. The index is written in the same transaction as each append, rebuilt with the event projection, copied on fork, and backfilled when a pre-index session is attached. Short queries, index errors, and not-yet-indexed sessions fall back to the previous full scan, and search itself remains read-only. The daily session-storage maintenance pass also backfills up to 512 unindexed sessions, newest first, so existing history becomes searchable without opening every session.

- **Desktop streaming and long-list scrolling no longer re-render the whole shell.** Renderer state notifications are coalesced into one commit per frame, transcript items are replaced immutably so unchanged Markdown/tool cards skip rendering, the sidebar/status bar/composer/plan panel subscribe only to the state slices they display, offscreen transcript blocks can skip layout/paint, and chat auto-scroll is coalesced with the commit that paints the chunk.

- **The initial Desktop task list no longer scans every session sequentially.** ACP list rows now use a structural-only EventStore projection that decodes just the first user preview and latest title/bindings, and the page prefetches those projections with a bounded worker pool. Canonical session open still verifies every batch digest and fails closed.

- **Electron no longer forces software rendering on every packaged Linux desktop.** GPU compositing is kept when `DISPLAY`/`WAYLAND_DISPLAY` exists (with an explicit `MOTHX_DESKTOP_DISABLE_GPU` escape hatch), and the `/dev/shm` fallback is applied only when that mount is missing, unwritable, or smaller than 128 MB. ACP events are also coalesced into one IPC delivery per frame, and live diagnostic logs cross IPC only while the log viewer is open.

- **Desktop no longer starts transition/animation storms on hover, theme changes, or scroll reveals.** Tailwind `duration-*` no longer accompanies `animate-in` (which made every hovered sidebar row transition all inherited properties), transcript cards no longer replay entrance animations when `content-visibility` reveals them during scrolling, the sidebar scrollbar keeps a constant 8 px width, and theme switches temporarily suppress transitions on inherited colors.

- **Long-lived Desktop windows stay bounded.** The live transcript renders a 300-item tail window (expandable locally), status/retry/compaction notices update in place instead of accumulating, session/search/subagent/run-status caches are capped, progress polling cannot overlap, transcript lookup uses an index instead of scanning every chunk, oversized tool output is capped in the display copy, and `desktop.log` rotates at 8 MB between launches.

### 🐛 Bug Fixes

- **Stuck detection no longer stops reasoning-only progress, and the terminal error keeps its reason.** Turns that produce reasoning output now count as progress, so a reasoning model that keeps calling tools without user-facing text is no longer treated as stuck; the silent-turn guard still stops a loop with neither text nor reasoning. `ErrAgentStuck` now carries the silent-turn count and is projected through the Run result and error event, so Runtime `ErrorInfo` and every adapter can report why the loop guard stopped.

- **A partially applied session-list migration now converges.** Some databases recorded schema version 49 before the Run index was added to that migration body, so `idx_session_runs_session_status_started` stayed missing forever: recorded versions are skipped, not re-inspected. Version 50 re-asserts the index with `CREATE INDEX IF NOT EXISTS`, converging those databases on the next start while leaving fresh ones unchanged.

- **Stopping a Responses background task during attachment now stays cancelled.** Concurrent WAL reads can let a stop mark the Run cancelling before the background coordinator attaches its Agent. That path previously fell through to the default `failed` terminal status and could orphan the provider-side task. It now preserves `cancelled` and explicitly cancels the remote Responses task.

## v1.3.106

### 🐛 Bug Fixes

- **Desktop chat and home backgrounds no longer render the canvas dot mesh.** The decorative dot overlay was removed so background images and surface treatments stay clean on both views.

## v1.3.105

### 🐛 Bug Fixes

- **Desktop hides the window-style switch and aligns platform defaults.** macOS hosts now resolve to the macOS frame and Windows/Linux hosts to the Windows 11 frame before `desktop-store.json` loads, and the manual switch is hidden behind a feature flag while its implementation is retained for later reuse.

## v1.3.105-pre-7

### 🐛 Bug Fixes

- **Runs that stop on a tool-call turn now reach a terminal state.** When the assistant payload and tool results were already committed, the terminal turn-end was re-parented under an earlier entry and rejected by the leaf fence, leaving the Run terminalizing and its execution lease unreleased. The turn-end now anchors at the manager's current leaf, and the TUI maps incomplete tasks to the canonical `RunStateIncomplete` state.

## v1.3.105-pre-6

### ✨ New Features

- **Desktop shows and inspects sub-agents.** The chat header now reports how many sub-agents the session has and whether they are running; opening it shows a read-only panel listing every child with its status and renders one child's transcript with the ordinary chat message, tool-card, and reasoning styles. ACP adds the read-only `mothx/subagent/list` and `mothx/subagent/messages` projections plus the `subagentPanel` capability key, so Desktop no longer relies on isolated started/terminal cards.

### 🐛 Bug Fixes

- **Stop handling now projects one Runtime decision across TUI and ACP, with race and recovery fixes.** ACP `session/cancel` snapshots the Run ID under `cancelMu` instead of racing the prompt handler, and the shared stop projection is bounded so it cannot stall the JSON-RPC read loop. TUI abort/reset moves the canonical stop and terminal write off the Bubble Tea update loop (quit waits for completion), so the UI no longer freezes; a canonical Run terminalized by another owner is adopted locally even when the terminal state differs, with the full terminal broadcast, instead of leaving the session permanently busy. A stopped recovered Responses background task now terminalizes as `cancelled` rather than `failed`.

## v1.3.105-pre-5

### 💥 Behavior Changes

- **The embedded Windows BusyBox now requires Windows 10 or later.** `busybox-windows-x86.exe` and `busybox-windows-x86_64.exe` are rebuilt from the fork's UTF-8 configs (`mingw64u_defconfig` for x86_64, `mingw32w_defconfig` for x86) and carry a UTF-8 application manifest (`activeCodePage=UTF-8`) together with `FEATURE_UTF8_INPUT`, `FEATURE_UTF8_CONSOLE`, `FEATURE_UTF8_AUTODETECT`, `FEATURE_UTF8_CHILD_ENV` and `UNICODE_SUPPORT`. Non-ASCII `sh -c` command text now reaches argv as UTF-8 instead of being down-converted to the system ANSI code page (GBK on zh-CN Windows), and the child environment keeps the UTF-8 baseline. The build sets `FEATURE_FAIL_IF_UTF8_MANIFEST_UNSUPPORTED=y`, so on Windows 7/8 BusyBox refuses to start; the `bash` tool then falls back to PowerShell exactly as it does whenever BusyBox is unavailable, so commands keep working (without the UTF-8 baseline). MothX continues to document Windows 10/11 as its supported Windows floor.

### 🐛 Bug Fixes

- **Captured Windows output is normalized at the capture boundary.** Child processes choose their pipe encoding independently — Python, Java, the C runtime and shell builtins often use the ANSI code page (GBK on zh-CN Windows) while Go, Rust, Node.js and most CLIs write UTF-8, and a single command can mix both. Rather than injecting a per-runtime environment variable, the `bash` tool now normalizes captured stdout/stderr through `platform.DecodeProcessOutput`: bytes that are not valid UTF-8 are decoded with the active code page, valid UTF-8 is trusted, and mixed output is resolved per maximal non-ASCII run. `MOTHX_WIN_OUTPUT_ENCODING=utf-8` forces UTF-8, and a numeric value such as `936` forces that code page.

- **Genuine UTF-8 text is no longer re-read as GBK.** The two encodings overlap on two-byte sequences, and the previous whole-block heuristic could decide once for an entire capture, re-decoding real UTF-8 text into unrelated Han characters (`Привет` → `袩褉懈胁械褌`, and a mixed line into `涓枃`). Ambiguity is now resolved per non-ASCII run and only when the stream carries no stronger UTF-8 signal: a stream whose UTF-8 reading contains CJK characters or any 3- or 4-byte sequence is never second-guessed, and only short runs of two-byte pairs are eligible. Byte-identical legacy fragments (for example a lone GBK `写`) still decode as before.

- **The extracted Windows BusyBox is refreshed when the embedded asset changes.** A previously extracted copy is compared with the embedded asset by SHA-256 and replaced atomically when they differ, so an upgraded MothX never keeps running an old shell. If a running BusyBox holds the executable image locked, the old copy is kept for that run and the refresh is retried on the next startup.

## v1.3.105-pre-1

### ✨ New Features

- **New Gitee/Moark Model: `deepseek-v4.1-flash-1017`**
  - Added `deepseek-v4.1-flash-1017` to the `gitee` and `moark` providers, directly after `deepseek-v4.1-flash` and with identical parameters: a 1M context window, reasoning support, and text+image input; no default max_tokens is sent.

- **New MiniMax Model: `MiniMax-M3.1-Flash`**
  - Added `MiniMax-M3.1-Flash` to the `minimax` provider: reasoning support with thinking intensity via the Anthropic-compatible `output_config.effort` scale (adaptive thinking format; `minimal` and `low` map to `low`, the rest map one-to-one to `medium`/`high`/`xhigh`/`max`), a 1M context window, and text+image+video input. The preset declares a 1M output ceiling (the full context window), while requests still use MothX's normal output-token default unless you raise it explicitly.

- **Volcengine Retired Models Removed.** Volcengine has taken `kimi-k2.7-code`, `doubao-seed-2.1-turbo`, and `minimax-m3` offline, so the `volcengine`, `volcengine-agentplan`, and `volcengine-codingplan` presets no longer list them (including the standard channel's `doubao-seed-2-1-turbo-260628` snapshot). The same IDs remain available on other providers such as Gitee/Moark. Because preset order is also the fallback when no default model is configured, an unconfigured standard `volcengine` session now defaults to `doubao-seed-evolving` instead of the retired snapshot.

- **DeepSeek V4.1 Thinking Intensity.** DeepSeek V4.1 models in the Gitee/Moark and Volcengine presets now use the verified `reasoning_effort` parameter instead of only a thinking switch. MothX's `minimal`, `low`, `medium`, `high`, `xhigh`, and `max` levels map one-to-one to the gateway scale, while `off` sends `none` to disable these gateways' think-by-default behavior. Gitee/Moark and Volcengine Agent Plan were validated live across the complete accepted enum. All DeepSeek V4.1 model IDs default to this format, including third-party gateways; a deployment that only accepts the older thinking switch can opt out with `thinkingFormat: "thinking-only"`.

- **Unsupported `reasoning_effort` falls back automatically.** If an OpenAI-compatible endpoint rejects `reasoning_effort`, MothX retries immediately without the field (keeping the DeepSeek V4.1 thinking switch), shows the reason in the retry notice, and records `thinkingFormat: "thinking-only"` plus `supportsReasoningEffort: false` for that model so later runs omit it. The fallback does not consume a retry attempt.

- **Sessions reject unusable working directories early.** `internal/session` is the single owner of working-directory validation, with the Runtime API delegating to it. Session creation, reopening, rebinding, ACP `mothx/session/setWorkDir`, and channel session resolution now require an existing absolute directory before persisting or assembling sandbox and tool resources. An ACP same-directory request no longer detaches a usable runtime when its directory has disappeared, and a channel run validates the bound session's persisted cwd rather than the platform default.
- **Desktop uses an explicit draft-directory model.** The legacy workspace-default fallback and settings panel were removed. Quick-start drafts receive one process-local `mkdtemp` scratch directory, while a New Task draft remains unset until its native picker or worktree action supplies a directory. Picker history is only a convenience for the next dialog; draft state carries a generation so a stale quick-start, picker, or ACP completion cannot overwrite a newer New Task.
- **Runtime coordinates local session submissions.** `SessionRuntime` owns one `(database identity, session ID)` FIFO `SubmissionCoordinator`, and `ExecutionRuntime.Completion` is the authoritative completion barrier. TUI queued input, ACP prompt admission, Channel/Cron/ESM/Knowledge admission handoffs, shutdown, cancellation, and structured local/external busy classification now share that lifecycle instead of polling lease errors or starting a successor from an Agent finish event.

### 🐛 Bug Fixes

- **Session transcript storage now has an EventStore migration path.** Runtime-bound sessions can keep canonical message, tool, compaction, turn, and terminal payloads in a session-scoped append-only EventStore while SQLite retains fenced Run/lease/decision/turn control state and rebuildable metadata projections. The path includes intent reconciliation, bounded/fsynced batches, EventStore paging/fork/recovery support, and fail-closed corruption handling; legacy sessions remain readable through the named compatibility bridge. Reading the store is kept strictly separate from repairing it: only the lease-holding append path may truncate an incomplete tail or materialise the rebuildable manifest, while observation (`EventStore.Inspect`, and therefore session load, reconciliation, and every adapter read) classifies corruption identically but never writes to the directory — so opening a session can no longer mutate its stored bytes, race a concurrent owner's fsync, or leave directories behind on teardown.

- **Migrated sessions keep their turn boundaries addressable.** Legacy `entries.seq` is a database-global AUTOINCREMENT that interleaves every session sharing `sessions.db`, so it can numerically land inside another store's range and prove nothing about where a row lives. Migration now rebuilds transcript order from the persisted parent chain and translates each `conversation_turns` interval into EventStore positions inside the same fenced commit transaction, so fork resolution and open-turn recovery still point at real markers. Projection `turn_id`/`run_id` are derived from the decoded marker payload instead of the batch envelope (migration exports markers with an empty envelope, which previously left every migrated marker without turn identity and silently broke the COALESCE fallback in turn state reads and `ListOpenTurns`). Reconciliation is no longer a side effect of binding a session: it moved into the shared load path as `ConvergeEventStore`, so every entry point that merely opens a session — serve/chat, the background run coordinator, channels, ESM, ACP and the TUI resume path — now retires a leftover legacy payload duplicate and heals control rows on its own instead of replaying a transcript the EventStore already owns. `MigrateToEventStore` split accordingly into convergence plus the one irreversible export step (`exportLegacyTranscript`), and `Manager.Reload()` reloads through the locked body so adopting another path's flip cannot self-deadlock on the non-reentrant manager mutex. Sessions flipped by an earlier build therefore heal on their next open rather than their next bind, and an entry type the store cannot replay (`custom`/`custom_message`) fails the export closed rather than dropping it from the transcript.

- **Server shutdown no longer races a run it promised to drain.** A background run used to be admitted durably and only then handed to a goroutine, so a `Shutdown` landing between those two steps left an active Run that nothing drained while the process was already closing its session databases. `SessionPool` now separates reserving a drain slot from starting work: `ReserveBackground` claims the slot before the durable admit and `LaunchBackground` moves that ownership onto the executor goroutine, so the slot is held continuously from admission until the executor returns, and `Shutdown` waits for the caller either to launch or to give it back. The release is split in two layers — `runtimeRelease` (runtime pin plus concurrency slot) and `handOffRelease` (the drain hand-off) — and each executor registers `handOffRelease` first, making it the outermost defer so the artifact collector close, run-context cancel, fallback terminal write and `FinalizeRun` all finish inside the drain. Orphaned Responses runs recovered by reattach follow the same barrier. `LaunchBackground` deliberately does not derive a cancellable context from the stop signal the way `GoCtx` does: a durable Run owns a fenced execution lease and must reach its own terminal transition, so cancelling here would orphan it instead. `Shutdown`'s drain wait is now bounded by the caller's context and reports `ctx.Err()` rather than blocking forever, because a task that never returns (an agent awaiting an approval nobody will answer, a provider stream ignoring its context) is an availability problem, not a reason to make the process unkillable; ownership still lives in the fenced lease, so returning early never terminalizes a live run. The ordering invariant cannot be expressed in types and cannot be pinned end-to-end — an approval-blocking fixture provably never reaches the executor's deferred tail, while a fast-terminalizing fixture makes the assertion vacuous — so `internal/architecture/drain_release_guard_test.go` holds it statically, walking every `LaunchBackground` site through its wrapper-to-executor delegation chain and checking that the drain parameter sits at the position derived from the callee's own signature and that the executor defers it first; four mutations confirm the guard is not vacuous.

- **Corrupted session databases now show recovery guidance.** The TUI no longer dumps SQLite's full b-tree error as an unexplained session-creation failure. It identifies the database, confirms that it was left untouched, and points to the archival `mothx pure --force` recovery path after other processes have been stopped.

- **Rotating a bound channel session preserves its durable directory.** Rotation inherits the existing session's persisted cwd instead of falling back to the platform default, and its fenced compare-and-set compares canonical paths so an equivalent stored form such as a trailing separator still succeeds while a real concurrent change is rejected.
- **Feishu tool-image cleanup is concurrency-safe.** Each delivery materializes images beneath a unique private temporary directory and removes the whole directory on every exit path, preventing parallel runs from collecting one another's files and leaving no image bytes behind in the work directory.
- **Session EventStore migration has one unified entry point.** Migrating an old session to the EventStore used to happen only from `SessionRuntime.BindSession`, so entry points that assemble sessions directly — ACP/Desktop, channels, ESM, and background runs — left old sessions on the legacy SQLite transcript and kept new sessions on the `sqlite` content store. `BindSession`, `AttachSessionResources`, and `Builder.Build` now call the same migration entry point, `Manager.MigrateToEventStore`, with no per-site wrapper or special handling: an existing session is exported to the session-scoped EventStore and a new one is flipped to it regardless of which adapter opened it, with no divergence in content ownership. The entry is now safe to call unconditionally — while another owner is running the session it is a successful no-op instead of an attach-blocking error, the self-consistent legacy store keeps serving, and a later idle attach completes the migration; only corrupt or unreplayable legacy data fails closed.
- **Stopping a session no longer fails while its run is terminalizing.** A terminal write that failed after the durable Run entered the committed `terminalizing` window left its row in a state only a terminal transition may advance, yet the Web UI stop path still tried to force `terminalizing` -> `cancelling`, which the run store rejects — so the request returned `persist run cancellation: invalid session run transition "terminalizing" -> "cancelling"` and the run looked permanently uncancellable. `ExecutionRuntime.CancelDurable` and the shutdown cancel path now detect a prepared/terminalizing terminal transaction, skip the illegal cancelling write, accept the cancellation (still cancelling the loop), and restart the prepared terminal write when its retry had stopped, so an interrupted run can still reach a terminal state.
- **Appending to a session's EventStore is no longer quadratic in transcript size.** EventStore appends used to re-read the whole log several times per batch — a health inspection, an idempotency scan, a next-sequence scan, and a commit-time validity scan — so append cost grew with the session's accumulated content (512 entries: 3.8 ms → 178 ms per batch, 5.7 s cumulative) while the legacy SQLite path stayed flat. The health gate now trusts the process-local append-state cache whenever it is fresh for the current physical revision and checks only that every SQLite intent is committed; `NextSequence` reads the cached cursor; the idempotency probe uses the projection index and reads the full committed transcript only on a real retry; and `CommitEventIntent` accepts the just-fsynced batch instead of rescanning. Appends are now constant-time in transcript size (same probe: ~3 ms per batch, 0.30 s cumulative, about 19x faster), with the intent/lease protocol, fencing, and recovery verification unchanged. A deterministic regression test pins that appending to a warm session performs no whole-log scans.
- **Opening a brand-new Web UI session no longer reports `session_not_found`.** A server-allocated Web UI session is persisted only when its first run starts, but the run-event, capability-event, and sub-agent lookups rejected that still-unpersisted id, so the Web UI surfaced `session_not_found` while creating a session. Those three lookups now project an empty result for an allocated id — matching the trajectory, capabilities, runtime, and message lookups — while an arbitrary unknown id is still rejected.
- **EventStore migration is bounded and self-healing.** The one-time export of an old session's transcript is now written in batches of 64 entries instead of a single unbounded batch, so one fsync and one SQLite projection transaction stay bounded no matter how large the transcript is. The export also no longer wedges on stale or interrupted state: because the content store stays SQLite until the flip, any EventStore bytes or intents a previous interrupted attempt left behind are discarded and the transcript is re-exported, instead of refusing the migration and failing the attach.

## v1.3.104

### ✨ New Features

- **StepFun Step 5 Preview model.** The StepFun provider catalog now includes `step-5-preview`.
- **Feishu delivers tool-generated images.** Supported PNG, JPEG, GIF, and WebP images produced during a Feishu-bound run are materialized through the Runtime artifact pipeline and sent as image messages alongside the textual response.

### 🐛 Bug Fixes

- **ACP conversations retain their session history.** ACP builds a fresh Agent for each prompt but previously omitted the shared replay-seeding step, so every follow-up message was processed as a new conversation. Prompt handling now reloads the session manager and loads its canonical replay state into the newly built Agent while preserving the Runtime-owned current user entry, avoiding both amnesia and duplicate transcript rows. Regression coverage exercises two real stdio ACP prompts and both serve chat and WebUI run-submission paths.
- **A live session owner can survive transient database stalls.** Recovery defers takeover when the synchronized lease bus reports a fresh announcement from another live owner, even if its SQLite lease row has expired; a same-process lease that is still live but could not renew is reported as busy instead of being reclaimed. Database unavailability or wall-clock expiry alone therefore remains an availability problem, not evidence of ownership loss. Fenced CAS takeover and explicit release remain the only ways to displace a live owner.
- **Long-running provider turns keep their retry budget.** Stream transport and timeout recovery counters reset after a successful turn. Independent transient failures no longer accumulate across an entire run and exhaust continuation budget, while the per-turn cap still bounds growth from a repeatedly stuck turn.
- **An ACP cancel in the final registration window takes effect.** After the Run becomes registered but before its cancellation handle is installed, the admission context is rechecked so a narrowly timed cancel terminates the prompt instead of starting a Run the client already abandoned.
- **New WebUI sessions open without a false not-found error.** A server-allocated deferred session ID that has not yet been persisted by its first run now projects default capabilities and an empty trajectory from `/api/sessions/{id}/runtime`, `/capabilities`, and `/trajectory`. Unknown, mistyped, and deleted IDs still return 404 rather than masquerading as a blank new session.

## v1.3.103

### 💥 Breaking Changes

- **Inbound webhook support removed.** The serve inbound webhook feature (`channels.webhooks` configuration, `/webhook/*` routing, and its agent-task handler) has been removed entirely; webhook events are no longer accepted, and a `webhooks` section in existing configuration files is ignored. Use the OpenAI-compatible API or the WeChat/Feishu messaging channels instead.

### ✨ New Features

- **Cross-process session ownership is now synchronized across local processes over the lease bus**
  - The loopback UDP `SessionLeaseBus` no longer only wakes peers: notifications carry a canonical `DatabaseIdentity`, a per-origin `Seq`, and the owner PID/run, and every process keeps a global in-memory ownership view keyed by `(DatabaseIdentity, sessionId)`. Owners re-announce held leases every 10s (`ownership_snapshot`) so a lost acquire self-heals and an otherwise-silent owner stays fresh within a 30s liveness window. Receivers drop duplicate/out-of-order messages via `Seq`, mark an origin's entries uncertain on a sequence gap or an epoch conflict, and fall back to SQLite on any miss, staleness, or uncertainty — notifications never authorize admission or cancellation.
  - `agentruntime.InspectSessionExecution` now answers a fresh, remote execution lease from the synchronized cache (marked `source: "cache"`) and otherwise reads SQLite and refreshes the view; the snapshot projection is a single shared function so the two paths cannot diverge. `session.RuntimeLeaseBusMetrics()` exposes sent/send-failed/received/invalid/self-skipped/duplicate/applied/gap/uncertain counters. The wire version is 3 and the datagram limit 4096 bytes.

- **TUI queued messages are now visibly rendered while a run is active**
  - Submitting input while a run owns the session has always queued it for ordered delivery, but the queue was invisible: the input box cleared with zero feedback until the run finished. The live view now renders a styled "⏸ N queued" section below the spinner with a one-line preview per pending submission (at most 3 shown, overflow as "+N …"; multi-line input is flattened and truncated to the terminal width). The section disappears as the queue drains, and each prompt still renders its canonical "You:" transcript line when it actually starts — the indicator is pure managed-view state and never enters scrollback or session history.
  - The header is bilingual (zh/en) through the existing i18n catalog, and the new rendering is covered by focused unit tests (empty queue, counts/previews, visible cap, width bounding).

- **Cross-process session ownership is now visible in TUI and ACP before admission fails**
  - TUI and ACP previously only cancelled their own in-process runs; a session owned by another live process, an orphaned run left by a crashed owner, or a detached remote run stayed invisible until the next prompt admission rejected it. Both adapters now project the canonical Runtime snapshot (`agentruntime.InspectSessionExecution`) instead of growing local ownership state.
  - TUI: the sessions dialog and `/sessions` list render a compact ownership badge per session (running / running elsewhere / interrupted / remote / reserved / recovery failed), and activating a session prints one status line explaining a non-idle cross-process state (with the owner PID when known). A new bounded batch projector `agentruntime.InspectSessionExecutions` backs list/page views; unreadable sessions degrade to “unknown” instead of failing the listing.
  - ACP: the additive feature key `sessionExecutionState` advertises the new projection. `session/load` and `session/resume` responses carry an optional `execution` snapshot when the session is not idle, and `session/list`/`listAll` pages include `_meta.execution` for non-idle sessions only. Standard ACP semantics are unchanged; clients without the feature key can ignore the fields. Desktop-side consumption of the key is a follow-up.

- **Knowledge Base Usability Completion**
  - **Ignore rules and discovery diagnostics.** A knowledge base now accepts an `ignoreGlobs` list, merged with the fixed ignore directories and the suggested patterns read from the source root's `.gitignore`/`.mothxignore` (read-only). Every scan records a bounded discovery projection (`discovered`/`ignored`/`skipped` with per-path reasons) on the snapshot, so a file that is never indexed is explained instead of silently dropped. Files that are oversized, binary/non-UTF-8, or unreadable are marked `skipped` with a reason and are not handed to the model.
  - **Incremental diff summary.** Each rebuilt snapshot persists an `added`/`modified`/`removed`/`unchanged` projection with bounded path samples; a fully unchanged scan keeps the existing snapshot-reuse event and now carries the all-zero diff in its event data.
  - **Richer graph and query.** `knowledge_nodes` gained a `fact`/`candidate` status with `confidence`, a new `knowledge_entity_aliases` table merges a file node's basename with its path label, and Markdown links produce deterministic, locally verified `references` edges while a code file's conventional test file is linked with a deterministic `tested_by` edge and its import statements produce deterministic `imports` edges to module nodes, and a code symbol declaration is a `declares` edge rather than a generic `contains`, while a code file that references a present config file gets a deterministic `configured_by` edge, and a symbol that invokes another symbol declared in the same file gets a deterministic `calls` edge, while a document definition or an RFC 2119 requirement produces a deterministic `defines`/`requires` edge, and a document that states it supersedes another present document gets a deterministic `supersedes` edge. Queries now traverse up to two bounded hops (≤64 nodes, ≤96 edges), rank by relation weight, evidence count, and query hit, drop evidence-free candidates, and return structured `uncertainties` plus a `truncated` flag. The Indexer Agent may additionally propose candidate entities: a label that literally occurs in a cited chunk is stored as a grounded `candidate` node (never a fact), while an ungrounded one is stored evidence-free and hidden from default results. The Knowledge MCP `search_knowledge_base` result adds `relationType`/`confidence` per excerpt and projects `uncertainties`/`truncated`.
  - **Management surface.** New additive ACP methods and HTTP endpoints expose canonical index Run history (`runs/list`, `runs/get`), file-level source browsing (`sources/list`, no contents, with per-file chunk counts), index clearing (`clear`, keeps configuration and the source directory), and scheduled-state projection (`schedule`, reusing the shared Cron store for next-run, last result, and pause/resume). New capability keys `knowledgeRuns` and `knowledgeSources` gate the Desktop panels. Scheduled reindex plans are invalidated when a base's root directory is unavailable.
  - **Stable index error code.** An index pass that cannot build the configured Indexer provider/model now fails with a stable `knowledge_base_model_unavailable` code recorded on the canonical Run's structured error info and projected as `errorCode` in the run history; the ACP/HTTP management surfaces map the same code instead of a generic operation failure.
  - **Scan trigger coalescing.** A reindex trigger that arrives while a scan is already running is no longer dropped: it is coalesced into exactly one follow-up pass (the most recent trigger source wins) instead of starting a parallel scan or queueing one run per trigger. Time-window debounce is not implemented.
  - **Desktop and Web UI panels.** The Desktop knowledge panel and the Web UI knowledge view now surface index run history, source browsing, and a clear-index action, gated by the `knowledgeRuns`/`knowledgeSources` capability keys; the Web UI also exposes the schedule and ignore-glob fields.
  - **Cross-entry consistency.** The Web UI no longer forces `schedule=manual` or `thinkingLevel=none`: it reflects the persisted cadence, preserves an existing Desktop schedule on save, and sends ignore globs. An architecture guard pins the remaining legacy knowledge-context bridge (`KnowledgeCapsule`/`WithKnowledgeContext`/`knowledgeBaseRefs`) to the Runtime owner and the single ACP caller, with a documented removal condition.
  - **Quality baseline.** A controlled benchmark (`make knowledge-benchmark`) indexes a deterministic fixture and enforces documented regression thresholds for index duration, MCP query p50/p95, tool-result size, citation coverage, uncertainty coverage, and token estimate.
  - Knowledge-store schema version advances to 4; existing snapshots stay readable (added columns carry safe defaults) and are rebuilt on the next scan.

- **Context Guard Preserves Omitted Oversized Tool Outputs**
  - When a provider request would exceed the model input budget, the context guard no longer discards the oversized tool result for good: the full output is first saved to `<workDir>/.mothx/tmp/context-guard/` (private `0700`/`0600` permissions, the same staging convention as `.mothx/tmp/inputs`), and the guard tool-result message carries the file path with total line/byte counts, explicitly steering the model to page through the saved file with `read` offset/limit or search it with `grep` instead of re-running a possibly non-idempotent command (deploys, migrations, one-off scripts).
  - When the output cannot be saved (no working directory, write failure), the guard falls back to the previous omit-only wording. The staging area is pruned best-effort to the newest 50 files, and the guard status event now also surfaces the saved path.

- **Desktop Bundles the MothX Runtime and Supports Choosing the Runtime Binary**
  - **Every desktop package now ships a runnable `mothx` CLI.** The desktop release build vendors one source-built runtime per packaged architecture (macOS arm64 and x64, Windows/Linux x64) and injects the architecture-matching binary into `<resources>/app/vendor/mothx/bin/` after packing, before code signing seals the macOS bundle. Until now the macOS x64 package received the build host's arm64 runtime, so the Intel Mac client could not start its ACP runtime at all; the packaging step now verifies the bundled binary's ELF/Mach-O/PE architecture (including little-endian and fat Mach-O headers) and fails the build on a mismatch instead of shipping a broken client. Windows/Linux artifacts no longer carry a second copy of the runtime beside the app directory.
  - **Runtime binary setting.** The desktop settings (运行时 → MothX 运行时二进制) let the user switch between the bundled `mothx` executable (default) and a custom `mothx` binary path. Selection and validation live in the privileged Electron main process, the ACP runtime restarts on the switch, an unavailable custom path falls back to the bundled runtime with a visible notice, and a custom binary that fails to start rolls the selection back so the client stays usable. The `MOTHX_BINARY` environment variable remains the highest-priority development override.

### 🐛 Bug Fixes

- **Interactive TUI no longer freezes on slow MCP servers at startup**
  - Configured MCP servers were connected sequentially and strictly before the TUI came up: one unhealthy or slow server (for example an `npx` server downloading on first run, or an unreachable remote host) blocked first paint for up to its 15s handshake timeout, and any failure aborted the whole launch. `/reload` re-execs the process, so it paid the same cost again.
  - Connections now run concurrently, so a set of slow servers costs the slowest one rather than their sum, and the group can be bounded with an overall timeout that caps connection startup only: a deadline never tears down an already-connected server. The interactive TUI now defers MCP entirely: the runtime comes up immediately, the TUI connects configured servers in the background after the program starts, tolerates individual failures (surfaced as a warning instead of aborting), and rebuilds the next agent so its tool surface picks up the newly connected servers. Non-interactive `--print` keeps the strict, synchronous behavior.

- **ACP keeps cancel reachable while a session is loading and serializes a cascaded close against a child prompt**
  - Session-scoped ACP requests run on an async per-session lane, so a slow `session/new`/`load`/`fork` no longer head-of-line blocks the JSON-RPC read loop and `$/cancel_request`/`session/cancel` stay reachable. `session/prompt` now runs on that lane too; because it can block on execution admission (including the same-process draining wait) before the Run registers its cancel handle, its admission context is registered synchronously and is cancellable, so a cancel arriving before or during admission aborts the prompt instead of starting a Run the client already cancelled.
  - `session/close` now closes each cascaded descendant session on that session's own lane, so a concurrent prompt for a descendant cannot interleave with its shutdown. Note the response ordering: `session/prompt` is answered asynchronously, so a request issued immediately after a prompt (including `session/list`) is no longer guaranteed to observe the just-started Run — use the `run_status` event or retry.

- **Runtime lease bus listener no longer disables itself after a last-subscriber race**
  - When the final subscriber unsubscribed while the UDP listener was still binding, the listener returned before its deferred cleanup, leaving its `started`/`listening` state set and the closed socket cached, so the process silently stopped hearing cross-process ownership events until restart. The early return now resets the listener state so the next subscription rebinds.

- **Advisory UDP bus hardening: rebuild-notice scoping, receive-side coalescing, and a cheaper publish path**
  - The unauthenticated loopback lease bus accepted `database_rebuilt` notices for any path, so a forged or stale packet could make every peer process run a close/checkpoint attempt and surface a user-facing "database was replaced" warning for a file it never opened. The watcher now acts only on paths with a live cached connection in `internal/db` (new `IsCached` probe); genuinely rebuilt files are still retired exactly as before, and files this process never opened are ignored silently.
  - The wire validator no longer accepts the `renewed` type: heartbeat renewals were never published, and keeping the dead entry invited a future publisher to silently reintroduce one broadcast per session every heartbeat tick. A regression test pins both behaviors, and the Windows socket variant now documents that `SO_REUSEADDR` port hijacking can at worst degrade the advisory bus to durable SQLite polling.
  - Receive-side amplification is now bounded: serve and ACP wake handlers go through the shared `session.SessionWakeCoalescer`, which keeps at most one in-flight projection per session plus one trailing re-run (so bursts still converge on the latest durable state) instead of spawning one goroutine and one full DB re-read per datagram.
  - Publishing no longer dials a fresh UDP socket per message: one cached sender socket per broadcast address with a 200ms write deadline and a 5s dial backoff keeps lease release/run terminalization off the pathological latency path while preserving synchronous, exit-safe delivery and per-process ordering.

- **Session ownership mutation policy is now one shared path across ACP and serve**
  - Administrative mutations were forked: serve expert/capability patches reconciled orphaned runs through `agentruntime.AcquireSessionMutation`, while ACP (`withSessionMutationLease`, delete cascade) and serve session Delete/Bind/Unbind/Transfer called the raw `session.AcquireMutation(s)`. A session orphaned by a crashed owner (active run row, no live lease) therefore auto-recovered for one WebUI path but permanently failed with "session already has an active run" / `session_running` conflicts for ACP configuration changes and WebUI delete/bind/unbind/transfer.
  - These call sites now use the shared Runtime wrappers — including the new `agentruntime.AcquireSessionMutationUnlessHeld` (single owner for the "a live in-process lease is already the authority" skip, previously hand-written in both ACP and serve) and `AcquireSessionMutationGroup` (sorted, deadlock-safe multi-session acquisition with per-session orphan reconciliation) — so every entry point applies the same fenced takeover and recovery policy. The Responses-run admin paths in `responses_run_api.go` remain a documented bridge: a cancel/abandon must not trigger recovery of the very run it targets.
  - ACP prompt-admission and admin-mutation errors no longer collapse every cause into one opaque "session already has an active run"; the underlying reason (lease busy, recovery required, detached remote execution) is preserved in the wrapped error.
  - The architecture guard now rejects new adapter-level direct `session.AcquireMutation`/`AcquireMutations` calls outside the documented bridge, and regression tests cover unless-held acquisition, orphan-run recovery on delete, and group acquire/release semantics.

- **WebUI mode/capability patch no longer fails with "session runtime lease was lost" on sessions previously owned by another process**
  - Capability persistence (`SaveSessionCapabilities`) and its change events are lease-fenced writes. A session that was ever executed by another process — for example created and run in the TUI, which was then closed — keeps a released/expired `session_runtime_leases` row, so a later cold WebUI PATCH (`/api/sessions/{id}/capabilities`, `/api/sessions/{id}/runtime`) validated against a lease nobody held and always failed with `session runtime lease was lost`.
  - The idle capability-patch path now reclaims the session through the shared Runtime mutation lease (`agentruntime.AcquireSessionMutation`, the same fenced epoch-bump takeover the expert-binding patch already used), so patches succeed after a TUI/serve handoff while a live external owner still surfaces as contention. When the current process already holds the lease (an in-run patch), it remains the authority and no second acquisition is attempted.
  - Lease contention on these endpoints now maps to HTTP 409 instead of a 500, and a regression test covers patching a session whose lease was acquired and released by a previous owner.

- **ACP no longer becomes wholly unusable when the default provider lacks a key**
  - `mothx acp` used to treat an unusable default provider (missing API key, unknown provider, no usable model) as a fatal startup error: the process exited with the structured startup line, so initialize, sessions, and the entire management plane (`mothx/manage/*`) were unavailable — clients such as Desktop could not even reach the settings needed to configure a provider.
  - ACP now starts normally with a single stderr warning; management, settings, session history, skills, and knowledge bases stay available, and only execution entry points (`session/new`, `session/prompt`) return structured RPC errors carrying `code`/`fix` (for example `provider_unusable`: "default provider x has no API key"). Sessions bound to another usable provider keep working.
  - Management writes (`mothx/manage/providers/save`, `providers/delete`, and `settings/patch` touching `defaultProvider`/`defaultModel`/`providers`) now rebuild the provider catalog inside the running process, so configuring a key takes effect without restarting ACP.

- **Desktop home background no longer silently fails for large images**
  - The selected background used to be injected into the shell CSS variable `--app-user-image` as a base64 data URL, but Chromium silently drops CSS custom-property values larger than 2MiB: any wallpaper above ~1.5MB encoded past the limit and left `background-image` empty without any error, while the Home logo (rendered through `<img src>`) was unaffected — exactly the "logo works, background doesn't" symptom.
  - The renderer now converts the authorized data URL into a `blob:` object URL before injecting it into the CSS variable, keeping the injected value a short string regardless of image size, and revokes the previous object URL whenever the background is replaced or cleared. A regression test asserts the conversion and revocation path.

- **Context Compaction No Longer Fails with "max iterations (1) exceeded"**
  - Compaction summarizes the conversation through a child Agent built with `MaxIterations: 1` — exactly one LLM turn for the summary. Recovery retries inside the loop (empty-response retry, output-limit escalation and continuation, content rejection, context-overflow recovery, and Responses remote-state replay) each issued a fresh provider request without spending the logical iteration counter, so any single recovery consumed the only iteration and the whole compaction aborted with `generate summary: max iterations (1) exceeded`. Because a failed compaction leaves the oversized context in place, the error then repeated on every subsequent turn.
  - These recovery attempts no longer consume the logical iteration budget — each path keeps its own bounded retry counter (2 empty-response retries, 3 output continuations, 2 content-rejection stages), so `MaxIterations` now means "productive LLM turns" and a summarizer survives empty or truncated provider responses instead of dying. This aligns the loop with the existing transport-recovery rule and the shared principle that recovery must not consume the iteration budget.
  - The summarizer child keeps a limit of 3 as a safety margin for a stray phantom tool-call turn (its tool set stays empty), and the misleading "tool result summarization returned empty result" error was renamed to "summarization returned empty result".
  - Regression tests cover empty-response and output-limit recovery within a 1-iteration budget and the summarizer child recovering from empty provider responses.

- **Desktop Tasks Run and Switch Independently**
  - Desktop described "a task is running" with one global `promptInFlight` flag, so a second task could not be started while the first ran, the new-task composer was disabled whenever any other task ran, and clicking another task in the sidebar only answered "当前任务还在运行" until the user pressed "new task" again. Run state is now projected per session (`runningSessions`): a background task never marks the active one busy, never blocks a task switch, and never overwrites the active task's status. Reopening a session that is still running keeps showing it as running instead of freezing on the load state.
  - Streamed content is routed by a single rule — content belongs to the session that owns the transcript — so a task created while another one was streaming no longer mixes both conversations into one view, and a failure in the active session always explains itself in its own transcript instead of only moving the status dot.
  - Sending is single-flight: pressing Enter twice (or key repeat) can no longer create two sessions or send the same message twice.

- **Desktop Task Lists Never Keep a Deleted Session**
  - Deleting a task now drops it from every cached projection before the refresh, and a page load requested while an older one is still in flight is chained behind it instead of being answered from the stale response, so a deleted (or regrouped, or renamed) task cannot survive in an expanded project branch. A failed task-list refresh is now surfaced as a toast instead of silently freezing the list on old rows.
  - `session/delete` and `mothx/session/delete` are now idempotent: deleting an already removed session succeeds instead of failing with `session "…" not registered in DB`.

- **Task Provider Picker Shows Usable Providers, in Usage Order**
  - The Desktop task composer ignored the `apiKeyConfigured` flag that `mothx/manage/providers/list` already projects, so providers without an API key sat in the new-task and in-session pickers next to the ones that work. Both pickers now render only the providers the Runtime reports as configured, and a runtime that projects none of them (or an older runtime without the flag) keeps a selectable menu instead of an empty one.
  - Provider order is now one authoritative projection instead of a hardcoded vendor list: `mothx/manage/providers/list` orders providers by the default provider first, then by most recent recorded request, then by the stable catalog priority for providers that were never used, and reports `usageCount`/`lastUsedAt` next to each entry. Recency leads because a provider a person just added is also the one they just started running, while a pure request count would bury a new provider behind long-lived favourites. The Desktop picker consumes that order, and a session picker shows the same providers first as the next-task picker.

- **`mothx --continue` Continues the Session You Last Used**
  - `sessions.cwd` was compared byte-for-byte, so a session created through the Desktop directory picker — which stores the real on-disk casing — was invisible to a shell that spelled the same directory differently, and `mothx --continue` silently continued some other session. Session listings now match a working directory case-insensitively on Windows and macOS and keep exact matching on case-sensitive file systems.
  - "Most recent" meant most recently *created*: `SessionInfo.ModTime`, which every listing already treats as last used (the TUI's age column, Serve's `LastUsed`, the Desktop `updatedAt`), was filled with the creation timestamp. It now carries the newest persisted entry time, `CreatedAt` keeps the creation time separately, and the virtual session handle stays keyed by creation time, so session identity is unchanged. `--continue` therefore continues the session a person actually last worked in.
  - **New `mothx --list-sessions`.** Lists recent sessions across every working directory (ID, last used, message count, work directory, title), which is how a conversation started from Desktop, Serve, or a messaging channel can be found. `--list-sessions-limit` sets how many rows are printed (default 20) and `--list-sessions-cwd` narrows the list to one directory.

- **Documentation: Whether a ChatGPT/Codex Subscription Can Be Used in MothX**
  - New FAQ entry and configuration section: a ChatGPT Plus/Pro subscription **cannot** be pointed at MothX. It is served by Codex's internal backend (`chatgpt.com/backend-api/codex/responses`) and authenticated with a ChatGPT OAuth access token that OpenAI refreshes on its own schedule, neither of which fits MothX's provider credential model (plain value / `${ENV}` / `!command`), and routing subscription access into a third-party client is not what the subscription is sold for. The docs also explain why Codex CLI itself can send a ChatGPT login to a custom `base_url`, and give the two supported alternatives: the per-token OpenAI API (the built-in `openai` provider is already configured for the Codex model family with the Responses API and the Codex user agent), or any self-hosted/corporate gateway that speaks the OpenAI Responses API.
  - Configuration gains a "pointing MothX at a self-hosted or gateway endpoint" section covering `api: "openai-responses"` with `baseUrl`, declaring `models` explicitly, the supported credential forms, the `openai-chat` fallback, and verifying a gateway with `mothx doctor`/`mothx speedtest`.

- **`make desktop-dev` now exits completely on Ctrl+C**
  - The dev runner only closed its Vite renderer watcher when Electron happened to exit first. After Ctrl+C it had already marked itself as exiting, so that branch was skipped: the watcher stayed open and kept `npm run dev` — and the `make` process waiting on it — alive indefinitely. The watcher is now closed on every exit path, including the interrupt path, and the close is awaited before the process exits so it cannot be truncated.
  - Shutdown is an explicit, bounded state machine instead of a single `child.kill()`: the first interrupt terminates Electron and arms a 4-second grace period, a process that has not exited by then is killed, and a second interrupt skips the wait and exits at once. A spawn failure is reported the same way instead of surfacing as an unhandled `error` event. The exit code follows the 128 + signal convention (130/143/129) so `make` reports the interrupt.
  - Electron is spawned in its own process group on POSIX and terminated as a whole tree (`SIGTERM`/`SIGKILL` to the group, `taskkill /T` and `taskkill /T /F` on Windows), so the renderer/GPU/utility children no longer survive as headless background processes. `SIGHUP` (a closed terminal window) is handled like the other interrupts.

- **Desktop dev runner explains a missing display instead of showing a white window**
  - On a Linux host without a usable display (an SSH session, a stopped X server, X11 forwarding that never connected), Chromium aborts during platform initialization and dies on SIGSEGV. Because the window is frameless with a white background, the only symptom was a blank white window followed by a crash line, after waiting through a full build. `npm run dev` now checks for a display server first and exits within a second with an actionable explanation, without building anything, and recognises the same failure from Chromium's own stderr when `DISPLAY` is set but cannot be connected to — a case no environment check can predict. Chromium's original diagnostics are still printed unchanged, and the message lists the ways forward: a real desktop session, `ssh -X`, a virtual display (`Xvfb`, optionally under VNC/x11vnc), or the TUI / `mothx serve` Web UI for terminal-only work on a headless host.

- **Skill references can no longer escape the skill directory**
  - Reference paths parsed from SKILL.md content (`### Label (path) [已加载]` headers or Markdown links) were joined onto the skill directory without a containment check, so a third-party or skillhub-installed skill could auto-load arbitrary `.md`/`.txt` files from outside the skill directory (for example `../../../…`) into the system prompt. Parsed references now go through the same containment check as on-demand `skill_ref` loading; absolute paths and escaping paths are rejected.

- **File-tool path resolution now enforces a symlink fence**
  - `read`/`write`/`edit`/`insert`/`grep`/`find`/`ls` validated workspace containment lexically only, so a symlink inside the workspace pointing outside the session roots passed the check and let the unsandboxed host process read or write beyond the fence. `ResolvePath` now canonicalizes symlinks for both the target path and the session roots (including the not-yet-existing tail of new files) and re-checks containment on the canonical paths.

- **In-stream SSE error events now go through the provider retry loop**
  - A provider stream that emits an in-band error event/chunk mid-stream (Anthropic `event: error` such as `overloaded_error`, Google `error` chunks such as `UNAVAILABLE`/`RESOURCE_EXHAUSTED`, OpenAI-compatible `{"error":…}` chunks) previously terminated the run immediately — OpenAI chat streams even silently ignored error chunks and reported the truncated stream as a normal completion. These errors are now returned to the caller's retry classification: they are retried with bounded backoff while no visible output has been produced, and surface as a regular stream error otherwise. `IsRetryable` additionally matches `unavailable`, `resource_exhausted`, and `internal error` substrings.

- **Queued TUI prompts no longer fail with "lease is held by another process"**
  - When a run reached its terminal state and the fenced terminal-persistence write needed a retry, the Runtime kept the execution lease (by design) while it retried in the background; a TUI prompt queued behind that run immediately tried its admission and was rejected with `session runtime lease is held by another process` — a misleading cross-process error for a same-process drain window, and the queued input was dropped.
  - Shared execution admission now distinguishes draining from contention: a busy lease still held by the current process for an execution that already selected its terminal state makes queued successors (admission and session mutation) wait for the Runtime-owned release, so the session stays in this process and the queued input runs. A genuinely active same-process execution or another process's lease still fails fast for callers that did not opt into waiting.

- **Desktop cancel and decision state now converges on the canonical Runtime terminal state**
  - After cancelling a task, Desktop tracks a live `cancelling` run status that keeps blocking submission until the Runtime publishes a canonical terminal state; a late `running` pulse, a resolved decision, or a prompt response no longer reopens the session as submittable.
  - Background reverse approval/question requests are retained per session until the session is opened, materialized once on open (deduplicated against ACP replay by request ID, cleared on terminal state), so approvals from background tasks are no longer lost; background available-commands updates are ignored.
  - `session/load` is guarded against a delayed load overwriting the active session's config, mode, and transcript. ACP child spawn/restart is fenced: stale error/exit/stdout/stderr events from a replaced child cannot touch the new child's state, and an explicit start/restart clears any pending automatic restart timer.
  - A non-empty home background image path can only be set through the privileged native chooser — the generic renderer store channel may only clear it — and the previous blob object URL is revoked when the background image changes.
  - The default new-task directory moves from `~/projects` to `~/MothX`.

- **A cancelled ACP prompt queued behind session/load no longer starts after the load completes**
  - When `session/cancel` arrived while a prompt was still queued behind `session/load` (its admission context registered but the runtime not yet installed in the session table), the cancel was rejected as an unknown session and the prompt started as soon as the load completed. Cancellation now acts on the in-flight admission context first and answers successfully, so the cancelled prompt never starts.
  - Binding a run to its execution lease (Bind) now treats lease expiry as an advisory recovery boundary: it keeps the same owner/epoch/token CAS as Renew and no longer requires `expires_at` to be in the future. A live owner that missed heartbeats while SQLite was briefly unavailable can no longer be turned into a false ownership loss by a delayed admission; ownership is still decided only by a fenced epoch takeover.

- **The Desktop macOS titlebar no longer slides under the traffic lights**
  - The darwin titlebar offset rule lived in `@layer components`, so Tailwind's `pl-3` utility (utilities layer) overrode it and the logo/version badge slid under the native traffic lights. The offset rule moved into the utilities layer, and the test now asserts the rule's layer to catch regressions.

- **Windows bundled busybox assets switch to startvibecoding/agentbusybox**
  - The busybox executables embedded for Windows replace the rmyorston/busybox-w32 assets with startvibecoding/agentbusybox release builds (`busybox-windows-x86.exe`/`busybox-windows-x86_64.exe`); embedded asset names, arch mapping, provenance README, and tests are updated together. The binaries are vendored assets and are not hand-edited.

## v1.3.102

### 💥 Breaking Changes

- **Repository Moved to the `oschina` Organization**
  - The project moved from `github.com/startvibecoding/mothx` to `github.com/oschina/mothx`. Go importers must update the module path and their imports (`github.com/oschina/mothx/...`); `go install github.com/oschina/mothx/cmd/mothx@latest` replaces the previous install path.
  - Documentation, install snippets, the container image (`ghcr.io/oschina/mothx`), badges, the Gitee mirror (`gitee.com/oschina/mothx`), and installer metadata now point at the new organization. The `mothx`/`vibecoding` commands and the npm/PyPI package names are unchanged, so existing installs keep working.

### ✨ New Features

- **Native Audio/Video Input for Multimodal Models**
  - Models that declare `audio`/`video` input (for example `qwen3.8-omni-flash`) now receive attached audio and video files as native provider media content — OpenAI-compatible `input_audio`/`video_url` for chat (and `input_audio`/`input_video` for Responses), `inlineData` for Gemini — instead of workspace paths only. TUI, CLI, WebUI/API, ACP, and WeChat/Feishu share the same Runtime intake and conversion path; only transport decoding differs per adapter.
  - Audio/video intake is normalized in the Runtime (generic file uploads carrying `audio/*` or `video/*` payloads become media inputs), validated against their declared kind, and inlined up to a 7MB per-file limit; larger recordings stay workspace files with an explicit manifest note. Models without audio/video support keep the path-only manifest, and a mid-session switch to a text-only model replaces unsupported media blocks with a visible placeholder instead of failing the request.
  - The Serve chat-completions API accepts `input_audio` (raw base64 or data URL, with `format`) and `video_url` (data URL) content parts; remote media URLs are rejected and never fetched. Assistant messages remain text-only; audio output is not part of this change.

- **Serve: Placeholder API Token Warnings**
  - `mothx serve init-config` ships a well-known template token, which is equivalent to publishing the API key once auth is enabled — and nothing said so. The token is now a single named constant (`serve.PlaceholderAuthToken`) with explicit detection (`IsPlaceholderAuthToken`/`UsesPlaceholderAuthToken`), and a replacement warning is printed wherever the template is created (`mothx serve init-config` and the `--init-serve` CLI path) and again on `mothx serve` startup while `api.auth.enabled` is true and the token is still in place.
  - The startup check only fires for an enabled auth block, so the default template (auth disabled, loopback only) stays quiet and a replaced token is never flagged. `serve init-config` now writes through the command's own stderr, so the warning travels with the command output.

- **Members Wait for Their Lead on Interactive Surfaces**
  - A session that can spawn members but is not bound to an expert team now keeps its run open for still-running members on interactive surfaces (TUI, Web UI, ACP), so a member's completion or question is handled within the same run instead of waiting for the next lead run. Headless and asynchronous sources (CLI, cron, WeChat/Feishu) still end the turn normally and deliver member notifications at their next iteration or next run; a bound expert team always waits.

- **Bound Teams Keep the Full Sub-Agent Tool Set**
  - A bound expert team always exposes the complete canonical sub-agent tool set (`subagent_spawn`, `subagent_status`, `subagent_send`, `subagent_wait`, `subagent_answer`, `subagent_destroy`). Per-tool toggles that disable individual sub-agent tools apply only to non-team multi-agent sessions; the team capability is authoritative and never drops tools.

- **New Gitee/Moark Model: `auto`**
  - Added `auto` to the `gitee` and `moark` providers: an auto-routing model with a 1M context window, reasoning support, and text+image input; no default max_tokens is sent.

- **New Gitee/Moark Model: `deepseek-v4.1-flash`**
  - Added `deepseek-v4.1-flash` to the `gitee` and `moark` providers with a 1M context window and text+image input; no default max_tokens is sent.

- **New Xiaomi MiMo Models: `mimo-v2.6-pro` and `mimo-v2.6-flash`**
  - Added `mimo-v2.6-pro` and `mimo-v2.6-flash` to the `xiaomi` provider and all three MiMo token-plan channels (`xiaomi-token-plan-ams`, `xiaomi-token-plan-cn`, `xiaomi-token-plan-sgp`). Both declare a 1M-token context window, a 128K-token maximum output, reasoning support, and multimodal (`text,image`) input.

- **New Gitee/Moark Model: `qwen3.8-omni-flash`**
  - Added `qwen3.8-omni-flash` to the `gitee` and `moark` providers with a 1M context window, a 128K max output, and multimodal input (`text,image,audio,video`).

- **New Volcengine Model: `deepseek-v4.1-flash`**
  - Added `deepseek-v4.1-flash` to all three Volcengine providers — `volcengine`, `volcengine-agentplan`, and `volcengine-codingplan` — with a 1M context window, reasoning support, and text+image input. The standard channel sends 262K max_tokens; the two plan channels send 100K.

- **Gitee/Moark Model Order Leads With Flagships**
  - The `gitee` and `moark` built-in model lists now lead with the flagship models (`deepseek-v4.1-flash`, `qwen3.8-flash`, `glm-5.3-flash`, `qwen3.8-max-0902`, `glm-5.3`, `kimi-k3`, `minimax-m3`), followed by the remaining models ordered by context window (then max output) descending. Because the preset order is also the fallback when no default model is configured, an unconfigured `gitee`/`moark` session now defaults to `deepseek-v4.1-flash` instead of `auto`.

- **Xiaomi MiMo Channels Now Ship V2.6 Only**
  - The `xiaomi` provider and the three MiMo token-plan channels (`xiaomi-token-plan-ams`, `xiaomi-token-plan-cn`, `xiaomi-token-plan-sgp`) now list only `mimo-v2.6-flash` and `mimo-v2.6-pro`, with `mimo-v2.6-flash` first. The `mimo-v2.5`, `mimo-v2.5-pro`, and `mimo-v2.5-pro-ultraspeed` entries were removed, so an unconfigured Xiaomi session defaults to `mimo-v2.6-flash`.

- **New Provider Channel: B.AI (`bai`)**
  - Added a built-in `bai` provider preset for the OpenAI-compatible B.AI aggregator at `https://api.b.ai/v1` (API key `${BAI_API_KEY}`) with automatic base-URL vendor detection. The model catalog mirrors the live `https://api.b.ai/v1/models` listing — 49 chat models across OpenAI, Claude, Gemini, DeepSeek, Kimi, GLM, Qwen, MiniMax, Hunyuan, and MiMo families (the image-generation-only `gpt-image-2` is excluded) — with capability fields (context window, max output, input modalities) filled from known model specs.

- **New Agnes AI Providers (International + China)**
  - Added `agnes` (`https://apihub.agnes-ai.com/v1`, `${AGNES_API_KEY}`) and `agnes-cn` (`https://api.agnes-ai.cn/v1`, `${AGNES_CN_API_KEY}`) through a new OpenAI-compatible `agnes` vendor adapter. Both expose `agnes-2.5-flash` (200K context), `agnes-2.5-pro` (256K context), and `agnes-3.0-flash` (512K context, 65535 max output tokens).
  - Every model is declared reasoning-capable and multimodal (`text,image`). `agnes-2.5-flash` and `agnes-2.5-pro` send no default `max_tokens` of their own, so the provider default applies; `agnes-3.0-flash` caps output at 65535 tokens.

- **Cross-Process Notice When a Database Is Rebuilt**
  - A process that backs up and rebuilds a database after a schema migration failure now announces it over the existing advisory UDP bus (`database_rebuilt`). Every other mothx process sharing that session directory retires its cached connection — otherwise it would keep reading and writing the replaced file through its open handle — logs the recovery, and shows the notice to the user in the TUI. The notice carries only the replaced file path; the reason and the backup stay with the recovering process.
  - The bus stays host-only: a directed broadcast on the loopback /8 network that only accepts loopback sources, so it reaches this host's other mothx processes and never leaves the machine.

- **Model-Visible, Renewably Bounded Iteration Budget**
  - The agent loop's `MaxIterations` was a hidden hard counter: the budget-pressure event was rendered by adapters but never reached the model, and nothing inside a run could raise the limit, so a long task that was genuinely progressing still ended as `incomplete` at exactly 200 turns, with no chance for the model to converge or explain.
  - The budget is now injected into the run context as a transient, tail-appended system message when the remaining turns cross the pressure threshold, so the model sees the countdown. The notice is never persisted to the transcript and cache markers skip it, so it costs no prompt-cache prefix. A Runtime-clamped `extend_budget` tool then lets the model request more turns with a concrete reason, and the Runtime decides the grant.
  - `IterationBudgetPolicy` (soft/hard limit, renew factor, max renewals, minimum interval, 16-hour wall clock) is normalized in the shared Runtime and wired only for a session's conversational lead: transient builds, auxiliary roles, sub-agents, and expert-team members keep their capability ceiling and never receive the tool. Every exit path still emits exactly one terminal event, and the channel run-watchdog and durable background-polling defaults are raised to 57600s to match the wall-clock budget.

- **`mothx pure` Archives the Sessions Database and Starts Fresh**
  - Starting over previously meant deleting `sessions.db` by hand, which is both destructive and easy to get wrong: a leftover `-wal` or `-shm` sidecar can be picked up by the next database. The new `mothx pure` subcommand moves the shared `sessions.db` and its sidecars aside and creates a fresh, migrated database in its place. Nothing is deleted: each moved file is renamed to `sessions.db.pure-<timestamp>.bak` beside the new database (sidecars keep their suffix), so its sessions stay recoverable. `--session-dir` targets a specific directory; the default is the configured session directory.
  - Sidecars whose database is already gone - from an interrupted reset or a hand-deleted file - are archived the same way, so the fresh database never inherits a stale write-ahead log and its startup does not depend on how SQLite chooses to treat the leftover.
  - The command refuses to reset while another process holds an active session run in that directory, naming the session, the owning pid, and the run; `--force` overrides the refusal. A database this process cannot read is an unknown ownership state, not proof that no one is writing, so it also refuses without `--force`.
  - `pure` now also states what it left in place, and the reason differs per directory: `channels/` holds separate session roots with their own `sessions.db`, each `knowledge-bases/<id>.db` is that knowledge base's own authoritative store, and only `artifacts/` content becomes unreachable once its rows are archived. Only the last is reclaimable, so it is listed with its size while the others are reported as data the reset must not treat as garbage.
  - When the fresh database cannot be created after the previous files were moved, the error names the archive paths, so a failed reset no longer reads like lost data.

- **Unreferenced Attachment Storage Is Reclaimed**
  - Attachment bytes were only ever removed through the row-driven expiry path, so storage left behind by a deleted session, by an intake whose row write failed after its content was committed, or by an archived database stayed unreachable and occupied disk forever. The Runtime now also reconciles its private store from the directory side - on the attachment intake path (at most once an hour per process) and once a day through a Runtime-owned cron maintenance job (`mothx-maintenance:artifact-storage`, which is deliberately absent from user cron listings because it is host housekeeping rather than an authored automation) - and removes only directories that no row references **and** that were last written before the attachment retention window plus a 24-hour grace period, which is what keeps reclamation from destroying anything a restored archive could still serve. It fails closed when the sessions database cannot be read, never follows symbolic links, and only considers directories shaped like its own generated identifiers, so unrelated data can never be interpreted as attachment storage. `mothx pure --prune-unreferenced` runs the same pass on demand and reports what it reclaimed and what it kept as too young; `channels/` and `knowledge-bases/` are outside its scope.
  - The new optional `maintenance` section of `settings.json` controls it: `reclaimAttachmentStorage` (default `true`, so existing files keep the new behavior) and `storageReconcileSchedule` (default `@daily`, validated by the scheduler, falling back to the default with a log line when unparseable). Disabling removes the scheduled job at the next scheduler start and makes a stale job row refuse to delete anything; changing the cadence keeps the job's run counters and status.

### 🐛 Bug Fixes

- **Runtime Lease Reclamation Requires a Live Reference Check**
  - A same-process reclamation could take a lease away from a session that still held a live execution reference merely because the `owner_instance_id` matched, which could fence away an execution that was still running. Reclamation now proves that no live execution reference remains (`hasLiveRuntimeLease`) before it may reclaim, so a retained reference is never displaced.

- **Knowledge-Base Snapshots Publish Only Against the Configuration They Indexed**
  - A knowledge base could be reconfigured while an indexer was running, letting a graph built from the old configuration become the active snapshot. The knowledge database schema now carries a `config_revision`; base updates bump it and snapshot activation compares the revision the indexer loaded (`BaseConfigRevision`), so a stale indexer fails with `ErrKnowledgeBaseConfigurationChanged` instead of publishing a graph that no longer matches the base.

- **Fork and Project Metadata Are Written Atomically**
  - A fork's idempotency fingerprint now includes a non-nil expert override, so re-forking with a different expert is no longer deduplicated into the first request, and the fork transaction helpers propagate the caller's context. Project session metadata is upserted in one transaction guarded by reference `EXISTS` checks with `DeleteWithMetadata` realizing `ON DELETE SET NULL`, and session binding/cwd changes hold the write lock across the database operation instead of rolling back in memory.

- **Provider Stream Timeouts Recover Consistently Across Runs**
  - A caller deadline, including one applied around an ESM role, could be surfaced as a provider response timeout and misleadingly claim that it had retried zero times. Caller cancellation and deadlines now remain cancelled runs, never provider transport failures.
  - ESM worker, critic, and audit roles no longer impose a 30-minute deadline: the long-task objective continues until it finishes or is explicitly cancelled. The restricted recovery observer remains bounded.
  - When a provider stream genuinely stalls, Agent Core now retries with exponential backoff until cancellation. After partial text or reasoning it persists the safe partial response and uses a continuation instruction; retries do not consume the Agent iteration budget. This shared recovery path applies to ordinary, ESM, and other adapter runs without re-running emitted tool calls.

- **ESM Continues Long Objectives Instead of Tripping Internal Circuit Breakers**
  - Worker, critic, and audit roles now use the Agent Core's explicit unbounded-iteration policy. A role that ends `incomplete` is marked incomplete and recorded as recoverable work, never projected as success.
  - Recovery and rejected-completion counts remain visible for diagnosis, but neither count pauses an active ESM objective. A rejected completion means remaining work, so the next continuation resumes from persisted state.

- **Session Deletion Is Fenced by the Runtime Mutation Lease**
  - Deleting a session (TUI `/sessions`, ACP `session/delete`, Serve `/clear` and session deletion, and the CLI) removed its rows and handle without checking whether another process still owned it for execution, so a concurrent run could lose its session underneath it. Deletion now takes the shared Runtime mutation lease for that session and revalidates the fenced `owner`/`epoch`/`token` identity inside the deletion transaction; a multi-session cascade reuses the lease group it already holds instead of reacquiring a process-local lock per child.
  - The lease preflight used by `mothx pure` now opens the sessions database read-only, with no migrations, integrity repair, or WAL setup, so a safety check never modifies the database it is deciding whether to archive.

- **Unadvertised Tool Calls Are Rejected Before Execution**
  - A provider response is untrusted input: the agent ran any tool call the provider emitted even when the effective mode had not advertised it, so a hallucinated or injected call could still reach approval, durable claims, and the registry. Execution now checks the Run's frozen registration snapshot first and returns a tool error for a call that is not registered for that run, leaving Registry changes to a subsequent Agent build.

- **Session Identity Is Committed Only After Preparation Succeeds**
  - `BindSession` published the new session identity before loading the session's expert binding and context resources, so a load failure left the Runtime attached to a half-initialized session while the caller believed the bind had failed. The session-dependent resources are now resolved first and the identity is published only once they succeed, and the TUI's `activateSession` commits `session`/`cwd` only after decision recovery and Runtime binding both succeed, so a failed switch no longer leaves the adapter and the Runtime on different sessions.
  - Binding now rebuilds the Runtime-owned attachment and input services for the session being bound. A long-lived Runtime (the TUI reuses one across `/sessions`, and the CLI reuses one for `--shared-runtime` runs) therefore no longer keeps writing new uploads into the first session's attachment directory after a session switch.
  - Serve's `/clear` created a fresh session manager but left the session's Runtime bound to the deleted one, so the next prompt executed against a session that no longer existed. Clearing now rebinds the Runtime to the new manager before the session is reused.

- **SQLite: A Stale Secondary Index Is Repaired Instead of Blocking Startup**
  - An interrupted write could leave SQLite reporting `wrong # of entries in index` from `PRAGMA quick_check` even though every table page was intact, and the integrity check failed startup with no way forward. Index contents are derived from table rows, so this precise case is now repaired with `REINDEX` and re-verified before continuing; any other integrity failure still aborts startup, since it may affect canonical data.
  - A repair that cannot take the writer lock is reported as contention - another process still holds the database, so the index was not rebuilt - instead of reading like a failed repair of a corrupted file. It retries within the same busy budget every managed connection already carries, and the untouched database is repaired successfully once that lock is released.
  - A completed repair is now reported exactly once (a startup notice for the CLI and TUI, a log line for serve, ACP, and channels), because a database that needed one has already survived an interrupted write worth knowing about.

- **Session Runtime Leases Now Survive Transient Database Stalls**
  - Long runs could be interrupted by `session runtime lease was lost` even when no other process held the session. The per-directory heartbeat scheduler stopped whenever a tick observed an empty directory, even if a lease admitted moments earlier was still live: it left a registered-but-stopped entry in the scheduler registry that no later acquire could replace, so the lease was never renewed again and a later execution-path write found it expired. This was introduced when the per-lease heartbeats were coalesced into one scheduler per session directory.
  - The scheduler now exits only after it has actually unregistered itself for an idle directory, and a renewal that merely times out (a busy or unreachable session database) is retried on the next heartbeat tick instead of being reported as ownership loss. Ownership is decided by the fenced `owner`/`epoch`/`token` CAS, not by wall-clock expiry: taking over bumps the epoch, so a row that expired while still carrying our identity remains ours. Only a genuine fenced takeover or a released lease marks it lost. The heartbeat retry budget is derived from the shared `busy_timeout` (`db.BusyTimeout`) so a single tick can absorb a full contended begin, and lease loss is now logged with its reason.

- **Channel Sub-Agent Terminal Events Reach Observers After the Parent Run Ends**
  - A child agent spawned by a channel session can outlive its parent's event stream (for example when it is cancelled as the run ends). The dispatcher dropped the root-agent → session mapping as soon as the parent run finished, because it checked the dispatcher-wide manager instead of the session-scoped manager that actually owns the children. The late terminal event could then no longer be routed, so observers stayed on "running" forever and a completed or failed member was never reported. The mapping now survives while the root is still running or any child is still live, and is released once the root has finished and its last child reaches a terminal state.

- **Web UI: Knowledge Base Scans Keep Their Status Across Reloads**
  - Starting a scan from the Web UI knowledge page blocked the HTTP request until the entire index finished and recorded nothing about the in-flight job, so the base read as merely "not indexed" and reloading the page lost the scanning state entirely.
  - The serve handler now admits the scan as a background Runtime index job through the process-wide cached service and returns a running-job projection immediately, and list/get expose the live `indexing` progress (phase, files done/total) using the same projection ACP already publishes. The knowledge view renders the current phase and polls while a scan is running, so a reload resumes the status instead of dropping it.
  - The cached serve service now refreshes its settings snapshot when settings.json changes, so a later scan uses the updated Indexer provider/model without losing the in-flight background job registry.

- **Content-Inspected Images No Longer Kill the Session**
  - A provider content-policy refusal — for example DashScope/Qwen's `InternalError.Algo.DataInspectionFailed: Input image data may contain inappropriate content` — arrives as an HTTP 400, but every 4xx was treated as retryable. The same rejected image was re-sent through the provider's backoff retries plus the agent's stream-failure retries (minutes of "Retrying…"), and because a refusal is permanent the run finally failed; worse, the offending image stayed in the persisted history and was replayed on every later turn, so nothing could continue. Only starting a brand-new session recovered — not even `/clear`, which reloads the same history.
  - `provider.IsContentRejectionError` now classifies this narrow family (data inspection, content policy/moderation/filter, "inappropriate content") and `IsRetryable` returns false for it, so the failure surfaces immediately instead of burning the retry budget. Agent Core then recovers in place: it strips the refused images — first from the current turn, then, if the refusal persists, from the whole conversation — replacing each with a model-visible note that explains the provider's content filter blocked the image and that the pixels are unavailable, and records an append-only `content_override` session entry so replay (same process or after reload) never re-sends it. The run retries without the image and the session keeps working; a turn that already streamed output is healed but not re-run, so no output is duplicated.

- **Serve: Config Saves No Longer Fail with "Access is denied" on Windows**
  - On Windows (including portable setups running from exFAT drives), enabling the WeChat/Feishu channel from the Web UI or saving any `serve.json` change failed with `sync config directory: Access is denied`. The atomic config writer fsynced the parent directory after the rename — a POSIX durability idiom — but `FlushFileBuffers` on a read-only directory handle always returns `ERROR_ACCESS_DENIED` on Windows, on every filesystem including exFAT. Because the failure happened after the file had already been swapped into place, the API reported an error while the new config was never applied to the runtime.
  - The post-rename directory flush is now skipped on Windows (matching etcd/bolt practice); the config file itself is still fsynced before the rename, so durability is preserved and Unix behavior is unchanged.

- **MCP: Image Tool Results Reach the Model Instead of a Placeholder**
  - An MCP tool that returned image content reached the model as the literal string `[image content: image/png]`. The base64 payload was already present in the MCP response, but the client decoded every content block into text only, and the tool returned a text-only result, so a screenshot-style MCP server could report coordinates while the model never saw the picture. `resources/read` binary resources were worse: the `blob` field had no matching struct field, so the payload was dropped during decode and not even the placeholder appeared.
  - `tools/call` and `resources/read` now project image blocks into `tools.ToolResult.Contents` as real provider image content, reusing the same provider-aware preprocessing as the `read` and `browser` screenshot tools, and decode `blob`/`uri` resource fields. Results without images keep the historical text-only shape, so existing text MCP tools are unchanged. Malformed, oversized, or excess images (capped at 4 per result, matching the ACP projection limit) degrade to a text note instead of failing the call. The image capability gate in Agent Core still decides whether a non-vision model receives images at all.

- **SQLite: Transient Busy Transaction Begins Are Retried**
  - Several processes opening one session directory race onto the single writer lock. The DSN begins non-read-only transactions with `BEGIN IMMEDIATE`, so a begin can outlast the connection's `busy_timeout` while other processes keep committing under `synchronous(FULL)`, and a healthy database failed with `database is locked (5)`.
  - The retry policy now lives in `internal/db` next to the DSN ownership: `BeginTx` (Bun), `BeginSQLTx` (raw `*sql.DB`), and `RunInTx` retry only `SQLITE_BUSY`/`SQLITE_LOCKED` inside a bounded budget (90 s) with exponential backoff (200 ms up to a 2 s cap); non-transient errors are returned unchanged and a caller's context deadline still wins.
  - DAO `Begin`/`BeginTx`/`RunInTx` (including the bindings helpers), `internal/db.Write`, and the session schema initialization/migration boundary all use it, so concurrent startup and ordinary writes no longer turn a transient writer conflict into a hard failure.

- **Workflow: Runaway DSL Scripts Are Bounded by a Wall-Clock Budget**
  - A workflow source such as `while (true) {}` could pin the process forever whenever its caller passed a context without a deadline. Source evaluation — which only builds the node graph, since worker agents run natively afterwards — now runs under two bounds: the caller's context and a wall-clock budget, whichever fires first interrupts the VM.
  - The budgets are 30 s for a workflow run and 5 s for the interactive `workflow_lint` authoring check, which must fail fast; a timeout surfaces as the sentinel `ErrJSEvaluationTimeout` (the lint result carries a stable, readable error), while a caller cancellation keeps returning its context error. `Runner.EvalTimeout` lets callers tighten the budget, and the zero value keeps the documented defaults.

- **Cancelled or Expired Decisions No Longer Block Forking**
  - A session whose only decision had actually been cancelled or timed out was still treated as having a pending decision, so forking it was rejected as `source session is active`. Every decision-ledger reader now shares one vocabulary, so cancelled and timed-out decisions (and the legacy channel request name) clear correctly and the fork proceeds. The durable decision event name and its `{"decision": …}` envelope also gained a single owner each, so cross-entry decision recovery reads the same records regardless of which surface wrote them.

- **Mid-Stream Network Failures Retry Automatically Instead of Ending the Reply**
  - A provider stream that died with a transient transport error (`connection reset by peer`, unexpected EOF, gateway 5xx, ...) after text or thinking had already been streamed failed the whole run with `stream read error: ...`: provider-level retries only cover streams that break before any visible output, and the agent-level retry only covered idle-stream timeouts.
  - The agent loop now performs a bounded continuation retry (up to 2 attempts) for such transient errors. Already-streamed partial output is persisted into history and a continuation instruction quoting the exact suffix is injected, so the model resumes from the interruption point instead of duplicating what the user already saw; with no visible output yet, the turn simply re-runs. Turns with an already-emitted tool call, context overflow (dedicated compaction recovery), and idle-stream timeouts (dedicated timeout retry) keep their existing behavior, and Responses remote-state turns keep their existing failover path.

- **Desktop: The Skill Marketplace Now Defaults to SkillHub.cn Instead of ClawHub**
  - The Desktop skills view selected the first entry of the ACP market list, which is sorted alphabetically, so `clawhub.ai` beat `skillhub.cn` and the catalog defaulted to ClawHub even when the canonical `skillHub.defaultMarket` setting (product default SkillHub.cn) said otherwise. The default market is canonical configuration state, not something an adapter should guess from list ordering.
  - `mothx/manage/skillhub/markets` now additionally projects the settings-resolved `defaultMarket` (falling back to the product default `skillhub.cn` when blank), and the Desktop catalog bootstrap resolves user preference → ACP-projected default market → first market. The categories/search/detail/install fallbacks use the same resolver, so an explicitly blank configured value no longer fails with `unsupported skill market`.

- **Database Migration Failure Backs Up and Rebuilds Instead of Blocking Startup**
  - A `sessions.db` whose schema the current build cannot upgrade — an unappliable migration or a table missing required columns — failed every command with `database schema is incompatible`, leaving the user no way forward but deleting the database by hand. `internal/db` now recovers once per database: it snapshots the unrecoverable database next to the original (`sessions.db.migration-failed-<timestamp>.bak`, written with SQLite `VACUUM INTO` and falling back to a checkpoint plus raw file copies when VACUUM itself fails), deletes the old file set including `-wal`/`-shm`/`-journal`, and initializes a fresh empty database in its place.
  - The recovery is reported, not silent: `internal/db` logs it and the CLI/TUI print a "Database migration error" startup notice naming the backup file, which still holds the previous sessions. Only a schema owner (`internal/session`) can mark a failure as rebuildable, and writer contention, a cancelled migration, or a read-only file leave the database untouched with the reason appended to the error, so a healthy database under external pressure is never replaced.

- **Malformed Streamed Tool-Call Arguments Are Repaired, Never Guessed**
  - A provider can stream a tool call whose arguments are empty or not JSON, and Go 1.27's JSON v2 encoder validates `json.RawMessage` (`jsontext.Value`), so a non-nil empty value failed the whole entry at the session and replay boundaries with `unexpected end of JSON input`. `provider.NormalizeToolCallArguments`/`NormalizeMessage` now repair such a call into the safe empty object `{}` while preserving the original payload in `InvalidArguments` for diagnostics, and every persistence and replay path normalizes before storing — the Agent loop's user and message inputs, `AppendMessage`/`AppendMessages`/`AppendContentOverride`/clone, run user/assistant entries, and durable turn/message writes.
  - A malformed call is no longer replayed as a guessed side effect: the Agent records it as a failed tool result and injects a transient recovery notice so the next provider request reconstructs valid JSON arguments instead of assuming any side effect occurred. `marshalSessionEntry` retries a failed marshal after the repair as a last line of defense.

### 🔧 Improvements

- **Unified Provider/Model Catalog in `docs/provider-model-list.md`**
  - `docs/provider-model-list.md` is now the single provider/model reference: the former OpenRouter-snapshot `docs/models.md` was removed and merged into the built-in catalog. It is generated from `internal/config/settings.go` by `docs/scripts/generate-models.py` (`make docs-models`) and covers every built-in provider (API type, vendor, thinking format, base URL, API key env) plus per-model context window, max output, reasoning, input modalities, and pricing, alongside the Quick Reference and configuration-field guides.

- **Model Presets Seed New Models Consistently**
  - `config.PresetModelConfig` is now the single source of draft defaults for a model ID: the current provider's configuration wins, then an exact match elsewhere in the built-in catalog, then safe generic defaults (256K context, reasoning on, text input). Model discovery, the provider factory, the TUI auth settings, the WebUI provider editor, the Serve model catalog, and the ACP provider catalog all seed a newly entered model the same way, and the generic defaults are projected to clients through `modelDefaults` so a client editor starts from the same values.

- **Tool Registration Reconciled Through the Shared Runtime**
  - Installing, removing, and re-pointing the manager-backed tool groups (sub-agent tools, `delegate_subagent`, workflow tools) is now owned by `agentruntime.SynchronizeToolGroups`: TUI, CLI/WebUI (serve), channels, and ACP only pass policy and the current AgentManager handle. Manager swaps re-install the groups so tool instances always reference the current manager, per-tool switches survive re-registration, and a bound expert team keeps forcing the full canonical sub-agent toolset.
  - Registry assembly has one implementation: `agentruntime.BuildRegistry` now owns the plan/skill_ref/browser/image_generation/question tool policy, `Builder.Build` routes through it, and resource refresh reconciles the image-generation settings gate. ACP sessions therefore receive the `image_generation` tool when the setting is enabled (previously only TUI/WebUI/serve sessions had it).
  - Canonical tool names stop being hand-copied: `workflow.ToolNames()`/`workflow.RemoveTools` and one shared built-in factory list replace the duplicated registration/removal lists. A new `internal/architecture` guard rejects direct `tools.NewRegistry`/`NewRegistryWithConfig` calls outside the construction owners and one documented TUI `/btw` bridge.
  - `extend_budget` joins `plan` as a local-only tool: its calls no longer consume durable tool-execution records, matching their no-side-effect semantics. Content-block cloning now covers `FileContent` alongside image/audio/video everywhere.

- **SQLite: Three-Phase Write-Pressure Reduction for the Session Database**
  - The connection durability policy moves from `synchronous(FULL)` to the WAL-recommended `synchronous(NORMAL)`: a commit no longer fsyncs while holding the single writer lock (the fsync moves to checkpoint time), so writer-lock occupancy across processes sharing one session directory shrinks from fsync scale to page-cache scale, largely eliminating the recorded "another process keeps committing until begin exceeds busy_timeout and reports database is locked" scenario. Process crashes still lose nothing; an OS crash or power loss can roll back the seconds of commits since the last checkpoint (the database stays consistent, and a missing run terminal state converges through the existing lease-expiry → orphan → bounded-recovery path). `MOTHX_SQLITE_SYNCHRONOUS=FULL` restores the legacy durability per process, and mixed old/new processes sharing one database file is safe.
  - Tool results now persist in batches: the session domain gained `AppendMessages`, writing one agent iteration's tool results as a parent-chained single transaction (capped at 64 entries per transaction, chunked above that) with the lease fence and the leaf-conflict check still inside the write transaction; tool-heavy rounds drop from N+3 write transactions to about 3. The assistant message still persists before tool side effects, and a failed batch still fails the run with `session_save`.
  - Lease heartbeats are coalesced: instead of one goroutine committing a renewal transaction per active lease every 3 seconds, a single scheduler per session directory renews all of this process's leases for that database in one transaction (the per-lease owner/epoch/token CAS fence is unchanged, so a displaced or released lease still only loses itself); steady-state heartbeat writes drop from N transactions/3s to 1 transaction/3s/process. TTL, heartbeat interval, retry budget, and the 30-second bounded-recovery guarantee are untouched, and the scheduler retires after the last lease is released.
  - `internal/db` gained process-wide busy-retry and transaction-begin wait metrics (`BusyRetryStats`/`BeginWaitStats`), published through expvar as `mothx_sqlite` and readable on the `--debug` pprof server's `/debug/vars`, making cross-process writer contention observable.
  - Full plan, multi-process reasoning, and load-test matrix: `docs/proposal/sqlite-write-pressure-reduction-proposal.md`.

### ✅ Tests

- Database: `internal/db` pins the begin-retry policy — only SQLITE_BUSY/SQLITE_LOCKED are retried, other driver errors and an expiring context are surfaced unchanged, driver codes are classified through the error's own `Code()` method, and `RunInTx` keeps commit/rollback semantics.
- Workflow: a runaway script is interrupted by a 50 ms budget (previously that test hung), a successful evaluation behaves exactly as before, and the lint path reports an invalid result with the timeout message.
- Serve: the generated template keeps the same constant the detection uses, a whitespace-padded placeholder is still recognized while a real or empty token is not, and the `serve init-config` output must contain the warning.
- Agent loop: ten real `bash echo` calls run through one parallel batch (the rendezvous only closes once all ten workers are live), and ordered-start coverage pins the launch semantics — starts in the model's declared order, an in-flight call unaffected by an earlier approval wait, queued calls released when an earlier call fails, and the same ordered handle for background tool calls.
- Runtime: the cross-process takeover test now retries the expire-then-takeover pair inside a bounded budget and gives helper startup a load-tolerant window, so a loaded machine fails setup with a clear diagnosis instead of failing the invariant under test.
- Decision ledger: round-trip and replay coverage for the shared event name, envelope, and loaders; the legacy channel event name still decodes; and a cancelled decision no longer blocks a fork.
- Member wait: an interactive (TUI) non-team lead holds its run open for a running member, while a headless (CLI) one ends normally.
- Architecture: a guard rejects new use of the legacy session run/lease APIs or a low-level `agent.New` in adapter test files, with a documented allowlist for the remaining fixtures.
- `systeminit`: the shared `/systeminit` prompt is pinned — interactive-only question guidance, trimmed extra instructions before the final note, blank extra input ignored, and determinism.
- Stream-failure recovery: a mid-stream connection reset resumes through the continuation retry — partial output persists and continues from the exact suffix, no visible output re-runs the turn fresh, and exhausting the budget surfaces the original error — while a turn with an already-emitted tool call or a non-retryable error never retries.
- SQLite write pressure: `internal/db` pins the synchronous default (NORMAL), the `MOTHX_SQLITE_SYNCHRONOUS=FULL` override, and busy-retry counting that never charges permanent errors; session tests cover the `AppendMessages` parent chain and replay order, whole-batch stale-writer rejection persisting no rows, chunking above the transaction cap, and sub-agent table isolation; the heartbeat scheduler test covers one scheduler per directory, batched renewal, a displaced lease losing only itself while the survivor renews, and retirement after the last release. Plus write-pressure load shapes A/B/C (multi-process distinct-session writers, mixed FULL/NORMAL deployment, single-process many sessions with leases) reporting busy/begin contention metrics, scalable through `MOTHX_WRITE_PRESSURE_SCALE` for baseline runs.
- Tool-call arguments: `provider` pins the empty and non-JSON repair (the original payload is preserved in `InvalidArguments`), the Agent records a malformed call as a failed tool result and injects a recovery notice instead of executing a guessed side effect, and session append/replay keeps the repaired entry marshalable.
## v1.3.100

### ✨ New Features

- **Independent Artifact Publishing Switches**
  - TUI/CLI, WebUI/API, Desktop/ACP, and messaging channels now have separate artifact publishing switches, all disabled by default. Each entry point enables the shared Runtime-owned `publish_artifact` path without changing the others.

- **Expert Teams Across TUI, WebUI, and Desktop**
  - Sessions can bind a reusable expert bundle with `--expert <id>` or TUI `/expert list|show|bind|unbind|switch` commands. A team bundle injects its lead identity and roster and automatically enables member dispatch; a single-persona bundle changes only the lead identity.
  - Replacing an existing expert creates a fork instead of overwriting the source session. The WebUI expert panel and Desktop ACP **Expert** option use the same Runtime-owned binding and fork path.
  - Member lifecycle projections now carry the member name, emoji, role, and expert identity for TUI, WebUI, and Desktop cards. Member completion is delivered at a lead boundary and never starts a new run by itself.
  - ESM continues only from a genuinely idle, runnable objective. Pending input, decisions, or a member terminal event cannot bypass that gate.
  - Added the built-in `expert-creater` Skill. Activate it with `/skill expert-creater` in TUI/WebUI or `/expert-creater` in Desktop/ACP, then let the current Agent create and install a validated project team under `.mothx/experts/`.

- **WebUI: Slash Command Suggestions in the Chat Composer**
  - Typing `/` in the chat input now shows a suggestion dropdown covering every supported slash command (`/clear`, `/mode`, `/model`, `/defaultModel`, `/models`, `/sessions`, `/status`, `/compact`, `/delegate`, `/alloweditpath`, `/allowautoedit`, `/workflows`, `/skill`, `/skills`, `/rule`, `/esm`, `/help`), with a dedicated subcommand filter for `/esm` (objective/edit/pause/resume/clear/guide).
  - Navigate with ↑/↓, complete with Tab or Enter (Enter sends the prompt when the input already matches the selection), dismiss with Esc, or click an entry; accepting a suggestion places the cursor at the end of the inserted command. The composer keeps proper combobox/listbox ARIA state (`aria-expanded`, `aria-activedescendant`, `aria-selected`).
  - Suggestions are suppressed while a run is active, the API is disabled, or the input spans multiple lines.

- **WebUI: Runtime-Owned Knowledge Base Management**
  - The new **Knowledge** workspace lists, creates, edits, scans, queries, and deletes directory-backed knowledge bases through the same Runtime/session services used by ACP and Desktop. Directory selection falls back to the built-in browser when a native picker is unavailable; source files and index storage remain server-owned.

- **Desktop: Streamlined Home Presets and Prompt-Filling Quick Actions**
  - Home preset tabs are shortened to Work / Code / Create (办公 / 代码 / 创作) with tightened descriptions in both languages.
  - Quick-action chips now fill the composer with a complete, ready-to-send prompt (including editable `[topic]`-style placeholders) instead of a bare label, so one click can start a real task.

- **Desktop: Development Mode (`make desktop-dev` / `npm run dev`)**
  - New dev runner: watches `renderer/src/`, `renderer/index.html`, and `renderer/styles.css`, rebuilds `dist/renderer` on change, and reloads Electron without cache so the ACP child process does not restart; `main/` and `preload/` are built once at startup and require a manual restart after edits.
  - Dev mode (`MOTHX_DESKTOP_DEV=1`) opens DevTools automatically in a detached external window (never docked inside the app), binds the Chrome DevTools Protocol to `127.0.0.1:9223` only (change the local port with `MOTHX_DESKTOP_DEBUG_PORT`), and reloads the window when renderer assets change; it does not start `mothx serve` and adds no HTTP/API channel to the renderer.
  - The dev instance runs on an isolated user data directory (`desktop/.dev-user-data/`, overridable with `MOTHX_DESKTOP_USER_DATA`) so it never competes with an installed Desktop for the single-instance lock or reuses its local display state.

- **Desktop: Online Skill Marketplace (SkillHub Catalog)**
  - New ACP feature key `manageSkillHubCatalog` and an additive `mothx/manage/skillhub/*` method family (markets/categories/official/search/detail/targets/installed/install/activate/uninstall) as a pure ACP projection of the shared SkillHub service; every request must bind to an active session, so Desktop cannot pick arbitrary install directories.
  - The Desktop skills page gains a marketplace section: market/category filters, keyword search, official recommendations, and install/update/activate-into-session/uninstall into the session's project or global skills directory.
  - ACP sessions now track multiple active skills (previously activating a new skill replaced the previous one), so several skills can stay active in the same session.

- **Desktop: App-Wide Background Image Options**
  - Background images can now apply to the whole app or the home view only, with fit modes (cover / contain / stretch / tile) and anchor positions (center / left / right / top / bottom).
  - Background veils and surface blur fade adaptively with image opacity; with an app-wide background, the titlebar gains a readable contrast surface and text shadows so window controls stay legible.
  - Appearance settings move into a standalone Appearance category.

- **Expert Team Member Questions Reach the Lead**
  - A member that needs a decision asks the lead instead of the human: the question is queued in the session mailbox, delivered as a `[MEMBER_QUESTION]` steering message (or as a `subagent_wait` entry with status `question`), and answered with `subagent_answer(handle: "<member>", question_id: "…", answer: "…")`. The user only sees the question projected on the lead's stream.
  - The mailbox path works in every session that can spawn members — multi-agent, delegate, and workflow modes — not only in team-bound sessions, and `subagent_wait` now reports pending member activity there too. Only a team-bound session holds its run open for still-running members; other sessions end the turn normally and see the notification at their next iteration or next run.
  - Answering a question that is no longer pending (already answered, expired, or belonging to another member) reports an error instead of a silent success. A blocking `delegate_subagent` child cannot ask questions, because its caller is parked inside the tool call that would have to answer it.

- **Retry Failed Message Deliveries from Desktop and WebUI**
  - Desktop's Channels settings list the failed durable deliveries of the active session — platform, operation kind, status, failure code, attempt count, and last update — with a per-row retry; WebUI exposes the same Runtime-owned facts through `GET /api/deliveries/failures` and `POST /api/deliveries/retry` in its channel settings.
  - Both entries project the Runtime's own verdict: only a failed transport-level operation is offered a retry, while in-flight, delivered, and permanently failed operations are refused instead of being reopened into another doomed attempt (the refusal they report is the same rule the persistence fence enforces).

### 🐛 Bug Fixes

- **Browser: Built-in Skill No Longer Writes into Projects**
  - Browser guidance now ships as the built-in `vibe-browser` Skill. Enabling Browser in TUI, WebUI, Desktop, ACP, or a channel no longer creates `.skills/vibe-browser/SKILL.md`; intentionally created project or global skills with that name still override the built-in guidance.

- **Channels: Browser Selection Survives Runtime Rehydration**
  - A channel session's persisted Browser selection now drives both initial registry construction and Runtime resource rehydration. Explicitly enabling Browser no longer has the tool removed after the session Runtime attaches.

- **TUI: Prompts Submitted During an Active Run Are Queued Instead of Replacing It**
  - A session allows exactly one foreground execution at a time. Previously, submitting input while a run was active replaced the in-memory run handle, orphaning the active run's terminal cleanup and its runtime lease. Such submissions are now queued in the TUI, and the next queued prompt starts only after the preceding run reaches its canonical terminal state and releases its lease — across every terminal branch (success, failure, incomplete, and cancellation).
  - Queued prompts retain their Runtime-prepared attachments (`agentruntime.PreparedInput`) and re-enter through the same input contract, so attachments survive the delay unchanged.

- **TUI: `/defaultModel` Shares the `/model` Catalog Logic**
  - The `/defaultModel` picker now resolves each provider's model list through `providerfactory.ResolvedModels` — the same factory-resolved catalog (built-in presets merged with settings overrides) that backs `/model` and the WebUI picker — instead of re-parsing raw `settings.json` models. A provider whose settings entry declares only credentials or a partial model list no longer hides the remaining built-in models.

- **Cancelled Runs Report Cancellation Instead of Success**
  - A run cancelled while it waits for its members, or while its final turn is in flight, now ends as cancelled with the canonical `aborted` reason instead of being projected as a completed run; adapters that derive their state from the terminal event (ACP/Desktop) show the cancellation the user asked for.
  - A turn whose answer was cut off by the output limit but recovered by escalation or a continuation is no longer marked incomplete: the truncation flag is scoped to its own turn instead of leaking into the next one.
  - TUI: a retired event stream keeps being drained so an aborted run can always reach its terminal bookkeeping; an aborted cached Agent is discarded before the next submission; tool rows left running by an early run end are terminalized.

- **Messaging Channels: Bounded Delivery Retry Windows**
  - Durable delivery operations retry inside a configurable window (10 minutes by default) instead of being abandoned after a fixed attempt count. Transport-level failures are retried automatically, recovered by the serve reconnect path, or reopened by an operator through ACP `mothx/manage/deliveries/retry`.
  - Permanent failures (platform 4xx, unsupported media, broken projection) stay failed: the failure projection reports a `retryable` flag, the retry entry refuses operations that are not failed or not reopenable instead of clobbering them back into `retry_wait`, and the persistence layer enforces the same fence. Operations that failed only because their dependency did recover with it.

- **Channels: A Disabled Sub-Agent Tool Stays Disabled**
  - Re-pointing the sub-agent tools at the session-scoped manager (which owns the session mailbox) no longer resurrects tools the user switched off: an ordinary multi-agent selection keeps its per-tool choice, while a team binding stays authoritative and always exposes the full team toolset.

- **Parallel Tool Calls Report Their Starts in the Declared Order**
  - A parallel tool-call batch now reports each call's start in the order the model emitted them, so argument parsing and worker scheduling can no longer make a later call appear to start first. The ordering is start-only and never blocks execution: calls still run concurrently, each waits for its own approvals and durable execution records, and completions may finish in any order. Results, transcript order, and provider continuation messages keep their existing guaranteed order, and Responses background runs use the same ordered handle.

### ✅ Tests

- TUI: new coverage asserting that input during an active run queues without replacing the lease owner, and that the queued prompt starts only after the cancellation path finalizes the durable run and releases its lease.
- TUI: `/defaultModel` coverage asserting the dialog's model list matches the factory-created provider list (the `/model` path) for both partial-override and credential-only settings entries.
- Expert Teams: Runtime binding/fork, named-member events, TUI and Serve no-direct-run guards, ACP bind/fork process coverage, Desktop projection, and cross-entry ESM idle-gate coverage.
- Channels: an all-selectable-tools contract test verifies that every available persisted tool selection is present in the resolved session registry.
- Expert Teams: member question → lead → `subagent_answer` round trip, refusal of a question that is no longer pending, mailbox ownership (session lead vs. auxiliary roles, scheduled jobs, and a team-bound ESM worker), and non-team sessions delivering member notifications without holding the run open.
- Agent loop: terminal-state coverage for a run cancelled during the member wait, and for a truncated turn recovered by a follow-up turn.
- Channels: the session mailbox shared by the sub-agent tools and the lead, plus a partial tool selection that must not be resurrected by re-registration.
- Delivery: reopen refusal for permanent failures, verified through both the operator entry and the persistence fence.
- Delivery: the WebUI endpoints cover listing, a successful retry, and the permanent/in-flight/unknown refusals; the Desktop projection covers the same verdict and its bilingual strings.
- Runtime: the orphan-recovery concurrency test now proves overlapping workers with a rendezvous instead of a timing window, so it no longer flakes under load.

## v1.2.99

### ✨ New Features

- **Unified Server-Resolved Model Catalog Across WebUI and TUI**
  - A new `GET /api/models/catalog` endpoint resolves every selectable provider/model through `providerfactory.ResolvedModels`/`SortProviderIDs` — the same shared logic that builds the TUI's provider model lists — and returns canonical defaults plus the sorted provider list. The active provider stays selectable even when it comes from a built-in preset or a serve flag instead of the settings providers map.
  - `stores.js` migrates `models` → `modelCatalog`; the Chat new-session picker now consumes the server catalog instead of merging raw settings JSON client-side, dropping the local `buildModelCatalog`/settings-fallback derivation. Settings surfaces (default provider/model dropdowns, provider editor) consume the same store, and inherited built-in preset models get dedicated zh/en labels.
  - The TUI auth dialog's provider sort delegates to `providerfactory.ProviderSortPriority`, so TUI dialogs and the WebUI catalog share one ordering logic.

- **Enable Supervisor Mode (ESM): Slash-Command Control, Shared Guidance, and Evidence Tracking**
  - WebUI ESM control moves to the same `/esm` slash command as the TUI (`/esm <objective>`, `/esm status|edit|pause|resume|clear|guide`) instead of dedicated graphical controls — the 500-line `ESMControls` component is removed, and chat input and the ESM REST API share one server-side objective path.
  - New guidance module: `/esm guide <text>` queues user guidance stamped with the objective's current version; the Supervisor injects pending guidance into every non-recovery role prompt and consumes it exactly once after the role result is applied — one core-owned lifecycle shared by the TUI and WebUI adapters.
  - New evidence module: a shared `EvidenceTracker` accumulates tool-call evidence per role run (unique tool-call IDs, per-tool counts/errors), so the "tool-backed evidence" checks in `ApplyWorkerResult`/`ApplyReviewResult` cannot diverge between adapters.
  - ESM no longer enforces token/time budgets: the `budget_limited` status, `SetBudget`/budget prompts, and the TUI `/esm budget` subcommand are removed; `TokensUsed`/`TimeUsedMS` remain observability-only counters. The blocked-audit threshold is centralized as `BlockedAuditLimit` (the objective becomes blocked after 3 consecutive runs report the same blocker).
  - Unattended derived runs resolve their execution mode through `agentruntime.ResolveUnattendedMode`: only `os` is inherited from the session mode and every other session mode falls back to `yolo`, so ESM role sub-agents never stop on interactive approval (hard high-risk-command protections remain mode-independent).
  - The Supervisor now runs continuations against the base Run ID (role runs use suffixed IDs derived from it), owns the terminal `FinishRun` call for both adapters, and clears stale streaks left by earlier continuations when a continuation ends.

### 🐛 Bug Fixes

- **ESM: Failed Objectives Pause Instead of Silently Re-running**
  - A non-retryable role failure now pauses the objective and requires an explicit `/esm resume` before it can run again — queued guidance or a future trigger can no longer silently re-run a failed task. Timeouts and retryable transport errors still take the recovery path bounded by `RecoveryLimit`.
  - Serve startup no longer replays historically persisted "active" ESM objectives: a role may have failed just before the process exited, so `Create`/`Edit`/`ResumeESM` are now the only explicit execution entry points.
  - `esmCoordinator` gains `stop`/`stopAll` with done-channels and bounded waits; Serve shutdown cancels every ESM worker and waits for it to release session/runtime references (`SessionRuntime.Shutdown` remains the final resource boundary), and a closed coordinator refuses to start new workers.

- **Native Directory Picker on Headless Servers**
  - The Unix native picker reports itself unavailable when `DISPLAY`/`WAYLAND_DISPLAY` is absent instead of failing silently, letting the Web UI fall back to its built-in directory browser. Launch failures that print diagnostics on stderr now surface as errors instead of being mistaken for a dialog cancel.

### 🔧 Improvements

- **Directory Browser: Windows Drive Roots and Path-Aware Allowed Roots**
  - `/api/browse` allowed-root resolution now takes the requested path, and Windows drive roots are listed through a virtual browse root (drive roots share no common parent for navigation). `DirBrowser` gains an `initialPath` prop, one-shot open semantics, a server-provided `selectable` flag, and refresh support.

- **Tool Recovery Audit Trail**
  - `RequestToolExecutionRecoveryRecords` records explicit user confirmation and returns only matching interrupted calls; the records are retained as audit evidence while recovery starts as a fresh execution, and a new DAO listing (`ListRequestedToolRecoveries`) exposes requested recoveries to Serve. Terminal Runs are never reactivated to consume these records.

### ✅ Tests

- ESM: new/expanded coverage for the guidance lifecycle (version stamping, injection, one-time consumption), evidence tracking, pause-on-non-retryable-failure, base-Run-ID continuations, budget removal, `/esm` slash-command parity, and coordinator `stop`/`stopAll` (including closed-coordinator start refusal).
- Serve: a process-level test asserts startup never replays historical ESM objectives; browse-root tests cover allowed-root resolution and Windows drive-root listing; native picker tests cover the headless-unavailable and stderr-diagnostic cases.
- Provider factory: catalog resolution and provider ordering tests; settings: `qwen3.8-max-0902` preset assertions.
## v1.2.98

### ✨ New Features

- **New Gitee/Moark Model: `qwen3.8-max-0902`**
  - Added `qwen3.8-max-0902` to the `gitee` and `moark` providers with a 1M context window, 128K max tokens, and text+image input.

### 🔧 Improvements

- **TUI: Dead Code Cleanup and Decision Lifecycle Alignment**
  - Removed unused functions (`renderLiveAssistantMessage`, `renderPlanPanel`, `formatPlanForDisplay`, `normalizeHistoryLineEndings`, `resolveESMStoreDir`, `updateViewportContentWithFollow`) and trimmed the associated plan/ESM test coverage.
  - Question requests are now registered through `DecisionService`, so pending questions persist and replay like approvals; duplicate question requests are rejected.
  - Terminal decision status is mapped from the actual run state instead of always marking pending decisions `cancelled` — only an explicit cancellation records `cancelled`, any other terminal outcome records `timed_out`.
  - The deferred print loop gained a `stopPrintLoop` exit path used on quit and reload so queued transcript lines are drained before teardown.
  - The external status-line refresh is deferred to actual renders, coalescing event-dense bursts into a single refresh.
  - `sessionsDel` now resolves the session directory through the defensive `getSessionDir()` helper.

- **WebUI: Settings Model Lists Match the New-Session Picker**
  - The settings "Default Provider / Default Model" dropdowns now reuse the same server-resolved catalog behind the new-session model picker (`GET /api/models/catalog`), so built-in preset providers and their default models stay selectable there too; unsaved form edits are appended after the catalog entries so they can be chosen before saving.
  - The provider settings reuse the same catalog: the sidebar model-count badge shows the resolved count, and the model list additionally renders built-in preset models that are not written to settings as read-only rows (matching the new-session picker; they are not persisted on save — add a model with the same ID to override).

### 🐛 Bug Fixes

- **Serve Responses Recovery Preserves Terminal Runs**
  - Recovering confirmed interrupted tool calls no longer changes a completed or failed durable Run back to `queued` or reattaches its terminal remote Responses task. Serve now submits a fresh, idempotent recovery message through the normal Runtime input path and starts a new local AgentLoop Run; the previous Run remains immutable.
  - Removed the recovery-only terminal-to-active Run-store APIs so future callers cannot bypass the canonical monotonic lifecycle.

### ✅ Tests

- TUI: new tests cover question decision registration (pending kind, persistence, duplicate rejection) and ESM store directory resolution.
- Serve: Responses recovery tests verify that the terminal parent is preserved, a fresh AgentLoop receives the recovery message, and repeated recovery requests reconcile idempotently to the same new Run.
## v1.2.97

### ✨ New Features

- **Online Model Discovery for Providers**
  - Provider model discovery moved into `internal/provider` as shared helpers (`ModelsEndpoint`, `ResolveSecretRef`, `DiscoverModels`) that fetch and normalize a provider's `/models` listing into `DiscoveredModel`s. The OpenAI-compatible `/v1/provider/models` and model-test endpoints now call these shared helpers instead of duplicating probe plumbing.

- **TUI: Fetch and Search Online Models in the Auth Dialog**
  - A new "Fetch Online Models" entry in the provider model list and model settings views runs discovery against the draft provider's Base URL / API type on a background command and opens an "Add Model · Online List" view where fetched models can be added to or removed from the draft. Nothing is persisted until the provider is saved, and stale results after closing the dialog or switching providers are dropped, with loading/empty/error states and zh/en labels.
  - Typing in the online list filters fetched models, ranked exact > prefix > substring across model ID and display name while preserving discovery order within the same score; Esc clears the query, and a "No models match." hint shows when nothing matches.

### 🔧 Improvements

- **Public SDK Boundary: `agent/` Stays Internal-Free**
  - The provider bridge moved from the public `agent/` package into `bootstrap/` (which external modules already blank-import); it registers the provider resolution hook plus the concrete provider factories at init time.
  - `agent.Builder` no longer pre-resolves the platform session directory (the internal builder resolves the default at Build time) and reports a clear error when a hook is unregistered; the examples now blank-import `bootstrap` instead of internal packages.

- **Session Store Integrity Hardening**
  - `DeleteSession` now prunes child tables without a `session_id` column (`delivery_operations`, `attachment_deliveries`) through their session-owned parents, so deleting a session leaves no orphaned rows.
  - Schema migrations apply in ascending version order instead of slice order; forward table references no longer depend on FK enforcement being disabled.
  - Non-terminal/terminal Run status sets are centralized in `run_store.go` as the single source of truth; SQL literals, partial unique indexes, fork, trajectory, and recovery paths all derive from them.
  - `EndConversationTurn` is idempotent for already-closed turns; conversation entry IDs grow to 64-bit; `IdentityLocks` delegates to a ref-counted lock registry, and the runtime lease bus closes its UDP listener once the last handler unsubscribes.

### 🐛 Bug Fixes

- **TUI: Instant Submit for a Lone Enter**
  - A queued Enter was treated as line-break evidence, so every quick type-then-Enter send waited the full 120ms split-paste coalescing window. The extended idle window now applies only when the queue carries real paste evidence (newline-bearing rune chunks or Enter adjacent to text); a lone deferred Enter keeps the normal 16ms window and submits immediately.

- **Missing Error Reason on Abandoned Durable Runs**
  - A background run abandoned after interrupted tool execution could reach a terminal status without persisting the reason. A dedicated annotation boundary (`RunDAO.UpdateErrorIfEmpty` → `session.AnnotateSessionRunError` → `agentruntime.AnnotateDurableRunError`) now sets the error only while it is still empty — without changing run status, reviving terminal runs, or touching active runs, keeping the first recorded reason authoritative. The Responses API abandon path persists the reason through this boundary.

- **Duplicate User Entry in the Background Run Coordinator**
  - The durable user entry appended during admission is already in replay state after the manager reload; the coordinator now matches the deterministic `RunUserEntryID` and reuses it as the continuation message instead of appending a duplicate to the transcript and the provider request. The check stays idempotent across retries, recovery, and process restarts.

- **Channel Rotation Lease Target**
  - `AcquireRuntimeForRotate` now takes the session directory explicitly from the lifecycle owner (falling back to the dispatcher's configured directory when empty), so the mutation lease and the forced-release wait target the authoritative Session instead of whatever directory the dispatcher holds.

### ✅ Tests

- Architecture: `public_sdk_boundary_test` fails if the public `agent/` package or `example/` modules import internal packages again.
- New session tests: delete integrity (no orphaned rows), ascending migration order, Run status-set consistency, ref-counted lock registry, and lease-bus listener cleanup; widened orphan-recovery timing margins under `-race`.
- Regression tests for the fast lone-Enter submit path (split-paste continuation still protected) and durable-run error annotation.

## v1.2.96

### ✨ New Features

- **Runtime Workspace Input Materialization**
  - A single front-end-neutral input contract now owns user files for every entry point (CLI, TUI, WebUI/API, ACP, WeChat, Feishu). Adapters submit source streams; `internal/agentruntime` materializes accepted files into the project workspace and the first user message declares file paths plus metadata, letting the Agent decide how and whether to read each file.
  - Images are no longer auto-converted to provider image content on ingest; input resources persist via the `input_resources` table with a Runtime-owned lifecycle (`PrepareInput`/`AttachPreparedInput`, discard/delete/cleanup, `input_resource_events`).
  - TUI `/paste-image` now submits a stream the Runtime writes; the Web UI gained attachment upload/preview in chat; ACP prompt content (text/image/file/audio/video) and WeChat/Feishu inbound media all normalize through this same ingress.

- **Lease-Based Execution Admission and Orphaned Run Recovery**
  - The legacy `TryLockRuntime`/`TryLockRuntimes` path was replaced with explicit, purpose- and run-bound runtime leases across CLI, TUI, ACP, Serve, channels, and cron: ref-counted durable lease guards (`AcquireExecutionAdmission`/`AcquireFork`/`AcquireMutations` and run binding) plus recovery/reconciliation modes for stale or orphaned runs.
  - A new `RecoveryCoordinator` converges orphaned runs lease-first through a startup scan and periodic/wake-driven retries, backed by the `session_run_recoveries` table with durable state, retry accounting, and idempotent replay.
  - The session runtime snapshot surfaces admission/recovery facts (`reserved`, `local`, `external`, `detached_remote`, `orphaned`, `recovery_failed`, `inconsistent`); the Web UI shows matching status badges and disables delete/fork while a session is busy.

- **Durable Delivery Outbox**
  - Delivery intents and ordered operations (`delivery_intents`/`delivery_operations`) with deterministic `PlanDelivery` sequences (caption/upload/send/fallback), a Runtime claim/fence/retry coordinator, terminal-state atomic commit of assistant message/Run/turn/event/intent, and service-start recovery.
  - WeChat (image/video/file) and Feishu (image/file) outbound media deliver natively through frozen transport contexts; published artifacts moved into a private store outside the work directory with integrity verification (size + SHA-256) on open.

- **Idempotent Run Submissions**
  - New `runtime_submissions` table with reconcile-on-conflict handling: submit-key conflicts reuse the existing submission instead of creating duplicates, making Run admission retry-safe.

- **New Volcengine Model: `glm-5.3-flash`**
  - Added `glm-5.3-flash` to the `volcengine`, `volcengine-agentplan`, and `volcengine-codingplan` providers with a 1M context window and text+image input; like `glm-5.3`, no default max_tokens is sent.

- **New Gitee/Moark Model: `glm-5.3-flash`**
  - Added `glm-5.3-flash` to the `gitee` and `moark` providers with a 1M context window, 128K max tokens, and text+image input.

- **New AMD Radeon Provider Support**
  - Added the `amd-radeon` vendor with Base URL `https://developer.amd.com.cn/radeon/api/v1` using the OpenAI-compatible protocol.
  - Added `DeepSeek-V4-Flash` (1M context) and `Qwen3.8-Flash-Next` (1M context) models.

### 🔧 Improvements

- **DAO-Only SQL Migration**
  - `internal/db` now owns process-wide SQLite/Bun connection lifecycle and transaction boundaries; all session, cron, stats, ESM, and delivery SQL moved into `internal/dao` persistence objects.
  - Removed the `internal/commondb` compatibility package and the delivery legacy bridge; the architecture guard enforces the DAO-only boundary with a minimal migration-owner allowlist.

- **Web UI Loading and State Stability**
  - Route views (Chat/Sessions/Stats/Cron/Skills/Settings/Login) are lazy-loaded so only the active route's chunk is fetched; lucide/bits-ui/svelte dependencies are grouped into stable vendor chunks.
  - Session runtime state (load/PATCH/polling/mode switching) moved into a unit-testable manager, and loaded history snapshots merge field by field so stale or empty persisted projections never erase live assistant text.

### 🐛 Bug Fixes

- **Cached Input Token Double Charge**
  - Usage accounting now computes uncached input tokens (`UncachedInputTokens`) instead of charging cache reads twice across Anthropic, OpenAI-compatible, and Google wire formats.

- **ListSessionRuns Connection Deadlock**
  - `ListSessionRuns` queried `input_resources` inside the `session_runs` rows loop, blocking forever on the single-connection pool and hanging TUI startup for continued sessions with run records. The outer rows are now drained before a single batched query, with a regression test asserting completion.

- **Durable-Run Terminal Event Stability**
  - `RunExecutor.Finalize` no longer publishes the terminal stream event for durable runs; `FinalizeRun` remains the single publisher after `FinishDurable` commits the assistant message, so WebUI history reloads cannot race the database write. Durable identity is recovered from the canonical Run row when the in-memory marker is gone, and already-closed conversation turns are tolerated so idempotent retries still commit the final entry and terminal event.

### ✅ Tests

- Architecture: `input_contract_guard_test` enforces the single input contract across TUI, CLI, WebUI/API, ACP, and Channel entry points.
- Extended admission/recovery tests for lease-first orphan convergence, execution snapshots, stop handling, idempotency, and cross-process lease behavior; delivery process integration tests for claim/fence/retry and coordinator recovery.
- Regression tests for cached-input-token accounting and the `ListSessionRuns` deadlock.

## v1.2.95

### ✨ New Features

- **New Gitee/Moark model: `qwen3.8-flash`**
  - Supports a 1M context window and text/image input; no max-token limit is sent by default.

- **Durable CLI Runs**
  - CLI `runPrint` now persists canonical durable runs via `agentruntime.ExecutionRuntime`, aligning the CLI path with WebUI, channels, and ACP lifecycle tracking.

- **UDP Runtime Lease Bus**
  - Added best-effort UDP `SessionLeaseBus` for local-process wake-up on runtime lease and run-state changes.
  - Uses directed loopback broadcast with deduplication; SQLite leases and durable rows remain the sole authority.

- **Per-Run Provider/Model Selection (API & Web UI)**
  - `POST /v1/responses` runs accept an optional `provider` field; qualified `provider/model` IDs are parsed and validated (with a structured mismatch error when the provider does not own the model).
  - The run executes with the requested provider's agent built through the shared `SessionRuntime`; run policy snapshots and request fingerprints now record the provider.
  - `/v1/models` now reports each model's provider.

### 🔧 Improvements

- **ClawHub Ambiguous Skill Slug Resolution**
  - When ClawHub returns `409 AMBIGUOUS_SKILL_SLUG` for a bare skill slug, the client now auto-resolves the unique exact-slug match and retries once with the resolved owner, so installing skills like `clawhub.ai/custom-mail-fresh100` works without requiring the `@owner/slug` form.
  - When matches do not identify one candidate, a descriptive error lists every candidate ref instead of exposing the raw 409 payload.

- **Unified Bun Database Access**
  - Added a shared `internal/db` SQLite/Bun connection and transaction layer, with DAO persistence objects for cron, usage statistics, ESM objectives, and channel bindings.
  - Removed the `internal/commondb` compatibility package. Shared connections and shutdown now live in `internal/db`; Bun-backed DAOs own migrated table access, and session transaction helpers use the DAO-owned Bun handle.

- **Event Broker Resync**
  - Event broker now exposes `SubscribeWithResync`; subscriber overflow closes the WebSocket so the client reconnects and replays durable SQLite cursors.

- **Runtime Lease Heartbeat**
  - Lease heartbeat now retries transient SQLite failures for a bounded interval and publishes `acquired`/`released`/`lost` notifications.

- **Session Capabilities (Sandbox/Browser/Web Search)**
  - `SessionRuntime` gains `CapabilitySnapshot`, `ConfigureCapabilities`, and `SetCapabilityOption`; browser and web-search capabilities persist via `session_capabilities` and replay on load, with core tools synchronized accordingly.
  - ACP sessions restore persisted capabilities and additional directories under the runtime lease; sandbox remains process-policy-owned.

- **Web UI Provider-Aware Model Picker**
  - New searchable `ModelPicker` component with modality icons (text/image/audio/video/file) replaces the old model menu.
  - Chat composes a provider-cascading model catalog from `/v1/models` plus configured providers, so selecting a provider narrows to its models and submits the provider with each run.

- **ACP Session Extension Methods**
  - Added `session/fork` and `mothx/session/setTitle` handling, workspace-window negotiation (`cwd`/additional directories), a cascade delete across fork lineage, and an `available_commands_update` notification.
  - Optional editor context is injected as a bounded, untrusted context block; loading historical sessions with a released runtime lease no longer rewrites persisted bindings.

### 🐛 Bug Fixes

- **Background Run Optimistic Concurrency**
  - Reloaded the shared session manager after durable admission so the background coordinator appends the user message to the new leaf instead of failing its optimistic concurrency check.

- **WeChat iLink Inbound Connection Recovery**
  - The WeChat adapter now sends iLink start/stop lifecycle notifications, reports connected only after a successful `getupdates` poll, adopts the server's long-poll timeout, and persists the iLink sync cursor across restarts.
  - Requests now identify the MothX channel version and bot agent, and malformed iLink responses are surfaced instead of being silently treated as empty polls.

### ✅ Tests

- Acquired the runtime lease in `TestResponsesRunAPIAbandonMarksInterruptedToolsWithoutRetry` before inspecting the abandoned tool record, matching the production recovery caller pattern.
- Added ACP tests: loading a historical session with a released lease must not persist defaults, directory updates under the runtime lease, and title changes on historical sessions.
- Added serve tests for per-run provider selection, provider/model mismatch, and qualified-model parsing.

## v1.2.93

### 🐛 Bug Fixes

- **GHCR Image Builds Use Go 1.27**
  - The Docker builder image is now `golang:1.27.0-bookworm`, matching `go.mod`, so GHCR packaging no longer fails with `go.mod requires go >= 1.27 (running go 1.26.1; GOTOOLCHAIN=local)`.

- **Desktop Version Follows Git Tags**
  - Desktop `package.json` keeps a `0.0.0` placeholder instead of a hardcoded release number.
  - Packaging resolves the real version from `MOTHX_VERSION` if set, otherwise the current git tag (`git describe --tags --abbrev=0`), and writes it into `package.json`, `package-lock.json`, and `mothxRuntime.version` at build time.
  - Desktop CI no longer treats a branch name as the version; it uses an explicit tag override or the checkout's git tag.

### 🔧 Improvements

- **ACP Installation Diagnostics**
  - `initialize.agentInfo` now reports the real MothX identity and build version.
  - Added session-free `mothx/doctor`, `mothx doctor --json`, and structured `MOTHX_ACP_ERROR` startup diagnostics with secret-free checks.

- **CI Test Workflow Cleanup**
  - Removed the per-commit GitHub Actions test workflow so tests no longer run on every push.

## v1.2.92

### ✨ New Features

- **Session Fork & Message Branching**
  - Sessions can now fork from any message and branch into alternative continuations; execution intent is wired through fork paths with a runtime lock.
  - Session schema and migrations, run/response stores, entry handling, ESM guidance, the background run coordinator, and the dispatcher all support forks; TUI session commands/runtime and Web UI chat/sessions views are updated.

- **WebUI Trajectory View & Session Log Export**
  - A read-only trajectory projection in the Serve Web UI organizes session messages, tool events, and run events by run/turn/step without forking Agent/Runtime state.
  - Server-side session trajectory and export endpoints live under the existing session route, and the session header gains a log download action (optionally including descendant sessions).

- **WebUI Modernization with shadcn-svelte & lucide**
  - Added Tailwind CSS v4 and shadcn-svelte style components (button, badge, card, dialog, input, switch, tabs, tooltip) with the `$lib` alias and `cn()` utility.
  - Replaced text glyphs with lucide-svelte icons across the sidebar, sessions, settings, and list editor views; added a brand logo mark, a workspace filter menu (all/projects/ungrouped), and a Ctrl+Shift+K new-chat shortcut.

- **Authored-commit Co-Author Setting**
  - A new global "authored" setting (default off) appends the MothX co-author trailer to system prompts, guiding the model to include `Co-Authored-By: MothX <harness@mothx.net>` when creating git commits.
  - Wired through config persistence, the TUI settings dialog, and the Web UI settings form with bilingual labels.

- **New Provider Models**
  - DeepSeek (anthropic + openai): added `deepseek-v4-flash-vision-exp` with 1M context, text+image input, and no default max_tokens.
  - Volcengine codingplan: added `doubao-seed-evolving` with 1M context and text+image input.

### 🔧 Improvements

- **Default Mode is YOLO**
  - New installs and empty-mode fallbacks now use `yolo` instead of `agent`: `settings.json` `defaultMode`, Serve/API `DefaultMode`, CLI/TUI/ACP/WebUI, public SDK `Builder`, and `agentruntime` policy resolution.
  - Explicit `--mode`, persisted session mode, and WeChat/Feishu forced `yolo` still take precedence. Existing configs that set `defaultMode: "agent"` are unchanged.

- **Native Directory Picker for Serve**
  - Serve now opens the operating system's native directory picker (macOS, Windows, Unix) for selecting a working directory instead of typing a path.

- **Unified Settings Components**
  - Extracted shared `SettingsField`, `SettingsSection`, `SettingsSwitch`, and `ProviderEditorDetail` components and unified settings view layout/styling across AppSettings, ServeConfig, Channels, Env, Logs, Memory, Overview, SkillHub, and WorkDir.

### 🐛 Bug Fixes

- **WebUI Sidebar & Session ID Fixes**
  - Sidebar collapsed state now persists in localStorage, with collapse/expand labels.
  - Removed the unused trajectory timeline mode, state, translations, and layout helper.
  - Fixed `AllocateSessionID` to treat "not registered in DB" as available after `sessions.db` exists, with a regression test.

## v1.2.91

### ✨ New Features

- **ACP Session Admission Control**
  - ACP prompts now acquire the shared session runtime lock and check the durable active-run row before starting, serializing the ACP entry point with the TUI, WebUI, and channels.
  - The runtime lock is held for the full lifetime of an admitted run so no other adapter can race its terminal persistence with a new run; a session with an active run is rejected with `session already has an active run`.

- **WebUI Server-Allocated Session IDs**
  - The WebUI now requests its session ID from the server (`POST /api/session-id`) instead of generating one in the browser, making session identity canonical while preserving the delayed-creation "new chat" UX.
  - Server-side allocation deduplicates against reserved and existing session IDs and expires stale reservations after 10 minutes; browser-side random ID generation remains only for run request keys.

- **Session Duplicate ID Rejection**
  - Creating a session with an ID that already exists now fails with `ErrSessionIDExists` instead of silently merging the new header into the old session and forking the conversation.
  - Auto-generated IDs retry on collision (up to 8 attempts); the session header write uses a plain INSERT so duplicate IDs are detected reliably.

### 🔧 Improvements

- **Unified Session Creation**
  - TUI, serve, and CLI now create sessions through `agentruntime.CreateSession` instead of constructing `session.New(...).Init()` directly, centralizing session creation in the shared runtime.

## v1.2.90

### ✨ New Features

- **New Gitee/Moark model: `qwen3.8-27b`**
  - Supports a 1M context window and text/image/video input; no max-token limit is sent by default.

- **ACP Session Config Options**
  - ACP now supports `session/set_config_option` and `session/set_mode` RPC methods, enabling clients to change model, mode, and thinking level per session without rebuilding the agent or provider.
  - Each session carries a consistent `configOptions` catalog in `session/new`, `session/load`, and `session/resume` results, and `session/set_config_option` notifies all connected clients of the updated options.
  - Configuration is persisted to the session history (`model_change`, `mode_change`, `thinking_level_change` entries) and replayed on session load, so bindings survive restarts and survive across multiple adapters sharing the same session.
  - Stable streamed message IDs (`messageId` on `agent_message_chunk`, `agent_thought_chunk`, and `user_message_chunk` updates) group chunks into logical messages per prompt turn.

- **ACP Additional Directories**
  - `session/new`, `session/load`, and `session/resume` accept an `additionalDirectories` array of absolute workspace roots. The tool registry resolves paths within these roots, and the sandbox mounts them as read-only (strict mode) or writable paths.
  - Directory sets are persisted as `additional_directories` session entries and restored on reload.
  - The session list endpoint (`session/list`) exposes `additionalDirectories` per session.

- **ACP Standard Elicitation Form Protocol**
  - When the client advertises `elicitation.form` in client capabilities, question requests use the standard ACP `elicitation/create` method instead of the legacy `_mothx/request_question` extension, with a typed `requestedSchema` envelope.
  - Replay gracefully falls back to the legacy extension shape when a reconnecting client does not advertise form support.

- **ACP FileDiff Protocol Projection**
  - Tool call updates now include a `diff` content type with `path`, `oldText`, and `newText` fields for semantic diff representation, alongside the existing text content. `oldText` is `null` for newly created files.
  - Tool call updates carry `locations` with the affected file path when a diff is present.

### 🔧 Improvements

- **Session Mode and Thinking Level Persistence**
  - New `EntryModeChange` and `EntryAdditionalDirectories` session entry types record mode switches and directory bindings to the session history, enabling full replay and cross-session consistency.
  - The `SessionRuntime` owns `Model`, `Mode`, `ThinkingLevel`, and `AdditionalDirectories` as session-scoped bindings, with `ConfigureSession`, `ConfigSnapshot`, `SetConfigOption`, and `SetAdditionalDirectories` methods for atomic read/write.
  - `BuildAgent` inherits session-level model, mode, and thinking level when the adapter omits overrides, ensuring consistent agent construction across ACP, TUI, and WebUI.

- **ACP Strict JSON-RPC 2.0 Validation**
  - The ACP server now enforces: `initialize` must be called before any other method, `initialize` may only be called once, empty messages are silently skipped, responses to notifications (empty ID) are suppressed, and request IDs are validated as JSON-RPC scalar types.
  - `cancel` requires a `sessionId` parameter and returns an error for unknown sessions.

- **ACP Unique Run IDs Across Connections**
  - Prompt run IDs now include a random suffix, preventing run ID collisions when ACP SDK request IDs repeat across connections.

- **CI Release Notes from Changelog**
  - GitHub release workflows now use `docs/changelog_online_en.md` as the release body instead of auto-generated release notes, ensuring releases carry the curated changelog.

- **FileDiff Enriched with OldText/NewText**
  - `FileDiff` now retains the complete file contents (`OldText` and `NewText`) for protocol projections that require a semantic diff rather than a display patch. `OldText` is `nil` when the write created a previously absent file.

- **ContentBlock File Fields Extended**
  - `FileContent` now carries `Title`, `Description`, and `Size` fields, and the ACP `resource_link` prompt type maps these fields into the provider-neutral file representation.

### 🐛 Fixes

- **ACP Missing Prompt Body Rejection**
  - Prompts with only empty text are now rejected with an `empty prompt` error instead of proceeding to the agent loop.

- **ACP Flaky Test and CI Stability**
  - Fixed wrapped thinking text assertion and flaky Go tests in CI.

## v1.2.89

### 🐛 Fixes

- **Error Message Leak Protection**
  - Model discovery errors in the Serve API no longer reflect upstream response bodies, preventing credentials, private diagnostics, or arbitrary HTML from leaking to the client. The HTTP status code alone is sufficient to explain a model-discovery failure.
  - Preflight error info in run submission now clears the `Detail` field, so raw parser/storage diagnostics are never projected through `DisplayErrorMessage` to the adapter.

### 🔧 Improvements

- **ACP Session Model Configuration**
  - ACP now parses `HARBOR_ACP_REQUESTED_MODEL`, advertises session model/mode/thinking options, persists per-session bindings, and routes agent construction through the shared Session Runtime. Standard config/mode updates, capability-gated form elicitation and `session_info_update`, stable streamed message IDs, multi-session isolation, and invalid-model errors are covered by Go stdio process tests. Harbor compatibility validation remains an explicit external check and is not part of default tests or CI.

- **Version Resolution from CI Branch**
  - The `Makefile` now prefers the `GITEE_BRANCH` environment variable for version string resolution, falling back to `git describe` and then `dev`. This ensures CI builds carry the correct release tag.

## v1.2.88

### ✨ New Features

- **ModelScope Model List Refresh**
  - Expanded the `modelscope` provider to the full 45-model catalog served by `https://api-inference.modelscope.cn/v1`: DeepSeek V4 Pro / Pro-0813 / Flash-0731, Qwen3.5-27B / 35B-A3B / 122B-A10B / 397B-A17B, Qwen3.8-27B, the Qwen3 base / Instruct / Thinking / VL / Next / Coder series, Intern-S1 / S1-mini / S2-Preview, InternVL3.5-241B-A28B, MiniMax M1-80k / M3, GLM-4.7-Flash / GLM-5.2, Step 3.5 / 3.7 Flash, Tencent Hy3, ERNIE-4.5 PT series, and more — each with per-model context, reasoning, and input (text/image/video) capabilities.

### 🔧 Improvements

- **Provider Error Detail in Run Failures**
  - `ErrorInfo` now carries a `Detail` field that preserves the bounded (4KB max) and credential-redacted provider diagnostic alongside the safe fallback `Message`. A new `DisplayErrorMessage()` combines both for adapter consumption, so run failures never drop provider context.
  - The detail propagates through ACP, channels, TUI, the Serve API (events, chat handler, run executor, run API, and session stream), and the Web UI, where localized messages append the diagnostic output.
  - `IsRetryable` now treats all 4xx/5xx HTTP status codes as retryable, with numeric status matching in error strings.

### 🐛 Fixes

- **TUI Compact View Hides Thinking**
  - Fixed an issue where compact event display rendered thinking as empty strings, hiding reasoning content from the transcript. Thinking is now rendered in both compact and full event views, so reasoning is no longer lost and switching to the full view does not duplicate it.

- **Web UI Image Preview Accessibility**
  - Image thumbnails in messages are now keyboard-activatable buttons with proper labels instead of bare clickable images, and the lightbox overlay is keyboard-focusable with Enter/Space to close, resolving accessibility warnings and improving keyboard navigation.

- **Embedded Web UI on Fresh Checkout**
  - A placeholder is now tracked in `ui/dist` so the `//go:embed` directive always matches before the production UI has been built, and the dist ignore rules were anchored accordingly.

## v1.2.87

### ✨ New Features

- **Parallel Tool Execution with Configurable Concurrency**
  - Local function and custom tool calls within one agent turn now run through a bounded parallel worker pool. A new top-level `toolExecution` setting controls the behavior: `mode` (`"parallel"` or `"sequential"`) and `maxConcurrency` (default `10`; `1` runs serially).
  - The setting is exposed in the Web UI under Settings > Tools and in the TUI under `/settings` > Behavior, applies to TUI, Web UI/Serve, channels, and ACP runs, and is inherited by sub-agents and transient agents.
  - Tool completion events may stream out of order, while provider continuation messages are restored in the original call order.

- **TUI Compact Event View**
  - Compact event display is now enabled by default for new and existing sessions. Routine lifecycle, usage, hosted-item, and compaction details stay hidden until `Ctrl+G` switches to the full event view; active tool rows are replaced by their completed result.

- **OS Execution Mode**
  - Added `os` as a bash-only, no-sandbox execution mode across the shared runtime, TUI, WebUI, channels, ACP, and sub-agents. Normal bash calls auto-execute, configured blacklist rules still require approval, and hard high-risk command blocks remain enforced.

- **New Model: `deepseek-v4-pro-0813`**
  - Added the `deepseek-v4-pro-0813` snapshot to the Gitee and Moark providers. It carries a 1M context window, reasoning support, and no default max-token override (the max-token limit is published by the vendor and not sent by default).

- **Web UI Image Lightbox**
  - Added an image lightbox overlay with keyboard navigation (Esc/arrow keys), prev/next buttons, open-in-new-tab, and an image counter.
  - Message image thumbnails are now larger with a hover zoom-in affordance, and input-area image preview cards have been restyled.

### 🔧 Improvements

- **Provider Parallel Tool Call Support**
  - Anthropic, Google, and OpenAI adapters now request parallel tool calls where supported and honor `supportsParallelToolCalls: false` for gateways that reject the flag.

- **Anthropic Tool-Choice Compatibility Flag**
  - Added the `supportsToolChoice` compat flag; Anthropic Messages omits `tool_choice` entirely when the model sets it to `false` (for gateways that reject the field), independent of parallel-tool-call controls.

- **Settings Compat Deep-Copy Fix**
  - `cloneModelCompat` now deep-copies every compatibility field (`SupportsToolChoice`, `SupportsParallelToolCalls`, hosted tools, supported includes, reasoning-effort/strict-mode flags, etc.), so resolved model configs no longer alias the original settings.

- **Channel Approval Parity for OS Mode**
  - Channel runs in `os` mode now follow the same auto-approval rules as `yolo`; high-risk bash commands still require approval.

- **TUI Bash Tool Result Display**
  - Bash tool results now show command status inline: `(running)`, `(succeeded)`, or `(failed (exit code N))`.
  - Status is derived from tool execution state, error, and exit code for accurate feedback.

- **Tool Execution Protocol in System Prompt**
  - The system prompt now declares the tool execution protocol (parallel vs. sequential and the per-batch concurrency limit) so the model's tool-call grouping agrees with the local executor.
  - A single-item fast path in the bounded parallel worker pool skips goroutine/channel overhead for the common one-tool turn.

- **Approval/Question Snapshot Delivery**
  - Runtime snapshots are now published alongside approval/question events, so clients that missed the live frame (dropped WebSocket, late subscribe) still see pending decisions via the runtime projection.
  - A post-replay runtime snapshot is sent on WebSocket subscribe/resume to close the gap between durable replay and live event forwarding.
  - The active run ID is included in 409 conflict responses so clients can reconcile their view and surface the stop control.

- **Cross-Surface CI**
  - Added a GitHub Actions workflow with Go, Web UI, desktop, and installer jobs, plus `make test-all`/`test-ui`/`test-desktop`/`test-npm`/`test-pypi` targets.

### 🐛 Fixes

- **Approval Recording Self-Deadlock**
  - Approval requests are now persisted outside `approvalMu`, so recording approval no longer blocks the Agent on its own mutex.

- **Approval Auto-Deny on Run Cancellation**
  - When a run is cancelled during approval persistence, the pending request is auto-denied with a resolution record instead of leaking a pending state.

- **Session Execution Concurrency Hardening**
  - `APISession.Execution` is now guarded by an RWMutex via `ensureExecution()`/`executionRuntime()` accessors, so background tool progress and request handlers can no longer race on the session execution.
  - Added nil-safety for the agent manager in the ESM coordinator's `RunRole` and fixed SSE `readSSE` CR/LF chunk boundary handling in the Web UI.

## v1.2.86

### ✨ New Features

- **Provider Retry for OpenAI Background Runs**
  - OpenAI Responses background run requests now carry idempotency keys and retry retryable failures with exponential backoff, honoring the configured retry policy.

- **Channel Runtime Settings Sync**
  - Channel (WeChat/Feishu) runs and sub-agents now use the same provider/model/retry configuration as the Web UI; applying settings through the serve API rebuilds the channel dispatcher runtime.

### 🔧 Improvements

- **Immediate Retry Settings Application**
  - The TUI now applies retry settings to the active provider right after saving, without requiring a restart.

- **Serve Settings API Error Reporting**
  - The serve settings API now returns HTTP 500 with the error detail when applying settings fails, instead of only logging it.

- **GLM 5.3 Replaces GLM 5.2**
  - `glm-5.2` has been discontinued by most vendors and is replaced with `glm-5.3` across all affected providers: Z.AI (`zai`, `zai-coding-cn`), Gitee AI, Moark, Volcengine AgentPlan/CodingPlan (where only the existing `glm-5.3` entry remains), Alibaba Bailian Token Plan, Huawei ModelArts, JD Plan, Baidu Qianfan Token Plan, CodePlayz (`opencode-go`), OpenRouter (`z-ai/glm-5.3`), Vercel AI Gateway (`zai/glm-5.3`), and Cloudflare Workers AI (`@cf/zai-org/glm-5.3`). All remain text-only input models.

### 🐛 Fixes

- **TUI Esc Abort Finalizes the Durable Run**
  - Pressing Esc now cancels and finalizes the durable run before the next input is accepted, and run-start failures are surfaced as an error instead of silently stalling.
  - Stale events buffered on a cancelled run's stream are ignored once a new run installs its event channel, so they can no longer mutate or interrupt the next run.

- **Web UI Stale Run Event Filtering**
  - Delayed events from a superseded run are filtered after a replacement run is accepted or after a refresh, so an abandoned stream can no longer overwrite the active run's transcript or status.
  - Run lifecycle versioning guards history reloads, runtime snapshots, response-run polling, and stop handling against out-of-date responses.

## v1.2.83

### ✨ New Features

- **Unified Agent Runtime**
  - Introduced `internal/agentruntime` as the canonical runtime layer shared by TUI, Web UI/Serve, channels, ACP, and A2A.
  - Consolidated session lifecycle, durable run persistence, decision/approval state, run events, and delivery into one path.
  - Adapters now project canonical events to their respective protocols instead of maintaining parallel state machines.

- **Web UI Project Session Management**
  - Added project-scoped session list with search, rename, and delete actions.
  - Empty or unnamed sessions are filtered from history; generated session titles are persisted.
  - Session metadata is now stored and exposed through the serve API.

- **ESM Backend Task System**
  - Added Extended Streaming Mode backend tasks with unified runtime adapters.
  - ESM objectives, progress, and recovery state now flow through the shared runtime.

- **Web UI Cookie Authentication**
  - Serve now supports cookie-based authentication for the Web UI.

### 🔧 Improvements

- **Runtime Controls**
  - Added max thinking level configuration and stabilized runtime control state across reconnects.
  - Work progress is now shown while runs are starting.

- **Error Handling**
  - Unified error handling and retry logic across all adapters.

### 🐛 Fixes

- **SkillHub Preflight**
  - SkillHub install preflight now stays read-only.
- **Session Titles**
  - Latest generated session title is preserved correctly.

## v1.1.82

### ✨ New Features

- **Interactive TUI Internationalization**
  - Added `tuilang` configuration in `settings.json` with `auto`, `zh`, and `en` modes. `auto` selects Chinese only at UTC+08:00; the `/settings` menu supports global/project persistence and applies successful changes immediately.
  - Slash command syntax remains English regardless of the selected display language.

### 🔧 Improvements

- **Unified Run Terminal Status**
  - Every agent run now emits one canonical `EventRunFinished` event with a `TaskStatus` of `success`, `incomplete`, `failed`, or `canceled`.
  - TUI, Web UI/Serve, channels, A2A, ACP, sub-agents, and workflows now classify results from this event; legacy `EventDone`/`EventError` events remain available for compatibility.
  - Cancellation caused by user abort, timeout, or context cancellation is reported distinctly as `canceled`; the TUI shows a status notice instead of a red error.
  - Event consumers now report a protocol failure when a stream closes without a terminal event, instead of treating it as a successful completion.

- **Provider Reliability**
  - OpenAI Responses streams now retry eligible failures reported as stream events.

- **Debugging**
  - Interactive TUI runs now print the one-time pprof server address to the terminal at startup when `--debug` is set; continuous provider debug output remains in `debug.log` via `VIBECODING_DEBUG_LOG_ONLY`.

## v1.1.79

### 💥 Breaking Changes

- **Workflow DSL Migration to JavaScript**
  - Replaced Emacs Lisp-based workflow DSL with JavaScript implementation using goja runtime.
  - Removed `vibeEmacsLispVm` dependency and Elisp evaluator.
  - Provided built-in functions: `agent`, `phase`, `parallel`, `series` for workflow definitions.
  - **Breaking**: Workflow DSL syntax changed from Elisp to JavaScript. Users need to update their workflow definitions accordingly.
  - Preserved existing workflow semantics and API compatibility.

### 🐛 Bug Fixes

- **Channel Run-State Synchronization**
  - Fixed channel (WeChat/Feishu) run-state desynchronization: cancelling a channel run now also aborts the agent (matching the background runtime), so waits that ignore context cancellation can no longer hold the session runtime lock forever and make `/new` report a phantom active run.
  - Root-fixed lost sub-agent terminal events: `AgentManager` now exposes terminal lifecycle listeners, and the channel dispatcher maps each run's root agent to its session so `done`/`error` states of children that outlive the parent event stream (async `subagent_spawn`, run cancellation, forced rotation) are still delivered to observers instead of leaving sub-agents stuck on "running" forever; the external sub-agent sink deduplicates terminal events delivered through both the stream and the listener.
  - Fixed a test-fixture race where channel sub-agent test providers dispatched responses by global call order while the parent follow-up call and the child's first call race; providers now route by request content, making the sub-agent observer tests deterministic.

### ✨ New Features

- **Channel Run Management**
  - Added a channel run watchdog: runs with no agent events for `agent.run_stale_timeout_secs` (default 600s) or exceeding `agent.run_max_duration_secs` (default 4h) are force-stopped and their persisted run state converges to a terminal status.
  - Added the channel `/stop` command, `/new force` and `/clear force` (cancel the active run, wait a grace period, then rotate), a busy hint for non-forced rotation, run-state details in `/status`, and a queued-message notice when a previous message is still executing.
  - Channel rotation no longer blocks on the session runtime lock in the dispatcher fallback path; both rotation paths now share the same try-lock + force semantics.
  - Durable background polling now has a hard cap (`api.backgroundRunMaxSeconds`, default 6h) in both the live and post-restart recovery loops, so a remote run that never reaches a terminal state releases the session runtime lock as `incomplete`.
  - Agent question prompts now also return on context cancellation, so unattended runtimes never block a run forever waiting for an answer.

## v1.1.78

- Background `Idempotency-Key` submissions now record a non-sensitive request fingerprint in existing run events; reusing a key with a different message returns an explicit conflict while compatible retries still reuse the original run, with no schema change.
- Tool execution record reuse now verifies session/turn/provider/tool/argument identity and rejects execution-key collisions instead of reusing a potentially unsafe result.
- Tool result writes are now state-conditional, so late results from an old process cannot overwrite an abandoned or newly recovered record.
- The TUI now discovers non-terminal durable background runs from the shared session database and replays assistant text after the submission boundary when they finish, preserving results across restarts.
- Channels background completion events now retain the canonical assistant entry and a pending-delivery marker; after a dispatcher restart, the next inbound message reconciles the final text/attachments and records delivery to prevent duplicates.
- Restricted channel background tool start/end summaries are now persisted in run events and replayed in order before the final result after a restart.
- Channels now also receive restricted tool status through the existing `ProgressFunc` during live background execution, with run events remaining the reconnect fallback.
- Responses attachment normalization and the WebUI now reject localhost, private, loopback, and link-local HTTPS URLs while retaining provider references for audit.
- Added an optional provider-specific file resolver: Serve only downloads file refs archived in the session, and the WebUI exposes a file attachment download action without proxying arbitrary URLs or refs.
- Added a regression test proving the attachment route accepts an optional non-OpenAI resolver without changing the common Provider interface.
- OpenAI Responses hosted items now use a package-local descriptor registry for capability, resume, and attachment policy; unknown upstream types remain archived without guessed execution or downloads.
- Background Responses `incomplete` runs now preserve partial text, attachments, and `incomplete_reason` instead of being incorrectly converted to `failed`.
- Background poll/recovery now reuses native replay for explicit remote-state invalidation (permission, 404/410, lineage, or expiry); ordinary 429/5xx errors do not trigger fallback, and each local run is replayed at most once automatically.
- Code Interpreter now accepts MothX-private `mothx.maxCalls`/`mothx.timeoutSecs` inside the existing hosted config map; these fields are stripped before upstream requests, quota-limited background results remain `incomplete`, and timeouts cancel the runtime.
- Remote MCP hostnames now receive a confirmatory DNS private-network preflight; only confirmed private/loopback/link-local resolutions are rejected, while DNS failures/timeouts remain allowed and upstream egress remains authoritative.
- Code Interpreter file citations now retain `container_id` provenance and use the OpenAI container-file download endpoint; ordinary file refs retain their existing behavior.
- The WebUI now reads Responses attachment-download capability from `/api/capabilities`; it hides downloads only when the server explicitly reports unsupported, preserving unknown-provider availability.
- WebUI capability loading now degrades independently, so older servers or unavailable capability APIs do not block session and chat data loading.
- `/api/capabilities` now also exposes provider-neutral `attachmentDownload`, so non-OpenAI providers can advertise download support through the optional resolver.
### 🔧 Improvements

- **Responses hosted lifecycle and recovery auditability**
  - Hosted item added/done lifecycle now flows through the provider, agent, Serve, TUI, channels, WebUI, and public SDK; states are available over SSE/transcript and replayed through run events after reconnect.
  - Hosted state projections use a shared field allowlist, scalar checks, and length limits. Interrupted tool execution is reported as `interrupted` instead of an ordinary failure or implicit retry.
  - Tool recovery records whether it was automatic read-only recovery or explicitly user-confirmed; channels use scoped idempotency keys when a platform provides a stable message ID.

### 🧪 Tests

- Added hosted lifecycle fixtures, capability-profile, recovery-audit, cross-entry event-bridge, and race-test coverage.

### ✨ Features

- **Web UI MCP Configuration**
  - Added global MCP configuration editing in Settings and project-level MCP configuration from the active session, using the shared `mcp.json` schema.
  - Supports `stdio`, streamable HTTP, and legacy SSE transports, including command arguments, request headers, environment variables, templates, validation, and atomic persistence.
  - Newly created Serve sessions load the saved project/global MCP configuration and register MCP tools before the agent prompt is frozen.

- **Native OpenAI Responses Web Search**
  - OpenAI Responses providers now expose the native hosted `web_search` capability automatically, without requiring the MothX-local web-search setting.
  - Native provider tools are kept distinct from the configurable local search toggle and are deduplicated when both resolve to the same upstream hosted tool.

- **Large Tool Result Pre-Compaction Summaries**
  - Tool results exceeding the large-result threshold are summarized independently before conversation-wide compaction, preserving file paths, identifiers, commands, errors, decisions, and other continuation-critical facts.
  - Summaries run with bounded parallelism and retry transient rate-limit failures, reducing context pressure while keeping the original tool-result ordering and identity intact.

### 🔧 Improvements

- **Provider Stream Idle Timeout and Automatic Retry**
  - Streaming HTTP clients no longer impose a hard 30-minute wall-clock limit. They now time out only when the upstream stops sending data, so active long-lived SSE streams can continue indefinitely.
  - Agent turns that time out before producing visible output automatically retry up to twice, with progress surfaced to messaging channels and a friendly final error when retries are exhausted.

- **Compaction Timeout and Configuration Cleanup**
  - Compaction no longer uses a separate five-minute deadline; provider streaming timeout and caller cancellation remain authoritative.
  - Removed unused idle-compression settings and UI controls. Compaction now runs in response to context pressure or explicit requests only.

### 🧪 Tests

- Added coverage for stream idle-timeout handling, automatic retry and recovery, large tool-result compaction, rate-limit retries, and the updated compaction behavior.

### ✨ Features

- **Channel Sub-Agent Visibility in the Web UI**
  - Channel-owned sub-agent events are now bridged into the Web UI session runtime, so live progress, tool calls, results, completion states, and transcripts are available through the existing sub-agent views and APIs.
  - Added `/help` to channel commands and synchronized channel sub-agent lifecycle updates without transferring runtime ownership from the channel dispatcher.

### 🔧 Improvements

- **WeChat Message Delivery**
  - Long replies are now split safely at UTF-8 boundaries and include the remaining-delivery count. When the per-message push limit is reached, additional chunks are queued and can be fetched with `/more`.
  - Progress messages share the same delivery budget, and inbound WeChat message IDs are preserved for channel-scoped idempotency and delivery tracking.
  - Truncated HTTP/SSE responses (`io.ErrUnexpectedEOF`) are now treated as retryable provider failures.

### 🧪 Tests

- Added channel sub-agent integration, external sub-agent HTTP, dispatcher lifecycle, MCP editor, session view, WeChat chunking/delivery, and truncated-stream retry coverage.

## v1.1.77

### ✨ Features

- **`disableSamplingParams` Per-Model Compat Flag (Default: On)**
  - Added `compat.disableSamplingParams` (tri-state) to model config. It defaults to on: `temperature`/`top_p` are no longer sent to any model unless the model explicitly opts in with `"disableSamplingParams": false`.
  - Editable in the TUI (`/auth` → model → E. Compatibility → Disable Sampling Params, cycles auto → enabled → disabled) and in the Web UI settings model table (Sampling column, checked = send params).
  - Note: OpenAI-compatible clients that pass `temperature`/`top_p` to the serve API now need the model to opt in for those values to reach the provider.

### 🔧 Improvements

- **Web UI Historical Session Sorting and Timestamps**
  - Session lists are now sorted by last-used time in descending order, with the most recently replied-to session at the top.
  - The Web UI session-management page shows each session's last reply time; the sidebar history keeps the newest-first ordering without displaying an extra timestamp.

- **Sampling Params Suppressed for Thinking/Reasoning Models**
  - Anthropic: `temperature`/`top_p` are now dropped automatically when extended thinking is enabled, matching the API requirement that rejects sampling parameters alongside `thinking`.
  - OpenAI: chat-completions requests using OpenAI-style `reasoning_effort` and Responses-API requests with a `reasoning` block now omit `temperature`/`top_p`, which OpenAI reasoning models reject.

### 🧪 Tests

- Added coverage for sampling-param suppression across Anthropic, OpenAI (chat completions + Responses), and Google providers, including default-drop, explicit opt-in pass-through, and deepseek-format retention cases.

### 🐛 Fixes

- **Web UI Session Mode Updates Stay Responsive**
  - After changing a session's runtime mode or capabilities, the Web UI now applies the authoritative runtime response immediately instead of waiting for the session-list refresh to complete. The local session cache is updated at the same time, and a temporary refresh failure no longer leaves the mode controls blocked or visibly stale.

- **Long sessions stuck permanently after context-window overflow (notably WeChat/Feishu channels)**
  - When a provider rejects a request for exceeding the context window (possible when the token estimate underestimates real usage, e.g. Chinese-heavy chats), the agent now retries once after LLM compaction; if the summarization request itself overflows, it falls back to deterministic truncation (dropping the oldest messages, cutting only at user/assistant turn boundaries) instead of failing every subsequent message with `responses stream failed` until `/new`.
  - The context-guard error path (local estimate exceeds the input budget) uses the same recovery.
  - The truncation is persisted as a compaction entry so channel sessions (which rebuild the agent per message) do not reload the overflowing history.
  - OpenAI Responses API `response.failed` events now parse error details nested in `response.error` (where servers like Kimi put the failure reason) instead of showing only a generic `responses stream failed`; channel sessions also forward compaction/recovery progress to messaging platforms.

### ✨ Features

- **Complete OpenAI Responses Runtime**
  - Expanded `api: "openai-responses"` from basic streaming support into a full Responses runtime: native response-item replay, `previous_response_id` and conversation state modes, reasoning context/mode, prompt-cache controls, service tier, structured output, hosted tools, and tool-call controls are validated against the selected model's compatibility capabilities before requests are sent.
  - Responses are archived as native items and associated with local turns, preserving reasoning, citations/artifacts, tool inputs, and response lineage across session replay. Tool execution is idempotent per response turn, preventing duplicate execution when providers repeat function-call items.
  - Provider `responses.background: true` enables durable remote background Responses runs in Serve. MothX polls and resumes them after restart, executes local function/custom-tool calls, persists lifecycle events and results, and supports run inspection, cancellation, reconnect, and abandonment through the Responses run API.

- **`-P --json` Print-Mode Streaming NDJSON Output**
  - Adds a `--json` flag for use with `-P` (print mode) that streams the response as JSON Lines / NDJSON — one JSON object per line on stdout, so consumers can read events as they arrive instead of waiting for the run to finish.
  - Each agent event becomes its own line: `start` (provider/model/mode), `text_delta`, `think_delta`, `tool_call`, `tool_execution_start`, `tool_execution_end`, `tool_result` (with `name`/`arguments`/`result`/`error`/`diff`), `plan_update`, `usage` (tokens and cost), `context_usage`, `compaction_start`/`compaction_end`, and a terminating `done` or `error` event that signals stream completion. All progress, debug, and diagnostic output still goes to stderr so stdout stays pure NDJSON.
  - Useful for CI, automation scripts, and integration with external programs. To reassemble the assistant text, accumulate every `text_delta` line: `mothx -P --json "summarize" | jq -r 'select(.type=="text_delta").text' | tr -d '\n'`. To inspect the whole stream as typed objects: `mothx -P --json "summarize" | jq -s '.'`.

- **Web Search Availability in Serve Status and Capabilities**
  - The serve API now reflects web search availability from both `serve.json` and app-level `settings.json` in `/api/status`, session capabilities, and default session creation.
  - Web UI tool toggles and status snapshots stay in sync after saving settings or serve config changes.

- **Desktop Release Workflow**
  - Added `.github/workflows/desktop-release.yml` for building and publishing desktop packages on tag push.
  - Supports macOS code signing via `CSC_LINK` (base64 or file path), Windows, and Linux builds with `electron-builder`.
  - Generates SHA-256 checksums and uploads artifacts to GitHub Releases with prerelease detection and auto-generated release notes.

- **New Model: `deepseek-v4-flash-0731`**
  - Added the `deepseek-v4-flash-0731` snapshot to the Gitee and Moark providers. It carries a 1M context window and reasoning support (the max-token limit is published by the vendor).

### 🔧 Improvements

- **Responses Reliability and Retry Handling**
  - Responses stream failures are now classified for the shared provider retry policy rather than failing immediately. Cloudflare HTTP `524` origin timeouts are also retryable, improving resilience for transient upstream and gateway failures.

- **Web UI Settings Polish**
  - Refreshed settings views after saving provider, app, and serve config changes so feature flags and runtime status update immediately.
  - Added tool toggle title hints in the chat composer for clearer discoverability.

- **Desktop Build Hardening**
  - Increased Electron install retry attempts and added mirror fallback (`ELECTRON_MIRROR` → `npmmirror` → default) for CI reliability.
  - Fixed ESM path handling in build scripts and corrected macOS Electron executable path detection.
  - Added `version:set` script to sync `package.json`, `package-lock.json`, and runtime version metadata from the release tag.

- **Serve Session Creation Consistency**
  - Unified web search capability resolution across `getOrCreateSession`, `defaultSessionCapabilities`, and channel runtime status snapshots.

- **Channels Session Picker as Native Select**
  - Replaced the custom session dropdown in the Channels settings with a native `<select>` control, improving accessibility, keyboard navigation, and mobile behavior.

### 🧪 Tests

- Added coverage for web search availability from `settings.json` and serve config in `getOrCreateSession` and status handlers.

### 🐛 Fixes

- **Responses Tool Calls and Channel Session Picker**
  - Deduplicated native Responses function/custom-tool calls within each response turn, so repeated upstream items do not re-run a tool while legitimate identical calls in later turns still execute.
  - Fixed the Channels settings session picker visibility when switching channel configuration.

- **Web UI Chat and Background Runs**
  - Fixed background Web UI runs starting without persisted conversation history. Submitted runs now replay the session before invoking the provider, including after a runtime mode switch.
  - The submit-run request now honors optional `images`, `tools`, and `skills`: images are validated against model input capabilities, `tools` is treated as the authoritative session capability set, and unknown tools or skills return `400`. An explicit `mode` is persisted for later runs.
  - Refreshed sessions now remain busy while a server-side run is queued, running, cancelling, or terminalizing. Lifecycle events received from replay and live WebSocket streams are normalized consistently, so the Stop action and run state remain correct after reconnect.
  - Removed the redundant tool feed from the chat view; tool activity remains available through the session event and tool result views. The composer now shows a running-state placeholder while a run is active.

- **Web UI Settings and Model Picker**
  - Removed the redundant feature-toggle card from the settings overview; feature configuration remains available in Serve Config.
  - Fixed the default-model search selector reopening after an option is selected. The picker now closes reliably before the selection update and prevents focus from reopening it.

## v1.1.76

### ✨ Features

- **Empty Provider Response Detection & Retry**
  - The agent now detects empty responses from providers and automatically retries the request, avoiding dialogue interruptions caused by transient network or upstream issues.

- **vibe-browser v0.1.5**
  - Upgraded the browser automation skill with improved page interaction and screenshot capabilities.

### 🔧 Improvements

- **`insert` Tool Rendering in Web UI and Serve Surfaces**
  - Web UI now renders `insert` tool calls with a dedicated call view showing the target path, structured position (head/tail/before_line/after_line + line number), content size, and `dry_run`/`dedupe`/`create_if_missing` flags.
  - Serve API collapsed-mode tool formatting now renders `insert` diffs (previously only `edit`/`write`); messaging channel progress lines also include the `insert` path.

- **Unified Provider Preset Fallback**
  - Consolidated preset fallback logic across `ResolveKey`, `ResolveProviderHeaders`, and factory to ensure consistent provider detection and header injection behavior across all entry points.

- **Tencent HyPlan: Removed `hy3-preview`**
  - Dropped `hy3-preview` from `tencent-hy-plan` and `tencent-hy-plan-anthropic`; Tencent Cloud plan now only offers `hy3`.

- **Documentation Image Optimization**
  - Converted architecture, comparison, and mode promo images to WebP format, reducing documentation bundle size and improving load times.

### 🐛 Fixes

- **GLM-5.2 and Kimi K2.7 Code Are Text-Only Models**
  - Corrected the capability flags for `glm-5.2` and `kimi-k2.7-code` (including the `kimi-k2.7-code-highspeed` variant, the Fireworks `accounts/fireworks/models/kimi-k2p7-code` and `accounts/fireworks/routers/kimi-k2p7-code-fast` routers, and the routed IDs `moonshotai/kimi-k2.7-code`, `zai/glm-5.2`, `@cf/moonshotai/kimi-k2.7-code`, and `@cf/zai-org/glm-5.2`) across every provider that advertised them as multimodal. These models only accept text input, so their `Input` capability is now `text` only and image/attachment payloads are no longer routed to them. Updated `internal/config/settings.go`, `docs/provider-model-list.md`, and `docs/models.md` accordingly. The `glm-5v-turbo` vision model and other genuinely multimodal models are unchanged.

## v1.1.75

### ✨ Features

- **Output Token Truncation Auto-Recovery**
  - When the model hits the output token limit, the agent automatically retries with an escalated max_tokens cap (up to the model's native output limit), then falls back to a resume-from-suffix recovery loop (up to 3 attempts) that tells the model to continue mid-thought without repeating what was already written.
  - A conservative default output cap of 8192 tokens is used for all known models to avoid excessive token usage; user-explicit max_tokens values are always preserved exactly. Retries and truncation are surfaced as status events in TUI, serve API (SSE), and Web UI.

- **Merged Built-in + Custom Model Lists**
  - Provider model lists now merge built-in presets with user-configured models instead of replacing them entirely. Custom models take precedence by ID; built-in models not configured explicitly remain available with their full preset parameters.

### 🔧 Improvements

- **Legacy Config Migration Removal**
  - Removed the one-time `.vibe` → `.mothx` and `.vibecoding` → `.mothx` auto-migration logic. Project path helpers now live in `internal/config/paths.go` without migration side effects.

- **TUI and Web UI Truncation Status**
  - The TUI shows a warning when a response was truncated by the output token limit, and a status line when an auto-retry is in progress.
  - The Web UI displays retry/status events from the SSE stream in the chat run event list.
  - The serve API reports `finish_reason: "length"` for truncated completions instead of always `"stop"`.

- **`insert` Tool Rendering in Web UI and Serve Surfaces**
  - The Web UI now renders `insert` tool calls with a dedicated call view showing the target path, structural position (head/tail/before_line/after_line + line), content size, and `dry_run`/`dedupe`/`create_if_missing` flags, with a content preview mirroring `write`.
  - Serve API collapsed tool formatting now renders the `insert` diff (previously only `edit`/`write`), and messaging channel progress lines include the `insert` path.

- **Tencent Hunyuan Plan Model List**
  - Removed `hy3-preview` from `tencent-hy-plan` and `tencent-hy-plan-anthropic`; the Tencent Cloud plan now exposes only `hy3`.

## v1.1.74

### ✨ Features

- **Structured Text Insertion Tool: `insert`**
  - Added a dedicated insertion tool for adding content to the beginning or end of an existing UTF-8 text file, or before or after a specific line.
  - Supports boundary newline handling, `exact`/`trimmed`/`line` deduplication, `dry_run` previews, structured insertion metadata, and diffs.
  - Files larger than 32 MiB use streaming insertion with file locking, UTF-8/binary validation, concurrent-modification checks, `fsync`, and atomic rename to protect the original file.
  - Keeps a clear boundary with `edit`: text matching, replacement, and deletion remain `edit` responsibilities; `insert` does not provide match, regex, or occurrence modes.

### 🔧 Improvements

- **Volcengine Doubao Model Update**
  - Removed `doubao-seed-2-0-code` and `doubao-seed-2-0-pro` from AgentPlan / CodingPlan; added `doubao-seed-2.1-turbo`.
  - Added `doubao-seed` thinking format: `reasoning_effort` with `minimal` (no thinking), `low`, `medium`, `high` (default) for Doubao Seed 2.1 / Evolving models. Auto-detected by model ID.

- **npm Publish Proxy Visibility**
  - The npm publish-if-needed script now logs `use [proxy ...]` when it uses `all_proxy`, `https_proxy`, or `http_proxy` (including uppercase variants); proxy credentials are redacted from the log.

### 🐛 Fixes

- **Windows SQLite Session Paths**
  - Fixed Windows drive-letter paths being serialized as an invalid SQLite file URI authority, preventing `invalid uri authority: C:` errors when creating sessions.

## v1.1.73

### ✨ Features

- **MCP PATH-based Command Resolution and Robust Client Lifecycle**
  - stdio MCP server commands no longer require an absolute path; commands are resolved through `PATH` with proper environment merging (case-insensitive on Windows, no duplicates).
  - Added an inbound request queue with backpressure for sampling and notification messages.
  - JSON-RPC response IDs are now validated against request IDs; mismatched responses are rejected.
  - HTTP response body parsing is bounded to 16 MiB; SSE multi-line data payloads are joined with newlines.
  - Client lifecycle uses per-client context with cancellation; `Close` cancels inflight requests and closes idle HTTP connections.
  - Resource and prompt discovery errors (non method-not-found) now fail `ConnectServers` instead of being silently ignored.
  - MCP config files are now written atomically via temp file + rename with `0600` permissions.
  - ACP new-session MCP failures now roll back the persisted session.
  - SSE `messageUrl` values are validated to be `http`/`https`; arbitrary schemes are rejected.

### 🔧 Improvements

- **Unified Session Schema Management**
  - Replaced incremental migration logic (`migrations.go`) with a unified full schema definition in `schema.go`, using `EnsureCurrentSchema()` for idempotent initialization.
  - Implemented robust SQLite connection handling with WAL mode and busy timeout.
  - Added `CloseDatabases()` for proper cleanup on exit and reload, and `OpenStandaloneDB()` for caller-owned database connections.
  - Fixed the cron scheduler goroutine lifecycle with a `WaitGroup` to prevent premature exit.

- **Web UI Approval and Session Cancellation**
  - Cancelling a running Web UI session now aborts its active Agent, including approval waits that have not yet reached the pending queue, preventing sessions from remaining stuck in the running state.
  - Approval requests and terminal decisions are scoped to their session and run, persisted in `session.db`, and unresolved approvals are recorded as cancelled when their run ends.
  - The approval panel automatically selects the first pending approval and clears stale approval state when the queue becomes empty.
  - After refreshing or reopening a running session, the Stop button beside Send can still cancel the server-side run; once termination completes, the session can start a new conversation.

- **Installer Package Versioning**
  - Bumped the npm and PyPI installer packages and all platform-specific npm packages to version `1.1.72`.

- **Web UI Mobile Responsive Adaptation**
  - Sidebar collapses into a mobile drawer (hamburger menu pattern) on screens ≤ 900px, using Svelte-native `matchMedia` store + `{#if}` conditional rendering + `transition:fly`/`fade` animations; overlay and drawer only exist in the DOM when open, preventing click-blocking.
  - Stats page adapts to mobile: KPI grid switches to 2 columns, trend/rank grid stacks vertically, chart padding adjusts for narrow screens, and the recent-requests table renders as a card list.
  - Sessions page converts from table to card list on mobile, with compact metadata rows and inline action buttons.
  - Composer input adapts to mobile: controls wrap naturally without scroll containers (preventing select dropdown clipping), textarea uses 16px font to avoid iOS auto-zoom, and runtime/skill popup panels use `position: fixed` bottom-sheet pattern to prevent screen overflow.
  - AGENTS.md updated with WebUI-specific conventions documenting the Svelte-native mobile approach.

## v1.1.72

### ✨ Features

- **Expanded Project Skill Locations**
  - Project-local skills can now be loaded from `.agents/skills/<name>/SKILL.md`, alongside existing `.mothx/skills`, `.skills`, and `skills` locations.

- **Web UI Chat and Skill Controls**
  - Added a per-session active-skill picker in chat. Selected skills are sent with the completion request and immediately refresh the session context.
  - Added server-side session-run cancellation, so the Web UI Stop action also works after reconnecting or refreshing the page.
  - Streaming failures now emit structured SSE error events and appear in the chat transcript with failed-run status.
  - Added collapsible, syntax-highlighted code blocks with copy buttons in Markdown messages, skill references, and edit previews.

- **SkillHub Installation Targets**
  - The Web UI now lets users select an explicit project skill directory or the global skills directory before installing individual skills or skill sets.
  - Added SkillHub APIs for listing installation targets and replacing a session's active skill set.

### 🔧 Improvements

- **Runtime Sandbox Configuration**
  - Applying Serve configuration updates now refreshes the API server's sandbox manager and every live session's sandbox and tool registry without a restart.
  - Sandbox managers are now isolated by API session work directory, so alternate allowed work directories and their sub-agents retain the correct policy.

### 🐛 Fixes

- **Sandbox Git and Device Compatibility**
  - Git metadata remains visible to sandboxed commands when Git protection is enabled, preserving normal Git operation while retaining one-time Git access handling.
  - Avoided rebinding host `/dev` paths into Bubblewrap, preventing tools such as Git from receiving unusable read-only device files.
  - Corrected Linux `/home` deny-rule normalization so projects located below `/home` are not rejected by the default sandbox policy.

## v1.1.71

### ✨ Features

- **Expanded Provider Model Lists**
  - Synchronized `docs/provider-model-list.md` with `internal/config/settings.go` to reflect the latest model availability.
  - Added significant support for new models across multiple providers including:
    - **OpenAI**: Added `gpt-4o-2024-05-13` variant.
    - **Google Gemini**: Updated model list and counts.
    - **Gitee/Moark**: Added a dedicated section and expanded model list with `glm-5` series, `qwen3.x` series, and `kimi-k2.x` series.
    - **Alibaba Bailian**: Added `qwen3.8-max-preview`, `qwen3.7-plus`, and `glm-5.2` to Token Plan.
    - **Tencent Hunyuan**: Added `hy3` and `hy3-preview` models.
    - **Baidu Qianfan**: Added `Token Plan` subsection with expanded model support (`deepseek-v4`, `glm-5.2`, `kimi-k2.6`, `ernie-5.1`).
    - **Kimi Coding**: Added explicit `ThinkingFormat: kimi` support.
  - Updated the Quick Reference table to reflect accurate model counts and the new `kimi` thinking format.

### 🐛 Fixes

- **Explicit Zero max_tokens Support**
  - Fixed `maxTokens: 0` in model configuration being indistinguishable from an omitted value, which prevented users from disabling the output token limit.
  - Added `fieldSet` tracking to `ModelConfig` so explicitly set zero values are preserved through JSON marshal/unmarshal and correctly propagated to providers.
  - Anthropic provider sends `max_tokens` as `*int` with `omitempty`. Because the Anthropic Messages API requires `max_tokens` and rejects values above the model's output limit, an explicit zero falls back to the default of 16384 instead of omitting the field; OpenAI/Google-style endpoints omit the field and honor the disabled limit.
  - Updated `ResolveMaxTokens` and serve API handler to respect explicit zero and skip the fallback default; negative client-supplied `max_tokens` values are normalized to zero first.
  - Added TUI model editor support to preserve explicit zero max_tokens through the edit state round-trip.

- **Web UI Session History and Failure Visibility**
  - Fixed newly created Web UI chat sessions not appearing in the sidebar/history list immediately when starting from the default session.
  - Added optimistic session-list updates while a new Web UI session is starting, then reconciles with the persisted session list from the server.
  - Web UI task failures now appear directly in the chat transcript with the failure reason, including failed completion requests, session stream errors, and failed run events.
  - Added visual error styling for failed assistant messages so stopped/failed tasks are easier to identify.

## v1.1.69

### ✨ Features

- **Web UI Session Runtime Controls and Approvals**
  - Added per-session runtime controls for switching between `plan`, `agent`, and `yolo` modes without restarting Serve.
  - Added live capability state for browser, web search, delegate, multi-agent, workflows, and A2A master tools, including availability and disabled-reason reporting.
  - Added a Web UI Approval Center for pending bash, file write/edit, delete, and Git access requests, with one-time approval/denial and persistent command/path allow rules.
  - Added approval and tool execution events to the session stream, runtime snapshots, run-event audit records, and reconnect/session recovery handling.

### 🔧 Improvements

- **Kimi K3 Support**
  - Added Kimi K3 to the built-in Kimi and Kimi Coding provider model lists with 1M context support.
  - Added Kimi reasoning-level mapping for `low`, `high`, and `max` reasoning effort values.

- **Web UI and Stats Branding**
  - Added the MothX small favicon to the Web UI, Stats dashboard, and documentation assets.
  - Restored Web UI approval audit history from persisted session run events.

## v1.1.68

### 🐛 Fixes

- **Sandbox Isolation and Policy Consistency**
  - Applied configured sandbox policies to Linux Bubblewrap, including custom binary paths, network access, extra read/write paths, denied paths, environment-variable pass-through, and temporary filesystem size.
  - Isolated OpenAI-compatible API sandbox managers per session work directory, ensuring allowed alternate work directories are correctly mounted and sub-agents inherit the same restrictions.
  - Fixed Channels sub-agents bypassing an enabled sandbox by reusing each session's configured sandbox manager.
  - Prevented configured denied paths from being rebound through additional sandbox path options, and improved sandbox availability error messages.

### ✨ Features

- **SkillHub / ClawHub Marketplace Integration**
  - Added a built-in skill marketplace for browsing, searching, inspecting, viewing files and security evaluations, installing, updating, uninstalling, and activating SkillHub.cn / ClawHub.ai skills from the TUI (`/skillhub`) and the `mothx serve` Web UI.
  - Added a skill marketplace cache and registry factory for extensible market support; serve mode now exposes market, search, detail, install, skill-set, and session activation APIs.
  - The installer validates archive size, path traversal, absolute paths, Windows drive paths, and symbolic links, while protecting hand-written skill directories from being overwritten.

### 🔧 Improvements

- **Sandbox Policy and Git Protection**
  - Added sandbox policy normalization, allow/deny overlap validation, temporary filesystem size parsing, and Bubblewrap capability probing; strict sandbox failures now report their cause instead of silently downgrading.
  - Applied sandbox configuration consistently across CLI, ACP, A2A, Channels, serve API, and sub-agents; the serve API now defaults to sandbox disabled and uses per-session work-directory isolation when enabled.
  - When Git protection is enabled, `.git` metadata is denied by default; Git commands can receive a one-time approval to temporarily access it, preventing ordinary commands from modifying repository internals.
  - Simplified sandbox network configuration and TUI settings, and corrected Linux project-directory and `/proc` mount handling.

### 🐛 Fixes

- **SkillHub Session and Channel Support**
  - Fixed skill installation and activation in the serve Web UI and Channels to use the correct work directory and session state, while ensuring active skills are loaded by the current session and its sub-agents.

## v1.1.67

### ✨ Features

- **Unified Online Installer**
  - Online installation now uses `https://mothx.net/install.sh` on Unix-like systems and `https://mothx.net/install.bat` on Windows.
  - The scripts reuse an existing Node.js installation or install Node.js LTS when missing, then install the latest release with `npm install -g mothx-installer`.

### 🐛 Fixes

- **Corrupt Settings Recovery**
  - Invalid global or project-level `settings.json` files no longer prevent MothX from starting when the malformed file can be backed up successfully.
  - Malformed files are renamed to timestamped backups such as `settings.json.bak_20260715-143000`; name collisions receive a numeric suffix.
  - A warning reports the platform-native absolute backup path. Global failures fall back to defaults, while invalid project settings are ignored without discarding valid global settings.

- **TUI Managed Agent Status**
  - Fixed TUI managed-agent state tracking so main-agent runs in multi-agent, delegate, and workflow modes are marked `running` at turn start and `done` or `error` when the turn finishes.
  - Workflow-mode failures now update the managed agent status to `error` instead of leaving the tab/status UI stuck in `running`.

- **Delegate Sub-Agent Completion**
  - Added regression coverage ensuring the delegate sub-agent tool blocks until the child agent completes and returns the child's final result instead of returning early.

## v1.1.66

### ✨ Features

- **Fuzz Test Targets & Make Target**
  - Added fuzz tests for ESM report parsing (`internal/esm/report_fuzz_test.go`), MCP JSON-RPC message handling (`internal/mcp/mcp_fuzz_test.go`), and utility truncation (`internal/util/truncate_fuzz_test.go`).
  - Added `make fuzz` target that runs every registered fuzz target for a configurable duration (`FUZZTIME`, default `10s`), since Go fuzzing accepts only one package per invocation.

### 🔧 Improvements

- **Per-Model Output Token Limits**
  - Removed the global `maxOutputTokens` setting from `settings.json`. Output limits now always come from the active model's `maxTokens`, avoiding truncation or oversized outputs caused by a one-size-fits-all global cap across providers.
  - Simplified `agent.ResolveMaxTokens` to take only the model; dropped the `MaxTokensSet` gate so built-in model defaults apply automatically without requiring user configuration.
  - Updated CLI/print, ACP server, TUI (`/model` cycling, `ensureAgent`, `?` / BTW help), OpenAI-compatible API (`/compact` and chat completions), AgentFactory, and ESM sub-agent paths to use the new signature.
  - Removed the Max Output Tokens field from the TUI `/settings` Behavior panel; `SaveGlobalSettingsPatch` now strips legacy `maxOutputTokens` keys from existing sparse settings files.
  - Updated `docs/en/configuration.md`, `docs/en/faq.md`, and `README_zh.md` to remove the retired setting; the FAQ now points users at per-model `maxTokens`.

- **Volcengine Plan Default Max Tokens**
  - Lowered the default `MaxTokens` for every model under the `volcengine-agentplan` and `volcengine-codingplan` providers (Ark Code, Doubao Seed 2.0 series, GLM-5.2, Kimi K2.x, DeepSeek V4 Pro/Flash, MiniMax M3/M2.7) to 100K, matching current upstream limits and the CodingPlan model-set note.
  - Corrected the CodingPlan doc note (MiniMax M2.7 is excluded, not M3) and added a `TestVolcenginePlanModelsUseSharedMaxTokens` regression test.

- **TUI Debug Output Cleanup**
  - Interactive TUI runs no longer leak streaming JSON debug lines into the Bubble Tea view while `--debug` is on: debug output still goes to `debug.log` and the pprof server starts as before, but stderr chatter is suppressed via a new `VIBECODING_DEBUG_LOG_ONLY` env var.
  - CLI `--print` mode (and other non-TUI entry points) continues to print `[DEBUG]` lines and pprof status to stderr, and the startup "Debug logging enabled" banner is also limited to print mode.
  - `DebugCompleteResponse` now falls back to a structured string dump when `json.Marshal` fails (e.g. for tool calls that accumulated invalid `json.RawMessage` arguments mid-stream), so malformed payloads never disappear from `debug.log`.
  - `debugpprof.Start` accepts a writer for its log lines; added coverage for the marshal-failure debug path.

- **Test Suite Maintenance**
  - Updated stats dashboard migration expectation to 15 (post-ESM recovery columns).
  - TUI auth-dialog, settings-sparse, and zero-override tests rewritten to exercise `maxContextTokens` instead of the removed `maxOutputTokens` field.

## v1.1.65

### 🔧 Improvements

- **GitHub Release Automation**
  - Added `.github/workflows/release.yml` to automatically build and publish release artifacts when a Git tag is pushed.
  - Workflow builds the Web UI (Node.js 22) and Go binaries (via `make dist`), then creates a GitHub Release with tarballs, `.deb` packages, zip archives, and SHA-256 checksums attached.
  - Pre-release tags (containing `-`, e.g. `v1.1.65-pre`) are automatically marked as prereleases on GitHub; release notes are auto-generated from merged PRs.
- **GitHub npm Packages Publish Workflow**
  - Added `.github/workflows/github-npm-publish.yml` to build and publish the npm installer packages (binary wrappers + the `@scope/mothx` meta package) to GitHub Packages on every tag push, with a `workflow_dispatch` input for manual version overrides.
  - Includes an idempotent `publish_if_needed` check so re-running the workflow against an already-published version skips instead of failing.

### 🐛 Fixes

- **CI npm Package Build Path**
  - Fixed the GitHub npm publish workflow to resolve `package.json` paths correctly when packaging per-platform binary tarballs, preventing publish failures caused by an incorrect working directory.

## v1.1.63

### ✨ Features

- **ESM Automatic Recovery for Interrupted Roles**
  - Added `RecoveryObserver` read-only sub-agent that inspects repository state after an ESM role (worker, critic, or audit) is interrupted by timeout or transport failure.
  - Added `RecoveryObserverTaskPrompt`, `RecoveryReport`, and `ParseRecoveryReport` for structured recovery decision (`resume` / `blocked`).
  - TUI `recoverInterruptedESMRole` converts bounded, recoverable role failures into clean supervisor completions so the next ESM continuation can launch a fresh worker.
  - Timeout-triggered recovery spawns a RecoveryObserver (5 min timeout) to verify repo state and list concrete remaining work.
  - Transport failures (provider errors after built-in retries) are auto-recovered without spawning an observer; a fresh worker retries from current state.
  - DB migration 015 adds `recovery_count` and `recovery_reason` columns to `session_esm_objectives`.
  - `RecoveryLimit = 2` consecutive automatic recoveries permitted; further interruptions pause continuation until `/esm resume`.
  - Recovery state shown in TUI footer (`recover N/2`) and included in steering/worker prompts.
  - Worker progress resets recovery counters on successful continuation.
  - Recovery observer uses the same read-only tool restriction as critic/audit sub-agents.

### 🔧 Improvements

- **TUI ESM Panel & Tool Modal Enhancements**
  - Track `FullThink`, `FullText`, `FullResult`, `LastToolName`, and `LastToolArgs` in agent activity for complete sub-agent activity inspection in the ESM panel.
  - ESM panel now shows `Now / Progress / Next` status with pipeline stage count and remaining work items.
  - Tool modal renders raw assistant/thinking content directly for the main agent; activity timeline entries preserved without truncation.
  - Tool argument keys sorted alphabetically for deterministic display.

### 🐛 Fixes

- **OpenAI-Compatible Provider Tool Argument Parsing**
  - Fixed tool call failures against providers (e.g. Volcengine Ark) that stream tool arguments as raw JSON objects instead of the escaped JSON string returned by the OpenAI API.
  - Introduced `openAIToolArguments` with a custom `UnmarshalJSON` accepting both string-encoded and raw object forms, normalizing to raw JSON.
  - Stream raw argument bytes directly into tool call buffers; marshal back to the OpenAI string form on outbound messages to keep conversation history wire-compatible.
  - Added unit tests covering string, object, null, and streamed tool call round-trip cases.
  - Registered Volcengine Ark as a known provider default and listed it in the provider/model docs.

## v1.1.62

### ✨ Features

- **ESM (Supervisor Mode)**
  - Added `internal/esm` package providing Event State Memory for long-running objectives with persistent state.
  - Added `/esm` command with `edit`, `pause`, `resume`, `clear`, and `budget` subcommands.
  - Registered `get_esm` and `update_esm` tools when ESM objective is active.
  - ESM steering messages injected via `AgentLoopConfig.GetSteeringMessages`.
  - ESM status shown in TUI footer.
  - SQLite-backed storage with `session_esm_objectives` table (migration 010).

- **ESM Completion Review Workflow**
  - Added worker → critic → audit review pipeline for completion candidates.
  - Added `StatusCompleteCandidate` with structured `WorkerReport`/`AuditReport` parsing and validation.
  - Added `completion_review`, `completion_run_id`, `completion_reason`, `blocked_run_id` to Objective schema (migrations 011/012).
  - TUI ESM orchestrates the full review pipeline; only a passing audit marks objective complete.
  - Restricted critic/audit sub-agents to read-only tools and require concrete blockers in reports.
  - Suppressed noisy role-agent lifecycle events in the parent TUI stream for cleaner output.
  - AgentFactory tracks `providerName`/`Vendor` for sub-agent runtime sync.
  - Added `withRuntimeConfig` for flexible factory cloning.
  - Worker reports now accept both `remaining_work` and `missing_work`; any remaining work or blocker rejects a completion claim before critic review.
  - Persisted the current ESM phase, latest worker progress, structured remaining work, and consecutive completion rejection state.
  - Added a three-rejection circuit breaker that pauses automatic continuation until the user runs `/esm resume`.
  - Added a live, scrollable ESM progress panel opened with `Ctrl+E`, including pipeline phase, remaining work, blockers, review details, usage, and current sub-agent activity.

- **Context Compaction Improvements**
  - `/compact` now executes immediately across TUI, channels, and OpenAI API runtimes (was previously deferred).
  - Added `CompactForced` for explicit user-requested compaction that allows summary-only checkpoints when no older history exists outside the recent keep window.
  - Auto-compaction trigger moved before building the next request so plain-text turns cannot miss the trigger point.
  - Switched auto-compaction threshold to percentage-based (80% of context window) via `ShouldCompactPercent`.
  - Fixed session replay to handle summary-only compaction entries where `FirstKeptEntry` is empty.

- **Docker Support**
  - Added `Dockerfile` (Ubuntu default, Debian/Fedora/Alpine variants) with multi-stage build.
  - Added `.github/workflows/ghcr-publish.yml` for CI/CD publishing to GHCR.
  - Added `.dockerignore` for clean builds.
  - Added Docker installation docs to README and getting-started guides (zh/en).

- **Sub-Agent Session Isolation**
  - Added dedicated `sub_session` and `sub_entries` tables for sub-agent, cron, webhook, and ESM worker sessions (migration 013).
  - Added `IsSubAgent` flag to `AgentOptions`; factory automatically routes sub-agents to isolated storage so they no longer pollute the main session list.
  - Cron scheduler, webhook dispatcher, and ESM worker pipeline all opt in to sub-session storage.

### 🔧 Improvements

- **TUI Split-Paste Handling**
  - Disabled bracketed paste by default to prevent TUI freeze when terminals drop the end marker.
  - Improved split-paste Enter deferral: queue Enter only when text was recently typed (within idle delay window), instead of always queueing when buffer is non-empty.
  - Added macOS-specific `console_darwin.go` to keep `WithoutBracketedPaste` where bracketed-paste end markers are unreliable.
  - Removed `WithoutBracketedPaste` from generic Unix (`console_unix.go`) now that the input queue handles split pastes without disabling bracketed paste.
  - Added tests for split-paste coalescing after first-line flush and deferred Enter submit.

- **Web UI Sidebar Fixes**
  - Fixed sidebar: auto-hiding scrollbar for history list, flex-shrink fixes for layout stability.

- **AgentFactory Enhancements**
  - AgentFactory now tracks `providerName` and `Vendor` for sub-agent runtime synchronization.
  - Fix usage stats provider name extraction when `Vendor` is empty.

- **Serve API Security & Hardening**
  - Default listen address changed to loopback (`127.0.0.1:8080`), default mode changed to `agent`, sandbox enabled by default.
  - Public (non-loopback) listen now requires Bearer token auth unless `--unsafe` is passed.
  - Added symlink-safe `IsWithinPath` helper; work directory resolution and `allowedWorkDirs` checks reject symlink escape.
  - Persisted session working directories are re-validated on load to prevent stale-path escapes.
  - Sessions are pinned during request handling to prevent idle-eviction races; added locking to `Touch`/use counters to fix concurrent list/evict data races.

- **Sandbox Cleanup**
  - Added `CommandCleanupProvider` interface; macOS Seatbelt sandbox now cleans up temporary profiles after each command exits.
  - Bash tool invokes sandbox cleanup on both synchronous and asynchronous command paths.

- **Cron Scheduler Reliability**
  - Added atomic `ClaimDue` in the SQLite cron store to prevent duplicate job runs across scheduler instances.
  - Tracked in-memory claims to avoid overlapping ticks for the same job.

- **A2A Task Cancellation**
  - Registered per-run cancel so `tasks/cancel` propagates to the executor context.
  - Introduced `TaskStore.Finish`/`Cancel` helpers and added terminal-state tests.

- **Stats Dashboard Heatmap**
  - Replaced the 30-day bar chart with a 7-day / 2-hour bucket flame-style heatmap for a more intuitive view of usage intensity.

### 📚 Documentation

- Removed stale `docs/proposal/codex-goal-mode.md`.
- Added `docs/proposal/enable-supervisor-mode.md`.
- Updated configuration docs to reflect new `/compact` immediate execution and summary-only checkpoint behavior.

## v1.1.61

### ✨ Features

- **Per-Session Tool Capabilities**
  - Added `x_tools` extension to `/v1/chat/completions` for enabling webSearch, browser, a2aMaster, delegate, and multiAgent per session.
  - Added `GET /api/capabilities` and `GET/PATCH /api/sessions/{id}/capabilities` APIs for querying and updating session tool toggles.
  - Added `session_capabilities` persistence table (migration 007) in `sessions.db`.
  - Added CLI flags `--web-search`, `--browser`, `--enable-a2a-master` for serve mode.
  - Added `webSearch`, `browser`, `a2aMaster` fields to `serve.json` config.
  - Web UI session tool toggles in composer bar with PATCH to capabilities API.
  - Per-session settings injection for `webSearch` via `settingsForSession`.
  - Added `x_session_id` + `x_working_dir` cwd conflict detection (HTTP 409).
  - Added `/api/sessions?scope=all|active` and `/api/sessions/active` endpoints.
  - `/mode` and `/delegate` commands now persist capability changes per session.

- **Session Streaming & Stats Dashboard**
  - Added SSE-based session streaming for real-time chat updates (`session_stream.go`).
  - Added sequenced message/event replay for cursor-based streaming.
  - Added `/api/stats/` endpoints (summary, timeseries, by-provider, by-model, recent).
  - Track session running state and publish run/capability events to stream.
  - Added cache read/write tokens to usage tracking.
  - Web UI: SSE streaming in Chat view, Stats dashboard view, Channels/Logs settings.
  - Added `WorkingDir` → `DefaultWorkDir` rename in serve config.
  - Added legacy config dir normalization for session/skills dirs.

- **Run & Capability Event Tracking**
  - Added `session_run_events` and `session_capability_events` tables (migration 008).
  - Record run lifecycle events (started/finished/failed/canceled) for every chat completion.
  - Record capability change events for `/mode`, `/delegate`, `x_tools`, and PATCH API.
  - New endpoints: `GET /api/sessions/{id}/run-events`, `GET /api/sessions/{id}/capability-events`.
  - Web UI displays recent run and capability events.
  - Added `make serve` Makefile target.

- **Transcript SSE Events for Streaming**
  - Added `x_transcript` field to `ChatCompletionRequest` for enabling transcript-mode streaming.
  - When enabled, streaming handler emits `event: transcript` frames (`assistant_delta` and `message` types) instead of legacy `tool_status` events.
  - Web UI sends `x_transcript:true` and routes transcript events through shared `upsertTranscriptMessage` path.
  - Refactored streaming handler to branch on transcript flag with helper functions for building transcript toolCall/toolResult entries.

- **Embedded Web UI Assets**
  - Web UI assets are now embedded in the binary via `go:embed`, no longer requiring dist files on disk.
  - Added `ui` package with `DistFS()` and `fs.FS` abstraction for both embedded and override paths.
  - `--web-ui-dir` flag still supported for overriding embedded assets.

- **External Bind Address via --port**
  - `--port` now accepts full addresses (e.g. `0.0.0.0:8080`).
  - Removed `displayListenAddr` rewrite that overrode `0.0.0.0` to `127.0.0.1`.
  - Added `mothx serve --unsafe` to disable auth and expose loopback/default listens on all interfaces for the current process.

- **Web UI Keyboard Shortcuts & Pagination**
  - Sidebar: Cmd/Ctrl+K to focus search, Shift+Cmd/Ctrl+K for new chat.
  - Platform-aware shortcut labels (macOS vs other), Escape clears search.
  - Sessions view: paginated list (25 per page) with page navigation controls.

- **WeChat QR Login API & Channels Settings UI**
  - Added WeChat QR login API endpoints (login status, QR proxy, base64 mode).
  - Added `wechatLoginSession` for managing QR scan flow state.
  - Rewrote Channels.svelte with full WeChat QR login flow (polling, display, error handling).
  - Added Feishu config form (appId/appSecret/workspace/allowedUsers) and WebSocket channel toggle.
  - Added `ProviderSettings.svelte` wrapper and comprehensive i18n strings for channel settings.
  - Dispatcher nil-checks before starting platforms.

- **Sub-Agent Detach & Rule Guard Fix**
  - Added `DetachChild()` to `AgentManager` to remove child from parent's active list while retaining the child agent for later inspection.
  - Added `HasRunning()` to `AgentManager` to check if any agent is actively executing.
  - Changed `DelegateSubAgentTool` to use `DetachChild` instead of `Destroy` so completed delegated children remain inspectable via handle.
  - Delegate result now returns handle for tracking delegated child agents.
  - Fixed `/rule` command guard to use `HasRunning()` instead of `Count() > 0` so rule changes are allowed when only completed retained agents exist.

- **Cron Store Migration to SQLite**
  - Replaced `FileCronStore` (cron.json) with `SQLiteCronStore` (sessions.db) for reliable, transactional cron job persistence.
  - Added `SessionScopedStore` to bind cron jobs to sessions with per-session isolation and automatic workDir inheritance.
  - Added `--cron` CLI flag as independent option (separate from `--multi-agent`).
  - Cron now enabled by default in serve mode without requiring multi-agent.
  - Scheduler attaches scheduled local runs to existing sessions when `SessionID` is set.
  - Added `cron_jobs` table migration in sessions.go.
  - Cron tool supports `findJob` by name (with ambiguity detection) for enable, disable, delete, and run actions.
  - Dispatcher lazily initializes `AgentManager` for cron-only sessions.

- **Serve Settings Hot-Reload & Workflows Toggle**
  - Added `Server.ApplySettings()` to hot-reload provider/model after settings save.
  - Added `workflows` session tool option and feature flag in serve.
  - Added `nearestExistingBrowseDir` fallback when default work dir is missing.
  - Refactored truncation to `util.TruncateWithSuffix` (UTF-8 safe).

- **System Prompt Rename to MothX**
  - Renamed system prompt identity from VibeCoding to MothX.

### 🔧 Improvements

- **Web UI Settings Expansion**
  - Added `ListEditor` reusable component for editing string lists in settings.
  - Expanded `AppSettings` with full form-based editor for defaults, web search, context files, compaction, sandbox, retry, approval, and provider config.
  - Expanded `ServeConfig` with full form-based editor for features, API, cron, memory, security, agent, hooks, channels, and lobster mode settings.
  - Web UI: sessions table fixed columns with ellipsis layout.
  - Web UI: skill_ref and workflow_lint tool call/result display.
  - Web UI: simplified WeChat QR to open-in-new-tab instead of embed.
  - Web UI: `resetSelectedModelToDefault` on session switch and settings save.
  - Web UI: workdir settings refresh after save, cleaner restrict logic.
  - i18n: added zh/en strings for workflow and skill_ref tools.

- **Web UI Internationalization & Theme Support**
  - Added a complete i18n system for the Web UI with Chinese/English language switching.
  - Added a preference controls panel (`PreferenceControls`) for adjusting language and theme.
  - Replaced all hardcoded strings across views and components with translation keys.
  - Added a CSS variable-driven theme system supporting Dark/Light theme switching.

- **Web UI Tool Calls & Plan Card Rendering**
  - The Web UI chat interface now renders tool calls, tool results, and plan cards.
  - Tool calls are displayed as running/completed status chips; tool results are collapsible (summary shows first line, click to fetch full output on demand).
  - Plan tool invocations render as a live-updating todo checklist.
  - Backend added `/api/sessions/:id/tool-results/:callId` endpoint for lazy-loading full tool output.
  - `ListActiveSessions` now also returns historical sessions so the Sessions page shows all persisted conversations.

- **Richer Tool Status Streaming in Serve Mode**
  - SSE streaming events now carry richer tool status information, enabling the frontend to display real-time tool execution progress.
  - Tool status events include tool name, arguments, and execution results.

- **Debug Mode pprof Server**
  - Added `--debug` flag to start a local pprof profiling server across all entry points (CLI, TUI, Serve, ACP, A2A).

- **Speedtest Command**
  - Added `vibecoding speedtest` CLI subcommand for testing model response speed.

- **New StepFun Vendor Support**
  - Added `stepfun` vendor with Base URL `https://api.stepfun.com/step_plan/v1` using OpenAI-compatible protocol.
  - Added `step-3.7-flash` model with 256K context window and multimodal (text + image) input support.

- **Multimodal Image Input**
  - Serve mode now supports multimodal (image) input; images can be uploaded via API for conversations.
  - Improved session persistence to correctly store multimodal messages.

- **Serve init-config Subcommand**
  - Added `mothx serve init-config` subcommand for initializing global and project-level `serve.json` configuration.

- **TUI Input Queue On-Demand Start**
  - Input queue ticker now starts on demand and stops when idle, reducing unnecessary CPU usage.

- **TUI Backspace/Delete to Remove Auth Models**
  - Added Backspace/Delete shortcut in the auth dialog model list to delete a selected model entry.
  - Action rows like `+ Add Model` and `Done` are excluded from deletion.

- **Split-Paste Coalescing Configurable**
  - Split-paste event coalescing is now configurable via test parameters, facilitating unit test verification.

### 🔒 Security

- **Browse API Restriction**
  - Browse API is now restricted to `allowedWorkDirs` whitelist directories, rejecting out-of-bounds access.
  - Auth requests without tokens are now rejected to prevent unauthorized access.

- **Code Scanning Fix**
  - Fixed a potentially unsafe quoting issue (Code Scanning Alert #3).

### 🔄 Refactors

- **Merged Gateway & Hermes into Unified Serve Mode**
  - Removed `internal/gateway` and `internal/hermes` packages, merged into the unified `internal/serve/` architecture.
  - Removed `gateway`/`hermes` subcommands from CLI entry points.
  - Added `internal/serve/openaiapi` (OpenAI-compatible API runtime), `internal/serve/channels` (message channel dispatcher), `internal/serve/ws` (WebSocket channel runtime).
  - Removed Hermes built-in terminal WebSocket client.

- **WebUI Component Split**
  - Split monolithic `App.svelte` into separate components, views, and lib modules for improved maintainability.

### 📦 Dependencies

- Bumped `golang.org/x/image` from v0.36.0 to v0.41.0.

## v1.1.60

### ✨ Features

- **Unified Serve Mode with Web UI**
  - Added `mothx serve` CLI command to start a unified server exposing OpenAI-compatible APIs, a Web UI management panel, and messaging channels (WeChat/Feishu) simultaneously.
  - Added `internal/serve/` package to unify Serve, Channels channel, and Web UI configuration and runtime management.
  - Configuration via `serve.json` (global `~/.mothx/serve.json`, project `.mothx/serve.json`), supporting Serve, channels, Web UI, Cron, Memory, Security, Hooks, and Agent settings.
  - Built-in Svelte Web UI panel with Dark theme, health check, channel status, config editor, settings editor, and chat interface with SSE streaming.
  - Web UI now includes full management APIs: `/api/status`, `/api/sessions`, `/api/cron`, `/api/memory`, and `/ws/logs` for real-time log streaming.
  - WebSocket runtime mounted at `/ws`, reusing Channels event protocol for real-time communication.
  - Cron API supports CRUD operations with scheduler integration.
  - Serve SessionPool now has List/Delete management interfaces.
  - Added `--web-ui-dir` CLI flag to override the Web UI static assets directory.
  - Added Lobster mode (`--lobster`) that auto-enables yolo mode, disables sandbox, and turns on sub-agents.
  - Serve now supports an `ExtraRoutes` hook for Serve mode to inject custom API routes (`/api/serve/config`, `/api/settings`, `/api/channels`).

- **New Vendor Support**
  - Added Huawei Cloud vendor (`huawei`, `huawei-plan`) with 13 models total, including standard and Plan reasoning modes.
  - Added Moore Threads vendor (`mthreads-plan`) with GLM-4.7 model (1M context).
  - Added Tianyi Cloud vendor (`ctyun-plan`) with 3 models including GLM-5-Turbo.
  - Added JD Cloud vendor (`jd-plan`) with 10 models including JoyAI-LLM-Flash.
  - Added Kimi-K2.5 and MiMo-V2.5-Pro to Gitee/Moark providers; fixed JD Plan config with missing models.

### 🐛 Bug Fixes

- **TUI Split Paste Event Coalescing**
  - Some terminals split pasted text into separate key events. Added idle detection to wait for a quiet period before flushing the input queue.
  - Split paste events are now coalesced into a single paste when Enter appears within the stream followed by more text.
  - Extracted `handleInputSubmit()` for cleaner Enter key handling.

- **Legacy `VIBECODING_DIR` Handling**
  - `ConfigDir()` now falls back to the default `.mothx/` path when `VIBECODING_DIR` is set to the legacy default `~/.vibecoding`, avoiding an unintended override of the new config directory.
  - `ConfigDirOverridden()` no longer reports a custom override when `VIBECODING_DIR` equals the default legacy path.
  - The stats CLI now reads `sessionDir` from `config.LoadSettings()` instead of calling `platform.SessionDir()` directly, ensuring it respects the configured session directory.

### 🧪 Tests

- Added `TestConfigDirIgnoresLegacyDefaultEnvDir` and `TestConfigDirHonorsCustomLegacyEnvDir` to verify `ConfigDir` correctly ignores or honors `VIBECODING_DIR` based on whether it matches the legacy default.
- Added `TestLoadSettingsWithLegacyDefaultEnvCreatesMothXConfig` to verify settings migration creates `.mothx/` config when `VIBECODING_DIR` points to the legacy default.
- Added `TestOpenStatsDBUsesConfiguredSessionDir` to verify the stats command resolves the session database path from settings.

## v1.1.59

### ✨ Features

- **Tool Selection Rules in System Prompt**
  - Added a "Tool Selection Rules" section to the agent system prompt, instructing the model to prefer dedicated tools (`read`, `ls`, `grep`, `find`) over `bash` for file inspection and discovery.
  - Explicitly discourages running `cat`, `sed`, `awk`, `grep`, `find`, `ls`, `pwd` via `bash` when equivalent dedicated tools exist.

- **Directory Migration to `.mothx/`**
  - Install scripts (`install.sh`, `install.ps1`) now default to `~/.mothx/` (was `~/.vibecoding/`).
  - Added `MOTHX_INSTALL_DIR` env var; `VIBECODING_INSTALL_DIR` remains as a legacy fallback.
  - Uninstall checks both old (`~/.vibecoding/`, `./.vibe`) and new (`~/.mothx/`, `./.mothx`) directories for backward compatibility.
  - npm postinstall scripts and README updated to reference `~/.mothx/settings.json`.

### 🔧 Improvements

- **Bash Non-Interactive Subprocess & Process Group Kill**
  - Bash tool subprocesses now run in non-interactive mode: stdin is set to empty (`read` sees EOF instead of blocking), and non-interactive env defaults are injected (`GIT_TERMINAL_PROMPT=0`, `GIT_ASKPASS=true`, `SSH_ASKPASS=true`, `SSH_ASKPASS_REQUIRE=never`, `SUDO_ASKPASS=true`) unless the user has explicitly set them.
  - On Unix, `Setsid` gives the shell its own session; cancellation kills the entire process group via `kill(-pid)` so auth helpers and grandchildren do not linger.
  - Added `killCommandProcess` helper shared by `BashTool` and `JobManager` for unified process termination.

- **TUI Auth Dialog Refactor**
  - Auth input fields (API key, provider ID, model name, etc.) now use `SetMaxLines(1)` instead of `SetMaxLines(3)`, enforcing single-line input for credential and identifier fields.
  - Introduced `newAuthInput()` helper to centralize editor creation, reducing duplication across `auth_dialog.go`, `auth_model.go`, `auth_provider.go`, and `auth_settings_top.go`.
  - Removed redundant `editor` imports from files that now use the helper.

- **Tests**
  - Added `TestAuthAPIKeyInputStaysSingleLine` to verify auth input does not wrap into multiple lines.
  - Added `TestLoadSettingsCreatesMothXConfigDir` to verify settings creation uses `.mothx/` and does not create `.vibecoding/`.

## v1.1.58

### 🔧 Improvements

- Renamed npm platform binary packages from `mothx-*` to `mothx-installer-*` for consistent naming with the root `mothx-installer` package.
- Renamed the PyPI installer package from `vibecoding-installer` to `mothx-installer`; the Python wrapper now exposes `mothx` as the primary command while keeping `vibecoding` as a compatibility alias.

## v1.1.57

### ✨ Features

- **Image Preprocessing & Multimodal Enhancements**
  - Unified image preprocessing pipeline with metadata propagation across the tool chain.
  - Added image crop support, browser screenshot preprocessing, and OpenAI `detail` parameter passthrough for `auto`/`low`/`high` quality control.
  - Image output-size enforcement with provider-specific hints and coordinate mapping for bounding-box annotations.
  - Added Qwen-specific 28px patch image token estimation and multi-image accumulation for accurate token accounting.
  - Added `/paste-image` command with `Ctrl+R` preview support.

- **Stats Dashboard Improvements**
  - Added share button, token trend chart, and overall UI improvements.
  - Added 2.5h time bucket grouping and filtering on the recent requests page.

- **Auto-Open Auth Dialog on First Run**
  - The auth dialog now opens automatically on first run when no provider is configured.

- **MothX npm rename transition**
  - Added the new `mothx-installer` npm package as the forward-looking installer.
  - Kept `vibecoding-installer` as a compatibility package for this release, with migration notices pointing users to `npm install -g mothx-installer@latest`.
  - Renamed npm platform binary packages from `vibecoding-installer-*` to `mothx-installer-*`.

### 🔧 Improvements

- `MaxTokens` now resolves from model defaults and is clamped to the context window size.
- Added compaction timeout and summary token cap settings.
- Command suggestions and `/mode` / `/agent` descriptions clarified to avoid confusion.
- Added HTTP 500 to retryable status codes for provider requests.
- Updated `vibe-browser` to v0.1.3, removed local replace directive.
- Default settings file is now written more sparsely, omitting unset fields.

## v1.1.56

### ✨ Features

- **Interactive Sessions Dialog**
  - `/sessions` now opens an interactive picker dialog with Up/Down navigation, Enter-to-switch, `n` for a new session, and `d` for delete. Existing `/sessions ls`, `/sessions set <id>`, `/sessions clear`, and `/sessions del <id>` commands remain available.
  - TUI startup defers session creation until the first user message is sent, while `--continue`, `--resume`, `--session`, and `/sessions set` still bind to existing sessions.
  - Continuing or switching sessions in the TUI prints the loaded session history into normal terminal scrollback.

- **Stats Web Dashboard**
  - `mothx stats` starts a web dashboard on `127.0.0.1:7878` with charts and filtering.
  - Pure HTML/CSS/JS dashboard — no external dependencies. Charts drawn on `<canvas>`.
  - Displays overall summary (requests, tokens, cost, duration), time-series charts, per-provider/model breakdowns, and a paginated recent requests table.
  - Filters by time range (today/week/month/all), vendor, and protocol.
  - `mothx stats --cli` prints the same statistics directly in the terminal.
  - `mothx stats --db <path>` opens an alternate sessions.db.

- **Stats Dashboard: Protocol + Vendor Split**
  - The "Provider" column in the stats dashboard has been semantically split into **Vendor** (the company/provider name) and **Protocol** (the API protocol, e.g. `openai-chat`, `anthropic-messages`, `google-gemini`).
  - Added `Provider.API()` to the provider interface so the protocol type is recorded alongside the vendor name in `request_stats`.
  - New filter dropdowns for Vendor and Protocol; pie chart and table now show both dimensions.
  - Schema migration 006 adds the `protocol` column to `request_stats` (backfilled with empty string for existing rows).

- **LongCat Provider Support**
  - Added the `longcat` vendor adapter, supporting both OpenAI-compatible (`https://api.longcat.chat/openai`) and Anthropic-compatible (`https://api.longcat.chat/anthropic`) endpoints.
  - Registered two default providers in settings: `longcat` (OpenAI format, `LONGCAT_API_KEY`) and `longcat-anthropic` (Anthropic format, `LONGCAT_ANTHROPIC_API_KEY`).
  - Default model `LongCat-2.0`: 1M context window, 128K max output tokens.
  - TUI auth dialog offers selectable base URLs for OpenAI vs Anthropic format under the `longcat` provider.

- **Inline `<think>` Reasoning for OpenAI-Compatible Models**
  - Added a `parseReasoningInContent` model compat flag for OpenAI-compatible providers. When enabled, reasoning emitted inline in the content stream and wrapped in `<think>...</think>` tags is extracted and surfaced as thinking deltas instead of regular text.
  - The streaming parser correctly handles tags split across multiple SSE chunks and treats dangling partial tags as literal text at stream end.

- **Auth V2 Settings Tracking**
  - Added `fieldSet` tracking to `ProviderConfig` and `ModelConfig` via custom `UnmarshalJSON` implementations, enabling detection of explicitly set JSON fields for auth V2 merge behavior.
  - Custom `Settings.UnmarshalJSON` handles the map-style `providers` key without requiring struct field changes.

- **Project-Level Bash Auto-Approval Rules**
  - `allow.json` now supports `bashCommands` (exact match) and `bashPrefixes` (prefix match) for project-level bash auto-approval in agent mode.
  - The approval dialog offers "Always Allow Exact Command" and "Always Allow Command Prefix" options that persist rules to `.vibe/allow.json`.
  - Settings-level `bashBlacklist` takes precedence over project allow rules (blacklisted commands always require approval).
  - `autoEdit` in `allow.json` now defaults to `true` when no file exists, matching the typical developer workflow.

- **Full Settings Dialog via `/settings`**
  - `/settings` now opens a structured root menu instead of jumping directly into the provider list. Categories: Providers, Defaults, Behavior, Web Search, Context Files, Status Line, Compaction, Sandbox, Paths, Retry, and Approval.
  - Each top-level setting group has its own sub-menu with editable fields, boolean toggles, and list editors.
  - Top-level setting edits use `SaveGlobalSettingsPatch()` to update only the affected JSON key, preventing unrelated defaults from being expanded into `settings.json`.

- **Interactive Approval Dialog**
  - Replaced the inline "y/n" approval prompt with a dedicated dialog supporting ↑/↓ navigation, Enter to select, y/n shortcuts, and Esc to abort.
  - Approval dialog shows structured details per tool type: bash commands display with timeout/async metadata; edit/write show wrapped argument summaries.
  - The footer alert now reads "! APPROVAL REQUIRED: ↑/↓ Enter" to reflect the new interaction model.

### 🔧 Improvements

- Extracted ~1000 lines of embedded dashboard HTML from `internal/stats/dashboard.go` into `internal/stats/dashboard.html`, loaded via `go:embed`.
- Stats are recorded automatically by the agent loop after every LLM call. The stats server calls `session.ApplyMigrations()` on open to ensure the `request_stats` table exists.
- Updated Volcengine provider: added `agentplan` and `codingplan` vendors, unified gitee/moark adapters, and removed the `seed` vendor.
- Updated PyPI build with venv isolation (`.venv-build`) to decouple PyPI builds from system Python.
- Extracted `bashCommandArg()` helper to support both `command` and `cmd` argument keys consistently across the approval path.
- Refactored TUI Esc handling into `abortPendingRequest()` to properly clean up approval and question state.
- Fixed stale `ParamField` / `ParamFieldKey` carry-over when navigating auth dialog views; toggles and submenus no longer leave input mode active.
- Fixed indentation in default provider config model slices.
- Added tests for auth dialog and config field tracking.

## v1.1.54

### ✨ Features

- **Multi-Workspace Session Isolation in Serve**
  - Isolated default HTTP API sessions by work directory (`workDir`) rather than sharing a single global default. Multiple workspace clients no longer share fallback session history.
  - Added `OpenByIDExact` to load session metadata and reconstruction info directly by exact session UUID, ignoring current working directory constraints.
  - Serialized concurrent session creation inside the HTTP API server to safely handle rapid successive calls and prevent duplicates.
  - Improved `/sessions del` slash command to support prefix matching for session IDs and prevent deleting the currently active session.
  - Preserved the serve session slot on `/clear` while cleanly resetting all messages in the session manager.

- **PyPI Installer Packaging**
  - Added a PyPI package wrapper for `vibecoding-installer` that exposes the legacy `vibecoding` console command and ships platform-specific wheels with embedded native binaries.
  - Added `make pypi-*` release targets plus version-sync and wheel-build scripts, mirroring the npm release workflow while using pip's native platform wheel selection.
  - Updated installation and release documentation with `pipx install vibecoding-installer`.

### 💅 Improvements

- **Reliable Fallback Tool Call ID Generation**
  - Switched the fallback tool call ID generator to use a process-wide atomic counter combined with high-precision unique timestamps. This prevents Anthropic/OpenAI schema validation errors under heavy concurrent tool-calling loads.
  - Updated model lists and default configs for several providers, specifically resolving Gemini-specific tool-calling constraints.
  - Preserved customized model parameters in the TUI Auth Dialog on save instead of resetting them to vendor defaults.

### 🐛 Bug Fixes

- **Thinking Level Normalization**
  - Added a normalization step for provider `thinkingLevel`. If the value is empty or invalid, it gracefully falls back to `medium` instead of silently disabling thinking, ensuring reasoning models perform correctly by default.


## v1.1.53

### ✨ Features

- **Embeddable agent: host-provided external tools**
  - Added a public `agent.ExternalTool` interface so embedding applications can expose their own controlled capabilities to the agent alongside (or instead of) the built-in coding tools.
  - Added `ExternalToolResult` (text/error + optional rich `Contents` blocks) and the optional `ExternalToolPromptInfo` interface for contributing system-prompt hints (`PromptSnippet`, `PromptGuidelines`).
  - Added `Builder.WithExternalTools(...)` to register custom tools and `Builder.WithoutBuiltinTools()` to disable all built-in tools, enabling an agent that may only use host-provided tools.
  - External tools are wired through the internal factory via an `externalToolAdapter`, and the internal package now builds from public `Builder` config through `CreateFromPublicOptions`.
  - Added a `bootstrap` package: external modules blank-import `github.com/oschina/mothx/bootstrap` once to register the internal builder and provider resolution hooks (since internal packages cannot be imported directly).

### 💅 Improvements

- **Configured provider models honored end-to-end**
  - Threaded a `ModelID` field through the public and internal `ChatParams` so the selected model flows all the way to the provider request.
  - OpenAI- and Anthropic-compatible providers now resolve their model list and `compat` flags from the provider config when present, falling back to built-in defaults otherwise.
  - Provider factories are now registered through `init` hooks so `ResolveProvider` can construct providers by name via the global registry, with a simplified fallback chain that errors on an unsupported `api`.

- **Provider guide documentation**
  - Added a provider guide (`docs/en/provider-guide.md`, `docs/zh/provider-guide.md`) covering provider/vendor configuration.

- **Bash execution ergonomics**
  - Reduced the default synchronous `bash` timeout to 45s, kept `async=true` for background jobs, and clarified `timeout=0` as an explicit no tool-level deadline.
  - Updated `bash` guidance to steer long-running services to `async=true` and call out network probes and other commands that often need an explicit timeout.
  - In the TUI, tool execution now shows a separate "running" line before the final result line, so long commands are visible while they are still in flight.

- **Internal module split**
  - Split agent, TUI, and command files into focused modules (agent approval/context, TUI paste/render, session/statusline commands) for maintainability, with no behavior change.

### 🐛 Fixes

- **Custom provider auth flow**
  - Fixed the custom provider authentication flow to advance correctly from the API key step to the models step.

## v1.1.52

### 💅 Improvements

- **Provider HTTP/1.1 fallback option**
  - Added `providers.<name>.forceHTTP11` to disable HTTP/2 for a provider HTTP client.
  - This can help with proxies or API gateways that occasionally reset HTTP/2 SSE streams with errors such as `stream ID ... INTERNAL_ERROR`.

- **Retry early provider SSE read failures**
  - OpenAI-compatible, Anthropic, and Google streams now honor the configured `retry` settings when a transient stream read error occurs before any visible output is emitted.
  - HTTP/2 `INTERNAL_ERROR` stream resets are now classified as retryable network errors.
  - Once text, thinking, tool calls, or usage have been emitted, stream read errors still fail immediately to avoid duplicate output.

- **Removed embedded rg/fd binaries — switched to pure-Go SDKs**
  - Replaced the embedded `rg` binary with the [`go-ripgrep`](https://github.com/startvibecoding/go-ripgrep) packages. The `grep` tool now runs ripgrep-compatible search in-process as pure Go, without system `grep` fallback.
  - Replaced the embedded `fd` binary with the [`go-fd`](https://github.com/startvibecoding/go-fd) SDK (`gofd.Find()`). The `find` tool now runs fd-compatible file discovery in-process as pure Go, without system `find` fallback.
  - Deleted the entire `internal/vendored/` package (embed files, binary extraction, `RgPath`/`FdPath`/`Ensure` helpers) and all 12 platform-specific `rg`/`fd` binaries (~42 MB).
  - Removed `scripts/prepare-vendored.sh`, `scripts/extract-vendored-tool.sh`, `scripts/download-ripgrep.sh`, `scripts/download-fd.sh`, and the `pkgs/` directory (cached tarballs).
  - Removed `prepare-vendored` and `test-vendored` Makefile targets; `build`, `build-all`, and `test` no longer depend on binary extraction.
  - The `bash` tool no longer injects `~/.vibecoding/bin` into `PATH`, since there are no extracted binaries to expose.
  - Output format remains line-oriented for `grep` and `find`; invalid roots and search setup errors are reported directly as tool errors.

- **FreeBSD Builds & Packaging**
  - Added FreeBSD `amd64` and `arm64` to the build matrix (`make build-freebsd`), tarball distribution (`make dist-freebsd`), and the full `make dist` / `make build-all` flows.
  - Added FreeBSD platform npm packages (`vibecoding-installer-freebsd-x64`, `vibecoding-installer-freebsd-arm64`) as optional dependencies, with platform detection in the npm wrapper and `install.sh`.
  - FreeBSD uses the pure-Go `grep`/`find` implementations and falls back to the no-op sandbox, since bwrap/seatbelt are Linux/macOS only.

- **Embedded BusyBox for Windows**
  - Embedded `busybox32u.exe` and `busybox64u.exe` assets for Windows, extracted at runtime and used as the default shell for the `bash` tool.
  - Falls back to PowerShell when BusyBox is unavailable.
  - Bash tool output now includes a runtime label indicating whether BusyBox or the system shell is in use.

- **Interactive Model Picker**
  - `/model` without arguments now opens an interactive picker dialog instead of listing models as plain text.
  - Supports search/filter, arrow-key navigation, current-model indicator, and Enter to switch.

- **Native ccstatusline Support**
  - Added `statusLine` configuration (`type`, `command`, `padding`, `refreshInterval`, `timeoutMs`, `fallback`) for external status line renderers.
  - Executes the status line command with a Claude-compatible JSON stdin payload; supports multi-line output, ANSI colors, and OSC 8 hyperlinks.
  - Added `/statusline` slash command (`on`/`off`/`status`/`test`/`refresh`) for runtime control.

## v1.1.51

### ✨ Features

- **New Provider: Volcengine (火山引擎)**
  - Added Volcengine provider with Doubao Seed models via the Ark API platform.
  - Models: Doubao Seed 2.1 Turbo (`doubao-seed-2-1-turbo-260628`, 256K context, text), Doubao Seed Evolving (`doubao-seed-evolving`, 256K context, text+image), Doubao Seed 2.1 Pro (`doubao-seed-2-1-pro-260628`, 256K context, text+image).
  - Uses OpenAI-compatible API endpoint `https://ark.cn-beijing.volces.com/api/v3`.
  - Automatic vendor detection via `ark.cn-beijing.volces.com` domain.

- **SQLite Session Storage**
  - Standardized new and resumed sessions on SQLite (`modernc.org/sqlite`) for improved query performance and metadata management.
  - For CLI and Serve, all session metadata and entry logs are stored in a single, unified `sessions.db` database file under `sessionDir`, using virtual `.db` paths as handles for listing, switching, and deleting. Only Channels writes physical handle files (like `active.db` and archived `*_corrupt.db` files) under per-user directories.
  - Added fast exact/prefix matching in `OpenByID` and `OpenByPathOrID`, including ambiguity detection and direct session reconstruction from the unified SQLite database.
  - ACP history replay now streams tool execution events (`toolCall`/`toolResult`) while loading stored conversation history.
  - `DeleteSession` purges session/entry rows from SQLite, and deletes the physical handle file if present (as in Channels), while refusing to treat the shared `sessions.db` database as a session handle.
  - Channels now uses `active.db` physical session handles, archives corrupt sessions as `*_corrupt.db`, and no longer falls back to legacy `active.jsonl` paths.
  - Removed legacy JSONL load/write paths so new and resumed sessions use SQLite only.

### 🐛 Bug Fixes

- **ACP Systeminit Plan Mode Write Access**
  - Fixed ACP systeminit to allow file writes in plan mode, enabling the TUI/ACP to use `/systeminit` for generating `AGENTS.md` without mode restriction errors.

### ✨ Features

- **`/systeminit` and `/reload` commands**
  - Added `/systeminit` to generate or refresh a project `AGENTS.md` for AI agents. Available in the TUI, ACP, and as the `mothx systeminit` CLI subcommand. In the TUI and ACP the agent heuristically uses the `question` tool to ask a few clarifying questions first, then writes a higher-quality `AGENTS.md`; the CLI runs non-interactively. Optional trailing guidance is supported, e.g. `/systeminit ask me in Chinese, write AGENTS.md in English`.
  - The `question` tool is now also available in `agent` mode (previously plan-only) and is registered for the ACP server, which surfaces questions via the `session/request_permission` channel.
  - Added `/reload` (TUI): restarts as a fresh process with a brand-new session, reloading config, context files, skills, and MCP — equivalent to relaunching the program.

- **Mode boundary enhancements: `/btw` side questions + editable-path whitelist + full auto-edit**
  - Added `/btw <question>`: answer a quick side question without interrupting the main task. It inherits the main conversation history (read-only) into a one-shot sub-agent. The answer is shown in a temporary floating overlay, never written back to the main session, and does not consume the main task's context window or token budget. The sub-agent is read-only (read/grep/find/ls/skill_ref). A long main history is automatically truncated when injected to keep the side query lightweight.
  - Added `/alloweditpath [add <glob>|remove <glob>|clear]`: an auto-edit path whitelist (supports `**`/`*` globs). In agent mode, `write`/`edit` whose path matches the whitelist auto-approve without prompting.
  - Added `/allowautoedit [on|off] [global]`: full auto-edit in agent mode (effectively only bash still needs approval).
  - The whitelist and the auto-edit flag persist to a dedicated `allow.json`: `/alloweditpath` and `/allowautoedit` (default) write the project-level `.vibe/allow.json`; `/allowautoedit on global` writes the global `allow.json`. Loading is global→project override (`editPaths` is project-only). It is auto-loaded on startup.
  - These only relax the approval layer; sandbox / allowedWorkDirs boundaries and plan / yolo semantics are unchanged.

- **Update notifications via npm registry**
  - MothX now checks the npm registry (`vibecoding-installer`) for newer releases and shows a non-blocking reminder at startup when an update is available.
  - Network checks run in the background (at most once per 24h) and only refresh a local cache (`update-check.json`); the foreground never blocks on the network.
  - The reminder appears in the TUI initial message and on stderr in `--print` mode, suggesting `npm install -g vibecoding-installer@latest`.
  - Disable via config file with `"updateCheck": false` in `settings.json`, or with `VIBECODING_NO_UPDATE_CHECK=1`; override the registry with `VIBECODING_NPM_REGISTRY`.

### 📚 Documentation

- Updated session documentation, CLI examples, FAQ cleanup guidance, architecture diagrams, Channels docs, and README feature summaries to describe SQLite-backed storage, `.db` handle files, and `active.db` Channels sessions.
- Added configuration docs for the built-in Volcengine/Doubao provider and refreshed provider-adapter lists to include Volcengine, Mistral, GitHub Copilot, Cloudflare, and Amazon Bedrock adapters.

### 💅 Improvements

- **TUI header and footer polish**
  - Enlarged the ASCII logo and vertically centered it within the header.
  - Dimmed the footer separator and unified the mode/model/path colors for a cleaner look.

## v1.1.50

### ✨ Features

- **Streaming Delta Builder Optimization**
  - Replaced string concatenation with `strings.Builder` for accumulating assistant and thinking text deltas during streaming, avoiding O(n²) memory growth on long responses.
  - Builders are finalized before printing on turn end, approval, and error events to ensure consistent output.

- **New Provider: Mistral**
  - Added Mistral AI provider with models: Mistral Large, Mistral Medium 3.5, Mistral Small, Codestral, Devstral, Magistral Medium/Small, and Pixtral Large.
  - Uses OpenAI-compatible API endpoint `https://api.mistral.ai/v1`.

- **New Provider: GitHub Copilot**
  - Added GitHub Copilot provider with Claude Sonnet 4.6/4.5, Claude Opus 4.8, Claude Haiku 4.5, Claude Fable 5, GPT-5.5/5.4/5.2, Gemini 2.5 Pro, and Gemini 3.5 Flash models.
  - Uses OpenAI-compatible API endpoint `https://api.individual.githubcopilot.com`.

- **New Provider: Cloudflare AI Gateway**
  - Added Cloudflare AI Gateway provider with Claude, GPT, Gemini, and Llama 4 Scout models.
  - Supports routing through Cloudflare's AI Gateway with models from Anthropic, OpenAI, Google, and Meta.

- **New Provider: Cloudflare Workers AI**
  - Added Cloudflare Workers AI provider with Llama 4 Scout 17B, Llama 3.3 70B, Gemma 4 26B, Mistral Small 3.1 24B, GPT OSS 120B/20B, Kimi K2.7 Code, and GLM 5.2 models.
  - Uses Cloudflare's Workers AI inference endpoints.

- **New Provider: Amazon Bedrock**
  - Added Amazon Bedrock provider with Claude Sonnet 4.6/4.5, Claude Opus 4.8, Claude Haiku 4.5, Claude Fable 5, Amazon Nova Pro/Micro/Lite, and DeepSeek V3.2/R1 models.
  - Uses OpenAI-compatible cross-region inference endpoints.

- **Compact TUI Footer and Input Divider**
  - Merged mode, model, and path onto a single footer line (was 3 lines).
  - Added half-block divider between transcript and input area for visual separation.
  - Applied background color to editor cursor and placeholder styles.
  - Added npm postinstall script with quick start info.

### 🐛 Bug Fixes

- **TUI Input Box Width Alignment**
  - Aligned input box width with the gap divider above for consistent layout.
  - Set editor width to full terminal width to match gap divider.
  - Fixed double padding subtraction in editor Width calculation by using `m.width` for the final render Width.

- **TUI `compactBashOutput` Trailing Whitespace**
  - Fixed `compactBashOutput` writing the original untrimmed line instead of the trimmed version after blank-line dedup, which could preserve trailing whitespace.

- **TUI Duplicate Transcript in Program-Backed Scrollback**
  - Cleared managed live content when a Bubble Tea program is active so completed transcript blocks printed to native scrollback via `Program.Println` are not duplicated in the live view.

- **Sandbox Info Label**
  - Removed redundant "YOLO mode" text from the "no sandbox" status display.

---

## v0.1.47

### ✨ Features

- **Expanded Model Catalog**
  - Added new Anthropic models: Claude Opus 4.8, Claude Opus 4.1, Claude Opus 4, Claude Sonnet 4.0, Claude Haiku 4.5, Claude Fable 5, and legacy Claude 3 series models.
  - Added new OpenAI models: GPT-5.5, GPT-5.5 Pro, GPT-5.4 series, GPT-5.3 Codex/Spark, GPT-5.2 Pro/Codex, GPT-5.1 Codex variants, GPT-4.1 series, o4-mini, o3/o3-pro/o3-deep-research, o1-pro, and legacy GPT-4 variants.
  - Added OpenRouter provider models: Claude Sonnet 4.6/4.5, Claude Opus 4.8, Claude Haiku 4.5, GPT-5.5/5.5 Pro/5.4, Gemini 3.5 Flash/2.5 Pro, DeepSeek V4 Flash/Pro, Qwen 3.7 Plus, Kimi K2.7 Code, MiniMax M3, Llama 4 Scout, GLM 5/5.2, Grok 4.3, and GPT-OSS-120B (free).
  - Added Vercel AI Gateway models: Claude Sonnet 4.6/4.5, Claude Opus 4.8, Claude Haiku 4.5, GPT-5.5/5.4, Gemini 3.5 Flash, DeepSeek V4 Flash/Pro, Qwen3.6 Plus, MiniMax M3, Kimi K2.7 Code, Grok 4.3, and GLM 5.2.
  - Reordered Anthropic and OpenAI model lists to show newest models first.

### 🐛 Bug Fixes

- **TUI Approval Details Visibility in Live View**
  - Fixed queued approval requests not showing details in the live transcript while waiting for user input.
  - The current approval message index is now tracked so it stays visible during the approval prompt.
  - Index is properly cleared after approval is answered and reset on state/clear paths.

- **TUI Tool Modal Performance and Display**
  - Added line-level caching for tool modal rendered output to avoid re-parsing the full transcript on every render.
  - Added per-entry caching for expanded tool results to avoid repeated formatting.
  - `invalidateToolModalCache()` is now called at all transcript state mutation points to keep the cache consistent.
  - Fixed edit tool results duplicating diff excerpts in the expanded view by extracting a dedicated edit header formatter.
  - Tool modals now open at the top (offset 0) instead of scrolling to the bottom.

### 🧪 Tests

- Added regression test verifying expanded edit output does not duplicate diff excerpts.

---

## v0.1.46

### ✨ Features

- **Workflow Agent Instance Keys**
  - Added `:key` for repeated logical workflow agents, so bounded `while` loops can keep literal agent names while storing per-round results as `phase.agent[key]`.
  - Added `result-key` and `result-latest`, plus `(result "phase.agent" :key "r0")`, for explicit keyed result lookup and latest-instance lookup.
  - Keyed workflow workers use instance-aware runtime IDs such as `agent-worker[r0]`, preventing repeated loop workers from colliding while preserving the logical agent name.

- **Workflow Lint Tool**
  - Added `workflow_lint` to validate workflow JavaScript DSL without running worker agents.
  - Linting checks JavaScript syntax, workflow/phase/agent forms, keyword arguments, required prompts, and result references.
  - Registered the lint tool alongside workflow run/status/cancel tools and updated workflow prompt guidance to lint non-trivial generated or edited workflows before execution.

- **Configurable Context Compaction**
  - Added compaction settings for `tokenizer`, `tokenizerModel`, and `template`, wired through CLI, print mode, ACP, Serve, Channels, TUI mode switches, and delegated agent factories.
  - Added built-in compression summary templates: `default`, `code`, and `conversation`, so long sessions can preserve task-appropriate checkpoints.
  - Introduced a token estimator abstraction while preserving the existing generic chars/4 estimator for `auto` and `generic`.
  - Compaction entries now record summary version, previous compaction ID, and last summarized entry ID for better session replay/debugging.

### 🐛 Bug Fixes

- **Context Compaction Replay**
  - Print mode now restores replayed session history before running the agent, preserving prior conversation context.
  - Manual and forced compaction now check for genuinely compactable older history instead of compacting only recent context.
  - Replayed compacted messages strip stale usage metadata from kept messages to avoid leaking obsolete token accounting into future runs.

- **Concurrent File Writes**
  - Added a process-wide in-memory file lock manager shared by default tool registries.
  - `write` and `edit` now acquire per-file locks before reading and modifying files, preventing concurrent agents from interleaving writes to the same target.
  - Lock waits honor context cancellation/deadlines and report the current owner when interrupted.

### 🔧 Refactoring

- **Pre-release Packaging**
  - `npm-publish-pre` now syncs and builds npm packages with a `-pre` version suffix before publishing pre-release packages.
  - Updated npm package metadata and optional platform dependency versions to the pre-release version.

- **Named Workflow Worker Agents**
  - Workflow worker agents now use deterministic IDs derived from DSL agent names (`agent-<name>`), improving event attribution and background agent visibility.
  - Workflow skill guidance now documents the ID mapping and recommends unique agent names within a workflow.

### 📚 Documentation

- Updated Workflow mode docs, tool reference, and the `workflow-javascript` skill to document `:key`, keyed result lookup, and bounded while-loop patterns.
- Documented context compaction `tokenizer`, `tokenizerModel`, and `template` settings, including the built-in template choices and the current reserved/deprecated status of idle compaction settings.
- Clarified Ctrl+O details modal key hints for target switching, paging, scrolling, and closing.
- Documented the TUI scrollback trade-off: completed transcript blocks are printed to native terminal scrollback for stable selection/history, while user input should remain block-printed rather than unbuffered streaming to avoid interfering with Bubble Tea live rendering.

### 🧪 Tests

- Added workflow runner, lint, integration, and skill coverage for keyed repeated agents and keyed result lookup.
- Added context compaction tests for custom token estimators, template resolution, configured summary prompts, compaction metadata, compactability checks, and session replay usage cleanup.
- Added Serve and Channels coverage for `/compact` when only recent context can be kept.
- Added workflow lint tests for valid source collection and missing result reference errors.
- Added workflow integration coverage verifying DSL agent names are reflected in runtime worker agent IDs.
- Added file lock tests for wait/cancel behavior, shared default managers, and `write`/`edit` context handling.

---

## v0.1.45

### ✨ Features

- **Workflow Skill with Progressive References**
  - Extracted workflow JavaScript/DSL documentation from the system prompt into a dedicated `workflow-javascript` skill, reducing system prompt size.
  - Introduced progressive reference structure: skill index page lists 9 reference files loaded on demand, with core rules loaded by default.
  - Eight pattern guides: research & investigation, serial & parallel composition, decision routing, bounded while loops, horizontal multi-agent collaboration, master-slave small teams, evaluator-optimizer review passes, and governance & human checkpoints.
  - Each reference file includes copy-ready JavaScript skeleton examples and pattern selection guidance.
  - `EnsureProjectSkill` automatically creates the skill and all reference files under `.skills/workflow-javascript/` without overwriting user-customized content.
- **Workflow Timeout Control**
  - Added optional `timeoutSeconds` support to `workflow_run`, allowing bounded long workflows to choose an appropriate timeout and intentional continuous workflows to set `0` to avoid the default agent-level deadline.

- **goja v0.0.2 Upgrade**
  - Upgraded `goja` dependency from v0.0.1 to v0.0.2 with expanded JavaScript surface.
  - Added support for backquote/comma, `let*`/`while`/`cond`/`catch`/`throw`/`lambda`/`defun`/`defmacro`/`with-current-buffer`/`save-current-buffer` special forms.
  - Added builtins: `cons`/`car`/`cdr`/`nth`/`append`/`reverse`/`member`/`assoc`/`funcall`/`apply`/`macroexpand`, arithmetic and predicate functions, and in-memory buffer + marker builtins.
  - Added comprehensive test coverage for v0.0.2 JavaScript features.

### 🔧 Refactoring

- **Serve Session-Level Skills Support**
  - Serve sessions now support independent `SkillsMgr` and `ExtraContext`, so delegate sub-agents inherit per-session state.
  - `/skill` and `/skills` commands now operate on session-level skills instead of global server-level skills.

- **System Prompt Streamlining**
  - Detailed workflow JavaScript VM syntax and DSL form descriptions removed from the system prompt, replaced by a reference to the `workflow-javascript` skill.
  - Only key constraints and usage notes remain in the system prompt, significantly reducing token usage.

- **Workflow Skill Reference Clarity**
  - Renamed reference file titles for clarity: "Continuous Loops and Iterative Tasks" → "Bounded While Loops", "Evaluator-Optimizer and Critic Loops" → "Evaluator-Optimizer Review Passes".
  - Split pattern selection guidance: bounded while loops for runtime repetition with stop conditions; evaluator-optimizer for one-pass draft/critique/revise pipelines.
  - Added constraint: do not simulate loops with numbered phases.
  - Unified progressive reference status labels to English ("loaded" / "load on demand") for consistency.

### 📚 Documentation

- Added Workflow mode usage guide and best practices documentation (EN/ZH) covering quick start, core concepts, common patterns, and pitfalls.
- Synced workflow references across docs pages: added Dynamic Workflows section to features overview, workflow orchestration scenario to use cases, and cross-links from tools references.
- Clarified workflow hidden defaults and limits in the `workflow-javascript` skill and docs: worker `:max-iterations` default/failure behavior, `workflow_run timeoutSeconds`, `concurrency` default, inherited `:mode`, default `:tools`, current work directory behavior, disabled nested orchestration, and unsupported per-worker options.

### 🧪 Tests

- Added workflow skill tests verifying skill file and 8 reference file creation, non-overwrite behavior, and missing reference auto-creation.
  - Expanded workflow runner and JavaScript test coverage.
  - Added tests for reference content clarity and non-overlap of loop vs evaluator-optimizer patterns.

---

## v0.1.44

### ✨ Features

- **Dynamic Workflows**
  - Added `--workflows` mode for CLI, ACP, and Serve, independent from `--multi-agent`.
  - Added JavaScript workflow tools: `workflow_run`, `workflow_status`, and `workflow_cancel`.
  - Added workflow runtime support for phases, series/parallel execution, concurrency limits, worker-agent tasks, result fan-in, and run logs.
  - Added persistent workflow run state under the MothX workflow store and `/workflows` status commands in TUI and Serve.
  - Added in-process active-run cancellation so `workflow_cancel` and `/workflows cancel <id>` can interrupt running workflows.

- **Z.AI Vendor Adapter**
  - Added `vendor_zai.go` with a dedicated `zai` vendor adapter, registering domains `api.z.ai` and `open.bigmodel.cn` with `thinkingFormat: zai`.
  - Updated `zai` and `zai-coding-cn` provider configs: set `Vendor: "zai"`, `ThinkingFormat: "zai"`, updated base URL to the coding endpoint, added `glm-5v-turbo` vision model.

- **Kimi Provider Updates**
  - Added `api.kimi.com` domain to the `kimi` vendor adapter for automatic vendor detection.
  - Added `User-Agent: KimiCLI/1.5` header to the `kimi-coding` provider config.
  - Added Kimi K2.7 Code and K2.7 Code HighSpeed models to `moonshotai`, `moonshotai-cn`, `fireworks`, and `opencode-go` providers.

- **New Models**
  - Added `GLM-5.2` model to the `opencode-go` provider (1M context, 262K max output).
  - Added Kimi K2.7 Code Fast model to `fireworks` provider.

### 🐛 Bug Fixes

- **TUI Agent Event Handling**
  - Fixed partial response text not being committed to terminal scrollback when an error event occurs mid-stream, ensuring partial content is not lost.
  - Added regression test verifying stream indices and print queue behavior on error.

- **Version Strings**
  - Fixed `Makefile` to use `--abbrev=0` with `git describe` for clean tag versions without commit count/hash suffix.
  - Fixed `sync-npm-version.sh` to strip commit count and hash suffix from version strings.
  - Updated `npm/bin/mothx` to use GitHub raw URL for install script fallback.

### 🔧 Refactoring

- **Agent Manager Deterministic Ordering**
  - `AgentManager.List` now sorts agents by start time then ID for stable, deterministic ordering.
  - Extracted `resetAgent`/`abortAndResetAgent` helpers to reduce code duplication in TUI commands.
  - Agent ID is now set in config when creating agents in TUI.

### 📦 Dependencies

- Added `github.com/startvibecoding/goja v0.0.1` as the embedded JavaScript subset evaluator used by workflow DSL execution.

### 📚 Documentation

- Added the dynamic workflows JavaScript proposal under `docs/proposal/`.
- Updated English and Chinese tool docs with workflow tool usage, JavaScript-only DSL guidance, and cancellation scope.

### 🧪 Tests

- Added workflow runner/store/tool tests covering JavaScript execution, parallel workers, result fan-in, persistence, tool registration isolation, and active-run cancellation.
- Added prompt and CLI flag tests ensuring workflow mode does not leak into multi-agent mode, delegate mode, or worker-agent prompts.
- Added `VendorFromBaseURL` test cases for `api.kimi.com`, `api.z.ai`, and `open.bigmodel.cn`.
- Added agent manager tests verifying deterministic list ordering.

---

## v0.1.43

### 🐛 Bug Fixes

- **TUI Input Flush**
  - Fixed `flushInputQueue` in TUI app to properly return the queued input as a `tea.Cmd`, ensuring queued keystrokes are flushed before processing key events (`Enter`, `Tab`, `Up`, `Down`). Previously the command was called but its return value was discarded.

### 🔧 Refactoring

- **Remove Unused `mergeSettings`**
  - Removed the unused `mergeSettings()` function and its related tests. Project settings merging is now handled directly by `LoadSettings`.
  - Rewrote `settings_zero_test` to test via actual file I/O with `LoadSettings()` instead of direct JSON unmarshaling.

### 📦 Dependencies

- **GoStreamingMarkdown Update**
  - Updated `github.com/startvibecoding/GoStreamingMarkdown` from `v0.0.2` to `v0.0.3`.

### 🧪 Tests

- Added test verifying that `Enter` flushes queued input before applying command suggestions.

---

## v0.1.42

### ✨ Features

- **TUI Multiline Input**
  - Replaced the prompt input with the reusable TUI editor component, enabling true multiline prompt composition.
  - `Alt+Enter` and `Ctrl+J` now insert newlines; `Enter` still submits the prompt.
  - Small multiline pastes are preserved as multiline text instead of flattening newlines to spaces, while large pastes still use paste markers.
  - `Up` / `Down` now move within multiline input first and only browse prompt history at input boundaries.

### 🐛 Bug Fixes

- **TUI Input Editing**
  - `Home` / `End` editing keys now reach the input editor correctly instead of being swallowed by top-level TUI handling.
  - Restored draft-preserving prompt history navigation when queued keystrokes have not yet flushed.
  - `/clear` now resets printed-message bookkeeping after emitting the clear confirmation, avoiding stale transcript print state after clearing.

### 📚 Documentation

- Updated TUI keyboard shortcut documentation for multiline input, newline insertion, history navigation, and tool modal behavior.

### 🧪 Tests

- Added tests for multiline prompt input, `Alt+Enter` / `Ctrl+J`, small multiline paste preservation, prompt history boundary navigation, Home/End input editing, and `/clear` transcript state reset.

---

## v0.1.41

### ✨ Features

- **TUI Redesign**
  - Added a startup header with the Vibe logo, version, provider/model, and current working directory.
  - Added a redesigned footer showing mode, model, cwd, elapsed/last request duration, sandbox, context window usage, cache metrics, and key hints.
  - Added an inline loading indicator while the agent is running, with spinner, elapsed time, and cancel hint.
  - Added a sticky todo list for active non-done `plan` tool steps, so long-running tasks remain visible while the transcript scrolls.
  - Added a multi-agent tab bar showing active agents and their states when more than one agent is running.
  - Added compact tool display mode, toggled with `Ctrl+G`, to collapse tool outputs into one-line summaries while keeping details available through `Ctrl+O`.

- **Terminal Scrollback Transcript**
  - Completed transcript blocks are now printed to native terminal scrollback via Bubble Tea `Program.Println`, leaving only live streaming content inside the managed TUI view.
  - This improves mouse scrolling, terminal selection/copying, and behavior for long transcripts.

- **TUI Component Foundation**
  - Added reusable editor, suggestion list, and vertical scroll components under `internal/tui/components/` with CJK-aware buffer and rendering behavior.

- **Response Formatting Guideline**
  - Updated the system prompt to discourage excessive bold text, headers, and bullet lists unless structure is needed or requested.

### 🐛 Bug Fixes

- **TUI Tool Result Printing**
  - Tool result updates now go through one-time transcript printing instead of only refreshing in-memory live content, preventing completed tool output from disappearing from terminal scrollback.

- **Viewport Cleanup**
  - Removed obsolete viewport state resets after the TUI moved transcript history to terminal-native scrollback.

### 📦 Packaging

- Updated npm installer package metadata and optional platform package versions to `0.1.40`.

### 🧪 Tests

- Added component tests for the new TUI editor, suggestion list, and vertical scroll models.
- Updated TUI cache/render tests for header, footer, native scrollback transcript printing, compact display mode, and simplified viewport behavior.

---

## v0.1.40

### ✨ Features

- **GoStreamingMarkdown Renderer**
  - Replaced Glamour-based Markdown rendering with `github.com/startvibecoding/GoStreamingMarkdown` (`gsm`) for print mode, local TUI, and Channels remote TUI.
  - Removed the local module replacement and now depend on the remote `github.com/startvibecoding/GoStreamingMarkdown` module directly.

- **Delegate Mode (Blocking Single Sub-Agent Delegation)**
  - New `delegate_subagent` tool: runs one sub-agent synchronously, returns a summarized result, enforces a single concurrent delegate limit.
  - `--delegate` CLI flag for root, ACP, and serve commands.
  - `/delegate [on|off|status]` slash command for TUI and serve.
  - `enableDelegate` configuration option in serve config (`serve.json`).
  - Dedicated **Delegation Mode** section in system prompt with context-cost heuristics, good/bad examples, and result interpretation guidance.
  - `AgentFactoryOptions.DelegateEnabled` factory support for programmatic use.
  - Sub-agent system prompt now uses a structured reporting format (`Result`, `Evidence`, `Changes`, `Risks`) with guidelines on negative results, test execution, and conciseness.
  - `delegate_subagent` result includes `tool_calls` count and `tool_breakdown` per-tool-name map.

- **Sub-Agent Execution Mode Inheritance**
  - Both `subagent_spawn` and `delegate_subagent` now inherit the parent agent's execution mode (`plan`/`agent`/`yolo`) instead of hardcoding `agent`.
  - Parent mode is injected via context in `executeSingleToolCall`.
  - Sub-agent policy `AllowedModes` expanded from `["agent"]` to `["plan", "agent", "yolo"]`.

- **Multi-Agent Approval Handling Improvement**
  - Removed the deadlock-prone `newApprovalForwarder` (synchronous approval handler with Mutex-based pending map).
  - Sub-agent approval requests are now forwarded via event channel (`sendParentEvent`) without blocking.
  - TUI tracks `agentID` in `pendingApproval` and dispatches approval responses to the correct sub-agent via `handleApprovalResponse`.

### 🐛 Bug Fixes

- **TUI Abort Reason in Errors**
  - When a TUI agent session is aborted (user presses Esc or mode changes), the abort reason is now included in the error message, e.g., `"Error: aborted (reason: user pressed Esc)"`.
  - `pendingAbortReason` tracked on the TUI `App` struct and cleared on `EventError`.

### 🧪 Tests

- Updated TUI Markdown rendering assertions to match `gsm` behavior while preserving coverage for content integrity and viewport width limits.
- Added `TestDelegateSubAgentTool` and `TestDelegateSubAgentToolMissingTask` to verify blocking sub-agent delegation.
- Updated `TestSubAgentPolicyDefault` to expect expanded allowed modes `["plan", "agent", "yolo"]`.
- Updated `TestAgentManagerEnforcesSubAgentPolicy` to allow `yolo` mode by default.
- Added `TestAgentErrorIncludesAbortReason` for TUI abort reason rendering.

---

## v0.1.39

### ✨ Features

- **Sub-Agent Skills & Plan Tool Inheritance**
  - `AgentFactory` now accepts a `skillsMgr` parameter so sub-agents automatically inherit the `skill_ref` tool from the parent session.
  - Added `EnablePlanTool` to `RegistryConfig`; the `enablePlanTool` setting from `settings.json` is now propagated to sub-agent registries, ensuring consistent tool availability across parent and child agents.

- **Session Compaction Replay State Persistence**
  - Sessions now persist compaction replay state (`ReplayState`) so that compacted sessions can be correctly resumed across restarts.
  - `LoadHistoryState` / `GetHistoryState` track per-message session entry IDs, enabling the compaction boundary (`firstKeptEntryID`) to survive session reload.
  - Serve and Channels use `LoadHistoryState` instead of `LoadHistoryMessages` for accurate post-compaction replay.
  - TUI blocks user input during manual compaction and merges `agentStartMsg`/`compactionStartMsg` into a unified `agentStreamStartMsg`.

- **TUI Viewport Rewrite & CJK Support**
  - Replaced custom ANSI parsing and line-wrapping with `bubbles/viewport` and `charmbracelet/x/ansi`, fixing character interleaving issues with mixed CJK/ASCII text during fast streaming.
  - Think messages now render on a separate path from assistant messages.
  - Long paths and URLs are now word-wrapped correctly without mid-token breaks.
  - Markdown rendering no longer overflows the viewport width.
  - Added `renderutil` package with comprehensive test coverage for mixed CJK/ASCII wrapping, ANSI sequence integrity, and full-file rendering.

- **Grep Tool Output Limiting**
  - The `grep` tool now limits output size during streaming to prevent excessive context consumption from large result sets.

### 🐛 Bug Fixes

- **Google Tool Result Grouping**
  - Fixed tool result grouping logic for Google/Gemini providers to correctly pair tool calls with their results.

- **TUI Compact Command**
  - The `/compact` command now triggers compaction immediately instead of waiting for the next agent turn.

- **Agent Exit Path Consistency**
  - Extracted `agentEndEvent()` helper to eliminate duplicate event emission code across 8 exit paths.
  - Fixed missing `EventAgentEnd` on session-save error paths.
  - Added missing `usage`/`contextUsage` metadata to `EventDone` in the `ShouldStopAfterTurn` path.

### 🧪 Tests

- Added `TestAgentFactorySubAgentsRespectPlanToolSetting` to verify the `enablePlanTool` setting propagates to sub-agent registries.
- Added `TestAgentFactorySubAgentsRegisterSkillRef` to verify sub-agents inherit the `skill_ref` tool when a skills manager is configured.
- Added tests for `agentEndEvent` consistency and `ShouldStopAfterTurn` metadata.
- Added comprehensive TUI tests for fixed-height rendering, CJK wrapping, and ANSI integrity.

---

## v0.1.38

### ✨ Features

- **Custom Provider Model Fallback**
  - When a provider is explicitly requested (via CLI, Serve, or Channels) but no model ID is specified, the factory now automatically falls back to the provider's **first available model** instead of using `settings.DefaultModel` (which belongs to the default provider).
  - This prevents configuration mismatches and "model not found" errors when using non-default providers without a specified model.

- **Channels Configuration Default Resolution**
  - Updated Channels default model resolution so that when `DefaultProvider` is specified in `serve.json` but `DefaultModel` is left blank, the system correctly falls back to the custom provider's first available model instead of propagating the global `DefaultModel` from `settings.json`.

- **Refined Exposed Agent SDK Package & Examples**
  - Completed the mapping for all missing events and fields inside the top-level `agent` bridge (including `Messages`, `TurnMessage`, `TurnToolResults`, `Message`, `ToolCall`, `ToolDiff`, `ToolError`, `PartialResult`, `Plan`, `Usage`, and `ContextUsage`).
  - Fixed a critical enum misalignment on `StreamEventType` caused by internal-only types (like `StreamThinkSignature`), implementing explicit, robust mapping helpers.
  - Implemented `PublicProviderAdapter` to seamlessly bridge internal providers back to the public `agent.Provider` interface, and wired them up automatically to avoid package import cycles.
  - Added two rich top-level examples in the `example/` directory (`simple_agent` and `custom_provider`) with dual-language READMEs, showing custom provider and tool loop execution.

### 🧪 Tests

- Added `TestCreateFallbackToFirstModel` in `internal/provider/factory_test.go` to cover fallback behavior for both custom and built-in providers when the model ID is blank.
- Added test coverage in `internal/serve/channels/config_test.go` for `GetDefaultModel` when `DefaultProvider` is specified in Channels config but `DefaultModel` is empty.

---

## v0.1.37

### ✨ Features

- **Vertex AI API Key Authentication**
  - Added support for authenticating directly with Google Vertex AI using API keys (`x-goog-api-key`) instead of requiring gcloud OAuth tokens (`ya29.`).
  - When an API key is used, the default base URL automatically routes to `https://aiplatform.googleapis.com/v1/publishers/google/models` (which doesn't require project/location parameters).
  - Keeps backward compatibility with existing OAuth bearer tokens.

### 🐛 Bug Fixes

- **Google Tool Thought Signatures**
  - Correctly extract and forward Gemini reasoning/thought signatures in tool calls, preventing any misalignment or signature mismatches.

- **TUI Raw Bash Output Preservation**
  - Preserved ANSI escape codes and raw spacing/newlines in Bubble Tea TUI rendering for `bash` tool results, avoiding accidental italic style inheritance from the TUI framework.

---

## v0.1.36

### ✨ Features

- **Doctor Subcommand** (`mothx doctor`)
  - New diagnostic command that checks environment, configuration, providers, sandbox, MCP servers, sessions, skills, and context files
  - Reports OS/arch, Go version, shell, home/working directory
  - Validates settings, serve, and MCP config files with parse checks
  - Lists configured providers with masked API keys, models with context window/max tokens/reasoning flags
  - Checks bwrap sandbox availability and version
  - Shows MCP servers, session counts, skills directories, and discovered context files
  - Unconfigured providers (no API key) are silently skipped

### 🐛 Bug Fixes

- **TUI Session State**
  - Fixed `/clear` to reset transcript rendering state, tool results, assistant markdown caches, active stream indices, plan panel, and tool modal state consistently with session switching
  - Extracted shared transcript/input reset helpers to reduce divergent cleanup paths

- **TUI Mode Switching**
  - Pressing Tab to cycle mode now aborts an active request before changing mode, matching `/mode` behavior and preventing approval/question responses from targeting a stale agent

- **TUI Question Tool**
  - Numbered question selections now resolve to the selected option text instead of sending raw numbers back to the model
  - Clearing question state now also clears the current question metadata

- **TUI Warnings and Details Modal**
  - Context-pressure and budget-pressure agent events are now displayed in the TUI
  - Ctrl+O now reports when there is no conversation detail to show instead of opening an empty modal

- **Context Pressure Threshold Comparison**
  - Fixed Context Pressure threshold unit mismatch: `Percent` (0-100) was compared directly against `threshold` (0-1), causing the warning to fire at ~0.5% usage instead of the intended 55%
  - Fixed `InitChannelsConfig` project template to include explicit `context_pressure_threshold` and `budget_pressure_threshold` defaults, preventing them from being serialized as 0 (disabled)

- **Live Message Rendering**
  - Live assistant messages render fenced code blocks as Markdown while keeping normal prose on the plain-text wrapping path to avoid awkward word splitting

- **Model Validation and Compaction**
  - Pass `ModelID` in `ChatParams` so providers know the active model
  - Forward model to compaction/summary generation, preventing silent fallback to default model
  - Return errors with available model list when model is not found instead of silently falling back
  - Consistent model error messages across factory, serve, and TUI

- **Google/OpenAI Tool Result Text Extraction**
  - Fixed Google and OpenAI providers sending empty content when tool results use rich `Contents` blocks instead of plain `Content` string
  - Added `googleToolResultText()` to extract text from `Contents` blocks in Google provider
  - Fixed `responseToolOutput()` usage in OpenAI rich tool result branch

### 🧪 Tests

- Added regression coverage for `/clear` transcript cleanup, question state tracking, empty details modal handling, pressure warnings, live code-block rendering, and prose wrapping
- Added agent-level integration test (`TestToolResultIsIncludedInNextProviderTurn`) verifying tool results with rich `Contents` blocks reach the next provider turn
- Added provider-level unit tests for Google and OpenAI tool result text extraction from `Contents` blocks

## v0.1.35

### 🐛 Bug Fixes

- **TUI Print Ordering**
  - Replaced ad-hoc `go program.Println(...)` goroutines with a single drain goroutine (`printCh`) to prevent message interleaving on Bubble Tea's unbuffered channel
  - `flushPendingPrints` now uses `tea.Sequence` instead of `tea.Batch` to preserve print order

- **Display Width Accuracy**
  - `truncate()` now uses `lipgloss.Width` instead of byte length, so CJK characters (2 cells) and ANSI escape sequences (0 cells) align correctly in the TUI grid
  - Tool modal title separator uses `lipgloss.Width` for correct line width

- **Tool Output Improvements**
  - `ls` tool result now shows a compact summary (blank-line removal) in collapsed view, matching `bash` output behavior
  - Tool result rendering handles multiline summaries with a newline separator instead of forcing everything onto one line

### 🧪 Tests

- Added `formatters_test.go` with display-width-aware truncation tests for ASCII, CJK, and mixed content

## v0.1.34

### ✨ Features

- **Channels Remote TUI Client**
  - Replaced the plain-text WebSocket client with a full Bubble Tea TUI for the serve WebSocket channel
  - Markdown rendering with syntax highlighting via Glamour
  - Scrollable tool details modal (Ctrl+O), approval prompts (Enter/Esc), and question tool support
  - Plan update display, context pressure/budget warnings, and request timers
  - Native terminal scrollback for completed messages
  - Slash command support (`/clear`, `/mode`, `/model`, `/compact`, `/help`, etc.)
  - New `internal/serve/channels/remotetui` package: `app.go`, `render.go`, `input.go`, `remote.go`, `agent_events.go`, `approval.go`, `commands.go`, `formatters.go`, `tool_modal.go`, `events.go`

- **WebSocket Protocol Enhancements**
  - Added `question_request` / `question_response` events for plan-mode question tool over WebSocket
  - Added `plan_update` events with structured plan step data
  - Added `compaction_start` / `compaction_end` events for context compaction progress
  - `connected` event now includes `model` and `work_dir` metadata
  - `approval_request` event now carries `approval_tool` and `approval_args` for richer client-side display

- **Dispatcher Refactor**
  - Extracted `buildAgent()` from `runAgent()` for agent creation and cleanup, improving reuse between messaging and WebSocket paths

- **Provider Custom Headers**
  - Added `providers.<name>.headers` for custom HTTP headers on provider requests
  - Header values support the same `${ENV}` and opt-in `!cmd` resolution as `apiKey`

### 🧪 Tests

- Added WebSocket runtime server tests for connection, auth, chat, approval, question, and command flows

## v0.1.33

### ✨ Features

- **Multiple Project Skill Directories**
  - Skills manager now supports loading from both `.skills/` and `skills/` directories in the project root
  - Priority order: `.skills/` > `skills/` > global skills directory
  - New `NewManagerWithProjectDirs` constructor accepts explicit project dirs in priority order
  - New `ProjectSkillDirs` helper returns the standard project skill directory list
  - Updated all call sites: CLI, ACP, and serve
  - Added tests for multi-directory priority and plain `skills/` directory loading

## v0.1.32

### ✨ Features

- **Tool System Completeness**
  - Added full documentation for all registered tools: `jobs`, `kill`, `question`, `memory`, `cron`, and MCP dynamic tools
  - `jobs` tool: list and inspect background jobs started with `bash async=true`, with optional cleanup
  - `kill` tool: terminate a running background job by ID
  - `question` tool: AI can ask users multiple-choice questions during plan mode to clarify requirements
  - `memory` tool (Channels): persistent memory via `memory.md` with read/add/update/delete actions across sessions
  - `cron` tool (Channels/multi-agent): scheduled background tasks via sub-agents with `@daily`, `@weekly`, `@every N` schedules and one-shot support
  - MCP dynamic tools: tools/resources/prompts from MCP servers are auto-discovered and registered per session

- **Plan Mode Question Tool**
  - Added `question` tool, registered only in TUI + plan mode
  - AI can ask users multiple-choice questions; users select a preset option or type a custom answer
  - Helps clarify requirements before forming a plan, producing higher-quality proposals
  - Exposed via `QuestionHandler` optional interface (type assertion); does not pollute the public `Agent` interface

### 🐛 Bug Fixes

- **Bash Tool Output Safety**
  - Synchronous bash mode now enforces a 1 GB output limit using `limitedBuffer`, preventing OOM from unbounded `bytes.Buffer` growth

- **Channels `/compact` Command**
  - Implemented the `/compact` slash command for Channels messaging mode (previously a TODO stub)
  - Sets a `ForceCompact` flag on the session, consumed by the next agent run to trigger context compaction

- **Session Durability**
  - `writeEntry` now calls `f.Sync()` after writing, guaranteeing data survives crash or power loss
  - Corrupt session lines are now logged as warnings and skipped instead of blocking session load

- **Channels Approval Race Condition**
  - `ResolveApproval` now uses `select` to avoid writing to an already-consumed channel when timeout and approval race

- **Agent Sub-agent Panic Logging**
  - `sendParentEvent` now logs the panic value before recovering, aiding diagnosis of closed-channel races

- **Atomic File Write Cleanup**
  - `writeFileAtomic` no longer uses `defer os.Remove(tmpPath)` which would attempt to delete an already-renamed file; cleanup is now explicit on each error path

- **Agent Loop Detection Configurability**
  - `MaxConsecutiveNoText` (stuck-detection threshold) is now configurable via `AgentLoopConfig` (default 95)
  - Fixed incorrect error message that added pre- and post-warning counters together

- **Job Manager Auto-cleanup**
  - `AddJob` now garbage-collects finished jobs older than 30 minutes (checked every 5 minutes)

- **Cron Scheduler Error Logging**
  - `checkAndRun` now logs store errors instead of silently swallowing them

- **TUI Bash Output Display**
  - Compressed bash tool output summary by removing blank lines to prevent excessive vertical height in the TUI collapsed view

- **Vendored Search Tools**
  - Added fallback to system `grep` / `find` when embedded `rg` / `fd` are unavailable for the current architecture

### 📦 Distribution

- Added Linux LoongArch64 (`loong64`) build and packaging targets, including tarball, Debian, and npm package metadata

### ✅ Tests

- Added unit tests for `limitedBuffer` truncation, `JobManager` GC, `writeFileAtomic` cleanup, `sendParentEvent` panic recovery, `MaxConsecutiveNoText` configurability, session fsync durability, corrupt-line tolerance, and `QuestionTool` metadata/mode-filtering/execution/error-handling


## v0.1.31

### 🐛 Bug Fixes

- **Terminal Input**
  - Added Home/End cursor movement support in the TUI input box
  - Fixed the first submitted input being swallowed after canceling an approval prompt with Esc
  - Added command history navigation with Up/Down, including repeated selection through previous inputs

- **A2A Security and Reliability**
  - Changed the default A2A host from `0.0.0.0` to `127.0.0.1`
  - Added Bearer token authentication for `/a2a`, REST A2A routes, and SSE events while keeping the Agent Card public
  - Replaced timestamp-based A2A task IDs with collision-resistant random IDs
  - Made A2A task store reads and writes use cloned task snapshots to avoid accidental shared mutation

- **Path and Session Safety**
  - Fixed path containment checks to use path-aware boundaries instead of string prefix checks
  - Prevented context `extraFiles` from escaping the working directory
  - Encoded unsafe Channels session path components and enforced `allowed_work_dirs` during session creation
  - Restricted session deletion to `.db` files under the configured session directory

- **Auth, Approval, and Resource Limits**
  - Switched Channels HTTP/WebSocket token checks to constant-time comparison
  - Changed the Channels WebSocket client to send auth via `Authorization: Bearer ...` instead of query strings
  - Cleaned up pending ACP permission requests on timeout and propagated ACP write errors
  - Added request/body size limits for ACP, read-tool image files, WeChat responses, and cron A2A responses
  - Added timeouts to cron A2A HTTP calls

- **Memory, Context, and Concurrency**
  - Added locking to memory store operations
  - Fixed `memory.WriteAll()` path handling and kept memory update/delete scoped to the requested section
  - Cloned API model settings before per-request `temperature`/`top_p` overrides
  - Passed agent callback context/message snapshots instead of shared references
  - Serialized cron job state transitions through the job store

- **Configuration and Serve Hardening**
  - Gated `!command` API key resolution behind `VIBECODING_ALLOW_SHELL_CONFIG=1`
  - Fixed Serve CORS to echo only the allowed request origin
  - Added a startup warning when Serve listens beyond loopback in `yolo` mode without authentication
  - Hardened platform home/shell fallback behavior

### 🧪 Tests

- Added regression coverage for A2A auth, task ID uniqueness, task snapshot isolation, and persisted working task messages
- Added coverage for path traversal, unsafe session IDs, memory section operations, ACP cleanup, CORS behavior, UTF-8 truncation, and shell-config opt-in
- Ran focused package tests plus race tests for A2A, agent, serve, and cron

### 📝 Docs

- Updated A2A, Channels, Serve, configuration, and security docs for the new authentication and hardening behavior

## v0.1.30

### ✨ Features

- **Per-Provider HTTP Proxy**
  - Added `providers.<name>.httpProxy` to route individual providers through different HTTP proxies
  - Kept default environment proxy behavior when a provider does not set `httpProxy`

- **Google Gemini and Vertex Vendor Adapters**
  - Added native `google-gemini` and `google-vertex` providers using Google `streamGenerateContent`
  - Enabled base URL detection for Gemini API and Vertex AI native Gemini endpoints
  - Added default Google provider templates for Gemini API keys and Vertex bearer tokens
  - Updated provider documentation and lookup coverage for Google vendor names

- **Hosted Web Search Tool**
  - Added `--web-search` for CLI and ACP runs
  - Added top-level `webSearch` settings with `enabled`, `provider`, `providerType`, and `model`
  - Registered hosted `web_search` tools only when enabled, keeping them separate from local function tools
  - Added OpenAI Responses API mapping to `web_search`
  - Updated Responses web search mapping to provider-neutral `web_search`, so compatible custom providers are not required to be named `openai`
  - Added Anthropic Messages API mapping to `web_search_20250305`
  - Preserved `webSearch.model` as provider-neutral metadata for future routing and cost display

- **Default Provider Templates**
  - Added built-in default provider entries for OpenAI, Anthropic, and Xiaomi MiMo
  - Kept DeepSeek providers and `deepseek-openai` as the default provider/model
  - First-run `settings.json` now includes disabled web search configuration plus OpenAI/Anthropic/Xiaomi provider templates

### 🧪 Tests

- Added coverage for hosted web search tool serialization across OpenAI Responses and Anthropic Messages
- Added coverage for web search configuration defaults, CLI flag parsing, and hosted tool metadata propagation
- Added coverage for macOS default config directory resolution

### 🐛 Bug Fixes

- **macOS Config Directory**
  - Unified the default macOS global config directory with Linux at `~/.vibecoding`

- **Release Versioning**
  - Removed the default `dirty` suffix from npm and distribution package version detection
  - Normalized npm package metadata to `0.1.30`

## v0.1.29

### 🐛 Bug Fixes

- **NPM Package Wrapper**
  - Fixed `npm/bin/mothx` entry script to ensure installer packages ship the correct executable wrapper
  - Adjusted `build-npm.sh` and `build-npm-packages.sh` to include the wrapper consistently

## v0.1.28

### ✨ Features

- **Per-Model Temperature/Top-P Configuration**
  - Added `temperature` and `top_p` fields to `ModelConfig` and `Model` for per-model parameter tuning
  - Wired through OpenAI and Anthropic providers with `omitempty` — `nil` means use API default
  - Wired through provider factory, agent loop, and ACP mode
  - Serve supports per-request `temperature`/`top_p` override via `ChatParams`
  - When not configured, parameters are omitted entirely (no zero-value sent to API)

- **OpenAI Responses API Support**
  - Added a dedicated OpenAI Responses provider path under `api: "openai-responses"`
  - Supports Responses streaming, tool calls, reasoning summaries, and prompt cache parameters
  - Responses configuration is exposed under provider `responses` settings with default prompt cache enabled
  - Added model compat flags for `supportsPromptCacheKey` and `supportsReasoningSummary`

### 🧪 Tests

- Improved provider test coverage for OpenAI Responses API and Anthropic request parsing
- Reworked Anthropic tests to use in-memory HTTP mocks instead of port-binding test servers

### 📝 Docs

- Updated `AGENTS.md` version to v0.1.28

## v0.1.27

### ✨ Features

- **Serve Mode** (`mothx serve`)
  - New messaging channel mode for WeChat, Feishu, and WebSocket
  - Persistent per-user sessions with auto-archiving on `/new`
  - Default `yolo` mode for unattended operation
  - Smart approvals with tiered risk classification (low/medium/high)
  - User whitelist for platform access control
  - WebSocket streaming: real-time text_delta/think_delta/tool_call/tool_result/tool_diff/usage/done events

- **A2A Protocol** (`mothx a2a`)
  - New Agent-to-Agent protocol server (JSON-RPC 2.0 over HTTP + SSE streaming)
  - Standalone mode: `mothx a2a start` (port 8093)
  - Agent Card at `/.well-known/agent.json`
  - Task lifecycle: submitted → working → completed/failed/canceled
  - REST endpoints: `/a2a/send`, `/a2a/task`, `/a2a/task/cancel`, `/a2a/events`
  - **A2A Client**: `mothx a2a send <message>` to send tasks to other A2A servers
  - **A2A Discovery**: `mothx a2a discover <url>` to fetch remote Agent Cards
  - **A2A Scheduling**: Cron jobs support `--a2a-target` to schedule tasks to A2A servers

- **A2A Master Mode** (`--enable-a2a-master`)
  - Configure multiple remote A2A agents via `a2a-list.json`
  - Registers `a2a_dispatch` tool for the LLM to automatically dispatch tasks to remote agents
  - Supports global (`~/.vibecoding/a2a-list.json`) and project-level (`.vibe/a2a-list.json`) config
  - `--init-a2a-master-config` generates a sample config file
  - Disabled by default, requires explicit opt-in

- **A2A Config Initialization**
  - `mothx a2a --init-a2a-config` generates `a2a.json` config template
  - `mothx --init-serve` generates `serve.json` config template (existing)
  - `mothx --init-a2a-master-config` generates `a2a-list.json` config template
  - All `--init-*` flags support `--force` to overwrite existing files

- **Scenarios & Walkthroughs Documentation**
  - New `docs/scenarios.md` (zh + en) covering 9 practical usage scenarios
  - Covers: daily coding, CI integration, multi-agent, VS Code ACP, A2A server,
    A2A Master cross-machine dispatch, Serve HTTP, Channels messaging, combined modes

- **Documentation Overhaul**
  - `architecture.md`: added all missing modules (a2a/acp/serve/mcp/memory/messaging/vendored)
  - `tools.md`: added `a2a_dispatch` and `skill_ref` tool docs
  - `cli-reference.md`: added `--enable-a2a-master`, `--init-a2a-master-config`,
    `--init-serve`, `--force`, `a2a` subcommand docs
  - `README.md`: updated architecture diagram, added running modes overview

- **Pressure System**
  - Context Pressure: `EventContextPressure` fired at 55% context usage (configurable via `context_pressure_threshold`)
  - Budget Pressure: `EventBudgetPressure` fired at 20% remaining iterations (configurable via `budget_pressure_threshold`)
  - One-shot events: fire once per threshold crossing, not every turn
  - Messaging platforms receive pressure warnings via progress callback

- **Smart Approvals (Tiered Strategy)**
  - Low risk: auto-approve
  - Medium risk: auto-approve + notify user
  - High risk (WebSocket): send `approval_request`, wait for user `approval_response` (5min timeout)
  - High risk (messaging): auto-reject + notify user
  - Command risk classification: low/medium/high based on bash command patterns

- **Provider/Model Configuration**
  - `default_provider` / `default_model` in `serve.json` (overrides `settings.json`)
  - CLI flags `-p`/`--provider` and `-m`/`--model` for `mothx serve`
  - Priority: CLI flags > `serve.json` > `settings.json`

- **Multi-Agent Mode** (`--multi-agent`)
  - Enables sub-agent tools (spawn/status/send/destroy) in serve channel sessions
  - Configurable via `serve.json` `multi_agent` field or `--multi-agent` CLI flag

- **Sandbox Mode** (`--sandbox`)
  - Optional bwrap sandbox isolation (disabled by default)
  - Configurable via `serve.json` `sandbox` field or `--sandbox` CLI flag

- **MCP Integration**
  - Channels automatically loads MCP servers from global/project `mcp.json`
  - MCP tools registered per-session, connections auto-closed on session removal

- **Progress Events for Messaging Platforms**
  - Real-time tool execution progress sent to WeChat/Feishu during agent runs
  - Format: `[tool]: args ✅/❌` for tools, `💭 ...` for thinking process
  - Final summary sent after agent completes

- **Memory Tool**
  - `memory` tool with read/add/update/delete actions
  - Section-level operations (User Profile, Working Memory, Lessons Learned)
  - Defaults to `.vibe/memory.md` (project directory)
  - Lookup priority: `memory.path` config → `.vibe/memory.md` → `<GLOBAL_DIR>/memory.md`
  - `/api/memory` HTTP endpoint (GET/PUT) for memory access

- **Serve Channel Management**
  - `mothx serve` — start the unified API, Web UI, and channel runtime
  - `mothx serve init-config` — create `serve.json`
  - Web UI and serve APIs manage channel status, sessions, memory, webhooks, and cron jobs
  - `a2a start/stop/status/card` — A2A server management

### 📝 Changes

- WeChat iLink implementation with zero external dependencies (5 files: types/protocol/auth/crypto/wechat)
- Feishu bot with official SDK and WebSocket long-connection
- Shell hooks for pre/post tool call external scripts (JSON stdin/stdout)
- Webhook inbound routing with HMAC-SHA256 signature verification
- WebSocket uses `golang.org/x/net/websocket` (stdlib compatible)
- Serve runtime process lifecycle management

### 🐛 Bug Fixes

- **NPM Installer Packaging**
  - Fixed release packaging flow so `vibecoding-installer` always ships executable entry `bin/mothx`.
  - Added `scripts/npm-installer-wrapper.js` as the single source of wrapper logic, reused by both
    `scripts/build-npm.sh` and `scripts/build-npm-packages.sh` to avoid drift.
  - Adjusted `npm/.npmignore` and `npm/bin` handling to avoid shipping accidental build artifacts and to keep
    package manifests (`files`) explicit.

- **Channels Webhook Delivery and Filtering**
  - Webhook routes now treat unknown event types as non-matching unless the route explicitly allows `*`.
  - Added `delivery_target` to webhook routes so WeChat/Feishu delivery has a concrete recipient.
  - Updated webhook route listing and config templates to show the delivery target when present.

- **OpenAI Responses Thinking Mapping**
  - Mapped `--thinking xhigh` to `reasoning.effort: "high"` for the OpenAI Responses API.

### 🧪 Tests

- Reworked webhook router tests to wait on handler completion instead of sleeping, removing a race/flakiness source.
- Added coverage for webhook event rejection when the event type cannot be inferred.
- Added coverage for webhook delivery target handling.

## v0.1.26

### ✨ Features

- **Serve Mode** (`mothx serve`)
  - New HTTP server exposing a standard OpenAI Chat Completions API (`/v1/chat/completions`, `/v1/models`, `/health`)
  - Any OpenAI-compatible client (Cursor, Continue, Open WebUI, Python SDK, etc.) can connect directly
  - Streaming (SSE) and non-streaming responses fully supported
  - Backend powered by MothX agent loop with tool execution transparent to the caller

- **Multi-Session Support**
  - Built-in `SessionPool` for concurrent sessions, each with isolated agent, tools, and message history
  - Session association via `x_session_id` in request body; auto-created when absent
  - Configurable idle timeout (`session.idleTimeoutSeconds`) and max session limit (`session.maxSessions`)

- **Sub-Agent Support in Serve**
  - Optional `enableSubAgents` config to enable multi-agent orchestration in serve mode
  - Reuses existing `AgentFactory` / `AgentManager` / sub-agent tools with no core agent changes

- **Bearer Token Authentication**
  - Configurable via `serve.json` with `auth.enabled` and `auth.tokens` list
  - Disabled by default; `/health` endpoint always unauthenticated

- **Slash Commands via API**
  - `/clear`, `/mode`, `/model`, `/models`, `/sessions`, `/compact`, `/status`, `/skill`, `/skills`, `/help`
  - Triggered when the last user message starts with `/`; processed at the serve HTTP layer without invoking LLM
  - Responses use standard OpenAI format with `x_command` extension field

- **Tool Visibility Configuration** (`toolVisibility.mode`)
  - `"content"` (default): tool status sent as text in `content` field during streaming
  - `"sse_event"`: tool status sent as extended SSE events for custom clients
  - `"none"`: fully transparent, client sees only final text

- **System Prompt Handling** (`systemPromptMode`)
  - `"append"` (default): client system messages appended to built-in system prompt
  - `"ignore"`: client system messages discarded entirely

- **Security: allowedWorkDirs**
  - Directory whitelist for `x_working_dir` request-level overrides with path-separator-aware prefix matching
  - Three-layer security model: L1 auth + L2 directory control + L3 sandbox (bwrap)

- **Sandbox Support in Serve**
  - Configurable via `serve.json` `sandbox.enabled` / `sandbox.level` or `--sandbox` flag
  - Inherits detailed sandbox settings (allowedRead, deniedPaths, etc.) from `settings.json`

- **Serve Configuration** (`serve.json`)
  - Independent config file at `~/.vibecoding/serve.json`
  - Covers: listen address, auth, mode, sandbox, workingDir, allowedWorkDirs, session management, CORS, tool visibility, system prompt mode, request timeout, concurrency limit, logging
  - `mothx --init-serve` to generate template; `--force` to overwrite

- **Request Timeout & Concurrency**
  - `requestTimeoutSeconds` (default 1800s); streaming keeps alive as long as data flows
  - `maxConcurrentRequests` (default 0 = unlimited)

### 📝 Docs

- Added an API server proposal with full architecture, API design, security model, and implementation plan
- Updated `AGENTS.md` version note

## v0.1.25

### ✨ Features

- **Multi-Agent Mode**
  - Added opt-in `--multi-agent` support across CLI, TUI, and ACP mode
  - Added `AgentManager`, `EventRouter`, and per-agent registries so agents have isolated tools, job managers, sessions, messages, and context
  - Added `subagent_spawn`, `subagent_status`, `subagent_send`, and `subagent_destroy` tools for delegated background work
  - Added multi-agent prompt guidance and safeguards that prevent nested sub-agent spawning

- **Cron Task Support**
  - Added `internal/cron` with persistent cron store and scheduler coverage
  - Added `/cron` command entry points in multi-agent TUI workflows

- **Provider Vendor Adapter Layer**
  - Added vendor adapter registration in `internal/provider/vendor*.go`
  - Centralized provider/model creation in `internal/provider/factory`
  - Added vendor detection for DeepSeek, Xiaomi, Kimi, MiniMax, Seed, Qianfan, Bailian, Gitee, OpenRouter, Together, Groq, Fireworks, OpenAI, and Anthropic
  - Preserved existing provider config format while allowing vendor-specific defaults and generic OpenAI/Anthropic-compatible fallback
  - Added model `compat` handling for thinking formats, reasoning effort support, max token field selection, adaptive Anthropic thinking, and DeepSeek/Xiaomi assistant `reasoning_content`

### 🐛 Bug Fixes

- Auto-initialized sessions on first append so sub-agents can write session entries without requiring explicit prior initialization
- Fixed sub-agent tests to wait for background runs and clean up spawned agents before temporary directory removal
- Preserved ACP Anthropic cache-control behavior while moving provider creation to the shared factory

### 📝 Docs

- Updated `AGENTS.md` with provider factory and vendor adapter guidance
- Replaced the multi-agent implementation checklist with a completed architecture/status document
- Removed the obsolete root `todo.md`

### 🧪 Testing

- Added coverage for provider vendor resolution, provider factory creation, OpenAI/Anthropic compat behavior, multi-agent manager/router/sub-agent flows, cron storage/scheduler behavior, and session auto-initialization
- Verified with `make test` (`go test -v -race ./...`)

---

## v0.1.24

### ✨ Features

- **API Retry with Exponential Backoff**
  - Automatic retry for transient errors (5xx, network failures, rate limits) on initial HTTP connection
  - Exponential backoff: `baseDelay × 2^attempt`, capped at 30 seconds
  - Does NOT retry on user abort (`context.Canceled`), 4xx client errors, or mid-stream failures
  - Configurable via `retry` settings (`maxRetries`, `baseDelay`, `maxDelay`)
  - Agent forwards retry events as status updates visible in TUI and print mode
  - ACP mode also receives retry configuration

### 🐛 Bug Fixes

- **Anthropic `cache_control` Now Opt-In**
  - Changed default `cache_control` behavior to off (was auto-enabled for official API base URL)
  - Require explicit `cacheControl: true` in provider config to enable prompt caching
  - ACP provider creation explicitly enables `cache_control` for Anthropic

- **Anthropic Tool Result Grouping**
  - Fixed consecutive `toolResult` messages to be grouped into a single `user` message
  - Anthropic API requires all `tool_result` blocks for preceding `tool_use` to appear together before other content
  - Image blocks from tool results are now appended after all result blocks in the same message
  
- **Agent Tool-Only Loop Warning Ordering**
  - Moved the no-text tool-loop warning to be injected after tool results are appended
  - Keeps assistant -> toolResult -> warning message ordering valid for provider and session transcripts
  - Warning messages are now also persisted to session storage

### 📝 Docs

- **Comprehensive Configuration Documentation Rewrite**
  - Added missing settings: `cacheControl`, idle compression, full sandbox fields (`bwrapPath`, `allowedRead`, `allowedWrite`, `deniedPaths`, `passEnv`, `tmpSize`), `shellPath`, `shellCommandPrefix`, `sessionDir`, `skillsDir`, `theme`, `retry`
  - Documented shell command `apiKey` format (`!cmd`) for password manager integration
  - Fixed key resolution order: config `apiKey` first, then derived env var
  - Updated macOS config path documentation
  - Added top-level fields reference table with all defaults
  - Added per-platform defaults for sandbox paths and env vars
  - Improved examples with Claude provider `cacheControl`, idle compression, project-level overrides, and custom sandbox paths

### 🧪 Testing

- Added retry tests covering `IsRetryable`, `RetryDelay`, and `FormatRetryMessage`
- Added Anthropic provider tests for consecutive tool result grouping
- Added a regression test covering tool-only warning placement after tool results


---

## v0.1.23

### 🛠 Improvements

- **DeepSeek Thinking Format**
  - Added `thinkingFormat: "deepseek"` for DeepSeek reasoning requests
  - OpenAI-compatible requests now send `thinking: {type: "enabled"}` with `reasoning_effort`
  - Anthropic-compatible requests now send `thinking: {type: "enabled"}` with `output_config.effort`
  - Kept `thinkingFormat: "xiaomi"` as the legacy thinking-only format

### 🧪 Testing

- Added provider tests covering the new `deepseek` thinking format for both OpenAI- and Anthropic-compatible requests

### 📝 Docs

- Updated `anthropic-api` skill and configuration docs for the new `thinkingFormat` option

---

## v0.1.22

### ✨ Features

- **CLI/TUI MCP Auto-Loading**
  - CLI/TUI startup now loads global and project `mcp.json`, connects configured MCP servers, and registers MCP tools before the agent tool list is frozen

### 🐛 Bug Fixes

- **Markdown Rendering Style**
  - Switched CLI print mode and TUI markdown rendering from Glamour auto-style detection to the fixed `dark` style for more consistent terminal output

### 🧪 Testing

- Added MCP config loader coverage for placeholder template filtering

### 🛠 Improvements

- **Shared MCP Runtime**
  - Moved MCP connection/tool registration out of ACP-only code into a shared runtime used by ACP and normal CLI/TUI sessions
  - Starter-template placeholder MCP servers are ignored during automatic startup loading

---

## v0.1.21

### ✨ Features

- **Plan/Apply Workflow**
  - Added a built-in `plan` tool for structured task plans with `pending`, `running`, `done`, and `failed` step statuses
  - TUI now shows the current task plan and records plan updates in the transcript
  - Print mode and ACP now surface plan updates for non-interactive and editor-client flows

- **Apply Confirmation**
  - Added `approval.confirmBeforeWrite` to require approval before `write` and `edit` in agent mode
  - Enabled write/edit confirmation by default in generated settings
  - TUI approval prompts summarize write content by byte size instead of dumping full file content

- **MCP Config Commands**
  - Added `/init_mcp` to create project/global `mcp.json` with `basic`/`full` templates and optional `--force`
  - Added `/mcps` to list MCP servers from global and project `mcp.json` files
  - MCP config is now maintained in standalone `mcp.json` (separate from `settings.json`)

### 🧪 Testing

- Added coverage for the `plan` tool and write/edit approval gating
- Added HTTP-based MCP integration tests for tool/resource/prompt registration and callback paths
- Added SSE-based MCP integration tests for stream callbacks and message endpoint request/response flow

### 🛠 Improvements

- **ACP MCP Hardening**
  - Added MCP transport support for `http` and `sse` (alongside existing `stdio`)
  - Added MCP initialize/tool-discovery timeouts to avoid hanging ACP sessions
  - Added paginated `tools/list` fetching with upper page bounds
  - Added MCP `resources/*` and `prompts/*` discovery and tool registration
  - Added duplicate MCP server-name detection and MCP tool-name de-duplication
  - Added MCP inbound request/notification handling (`ping`, progress/logging/cancel notifications)
  - Added bridge for inbound `sampling/createMessage` to the active ACP provider/model
  - Added stricter close/error propagation

---

## v0.1.20

### ✨ Features

- **Structured File Change Reporting**
  - `write` and `edit` now attach structured file diff metadata to tool results
  - TUI tool details show full unified diffs while collapsed tool rows keep a compact `+N -N` summary
  - Print mode now emits clear file change summaries for non-interactive runs
  - ACP tool updates include diff metadata in raw output for compatible clients

### 🧪 Testing

- Added coverage for structured diff metadata from `write` and `edit`

---

## v0.1.19

### ✨ Features

- **TUI Tool Details Modal**
  - Replaced `Ctrl+O` toggle-expand with a scrollable full-screen modal overlay showing all tool calls and results
  - Supports PgUp/PgDn, Up/Down, Home/End navigation; Esc/Ctrl+O/q to close
  - Tool headers now display file paths; removed content truncation in tool args display
  - Write tool results show diff summary in the one-line summary line
  - Key input is blocked while the modal is open to prevent accidental actions

- **Write Tool Diff Summary**
  - `write` tool now computes LCS-based line-level diff when overwriting files
  - Returns structured diff info (`+N -N` with line ranges) in the tool result
  - Skips diff computation for very large files (>200K line pairs) to avoid memory pressure

### 🛠 Improvements

- **Unified Shell Args Across Sandbox Backends**
  - All sandbox backends (`none`, `mac`, `windows`) now use `platform.ShellArgs()` for cmd.exe/PowerShell argument construction
  - Fixes Windows cmd.exe and PowerShell commands in sandboxed execution modes
  - `ShellArgs` now normalizes shell name to lowercase before matching

### 🧪 Testing

- Added `TestNoneSandboxWrapCommandUsesPlatformShellArgs` covering cmd.exe and PowerShell argument generation

---

## v0.1.18

### 🐛 Bug Fixes

- **TUI Nil Pointer Panic**
  - Fixed a nil pointer panic in `printMessageOnce` when `printedMessageIdx` map was not initialized
  - Added nil check before accessing the map in the message printing logic

- **Stream Commit Before Tool Execution**
  - Added `commitActiveStream()` method to flush streaming content (thinking and assistant messages) to output before tool execution
  - Now properly commits active stream before `EventToolCall` and `EventToolApprovalRequest` handling
  - Ensures thinking and partial assistant responses are visible when tools run or approval is requested

### 🧪 Testing

- Added `TestHandleAgentEventCommitsStreamBeforeApproval` regression test for stream commit ordering

---

## v0.1.17

### 🛠 Improvements

- **TUI Native Scrollback**
  - Reworked TUI history rendering so completed messages are printed into the terminal's native scrollback instead of a fixed-height viewport
  - Removed the virtual scrollbar and mouse-capture approach; mouse wheel scrolling now uses normal terminal history behavior
  - Kept live streaming content, input, footer, context/cache status, and tool output controls in the Bubble Tea view

- **TUI Request Timers**
  - Added per-request elapsed time display while a response is running
  - Footer now keeps the last request duration after completion

- **Event Loop Decoupling**
  - Added shared agent event consumption helpers
  - Split the TUI agent-event bridge out of the main app file and reused the event loop from CLI print mode

- **Windows Console Compatibility**
  - Enabled Windows virtual terminal console modes where available for better PowerShell rendering on Windows 10

### 🐛 Bug Fixes

- Fixed a TUI startup deadlock caused by printing initial/session history before Bubble Tea had started consuming program messages
- Fixed an agent message-history data race found by `go test -race`
- Fixed mock provider cancellation handling for already-canceled contexts

### 🧪 Testing

- Full `make test` now passes with race detection
- Added TUI regression coverage for startup history printing without blocking
- Hardened tests that depend on local HTTP listeners or default home-directory session paths in restricted environments

---

## v0.1.16

### 🛠 Improvements

- **Session Open by ID or Path**
  - New `OpenByPathOrID` function allows opening sessions by either file path or session ID
  - `OpenByID` now supports prefix matching with ambiguity detection
  - `ContinueRecent` initializes new sessions immediately so they are ready for messages

- **Session Save Error Handling**
  - `AppendMessage` and `AppendCompaction` now return errors to the caller
  - Agent loop surfaces session-save failures as `EventError` instead of silently dropping them

- **Vendored Tool Test Guard**
  - Makefile `test` target now depends on `prepare-vendored` and a new `test-vendored` check
  - Tests fail early with a clear message if `rg`/`fd` binaries are missing for the current platform

### 🧪 Testing

- Added CLI flag parsing tests for root and ACP subcommands
- Added settings merge tests covering project overrides and environment variables
- Added session tests for `OpenByPathOrID`, prefix ambiguity, corrupt lines, and parent chain tracking

---

## v0.1.15

### 🐛 Bug Fixes

- **Vendored Search Tool Availability**
  - Fixed `grep` and `find` so they prepare embedded `rg` / `fd` binaries on demand instead of failing when vendored tools have not been extracted yet
  - Restored executable permissions for already-extracted vendored binaries to avoid `permission denied` failures on reuse

- **Bash Tool Result Handling**
  - Fixed bash tool responses to report stdout, stderr, working directory, and exit code in a stable structured format
  - Preserved non-zero command exits as normal tool results with explicit `exit_code` output instead of mixing shell failures into transport-level errors
  - Standardized empty stdout/stderr rendering as `(no output)` for more predictable downstream handling

---

## v0.1.14

### 🐛 Bug Fixes

- **Session Continue Context Injection (`-c`)**
  - Fixed a TUI state coupling issue where continued sessions could display history but fail to inject that history into the model context for follow-up prompts
  - Split session history state into separate UI-display and agent-injection flags to ensure resumed conversations keep prior context
  - Reset agent history-injection state consistently when the agent is recreated (abort/mode/model/skill/session switches)
  - Added missing TUI handlers for `EventStatus` and `EventMessageStart` so status/warning messages are rendered reliably

### 🧪 Testing

- Added regressions that cover:
  - history injection when UI history is already loaded
  - real startup ordering (`Init()` history load, then follow-up input) for continued sessions

---

## v0.1.13

### 🐛 Bug Fixes

- **Streaming Event and Tool Call Robustness**
  - Preserved terminal agent events in the TUI event listener so done/error/status handling is not dropped during streaming
  - Added Anthropic thinking signature streaming and replay support, and surfaced SSE `error` events as proper stream errors
  - Generated fallback tool call IDs for OpenAI-compatible streamed tool calls when providers omit IDs, with an extra defensive fallback in the agent loop

- **Sandbox Environment Inheritance**
  - Fixed `none` sandbox execution so commands inherit the parent environment, including variables such as `$HOME`
  - Clarified bubblewrap environment override handling to match runtime behavior

### 🛠 Improvements

- **Vendored Tool Build Flow**
  - Unified build and distribution targets around `prepare-vendored`
  - Removed the old `vendored-tools` release step and deprecated the stale extract helper script

- **Documentation Site Layout**
  - Expanded the docs landing page content width for better large-screen readability

- **Package Metadata**
  - Updated npm package versions for installer packages

### 📖 Documentation

- Updated README and docs landing pages to highlight safer approval handling, unified cache metrics, and consistent provider debugging
- Simplified `AGENTS.md` guidance for repository agents

### 🧪 Testing

- Added bash tool output coverage for stdout-only, stderr-only, no-output, and non-zero exit cases
- Added TUI regression tests for status/warning rendering and done/error event passthrough
- Added OpenAI streaming regression coverage for tool calls with missing IDs

---

## v0.1.12

### 🐛 Bug Fixes

- **Unified Cache Hit Rate Semantics**
  - Restored cache hit rate calculation to use the full prompt footprint (`CacheRead / TotalInputTokens()`)
  - Aligned CLI print mode token display with TUI cache-aware totals
  - Updated Anthropic cache tests and shared provider usage tests to match the unified definition

- **Approval Safety in Non-Interactive and YOLO Flows**
  - Made `bashBlacklist` effective in approval checks with higher priority than `bashWhitelist`
  - Blacklisted bash commands now still require approval in `yolo` mode
  - `--print` mode now fails fast instead of auto-approving commands that would require user confirmation

### 🛠 Improvements

- **Debug Output Consistency**
  - `--debug` now also enables provider-level request/response debug output
  - Applied the same behavior to ACP mode

- **Cross-Platform Path Handling**
  - Replaced string-based `.skills` path construction with `filepath.Join(...)`

### 📖 Documentation

- Updated CLI reference to document stricter `--print` behavior and debug output behavior
- Updated configuration guide for approval precedence and `VIBECODING_DEBUG`
- Updated root README and documentation landing pages to highlight safer approval handling, unified cache metrics, and provider debug behavior

### 🧪 Testing

- Added approval behavior tests for whitelist/blacklist and `yolo` mode
- Added print mode regression test for approval-required tool calls
- Expanded cache-related provider tests to cover the unified cache hit rate definition

---

## v0.1.11

### 🛠 Improvements

- **Command Structure Refactoring**
  - Extracted root command creation into separate function for better testability
  - Added unit tests for command initialization and configuration
  - Improved code modularity and maintainability

### 📖 Documentation

- **License & Documentation Updates**
  - Added MIT license file
  - Added Chinese README (README_zh.md) for broader accessibility
  - Updated npm package versions

---

## v0.1.10

### ✨ Features

- **ACP Support Documentation**
  - Added ACP (Agent Client Protocol) support documentation to READMEs
  - MothX can run as an ACP stdio agent for editor integrations
  - Compatible with VS Code, Zed, and JetBrains IDEs (IntelliJ IDEA/WebStorm) via ACP plugins

### 📖 Documentation

- Updated main README.md with ACP support feature
- Updated English README with features section
- Updated Chinese README with features section

---

## v0.1.9

### 🐛 Bug Fixes

- **TUI Deferred Render Goroutine Safety**
  - Fixed `scheduleRender` calling `updateViewportContent` from background goroutine without marshalling back to Bubble Tea's UI goroutine
  - Added `renderRequestMsg` type and `program.Send()` to properly marshal UI updates
  - Added `program *tea.Program` field and `SetProgram()` method for deferred UI scheduling

### 🛠 Improvements

- **TUI Abort Clears Queued Input**
  - Clear input queue and reset input state on manual abort and mode change
  - Prevents buffered keystrokes from executing after abort

- **Assistant Slot Reservation**
  - Added `EventTurnStart` handling to reserve display slot before text deltas arrive
  - Prevents tool output from shifting assistant message index mid-stream
  - Added empty raw markdown check in `updateViewportContent`

- **Tool Prompt Snippets**
  - Added "(preferred for ...)" hints to `read`, `ls`, `grep`, `find` tool descriptions
  - Reordered tool registration: read-only tools registered before write/edit/bash

### 🧪 Testing

- Added `TestHandleAgentEventReservesAssistantSlotBeforeTextDelta` test
- Added `TestAbortClearsQueuedInput` test

---

## v0.1.8

### 🐛 Bug Fixes

- **Token Counting with Cache-Aware TotalTokens**
  - Fixed Anthropic `TotalTokens` calculation to include `CacheRead` and `CacheWrite` tokens
  - Added `PromptTokens()` and `TotalInputTokens()` helper methods to `Usage` struct
  - Updated `CacheInfo()` to use `TotalInputTokens()` as denominator for accurate cache hit rates
  - Updated TUI to display correct token counts including cache tokens

### 🧪 Testing

- Added comprehensive tests for `PromptTokens()` and `TotalInputTokens()` helper methods
- Updated Anthropic provider tests with `TotalTokens` validation

---

## v0.1.7

### 🐛 Bug Fixes

- **Anthropic Provider Tool Use Serialization**
  - Fixed `tool_use` content blocks missing `input` field when tool has no arguments
  - Changed `Input` field from `map[string]interface{}` to `*map[string]interface{}` so `omitempty` only checks nil pointer, not empty map
  - Fixes API errors when using models like Xiaomi MiMo with Anthropic-compatible endpoints

---

## v0.1.6

### ✨ Features

- **Session Management Command**
  - Added `/sessions` command for browsing and managing project sessions
  - Supports listing, switching, clearing, and deleting sessions
  - Shows session details including file path and message count

### 🐛 Bug Fixes

- **Sandbox Initialization**
  - Fixed sandbox initialization validation and bwrap multiarch compatibility
  - Improved error handling for sandbox setup

### 📖 Documentation

- Updated AGENTS.md with current version information
- Formatted Go code for consistency

---

## v0.1.5

### ✨ Features

- **DeepSeek V4 Default Models**
  - Updated default model specs to DeepSeek V4 (Flash and Pro)
  - 1M context window, up to 384K max output tokens
- **Install Script Improvements**
  - Install scripts now show config directory path on completion

### 🐛 Bug Fixes

- **Windows IME Support**
  - Fixed Windows IME (CJK input) support in terminal
  - Fixed shell command resolution on Windows
  - Added config loading diagnostics for troubleshooting
- **Musl Deb Packages**
  - Fixed invalid dpkg architecture names for musl deb packages

### 🛠 Improvements

- **Configuration Simplification**
  - Removed `auth.json` support — all credentials now in `settings.json` only
  - Cleaner config path with single source of truth

### 📖 Documentation

- Clarified that OpenAI/Anthropic API-compatible services are also supported
- Removed all `auth.json` references from docs and install scripts
- Added expanded Windows `%APPDATA%` path examples
- Clearly distinguished Windows vs Linux/macOS config paths

---

## v0.1.4

### ✨ Features

- **Linux musl Build Support**
  - Added `make build-linux-musl` target for statically linked musl binaries (amd64 + aarch64)
  - musl tarballs produced via `dist-tarball` and `dist` targets
  - musl Debian packages produced via `dist-deb` target (amd64-musl / arm64-musl)
  - npm packages: `vibecoding-installer-linux-musl-x64` and `vibecoding-installer-linux-musl-arm64`
  - npm uses `libc` field for proper musl/glibc resolution (npm >=9.4)
  - postinstall.js auto-detects musl vs glibc on Linux

---

## v0.1.3

### ✨ Features

- **Versioning Rules**
  - Added version number management rules with base-10 carry-over (e.g., v0.1.9 -> v0.2.0)
  - Documented changelog rules: only write in docs/en/changelog.md and docs/zh/changelog.md
  - No separate release notes files allowed

---

## v0.1.2

### ✨ Features

- **Prompt Cache Optimization**
  - Implemented prompt cache optimization following LLM_Agent_Cache.md strategy
  - Cache system prompts and static context across multiple turns
  - Reduces API costs by reusing cached tokens for repeated prefixes

- **TUI Markdown Syntax Highlighting**
  - Assistant messages in TUI now have markdown syntax highlighting
  - Code blocks, headers, and formatting are visually distinguished
  - Improves readability of LLM responses

### 🐛 Bug Fixes

- **Security & Correctness**
  - Resolved critical security, race condition, and correctness issues
  - Addressed high and medium severity correctness issues across codebase
  - Removed dead code and improved overall code correctness

- **TUI Stability**
  - Fixed TUI startup hang caused by `clearStdin` blocking on unsupported stdin
  - Fixed TUI assistant message rendering broken by ANSI escape codes in prefix check

### 🛠 Improvements

- **Code Quality**
  - Addressed remaining medium severity issues across codebase
  - npm package versions updated

---

## v0.1.1

### ✨ Features

- **Cache Hit Rate Display**
  - Footer now shows cumulative cache hit percentage across all turns
  - Cache percentage is highlighted when hit rate ≥ 50% for quick visibility
  - Per-turn cache read/write counts displayed in token usage line

- **Proxy Compatibility**
  - Handle proxies that send usage fields in `message_delta` instead of `message_start`
  - Handle OpenAI proxies that split usage across multiple SSE chunks (first-wins per field)
  - Fixed missing space before `$` in print-mode token summary line

### 🛠 Improvements

- **Code Quality**
  - Extracted `Usage.CacheInfo()` to eliminate 3× duplicated cache display logic
  - npm package versions now use `v`-prefixed format (e.g. `v0.1.1`)
  - Normalized JSON formatting across all npm package.json files

### 🧪 Testing

- Added 37 unit tests for `CacheInfo()`, `formatCachePercent()`, and `renderFooter()` cache section
- Added 12 httptest integration tests for Anthropic and OpenAI SSE cache token parsing

---

## v0.1.0

### ✨ Features

- **Xiaomi MiMo Thinking Format Support**
  - Added `thinkingFormat` configuration option for Xiaomi MiMo API
  - OpenAI provider: MiMo endpoints use `thinking: {type: "enabled"}` format
  - Anthropic provider: MiMo endpoints omit `budget_tokens`
  - URL auto-detection: auto-detects `xiaomimimo` endpoints when `thinkingFormat` is not set
  - Debug logging: enabled via `VIBECODING_DEBUG` environment variable

### 🛠 Improvements

- **Configuration Flexibility**
  - `thinkingFormat` passed from config to provider, no longer relies solely on URL detection
  - Anthropic `budget_tokens` changed from required to optional (pointer type + `omitempty`)

---

## v0.0.9

### ✨ Features

- **Image Support in Tools**
  - `read` tool now supports reading image files (PNG, JPEG, GIF, WebP)
  - Images are returned as base64-encoded data with MIME type information
  - LLMs can now analyze and understand image content
  - Supported formats: `.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`

- **Rich Content Tool Results**
  - New `ToolResult` struct supports both plain text and rich content blocks
  - Tools can now return text + images in a single result
  - New factory functions: `NewTextToolResult()` and `NewImageToolResult()`

- **Model Switching**
  - `/model <id>` command allows switching models in interactive mode
  - `/model` without arguments shows current model and available options
  - Agent resets automatically when model is switched

- **Enhanced Help System**
  - `/help` command now shows detailed command descriptions
  - Added keyboard shortcuts reference (Tab, Esc, Ctrl+O, PgUp/PgDn)

### 🛠 Improvements

- **Context Token Estimation**
  - Fixed double-counting issue when both `Content` and `Contents` are present
  - Image tokens estimated as ~1200 tokens per image

- **Provider Message Conversion**
  - OpenAI: Images in tool results sent as supplementary user messages
  - Anthropic: Images sent as separate user messages alongside tool_result

### 🧪 Testing

- Added `TestReadToolImage` test case for image reading functionality
- All tool tests updated for new `ToolResult` return type

---

## v0.0.8

### ✨ Features

- **NPM Multi-Architecture Split Packages**
  - Split the npm package from a single all-platform bundle (~60MB) into 6 platform-specific packages (~10MB each)
  - Users now only download the binary for their current platform, reducing install size by 83%
  - Uses npm `optionalDependencies` + `os`/`cpu` fields for automatic platform matching
  - Main package `vibecoding-installer` is only ~2KB, links the correct platform package via `postinstall`

### 🛠 Improvements

- **Build System**
  - Added `scripts/build-npm-packages.sh` to generate platform-specific npm packages
  - Added `make npm-packages`, `make npm-pack`, `make npm-publish-all` targets
  - `sync-npm-version.sh` now syncs versions across all platform packages

---

## v0.0.7

### ✨ Features

- **Cross-Platform Sandbox Support**
  - Sandbox now supports macOS and Windows in addition to Linux
  - macOS uses `sandbox-exec` for process isolation
  - Windows uses restricted process creation without network access
  - Platform-specific sandbox implementations selected automatically

- **Repository Rename**
  - Module path renamed to `github.com/oschina/mothx`
  - All imports, documentation, and scripts updated accordingly

### 🛠 Improvements

- **Platform-Specific Process Handling**
  - Extracted `SysProcAttr` configuration into build-tagged files (`bash_unix.go`, `bash_windows.go`)
  - Background child process cleanup now works correctly on all platforms
  - `Setpgid` only set on Unix systems; Windows uses `CREATE_NEW_PROCESS_GROUP`

### 📖 Documentation

- Updated all GitHub URLs to new repository location
- Added v0.0.6 and v0.0.7 release notes

---

## v0.0.6

### 🛠 Improvements

- **Bash Tool Reliability**
  - Fixed background child process hanging issue
  - Added `WaitDelay` to prevent shell from waiting indefinitely on background children
  - Properly handle `exec.ErrWaitDelay` errors

- **NPM Installation**
  - Added npm package for installation via `npm install -g vibecoding-installer`
  - Automatic binary download during `postinstall`

### 📖 Documentation

- Added npm installation instructions
- Removed redundant markdown files from docs root
- Added v0.0.5 release notes

---

## v0.0.5

### ✨ Features

- **Non-root Installation**
  - `install.sh` now supports installation without root or sudo
  - Auto-detects writable install directory: uses `/usr/local/bin` if writable, otherwise falls back to `~/.vibecoding/bin`
  - Removes all `sudo` calls — user-level installation never requires elevated privileges

- **Automatic PATH Setup**
  - Auto-detects user's shell (bash, zsh, fish) and configures PATH in the appropriate config file
  - Supports `.bashrc`, `.bash_profile`, `.zshrc`, `.zshenv`, `config.fish`, and `.profile`
  - Skips configuration if PATH entry already exists (no duplicates)
  - Fish shell uses `set -gx PATH` syntax; bash/zsh use `export PATH=...`

### 🛠 Improvements

- **Environment Variables**
  - `INSTALL_DIR` — override the install directory (unchanged)
  - `AUTO_SETUP_PATH=0` — disable automatic PATH configuration
  - Better error messages for permission issues

- **Install Experience**
  - Shows install directory and PATH auto-setup status at the start
  - Cleaner output with colored status messages

### 📖 Documentation

- Added v0.0.5 release notes

---

## v0.0.4

### ✨ Features

- **Agent Mode Approval Mechanism**
  - Bash commands in Agent mode now require user approval
  - Configurable `bashWhitelist` for auto-approved command prefixes
  - Configurable `bashBlacklist` for commands always requiring approval
  - TUI displays approval prompt; user responds with `y`/`yes` or `n`/`no`
  - Approval requests can be cancelled via `abort`

- **Mode Permission Matrix**
  - Plan mode: Read-only tools (read, grep, find, ls)
  - Agent mode: Read/write auto-execute, bash requires approval
  - YOLO mode: All tools auto-execute
  - Updated system prompts with explicit permission matrix

### 🛠 Improvements

- **Default Approval Whitelist**
  - Default whitelist: `go`, `make`, `git`, `npm`, `yarn`, `node`, `python`, `pip`
  - Customizable in `settings.json`

- **Mode Switch Feedback**
  - Mode switching now shows detailed permission descriptions
  - `/mode` command displays full permission list for current mode

### 📖 Documentation

- Added approval configuration section
- Updated security docs with approval mechanism details
- Added v0.0.4 release notes

---

## v0.0.3

### ✨ Features

- **Session History Loading**
  - Display session info (file path and message count) when continuing or opening sessions
  - Load and display historical messages from previous sessions in TUI
  - Load history messages into agent context for continuity
  - Reset agent on abort to ensure clean state for next request

### 🛠 Improvements

- **Build & Distribution System**
  - Restructured Makefile with clear per-platform build and dist targets
  - Added `dist-linux`, `dist-darwin`, `dist-windows` targets
  - Added `build-zip.sh` for Windows zip packages
  - Added `checksums` target for release verification
  - Updated `build-deb.sh` and `build-tarball.sh` to support all platforms

### 📖 Documentation

- Added GitHub repository button in documentation site header
- Added v0.0.2 release notes

---

## v0.0.2

### ✨ Features

- **One-line Installation Scripts**
  - `install.sh` for Linux/macOS - downloads from GitHub Releases automatically
  - `install.ps1` for Windows PowerShell - supports custom install directory via `VIBECODING_INSTALL_DIR`
  - Both scripts detect platform/architecture, verify checksums, and configure PATH

- **Documentation Redesign**
  - Redesigned with Google Material Design style
  - Default language changed to English
  - Added hash routing for easy document sharing (e.g., `#/en/README`, `#/zh/configuration`)
  - Added logo to header and README

- **Brand Assets**
  - Added `docs/assets/icon.svg` (512×512) for packaging
  - Added `docs/assets/mothx.png` for README and small displays
  - Minimal, professional design with slate color palette

- **Build System**
  - Added `make build-windows` target (amd64 + arm64)
  - Added `make build-linux` and `make build-darwin` targets
  - Updated `make build-all` to use platform-specific targets

- **Documentation**
  - Added `docs/en/skills.md` for Skills system
  - Updated installation instructions in README and getting-started guides

### 🐛 Bug Fixes

- Moved assets to `docs/assets/` for proper GitHub Pages deployment

---

**Full Changelog**: https://github.com/oschina/mothx/compare/v0.1.26...v0.1.27

