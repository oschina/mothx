# AGENTS.md

Guidance for AI coding agents working in this repository. Read this file before exploring or editing code. Keep changes focused, preserve existing behavior and APIs, and validate the smallest relevant scope.

**How to read this file.** §1–§3 orient you: what the project is, where things live, and how to build and test. §4 is the canonical architecture contract — every ownership and boundary rule is stated there once, and it wins if another section appears to differ. §5 lists working conventions, §6 the hard prohibitions, §7 the tests required for a given kind of change, and §8 the reference documents.

## 1. Project snapshot

- **Purpose:** MothX (`mothx`) is a terminal AI coding assistant with provider adapters, streaming agent execution, tools, sessions, sandboxing, skills, workflows, serve/API mode, messaging channels, and SDK support.
- **Primary language:** Go 1.27 (`go.mod`), with a Cobra CLI and Bubble Tea/Lipgloss TUI.
- **Frontend:** Svelte 5 + Vite in `ui/`; the built UI is embedded into the Go binary.
- **Native:** the primary desktop client, pure Go in `native/` (nested module) using MyGo's self-drawn `ui` package — no HTML/JS/webview. It is a **pure ACP** projection: one stdio JSON-RPC client, feature-gated management panels, and Native-local presentation preferences only (`native-preferences.json`); it never reads `settings.json`, `serve.json`, or a database directly.
- **Packaging:** npm installer packages under `npm/` and a Python installer package under `pypi/`.

## 2. Repository map

### 2.1 Agent core and runtime

- `internal/agent/` — core agent loop, events, context handling, tool execution, sub-agents, and system prompts. The loop constructs prompts, streams provider events, executes tools, records usage, handles compaction, and continues until completion; reuse it rather than creating parallel agent logic.
- `internal/agentruntime/` — the authoritative front-end-neutral runtime layer: shared `SessionRuntime`/`Builder` resource assembly, `ResolveSource`/`ResolvePolicy` mode wiring, `ExecutionRuntime` durable run lifecycle, `DecisionService`/`DecisionRecord` replay, MCP lifecycle, attachment/artifact ownership, knowledge orchestration, and coordinated shutdown for TUI, CLI, WebUI/API, channels, and ACP. See §4.
- `internal/expert/` — discovery and validation of built-in, global, and project Expert/Expert Team bundles. A session's resolved identity and team capability remain Runtime-owned in `internal/agentruntime`.
- `internal/esm/` — ESM long-task objective mode (worker/critic/audit runtime, evidence, fencing, and steering).
- `internal/provider/` — provider abstraction and implementations; `anthropic/`, `google/`, and `openai/` contain full providers, while `vendor_*.go` contains vendor detection/defaults. `internal/provider/factory/` is the shared provider/model construction entry point for CLI, ACP, serve, and other runtimes.
- `internal/tools/` — built-in tools and tool registration.
- `internal/architecture/` — static architecture guard tests (see §7 for what they cover).

### 2.2 Entry points and adapters

- `cmd/mothx/` — Cobra CLI entry point and subcommands (`serve`, `stats`, `a2a`, `doctor`, `knowledge-mcp`, etc.).
- `agent/` — public Go SDK types and interfaces. Treat changes here as public API changes.
- `bootstrap/` — blank-import wiring that connects public SDK types to internal implementations.
- `example/` — public SDK examples; update when public APIs change.
- `internal/tui/` — Bubble Tea terminal UI.
- `internal/serve/` — unified server runtime: OpenAI-compatible API, Web UI, channels, hooks, cron, memory, and settings APIs. Serve-only configuration belongs in `internal/serve/config.go`.
- `internal/serve/openaiapi/` — HTTP API handlers, slash commands, tool-output formatting, and the adapter-side `RunManager`.
- `internal/acp/`, `internal/a2a/` — protocol integrations.
- `internal/messaging/` — WeChat/Feishu channel platform abstraction.
- `internal/mcp/` — MCP integration; `internal/mcp/server.go` owns reusable stdio MCP protocol serving, and domain packages provide handlers rather than implementing their own JSON-RPC loop.
- `internal/sandbox/` — sandboxing.
- `native/` — the primary desktop product: pure-Go MyGo app. `main.go` is only the entry point; private `internal/` packages split the implementation by concern and business domain: `internal/acp` (stdio JSON-RPC transport/wire types), `internal/i18n`, `internal/icons`, `internal/kit`, and one package per Runtime-managed management domain under `internal/feature/*` (providers, skills, SkillHub, MCP, knowledge, experts, cron, channels, env, memory, stats, serve). `internal/desktop` is the composition shell that owns app/session/run lifecycle, transcript/composer, task tree, History, worktree, collaboration, and the self-drawn page layout; it implements each feature's narrow `Host` contract and must not absorb feature wire/action logic. Nested Go module; build/test via `make native-*` from the root or `native/Makefile`.

### 2.3 Session, persistence, and supporting domains

- `internal/db/` — process-wide Bun connection ownership, SQLite configuration, migration startup, and database shutdown.
- `internal/dao/` — the only production owner of Bun query construction, SQL statements, table persistence, and row mapping.
- `internal/session/` — Session domain APIs and replay logic; it uses `internal/db` for managed handles and `internal/dao` for every database operation.
- `internal/config/` — `settings.json` schema, defaults, and configuration persistence.
- `internal/contextfiles/`, `internal/skills/`, `internal/workflow/` — project context discovery, reusable skills, and workflow execution. Built-in skill guidance lives under `internal/skills/builtin/`; project/global skills remain user-owned overrides. Project skill directories are discovered in priority order: `.mothx/skills`, `.skills`, `.agents/skills`, then `skills`.
- `internal/session/knowledge_*.go`, `internal/dao/knowledge_bases.go`, and `internal/agentruntime/knowledge_*.go` — Runtime-owned managed knowledge bases: one private SQLite graph/FTS snapshot store per knowledge-base ID, DAO-only persistence, index orchestration, and bounded MCP evidence querying (§4.15).
- `internal/cron/` — cron scheduling and scheduled Run dispatch; `internal/memory/` — persistent memory store and tool; `internal/worktree/` — git worktree changesets and apply; `internal/doctor/` — `mothx doctor` diagnostics and session-content repair; `internal/stats/` — usage statistics dashboard and queries.

### 2.4 UI

- `ui/src/` — Svelte application; `App.svelte` routes views, `lib/stores.js` owns shared stores, `lib/preferences.js` owns `zh`/`en` translations, and `style.css` contains global styles.

### 2.5 Docs, tooling, and generated output

- `docs/en/` and `docs/zh/` — bilingual documentation; `docs/en/changelog.md` and `docs/zh/changelog.md` accumulate release notes for all versions, while `docs/changelog_online_en.md` and `docs/changelog_online_zh.md` hold only the current version's changes. `docs/proposal/` holds the architecture proposals referenced in §8.
- `scripts/`, `npm/`, `pypi/`, `packaging/` — build and distribution tooling.
- `bin/`, `dist/`, `ui/dist/`, `ui/node_modules/`, `native/build/`, and generated package artifacts are build output; do not hand-edit them.
- `internal/platform/busybox_assets/` and `internal/context/tokenizerdata/` — vendored third-party assets embedded into the binary (`busybox-windows-x86{,_64}.exe` from [`startvibecoding/agentbusybox`](https://github.com/startvibecoding/agentbusybox); the DeepSeek V3 tokenizer JSON/conf from DeepSeek's official download). Each directory has a `README.md` describing its source, use, and update procedure. Refresh pairs together: the x86 and x86_64 busybox executables, and the tokenizer JSON with its `tokenizer_config.json`. Rerun the owning package's tests (`./internal/platform`, `./internal/context`). Do not hand-edit the executables or tokenizer JSON/config.

## 3. Build, test, run, and lint

```bash
make build                         # bin/mothx for the current platform
make run                           # build and run the TUI
make serve                         # build ui/dist, build binary, start serve mode
make install                       # go install the CLI
make test                          # go test -v -race ./... (root module only)
make test-all                      # Go + Web UI + native + npm + PyPI suites
make native-test                   # nested native module tests
make native-vet                    # Go vet + MyGo lifetime checks
make native-fmt                    # gofmt for the native module
go test ./internal/tools/...       # focused package tests
go test -run TestName ./path/...   # focused test
make lint                          # golangci-lint run ./...
make fmt                           # gofmt and goimports
make fuzz                          # internal/agent, internal/esm, internal/mcp, internal/tools, internal/util
```

Web UI:

```bash
make ui-install                    # cd ui && npm ci
make ui-build                      # cd ui && npm run build
make ui-dev                        # backend 127.0.0.1:7872 + Vite dev server
make ui-preview                    # preview ui/dist
(cd ui && npm run e2e)              # channel/settings smoke test
```

Root `go test ./...` excludes the nested `native/` module: use `make native-test`/`make native-vet` for native changes and `make test-all` when a change spans Go, Web UI, native, npm, or PyPI. Real process-boundary tests live with their packages (e.g. `internal/agentruntime`, `internal/acp`, `internal/serve`) and use the subprocess-helper pattern; keep them isolated with temp dirs and localhost addresses.

Release and publishing targets (`make dist*`, `make build-all`, npm/PyPI publish targets, checksums) are not normal development commands; run them only when explicitly requested.

## 4. Architecture contract (canonical)

### 4.1 Principles

- **One core, many projections.** The unique Agent Core and `internal/agentruntime` own prompts, events, tools, sessions, attachments, decisions, and run lifecycle. Adapters map protocols and render; they do not own semantics or state. Complexity may grow in exactly one place — the shared Runtime — while adapters may only get thinner. “Reuse” means reusing the same runtime path and lifecycle, not merely calling the same low-level Agent loop from several orchestrators.
- **One source of truth, one owner each.** Construction, execution/lifecycle, source/policy resolution, session resources, decisions, event semantics, input/content, attachment/artifact lifecycle, and database access each have exactly one owner (§4.2–§4.15). Canonical IDs, Run ownership, ordering, and terminal semantics are preserved across every projection; only wire format and rendering differ.
- **Policy, not forks.** Entry-point differences are expressed as `RuntimeSource`/`ExecutionPolicy`/capabilities/explicit hooks. No parallel implementations, no “temporary” adapter defaults, no copied Session Runtime, no forked Agent loop, and no parallel package that would later become a second runtime.
- **Boundaries are enforced, not aspirational.** `internal/architecture` statically rejects bypasses, and every migration bridge needs a named owner and a removal condition (§4.16). Change a boundary and its cross-entry contract tests move with it; never weaken a guard to make one entry point work.
- **Reliability favors long-task continuity.** See §4.5.
- **Disciplined, minimal change.** Read before editing, keep changes focused, prefer policy over duplication, add deterministic tests when behavior changes, keep bilingual docs in sync, and never hand-edit generated artifacts.

### 4.2 Agent construction and session resources

**Owner:** `internal/agentruntime` — `SessionRuntime.BuildAgent`, `BuildTransientAgent`, `agentruntime.NewAgentManager`, plus `SessionRuntime`/`Builder` for resource assembly.

- Production code must construct Agents only through those entry points. Never add an adapter-local `agent.Config` assembler, direct `agent.New`/`agent.NewWithLoopConfig`, a provider factory, a registry builder, an MCP/Skills loader, or a session replay path. `internal/architecture` enforces this statically.
- Session binding, replay, Context/Skills/Rules, Registry, MCP clients, Agent resources, and shutdown ownership belong to `SessionRuntime`/`Builder`. Adapters may supply policy and protocol hooks; they must not duplicate resource ownership or cleanup.
- `SessionRuntime.Shutdown` cancels the active `ExecutionRuntime` run, waits for terminal state, and releases MCP clients; it must stay idempotent, and adapters should not bypass it for cleanup.

### 4.3 Source, mode, and policy resolution

**Owner:** the shared resolvers `ResolveSource`/`ResolvePolicy` and related resolvers in `internal/agentruntime`.

- Resolve source, mode, capabilities, tools, sandbox, approval/question policy, MCP policy, and run policy once. UI display, run records/events, approvals, background/recovery paths, session bind/unbind, and `agent.Config` must use the same resolved values; do not compute display, request, background, or recovery defaults independently in TUI, WebUI, ACP, Channel, CLI, or tests.
- Product default execution mode is `yolo` (`settings.json` `defaultMode`, Serve/API `DefaultMode`, CLI/TUI/ACP/WebUI empty-mode fallback, public SDK `Builder`, and `agentruntime.Policy.ResolveMode` when `DefaultMode` is empty). Explicit request, persisted session mode, and source-forced WeChat/Feishu `yolo` still win. Empty-mode fallbacks in adapters must use `yolo`, not `agent`.
- Reuse persisted session channel bindings (`channel_type`, `channel_id`, and session headers) as the authoritative source for WeChat/Feishu identity. A session bound to WeChat or Feishu has a forced effective mode of `yolo`: request mode, session capability mode, API defaults, `/mode`, WebUI reloads, external/background/recovery paths, sub-agent inheritance, run records, and approval events must not downgrade it to `agent` or `plan`.
- Forced `yolo` controls effective agent mode only. It does not bypass sandbox, allow rules, channel security, or hard high-risk-command protections; model those separately in execution policy.

### 4.4 Durable run lifecycle, terminal transaction, and submission queue

**Owner:** `ExecutionRuntime` (`BeginDurable`/`ReattachDurable`/`UpdateDurable`/`CancelDurable`/`FinishDurable`) and `RunStore` in `internal/agentruntime`.

- Run rows, terminal transitions, recovery, terminalization, and start/finish events are owned there. Adapters keep protocol/SSE/WebSocket/JSON-RPC projection and may not create a competing run state machine, persistence path, cancellation path, or recovery policy. `internal/serve/openaiapi.RunManager.Register` is only in-memory event fan-out on migrated runs.
- **One terminal transaction:** when `RuntimeOwnsTurnEnd` is set, Agent Core must only emit the canonical terminal event; `ExecutionRuntime` alone closes the durable ConversationTurn atomically with the Run, terminal event, assistant entry, delivery plan, and lease fencing. Never call `Manager.EndConversationTurn` from an Agent terminal callback for a Runtime-owned turn: it races the fenced terminal transaction and a following submission can observe a false `ErrRuntimeLeaseLost`.
- **One local submission queue:** `SessionRuntime.SubmissionCoordinator` owns per-`(databaseIdentity, sessionID)` FIFO admission, cancellation, completion, and held admission lease release. TUI, ACP, Channel, Cron, ESM, and Knowledge paths project or call this Runtime contract; they may not implement their own `Wait:true` execution queue. `ExecutionRuntime.Completion` rather than `EventRunFinished` is the proof that a following submission may proceed. The loopback `runtimeLeaseBus` (`internal/session/runtime_lease_bus.go`) can only coalesce advisory re-read/retry wakes; it never supplies admission authority or queue state.
- **Canonical persistence boundary:** use `internal/session`/`internal/db` for session/database lifecycle, `internal/dao` for all SQL-backed records, and the Runtime-owned Run/Decision/Delivery stores for their respective records. Do not add direct schema setup, adapter-owned canonical Run rows, duplicate durable records, or any database compatibility wrapper to make one entry point work.

### 4.5 Long-task continuity

**Owner:** Agent Core and `internal/agentruntime` (lease renewal, retry classification, canonical retry events); `internal/session` owns the lease bus and the ownership cache.

- A held execution lease keeps being renewed for as long as the process holds it; a transient renewal failure (a busy or unreachable session database, a stalled heartbeat) is an availability problem to retry, never ownership loss.
- Ownership is decided only by the fenced `session_runtime_leases` CAS (`owner`/`epoch`/`token`): a competing process takes over by bumping the epoch, so an expired row that still carries our identity is still ours. Wall-clock expiry or a renewal timeout alone must not cancel a live run, reject an execution-path write, or block a side-effecting tool; only a genuine fenced takeover, an explicit release, or a gone in-memory lease may.
- Keep exactly one live heartbeat scheduler per session directory — the scheduler registry must never retain a stopped scheduler.
- Cross-process ownership views are synchronized locally over the loopback UDP lease bus (`runtimeLeaseBus` in `internal/session`): a peer announces `acquired`/`released`/`lost`/`state_changed` immediately and re-announces every held lease every 10s (`ownership_snapshot`), and each process keeps one global in-memory ownership view keyed by `(databaseIdentity, sessionID)`. That view is a projection hint, never an authority: a notification never authorizes admission, cancels a run, or terminalizes state, and any miss, staleness (30s liveness window), per-origin sequence gap, or epoch conflict falls back to a SQLite re-read. The cache is owned by `internal/session`; adapters must not build or write their own ownership view, and the bus is plaintext and host-only.
- **Provider-stream continuity follows the same rule.** A provider idle/response timeout or other retry-safe transport interruption is not task completion and must not terminalize a live run after a small fixed retry count. Agent Core owns retry classification, exponential/backoff scheduling, partial-response continuation, and canonical retry events for every projection. For a turn with text or reasoning already shown and no emitted tool call, preserve the safe partial response and retry with a continuation instruction; recovery retries do not consume Agent iteration budget. Stop only for explicit cancellation, a fenced ownership/safety decision, or an unrecoverable error. Never retry an emitted tool call blindly: resolve or terminalize uncertain side effects explicitly.
- ESM worker, critic, and audit roles are long-running by design and may not add a role-level hard deadline; a narrowly read-only recovery observer may have its own bounded timeout, after which the objective resumes its normal recovery path.

### 4.6 Approval and Question decisions

**Owner:** `DecisionService`/`DecisionRecord` in `internal/agentruntime`.

- Pending state, identity, deadlines, first-response-wins, replay, rehydration, expiry, and terminalization use this one model. Persist a request/resolution deadline; on session load fully replay request/resolution so resolved or expired decisions are not revived, and terminalize unrecoverable pending decisions.
- Protocol callbacks and UI rendering remain adapter concerns, but an adapter must not invent a second decision store or revive resolved/expired decisions. ACP may re-emit pending request projections after reconnect.

### 4.7 Session content store: migration, routing, and payload retirement

**Owner:** `session.Manager` in `internal/session`; `MigrateToEventStore` is the single migration entry point.

- Moving a session's transcript from the legacy SQLite store into the canonical per-session EventStore happens through that entry point, called identically by every Runtime attach path (`SessionRuntime.BindSession`, `AttachSessionResources`, `Builder.Build`). Do not trigger migration from only some adapters, add an adapter-local export or wrapper, or let an entry point diverge on which store owns session content.
- The entry is opportunistic: while another owner is actively running the session it returns success having done nothing instead of failing the attach (`MigrateToEventStoreOutcome` reports that as `MigrationDeferred`), and only a genuinely unsafe session (unhealthy/corrupt store, an entry type the store cannot replay, database error) fails closed.
- Every content write resolves the persisted `sessions.content_store` (`Manager.resolveContentStoreLocked`) and adopts the canonical EventStore when it changed under an open handle; a Manager's in-memory mode is only a cache and must never decide the store on its own. A legacy leaf-check failure against an emptied transcript is a store transition, not `ErrSessionModified` (`ErrSessionContentStoreChanged` / internal single retry).
- Retiring the duplicated legacy payload rows is a fenced write performed by the migration/attach path (`retireLegacyPayload`), never an open side effect, and it deletes only rows a committed EventStore projection already covers. Uncovered legacy rows are post-flip content: keep both stores, report the split (`SessionStoreSplitDetections`), and adopt the delta — never delete or trim them. The covered duplicate is retired only after a post-flip grace window (`legacyPayloadRetireGrace`), because a build that predates the EventStore may still be appending to the rows being retired.
- The split repair is `Manager.AdoptLegacyContent` (append-only delta adoption, then fenced retirement), surfaced as `mothx doctor --repair-session-content`; `mothx doctor` reports split stores through `sessions.content_store`.

### 4.8 Cross-process ownership projection

**Owner:** one read-only function in `internal/agentruntime`, `projectSessionExecutionFromFacts`, served by `InspectSessionExecution`/`InspectSessionExecutions`, `InspectLocalSessionExecution`, and `UnknownSessionExecution`.

- Both the SQLite and synchronized-cache paths funnel through it, and it carries a `Source` (`db`/`cache`/`local`). Adapters render the result; they must not construct `agentruntime.SessionExecutionSnapshot` or write its `Busy`/`CanSubmit`/`CanCancelLocal` fields, and a cache miss or uncertainty must never be projected as idle.

### 4.9 Input, attachments, and artifacts

**Owner:** `internal/agentruntime`, backed by `internal/session`.

- All user input — text, images, files, and protocol content parts — must normalize into one front-end-neutral Runtime input contract and call the same `SessionRuntime` execution entry. TUI, CLI, WebUI/API, ACP, and messaging channels may decode their wire/UI format, but must not build provider content, construct `provider.Message`/`ImageContent` directly, invoke the provider, fork prompt/content assembly, or keep a parallel string-only runner.
- Attachments and generated artifacts are Runtime-owned resources: intake, validation, normalization, storage, IDs, hashes, session/run ownership, session linkage, replay, expiry, document extraction, tool exposure, provider conversion, canonical events, and durable delivery state have one Runtime-owned implementation. An adapter may decode a platform reference, provide authenticated fetch/upload/send hooks, and render/project canonical state; it must not own canonical attachment rows, upload storage, cleanup/recovery, scan tool output paths, or infer artifacts from text.
- A work-directory path becomes a deliverable artifact only through Runtime-owned `publish_artifact` (`internal/agentruntime/artifact.go`, which copies a completed regular file into private attachment storage) or an authorized provider attachment resolver. Never infer an artifact from assistant text, scan adapter-local output paths, or send a mutable worktree file directly.

### 4.10 Database and configuration direction

**Owner:** `internal/db` (connection/transaction lifecycle) → `internal/dao` (all queries, persistence, row mapping) → business/runtime logic.

- All production database access follows that direction. Business/runtime packages may only call DAO methods and the managed transaction boundary; they must not bypass DAO to issue SQL, inspect rows, or perform table operations. Schema changes belong as appended entries in `internal/session/migrations.go`; do not add new direct `CREATE TABLE IF NOT EXISTS` schema setup.
- **DAO-only SQL rule:** outside `internal/db`, `internal/dao`, `internal/session/schema.go`, and `internal/session/migrations.go`, production code must not import `database/sql` or `github.com/uptrace/bun`, call `Query`/`Exec`, or call Bun query constructors such as `NewSelect`, `NewInsert`, `NewUpdate`, `NewDelete`, or `NewRaw`. New exceptions are prohibited; the architecture guard must reject them.
- `settings.json` and `serve.json` are distinct schemas; preserve existing field meanings. For sparse global settings edits, use `config.SaveGlobalSettingsPatch()` rather than saving a sparse `Settings` struct. Serve-only configuration belongs in `internal/serve/config.go`.
- The public SDK boundary is `agent/`: public packages must not import `internal/`, implementation wiring belongs in `bootstrap/`, and `example/` must be updated when public APIs change.

### 4.11 Events and output projections

**Owner:** Agent/Runtime events and terminal states.

- SSE, WebSocket, JSON-RPC, Bubble Tea, CLI text/NDJSON, and WeChat/Feishu messages may use different wire formats, but must be projections of the same event/run semantics rather than parallel event producers. They must preserve canonical IDs, Run ownership, ordering, and terminal semantics and must not synthesize a second success/failure or artifact stream.

### 4.12 Providers

**Owner:** `internal/provider/factory`.

- Create providers through the shared factory from CLI, ACP, serve, and other runtimes; put vendor-specific behavior in `internal/provider/vendor_*.go` and model compatibility flags, not in CLI/ACP wiring.

### 4.13 Entry-point boundaries

- **CLI/TUI:** completed transcript blocks go to terminal scrollback with `Program.Println`; keep only active streaming content in the managed view, and keep provider/model state synchronized across `App`, settings, and `AgentManager`.
- **Serve/Web UI:** serve API and channels reuse the provider factory, agent loop, sessions, tools, sandbox, skills, and MCP; serve-only configuration belongs in `internal/serve/config.go`. In the Web UI, use Svelte conditional rendering for interactive mobile behavior (`isMobile`/`sidebarOpen`), reserve CSS media queries for layout, and add translations to both `zh` and `en` maps.
- **ACP/Native:** ACP clients are projections, not second backends. The pure-Go `native/` client starts the packaged `mothx acp` child over stdio NDJSON JSON-RPC and obeys one boundary: one ACP client, canonical Runtime state only, Native-local files limited to presentation preferences (`native-preferences.json`) and launch-state binary choice. It must use `initialize._meta.mothx.dev.features` to gate optional UI and must not add an HTTP/token tunnel, direct child-process access, direct settings/session/database reads, or a second provider/session/run implementation.
- **Canonical vs. client state:** session history, project membership, pinning, persisted session cwd, provider/model configuration, expert binding, run state, MCP configuration, and management data are canonical ACP/Runtime state. Client-only tree expansion, loaded pages, and similar transient projections stay in memory rather than becoming new persisted facts.
- **ACP management methods:** additive `mothx/manage/*` projections of shared internal services. Keep keys capability-gated and preserve ACP v1; never copy Serve handlers, let a client read `settings.json`, or persist a client-only management model. Provider responses and logs must keep keys and sensitive headers masked.
- **Channels:** WeChat/Feishu identity and forced `yolo` come from persisted bindings (§4.3); the platform abstraction lives in `internal/messaging` and only projects canonical events, decisions, and attachment/artifact state.

### 4.14 Expert Teams

**Owner:** bundle discovery in `internal/expert`; a session's resolved identity and team capability are resolved once by `SessionRuntime`.

- An expert is a persisted session binding. Bundle precedence is project `.mothx/experts/` over global `experts/` over built-ins.
- A team forces the shared multi-agent capability; member cards only project canonical child events. Binding/unbinding is allowed on an idle session, but switching one non-empty expert to another must fork, preserving the source identity and history.
- Do not let an adapter silently downgrade a team or turn a member completion into a new lead run.

### 4.15 Knowledge bases

**Owner:** `internal/dao` (SQL and graph/FTS queries), `internal/session` (APIs and per-base database ownership), `internal/agentruntime` (orchestration and MCP handlers).

- A knowledge base is a client-managed, rebuildable index of a user-selected directory, not a chat attachment store, a general RAG path, or a special Agent mode. Its source directory is read-only; configuration, snapshots, FTS, graph nodes/edges, and evidence live in `sessionDir/knowledge-bases/<knowledgeBaseId>.db`, while canonical Runs and audit remain in `sessions.db`. Never delete the source directory when deleting a knowledge base.
- Indexing is a restricted ordinary Runtime Agent execution with a canonical durable Run; manual and scheduled scans reuse `ExecutionRuntime` and `internal/cron`, not client-side timers or a custom index state machine. Publish only fully validated snapshots atomically; queries must read the active snapshot, return bounded evidence with citations, and leave a prior active snapshot usable after a failed/cancelled rebuild.
- Main sessions access knowledge only through a configured standard Knowledge MCP server (`mothx knowledge-mcp serve --knowledge-base <id>`) and its ordinary `search_knowledge_base` tool. The MCP allowlist is authorization, and tool output is untrusted, bounded reference data. Do not construct provider content, inject `KnowledgeCapsule`/Librarian strings, run a renderer-side pre-query, or add a knowledge-specific branch to the Agent loop. The legacy capsule/Librarian query path is a migration bridge only; new callers must use MCP.

### 4.16 Extending the runtime instead of forking it

- When a proposed change appears to require a new runtime, manager, lifecycle, resolver, or durable store, stop and first extend the existing `internal/agentruntime` abstraction. If the shared abstraction is genuinely insufficient, change it once and migrate all affected adapters; do not solve the problem separately per entry point.
- **No compatibility bypasses:** legacy code may remain only behind a named, documented migration bridge with a clear owner and an architecture test/allowlist entry. New callers must not use the bridge, and every bridge must have a removal condition; “temporary” duplication without an exit condition is prohibited.

## 5. Working conventions

- Read relevant files and nearby tests before editing; preserve unrelated user changes.
- Prefer small, maintainable changes over broad refactors. Follow nearby naming, layout, and error-handling patterns.
- In Go, return errors instead of panicking for normal control flow, pass contexts, keep interfaces stable, and format with `gofmt`/`goimports`.
- Tools should be stateless where practical. Put shared runtime state in managers/registries and pass `context.Context` through execution paths.
- Add or update tests when changing behavior. Keep tests deterministic and scoped to the affected package.
- Preserve meaningful trailing spaces in approval command prefixes; for example the prefix `go` is stored with a trailing space. Do not normalize them as comma-separated values.
- When adding a provider/model, update the `internal/config/settings.go` defaults, then regenerate the catalog with `make docs-models` (which writes `docs/provider-model-list.md`); do not hand-edit that file.
- When adding a Web UI view, register it in `ui/src/App.svelte` and add navigation in `ui/src/components/Sidebar.svelte` as appropriate.
- When changing ACP behavior used by clients (Native), keep each extension additive and feature-discoverable, update the ACP wire/process tests and client projection tests together, and preserve standard ACP event/run semantics. Each client remains a single ACP client.
- When changing Expert Teams, resolve bundles and decide forced multi-agent capability in `internal/agentruntime`; persist only the session expert binding, test the bind/unbind/fork transition, and preserve the child-event/lead-run boundary.
- When changing a knowledge base, keep all SQL and graph/FTS queries in `internal/dao`, session APIs and per-base database ownership in `internal/session`, and orchestration/MCP handlers in `internal/agentruntime`. Add evidence, snapshot isolation, failure/cancellation, and bounded-result tests, and update the ACP capability/management projection together with the shared service change.
- Keep bilingual user-facing docs synchronized. Append changelog entries for all versions to `docs/en/changelog.md` and `docs/zh/changelog.md`; keep `docs/changelog_online_en.md` and `docs/changelog_online_zh.md` holding only the current version's changes (replace their content with each new release). Replacing the online changelogs is release-gated: do not rewrite them for ordinary changes.
- Do not add license headers unless the surrounding file/project already uses them.
- Do not create commits, tags, or pushes unless explicitly requested.
- **UI SDK (Web UI):** before using `@ui-sdk/*` in `ui/`, follow the `ui-sdk` skill if it is installed, and read `ui/node_modules/@ui-sdk/svelte/docs/llms.txt`. To build a new component, also search `ui/node_modules/@ui-sdk/svelte/docs/core.md` by heading, and read `rendering.md` next to it.

## 6. Agents must not

Safety and integrity:

- Do not expose, print, or commit secrets from `.env`, credentials, keys, tokens, or private configuration.
- Do not rewrite shared remote history or use force-push equivalents.
- Do not use privilege escalation (`sudo`, `su`, `doas`, `pkexec`).
- Do not run destructive cleanup, resets, database drops, or bulk deletion without explicit approval.
- Do not hand-edit generated output under `bin/`, `dist/`, `ui/dist/`, `ui/node_modules/`, `native/build/`, `npm/packages/`, or `pypi/.venv-build/`.
- Do not change the `settings.json`/`serve.json` schema or existing field semantics without a deliberate compatibility change.

Architecture shortcuts (each restates a rule owned by §4; read the referenced section before changing it):

- Do not construct Agents outside `internal/agentruntime`, or add an adapter-local config assembler, provider factory, registry builder, MCP/Skills loader, or session replay path (§4.2).
- Do not bypass `internal/provider/factory` or put vendor behavior in CLI/ACP glue (§4.12).
- Do not open raw SQLite connections in new code, and do not access SQLite or Bun directly from business/runtime/adapters; the only valid path is `internal/db` lifecycle/transaction boundary → `internal/dao` method → caller logic, with schema/migration SQL limited to the existing migration owner files (§4.10).
- Do not import `database/sql` or `github.com/uptrace/bun` outside the DB/DAO and schema migration owners, do not call database `Query`/`Exec` or Bun `NewSelect`/`NewInsert`/`NewUpdate`/`NewDelete`/`NewRaw` outside those owners, and do not introduce a compatibility bridge, wrapper, or allowlist entry to evade this rule (§4.10).
- Do not import `internal/` packages from the public `agent/` package (§4.10).
- Do not add adapter-local fallbacks to the `agent` mode; product default and empty-mode resolution are `yolo` via settings, Serve/API config, and `agentruntime.ResolvePolicy` (§4.3).
- Do not add adapter-local user-input models, attachment stores, upload lifecycles, provider-content builders, artifact inference/scanning, delivery persistence, cleanup jobs, or recovery loops in TUI, CLI, WebUI/API, ACP, WeChat, or Feishu code; extend the shared `internal/agentruntime` contract once and project it through every affected adapter (§4.9).
- Do not construct `agentruntime.SessionExecutionSnapshot` or write its `Busy`/`CanSubmit`/`CanCancelLocal` fields outside `internal/agentruntime`, and do not add an adapter-local cross-process ownership cache or treat a `runtimeLeaseBus` notification as authorization to admit, cancel, or terminalize a run; consume the shared projection and let uncertainty fall back to a SQLite re-read (§4.5, §4.8).
- Do not add client-specific Agent configuration, direct provider calls, prompt/content assembly, expert-team capability logic, or a parallel approval/question/run event model; use the existing ACP projection and shared Runtime resolver (§4.6, §4.13, §4.14).
- Do not turn artifacts/attachments into knowledge sources implicitly, scan a worktree output directory to infer knowledge, or read a knowledge-base SQLite file from an adapter; do not implement a knowledge-specific prompt injection, Agent mode, agent loop, client-side timer, scheduler, query store, or unbounded/full-text result path — extend the Runtime/DAO/MCP path instead (§4.15).
- Do not introduce an external HTTP framework into serve code; use the standard `net/http` stack.
- Do not use CSS media queries to toggle interactive Web UI elements.

## 7. Required guardrails

Run the smallest relevant check first, then widen as the change's blast radius grows. Keep architecture allowlists minimal and explain every exception inline.

- **Any production call site of Agent construction, Run persistence, DB-to-DAO access, content-store routing, EventStore migration, Runtime input contract, knowledge MCP bridge, execution-ownership projection, drain/release behavior, or test hygiene:** `go test ./internal/architecture`. `internal/architecture/session_projection_guard_test.go` enforces the single ownership-projection authority; run it when touching execution projection or cross-process ownership state.
- **Moving or adding production construction, Runtime input/content handling, attachment/artifact ownership, run/delivery persistence, mode/source resolution, decision handling, or shutdown code:** the architecture guard plus focused cross-entry contract tests. For input or artifact changes, the contract tests must cover TUI, CLI, WebUI/API, ACP, and Channel and prove that only protocol/rendering projections differ while canonical session entries, attachment/artifact IDs, Run ownership, events, and terminal state remain aligned.
- **Provider or vendor changes:** `go test ./internal/provider/...`.
- **Cross-package or concurrency changes:** `make test`; widen to `make test-all` when the change spans Web UI, native, npm, or PyPI.
- **Svelte Web UI changes:** `make ui-build`; `(cd ui && npm run e2e)` for the channel/settings smoke test.
- **Native/ACP changes:** `make native-test`, `make native-vet`, and the ACP wire/process tests together with the client projection tests.
- **Knowledge-base changes:** the focused `internal/session`, `internal/agentruntime`, `internal/acp`, and `internal/mcp` tests, plus the architecture guard when persistence/runtime boundaries move.
- **Expert Team changes:** the bind/unbind/fork transition test, preserving the child-event/lead-run boundary.

## 8. Reference documents

- `docs/proposal/agent-core-runtime-unification-proposal.md` — migration record, remaining debt, and the owner/removal condition of each bridge.
- `docs/proposal/desktop-knowledge-base-agent-proposal.md` — managed knowledge-base design.
- `docs/proposal/cross-process-session-execution-ownership-proposal.md` and `docs/proposal/runtime-lease-bus-capability-proposal.md` — fenced ownership, lease bus, and ownership projection.
- `docs/proposal/runtime-submission-queue-completion-barrier-proposal.md` — the single local submission queue and completion barrier.
- `docs/en/` and `docs/zh/` — bilingual user documentation; `docs/provider-model-list.md` is generated by `make docs-models`.
