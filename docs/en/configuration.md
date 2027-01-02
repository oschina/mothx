# Configuration Guide

## Configuration File Locations

MothX uses two configuration files:

| File | Platform | Scope | Priority |
|------|----------|-------|----------|
| `~/.mothx/settings.json` | Linux/macOS | Global (all projects) | Low |
| `%APPDATA%\mothx\settings.json` | Windows | Global (all projects) | Low |
| `.mothx/settings.json` | All | Project-level | High |

> **Tip:** Override the global configuration directory with `MOTHX_DIR`.

> **Windows:** `%APPDATA%` resolves to `C:\Users\<Username>\AppData\Roaming`, so the full path is typically `C:\Users\<Username>\AppData\Roaming\mothx\settings.json`.

Project-level configuration overrides global configuration. Providers are merged by provider ID and then by fields explicitly present in the project file. An explicitly supplied `models` array replaces that provider's inherited model list.

Serve reads and saves global settings through `/api/settings`. Project and environment overrides still apply at runtime. Authentication tokens returned by `/api/serve/config` are masked references scoped to the running server process. Reload the configuration before saving after a server restart or token removal.

### Getting started

Configure a provider connection, choose a default model and save. You can now start a new session. We recommend keeping `agent` mode and letting the sandbox follow the mode.

- **Native:** Settings opens **Agent → Provider** by default. Available controls depend on the connected ACP service.
- **Web UI:** Open **Settings → Providers & models**. Service status and diagnostics are still under **Overview**.
- **TUI:** Enter `/settings`, configure a provider in the first menu item, then choose a model under **Default model & mode**. Press `Esc` to go back one level.

Adjust the mode and AI review in **Application** (Native), **App Settings** (Web UI) or **Default model & mode** (TUI). Turning off AI review does not disable sandbox isolation. Use **Advanced security** to add `allowedWrite` only if additional directories need write access. For listeners and channels, see [Serve configuration](serve.md#configuration).

### Legacy Directories

The current release uses `.mothx` for project files and `~/.mothx` (or `%APPDATA%\mothx` on Windows) for global files. Legacy `.vibe` and `.vibecoding` directories are neither read nor migrated. Copy any configuration you still need into the corresponding `.mothx` directory and review paths and fields.


### `tuilang` (TUI language)

The top-level `tuilang` setting accepts `"auto"` (the default), `"zh"`, or `"en"`. `zh` and `en` force the corresponding language. In `auto`, MothX checks the current UTC offset once at TUI startup: exactly UTC+08:00 selects Chinese; every other offset selects English. A project `.mothx/settings.json` value overrides the global value. The TUI `/settings` menu can switch the language, choose global or project scope, and apply a successful change immediately. Slash command syntax remains English in every language.
## Configuration Structure

### Complete Example

```json
{
  "providers": {
    "deepseek-anthropic": {
      "baseUrl": "https://api.deepseek.com/anthropic",
      "apiKey": "${DEEPSEEK_API_KEY}",
      "api": "anthropic-messages",
      "thinkingFormat": "deepseek",
      "cacheControl": false,
      "models": [
        {
          "id": "deepseek-flash",
          "name": "DeepSeek-Flash",
          "reasoning": true,
          "input": ["text", "image"],
          "contextWindow": 1000000,
          "maxTokens": 384000,
          "cost": { "input": 0.5, "output": 2.0 }
        },
        {
          "id": "deepseek-v4-pro",
          "name": "DeepSeek-V4-Pro",
          "reasoning": true,
          "contextWindow": 1000000,
          "maxTokens": 384000,
          "cost": { "input": 1, "output": 4 }
        }
      ]
    },
    "deepseek-openai": {
      "baseUrl": "https://api.deepseek.com",
      "apiKey": "${DEEPSEEK_API_KEY}",
      "api": "openai-responses",
      "models": [
        {
          "id": "deepseek-flash",
          "name": "DeepSeek-Flash",
          "reasoning": true,
          "input": ["text", "image"],
          "contextWindow": 1000000,
          "maxTokens": 384000,
          "cost": { "input": 0.5, "output": 2.0 }
        },
        {
          "id": "deepseek-v4-pro",
          "name": "DeepSeek-V4-Pro",
          "reasoning": true,
          "contextWindow": 1000000,
          "maxTokens": 384000,
          "cost": { "input": 1, "output": 4 }
        }
      ]
    }
  },
  "defaultProvider": "deepseek-openai",
  "defaultModel": "deepseek-flash",
  "defaultMode": "agent",
  "defaultThinkingLevel": "medium",
  "toolExecution": {
    "mode": "parallel",
    "maxConcurrency": 10
  },
  "statusLine": {
    "enabled": false,
    "type": "command",
    "command": "ccstatusline",
    "padding": 0,
    "refreshInterval": 10,
    "timeoutMs": 800,
    "fallback": "builtin"
  },
  "enablePlanTool": true,
  "enableArtifact": false,
  "enableACPArtifact": false,
  "maxContextTokens": 1000000,
  "contextFiles": {
    "enabled": true,
    "extraFiles": ["/path/to/extra-context.md"]
  },
  "skillsDir": "~/.mothx/skills",
  "compaction": {
    "enabled": true,
    "reserveTokens": 16384,
    "keepRecentTokens": 20000,
    "tokenizer": "auto",
    "template": "default"
  },
  "sandbox": {
    "enabled": false,
    "level": "none",
    "bwrapPath": "",
    "allowedRead": ["/usr", "/lib", "/lib64", "/bin", "/sbin"],
    "allowedWrite": [],
    "deniedPaths": ["/etc/shadow", "/etc/gshadow", "/root"],
    "passEnv": ["PATH", "HOME", "USER", "LANG", "TERM", "SHELL"],
    "tmpSize": "100m"
  },
  "sessionDir": "~/.mothx/sessions",
  "shellPath": "/bin/bash",
  "shellCommandPrefix": "",
  "theme": "dark",
  "tuilang": "auto",
  "retry": {
    "enabled": true,
    "maxRetries": 5,
    "baseDelayMs": 3000
  },
  "approval": {
    "bashWhitelist": [],
    "bashBlacklist": ["rm -rf", "sudo"],
    "confirmBeforeWrite": false,
    "aiAutoReview": true
  }
}
```

## All Configuration Fields

### Top-Level Fields Reference

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `providers` | object | *(see below)* | Provider configurations (keyed by name) |
| `defaultProvider` | string | `"deepseek-openai"` | Which provider to use by default |
| `defaultModel` | string | `"deepseek-flash"` | Which model ID to use by default |
| `defaultMode` | string | `"agent"` | Choose `agent`, `yolo`, or `os`. Use `/plan` to start read-only planning |
| `defaultThinkingLevel` | string | `"medium"` | Default thinking level |
| `toolExecution` | object | *(see below)* | Local function/custom tool execution mode and per-batch concurrency |
| `statusLine` | object | *(see below)* | External status line command settings for TUI only |
| `enablePlanTool` | bool | `true` | Register the built-in `plan` tool |
| `enableArtifact` | bool | `false` | Allow TUI/CLI sessions to publish generated artifacts |
| `enableACPArtifact` | bool | `false` | Allow Native/ACP sessions to publish generated artifacts |
| `imageGeneration` | object | *(disabled)* | Standalone image-generation tool settings |
| `maxContextTokens` | int | `0` (auto) | Override maximum context token count |
| `contextFiles` | object | *(see below)* | Context file loading settings |
| `skillsDir` | string | `"~/.mothx/skills"` | Global skills directory path |
| `skills` | object | *(empty)* | Skill loading overrides (currently a disable list) |
| `skillHub` | object | built-in defaults | Online skill marketplace settings |
| `compaction` | object | *(see below)* | Context compaction settings |
| `sandbox` | object | *(see below)* | Sandbox execution settings |
| `sessionDir` | string | `"~/.mothx/sessions"` | SQLite session storage directory |
| `shellPath` | string | `""` (auto) | Default shell for the TUI status line and Serve terminal |
| `shellCommandPrefix` | string | `""` | Prefix for the external TUI status line command only |
| `theme` | string | `"dark"` | Style name passed to the external TUI status line |
| `tuilang` | string | `"auto"` | TUI language: `"auto"`, `"zh"`, or `"en"` |
| `retry` | object | *(see below)* | API call retry settings |
| `approval` | object | *(see below)* | Bash command approval settings |
| `worktree` | object | *(see below)* | Isolated git worktree settings |
| `maintenance` | object | *(see below)* | Runtime-owned background housekeeping (attachment and session storage maintenance) |
| `webSearch` | object | *(see below)* | DeepSeek web search/fetch tool settings |
| `updateCheck` | bool | `true` | Enable npm-based update notifications |
| `taskNotifications` | bool | `true` | Send a system reminder when a task completes, fails, or is incomplete (TUI system notification utility with terminal fallback, Native OS notification, WebUI browser notification) |

---

## Configuration Details

### statusLine

TUI-only status line command configuration. When enabled, MothX sends the current status JSON to an external command via stdin and replaces the built-in footer below the input box with that command's stdout.

If it is disabled, not configured, still on its first run, times out, fails, or returns empty output, the TUI keeps the current built-in footer.

Other modes ignore this setting entirely, including Serve, Channels, ACP, and print mode.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `enabled` | bool | `false` | Enable the external status line |
| `type` | string | `"command"` | Currently only `"command"` is supported |
| `command` | string | `""` | Status line command to execute, for example `ccstatusline` |
| `padding` | int | `0` | Blank lines appended after the status line output |
| `refreshInterval` | int | `0` | Optional periodic refresh in seconds; `0` means event-driven only |
| `timeoutMs` | int | `800` | Per-invocation timeout in milliseconds |
| `fallback` | string | `"builtin"` | Legacy field. The built-in footer is used on failure. |

Minimal example:

```json
{
  "statusLine": {
    "enabled": true,
    "type": "command",
    "command": "ccstatusline",
    "refreshInterval": 10,
    "timeoutMs": 800
  }
}
```

Notes:

- The current implementation supports `stdin snapshot` mode only.
- It does not emit `transcript_path`.
- It does not generate transcript JSONL files for `ccstatusline`.
- Widgets that depend on transcript history scanning may therefore be empty or less accurate.

### providers

Multi-provider configuration. Each provider is an object keyed by a user-chosen name:

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `baseUrl` | string | ✓ | — | API base URL |
| `vendor` | string | — | auto-detect | Optional vendor adapter name (see below) |
| `apiKey` | string | — | `""` | API key (see [Authentication](#authentication-configuration) below) |
| `api` | string | — | auto-detect | API protocol: `"openai-chat"`, `"openai-responses"`, `"anthropic-messages"`, `"google-gemini"`, or `"google-vertex"` |
| `httpProxy` | string | — | `""` | Optional per-provider HTTP proxy URL, e.g. `"http://127.0.0.1:7890"` |
| `forceHTTP11` | bool | — | `false` | Force HTTP/1.1 for this provider by disabling HTTP/2 on the provider HTTP client |
| `headers` | object | — | `{}` | Optional custom HTTP headers applied to every provider request; values support the same `${ENV}` and `!cmd` resolution as `apiKey` |
| `thinkingFormat` | string | — | auto-detect | Thinking parameter format (see below) |
| `cacheControl` | bool | — | `false` | Enable Anthropic prompt caching; set `true` when using Claude models |
| `stopSequences` | array | — | `[]` | Optional stop sequences for providers that support them (Anthropic Messages: at most 16 sequences, 512 bytes each) |
| `userId` | string | — | `""` | Optional metadata user identifier sent as Anthropic `metadata.user_id` |
| `safetyCheck` | string | — | `""` | Optional content-safety review level; DeepSeek supports `"high"` (`""` or `"low"` leaves it disabled) |
| `models` | array | — | `[]` | List of available models |

#### vendor field

The `vendor` field selects a vendor adapter without changing the provider config schema. It is optional; when omitted, MothX tries to detect the vendor from `baseUrl`, then falls back to the generic protocol provider selected by `api`.

Selection order:

1. Explicit `vendor`
2. Base URL detection
3. Generic fallback: `openai-chat`, `openai-responses`, `anthropic-messages`, `google-gemini`, or `google-vertex`

Built-in vendor adapters include `openai`, `anthropic`, `claude`, `deepseek`, `agnes`, `google-gemini`, `google-vertex`, `xiaomi`, `xiaomi-token-plan-ams`, `xiaomi-token-plan-cn`, `xiaomi-token-plan-sgp`, `volcengine`, `kimi`, `minimax`, `qianfan`, `bailian`, `moark`, `openrouter`, `together`, `groq`, `fireworks`, `mistral`, `github-copilot`, `cloudflare-ai-gateway`, `cloudflare-workers-ai`, `sensenova`, and `amazon-bedrock`.

```json
{
  "providers": {
    "custom-deepseek": {
      "vendor": "deepseek",
      "baseUrl": "https://api.deepseek.com",
      "apiKey": "${DEEPSEEK_API_KEY}",
      "api": "openai-responses",
      "headers": {
        "X-Request-Source": "mothx",
        "X-Gateway-Token": "${MY_GATEWAY_TOKEN}"
      },
      "models": [
        { "id": "deepseek-flash", "name": "DeepSeek-Flash", "contextWindow": 1000000 }
      ]
    }
  }
}
```

#### Volcengine / Doubao example

The built-in `volcengine` provider uses the Ark OpenAI-compatible endpoint and supports Doubao Seed models. It can also be detected automatically from `ark.cn-beijing.volces.com`.

```json
{
  "providers": {
    "volcengine": {
      "vendor": "volcengine",
      "baseUrl": "https://ark.cn-beijing.volces.com/api/v3",
      "apiKey": "${VOLCENGINE_API_KEY}",
      "api": "openai-chat",
      "models": [
        { "id": "doubao-seed-evolving", "name": "Doubao Seed Evolving", "contextWindow": 262144, "maxTokens": 262144, "input": ["text", "image"] },
        { "id": "doubao-seed-2-1-pro-260628", "name": "Doubao Seed 2.1 Pro", "contextWindow": 262144, "maxTokens": 262144, "input": ["text", "image"] }
      ]
    }
  }
}
```

#### SenseNova (商汤日日新) example

The built-in `sensenova` provider uses the SenseNova token-plan endpoint and the OpenAI-compatible `openai-chat` API. It ships `sensenova-6.8-flash` and `sensenova-6.8-flash-lite`, both with a 1,000,000-token context window, a 131,072-token output ceiling, reasoning support, and `text`/`image` input. The vendor is also detected automatically from `token.sensenova.cn`.

```json
{
  "providers": {
    "sensenova": {
      "vendor": "sensenova",
      "baseUrl": "https://token.sensenova.cn/v1",
      "apiKey": "${SENSENOVA_API_KEY}",
      "api": "openai-chat",
      "models": [
        { "id": "sensenova-6.8-flash", "name": "SenseNova 6.8 Flash", "reasoning": true, "contextWindow": 1000000, "maxTokens": 131072, "input": ["text", "image"] },
        { "id": "sensenova-6.8-flash-lite", "name": "SenseNova 6.8 Flash Lite", "reasoning": true, "contextWindow": 1000000, "maxTokens": 131072, "input": ["text", "image"] }
      ]
    }
  }
}
```

#### Pointing MothX at a self-hosted or gateway endpoint

Any endpoint that speaks the OpenAI **Responses** API can be used as a provider by setting `api` to `"openai-responses"` and pointing `baseUrl` at it. This is the supported way to put a gateway, a corporate proxy, or your own translation shim in front of a model:

```json
{
  "providers": {
    "my-gateway": {
      "baseUrl": "http://127.0.0.1:8787/v1",
      "apiKey": "${MY_GATEWAY_TOKEN}",
      "api": "openai-responses",
      "httpProxy": "http://127.0.0.1:7890",
      "headers": {
        "X-Request-Source": "mothx"
      },
      "models": [
        { "id": "gpt-5.3-codex", "name": "GPT-5.3 Codex (gateway)", "reasoning": true, "contextWindow": 400000, "maxTokens": 128000, "input": ["text", "image"] }
      ]
    }
  },
  "defaultProvider": "my-gateway"
}
```

Notes for gateway setups:

- `apiKey` is the credential the **gateway** expects. MothX supports a plain string, `${ENV_VAR}`, and `!command` (with `VIBECODING_ALLOW_SHELL_CONFIG=1`), so a gateway that reads a token from disk or a secret manager works the same way a direct provider does.
- Declare the models explicitly. A gateway that does not implement `/v1/models` still works, because MothX uses the `models` list you configure.
- Use `"openai-chat"` instead of `"openai-responses"` when the gateway only implements Chat Completions. Reasoning models then need a `thinkingFormat` that the upstream understands.
- Verify the gateway with `mothx doctor` or the `mothx speedtest` command before starting a long run.

#### Using OpenAI Codex models

The built-in `openai` provider is already configured for the Codex model family: it uses the Responses API (`"openai-responses"`), points at `https://api.openai.com/v1`, and sends the Codex CLI user agent its endpoint expects. The Codex models (`gpt-5-codex`, `gpt-5.1-codex`, `gpt-5.2-codex`, `gpt-5.3-codex`, …) are part of the built-in model list, so no settings change is needed beyond an API key:

```bash
export OPENAI_API_KEY=sk-...
mothx --provider openai --model gpt-5.3-codex
```

**This uses the OpenAI API, billed per token.** It is not covered by a ChatGPT Plus/Pro subscription. See the FAQ entry "Can I use my ChatGPT/Codex subscription in MothX?" for why a ChatGPT subscription cannot be pointed at MothX directly.

### webSearch

Local web-search backend settings. This is disabled by default. When enabled, MothX registers the local `web_search` tool for chat providers without native hosted search. `web_fetch` is available for the DeepSeek backend. Provider-native hosted search (OpenAI Responses, and Anthropic Messages while `webSearch` is enabled) remains available and takes precedence over the local `web_search` function when present.

| Field | Type | Required | Default | Description |
|-------|------|----------|---------|-------------|
| `enabled` | bool | — | `false` | Enable the local `web_search` tool (and `web_fetch` for DeepSeek) |
| `backend` | string | — | `deepseek` | `deepseek` or `yuanbao` (Tencent Yuanbao SearchPro) |
| `provider` | string | — | `deepseek-openai` | DeepSeek credential fallback provider; ignored by the Yuanbao backend |
| `baseUrl` | string | — | backend default | DeepSeek: `https://api.deepseek.com` (`/v1/tools/search` and `/v1/tools/fetch`). Yuanbao: `https://api.wsa.cloud.tencent.com` (`/SearchPro`) |
| `token` | string | — | backend default | DeepSeek: provider `apiKey` or `${DEEPSEEK_API_KEY}`. Yuanbao: `${TENCENTCLOUD_WSA_APIKEY}`. An explicit value overrides the fallback |

DeepSeek example:

```json
{
  "webSearch": {
    "enabled": true,
    "backend": "deepseek",
    "provider": "deepseek-openai",
    "baseUrl": "https://api.deepseek.com",
    "token": "${DEEPSEEK_API_KEY}"
  }
}
```

Tencent Yuanbao example:

```json
{
  "webSearch": {
    "enabled": true,
    "backend": "yuanbao",
    "baseUrl": "https://api.wsa.cloud.tencent.com",
    "token": "${TENCENTCLOUD_WSA_APIKEY}"
  }
}
```

Both backends use Bearer authentication and read-only requests, so they may be used in plan mode. With `deepseek`, `web_search` accepts a query plus optional `count` (1–50), `ori_question`, `localization`, and `need_content`, and `web_fetch` accepts one HTTP/HTTPS URL and returns the page as Markdown. With `yuanbao`, `web_search` sends `{"Query": ...}` to `/SearchPro` and normalizes the returned `Pages` (title, URL, site, date, score, passage); the Yuanbao API currently provides search only, so `web_fetch` is not registered.

#### api field

The `api` field specifies the **protocol format**, not the service provider. You can point any provider to any compatible endpoint:

- `openai-chat`: OpenAI Chat Completions API format
- `openai-responses`: OpenAI Responses API format (`POST /v1/responses`)
- `anthropic-messages`: Anthropic Messages API format
- `google-gemini`: Native Gemini API `streamGenerateContent` format
- `google-vertex`: Native Vertex AI Gemini `streamGenerateContent` format

For example, DeepSeek offers both formats at different endpoints, and you can also use these formats to connect to the actual OpenAI or Anthropic services.

If not specified, auto-detected based on `baseUrl`:
- Contains `generativelanguage.googleapis.com` → `google-gemini`
- Contains `aiplatform.googleapis.com` → `google-vertex`
- Contains "anthropic" → `anthropic-messages`
- Others → `openai-chat`

#### responses field

`responses` configures the advanced behavior used when `api` is `"openai-responses"`. All fields are optional; model compatibility flags may reject unsupported fields before an upstream request is made.

```json
{
  "providers": {
    "openai": {
      "baseUrl": "https://api.openai.com/v1",
      "apiKey": "${OPENAI_API_KEY}",
      "api": "openai-responses",
      "responses": {
        "stateMode": "previous_response_id",
        "reasoningSummary": "auto",
        "reasoningContext": "all_turns",
        "promptCacheEnabled": true,
        "promptCacheMode": "implicit"
      }
    }
  }
}
```

| Field | Values / Type | Description |
|-------|---------------|-------------|
| `stateMode` | `replay`, `previous_response_id`, `conversation` | Session state strategy. `replay` is local-history replay; `previous_response_id` continues the provider response lineage; `conversation` requires `conversation`. |
| `store` | bool | Request upstream response storage when supported. |
| `conversation` | string | Provider conversation ID; required with `stateMode: "conversation"`. |
| `truncation` | `auto`, `disabled` | Upstream Responses truncation behavior. |
| `background` | bool | In Serve, run supported Responses requests remotely as durable background jobs. MothX polls them, resumes recoverable jobs after a restart, and handles local tools. |
| `reasoningSummary` | `auto`, `concise`, `detailed`, `none`, `off` | Request a reasoning summary where supported. |
| `reasoningContext` | `auto`, `current_turn`, `all_turns` | Controls the reasoning context sent between turns. |
| `reasoningMode` | `standard`, `pro` | Provider-specific reasoning mode. |
| `promptCacheEnabled` | bool | Enabled by default for Responses providers; set `false` to disable prompt-cache fields. |
| `promptCacheKey`, `promptCacheRetention`, `promptCacheMode`, `promptCacheTTL` | string | Prompt-cache key and provider-specific retention/mode/TTL controls. |
| `safetyIdentifier` | string | Provider safety identifier. |
| `metadata` | object | Non-sensitive provider metadata (maximum 16 entries). |
| `include` | string array | Extra supported Response item fields to include. |
| `serviceTier` | string | Provider service tier. |
| `structuredOutput` | object | JSON Schema structured output: `name`, `description`, `strict`, and `schema`. |
| `toolControl` | object | Tool selection and execution controls: `choice`, `parallel`, `maxCalls`. |
| `hostedTools` | object | Provider-hosted tool options: `webSearch`, `fileSearch`, `codeInterpreter`, `imageGeneration`, and `remoteMCP`. |

`background` is only available through `mothx serve`; normal CLI/TUI/ACP requests continue to use the streaming agent loop. A background-capable provider must support the selected model and Responses features.

`toolControl.choice` selects the `tool_choice` sent to OpenAI Responses providers: `auto`, `none`, `required`, or the name of a tool to force that tool. The WebUI exposes `responses.toolControl` under Settings > Providers (Tool Choice, Parallel Tool Calls, Max Tool Calls), and the TUI exposes it under `/settings` > provider > B. Protocol > Responses. The TUI editor writes the global settings file; project-level overrides remain supported through `.mothx/settings.json`.

Google native providers can be configured directly:

```json
{
  "providers": {
    "google-gemini": {
      "baseUrl": "https://generativelanguage.googleapis.com/v1beta/models",
      "apiKey": "${GOOGLE_API_KEY}",
      "api": "google-gemini",
      "models": [
        { "id": "gemini-2.5-flash", "name": "Gemini 2.5 Flash", "reasoning": true, "contextWindow": 1000000, "maxTokens": 65536 }
      ]
    },
    "google-vertex": {
      "baseUrl": "https://aiplatform.googleapis.com/v1/publishers/google/models",
      "apiKey": "${GOOGLE_CLOUD_API_KEY}",
      "api": "google-vertex",
      "models": [
        { "id": "gemini-2.5-flash", "name": "Gemini 2.5 Flash", "reasoning": true, "contextWindow": 1000000, "maxTokens": 65536 }
      ]
    }
  }
}
```

For `google-vertex`, `${GOOGLE_CLOUD_API_KEY}` uses the Vertex AI API key path and does not require `gcloud`, project, or location in the URL. OAuth access tokens are still supported by using a project-scoped URL such as `https://aiplatform.googleapis.com/v1/projects/YOUR_PROJECT/locations/global/publishers/google/models` and an access token value such as `!gcloud auth print-access-token`. Set `VIBECODING_ALLOW_SHELL_CONFIG=1` before using `!command` values.

#### thinkingFormat field

Specifies how thinking/reasoning parameters are sent to the API:

| Value | Behavior |
|-------|----------|
| `""` (empty) | Auto-detect based on URL |
| `"openai"` | Use OpenAI `reasoning_effort` format |
| `"anthropic"` | Use Anthropic `thinking` with `budget_tokens` |
| `"deepseek"` | Use DeepSeek `thinking: {type: "enabled"}` + `reasoning_effort` (OpenAI) or `output_config.effort` (Anthropic); an explicit off sends `thinking: {type: "disabled"}` |
| `"xiaomi"` | Legacy thinking-only format: `thinking: {type: "enabled"}` |
| `"thinking-only"` | Thinking switch without an effort field; use it to opt a DeepSeek V4.1 deployment out of `reasoning_effort`; an explicit off sends `thinking: {type: "disabled"}` |
| `"deepseek-v4.1"` | DeepSeek V4.1 `reasoning_effort`: `none` (no thinking), `minimal`, `low`, `medium`, `high`, `xhigh`, `max` |
| `"kimi"` | Kimi `reasoning_effort`: `low`, `high`, `max` |
| `"qwen"` | Qwen hybrid thinking: `enable_thinking` plus `thinking_budget` |
| `"zai"` | GLM/Z.ai thinking switch plus `reasoning_effort` mapped to `low`/`high`/`max` |
| `"doubao-seed"` | Doubao Seed 2.1 / Evolving `reasoning_effort`: `minimal` (no thinking), `low`, `medium`, `high` (default) |

When not set, automatically detects:
- URL contains `deepseek` → `"deepseek"`
- URL contains `xiaomimimo` → `"xiaomi"`
- Model ID matches `doubao-seed-2.1*` or `doubao-seed-evolving` → `"doubao-seed"`
- Model ID contains `deepseek-v4.1` or `deepseek-v4-1` → `"deepseek-v4.1"`
- Model ID contains `qwen3.5`, `qwen3.6`, `qwen3.7`, or `qwen3.8` → `"qwen"`
- Model ID contains `glm` → `"zai"`

An explicit provider `thinkingFormat` (or a model's `compat.thinkingFormat`) always wins over these heuristics. A deployment that only accepts the older thinking switch can opt out of `reasoning_effort` by setting `thinkingFormat` to `thinking-only`.

DeepSeek effort values follow its documented mapping: `minimal`/`low` → `low`, `medium`/`high`/`xhigh` → `high`, `max` → `max`. An explicit off sends `thinking: {type: "disabled"}` for Chat Completions and Anthropic Messages, and `reasoning_effort: "none"` for DeepSeek V4.1 and the Responses API.

Qwen hybrid thinking models send `enable_thinking: false` for an explicit off. GLM models map effort to `low`/`high`/`max` (`medium`/`high`/`xhigh` → `high`); GLM-5.3 cannot disable reasoning, so an explicit off leaves the vendor's always-on default instead of sending the rejected `thinking.type: "disabled"`.

When a Chat Completions request carries tools, replayed assistant messages carry their recorded reasoning content as `reasoning_content`. Endpoints that require the field always receive it, even when no reasoning was recorded: official DeepSeek, Kimi/Moonshot, and MiMo — including `mimo-*` model IDs served by aggregators such as B.AI, Moark, or OpenRouter. No empty placeholder is synthesized for models that do not require it.

MothX also learns this at runtime: when an OpenAI-compatible gateway rejects `reasoning_effort`, it retries immediately without the field, shows the reason in the retry notice, and records `thinkingFormat: "thinking-only"` plus `supportsReasoningEffort: false` on that model so later runs omit it.

```json
{
  "providers": {
    "deepseek-openai": {
      "baseUrl": "https://api.deepseek.com",
      "apiKey": "sk-...",
      "api": "openai-responses",
      "thinkingFormat": "deepseek"
    }
  }
}
```

#### cacheControl field

Enable Anthropic-style prompt caching. When set to `true`, MothX adds cache control headers to requests. **You should enable this when using Claude models through the Anthropic API** to reduce cost and latency.

```json
{
  "providers": {
    "anthropic": {
      "baseUrl": "https://api.anthropic.com",
      "apiKey": "${ANTHROPIC_API_KEY}",
      "api": "anthropic-messages",
      "cacheControl": true,
      "models": [
        {
          "id": "claude-sonnet-4-20250514",
          "name": "Claude Sonnet 4",
          "contextWindow": 200000,
          "maxTokens": 8192,
          "cost": {
            "input": 3,
            "output": 15,
            "cacheRead": 0.3,
            "cacheWrite": 3.75
          }
        }
      ]
    }
  }
}
```

#### models array

Each model in the `models` array:

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `id` | string | — | Model ID sent to the API |
| `name` | string | — | Human-readable display name |
| `reasoning` | bool | `false` | Whether the model supports thinking/reasoning |
| `contextWindow` | int | `0` | Context window size (tokens) |
| `maxTokens` | int | `0` | Maximum output tokens per response. An explicit `0` disables the output-token limit on OpenAI/Google-style endpoints (the field is omitted from the request); Anthropic endpoints require `max_tokens`, so an explicit `0` falls back to the default of 16384 there |
| `input` | []string | `[]` | Supported input modalities: `"text"`, `"image"` |
| `cost` | object | `null` | Pricing per million tokens |
| `compat` | object | `null` | Model-specific compatibility flags for provider quirks |

The `cost` object:

| Field | Type | Description |
|-------|------|-------------|
| `input` | float | Cost per million input tokens |
| `output` | float | Cost per million output tokens |
| `cacheRead` | float | Cost per million cached read tokens (Anthropic) |
| `cacheWrite` | float | Cost per million cached write tokens (Anthropic) |

The `compat` object is optional and should only be set when a model needs protocol-specific adjustments:

| Field | Type | Description |
|-------|------|-------------|
| `thinkingFormat` | string | Override model thinking format (`openai`, `deepseek`, `xiaomi`, `anthropic`, etc.) |
| `requiresReasoningContentOnAssistant` | bool | Send empty `reasoning_content` on replayed assistant messages (also inferred for Kimi/MiMo model IDs and DeepSeek/MiMo/Moonshot endpoints) |
| `requiresReasoningContentOnAssistantMessages` | bool | Alias used by the reference implementation; treated the same as above |
| `forceAdaptiveThinking` | bool | Force Anthropic adaptive thinking format |
| `supportsReasoningEffort` | bool | Whether the model accepts `reasoning_effort` |
| `maxTokensField` | string | Use `max_tokens` or `max_completion_tokens` |
| `supportsDeveloperRole` | bool | Whether developer-role messages are supported |
| `supportsStore` | bool | Whether OpenAI `store` is supported |
| `supportsStrictMode` | bool | Whether strict tool schemas are supported |
| `supportsParallelToolCalls` | bool | Whether the provider/model accepts explicit parallel tool-call controls; set `false` for gateways that reject them. Anthropic Messages then omits the entire `tool_choice` object, not only `disable_parallel_tool_use` |
| `supportsToolChoice` | bool | Whether the provider/model accepts explicit tool-choice controls; Anthropic Messages omits `tool_choice` when this is `false` |
| `supportsCacheControlOnTools` | bool | Whether cache control can be applied to tool definitions |
| `supportsLongCacheRetention` | bool | Whether long prompt-cache retention is supported |
| `sendSessionAffinityHeaders` | bool | Whether session affinity headers should be sent |
| `supportsEagerToolInputStreaming` | bool | Whether Anthropic eager tool input streaming is supported |

`supportsToolChoice` and `supportsParallelToolCalls` are also editable in the WebUI model row and in the TUI under `/settings` > model > Compatibility; the remaining flags stay file-only.

```json
{
  "id": "deepseek-flash",
  "name": "DeepSeek-Flash",
  "contextWindow": 1000000,
  "maxTokens": 384000,
  "reasoning": false,
  "input": ["text"],
  "cost": {
    "input": 0.5,
    "output": 2.0
  }
}
```

---

### imageGeneration

Standalone image-generation configuration for the `image_generation` tool. The tool is registered only when `enabled` is `true`. Omitted endpoint fields fall back to the selected provider, so a normal OpenAI provider configuration usually needs only `enabled` and `provider`.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `enabled` | bool | `false` | Register the `image_generation` tool |
| `provider` | string | `openai` | Provider used to fill omitted `apiType`, `baseUrl`, and `token` fields |
| `apiType` | string | `openai-images` | `openai-images` (Images API) or `openai-responses` (Responses native image generation) |
| `baseUrl` | string | provider `baseUrl`, then `https://api.openai.com/v1` | Image API endpoint |
| `token` | string | provider `apiKey` | Credential; supports `${ENV_VAR}` and opt-in `!command` resolution |
| `model` | string | `gpt-image-1` | Image model ID |

```json
{
  "imageGeneration": {
    "enabled": true,
    "provider": "openai",
    "model": "gpt-image-1"
  }
}
```

See [`image_generation`](tools.md#image_generation---image-generation) for the tool parameters.

---

### toolExecution

This is a local execution setting only. `sequential` limits MothX's local workers after a response arrives; it does not ask the model to emit one tool call at a time, so providers may still return multiple tool calls in a single response. A `parallel` batch reports each call's start in the model's declared order, and that ordering never blocks execution: calls still run concurrently, each waits for its own approvals and durable execution record, and only the completion order is unrestricted. The setting is shared by TUI, WebUI, Serve, channels, ACP, and sub-agents built through the common runtime. It does not control concurrency inside provider-hosted tools such as OpenAI Responses `web_search`; those calls remain under the provider's own orchestration and quota rules.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `mode` | string | `"parallel"` | `"parallel"` uses bounded local workers; `"sequential"` executes returned calls one at a time locally (provider-side parallel output is unaffected) |
| `maxConcurrency` | int | `10` | Maximum local tool calls in flight for one Agent/tool-call batch; `1` is serial; omitted or non-positive values use `10` |

Example:

```json
{
  "toolExecution": {
    "mode": "parallel",
    "maxConcurrency": 10
  }
}
```

The WebUI exposes these fields in Settings > Tools, and the TUI exposes them under `/settings` > Behavior. The TUI editor writes the global settings file; project-level overrides remain supported through `.mothx/settings.json`. Existing sessions use the setting when a new Agent is built; an already running turn keeps its resolved limit.

### defaultProvider

Default provider name. Must match a key in `providers`.

```json
{ "defaultProvider": "deepseek-openai" }
```

### defaultModel

Default model ID. Must match an `id` in the chosen provider's `models` list.

```json
{ "defaultModel": "deepseek-flash" }
```

### defaultMode

New sessions default to `agent`. Existing `yolo` settings and saved session modes are preserved. Serve/API uses the top-level `mode` in `serve.json`, which also defaults to `agent`. Sessions bound to WeChat or Feishu still use `yolo`.

| Value | Description |
|-------|-------------|
| `agent` | Bash uses the standard sandbox by default. Routine commands run automatically. Bash is blocked if the sandbox is unavailable |
| `yolo` | Runs ordinary operations automatically with the sandbox off by default |
| `os` | Exposes only Bash with Yolo approval rules and the sandbox off by default |

All three modes honor explicit sandbox restrictions, command blacklists, and source-specific hard guards. Legacy `plan` sessions remain read-only.

`/plan inspect changes` starts read-only planning and keeps your execution mode. Follow-up messages and `/plan continue` remain read-only, including after reopening the session. OS plans using existing context only. Choose **Execute plan** in Web or Native, or send `/plan execute <version>` from the latest response as a separate message. Execution uses the current permissions. Stale and duplicate confirmations cannot start implementation. A change in mode or sandbox policy requires fresh confirmation. `/plan end` exits without executing the plan.

`router` was a beta session mode that bound external ACP workers per session;
the mode has been removed. A legacy `defaultMode` of `router` is normalized to
`plan` rather than failing: `plan` is the read-only projection of that intent,
so the fallback never widens the tool surface to full access.

```json
{ "defaultMode": "agent" }
```

### defaultThinkingLevel

Default thinking level for reasoning models:

| Value | Description |
|-------|-------------|
| `off` | Disable thinking |
| `minimal` | Minimal thinking |
| `low` | Low level |
| `medium` | Medium level (default) |
| `high` | High level |
| `xhigh` | Highest level |
| `max` | Maximum level where the provider/model supports it (for example DeepSeek V4.1 `reasoning_effort`) |

```json
{ "defaultThinkingLevel": "medium" }
```

### enablePlanTool

Whether to register the built-in `plan` tool that allows the agent to create and track structured task plans.

```json
{ "enablePlanTool": true }
```

Set to `false` to disable it (e.g., if you prefer the agent not to use structured plans).

### enableArtifact / enableACPArtifact

Artifact publishing is opt-in and independently configured for terminal and ACP/Native sessions. Enabling one does not enable the other.

```json
{
  "enableArtifact": false,
  "enableACPArtifact": false
}
```

### maxContextTokens

Override the maximum context token count. When set to `0` (default), the value is derived from the model's `contextWindow`.

```json
{ "maxContextTokens": 200000 }
```

### contextFiles

Context file loading settings.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `enabled` | bool | `true` | Whether to automatically load context files |
| `extraFiles` | []string | `[]` | Additional context file paths to load |

```json
{
  "contextFiles": {
    "enabled": true,
    "extraFiles": [
      "/path/to/extra-context.md",
      "~/.mothx/global-context.md"
    ]
  }
}
```

#### Auto-loaded Context Files

MothX automatically searches for and loads the following files:

1. **Global files** (in the global config directory):
   - `AGENTS.md`
   - `CLAUDE.md`

2. **Project files** (searched upward from current directory):
   - `AGENTS.md`
   - `CLAUDE.md`
   - `.mothx/AGENTS.md`
   - `.mothx/CLAUDE.md`
   - `.vibe/AGENTS.md` (legacy compatibility)
   - `.vibe/CLAUDE.md` (legacy compatibility)

---

### skillsDir

Path to the global skills directory. Supports `~` expansion.

| Platform | Default |
|----------|---------|
| Linux/macOS | `~/.mothx/skills` |
| Windows | `%APPDATA%\mothx\skills` |

```json
{ "skillsDir": "~/.mothx/skills" }
```

Skills are loaded from:
- **Global skills**: `<skillsDir>/<name>/SKILL.md`
- **Project skills**: `.skills/<name>/SKILL.md` (override global)

### skills

Disable specific skills by name without deleting their directories. Disabled skills are not loaded into the system prompt and cannot be activated for the session.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `disabled` | string array | `[]` | Skill names to exclude |

```json
{
  "skills": {
    "disabled": ["legacy-release-checklist"]
  }
}
```

See [Skills System](skills.md) for directory precedence and activation commands.

### skillHub

Online skill marketplace settings used by `/skillhub` and the Native/WebUI skill browser. Built-in market definitions are used when `markets` is omitted.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `defaultMarket` | string | `"yuandun"` | Market selected when opening the marketplace; falls back to the first enabled market |
| `defaultInstallScope` | string | `"project"` | Default install target: `project` or `global` |
| `officialHandles` | string array | built-in official handle | Marketplace handles treated as official publishers |
| `markets` | object array | built-in markets | Custom market definitions: `{ id, name, siteURL, apiURL, enabled, apiToken }`; 源盾 (`id: "yuandun"`) defaults to `https://yuandun.gitee.com` |

```json
{
  "skillHub": {
    "defaultMarket": "yuandun",
    "defaultInstallScope": "project",
    "markets": [
      { "id": "yuandun", "name": "源盾", "enabled": true, "apiURL": "https://yuandun.gitee.com" },
      { "id": "skillhub.cn", "name": "SkillHub.cn", "enabled": true },
      { "id": "clawhub.ai", "name": "ClawHub.ai", "enabled": true }
    ]
  }
}
```

See [Online Skill Marketplace](skillhub.md) for commands and market behavior.

---

### compaction

Each summary request runs in a separate transient agent with only the selected material and compression instructions. It inherits no parent system prompt, session metadata, or tools. When the material fits, the agent has up to 10 turns and only `submit_checkpoint({"summary":"..."})` is available.

If the request exceeds the estimated window or the provider rejects its size, the agent gets an overview and two read-only tools, `context_read` and `context_search`. They access only the selected history in memory. The agent can keep bounded notes between pages. The reading limit scales from 10 to 100 turns. Only submission is available on the last turn. If reading exceeds its budget, MothX can split the history at safe boundaries and carry the summary forward. Transport retries do not count toward the limit. Only a successful submission can replace history with a summary.

Before each request, MothX counts the frozen system prompt, tool definitions, session information and messages to replay. At 65% of the window it summarizes eligible history. Output reservation or the tool result guard can trigger compaction earlier. Automatic compaction preserves the current user message and recent complete tool exchanges. It skips summarization when there is no safe cut. Explicit forced compaction can still create a summary-only checkpoint.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `enabled` | bool | `true` | Enable automatic context compaction |
| `reserveTokens` | int | `16384` | Compatibility setting also used to cap compaction summary output |
| `threshold` | number | `0.65` | Trigger ratio, greater than 0 and at most 1 |
| `targetRatio` | number | `0.35` | Planning target above 0 and below the trigger. Protected messages and tool exchanges can exceed it |
| `keepRecentTokens` | int | `0` | Positive values set a recent history budget. Zero uses 20% of the window bounded to 4096–65536 tokens, then adjusted for the target and fixed costs |
| `tokenizer` | string | `"auto"` | Compatibility field. Text uses the embedded DeepSeek V3 tokenizer and media estimates depend on the model |
| `tokenizerModel` | string | `""` | Optional model hint for future model-specific token estimators |
| `template` | string | `"auto"` | Selects a focus from recent requests and tool results. Overrides include `default`, `code`, `conversation`, `review`, `debug`, `architecture`, `task`, `team` and `research` |

```json
{
  "compaction": {
    "enabled": true,
    "reserveTokens": 16384,
    "threshold": 0.65,
    "targetRatio": 0.35,
    "keepRecentTokens": 0,
    "template": "auto"
  }
}
```

#### Compression Templates

- **`default`**: General structured checkpoint with goal, progress, decisions, next steps, and critical context.
- **`code`**: Coding-oriented checkpoint that emphasizes file paths, code changes, verification, and technical decisions.
- **`conversation`**: Concise discussion checkpoint for non-code conversations.

---

### sandbox

Shell commands and worktree startup commands use the `mothx-runner` SDK on Linux, macOS and Windows. Run `mothx doctor` to probe the backend.

- Linux requires working `bwrap` on `PATH`. Landlock alone cannot enforce path masks.
- macOS uses Seatbelt through `sandbox-exec`.
- Windows uses `windows-token` with a restricted token and Job Object. Keep the matching `mothx-runner.exe` beside `mothx.exe` or on `PATH`. The backend limits writes and applies ACLs to specific paths. It does not restrict general reads.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `enabled` | bool | `false` | Enable sandboxed execution |
| `level` | string | `"none"` | Sandbox level: `"none"` or `"standard"`; a legacy `"strict"` is accepted read-only for compatibility |
| `bwrapPath` | string | `""` | Legacy field. Runner discovers `bwrap` on `PATH`. |
| `allowNetwork` | bool | — | Compatibility only. Omitted, `true` and `false` all preserve the execution host’s network. The sandbox never isolates it. |
| `allowedRead` | []string | *(platform-specific)* | Legacy input, not a read allowlist. Overlapping `deniedPaths` take precedence without blocking other paths. |
| `allowedWrite` | []string | `[]` | Additional paths writable inside the sandbox |
| `deniedPaths` | []string | *(platform-specific)* | Paths explicitly denied inside the sandbox |
| `passEnv` | []string | *(platform-specific)* | Additional environment variables on Linux. Windows and macOS inherit the environment. |
| `tmpSize` | string | `"100m"` | Legacy field. Validated but no size limit is enforced by runner. |

```json
{
  "sandbox": {
    "enabled": true,
    "level": "standard",
    "allowedWrite": ["/tmp/my-build"],
    "deniedPaths": ["/etc/shadow", "/etc/gshadow", "/root"],
    "passEnv": ["PATH", "HOME", "USER", "LANG", "TERM", "SHELL", "GOPATH"]
  }
}
```

#### Sandbox Levels

| Level | File System | Network | Use Case |
|-------|------------|---------|----------|
| `none` | Full access | Host network | No sandboxing (YOLO/OS mode default) |
| `standard` | Project read-write | Host network | Everyday development (Agent mode) |
| `strict` (legacy) | Project read-only | Host network | Read-only compatibility only; no longer offered as a new choice |

If a required sandbox backend is unavailable, the Runtime blocks Bash execution. Each command gets temporary storage. `allowedWrite` grants additional write access in both modes. Reads are allowed by default, including the home directory. `allowedRead` does not limit reads to the listed paths. The runner masks existing `deniedPaths` and MothX configuration data while keeping the active managed worktree and Windows BusyBox accessible. The sandbox does not isolate the network.

#### Platform Defaults for allowedRead

**Linux:**
```json
["/usr", "/lib", "/lib64", "/bin", "/sbin", "/etc/ld.so.cache", "/etc/ssl", "/etc/ca-certificates", "/dev/null", "/dev/urandom", "/dev/zero", "/proc/self", "/proc/meminfo", "/proc/cpuinfo"]
```

**macOS:**
```json
["/usr", "/lib", "/bin", "/sbin", "/System", "/Library"]
```

**Windows:**
```json
["C:\\Windows", "C:\\Program Files", "C:\\Program Files (x86)"]
```

#### Platform Defaults for deniedPaths

**Linux:**
```json
["/etc/shadow", "/etc/gshadow", "/root"]
```

OpenSSH needs to look up the current user by UID. After merging global and project settings, Linux automatically uses the new defaults above if `sandbox.deniedPaths` exactly matches `["/etc/shadow", "/etc/gshadow", "/etc/passwd", "/root"]` or that list with `"/home"` appended. No manual edit is needed and loading does not rewrite the file. The old format did not record the list's origin, so a manually entered identical list also counts as a legacy default. Other lists, including reordered entries, are treated as custom rules.

**macOS:**
```json
["/etc/shadow", "/etc/gshadow", "/etc/passwd", "/root"]
```

**Windows:**
```json
["C:\\Users\\<Username>\\Documents", "C:\\Users\\<Username>\\Desktop"]
```

#### Platform Defaults for passEnv

**All platforms:** `PATH`, `HOME`, `USER`, `LANG`, `LC_ALL`, `TERM`

**Linux additionally:** `SHELL`, `GOPATH`, `GOROOT`, `GOPROXY`, `GOMODCACHE`, `NODE_PATH`

**macOS additionally:** `SHELL`, `TMPDIR`

**Windows additionally:** `APPDATA`, `LOCALAPPDATA`, `COMPUTERNAME`, `USERPROFILE`, `SYSTEMROOT`

---

### sessionDir

Directory for SQLite session storage. Supports `~` expansion.

MothX stores all session metadata and entries in a single, unified `sessions.db` database file under `sessionDir` (using virtual handles for CLI/TUI, and creating physical handles as needed for Channels). See [Session Management](sessions.md) for the layout.

| Platform | Default |
|----------|---------|
| Linux/macOS | `~/.mothx/sessions` |
| Windows | `%APPDATA%\mothx\sessions` |

```json
{ "sessionDir": "~/.mothx/sessions" }
```

---

### shellPath

Sets the shell for external TUI status lines and the Serve terminal when `terminal.shell` is unset. It does not change the Agent Bash tool. When empty, the platform default applies:

| Platform | Default |
|----------|---------|
| Linux | `$SHELL` or `/bin/bash` |
| macOS | `$SHELL` or `/bin/zsh` |
| Windows | `powershell.exe` or `cmd.exe` |

```json
{ "shellPath": "/usr/bin/fish" }
```

### shellCommandPrefix

Prepended only to external TUI status line commands. It does not set up the environment for Agent commands.

```json
{ "shellCommandPrefix": "source ~/.venv/bin/activate && " }
```

When empty (default), commands are executed directly.

---

### theme

The `output_style` name passed to the external TUI status line. Defaults to `dark` and does not control Native or Web UI appearance.

```json
{ "theme": "dark" }
```

---

### retry

`retry` controls exponential backoff for model requests, not the total number of task recovery attempts. After partial output, the Agent decides whether it can safely continue and does not blindly replay emitted tool calls.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `enabled` | bool | `true` | Enable automatic retries on transient API errors |
| `maxRetries` | int | `5` | Maximum number of retry attempts |
| `baseDelayMs` | int | `3000` | Base delay in milliseconds (doubles on each retry) |

```json
{
  "retry": {
    "enabled": true,
    "maxRetries": 5,
    "baseDelayMs": 3000
  }
}
```

#### Retryable Errors

The following errors trigger automatic retries:

| Category | Examples |
|----------|----------|
| Rate limiting | HTTP 429 |
| Server errors | HTTP 502, 503, 504 |
| Network errors | connection refused, connection reset, DNS errors, HTTP/2 `INTERNAL_ERROR` stream resets |
| Timeouts | HTTP client timeout, TCP timeout |

The following are **not** retried:
- Context cancellation (user pressed Ctrl+C)
- HTTP 4xx client errors (except 429): 400, 401, 403, 404
- Stream read failures after visible output has already been emitted

#### Backoff Strategy

Each retry waits `baseDelayMs × 2^attempt` milliseconds, capped at 30 seconds:

| Attempt | Delay (base=2000ms) |
|---------|--------------------|
| 1st | 2s |
| 2nd | 4s |
| 3rd | 8s |

When a retry occurs, MothX displays a status message in the TUI:
```
Retrying (1/3): request timed out — waiting 2.0s...
Retrying (2/3): rate limited (HTTP 429) — waiting 4.0s...
```

#### Disabling Retries

```json
{
  "retry": {
    "enabled": false
  }
}
```

---

### approval

Agent mode approval configuration. Controls which Bash commands auto-execute and which require approval.

When the TUI is idle, open `/settings` → **Defaults** → **Agent AI approval review** and press Enter to toggle it. The setting is always visible and applies only in Agent mode. Use `/mode` to check the current session and `/mode agent` to switch it without changing the default. Web and Native show the switch whenever the server exposes the setting, regardless of the default mode. Serve's risk-based channel approvals control messaging channels separately.

**Advanced security** groups sandbox settings, write confirmation and Bash prefixes. The sandbox selector offers **Follow mode** (`auto` in Native) and **Standard**: Follow mode uses Standard for Agent and leaves the sandbox off by default for Yolo and OS; selecting Standard applies that sandbox requirement to all modes. The legacy **Strict** value is accepted read-only for compatibility and is not offered as a new choice; a legacy Strict configuration keeps its read-only intent and is never silently widened. Existing explicit settings remain in effect. To restore mode defaults, select **Follow mode** in the relevant application or Serve settings.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `bashWhitelist` | []string | `[]` | Additional command prefixes allowed in Agent mode. Trailing spaces matter |
| `bashBlacklist` | []string | `[]` | Command prefixes that **always** require approval |
| `confirmBeforeWrite` | bool | `false` | Ask before `write`, `edit`, and `insert` in Agent mode unless explicitly allowed |
| `aiAutoReview` | bool | `true` | An independent agent reviews requests in Agent mode by default, including when an older file omits this field or the entire `approval` section. Set it to `false` to review requests yourself |

#### Approval Flow

During a run, check the built-in TUI footer, the environment section of Native's task monitor or the Web UI chat composer's configuration panel for a read-only summary. It shows the run's mode, sandbox and default reviewer, plus the execution target, hosting and restrictions when available. A different mode selection is labeled for the next run. Clients do not infer permissions from current settings when older servers or runs lack a verifiable snapshot.

Routine operations within existing permissions run directly and never call the review model: commands such as `cd src && rg -n 'foo|bar' . | head`, `sed -n '1,120p' main.go` and `go test -run '^TestAPI$' -count=1 ./...` run without a dialog or AI review. The built-in sandbox allows reads of `.git`, so `git status` and `git diff` keep write protection in place and skip both human and AI review. Normal local `git add`/`git commit` is supported; when Git metadata is protected, the runtime requests one-time authorization (`git_access`) for that call only, covering the needed worktree scope, and restores the protection afterwards. Git inspections enter one-time approval only on backends that require extra access.

Each write grant is bound to an existing repository and its protected nested Git metadata. For linked worktrees, MothX also checks the identity and contents of the `.git`, `commondir` and `gitdir` files. Git writes in an external working directory require a repository root with its own `.git` directory. Bare repositories, unregistered separate Git directories, alternate object stores (`alternates` or `http-alternates`), `reftable` directories and symlinks at key metadata paths do not qualify. If a pre-launch check detects a replacement or cannot verify the layout, the command does not run. MothX never retries outside the sandbox.

On Linux, the local SDK keeps source files read-only during `git_access`. Only approved Git metadata directories get write access. New nested repositories do not inherit it. Operations that rewrite source files, such as switching branches, may fail. If MothX detects a change to critical metadata during execution, it stops that invocation and reports `git-scope-changed`. There is no rollback or automatic retry. Check `git status`, staged changes and commit history before requesting a new grant.

Any blacklisted or high-risk step, or a compound command whose scope is unclear, becomes an approval request. The independent reviewer decides by default. If you disable AI review, the request waits for you and the call is refused if no human channel is available. Submit operations that require lifting Git write protection separately. Ordinary Bash approval preserves sandbox restrictions. You can allow other simple commands through `allow.json` or `bashWhitelist`. `--print` fails when interactive approval is required.

AI review in Agent mode covers Bash, one-time Git metadata access, external paths and write confirmation when `confirmBeforeWrite` is enabled. Routine operations and hard blocks do not call the reviewer.

Risk and user authorization are assessed separately. Low and medium risk default to allow without requiring the user to name each command or external path. Explicit limits, malicious prompt injection, excessive grants and effects requiring explicit consent override that default. High risk requires narrow scope and at least substantive authorization. Critical risk is denied. For example, testing a sibling project can be routine; the same request does not authorize a push.

The reviewer may first check target metadata once, read-only. Review takes at most **90 seconds** and never extends an existing deadline. A grant applies once, inside the sandbox. If risk cannot be bounded, review fails or time runs out, that call does not run. There is no automatic fallback to manual approval. The executing agent receives a reason and corrective guidance and can continue other permitted work.

For a short follow-up such as “continue”, recent task context can clarify the goal but cannot renew a one-time grant. A correction or withdrawal during a run takes precedence. For example, if you requested only tests, review rejects the entire `npm test && npm publish` call. The executing agent can identify the publishing step and run `npm test` separately.

During AI review, press `F2` in the TUI or choose **Take over approval** in the Web UI or Native. Taking over stops only this review. It neither approves nor denies the operation: you still need to answer the original request by its original deadline. Native shows the button only when the ACP server advertises `approvalTakeover`. Web UI and ACP clients can also answer the pending request directly.

When AI decides, the approval record includes the review model, risk, authorization, restriction, verdict, reason code, scope, and input and output token counts. It omits the review prompt and the model’s explanation.

#### Example Configurations

**Allow additional Git commands**

Prefix rules cannot bypass manual review for commands such as `git push`, `npm publish`, `make test publish`, or `go test -exec=helper`. Quotes alone do not trigger approval. Command substitution and file redirection still require confirmation.
```json
{
  "approval": {
    "bashWhitelist": ["git log ", "git show "]
  }
}
```

**Custom blacklist:**
```json
{
  "approval": {
    "bashWhitelist": ["go ", "make ", "git "],
    "bashBlacklist": ["rm -rf", "sudo", "dd "]
  }
}
```

**Disable write confirmation (trust the agent):**
```json
{
  "approval": {
    "confirmBeforeWrite": false
  }
}
```

### worktree

Isolated git worktrees managed by the shared Runtime (`agentruntime.WorktreeManager`). Worktrees live under `<data-dir>/worktrees` by default and are registered in the sessions database, so TUI/CLI, ACP/Native, and sub-agents share the same registry.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `enabled` | bool | `true` | Allow creating new worktrees; `false` keeps `list`, `remove`, and `reset` available |
| `branchPrefix` | string | `"mothx"` | Branch name prefix for created worktrees |
| `startCommand` | string | `""` | Default command stored for a worktree and run after create/reset |
| `perChildSubagents` | bool | `false` | Run every sub-agent in its own isolated worktree |
| `esm` | bool | `false` | ESM worker/critic/audit roles share one worktree per objective |

```json
{
  "worktree": {
    "enabled": true,
    "branchPrefix": "mothx",
    "perChildSubagents": false
  }
}
```

Create, list, reset, and remove worktrees with [`mothx worktree`](cli-reference.md#worktree---isolated-git-worktrees), or the equivalent ACP/Native controls.

### maintenance

Runtime-owned background housekeeping. These are not user automation tasks: MothX schedules them through the shared cron lifecycle, and they stay out of the cron views in the Web UI and Native, the `/api/cron` management surface, and the `cron` tool.

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `reclaimAttachmentStorage` | bool | `true` | Reclaim attachment storage that no durable row references any more |
| `storageReconcileSchedule` | string | `@daily` | Cadence of that reconciliation (`@daily`, `@every 12h`, or a 5-field cron expression) |
| `reclaimSessionStorage` | bool | `true` | Run session-storage maintenance. It never deletes transcript messages |
| `sessionStorageSchedule` | string | `@daily` | Cadence of session-storage maintenance (`@daily`, `@every 12h`, or a 5-field cron expression) |
| `toolExecutionRetentionDays` | int | `0` | Keep completed/abandoned tool-execution idempotency records for this many days; `0` keeps them forever |
| `vacuumSessionStorage` | bool | `false` | Run `VACUUM` after pruning to release free pages |

```json
{
  "maintenance": {
    "reclaimAttachmentStorage": false,
    "toolExecutionRetentionDays": 90,
    "vacuumSessionStorage": true
  }
}
```

Reclamation removes only directories under the session directory's `artifacts/` store that (a) no `session_attachments` row references **and** (b) were last written before the attachment retention window plus a 24-hour grace period (8 days by default with the 7-day retention). It fails closed when the sessions database cannot be read, never follows symbolic links, and ignores anything not shaped like its own generated attachment identifiers, so unrelated data is never interpreted as reclaimable storage. That floor is also what keeps reclamation from destroying anything a restored `mothx pure` archive could still serve. See [`mothx pure`](cli-reference.md#pure---archive-the-sessions-database).

An invalid `storageReconcileSchedule` falls back to the default with a `[cron]` log line, and changing the cadence updates only the scheduled job's schedule - run counters and status are preserved. Turning reclamation off removes the scheduled job at the next scheduler start, and a stale job row that still fires is refused instead of deleting anything.

Session-storage maintenance preserves every transcript message forever: it never deletes `entries`, `sub_entries`, compaction entries, content overrides, or EventStore content. It may prune only `completed`/`abandoned` `tool_execution_records` older than `toolExecutionRetentionDays` (default `0` keeps every record); `running`, `interrupted`, and `retry_requested` records are always kept so an uncertain tool side effect stays fenced. Every pass runs `PRAGMA optimize` and backfills the derived session-content search index for up to 512 not-yet-indexed sessions (newest first); unreadable stores are skipped and retried on the next run. `vacuumSessionStorage` additionally rewrites the database file to release free pages; it is off by default because `VACUUM` holds the SQLite writer for the duration of the rewrite.

### Project-Level Allow Rules (`allow.json`)

In addition to the global `settings.json` approval configuration, MothX supports project-level allow rules in `allow.json` (`.mothx/allow.json`). These rules enable auto-approval of specific bash commands **per project** without modifying global settings.

| File | Scope | Priority |
|------|-------|----------|
| `.mothx/allow.json` | Current project | High |
| `~/.mothx/allow.json` | Global fallback | Low |

#### Fields

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `autoEdit` | bool | `true` | Auto-approve `write`/`edit` tools in agent mode. When no `allow.json` exists, defaults to `true`. A file with `"autoEdit": false` explicitly disables it. |
| `editPaths` | []string | `[]` | Glob patterns for paths whose `write`/`edit` auto-approve in agent mode. Supports `**` (cross-directory) and `*` (single segment). Project-level only. |
| `bashCommands` | []string | `[]` | Exact bash command strings that auto-approve in agent mode. Project-level only. |
| `bashPrefixes` | []string | `[]` | Bash command prefixes that auto-approve in agent mode. Trailing spaces are significant (e.g. `"go test "` matches `go test ./...`). Project-level only. |

#### Interaction with Settings

- **Blacklist overrides allow rules**: A command matching `bashBlacklist` in `settings.json` will always require approval, even if it matches a project-level `bashCommands` or `bashPrefixes` entry.
- **`autoEdit` inheritance**: Global `autoEdit` is inherited unless the project file explicitly sets it. Writing a project `allow.json` without `autoEdit` will **not** persist the inherited global value.

#### Example `.mothx/allow.json`

```json
{
  "autoEdit": true,
  "editPaths": ["docs/**", "*.md"],
  "bashCommands": ["make test", "make build"],
  "bashPrefixes": ["go test ", "go vet "]
}
```

#### Managing from the TUI

- The approval dialog offers **"Always Allow Exact Command"** and **"Always Allow Command Prefix"** options when a bash command is pending. Selecting one persists the rule to `.mothx/allow.json`.
- Use `/alloweditpath add <glob>` to manage `editPaths`.
- Use `/allowautoedit [on|off]` to toggle `autoEdit`.

---

## MCP Configuration

MCP servers are configured in standalone `mcp.json` files, not in `settings.json`.

MothX loads MCP configuration at startup from:

1. Global config: `~/.mothx/mcp.json` on Linux/macOS, or `%APPDATA%\mothx\mcp.json` on Windows
2. Project config: `.mothx/mcp.json`

Serve's Web UI provides an MCP editor in **Settings → MCP** for the global file, plus a project-level editor from the active session's chat toolbar. Saved MCP servers are applied to newly created sessions; existing sessions keep their registered tools until recreated.

Manage global or project MCP servers from the TUI:

```text
/mcpmgr project
/mcpmgr global
```

The panel supports adding, editing, deleting, enabling, disabling, and reloading
the scoped `mcp.json`. Press `a` to choose the transport first, then configure
name, endpoint/command, arguments, environment, headers, and enabled state one
field at a time. Enter or `e` edits the selected server, Space enables or
disables it, and `d` then `y` deletes it.
Saving reconnects the affected servers in place, so the current session picks
up the new MCP tool set without restarting the client. A run that is already in
flight keeps the tool set it froze at build time; the change applies to the
next run.

Example:

```json
{
  "mcpServers": [
    {
      "name": "local-tools",
      "type": "stdio",
      "command": "mcp-server",
      "args": ["--port", "8080"],
      "env": [
        {"name": "API_KEY", "value": "sk-..."}
      ]
    },
    {
      "name": "remote-tools",
      "type": "http",
      "url": "https://mcp.example.com",
      "headers": [
        {"name": "Authorization", "value": "Bearer token"}
      ]
    }
  ]
}
```

Supported transports:

- `stdio`: `command` may be an executable name resolved through `PATH`, or a direct path; put arguments in `args`
- `http`: MCP Streamable HTTP endpoint via `url` (the preferred remote transport)
- `sse`: legacy SSE stream via `url` plus `messageUrl`

MCP tools are registered after built-in tools and `skill_ref`, but before the agent is created. The agent freezes its system prompt and tool definitions for the session, so changes to `mcp.json` require restarting the client or creating a new Serve session.

Tool names use `mcp_<server_name>_<tool_name>`. If a name already exists, MothX appends a numeric suffix instead of replacing an existing tool. Starter-template placeholders such as `/absolute/path/to/mcp-server`, `example.com`, and `replace-me` are ignored during automatic startup loading.

---

## Authentication Configuration

MothX supports multiple ways to provide API keys, with flexible resolution logic.

### Moark browser sign-in

In WebUI or Native, open **Settings → Providers**, select `moark` and choose **Sign in with browser**. Switch to **All** if the list only shows configured providers. Open the authorization page on the computer running Serve. Native requires an ACP version with provider OAuth support.

Run `/auth` in the TUI, select `moark` from existing providers and choose **Sign in with browser**. Select **Show sign-in link** if the browser did not open. You can authorize on another computer with that link, then use **Paste local callback link** in the TUI to submit the final localhost callback URL; only the current login's loopback callback and state are accepted. The callback listens on `127.0.0.1:17872` for up to five minutes.

Select your personal space or an enabled organization. Choose a key created by MothX in that space or confirm creation of a 90-day key covering all resources. Model usage may incur charges in the selected space. If creation times out or is cancelled, MothX keeps a local pending record with the key name so you can restore that existing key, or dismiss the record after checking Moark. It never resends an unconfirmed creation automatically.

The global `providers.moark.credentialRef` points to a local plaintext key file under `credentials/` in the configuration directory. Sign in again to switch spaces. Disconnecting removes the local binding and its file. The remote key stays active until it expires or you revoke it in Moark. Manual setup supports `apiKey` and `MOARK_API_KEY`.

Set `OAUTH_DEBUG=1` to record OAuth step-by-step diagnostics in `oauth/oauth.log` under the MothX configuration directory. Each JSON line has a timestamp plus the method, URL, step, redacted request/response parameters and status. Tokens, API keys, authorization codes, state, PKCE verifiers and credential values are redacted.

### Key Resolution Order

When MothX needs the API key for a provider, it checks in this order:

1. **Provider `apiKey` field** in `settings.json` — if set, resolved using the rules below
2. **Derived environment variable** — provider name is converted to an env var: e.g., `deepseek-openai` → `DEEPSEEK_OPENAI_API_KEY`

### apiKey Field Formats

The `apiKey` field in a provider config supports three formats:

| Format | Example | Behavior |
|--------|---------|----------|
| `${VAR}` | `"${DEEPSEEK_API_KEY}"` | Reads the value of environment variable `VAR` |
| `!command` | `"!pass show deepseek-key"` | Executes a shell command and uses its stdout only when `VIBECODING_ALLOW_SHELL_CONFIG=1` |
| Plain string | `"sk-abc123..."` | Used as-is (⚠️ not recommended for shared configs) |

#### Environment Variable Reference

```json
{
  "providers": {
    "deepseek-openai": {
      "apiKey": "${DEEPSEEK_API_KEY}"
    }
  }
}
```

Then set the environment variable:

```bash
export DEEPSEEK_API_KEY=sk-...
```

#### Shell Command (Password Manager Integration)

Prefix with `!` to run a shell command. MothX uses `sh -c` on Linux/macOS and `powershell.exe` on Windows.

Shell command resolution is disabled by default. To enable it for trusted local configuration, set:

```bash
export VIBECODING_ALLOW_SHELL_CONFIG=1
```

```json
{
  "providers": {
    "anthropic": {
      "apiKey": "!pass show api/anthropic"
    },
    "openai": {
      "apiKey": "!security find-generic-password -s openai-api -w"
    }
  }
}
```

This is useful for integrating with password managers like `pass`, `1password-cli`, macOS Keychain, or any other secret store.

#### Derived Environment Variable Fallback

If no `apiKey` is configured for a provider, MothX derives an environment variable name from the provider name:

| Provider Name | Derived Env Var |
|---------------|-----------------|
| `deepseek-openai` | `DEEPSEEK_OPENAI_API_KEY` |
| `deepseek-anthropic` | `DEEPSEEK_ANTHROPIC_API_KEY` |
| `my-custom-provider` | `MY_CUSTOM_PROVIDER_API_KEY` |
| `anthropic` | `ANTHROPIC_API_KEY` |
| `openai` | `OPENAI_API_KEY` |

The rule: replace `-` with `_`, uppercase everything, append `_API_KEY`.

### Authentication Examples

**Option 1: Environment Variables (simplest)**

```bash
export DEEPSEEK_API_KEY=sk-...
```

With default config, MothX will look for `DEEPSEEK_OPENAI_API_KEY` for the `deepseek-openai` provider. But if the provider's `apiKey` is set to `${DEEPSEEK_API_KEY}`, it reads that env var instead.

**Option 2: Inline in Configuration File**

```json
{
  "providers": {
    "deepseek-openai": {
      "apiKey": "sk-..."
    }
  }
}
```

**Option 3: Password Manager**

```json
{
  "providers": {
    "deepseek-openai": {
      "apiKey": "!pass show deepseek"
    }
  }
}
```

---

## Invalid Settings Recovery

When a global or project-level `settings.json` cannot be parsed during startup, MothX attempts to rename it to a timestamped backup in the same directory, for example:

```text
settings.json.bak_20260715-143000
```

If that name already exists, MothX appends a numeric suffix such as `_1`. The warning printed to stderr includes the platform-native absolute backup path.

After a successful backup, an invalid global file is replaced by built-in defaults for the current run, while an invalid project file is ignored and the valid global settings remain active. The default global `settings.json` is recreated on the next startup. If the backup cannot be created—for example because the directory is read-only—configuration loading returns an error.

---

## Environment Variable Overrides

These environment variables override settings at runtime:

| Environment Variable | Overrides | Example |
|---------------------|-----------|---------|
| `MOTHX_DIR` | Global configuration directory | `export MOTHX_DIR=/custom/config` |
| `VIBECODING_PROVIDER` | `defaultProvider` | `export VIBECODING_PROVIDER=anthropic` |
| `VIBECODING_MODEL` | `defaultModel` | `export VIBECODING_MODEL=claude-sonnet-4-20250514` |
| `VIBECODING_MODE` | `defaultMode` | `export VIBECODING_MODE=yolo` |
| `VIBECODING_THINKING` | `defaultThinkingLevel` | `export VIBECODING_THINKING=high` |
| `VIBECODING_DEBUG` | Enable provider-level request/response debug output | `export VIBECODING_DEBUG=1` |
| `VIBECODING_PPROF_ADDR` | pprof listen address when `--debug` is set | `export VIBECODING_PPROF_ADDR=127.0.0.1:6061` |
| `MOTHX_SQLITE_SYNCHRONOUS` | Session-database SQLite durability: defaults to `NORMAL` (the WAL-recommended pairing, no per-commit fsync); set to `FULL` to restore per-commit fsync | `export MOTHX_SQLITE_SYNCHRONOUS=FULL` |
| `MOTHX_SQLITE_QUICK_CHECK` | Startup SQLite integrity check: by default the open waits up to 1 second for the verdict and then keeps the check running in the background; `sync` blocks until the verdict, `async` never waits, `off` skips the check. `mothx doctor` still performs an on-demand read-only check | `export MOTHX_SQLITE_QUICK_CHECK=off` |
| `VIBECODING_NO_UPDATE_CHECK` | Disable update check | `export VIBECODING_NO_UPDATE_CHECK=1` |
| `VIBECODING_NPM_REGISTRY` | Override npm registry for update checks | `export VIBECODING_NPM_REGISTRY=https://registry.npmjs.org` |

---

## Configuration Examples

### Minimal Configuration

Only need to set the default provider and model. Everything else uses sensible defaults.

```json
{
  "defaultProvider": "deepseek-openai",
  "defaultModel": "deepseek-flash"
}
```

### Multi-Provider Configuration

Switch between providers at runtime using `/provider` or `--provider`:

```json
{
  "providers": {
    "deepseek-anthropic": {
      "vendor": "deepseek",
      "baseUrl": "https://api.deepseek.com/anthropic",
      "apiKey": "${DEEPSEEK_API_KEY}",
      "api": "anthropic-messages"
    },
    "deepseek-openai": {
      "vendor": "deepseek",
      "baseUrl": "https://api.deepseek.com",
      "apiKey": "${DEEPSEEK_API_KEY}",
      "api": "openai-responses"
    },
    "anthropic": {
      "vendor": "anthropic",
      "baseUrl": "https://api.anthropic.com",
      "apiKey": "${ANTHROPIC_API_KEY}",
      "api": "anthropic-messages",
      "cacheControl": true,
      "models": [
        {
          "id": "claude-sonnet-4-20250514",
          "name": "Claude Sonnet 4",
          "contextWindow": 200000,
          "maxTokens": 8192,
          "cost": { "input": 3, "output": 15, "cacheRead": 0.3, "cacheWrite": 3.75 }
        }
      ]
    }
  },
  "defaultProvider": "deepseek-openai",
  "defaultModel": "deepseek-flash"
}
```

### Custom API Endpoint / HTTP Proxy / Headers

`baseUrl` points to an API endpoint or API gateway. `httpProxy` configures the network proxy used only by that provider's HTTP client. When `httpProxy` is empty, the provider keeps Go's default `HTTP_PROXY` / `HTTPS_PROXY` environment behavior. Set `forceHTTP11` to `true` when a proxy or gateway has unstable HTTP/2 streaming behavior.

Use `headers` to attach custom HTTP headers to every request for a provider. Header values support the same resolution rules as `apiKey`, including `${ENV_VAR}` and opt-in `!cmd` shell commands. Custom headers are applied after MothX's default provider headers, so they can also override defaults such as `Authorization`, `x-api-key`, or gateway-specific headers when needed.

```json
{
  "providers": {
    "my-proxy": {
      "baseUrl": "https://my-proxy.example.com/v1",
      "api": "openai-chat",
      "apiKey": "${MY_PROXY_API_KEY}",
      "httpProxy": "http://127.0.0.1:7890",
      "forceHTTP11": true,
      "headers": {
        "X-Gateway-Token": "${MY_GATEWAY_TOKEN}",
        "X-Request-Source": "mothx"
      },
      "models": [
        {
          "id": "gpt-4o",
          "name": "GPT-4o (via proxy)",
          "contextWindow": 128000,
          "maxTokens": 16384
        }
      ]
    }
  },
  "defaultProvider": "my-proxy",
  "defaultModel": "gpt-4o"
}
```

### Enable Sandbox with Custom Paths

```json
{
  "sandbox": {
    "enabled": true,
    "level": "standard",
    "allowedWrite": ["/tmp/my-build"],
    "passEnv": ["PATH", "HOME", "USER", "LANG", "TERM", "SHELL", "GOPATH", "GOROOT"]
  }
}
```

### Use the Code Compaction Template

```json
{
  "compaction": {
    "enabled": true,
    "reserveTokens": 16384,
    "keepRecentTokens": 20000,
    "tokenizer": "auto",
    "template": "code"
  }
}
```

### Project-Level Override

Place in `.mothx/settings.json` to override specific settings for a project:

```json
{
  "defaultMode": "yolo",
  "defaultThinkingLevel": "high",
  "shellCommandPrefix": "source .venv/bin/activate && ",
  "approval": {
    "bashWhitelist": ["python ", "pytest ", "pip ", "make "],
    "confirmBeforeWrite": false
  }
}
```

This merges with your global settings — only the fields you specify are overridden.
