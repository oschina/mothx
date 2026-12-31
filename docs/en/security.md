# Security & Sandbox

MothX implements Linux process-level sandbox isolation through bubblewrap (bwrap) to protect system security.

## Sandbox Overview

### What is a Sandbox

MothX uses a sandbox to restrict file access and isolate processes. It does not isolate the host network.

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

## Sandbox Levels

| Level | Mode | File System | Network | Use Case |
|-------|------|------------|---------|----------|
| **none** | YOLO / OS | Full access | Host network | System administration, network operations |
| **standard** | Agent (default mode) | Project R/W, System R/O | Host network | Daily development |
| **strict** (legacy) | Any mode with a legacy restriction | Project R/O, System R/O | Host network | Compatibility with existing restrictions |

The `mothx-runner` sandbox isolates the file system and process, not the network: commands keep the host's network access. **Strict** is a legacy level kept read-only for compatibility; new settings offer only **Follow mode** and **Standard**.

### Detailed Comparison

| Feature | none | standard | strict |
|---------|------|----------|--------|
| Read project files | ✓ | ✓ | ✓ |
| Write project files | ✓ | ✓ | ✗ |
| Read system files | ✓ | ✓ | ✓ |
| Write system files | ✓ | ✗ | ✗ |
| Network access (host) | ✓ | ✓ | ✓ |
| Install packages | ✓ | ✗ | ✗ |
| Modify configuration | ✓ | ✗ | ✗ |

## Modes and Sandboxes

### Read-Only Planning

**Purpose:** Read-only analysis and planning that keeps the current execution mode

```text
/plan <task>
```

**Features:**
- Project directory: Read-only
- System directory: Read-only
- Network: Host network (retained)

**Use Cases:**
- Code review
- Project analysis
- Learning codebase
- Creating development plans

Legacy `--mode plan` and a legacy `strict` sandbox level are still accepted for compatibility and stay read-only; they are no longer offered as new choices.

### Agent Mode (Standard Sandbox)

**Purpose:** Standard development tasks

```bash
mothx --mode agent --sandbox
mothx -M agent --sandbox
```

**Features:**
- Project directory: Read/write
- System directory: Read-only
- Network: Host network (retained)

**Use Cases:**
- Writing code
- Modifying files
- Running tests
- Building projects

### YOLO Mode

YOLO does not request isolation by default. The access below applies only when no settings, startup flag or deployment policy requires a sandbox. Switching modes does not override those restrictions.

```bash
mothx --mode yolo
mothx -M yolo
```

**Features:**
- Project directory: Full access
- System directory: Full access
- Network: Host network

**Use Cases:**
- System administration
- Installing packages
- Network requests
- Cross-project operations

**Risks:**
- May modify system files
- May execute dangerous commands
- May expose sensitive information

## Network Service Hardening

Serve, Channels, and A2A can expose HTTP/WebSocket entry points. Treat these services as remote code-execution surfaces whenever tools can run in `agent` or `yolo` mode.

- **Serve**: enable `auth.enabled` before exposing beyond loopback; startup warns when Serve listens beyond loopback in `yolo` mode without authentication.
- **A2A**: standalone A2A binds to `127.0.0.1` by default. Use `--host 0.0.0.0` only for intentional exposure, and configure an auth token.
- **Channels WebSocket**: send tokens with `Authorization: Bearer <token>` during the WebSocket handshake. Query-string tokens are accepted only for compatibility.
- **Working directories**: use `allowedWorkDirs` / `allowed_work_dirs` to restrict per-request or per-platform working directories.

## Trusted Config Shell Commands

Provider API keys can be loaded from shell commands with `apiKey: "!command"`, but this is disabled by default. Enable it only for trusted local config:

```bash
export VIBECODING_ALLOW_SHELL_CONFIG=1
```

Prefer environment-variable references such as `${DEEPSEEK_API_KEY}` for shared configs.

## Enabling Sandbox

### Command Line

```bash
# Enable sandbox
mothx --sandbox

# Combine with mode
mothx --sandbox --mode agent
```

### Configuration File

```json
{
  "sandbox": {
    "enabled": true,
    "level": "standard",
    "protectGit": true
  }
}
```

### When changes take effect

After a successful settings refresh, the next local Run uses the updated paths and level, including in an open session. The TUI, ACP (including Native) and Web UI use the same Runtime policy. A Run already admitted keeps its backend. Stop it explicitly if the change must take effect immediately. This is not a file watcher.

`--sandbox` and an enabled Serve sandbox set a minimum level. Disabling the settings override returns to the mode default, not necessarily to direct execution. Agent requires at least Standard. A failed backend blocks the command rather than retrying on the host. Agent-created worktree startup commands also use the child’s sandbox policy; a hosted backend cannot initialize a local worktree.

## bubblewrap (bwrap)

### What is bwrap

bubblewrap is a lightweight Linux sandbox tool that uses Linux namespaces for process isolation.

### Installing bwrap

```bash
# Debian/Ubuntu
sudo apt install bubblewrap

# Fedora/RHEL
sudo dnf install bubblewrap

# Arch Linux
sudo pacman -S bubblewrap

# Verify installation
bwrap --version
```

### How bwrap Works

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

### Sandbox configuration

See [sandbox settings](configuration.md#sandbox) for supported fields and platform defaults. Use `deniedPaths` to deny a path and `allowedWrite` for explicitly authorized additional writable roots. Relative paths resolve against the workspace. An invalid policy does not grant access. `allowNetwork` is deprecated; it does not disable the host network.

## Security Best Practices

### 1. Enable Sandbox by Default

```bash
# Set alias in shell configuration
alias mothx='mothx --sandbox'
```

### 2. Choose Mode Based on Task

| Task | Recommended Mode | Reason |
|------|------------------|--------|
| Reading code | `/plan` | Read-only planning without changing mode |
| Modifying code | Agent | Project read/write access |
| Running tests | Agent | Needs execution permission |
| Installing project dependencies | Agent | Network access with sandboxed writes |
| System administration | YOLO | Needs full permissions |

### 3. Review High-Risk Operations

The following operations require review (AI reviewer by default, or the user when AI review is disabled):

- Deleting files
- Modifying system configuration
- Executing unknown scripts
- Accessing sensitive data

### 4. Use Version Control

```bash
# Commit regularly
git add .
git commit -m "save progress"

# Use branches
git checkout -b feature/new-feature
```

### 5. Limit Project Directory

```bash
# Run from project root directory
cd /home/user/project
mothx --sandbox
```

## Sandbox Limitations

### Unsupported Operations

| Operation | none | standard | strict |
|-----------|------|----------|--------|
| Install system software | ✓ | ✗ | ✗ |
| Modify system files | ✓ | ✗ | ✗ |
| Access other projects | ✓ | ✗ | ✗ |
| Docker operations | ✓ | ✗ | ✗ |

### Performance Impact

- Startup time: ~10-50ms increase
- Memory overhead: Negligible
- I/O performance: Minimal impact

### Platform Support

| Platform | Support |
|----------|---------|
| Linux | bubblewrap (bwrap); check availability with `mothx doctor` |
| macOS | Seatbelt via `sandbox-exec`; verify on the target machine |
| Windows | Windows Runner backend; verify on the target machine |

## Security Risks

### Risks That Still Exist Even With Sandbox

1. **Project file corruption**: Agent mode can modify project files
2. **Symbolic link attacks**: Symbolic links in project may point outside
3. **Resource exhaustion**: May consume excessive CPU/memory
4. **Information leakage**: Project files may contain sensitive information

### Mitigation Measures

```bash
# 1. Use version control
git init
git add .
git commit -m "initial"

# 2. Regular backups
cp -r project project.backup

# 3. Limit resources
timeout 300 mothx --sandbox

# 4. Check symbolic links
find . -type l -ls
```

## Approval Mechanism

MothX uses a multi-layer approval system for Agent mode. Routine operations run directly without dialogs or AI review; only operations that need extra permissions or hit a risk rule produce an approval request.

### How It Works

In Agent mode, executing bash commands goes through the following checks:

1. Source restrictions, read-only tasks and hard sandbox limits take precedence. Approval cannot lift these limits.
2. The Runtime parses each command segment, including quotes, common redirections, pipes, chains, environment assignments and transparent wrappers such as `env`, `command`, `timeout`, `xargs` and `nice`. Ordinary shell commands inside the sandbox, including file operations, builds, tests, scripts and searches, run directly; a command is not rejected merely because it is unfamiliar. `git status`, `git diff` and simple downloads such as `curl -fsSL https://example.org/file` also run directly. Blacklisted commands, destructive or privileged commands, uploads, pushes, publications and other risky operations require approval. URL checks cannot guarantee where DNS or redirects will lead.
3. `git add` and `git commit` request one-time `git_access` when they need to write protected metadata. That call does not inherit extra writable directories. Before launch, the sandbox masks existing nested `.git` paths in the workspace and adds only the verified metadata paths needed by a linked worktree. Run unrelated commands separately.
4. Subshells, command substitution, backticks, heredocs and malformed quoting are not statically analyzed and keep the approval request. Project `bashCommands`/`bashPrefixes` and the global `bashWhitelist` can suppress approval only for a single non-hard-risk command; they never cover blacklisted or high-risk commands, compound command lines, or explicit write confirmation.

**Changes to Git directories:** On Linux, the local SDK keeps source files read-only during a one-time `git_access` call. Detecting a critical metadata change stops the command but cannot undo writes. Ordinary Standard commands retain workspace write access. Runner v0.0.5 identifies existing `.git` paths at launch and cannot guarantee immediate protection for repositories added or replaced during execution. Stop related commands, including background jobs, before creating, moving or replacing a repository, then start a new command. Avoid sharing a writable workspace with untrusted tasks during layout changes.

The TUI and Web UI do not offer project rules for SSH, interactive input, or Bash requests requiring mandatory review. Saving an ordinary command rule in the TUI leaves queued one-time requests pending. ACP and Native permission choices apply only to the current request.

**Did an approved Git push fail?** In local Agent mode, `git_access` authorizes one Git operation. It does not supply SSH credentials or retry the command. Look for the SSH error before Git's final message:

- `No user exists for uid`: SSH could not look up the local user before authentication. Linux automatically recognizes both legacy default lists. If the error persists, check [custom denied paths](configuration.md#platform-defaults-for-deniedpaths) and user lookup on the execution host.
- `Permission denied (publickey)`: Check whether the execution environment supports non-interactive authentication. Linux does not pass `SSH_AUTH_SOCK` by default. The sandbox has its own `/tmp`, so passing the variable alone cannot expose a socket in the host's `/tmp`. Do not give the agent private keys or grant access to all of `~/.ssh`.
- `Host key verification failed.`: Independently verify the host fingerprint on the execution target. Do not disable host key checking.

### AI Approval Review (`aiAutoReview`)

Agent AI review is available in the defaults panel of the TUI, Web UI, and Native even when the default mode is Yolo or OS. The preference applies only to Agent mode.

`approval.aiAutoReview` defaults to `true`, including when an older configuration omits the field. If a previous version omitted `false` when saving, turn off AI review again after upgrading. An explicit `false` remains in effect.

When enabled, a short-lived `approval-review` agent decides all Agent-mode approval requests, including ordinary Bash approvals, one-time Git metadata access (`git_access`), and `write`/`edit`/`insert` confirmation when `confirmBeforeWrite` is enabled. Hard capability blocks and unattended denials happen before an approval request exists and are not delegated.

The reviewer receives the tool name, operation (command or target path), a bounded redacted change summary for file writes/edits, working directory, effective sandbox level, and a short redacted user request. The reviewer inherits the main Agent’s output budget and reasoning level. It has up to 10 turns to check metadata with `inspect_approval_target` and finish with `submit_approval_review`. The last turn is reserved for submission. A text-only or empty reply gets one correction within the budget. MCP inspection reads only cached server and tool names, a redacted description, capability hints and selected parameter types. Hints are evidence only. For local actions, the inspection tool checks the proposed targets and simple literal shell operands under the existing path policy. It reports type, size or directory emptiness, never file contents or entry names. It cannot execute commands or use the network. Unavailable facts remain unknown. SSH and hosted commands never probe local paths.

Low and medium risk default to allow. External paths, retries and unspecified implementation details do not raise risk by themselves. Explicit limits, malicious injection, excessive grants and effects requiring explicit consent override that default. High risk requires narrow scope and at least substantive authorization; critical risk is denied. MCP tools without reliable capability metadata and side-effecting browser actions also require approval in Agent mode; read-only MCP resource/prompt projections and read-only browser actions do not. Pending approval requests are revalidated when the command/target, working directory, sandbox or approval policy changes. The verdict is either allow or deny and applies once. Review takes at most 90 seconds and never extends the original deadline. A failed, timed-out, or evidence-insufficient review denies that call — it never falls back to manual approval. The user can answer the pending request at any time and take over; the first valid decision wins and cancels the AI review. Audit records include the reviewer model, risk, authorization, restriction, verdict, reason code, scope, duration, and token usage.

`mothx -M agent -P "run the task"` also supports AI review. With AI review off, print mode reports an error when approval is required. Use an interactive session for manual approval.

### Cross-directory approval

A directory grant cannot authorize Docker or Podman management access. On non-Windows systems, MothX checks the requested external working directory and each additional writable directory before review and again before execution. A direct child named `docker.sock` or `podman.sock` that is a Unix socket (including a symlink to one) blocks the entire request. This check is not recursive and does not cover other names, network endpoints or sockets created during execution. It does not guarantee service isolation. Never treat a management channel as a read-only query permission.

In Agent mode with the standard sandbox, ask, for example: “Update the version in `/work/lib/version.go` and run `go test ./...` in `/work/lib`.” The lead can request single-file access for `read`, `write`, `edit` or `insert`. Each `path_access` decision covers one file operation or one command. It does not change session roots, save an allow rule or transfer to a child agent.

To write across projects, ask, for example: “Build here and copy the binary into `/work/B/bin` and `/work/C/bin`.” The agent lists the necessary existing directories in `bash.additionalWritablePaths` (up to 8 canonical absolute paths). One review covers the entire command, working directory and all requested directories. If any target is invalid or the request is denied, the command does not start. This grant does not unlock Git metadata.

- **Run inside the workspace**: Omit `workDir` or choose a workspace directory. The command retains its usual writable roots and gains the approved directory trees for this invocation only.
- **Run in an external project**: Set `workDir` to the external directory. Only that directory tree and explicitly approved additional directories are writable workspace roots. The command does not inherit write grants for the original project, other workspace roots or `sandbox.allowedWrite` entries.
- **Permission errors**: Neither `cd` nor mentioning a path in shell text grants access. Check for partial effects before requesting directories for unfinished steps. The runtime does not automatically replay the command.

- **Background jobs**: Use `async=true` or a trailing `&`. The review shows the time limit. Use the returned `jobId` with `jobs` to check progress or `kill` to stop the job. Jobs stop when the current run ends, is cancelled or reaches the job deadline. The default and maximum are 600 seconds. A shorter positive integer `timeout` is respected; 0 does not remove the cap.
- **Local Git**: When the user explicitly asks to stage or commit in the target repository, run `git add` or `git commit` synchronously at a repository root with its own `.git` directory. In shells that support it, combine them as `git add version.go && git commit -m 'Update version'`. One review covers both the command and the specified Git metadata. This grant does not cover pushing, mixing in other commands, background Git writes, `git -C` or linked worktrees.

By default the independent AI reviewer checks the user's intent, target and effects. With `approval.aiAutoReview` off, use an interactive client to confirm manually. Unclear authorization or a failed review denies that operation. Denied paths, protected configuration, read-only restrictions, Serve `allowedWorkDirs` and negotiated ACP workspace limits still apply. For persistent extra command write access, configure `sandbox.allowedWrite`; this does not add file-tool workspace roots.

### Interactive Approval Dialog

Choose the reviewer under `/settings` → **Defaults** → **Agent AI approval review**. You can keep typing during review. Press `F2` or take over in the Web UI or a supported Native client. You still need to answer by the original deadline. Late AI results are ignored, and future requests still follow your setting.

When Serve recovers a background Responses tool request, a matching manual takeover keeps its original ID and deadline. A changed operation or policy cannot reuse the old approval. A previous Git or external path grant is never automatically replayed. Reconnecting from another process does not transfer ownership of the run.

When the user is the approver (AI review is disabled, or the user takes over a pending request), the TUI displays a dialog with:

- **Approve Once** — Run the command this time only.
- **Deny** — Reject the command.
- **Always Allow Exact Command** — Persist the exact command to `.mothx/allow.json` and approve.
- **Always Allow Command Prefix** — Persist the command prefix (e.g. `go test `) to `.mothx/allow.json` and approve.

Navigation: ↑/↓ to move, Enter to select, y to approve, n to deny, Esc to abort.

### Project-Level Allow Rules (`allow.json`)

Project allow rules are stored in `.mothx/allow.json` and support:

- `bashCommands`: Exact command strings that auto-approve.
- `bashPrefixes`: Command prefixes that auto-approve. Trailing spaces are significant.
- The legacy `autoEdit` and `editPaths` fields remain readable. They cannot override an explicit `confirmBeforeWrite` requirement.

```json
{
  "bashCommands": ["make test"],
  "bashPrefixes": ["go test ", "go build "]
}
```

### Configuration Example

```json
{
  "approval": {
    "aiAutoReview": true,
    "bashWhitelist": [],
    "bashBlacklist": ["rm -rf", "sudo"]
  }
}
```

The additional whitelist defaults to empty. The Runtime recognizes routine development commands without requiring broad permission for an interpreter or toolchain.

### Approval Flow Diagram

```
┌─────────────────────────────────────────────────────────────┐
│                    Approval Flow                             │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  Agent requests bash command execution                       │
│  │                                                           │
│  ▼                                                           │
│  Check mode                                                  │
│  ├─ Read-only planning → Deny writes (read-only)             │
│  ├─ Agent mode → Continue checking                           │
│  └─ YOLO mode → Auto-approve unless blacklisted              │
│                                                              │
│  Blacklist check (highest priority):                         │
│  ├─ Matches blacklist → Require approval                     │
│  └─ Otherwise continue                                       │
│                                                              │
│  In Agent mode (sandboxed):                                  │
│  ├─ Risk, extra permission or unparseable shell → Reviewer   │
│  └─ Ordinary command within sandbox → Run directly           │
│                                                              │
│  In Agent mode (no sandbox):                                 │
│  ├─ Matches allow rule or whitelist → Run directly           │
│  └─ Otherwise → Selected reviewer                            │
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

### Security Recommendations

1. **Limit the whitelist** to specific command prefixes you need.
2. **Add blacklist**: Add dangerous commands like `rm -rf`, `sudo` to blacklist
3. **Use project allow rules**: Prefer `.mothx/allow.json` over global whitelist for project-specific commands
4. **Regular review**: Check approval logs to understand Agent-executed commands
5. **Combine with sandbox**: Use `--sandbox` to limit file system access

## Audit and Logging

### Enable Debug Logging

```bash
mothx --debug
```

### View Executed Commands

In debug mode, all executed commands are output to stderr:

```
[DEBUG] Executing: go build ./...
[DEBUG] Sandbox: bwrap --ro-bind /usr /usr ...
[DEBUG] Exit code: 0
```

### Log Recording

```bash
# Save logs
mothx --debug 2>mothx.log

# Analyze logs
grep "Executing:" mothx.log
```

## Troubleshooting

### bwrap Not Installed

```
Error: bwrap: command not found
```

**Solution:**

```bash
# Install bwrap
sudo apt install bubblewrap

# Check that the backend is usable
mothx doctor
```

### Permission Issues

```
Error: bwrap: Permission denied
```

**Solution:**

1. Check if bwrap is correctly installed
2. Confirm user has permission to execute bwrap
3. Check file system permissions

### Network Access

The sandbox preserves host network access, so sandboxed commands keep normal network connectivity; `allowNetwork` is deprecated and no longer controls this. If a network operation still fails, check whether an approval or allow rule blocks it (for example an upload or a remote change that needs one-time authorization) and whether the endpoint is reachable from the host itself.

### File Access Failure

```
Error: Read-only file system
```

**Solution:**

1. Identify whether the failure involves a build cache, dependency download or project output. The sandbox points `XDG_CACHE_HOME`, `GOCACHE`, `npm_config_cache`, `PIP_CACHE_DIR` and similar variables at writable task storage. Ordinary commands with the same policy share caches within a run. External grants, Git grants and detached jobs use separate caches.
2. If a tool still targets a read-only host directory, check explicit environment overrides and tool settings. Module stores, credentials and user configuration do not become writable. Use task caches or project output directories for reproducible files instead of disabling isolation.
3. For necessary writes outside the project, check for partial effects and request the smallest necessary scope through [cross-directory approval](#cross-directory-approval).

`mothx doctor` reports the number of Runner tasks and their total size in bytes under `sandbox.cache`, including active tasks. It does not delete anything by default. After an abnormal exit, run `mothx doctor --clean-sandbox-cache` to remove abandoned MothX tasks. Cleanup requires a matching task directory and an ownership marker at least one hour old that can be locked exclusively. Locked, unmarked and older-version tasks are left alone. The report shows the pre-cleanup totals and the number removed.

### Check service capabilities

Run `mothx doctor --json` and find the `sandbox.services` entry in `checks`. The `docker` and `podman` entries in `services.diagnostics` mean MothX recognizes common connection errors from those tools. `services.queries: []` means no dedicated service queries are enabled. The `skip` status means the check did not contact a service, not that a service is running or unavailable.

This check does not list containers or grant socket access. `--probe-hosting` verifies the hosting channel only. A successful handshake does not establish whether Docker or Podman is reachable.

#### Check a managed profile without contacting the service

Run this in the bound workspace, with the executable installed outside it:

```sh
MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx mothx doctor --check-readiness --json
```

Find `sandbox.readiness` in `checks`. When `readiness.code` is `valid`, `readiness.configured` lists the service names in the managed v2 profile. **Only the profile was valid at inspection time.** This does not verify the handshake, service availability or authorization. The check never launches exec-server, connects to SSH or a container socket, or cleans up profiles. `sandbox.services.queries` stays empty. Default diagnostics do not load the profile. This option conflicts with `--probe-hosting` and `--exec-server`.

On failure, read `fix`. For `unsupported_host`, use local on-demand Linux hosting with the real executable path and no PTY. For `hosting_unavailable`, check `sandbox.hosting` first. `profile_missing` indicates a missing file; `unsafe_directory` and `unsafe_profile` point to the installation directory and private file respectively. For `profile_rejected`, Runner could not validate the managed profile or target. Check supervisor liveness, directory permissions, workspace and listener identity. Never hand-edit, overwrite or downgrade the profile.

### One-time service readiness checks (Linux, experimental)

`service_readiness` is off by default. Only a lead Agent session with a standard bwrap sandbox and local on-demand hosting can opt in. `doctor` neither reads this session option nor contacts container services. SSH, resident hosting, PTY, sub-agents and ordinary SDK execution do not offer this check.

1. Install the trusted binary outside the workspace at an absolute path with no symlinks. The supervisor uses Runner SDK v0.0.5 `PublishExecReadiness` to publish a managed v2 profile for this workspace next to the real executable, with `.readiness.json` appended, for example `/opt/mothx/bin/mothx.readiness.json`. It must be private (0600) and readable by MothX. The direct parent directories of the file and socket must not be group- or world-writable. Do not hand-write profiles or grant write access to the installation directory.
2. Keep the publication handle alive. Call `Revoke` before stopping, restarting or reloading the service, then publish again. After a crash, confirm the old publisher is gone before using `InspectStaleReadiness` for explicit cleanup. See the [Runner lifecycle guide](https://github.com/startvibecoding/mothx-runner/blob/v0.0.5/examples/exec-server/README.md). File locks cannot defend against untrusted writers with the same UID. Leave this disabled if these conditions cannot be guaranteed.
3. Start MothX in the bound workspace, for example:

```sh
MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx mothx -M agent --service-readiness builder:docker
```

`builder` is a local display alias, not an address. Request `docker`, `podman` or `docker,podman`. Only the intersection with the managed profile is offered. An empty intersection, invalid profile or failed handshake prevents startup. Without the flag no profile is loaded. After a session switch, service rotation or endpoint replacement, restart MothX to negotiate again. Old approvals do not carry over.

Negotiation does not contact the service. Each check requires separate human or independent AI approval; `-P` cannot prompt a human. Once approved, the probe rechecks the target and peer PID and UID, sends one `GET /_ping`, and never retries after a timeout or disconnect. It returns an alias and status only. It cannot list containers, read logs or grant shell access to a management socket. Command approvals, allowlists and directory grants do not enable checks. Tests used temporary Unix sockets, not live services.

#### Trusted supervisor example

This Go snippet runs inside the supervisor, never inside an agent or shell tool. `binaryPath` and `workspace` are verified absolute paths. Once the listener is ready, obtain its socket path, UID (`uint32`) and PID (`int32`) from trusted launch information. `waitForStopOrReload` waits for a request without restarting the service.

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

Only stop or reload after successful revocation. On publication or revocation errors, halt automatic rotation and check the actual file and supervisor state. Never overwrite a profile or fall back to an older format. Every new publication requires fresh negotiation and approval. The client and supervisor must see the same PID namespace and Linux procfs.

### Diagnose configured hosting

Run `mothx doctor --json` and look for `sandbox.hosting`. By default this checks the Agent-mode configuration for the current directory and reports the in-process SDK, local or SSH hosting and whether the service is resident. It does not start a hosted service or connect over SSH. `configuration only` means the handshake has not been verified. The separate `sandbox` check reports the local backend, not remote bwrap availability.

After confirming that your host environment selects a trusted executable or target, run `mothx doctor --json --probe-hosting`. This starts the configured local executable or connects to the configured SSH subsystem. It verifies the binding, workspace, resident mode and sandbox capabilities on a fresh connection, then disconnects. It sends no workspace command or command environment values and does not reuse an existing session. A successful handshake does not authorize a command or imply network isolation. On failure, check `detail` and `fix`. There is no retry or fallback. This option cannot be combined with `--exec-server`.

### Single-binary exec-server deployment (experimental, Linux)

Run `make build` from the MothX repository root. On Linux, `bin/mothx` includes the Runner SDK v0.0.5 `exec-server` by default. No build tags or sibling checkout are needed. Deploy MothX with working bwrap; no separate `mothx-runner` executable is required. Run `mothx exec-server --help` for options. On other platforms the server is unavailable and exits with status 125.

Install outside the workspace at a trusted path such as `/opt/mothx/bin/mothx`. For local hosting, set `MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx` and run `mothx doctor --json --probe-hosting`. For remote hosting, use the same program in the SSH subsystem configuration below. On-demand and resident hosting differ in process lifetime, not approval or sandbox rules. `exec-server` uses private connections only. It does not start `mothx serve` or listen on a network port.

### Check a local exec-server (experimental)

On Linux, run `mothx doctor --json --exec-server /opt/mothx/bin/mothx` to opt in. This starts the specified program as your user. Only supply an absolute path to a trusted installation outside the workspace. The executable must not be group or world writable. It requires a Runner with exec-server v1 and a working bwrap backend.

`sandbox.exec_server` checks the handshake for the current workspace only. MothX uses temporary state and a minimal environment, sends one `hello`, then disconnects. Success does not establish full policy compatibility or network isolation, or switch `bash` to hosted execution. Failure does not trigger a retry or change targets.

### Enable local hosting (experimental)

The in-process Runner SDK remains the default. On Linux in Agent mode, select a trusted Runner supporting `exec-server --bound` in the **host terminal launching MothX**:

```sh
MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx mothx
```

Use an absolute path outside the workspace, not writable by group or others. Do not source the path from project scripts. Project settings, tool arguments and `env.json` cannot select the executable. Hosting requires bwrap, a standard sandbox with Git protection, one workspace and sh, bash or zsh in `/bin` or `/usr/bin`. The basic doctor handshake does not establish bound-profile compatibility.

With only this variable set, each Agent in a run starts its own child on demand. A private pipe binds the workspace, credential masks, environment allowlist and approval policy. Jobs on one connection share a task cache, not a shell. Each input and EOF still requires review. Network access is not isolated. Extra write roots, temporary Git or external command grants, detached services, reattachment and SSH are unsupported in this local hosting mode. A policy mismatch or disconnect does not trigger SDK or native fallback or command replay. Check for partial effects if delivery is uncertain. Unset the host variable and restart MothX to restore the default execution path.

#### Reuse the Runner process within a session

To avoid starting a new Runner for every run, use a version supporting `exec-server --resident` under the same prerequisites:

```sh
MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx MOTHX_EXEC_SERVER_RESIDENT=1 mothx
```

The first hosted command starts the service. It belongs to one session and does not listen on a port or filesystem path. Each Run/Agent still has its own connection, task, cache and approvals. Jobs cannot be accessed from another connection. Commands and shells do not survive their run. Switching, detaching or closing the session stops the service.

A service accepts up to 8 concurrent connections and 4096 distinct Run/Agent identities over its lifetime. Reaching a limit, an incompatible configuration or service exit never causes automatic restart, replay or fallback. Before changing the Runner or workspace policy, check for partial effects, then close the session and start with the new configuration. Unset `MOTHX_EXEC_SERVER_RESIDENT` rather than setting it to `0` to disable reuse. Unset both variables to restore the default SDK.

#### Local line-oriented PTY (experimental)

Requires Linux Agent mode, standard local confinement, a Runner supporting the PTY binding and working bwrap. In the host terminal launching MothX:

```sh
export MOTHX_EXEC_SERVER=/opt/mothx/bin/mothx
export MOTHX_EXEC_SERVER_PTY=1
mothx doctor --json --probe-hosting
```

Look for `pty=line` and a verified handshake in `sandbox.hosting`. The handshake checks the protocol; allocation happens at command start. Local resident mode is optional. SSH is incompatible. Unset the PTY variable and restart to disable it. Neither incompatibility nor allocation failure triggers a retry with pipes.

Each explicit request gets a fresh 80×24 pseudo-terminal with merged stdout and stderr. Echo starts off but programs can re-enable it. Never send passwords or tokens. Only line input is supported. Do not rely on a controlling terminal, job control or full-screen applications. Opening and every write require separate reviews. The terminal closes on job completion or run cancellation.

### On-demand SSH execution (experimental)

Requires Agent mode and Linux on both ends. The remote administrator must deploy the single-binary MothX build or a compatible standalone Runner, plus bwrap, for a trusted, dedicated non-root account. For standalone deployments replace the executable below with `/opt/mothx/bin/mothx-runner`. Configure a fixed OpenSSH subsystem:

```text
Subsystem mothx-exec-v1 /opt/mothx/bin/mothx exec-server --ssh-target build@lab.example --workspace /srv/app
```

Defining a subsystem does not restrict other uses of that SSH account. Administrators must independently restrict login, forwarding and account privileges, and control the program, environment and paths. The username must match the actual account. Use an existing canonical absolute directory with no root .git entry or an ordinary .git directory. Linked worktrees are unsupported. Verify the host key and arrange noninteractive authentication on the client before use.

```sh
MOTHX_SSH_TARGET=build@lab.example MOTHX_SSH_WORKSPACE=/srv/app mothx
```

Leave both local hosting variables unset. MothX uses /usr/bin/ssh on the default port with strict host key checking and a fixed subsystem. It does not use SSH configuration aliases, forward an agent or send the local command environment. Use lowercase user@host and a path containing only letters, digits, slashes, dots, underscores and hyphens. Both ends must agree on the exact target and directory. Each Run/Agent gets a separate service with standard confinement, Git protection and default sensitive system path masks. Network access is not isolated. Custom denied paths and additional write roots are incompatible.

Only commands run remotely. File tools remain local and **files are not synchronized**. Every command requires a one-time review; neither local allow rules nor recovered approvals grant permission. Disconnection or incompatibility never triggers replay or local fallback. Check remote side effects before taking further action if the result is uncertain. Only simulated transport has been tested so far, not a live SSH deployment.

### Session-resident SSH (experimental)

The same account and sandbox requirements apply. Register a separate fixed subsystem:

```text
Subsystem mothx-exec-resident-v1 /opt/mothx/bin/mothx exec-server --resident --ssh-target build@lab.example --workspace /srv/app
```

On the client:

```sh
MOTHX_SSH_TARGET=build@lab.example MOTHX_SSH_WORKSPACE=/srv/app MOTHX_SSH_RESIDENT=1 mothx
```

The first command starts a service on a private SSH connection for this session. Up to 8 Run/Agent channels may be active, with 4096 identities over the service lifetime. Channels share workspace files but not approvals, tasks, caches or output. Closing a channel cancels its jobs. Switching or closing a session closes the connection. The client sends a heartbeat every 15 seconds. After 60 seconds without a complete frame the server cancels all jobs and exits. Cleanup may be delayed during network failures and is not guaranteed after a hard crash. No automatic reconnection, on-demand fallback or detached jobs. Unset `MOTHX_SSH_RESIDENT` and restart to disable this mode.

## References

- [bubblewrap GitHub](https://github.com/containers/bubblewrap)
- [Linux Namespaces](https://man7.org/linux/man-pages/man7/namespaces.7.html)
- [seccomp](https://man7.org/linux/man-pages/man2/seccomp.2.html)
- [Security Best Practices](https://owasp.org/www-project-developer-guide/)
