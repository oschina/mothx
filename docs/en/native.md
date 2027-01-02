# MothX Native Desktop Client

MothX Native is the **primary desktop client** for MothX. It is a pure-Go
application built with [MyGo](https://github.com/egoist/mygo)'s `ui` package:
every widget is drawn by the app itself — no HTML, no JavaScript, no webview,
no Electron. It is a **pure ACP (Agent
Client Protocol) client**: it launches a `mothx acp` child over stdio and
speaks ACP v1 (newline-delimited JSON-RPC 2.0) plus the additive `mothx.dev`
extensions. Sessions, runs, settings, providers, skills, knowledge bases, and
every management surface stay Runtime-owned; Native only projects them.

> **Status:** Native is the primary desktop client. Release pages publish
> Native desktop artifacts automatically on version tags.


## Messaging channels

Open Settings → Channels to configure WeChat, Feishu or QQ. Configure a model first, then save the channel's working directory and credentials. Choose **Apply saved config** to start the channel service with those settings. **Start service**, **Stop service** and **Refresh status** control and inspect the service hosted by the ACP child. Closing Native stops this service.

For WeChat or QQ, choose **Scan to connect** to display the QR code. Use **Refresh scan status** to check confirmation from your phone. Successful login saves credentials on the host and enables the channel. Use **Refresh status** to check the transport connection. Stored credentials appear as configured flags. The delivery list shows failed operations and supports retrying eligible transient failures.

The runtime advertises `manageChannels` for configuration, `manageQQChannel` for QQ configuration and `manageChannelRuntime` for live controls. All operations use `mothx/manage/channels/*` over the existing ACP connection.

## Install

Download the asset for your platform from the release page
(`mothx-native-<version>-<platform>-<arch>`):

- **Linux amd64:** raw binary, `.deb`, `.tar.gz`, or `PKGBUILD`.
- **macOS universal:** `.dmg`.
- **Windows amd64:** portable `.exe` or `-setup.exe` installer.

Native needs a `mothx` runtime binary. It resolves, in order: the launch
argument `--mothx-bin`, the binary persisted in Settings → Runtime,
`MOTHX_BIN`, the bundled runtime, `PATH`, then the repository's `../bin/mothx`
development fallback. The persisted choice is client-shell launch state only; it is never
written to `settings.json`/`serve.json`. If a selected binary fails to start
or initialize, Native rolls back to the previous choice automatically.

On a fresh checkout, run `make ui-install` and `make ui-build` from the repository
root to build the Web UI embedded in the runtime.

```sh
make native-install      # install the app and its matching runtime
make native-build        # bin-style stripped binary in native/build/
make native-dist         # package for the current platform
make native-dist-linux   # linux/amd64 (deb, tar.gz, PKGBUILD)
make native-dist-darwin  # darwin/universal
make native-dist-windows # windows/amd64
```

`make native-install` puts `mothx-native` in the directory reported by `go env GOBIN`
(default `$GOPATH/bin`) and its runtime in `<os>-<arch>/bin/` under that directory.
With the Go binary directory on your `PATH`, launch the app with `mothx-native`.

## What you get

- **Tasks:** project/recent/ungrouped sidebar with per-session menus, cursor
  pagination, pinning, project grouping, rename, fork, delete, and workdir
  changes. Sidebar search highlights matches in session titles and project
  names as you type. In the paginated History view, click **Search** to
  highlight matches in titles, workspaces, providers, and models within the
  selected scope.
- **Chat:** streaming Markdown and collapsible summaries of consecutive reasoning
  and tool calls. A collapsed summary previews the latest reasoning as it arrives
  and shows elapsed thinking time when available. Expand it to review the steps
  in order. Select text in a reply or expanded reasoning, right-click, and
  choose **Quote in composer** to add a Markdown quote to the current draft.
  Replies and expanded reasoning underline links and add padding around inline
  code. Hover over a clipped tool title or artifact filename to see it in full.
  Chat also includes tool cards with input, diffs, and output, plan cards,
  and a plan progress side panel
  (including the Runtime-provided plan title/note), inline approval/question
  cards with deadlines (multi-property elicitation forms render one field per
  schema property and answer as content keyed by property name), inline
  sub-agent lifecycle cards with a live running/total header count, structured
  error cards, inline images, artifact preview/save, full-transcript copy and
  export.
- **Composer:** mode, provider/model/thinking picker with capability badges,
  expert binding (replacement forks), sandbox/browser/web-search capabilities,
  attachments (workspace files as links, outside files and clipboard images
  embedded), slash commands, and a workspace menu backed by recent-directory
  history. Drag a file over the composer to see **Release to attach**. Drop it
  to add it to the draft. Hover over a clipped attachment name to read it in full.
  Slash commands can be typed in the conversation: `/browser [on|off|status]`
  and `/subagent [on|off|status]` toggle session capabilities, and `/esm`
  creates, inspects or controls an ESM objective (`/esm <objective>`,
  `/esm edit <objective>`, `/esm pause`, `/esm resume`, `/esm clear`,
  `/esm guide <text>`). The Runtime and the shared ESM core execute them and
  Native only renders the result; pause, resume and clear are refused while a
  run is active.
- **Pages:** Skills (command cards + SkillHub marketplace), Automation (cron),
  Library (knowledge-base status), each with page-level management dialogs.
- **Settings:** the full management surface — application defaults,
  providers, MCP, skills, SkillHub, experts, environment,
  channels + deliveries, memory, cron, serve, knowledge bases, stats — plus
  local Appearance (theme, language, home preset/logo/background with an
  app-wide or home-only scope), Runtime (connection, doctor, logs, binary
  choice), and About.
  Under **Appearance → Home background**, set opacity and brightness to 100%
  and blur to 0 to preserve the image's colors and detail. Lower opacity to
  let the theme background show through. Brightness and blur adjust independently.
- **Collaboration:** isolated git worktrees and the read-only sub-agent
  roster/transcript.
- **Shell:** light/dark/system theme, Chinese/English UI, toasts, background
  run caches per session, and background-approval attention badges.

A fresh process gives the first draft a private
`~/MothX/mothx_projects_*` quick-start directory; explicitly picked directories
are remembered only as picker history. A **New Task** draft inherits no
directory: the shell asks for one when the task is created and asks again at
send time if it is still unset (cancelling keeps the draft). Until a directory
exists, the provider/model menu is projected from the provider catalog, before
`draft-config-options` can resolve a cwd. Both are
presentation state in
`native-preferences.json` (theme, language, home appearance, runtime binary,
directory history) — never session or configuration authority.

Feature-gated panels behave the same way: if a panel is missing, the runtime
did not advertise its feature key — update the runtime binary, not the shell.

## Troubleshooting

- **Linux:** Native draws its own window but still needs a display server
  (X11/Wayland). Headless hosts should use the TUI or `mothx serve` + Web UI.
- **Runtime does not start:** check Settings → Runtime for the resolved
  binary and origin; a failed custom-binary switch rolls back automatically.
- **Approval/question never resolves:** the Runtime decision timeouts
  (`MOTHX_ACP_PERMISSION_TIMEOUT` / `MOTHX_ACP_QUESTION_TIMEOUT`) apply
  unchanged; unrecoverable pending decisions are terminalized by the Runtime.

## Development

```sh
make native-dev    # run from source
make native-test   # transcript reducer + headless UI tests
make native-vet    # go vet + MyGo lifetime/goroutine checks
```

The headless tester renders every page offline; English scans fail on any
untranslated Chinese UI, and pixel probes pin the background layering.
## Code layout

`native/main.go` is only the entry point. The implementation lives in private
`internal/` packages: `internal/acp` (stdio JSON-RPC transport and wire payloads),
`internal/i18n`, `internal/icons`, `internal/kit` (shared palette/widgets), and
one package per Runtime-managed domain under `internal/feature/*` (providers,
skills, SkillHub, MCP, knowledge, experts, cron, channels, env, memory, stats,
serve, and ACP workers). `internal/desktop` is the composition shell for the app
lifecycle, session/run state, transcript/composer, task tree, History, worktree,
collaboration, and page layout. Its implementation is split by concern across
`app_*.go` (state/lifecycle, connection, session catalog and flow, composer,
decisions, settings) and `view_*.go` (root view, chrome, sidebar, pages, chat,
transcript, message cards, composer); the alias files keep the shell's feature
vocabulary thin, and `internal/feature/hosttest` provides the shared fake Host
for feature-package guard tests. Business packages never import the shell; the
shell implements the narrow `Host` interface each feature declares.
