# 配置详解

## 配置文件位置

MothX 使用两个配置文件:

| 文件 | 平台 | 范围 | 优先级 |
|------|------|------|--------|
| `~/.mothx/settings.json` | Linux/macOS | 全局 (所有项目) | 低 |
| `%APPDATA%\mothx\settings.json` | Windows | 全局 (所有项目) | 低 |
| `.mothx/settings.json` | 全部 | 项目级 | 高 |

> **提示:** 可以通过 `MOTHX_DIR` 覆盖全局配置目录。

> **Windows 用户：** `%APPDATA%` 实际展开为 `C:\Users\<用户名>\AppData\Roaming`，所以完整路径通常是 `C:\Users\<用户名>\AppData\Roaming\mothx\settings.json`。

项目级配置会覆盖全局配置。`providers` 先按 provider ID 合并，再按项目文件中显式出现的 provider 字段覆盖；若显式提供 `models`，该数组会替换继承的模型列表。

Serve 的 `/api/settings` 读取和保存全局设置。运行时仍会应用项目和环境变量覆盖。`/api/serve/config` 返回的认证 Token 是当前服务进程生成的脱敏引用。服务重启或 Token 被删除后，请重新加载配置再保存。

### 第一次使用

配置供应商连接，选好默认模型并保存，就可以新建会话。建议保留 `agent` 模式，沙盒选「跟随模式」。

- **Native**：打开设置，默认进入「Agent → 供应商」。可用选项取决于所连接的 ACP 服务。
- **WebUI**：打开「设置 → 供应商与模型」。服务状态和诊断仍在「概览」中。
- **TUI**：输入 `/settings`，第一项配置供应商，第二项「默认模型与模式」选择默认模型。按 `Esc` 返回上一级。

在 Native 的「应用」、WebUI 的「应用设置」或 TUI 的「默认模型与模式」中可调整模式与 AI 代审。关闭代审不会关闭沙盒。需要给额外目录授予写权限时，再打开「高级安全设置」调整 `allowedWrite`。服务端监听和通道连接见 [Serve 配置](serve.md#配置)。

### 旧目录

当前版本使用 `.mothx` 作为项目目录、`~/.mothx`（Windows 为 `%APPDATA%\mothx`）作为全局目录。旧版 `.vibe`、`.vibecoding` 目录既不会读取，也不会迁移；如需继续使用旧配置，请手动复制到对应的 `.mothx` 目录，并检查其中的路径与字段。


### `tuilang`（TUI 界面语言）

顶层 `tuilang` 支持 `"auto"`（默认）、`"zh"` 和 `"en"`。`zh`、`en` 强制使用对应语言；`auto` 在 TUI 启动时读取当前 UTC 偏移，恰好 UTC+08:00 使用中文，其他偏移使用英文。项目 `.mothx/settings.json` 中的值会覆盖全局设置。TUI 的 `/settings` 菜单支持切换语言、选择全局或项目保存范围，并在保存成功后立即生效；slash 命令语法始终保持英文。
## 配置结构

### 完整示例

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

## 所有配置字段

### 顶层字段速查表

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `providers` | object | *(见下文)* | 提供商配置 (以名称为 key) |
| `defaultProvider` | string | `"deepseek-openai"` | 默认使用的提供商 |
| `defaultModel` | string | `"deepseek-flash"` | 默认使用的模型 ID |
| `defaultMode` | string | `"agent"` | 可选 `agent`、`yolo` 或 `os`。使用 `/plan` 开始只读规划 |
| `defaultThinkingLevel` | string | `"medium"` | 默认思考级别 |
| `toolExecution` | object | *(见下文)* | 本地 function/custom tool 执行模式与每批并发上限 |
| `statusLine` | object | *(见下文)* | 仅 TUI 生效的外部状态行命令设置 |
| `enablePlanTool` | bool | `true` | 是否注册内置 `plan` 工具 |
| `enableArtifact` | bool | `false` | 是否允许 TUI/CLI 会话发布生成制品 |
| `enableACPArtifact` | bool | `false` | 是否允许 Native/ACP 会话发布生成制品 |
| `imageGeneration` | object | *(默认关闭)* | 独立图像生成工具设置 |
| `maxContextTokens` | int | `0` (自动) | 覆盖最大上下文 token 数 |
| `contextFiles` | object | *(见下文)* | 上下文文件加载设置 |
| `skillsDir` | string | `"~/.mothx/skills"` | 全局技能目录路径 |
| `skills` | object | *(空)* | 技能加载覆盖（目前为禁用列表） |
| `skillHub` | object | 内置默认值 | 在线技能市场设置 |
| `compaction` | object | *(见下文)* | 上下文压缩设置 |
| `sandbox` | object | *(见下文)* | 沙箱执行设置 |
| `sessionDir` | string | `"~/.mothx/sessions"` | SQLite 会话存储目录 |
| `shellPath` | string | `""` (自动) | TUI 状态行和 Serve 交互终端的默认 Shell |
| `shellCommandPrefix` | string | `""` | 仅用于 TUI 外部状态行命令 |
| `theme` | string | `"dark"` | TUI 传给外部状态行的样式名 |
| `tuilang` | string | `"auto"` | TUI 语言: `"auto"`、`"zh"` 或 `"en"` |
| `retry` | object | *(见下文)* | API 调用重试设置 |
| `approval` | object | *(见下文)* | Bash 命令审批设置 |
| `worktree` | object | *(见下文)* | 隔离 git worktree 设置 |
| `maintenance` | object | *(见下文)* | Runtime 自有后台维护（附件回收与会话存储维护） |
| `webSearch` | object | *(见下文)* | DeepSeek 网页搜索/抓取工具设置 |
| `updateCheck` | bool | `true` | 启用 npm 版本更新检测通知 |
| `taskNotifications` | bool | `true` | 任务完成、失败或未完成时发送系统提醒（TUI 优先系统通知工具并回退终端提醒、Native 系统通知、WebUI 浏览器通知） |

---

## 配置项详解

### statusLine

TUI 专用状态行命令配置。启用后，MothX 会在交互式 TUI 中把当前状态 JSON 通过 stdin 传给外部命令，并用该命令的 stdout 替换输入框下方的默认 footer。

未启用、未配置、首次执行中、超时、失败或输出为空时，TUI 会继续显示当前默认 footer。

其他模式不会读取或执行这个配置，包括 Serve、Channels、ACP、print mode。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `enabled` | bool | `false` | 是否启用外部状态行 |
| `type` | string | `"command"` | 当前只支持 `"command"` |
| `command` | string | `""` | 要执行的状态行命令，例如 `ccstatusline` |
| `padding` | int | `0` | 在状态行输出后追加的空行数 |
| `refreshInterval` | int | `0` | 可选周期刷新秒数；`0` 表示仅事件触发 |
| `timeoutMs` | int | `800` | 单次命令超时时间（毫秒） |
| `fallback` | string | `"builtin"` | 兼容旧配置；命令失败时使用内置状态行 |

最小示例：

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

说明：

- 当前实现只支持 `stdin snapshot` 模式。
- 不输出 `transcript_path`。
- 不生成任何给 `ccstatusline` 读取的 transcript JSONL 文件。
- 因此依赖 transcript 历史扫描的 `ccstatusline` widgets 可能为空或精度受限。

### providers

多提供商配置。每个提供商是一个以用户自定义名称为 key 的对象:

| 字段 | 类型 | 必填 | 默认值 | 描述 |
|------|------|------|--------|------|
| `baseUrl` | string | ✓ | — | API 基础 URL |
| `vendor` | string | — | 自动检测 | 可选厂商适配器名称 (见下文) |
| `apiKey` | string | — | `""` | API 密钥 (见[认证配置](#认证配置)) |
| `api` | string | — | 自动检测 | API 协议: `"openai-chat"`、`"openai-responses"`、`"anthropic-messages"`、`"google-gemini"` 或 `"google-vertex"` |
| `httpProxy` | string | — | `""` | 可选的 provider 级 HTTP 代理 URL，例如 `"http://127.0.0.1:7890"` |
| `forceHTTP11` | bool | — | `false` | 为该 provider 强制使用 HTTP/1.1，即禁用 provider HTTP client 的 HTTP/2 |
| `headers` | object | — | `{}` | 可选自定义 HTTP 请求头，会附加到每次 provider 请求；值支持与 `apiKey` 相同的 `${ENV}` 和 `!cmd` 解析 |
| `thinkingFormat` | string | — | 自动检测 | 思考参数格式 (见下文) |
| `cacheControl` | bool | — | `false` | 启用 Anthropic 提示缓存；使用 Claude 模型时设为 `true` |
| `stopSequences` | array | — | `[]` | 可选的停止序列（Anthropic Messages 最多 16 条，单条 512 字节） |
| `userId` | string | — | `""` | 可选元数据用户标识，作为 Anthropic `metadata.user_id` 发送 |
| `safetyCheck` | string | — | `""` | 可选内容安全审核级别；DeepSeek 支持 `"high"`（`""` 或 `"low"` 表示关闭） |
| `models` | array | — | `[]` | 可用模型列表 |

#### vendor 字段

`vendor` 字段用于选择厂商适配器，不改变现有 provider 配置 schema。该字段可选；未设置时，MothX 会先根据 `baseUrl` 自动识别厂商，再根据 `api` 回退到通用协议 provider。

选择顺序：

1. 显式 `vendor`
2. `baseUrl` 自动识别
3. 通用 fallback：`openai-chat`、`openai-responses`、`anthropic-messages`、`google-gemini` 或 `google-vertex`

内置厂商适配器包括 `openai`、`anthropic`、`claude`、`deepseek`、`agnes`、`google-gemini`、`google-vertex`、`xiaomi`、`xiaomi-token-plan-ams`、`xiaomi-token-plan-cn`、`xiaomi-token-plan-sgp`、`volcengine`、`kimi`、`minimax`、`qianfan`、`bailian`、`moark`、`openrouter`、`together`、`groq`、`fireworks`、`mistral`、`github-copilot`、`cloudflare-ai-gateway`、`cloudflare-workers-ai`、`sensenova` 和 `amazon-bedrock`。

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

#### 火山引擎 / 豆包示例

内置 `volcengine` provider 使用方舟 OpenAI 兼容端点，并支持豆包 Seed 系列模型。也可以通过 `ark.cn-beijing.volces.com` 自动识别。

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

#### 商汤日日新（SenseNova）示例

内置 `sensenova` provider 使用 SenseNova Token Plan 端点与 OpenAI 兼容的 `openai-chat` 协议。它内置 `sensenova-6.8-flash` 与 `sensenova-6.8-flash-lite` 两个模型，均为 1,000,000 tokens 上下文窗口、131,072 tokens 最大输出，支持推理以及 `text`/`image` 输入。也可以通过 `token.sensenova.cn` 自动识别该厂商。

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

#### 指向自建或网关端点

任何实现 OpenAI **Responses** API 的端点都可以作为 provider 使用：把 `api` 设为 `"openai-responses"`，并让 `baseUrl` 指向它。这是把网关、企业代理或自研转换层放到模型前方的受支持方式：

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

网关配置注意事项：

- `apiKey` 是**网关**要求的凭据。MothX 支持明文字符串、`${ENV_VAR}` 与 `!command`（需 `VIBECODING_ALLOW_SHELL_CONFIG=1`），因此从磁盘或密钥管理器读取 token 的网关与直连 provider 用法一致。
- 需要显式声明 `models`。即使网关没有实现 `/v1/models`，MothX 会以你配置的模型列表为准。
- 当网关只实现 Chat Completions 时，把 `api` 改为 `"openai-chat"`；此时推理模型需要上游能识别的 `thinkingFormat`。
- 开始长任务前，先用 `mothx doctor` 或 `mothx speedtest` 验证网关。

#### 使用 OpenAI Codex 模型

内置 `openai` provider 已按 Codex 模型系列配置好：使用 Responses API（`"openai-responses"`），指向 `https://api.openai.com/v1`，并发送其端点所期望的 Codex CLI User-Agent。Codex 模型（`gpt-5-codex`、`gpt-5.1-codex`、`gpt-5.2-codex`、`gpt-5.3-codex` 等）本来就在内置模型列表里，因此除了 API key 之外无需修改任何配置：

```bash
export OPENAI_API_KEY=sk-...
mothx --provider openai --model gpt-5.3-codex
```

**这里使用的是按 token 计费的 OpenAI API**，不由 ChatGPT Plus/Pro 订阅覆盖。ChatGPT 订阅为何不能直接接到 MothX，见 FAQ 条目「能否在 MothX 里使用我的 ChatGPT/Codex 订阅？」。

### webSearch

本地网页搜索后端设置。默认关闭。启用后，MothX 会为没有原生托管搜索的聊天 provider 注册本地 `web_search` 工具；DeepSeek 后端还会注册 `web_fetch`。OpenAI Responses 的 provider 原生托管搜索仍然自动可用；Anthropic Messages 在 `webSearch` 启用时使用其 provider 原生托管搜索。两者都优先于本地 `web_search` 函数。

| 字段 | 类型 | 必填 | 默认值 | 描述 |
|------|------|------|--------|------|
| `enabled` | bool | — | `false` | 启用本地 `web_search`（DeepSeek 后端同时启用 `web_fetch`） |
| `backend` | string | — | `deepseek` | `deepseek` 或 `yuanbao`（腾讯元宝 SearchPro） |
| `provider` | string | — | `deepseek-openai` | DeepSeek 凭证回退 provider；元宝后端忽略该字段 |
| `baseUrl` | string | — | 后端默认值 | DeepSeek：`https://api.deepseek.com`（追加 `/v1/tools/search`、`/v1/tools/fetch`）。元宝：`https://api.wsa.cloud.tencent.com`（`/SearchPro`） |
| `token` | string | — | 后端默认值 | DeepSeek：provider 的 `apiKey` 或 `${DEEPSEEK_API_KEY}`。元宝：`${TENCENTCLOUD_WSA_APIKEY}`。显式值优先 |

DeepSeek 示例：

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

腾讯元宝示例：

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

两个后端均使用 Bearer 鉴权且为只读请求，可在 plan 模式使用。`deepseek` 后端中，`web_search` 支持 query 及可选的 `count`（1–50）、`ori_question`、`localization`、`need_content`；`web_fetch` 接受一个 HTTP/HTTPS URL 并以 Markdown 返回网页内容。`yuanbao` 后端中，`web_search` 向 `/SearchPro` 发送 `{"Query": ...}`，并把返回的 `Pages` 归一化为标题、URL、站点、时间、分数与正文摘要；元宝 API 目前只提供搜索，因此不注册 `web_fetch`。

#### api 字段

`api` 字段指定的是**协议格式**，而非服务商。你可以将任意提供商指向任意兼容的端点：

- `openai-chat`: OpenAI Chat Completions API 格式
- `openai-responses`: OpenAI Responses API 格式 (`POST /v1/responses`)
- `anthropic-messages`: Anthropic Messages API 格式
- `google-gemini`: 原生 Gemini API `streamGenerateContent` 格式
- `google-vertex`: 原生 Vertex AI Gemini `streamGenerateContent` 格式

例如，DeepSeek 在不同端点提供两种格式，你也可以用这些格式去连接真正的 OpenAI 或 Anthropic 服务。

如果未指定，会根据 `baseUrl` 自动检测：
- 包含 `generativelanguage.googleapis.com` → `google-gemini`
- 包含 `aiplatform.googleapis.com` → `google-vertex`
- 包含 "anthropic" → `anthropic-messages`
- 其他 → `openai-chat`

#### responses 字段

当 `api` 为 `"openai-responses"` 时，使用 `responses` 配置高级行为。所有字段均为可选；模型兼容标志会在请求发送到上游前拒绝不受支持的字段。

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

| 字段 | 值 / 类型 | 描述 |
|------|-----------|------|
| `stateMode` | `replay`、`previous_response_id`、`conversation` | 会话状态策略。`replay` 使用本地历史回放；`previous_response_id` 延续 provider response lineage；`conversation` 需要同时设置 `conversation`。 |
| `store` | bool | 在支持时请求上游存储 response。 |
| `conversation` | string | Provider conversation ID；使用 `stateMode: "conversation"` 时必填。 |
| `truncation` | `auto`、`disabled` | 上游 Responses 截断行为。 |
| `background` | bool | 在 Serve 中将支持的 Responses 请求作为可持久恢复的远程后台任务运行。MothX 会轮询任务、在重启后恢复可恢复任务，并处理本地工具。 |
| `reasoningSummary` | `auto`、`concise`、`detailed`、`none`、`off` | 在支持时请求 reasoning summary。 |
| `reasoningContext` | `auto`、`current_turn`、`all_turns` | 控制轮次间传递的 reasoning context。 |
| `reasoningMode` | `standard`、`pro` | Provider 特定的 reasoning mode。 |
| `promptCacheEnabled` | bool | Responses provider 默认启用；设置为 `false` 可禁用 prompt cache 字段。 |
| `promptCacheKey`、`promptCacheRetention`、`promptCacheMode`、`promptCacheTTL` | string | Prompt cache 的 key，以及 provider 特定的 retention/mode/TTL 控制。 |
| `safetyIdentifier` | string | Provider safety identifier。 |
| `metadata` | object | 非敏感 provider metadata（最多 16 项）。 |
| `include` | string 数组 | 要附加返回的受支持 Response item 字段。 |
| `serviceTier` | string | Provider service tier。 |
| `structuredOutput` | object | JSON Schema 结构化输出：`name`、`description`、`strict` 和 `schema`。 |
| `toolControl` | object | 工具选择和执行控制：`choice`、`parallel`、`maxCalls`。 |
| `hostedTools` | object | Provider 托管工具选项：`webSearch`、`fileSearch`、`codeInterpreter`、`imageGeneration` 和 `remoteMCP`。 |

`background` 仅可通过 `mothx serve` 使用；普通 CLI/TUI/ACP 请求仍使用流式 agent loop。启用后台运行的 provider 必须同时支持所选模型和 Responses 功能。

`toolControl.choice` 决定发送给 OpenAI Responses provider 的 `tool_choice`：`auto`、`none`、`required`，或填写工具名以强制调用该工具。WebUI 在“设置 > Providers”中提供 Tool Choice、并行工具调用和最大工具调用数三个字段，TUI 在 `/settings` > provider > B. 协议 > Responses 中提供同名字段。TUI 编辑器写入全局 settings 文件；项目级覆盖仍可通过 `.mothx/settings.json` 配置。

Google 原生 provider 可以直接配置：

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

对 `google-vertex`，`${GOOGLE_CLOUD_API_KEY}` 会走 Vertex AI API key 路径，不需要 `gcloud`，URL 里也不需要 project/location。OAuth access token 仍然支持：使用 `https://aiplatform.googleapis.com/v1/projects/YOUR_PROJECT/locations/global/publishers/google/models` 这样的 project-scoped URL，并把 token 配成 `!gcloud auth print-access-token`。使用 `!command` 值前需要设置 `VIBECODING_ALLOW_SHELL_CONFIG=1`。

#### thinkingFormat 字段

指定思考/推理参数如何发送到 API：

| 值 | 行为 |
|----|------|
| `""` (空) | 根据 URL 自动检测 |
| `"openai"` | 使用 OpenAI `reasoning_effort` 格式 |
| `"anthropic"` | 使用 Anthropic `thinking` 带 `budget_tokens` |
| `"deepseek"` | 使用 DeepSeek `thinking: {type: "enabled"}` + `reasoning_effort`（OpenAI）或 `output_config.effort`（Anthropic）；显式关闭时发送 `thinking: {type: "disabled"}` |
| `"xiaomi"` | 旧的 thinking-only 格式: `thinking: {type: "enabled"}` |
| `"thinking-only"` | 只发送思考开关，不发送强度字段；用于让不兼容的 DeepSeek V4.1 部署退出 `reasoning_effort`；显式关闭会发送 `thinking: {type: "disabled"}` |
| `"deepseek-v4.1"` | DeepSeek V4.1 `reasoning_effort`: `none`（不思考）、`minimal`、`low`、`medium`、`high`、`xhigh`、`max` |
| `"kimi"` | Kimi `reasoning_effort`：`low`、`high`、`max` |
| `"qwen"` | Qwen 混合思考：`enable_thinking` 与 `thinking_budget` |
| `"zai"` | GLM/Z.ai 思考开关，以及映射为 `low`/`high`/`max` 的 `reasoning_effort` |
| `"doubao-seed"` | 豆包 Seed 2.1 / Evolving `reasoning_effort`: `minimal`（不思考）、`low`、`medium`、`high`（默认） |

未设置时自动检测：
- URL 包含 `deepseek` → `"deepseek"`
- URL 包含 `xiaomimimo` → `"xiaomi"`
- 模型 ID 匹配 `doubao-seed-2.1*` 或 `doubao-seed-evolving` → `"doubao-seed"`
- 模型 ID 包含 `deepseek-v4.1` 或 `deepseek-v4-1` → `"deepseek-v4.1"`
- 模型 ID 包含 `qwen3.5`、`qwen3.6`、`qwen3.7` 或 `qwen3.8` → `"qwen"`
- 模型 ID 包含 `glm` → `"zai"`

显式的 provider `thinkingFormat`（或模型的 `compat.thinkingFormat`）始终优先于上述自动检测。仅接受旧思考开关的部署可将 `thinkingFormat` 设为 `thinking-only`，退回不使用 `reasoning_effort`。

DeepSeek 的 effort 取值遵循官方映射：`minimal`/`low` → `low`，`medium`/`high`/`xhigh` → `high`，`max` → `max`。显式关闭思考时，Chat Completions 与 Anthropic Messages 发送 `thinking: {type: "disabled"}`，DeepSeek V4.1 与 Responses API 发送 `reasoning_effort: "none"`。

Qwen 混合思考模型在显式关闭时发送 `enable_thinking: false`。GLM 模型的 effort 映射为 `low`/`high`/`max`（`medium`/`high`/`xhigh` → `high`）；GLM-5.3 不支持关闭思考，因此显式关闭时保留厂商的常开默认值，而不发送会被拒绝的 `thinking.type: "disabled"`。

Chat Completions 请求携带 tools 时，回放的 assistant 消息会携带真实记录的 `reasoning_content`。要求该字段的端点始终会收到它，即使没有记录到 reasoning：官方 DeepSeek、Kimi/Moonshot，以及 MiMo（包括 B.AI、Moark、OpenRouter 等聚合商以 `mimo-*` 模型 ID 提供的 MiMo）。对不要求该字段的模型不会合成空占位。

MothX 也会在运行时学习该能力：当 OpenAI 兼容网关拒绝 `reasoning_effort` 时，会立即去掉该参数重试，在重试提示中说明原因，并把该模型的 `thinkingFormat` 记录为 `thinking-only`、`supportsReasoningEffort` 记录为 `false`，后续运行不再发送该参数。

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

#### cacheControl 字段

启用 Anthropic 风格的提示缓存 (Prompt Caching)。设为 `true` 时，MothX 会在请求中添加缓存控制头。**使用 Claude 模型接入 Anthropic API 时应启用此选项**，可降低费用和延迟。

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

#### models 数组

每个模型字段:

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `id` | string | — | 发送到 API 的模型 ID |
| `name` | string | — | 人类可读的显示名称 |
| `reasoning` | bool | `false` | 是否支持思考/推理 |
| `contextWindow` | int | `0` | 上下文窗口大小 (token) |
| `maxTokens` | int | `0` | 每次响应的最大输出 token。显式设为 `0` 可在 OpenAI/Google 风格端点上禁用输出 token 限制（请求中省略该字段）；Anthropic 端点强制要求 `max_tokens`，显式 `0` 会回退到默认值 16384 |
| `input` | []string | `[]` | 支持的输入模态: `"text"`, `"image"` |
| `cost` | object | `null` | 每百万 token 定价 |
| `compat` | object | `null` | 模型级兼容标志，用于处理 provider 差异 |

`cost` 对象:

| 字段 | 类型 | 描述 |
|------|------|------|
| `input` | float | 每百万输入 token 费用 |
| `output` | float | 每百万输出 token 费用 |
| `cacheRead` | float | 每百万缓存读取 token 费用 (Anthropic) |
| `cacheWrite` | float | 每百万缓存写入 token 费用 (Anthropic) |

`compat` 对象可选，仅在某个模型需要协议兼容调整时设置：

| 字段 | 类型 | 描述 |
|------|------|------|
| `thinkingFormat` | string | 覆盖模型 thinking 格式（`openai`、`deepseek`、`xiaomi`、`anthropic` 等） |
| `requiresReasoningContentOnAssistant` | bool | 回放 assistant 消息时发送空 `reasoning_content`（Kimi/MiMo 模型 ID 与 DeepSeek/MiMo/Moonshot 端点会自动推断） |
| `requiresReasoningContentOnAssistantMessages` | bool | 参考实现中的别名，与上一项等价 |
| `forceAdaptiveThinking` | bool | 强制使用 Anthropic adaptive thinking 格式 |
| `supportsReasoningEffort` | bool | 模型是否接受 `reasoning_effort` |
| `maxTokensField` | string | 使用 `max_tokens` 或 `max_completion_tokens` |
| `supportsDeveloperRole` | bool | 是否支持 developer role 消息 |
| `supportsStore` | bool | 是否支持 OpenAI `store` |
| `supportsStrictMode` | bool | 是否支持严格工具 schema |
| `supportsParallelToolCalls` | bool | 是否接受显式并行 tool call 控制；拒绝该控制的网关设置为 `false`。Anthropic Messages 此时会省略整个 `tool_choice` 对象，而不只是 `disable_parallel_tool_use` |
| `supportsToolChoice` | bool | 是否接受显式 tool-choice 控制；设为 `false` 时 Anthropic Messages 会省略 `tool_choice` |
| `supportsCacheControlOnTools` | bool | 是否支持在工具定义上使用 cache control |
| `supportsLongCacheRetention` | bool | 是否支持长 prompt cache retention |
| `sendSessionAffinityHeaders` | bool | 是否发送 session affinity headers |
| `supportsEagerToolInputStreaming` | bool | 是否支持 Anthropic eager tool input streaming |

`supportsToolChoice` 和 `supportsParallelToolCalls` 也可在 WebUI 的模型行以及 TUI 的 `/settings` > 模型 > Compatibility 中编辑；其余兼容标志仍需直接编辑配置文件。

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

用于 `image_generation` 工具的独立图像生成配置。只有 `enabled` 为 `true` 时才注册该工具。省略的端点字段会回退到所选 provider，因此通常只需配置 `enabled` 与 `provider`。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `enabled` | bool | `false` | 是否注册 `image_generation` 工具 |
| `provider` | string | `openai` | 用于填充省略的 `apiType`、`baseUrl` 与 `token` 的 provider |
| `apiType` | string | `openai-images` | `openai-images`（Images API）或 `openai-responses`（Responses 原生图像生成） |
| `baseUrl` | string | provider `baseUrl`，再回退 `https://api.openai.com/v1` | 图像 API 端点 |
| `token` | string | provider `apiKey` | 凭证；支持 `${ENV_VAR}` 与需显式开启的 `!command` 解析 |
| `model` | string | `gpt-image-1` | 图像模型 ID |

```json
{
  "imageGeneration": {
    "enabled": true,
    "provider": "openai",
    "model": "gpt-image-1"
  }
}
```

工具参数见 [`image_generation`](tools.md#image_generation---图像生成)。

---

### toolExecution

该设置只控制本地执行。`sequential` 只会限制响应到达后的 MothX 本地 worker，不会要求模型一次只生成一个 tool call；provider 仍可能在一次响应中返回多个 tool call。`parallel` 批次按模型声明的顺序上报每个调用的启动，该顺序不阻塞执行：调用之间仍然并发运行，各自独立等待审批与持久化执行记录，只有完成顺序不受限制。TUI、WebUI、Serve、channels、ACP 以及通过共享 Runtime 创建的子 Agent 都使用同一配置。它不控制 OpenAI Responses `web_search` 等 provider 托管工具内部的并发；托管工具仍由 provider 自己的编排和配额规则负责。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `mode` | string | `"parallel"` | `"parallel"` 使用有界本地 worker；`"sequential"` 在本地逐个执行已返回的调用（不影响 provider 侧并行出参） |
| `maxConcurrency` | int | `10` | 单个 Agent 的一批 tool call 同时执行上限；`1` 等价于串行；省略或非正数使用 `10` |

示例：

```json
{
  "toolExecution": {
    "mode": "parallel",
    "maxConcurrency": 10
  }
}
```

WebUI 在“设置 > Tools”中提供这两个字段，TUI 在 `/settings` > Behavior 中提供这两个字段。TUI 编辑器写入全局 settings 文件；项目级覆盖仍可通过 `.mothx/settings.json` 配置。已有运行不会中途改变上限；新建 Agent 时会读取最新配置。

### defaultProvider

默认使用的提供商名称。必须对应 `providers` 中的一个 key。

```json
{ "defaultProvider": "deepseek-openai" }
```

### defaultModel

默认使用的模型 ID。必须对应所选提供商 `models` 列表中的一个 `id`。

```json
{ "defaultModel": "deepseek-flash" }
```

### defaultMode

未指定模式时，新会话使用 `agent`。已有配置中的 `yolo` 和历史会话的模式保持不变。Serve/API 使用 `serve.json` 顶层的 `mode`，缺省也为 `agent`。微信和飞书绑定的会话仍使用 `yolo`。

| 值 | 描述 |
|----|------|
| `agent` | Bash 默认使用标准沙箱，常规命令直接执行。沙箱不可用时阻止 Bash |
| `yolo` | 默认关闭沙箱，普通操作自动执行 |
| `os` | 仅提供 Bash，默认关闭沙箱，沿用 Yolo 审批策略 |

三种模式均保留显式沙箱限制、黑名单和适用于当前来源的硬性保护。旧版 `plan` 会话保持只读。

`/plan 检查改动` 开始只读规划，保留原执行模式。直接提问或输入 `/plan continue` 继续讨论，恢复会话后仍保持只读。OS 只能使用已有上下文规划。在 Web 或 Native 点击「执行计划」，或将最新答复末尾的 `/plan execute <版本>` 作为单独消息发送，即可按当前权限提交实施请求。旧版本和重复请求无法启动实施。模式或沙盒等权限改变时需要重新确认。`/plan end` 只退出规划。

`router` 曾是为每个会话绑定外部 ACP worker 的 Beta 会话模式，现已移除。旧配置中
遗留的 `defaultMode: "router"` 会被当作 `plan` 处理而不会报错：`plan` 是该意图的
只读投影，因此这一回退绝不会把工具权限放大到完全访问。

```json
{ "defaultMode": "agent" }
```

### defaultThinkingLevel

默认思考级别:

| 值 | 描述 |
|----|------|
| `off` | 关闭思考 |
| `minimal` | 最小思考 |
| `low` | 低级别 |
| `medium` | 中等级别 (默认) |
| `high` | 高级别 |
| `xhigh` | 最高级别 |
| `max` | provider/模型支持的最高级别（例如 DeepSeek V4.1 的 `reasoning_effort`） |

```json
{ "defaultThinkingLevel": "medium" }
```

### enablePlanTool

是否注册内置 `plan` 工具，允许 agent 创建和跟踪结构化任务计划。

```json
{ "enablePlanTool": true }
```

设为 `false` 可禁用（例如不希望 agent 使用结构化计划）。

### enableArtifact / enableACPArtifact

制品发布默认关闭，并分别为终端与 ACP/Native 会话配置；启用其中一个不会启用另一个。

```json
{
  "enableArtifact": false,
  "enableACPArtifact": false
}
```

### maxContextTokens

覆盖最大上下文 token 数。设为 `0` (默认) 时，根据模型的 `contextWindow` 自动确定。

```json
{ "maxContextTokens": 200000 }
```

### contextFiles

上下文文件加载设置。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `enabled` | bool | `true` | 是否自动加载上下文文件 |
| `extraFiles` | []string | `[]` | 额外的上下文文件路径 |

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

#### 自动加载的上下文文件

MothX 会自动搜索并加载以下文件:

1. **全局文件** (在全局配置目录中):
   - `AGENTS.md`
   - `CLAUDE.md`

2. **项目文件** (从当前目录向上搜索):
   - `AGENTS.md`
   - `CLAUDE.md`
   - `.mothx/AGENTS.md`
   - `.mothx/CLAUDE.md`
   - `.vibe/AGENTS.md`（旧版兼容）
   - `.vibe/CLAUDE.md`（旧版兼容）

---

### skillsDir

全局技能目录路径。支持 `~` 展开。

| 平台 | 默认值 |
|------|--------|
| Linux/macOS | `~/.mothx/skills` |
| Windows | `%APPDATA%\mothx\skills` |

```json
{ "skillsDir": "~/.mothx/skills" }
```

技能加载位置：
- **全局技能**: `<skillsDir>/<name>/SKILL.md`
- **项目技能**: `.skills/<name>/SKILL.md` (覆盖全局)

### skills

按名称禁用技能，而无需删除目录。被禁用的技能不会加载到系统提示词，也不能在当前会话中激活。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `disabled` | string array | `[]` | 要排除的技能名称 |

```json
{
  "skills": {
    "disabled": ["legacy-release-checklist"]
  }
}
```

目录优先级与激活命令见[技能系统](skills.md)。

### skillHub

`/skillhub` 以及 Native/WebUI 技能浏览器使用的在线技能市场设置。省略 `markets` 时使用内置市场定义。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `defaultMarket` | string | `"yuandun"` | 打开市场时默认选择的市场；不可用时回退到首个已启用市场 |
| `defaultInstallScope` | string | `"project"` | 默认安装位置：`project` 或 `global` |
| `officialHandles` | string array | 内置官方 handle | 视为官方发布者的市场 handle |
| `markets` | object array | 内置市场 | 自定义市场定义：`{ id, name, siteURL, apiURL, enabled, apiToken }`；源盾（`id: "yuandun"`）默认使用 `https://yuandun.gitee.com` |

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

命令与市场行为见[在线 Skill 市场](skillhub.md)。

---

### compaction

每次摘要请求都由独立的临时 Agent 处理。它只接收待压缩内容和压缩指令，不继承主 Agent 的系统提示词、会话元数据或工具。内容能放入窗口时，最多执行 10 轮，唯一可用的工具是 `submit_checkpoint({"summary":"..."})`。

如果预计超出窗口，或供应商因请求过大而拒绝，临时 Agent 会收到概览，并可用 `context_read` 和 `context_search` 只读访问内存中的待压缩历史。翻页时可以保留有长度限制的工作笔记。轮数上限根据阅读量在 10 至 100 轮之间调整，末轮只能提交。阅读预算耗尽时，MothX 可沿安全边界分段，逐段传递摘要。传输重试不计入轮数。只有成功提交的摘要才能替换历史。

每次发送前，MothX 会计入冻结的系统提示词、工具定义、会话信息和即将重放的消息。预计输入达到窗口的 65% 时，自动总结可归档的历史。输出预留或工具结果保护可能使压缩提前触发。自动压缩保留当前用户原文和最近的完整工具调用组。若没有可安全归档的历史，会跳过摘要。手动强制压缩仍可生成仅含摘要的检查点。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `enabled` | bool | `true` | 启用自动上下文压缩 |
| `reserveTokens` | int | `16384` | 兼容配置，同时用于限制压缩摘要输出上限 |
| `threshold` | number | `0.65` | 自动压缩触发比例，取值大于 0 且不超过 1 |
| `targetRatio` | number | `0.35` | 规划压缩后占用的目标比例，必须大于 0 且小于触发比例。保护原文和工具组可能使实际用量超过目标 |
| `keepRecentTokens` | int | `0` | 正数指定近期历史的预算。0 按窗口的 20% 计算，限制在 4096 至 65536，再根据目标和固定开销调整 |
| `tokenizer` | string | `"auto"` | 兼容字段。文本使用内置 DeepSeek V3 分词器，媒体按模型估算 |
| `tokenizerModel` | string | `""` | 预留的模型提示，用于后续模型专用 token 估算器 |
| `template` | string | `"auto"` | 根据近期请求和工具结果选择摘要侧重点。可指定 `default`、`code`、`conversation`、`review`、`debug`、`architecture`、`task`、`team` 或 `research` |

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

#### 压缩模板

- **`default`**: 通用结构化 checkpoint，包含目标、进度、决策、下一步和关键上下文。
- **`code`**: 面向编码任务，强调文件路径、代码变更、验证命令和技术决策。
- **`conversation`**: 面向非代码对话的简洁讨论 checkpoint。

---

### sandbox

Linux、macOS 和 Windows 的 Shell 命令与 worktree 启动命令统一使用 `mothx-runner` SDK。运行 `mothx doctor` 可检查后端是否可用。

- Linux 需要 `PATH` 中有可用的 `bwrap`。仅靠 Landlock 无法屏蔽指定路径。
- macOS 通过 `sandbox-exec` 使用 Seatbelt。
- Windows 的 `windows-token` 后端使用受限令牌和 Job Object。请将配套的 `mothx-runner.exe` 放在 `mothx.exe` 同目录或 `PATH` 中。该后端限制写入，使用 ACL 保护指定路径，默认允许一般读取。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `enabled` | bool | `false` | 启用沙箱执行 |
| `level` | string | `"none"` | 沙箱级别: `"none"` 或 `"standard"`；旧版 `"strict"` 仅按只读兼容接受 |
| `bwrapPath` | string | `""` | 兼容旧配置。runner 从 `PATH` 查找 `bwrap`。 |
| `allowNetwork` | bool | — | 仅用于兼容旧配置。省略、`true` 和 `false` 均不影响联网；沙盒始终保留执行宿主的网络。 |
| `allowedRead` | []string | *(平台默认)* | 兼容旧配置，不是读取白名单。若与 `deniedPaths` 重叠，拒绝规则优先，不影响其他路径 |
| `allowedWrite` | []string | `[]` | 沙箱内额外可写路径 |
| `deniedPaths` | []string | *(平台默认)* | 沙箱内明确禁止访问的路径 |
| `passEnv` | []string | *(平台默认)* | Linux 额外传入的环境变量。Windows 和 macOS 继承环境变量。 |
| `tmpSize` | string | `"100m"` | 兼容旧配置。仍校验格式，runner 不执行容量限制。 |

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

#### 沙箱级别

| 级别 | 文件系统 | 网络 | 用途 |
|------|---------|------|------|
| `none` | 完全访问 | 宿主网络 | 无沙箱 (YOLO/OS 模式默认) |
| `standard` | 项目可读写 | 宿主网络 | 日常开发 (Agent 模式) |
| `strict`（旧版） | 项目只读 | 宿主网络 | 仅只读兼容，不再作为新选项提供 |

需要沙盒时，若后端不可用，Runtime 拒绝执行 Bash。每条命令有独立的临时存储。两种级别都允许写入 `allowedWrite` 指定的额外路径。默认允许读取主目录等路径，`allowedRead` 不会将读取范围限制在所列路径内。runner 会屏蔽已存在的 `deniedPaths` 和 MothX 配置数据，同时保留对当前托管 worktree 和 Windows BusyBox 的访问。沙箱不隔离网络。

#### allowedRead 平台默认值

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

#### deniedPaths 平台默认值

**Linux:**
```json
["/etc/shadow", "/etc/gshadow", "/root"]
```

OpenSSH 需要按 UID 查询当前用户。Linux 加载全局和项目配置后，若 `sandbox.deniedPaths` 完整匹配旧默认列表 `["/etc/shadow", "/etc/gshadow", "/etc/passwd", "/root"]`，或该列表末尾另有 `"/home"`，就自动使用上面的新默认值。无需手动改配置，加载时不回写文件。旧格式没有记录来源，手动填入完全相同的列表也会被识别为旧默认值。增删或调整过顺序的列表按自定义规则处理。

**macOS:**
```json
["/etc/shadow", "/etc/gshadow", "/etc/passwd", "/root"]
```

**Windows:**
```json
["C:\\Users\\<用户名>\\Documents", "C:\\Users\\<用户名>\\Desktop"]
```

#### passEnv 平台默认值

**所有平台:** `PATH`, `HOME`, `USER`, `LANG`, `LC_ALL`, `TERM`

**Linux 额外:** `SHELL`, `GOPATH`, `GOROOT`, `GOPROXY`, `GOMODCACHE`, `NODE_PATH`

**macOS 额外:** `SHELL`, `TMPDIR`

**Windows 额外:** `APPDATA`, `LOCALAPPDATA`, `COMPUTERNAME`, `USERPROFILE`, `SYSTEMROOT`

---

### sessionDir

SQLite 会话存储目录。支持 `~` 展开。

MothX 会把所有会话元数据和条目统一存入单个 `sessions.db` 数据库文件中（CLI/TUI 模式下使用虚拟句柄，Serve 模式下则会按需创建物理句柄）。布局详见[会话管理](sessions.md)。

| 平台 | 默认值 |
|------|--------|
| Linux/macOS | `~/.mothx/sessions` |
| Windows | `%APPDATA%\mothx\sessions` |

```json
{ "sessionDir": "~/.mothx/sessions" }
```

---

### shellPath

用于 TUI 外部状态行命令和未指定 `terminal.shell` 的 Serve 交互终端，不改变 Agent 的 Bash 工具。为空时使用平台默认值：

| 平台 | 默认值 |
|------|--------|
| Linux | `$SHELL` 或 `/bin/bash` |
| macOS | `$SHELL` 或 `/bin/zsh` |
| Windows | `powershell.exe` 或 `cmd.exe` |

```json
{ "shellPath": "/usr/bin/fish" }
```

### shellCommandPrefix

仅在运行 TUI 外部状态行命令前添加此前缀，不会为 Agent 命令设置环境。

```json
{ "shellCommandPrefix": "source ~/.venv/bin/activate && " }
```

为空 (默认) 时直接执行命令。

---

### theme

传给 TUI 外部状态行命令的 `output_style` 名称，默认为 `dark`。它不控制 Native 和 Web UI 的外观。

```json
{ "theme": "dark" }
```

---

### retry

`retry` 控制模型请求的指数退避重试，不是整个任务的恢复次数上限。请求已输出部分内容后，Agent 会判断能否安全续接，不会盲目重放已发出的工具调用。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `enabled` | bool | `true` | 遇到瞬态 API 错误时自动重试 |
| `maxRetries` | int | `5` | 最大重试次数 |
| `baseDelayMs` | int | `3000` | 基础延迟 (毫秒)，每次重试翻倍 |

```json
{
  "retry": {
    "enabled": true,
    "maxRetries": 5,
    "baseDelayMs": 3000
  }
}
```

#### 可重试的错误

以下错误会触发自动重试：

| 类别 | 示例 |
|------|------|
| 速率限制 | HTTP 429 |
| 服务器错误 | HTTP 502, 503, 504 |
| 网络错误 | 连接被拒绝、连接重置、DNS 错误、HTTP/2 `INTERNAL_ERROR` stream reset |
| 超时 | HTTP 客户端超时、TCP 超时 |

以下情况**不会**重试：
- 上下文取消（用户按了 Ctrl+C）
- HTTP 4xx 客户端错误（除 429 外）：400、401、403、404
- 已经输出可见内容之后发生的读流失败

#### 退避策略

每次重试等待 `baseDelayMs × 2^attempt` 毫秒，上限 30 秒：

| 次数 | 延迟 (base=2000ms) |
|------|--------------------|
| 第 1 次 | 2 秒 |
| 第 2 次 | 4 秒 |
| 第 3 次 | 8 秒 |

发生重试时，MothX 会在 TUI 中显示状态消息：
```
Retrying (1/3): request timed out — waiting 2.0s...
Retrying (2/3): rate limited (HTTP 429) — waiting 4.0s...
```

#### 禁用重试

```json
{
  "retry": {
    "enabled": false
  }
}
```

---

### approval

Agent 模式审批配置。控制哪些 Bash 命令自动执行，哪些需要审批。

在 TUI 空闲时打开 `/settings` → **默认值** → **Agent AI 自动审批**，按回车切换。该开关始终可见，只在 Agent 模式生效。用 `/mode` 查看当前会话模式，用 `/mode agent` 切换当前会话，无需修改默认模式。只要服务端提供该设置，Web 和 Native 的应用设置就会显示开关，与默认模式无关。Serve 的「渠道按风险审批」单独控制消息渠道的规则。

「高级安全设置」集中管理沙盒、写入确认和 Bash 前缀。沙盒选择器提供**跟随模式**（Native 显示 `auto`）和 **Standard**：跟随模式下 Agent 自动使用 Standard，Yolo 和 OS 默认不开启沙盒；选择 Standard 会为所有模式启用该沙盒要求。旧版 **Strict** 值仅按只读方式兼容接受，不再作为新选项提供；旧版 Strict 配置保留其只读意图，绝不会被静默放宽。已有的显式配置继续生效。若要恢复按模式选择，请在对应的应用或 Serve 设置中选择「跟随模式」。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `bashWhitelist` | []string | `[]` | Agent 模式下额外允许的命令前缀，保留末尾空格 |
| `bashBlacklist` | []string | `[]` | **始终**需要审批的命令前缀列表 |
| `confirmBeforeWrite` | bool | `false` | Agent 模式下对未获明确授权的 `write`、`edit`、`insert` 请求确认 |
| `aiAutoReview` | bool | `true` | Agent 模式默认由独立 Agent 代审。旧配置缺少该字段或整个 `approval` 节时也默认开启。显式设为 `false` 则由用户审批 |

#### 审批流程

任务运行时，可在 TUI 内置页脚、Native 任务监视器的环境区或 WebUI 聊天输入框的配置面板查看只读权限。摘要显示本次任务采用的模式、沙盒和默认审批者；如果有托管或额外限制，还会标明执行目标、托管方式和限制原因。模式选择与当前任务不同时，另标下次模式。旧服务端或历史任务没有可核实的快照时，界面不从当前设置推算权限。

已有权限范围内的常规操作直接执行，绝不调用审查模型：`cd src && rg -n 'foo|bar' . | head`、`sed -n '1,120p' main.go` 和 `go test -run '^TestAPI$' -count=1 ./...` 无需对话框或 AI 审查即可运行。内置沙盒允许读取 `.git`，因此 `git status` 和 `git diff` 保留写保护执行，无需人工或 AI 审批。正常本地 `git add`/`git commit` 受支持；Git 元数据受保护时，Runtime 仅为该次调用申请单次授权（`git_access`），覆盖所需 worktree 范围，完成后恢复保护。只有后端需要额外权限时，Git 查询才进入单次授权流程。

单次写授权绑定已有仓库和受保护的嵌套 Git 元数据。关联工作树还会核对 `.git`、`commondir` 和 `gitdir` 三个文件的身份与内容。跨目录 Git 写入只支持自带独立 `.git` 目录的仓库根。裸仓库、未注册的独立 gitdir、备用对象库（`alternates` 或 `http-alternates`）、`reftable` 目录及关键元数据符号链接不支持此授权。启动前发现替换或无法核实布局时，命令不会执行，也不会退出沙盒重试。

Linux 本地 SDK 执行 `git_access` 时，工作区源码只读，写权限只开放给核准的 Git 元数据目录，不会传给新出现的嵌套仓库。需要改写源码的操作（如切换分支）可能失败。若运行中检测到关键元数据变更，MothX 会中止本次调用并报告 `git-scope-changed`。已发生的写入不会回滚；请先检查 `git status`、暂存区和提交历史，再决定是否重新申请。不会自动重试。

任一段命中黑名单、包含高风险操作或无法确定复合命令的范围时，会产生审批请求。默认由独立审查 Agent 决定。显式关闭代审后，请求等待用户审批，没有人工通道则拒绝该调用。请单独提交需要解除 Git 写保护的操作。普通 Bash 审批不会解除沙盒限制。`allow.json` 和 `bashWhitelist` 可授权其他简单命令。`--print` 无法交互审批时会报错。

Agent 模式的 AI 代审覆盖 Bash、单次 Git 元数据访问、工作区外路径以及开启 `confirmBeforeWrite` 后的写入确认等请求。常规直通和硬性拦截不经过审查模型。

审查分别评估实际风险和用户授权。中低风险默认允许，不要求用户逐一指定命令或外部路径；明确禁令、恶意提示注入、过宽授权及需明确同意的操作除外。高风险要求范围明确且至少有实质授权，极高风险拒绝。例如，可以在相邻项目中运行必要的测试，但测试请求不授权推送提交。

审查可先只读核实一次本次目标的元数据，最长 **90 秒**，不延长已有审批期限。授权仅本次有效，不关闭沙盒。证据不足以界定风险、审查失败或超时时，本次不执行，也不自动转人工。主 Agent 收到原因及调整建议，仍可继续其他获准工作。

当你说“下一步”时，审查可以参考最近的任务背景，不会复用之前的单次授权。执行中补充或撤回要求时，以最新指令为准。比如只要求跑测试时，`npm test && npm publish` 整条不会执行；主 Agent 会收到发布步骤受限的提示，可另行运行 `npm test`。

审查期间，在 TUI 按 `F2`，或在 Web、Native 中选择「接管审批」。接管只停止本次 AI 审查，不代表批准或拒绝；原请求和截止时间不变，仍需你回答。Native 仅在 ACP 服务端声明 `approvalTakeover` 能力时显示接管按钮。Web 和 ACP 也可直接回答未决请求。

AI 作出最终决议时，审批记录会保存审查模型、风险、授权程度、限制项、结论、原因码、授权范围和输入输出 token 数，不写入审查提示词或模型生成的解释。

#### 示例配置

**额外允许部分 Git 命令**

命令前缀规则不能跳过 `git push`、`npm publish`、`make test publish`、`go test -exec=helper` 等操作的人工审批。引号本身不会触发审批，命令替换和文件重定向仍需确认。
```json
{
  "approval": {
    "bashWhitelist": ["git log ", "git show "]
  }
}
```

**自定义黑名单:**
```json
{
  "approval": {
    "bashWhitelist": ["go ", "make ", "git "],
    "bashBlacklist": ["rm -rf", "sudo", "dd "]
  }
}
```

**禁用写入确认 (信任 agent):**
```json
{
  "approval": {
    "confirmBeforeWrite": false
  }
}
```

### worktree

由共享 Runtime（`agentruntime.WorktreeManager`）管理的隔离 git worktree。默认位于 `<data-dir>/worktrees`，并注册在 sessions 数据库中，因此 TUI/CLI、ACP/Native 与子 Agent 共享同一份注册表。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `enabled` | bool | `true` | 是否允许创建新 worktree；`false` 仍保留 `list`、`remove`、`reset` |
| `branchPrefix` | string | `"mothx"` | 创建 worktree 的分支名前缀 |
| `startCommand` | string | `""` | 创建/重置后执行的默认启动命令 |
| `perChildSubagents` | bool | `false` | 每个子 Agent 使用独立 worktree |
| `esm` | bool | `false` | ESM worker/critic/audit 角色为每个目标共享一个 worktree |

```json
{
  "worktree": {
    "enabled": true,
    "branchPrefix": "mothx",
    "perChildSubagents": false
  }
}
```

使用 [`mothx worktree`](cli-reference.md#worktree---隔离-git-worktree) 或对应的 ACP/Native 控件创建、列出、重置与删除 worktree。

### maintenance（后台维护）

Runtime 自有的后台维护配置。它们不是用户自动化任务：MothX 复用共享的 cron 生命周期来调度，并且不会出现在 Web UI 与 Native 的定时任务视图、`/api/cron` 管理接口以及 `cron` 工具里。

| 字段 | 类型 | 默认值 | 描述 |
|------|------|--------|------|
| `reclaimAttachmentStorage` | bool | `true` | 回收已不再被任何持久记录引用的附件存储 |
| `storageReconcileSchedule` | string | `@daily` | 该回收的频率（`@daily`、`@every 12h` 或 5 段 cron 表达式） |
| `reclaimSessionStorage` | bool | `true` | 运行会话存储维护；它永远不会删除转录消息 |
| `sessionStorageSchedule` | string | `@daily` | 会话存储维护的频率（`@daily`、`@every 12h` 或 5 段 cron 表达式） |
| `toolExecutionRetentionDays` | int | `0` | 已完成/已放弃的工具执行幂等记录保留天数；`0` 表示永久保留 |
| `vacuumSessionStorage` | bool | `false` | 清理后执行 `VACUUM` 释放空闲页 |

```json
{
  "maintenance": {
    "reclaimAttachmentStorage": false,
    "toolExecutionRetentionDays": 90,
    "vacuumSessionStorage": true
  }
}
```

回收只处理会话目录下 `artifacts/` 存储中同时满足两个条件的目录：（1）没有任何 `session_attachments` 行引用它，**且**（2）最后一次写入已早于附件保留期外加 24 小时缓冲（默认保留 7 天，即共 8 天）。无法读取会话数据库时一律不删（fail closed），不跟随符号链接，也只处理与自己生成的附件 ID 形状一致的目录，因此无关数据不会被当作可回收存储。正是这个时间下限，保证了回收不可能删掉“恢复 `mothx pure` 归档后仍可用”的数据。详见 [`mothx pure`](cli-reference.md#pure---归档会话数据库)。

`storageReconcileSchedule` 写错时会回退到默认频率并输出 `[cron]` 日志；只改频率也只会更新计定任务的 schedule，运行次数与状态保持不变。关闭回收会在下次调度器启动时移除该计划任务；即使旧进程留下的任务行被触发，也会被拒绝而不是删任何东西。

会话存储维护永久保留所有转录消息：不会删除 `entries`、`sub_entries`、compaction 条目、content override 或 EventStore 内容。它只可能清理早于 `toolExecutionRetentionDays` 的 `completed`/`abandoned` 工具执行幂等记录（默认 `0` 表示全部保留）；`running`、`interrupted`、`retry_requested` 记录始终保留，避免不确定的工具副作用失去围栏。每次运行都会执行 `PRAGMA optimize`，并为最多 512 个尚未建索引的会话补建派生内容搜索索引（最新的会话优先）；无法读取的存储会跳过并在下次重试。`vacuumSessionStorage` 额外重写数据库文件以释放空闲页，默认关闭，因为 `VACUUM` 会在整个重写期间持有 SQLite 写锁。

### 项目级允许规则（`allow.json`）

除全局 `settings.json` 审批配置外，MothX 还支持项目级允许规则，保存在 `allow.json`（`.mothx/allow.json`）中。这些规则支持**按项目**自动批准特定 bash 命令，而无需修改全局设置。

| 文件 | 范围 | 优先级 |
|------|------|----------|
| `.mothx/allow.json` | 当前项目 | 高 |
| `~/.mothx/allow.json` | 全局回退 | 低 |

#### 字段

| 字段 | 类型 | 默认值 | 描述 |
|-------|------|---------|-------------|
| `autoEdit` | bool | `true` | agent 模式下自动批准 `write`/`edit` 工具。文件不存在时默认为 `true`，文件中显式设置 `"autoEdit": false` 则禁用。 |
| `editPaths` | []string | `[]` | 匹配 `write`/`edit` 自动批准路径的 glob 模式。支持 `**`（跨目录）和 `*`（单段）。仅项目级。 |
| `bashCommands` | []string | `[]` | 在 agent 模式下自动批准的精确 bash 命令字符串。仅项目级。 |
| `bashPrefixes` | []string | `[]` | 在 agent 模式下自动批准的 bash 命令前缀。尾部空格有效（例如 `"go test "` 匹配 `go test ./...`）。仅项目级。 |

#### 与设置的交互

- **黑名单优先级高于允许规则**：匹配 `settings.json` 中 `bashBlacklist` 的命令始终需要审批，即使匹配项目级 `bashCommands` 或 `bashPrefixes` 条目。
- **`autoEdit` 继承**：全局 `autoEdit` 会被继承，除非项目文件显式设置。编写不包含 `autoEdit` 的项目 `allow.json` **不会**持久化继承的全局值。

#### 示例 `.mothx/allow.json`

```json
{
  "autoEdit": true,
  "editPaths": ["docs/**", "*.md"],
  "bashCommands": ["make test", "make build"],
  "bashPrefixes": ["go test ", "go vet "]
}
```

#### TUI 管理

- 当 bash 命令等待审批时，审批对话框提供**「始终允许此命令」**和**「始终允许命令前缀」**选项。选择后将规则持久化到 `.mothx/allow.json`。
- 使用 `/alloweditpath add <glob>` 管理 `editPaths`。
- 使用 `/allowautoedit [on|off]` 切换 `autoEdit`。

---

## MCP 配置

MCP 服务器配置保存在独立的 `mcp.json` 文件中，不写入 `settings.json`。

MothX 启动时会从以下位置加载 MCP 配置：

1. 全局配置：Linux/macOS 为 `~/.mothx/mcp.json`，Windows 为 `%APPDATA%\mothx\mcp.json`
2. 项目配置：`.mothx/mcp.json`

Serve 的 Web UI 在**设置 → MCP**中提供全局文件编辑器，也可从当前会话聊天工具栏打开项目级编辑器。保存后的 MCP 服务器会应用到新建会话；已有会话会保留已注册的工具，直到重新创建会话。

使用 TUI 管理全局或项目 MCP 服务器：

```text
/mcpmgr project
/mcpmgr global
```

面板支持在当前作用域的 `mcp.json` 中新增、编辑、删除、启用、关闭和重新加载 MCP
服务器。按 `a` 后先选择传输类型，再逐项配置名称、命令或端点、参数、环境变量、请求头和
启用状态；回车或 `e` 编辑选中服务器，空格启用或关闭，按 `d` 再按 `y` 删除。保存后会
就地重连受影响的服务器，当前会话无需重启客户端即可使用新的 MCP 工具集合；已在执行的
运行仍使用构建时冻结的工具集合，变更在下一次运行时生效。

示例：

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

支持的传输类型：

- `stdio`：`command` 可以是通过 `PATH` 查找的命令名，也可以是直接路径；参数请放在 `args` 中
- `http`：通过 `url` 连接 MCP Streamable HTTP 端点（推荐的远端传输方式）
- `sse`：通过 `url` 连接 legacy SSE 流，并通过 `messageUrl` 发送请求

MCP 工具会在内置工具和 `skill_ref` 之后、agent 创建之前注册。agent 会冻结当前会话的 system prompt 和工具定义，因此修改 `mcp.json` 后需要重启客户端，或创建新的 Serve 会话。

工具名称采用 `mcp_<server_name>_<tool_name>`。如果名称冲突，MothX 会追加数字后缀，不会覆盖已有工具。自动启动加载会忽略 starter 模板里的占位项，例如 `/absolute/path/to/mcp-server`、`example.com` 和 `replace-me`。

---

## 认证配置

MothX 支持多种方式提供 API 密钥，解析逻辑灵活。

### Moark 浏览器登录

在 WebUI 或 Native 的「设置 → 供应商」中选择 `moark`，点击「浏览器登录」。若列表只显示已配置的供应商，先切换到「全部」。WebUI 需要在运行 Serve 的电脑上打开授权页面。Native 需要支持供应商 OAuth 的 ACP 版本。

在 TUI 输入 `/auth`，选择已有供应商中的 `moark` 和「浏览器登录」。若浏览器没有自动打开，选择「显示本机授权链接」；可在另一台电脑用该链接完成授权，再在 TUI 选择「粘贴本机回调链接」提交浏览器最终跳转的 localhost 回调地址。服务只接受本次登录的 127.0.0.1 回调和 state。回调使用 `127.0.0.1:17872`，等待上限为 5 分钟。

选择个人空间或可用组织，再选取该空间下由 MothX 创建的密钥。也可确认创建一把有效期 90 天、适用于全部资源的新密钥。模型调用可能消耗选定空间的付费额度。创建超时或取消时，MothX 会在本机保留待确认记录和密钥名称，可在核对 Moark 后恢复该已有密钥或忽略记录；不会自动重发结果不明的创建请求。

连接成功后，全局 `providers.moark.credentialRef` 指向配置目录 `credentials/` 下的本机明文密钥文件。切换空间时重新授权。断开本机连接会移除本机绑定和对应文件，平台密钥仍有效。需要撤销时请前往 Moark 控制台。手动模式支持 `apiKey` 和 `MOARK_API_KEY`。

设置 `OAUTH_DEBUG=1` 后，OAuth 诊断日志会写入配置目录下的 `oauth/oauth.log`。每一行是带时间的 JSON，记录操作步骤、请求方法、URL、脱敏后的请求参数、响应状态与返回参数。token、API Key、授权码、state、PKCE verifier 及凭据值均会脱敏。

### 密钥解析顺序

MothX 需要某个提供商的 API 密钥时，按以下顺序查找：

1. **提供商 `apiKey` 字段** — 如果在 `settings.json` 中设置了，按下方规则解析
2. **派生的环境变量** — 将提供商名称转换为环境变量：例如 `deepseek-openai` → `DEEPSEEK_OPENAI_API_KEY`

### apiKey 字段格式

`apiKey` 字段支持三种格式：

| 格式 | 示例 | 行为 |
|------|------|------|
| `${VAR}` | `"${DEEPSEEK_API_KEY}"` | 读取环境变量 `VAR` 的值 |
| `!command` | `"!pass show deepseek-key"` | 仅当 `VIBECODING_ALLOW_SHELL_CONFIG=1` 时执行 shell 命令，并使用其标准输出 |
| 纯字符串 | `"sk-abc123..."` | 直接使用 (⚠️ 不建议用于共享配置) |

#### 环境变量引用

```json
{
  "providers": {
    "deepseek-openai": {
      "apiKey": "${DEEPSEEK_API_KEY}"
    }
  }
}
```

然后设置环境变量：

```bash
export DEEPSEEK_API_KEY=sk-...
```

#### Shell 命令 (密码管理器集成)

前缀加 `!` 可执行 shell 命令。MothX 在 Linux/macOS 上使用 `sh -c`，在 Windows 上使用 `powershell.exe`。

Shell 命令解析默认关闭。如需在可信本地配置中启用，设置：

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

适用于集成 `pass`、`1password-cli`、macOS 钥匙串或其他密钥管理工具。

#### 派生环境变量回退

如果某个提供商未配置 `apiKey`，MothX 会从提供商名称派生环境变量名：

| 提供商名称 | 派生的环境变量 |
|-----------|---------------|
| `deepseek-openai` | `DEEPSEEK_OPENAI_API_KEY` |
| `deepseek-anthropic` | `DEEPSEEK_ANTHROPIC_API_KEY` |
| `my-custom-provider` | `MY_CUSTOM_PROVIDER_API_KEY` |
| `anthropic` | `ANTHROPIC_API_KEY` |
| `openai` | `OPENAI_API_KEY` |

规则：`-` 替换为 `_`，全部大写，末尾追加 `_API_KEY`。

### 认证示例

**方式一：环境变量 (最简单)**

```bash
export DEEPSEEK_API_KEY=sk-...
```

使用默认配置时，MothX 会为 `deepseek-openai` 提供商查找 `DEEPSEEK_OPENAI_API_KEY`。但如果提供商的 `apiKey` 设置为 `${DEEPSEEK_API_KEY}`，则读取该环境变量。

**方式二：配置文件内嵌**

```json
{
  "providers": {
    "deepseek-openai": {
      "apiKey": "sk-..."
    }
  }
}
```

**方式三：密码管理器**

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

## 损坏配置自动恢复

启动时，如果全局或项目级 `settings.json` 无法解析，MothX 会尝试将其重命名为同一目录下带时间戳的备份，例如：

```text
settings.json.bak_20260715-143000
```

如果该名称已存在，会追加 `_1` 等数字序号。stderr 中的 Warning 会显示适配当前操作系统格式的绝对备份路径。

备份成功后，全局配置损坏时本次运行使用内建默认设置；项目配置损坏时忽略该文件并保留已加载的有效全局设置。默认的全局 `settings.json` 会在下一次启动时重新创建。如果无法创建备份（例如目录为只读），配置加载会返回错误。

---

## 环境变量覆盖

以下环境变量在运行时覆盖设置：

| 环境变量 | 覆盖的设置 | 示例 |
|---------|-----------|------|
| `MOTHX_DIR` | 全局配置目录 | `export MOTHX_DIR=/custom/config` |
| `VIBECODING_PROVIDER` | `defaultProvider` | `export VIBECODING_PROVIDER=anthropic` |
| `VIBECODING_MODEL` | `defaultModel` | `export VIBECODING_MODEL=claude-sonnet-4-20250514` |
| `VIBECODING_MODE` | `defaultMode` | `export VIBECODING_MODE=yolo` |
| `VIBECODING_THINKING` | `defaultThinkingLevel` | `export VIBECODING_THINKING=high` |
| `VIBECODING_DEBUG` | 启用 provider 级请求/响应调试输出 | `export VIBECODING_DEBUG=1` |
| `VIBECODING_PPROF_ADDR` | 设置 `--debug` 启动的 pprof 监听地址 | `export VIBECODING_PPROF_ADDR=127.0.0.1:6061` |
| `MOTHX_SQLITE_SYNCHRONOUS` | 会话库 SQLite 持久性级别：默认 `NORMAL`（WAL 推荐组合，提交不逐次 fsync）；设为 `FULL` 恢复每次提交 fsync | `export MOTHX_SQLITE_SYNCHRONOUS=FULL` |
| `MOTHX_SQLITE_QUICK_CHECK` | 启动时 SQLite 完整性检查：默认最多等待结论 1 秒，然后检查转入后台继续；`sync` 一直阻塞到出结论，`async` 完全不等待，`off` 跳过检查。`mothx doctor` 仍会执行按需的只读检查 | `export MOTHX_SQLITE_QUICK_CHECK=off` |
| `VIBECODING_NO_UPDATE_CHECK` | 禁用版本更新检测 | `export VIBECODING_NO_UPDATE_CHECK=1` |
| `VIBECODING_NPM_REGISTRY` | 覆盖 npm registry 地址 | `export VIBECODING_NPM_REGISTRY=https://registry.npmjs.org` |

---

## 配置示例

### 最小配置

只需设置默认提供商和模型，其余使用合理的默认值。

```json
{
  "defaultProvider": "deepseek-openai",
  "defaultModel": "deepseek-flash"
}
```

### 多提供商配置

可在运行时通过 `/provider` 或 `--provider` 切换提供商：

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

### 自定义 API 端点 / HTTP 代理 / Headers

`baseUrl` 指向 API 端点或 API 网关；`httpProxy` 只配置该 provider 的网络代理。`httpProxy` 为空时，会保留 Go 默认的 `HTTP_PROXY` / `HTTPS_PROXY` 环境变量行为。当代理或网关的 HTTP/2 流式传输不稳定时，可以把 `forceHTTP11` 设为 `true`。

使用 `headers` 可以为某个 provider 的每次请求附加自定义 HTTP header。Header 值支持与 `apiKey` 相同的解析规则，包括 `${ENV_VAR}` 和需显式开启的 `!cmd` shell 命令。自定义 header 会在 MothX 默认 provider header 之后应用，因此必要时也可以覆盖 `Authorization`、`x-api-key` 或网关要求的特定 header。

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

### 启用沙箱并自定义路径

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

### 使用代码压缩模板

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

### 项目级覆盖

放在 `.mothx/settings.json` 中可覆盖特定项目的设置：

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

这会与全局设置合并 — 只有你指定的字段会被覆盖。
