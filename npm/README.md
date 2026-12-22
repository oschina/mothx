> **Rename notice:** VibeCoding is now **MothX**. This legacy npm install name is `vibecoding-installer`; use `mothx-installer` (`npm install -g mothx-installer`) for new installs and future updates.

> ⚠️ **重要提醒 / Important notice:** 当前 npm 无法登陆，疑似遭受了供应链攻击，请勿通过 npm 安装，当前正在寻求 npm 申诉账号中。 / We cannot currently log in to npm, which appears to have suffered a supply-chain attack. Please do not install via npm; we are currently appealing the npm account.

# vibecoding-installer compatibility package

This package is kept for a smooth transition to **MothX**.

> `vibecoding-installer` is a compatibility package for this release. Future updates should use `mothx-installer`.

A terminal-based AI coding assistant. One binary, multiple providers, sandbox, sessions, skills, and more.

## Installation

```bash
npm install -g vibecoding-installer
# Future updates:
npm install -g mothx-installer
```

## Quick Start

```bash
# Set API key
export DEEPSEEK_API_KEY=sk-...

# Start interactive mode
vibecoding

# Non-interactive (print mode)
vibecoding -P "Write a hello world in Go"

# Specify provider and model
vibecoding --provider deepseek-openai --model deepseek-v4-flash

# Change mode
vibecoding --mode plan    # Read-only planning
vibecoding --mode agent   # Standard
vibecoding --mode yolo    # Full access (default)
```

## Features

- ⚙️ **Workflow Mode**: Dynamic JavaScript workflows with phases, parallel execution, and multi-worker coordination
- 🤖 **Multi-Provider**: DeepSeek, OpenAI, Anthropic, Volcengine/Doubao, 20+ vendor adapters
- ⚡ **SSE Streaming**: Real-time token delivery
- 🧠 **Think Mode**: Extended reasoning for complex problems
- 🛡️ **Sandbox**: bwrap process isolation (Linux)
- 📝 **Sessions**: Persistent SQLite-backed history with branching
- 🧩 **Skills**: Reusable prompt snippets
- 💻 **IDE Integration**: ACP protocol for VS Code, JetBrains
- 🌐 **Gateway**: OpenAI-compatible HTTP API
- 📱 **Messaging**: WeChat, Feishu, WebSocket chatbot
- 🤝 **Multi-Agent**: Delegate subtasks, A2A protocol

## Configuration

```bash
# DeepSeek (default)
export DEEPSEEK_API_KEY=sk-...

# OpenAI
export OPENAI_API_KEY=sk-...

# Anthropic
export ANTHROPIC_API_KEY=sk-ant-...
```

Or configure in `~/.mothx/settings.json`:

```json
{
  "defaultProvider": "deepseek-openai",
  "defaultModel": "deepseek-v4-flash"
}
```

## Supported Platforms

All 17 prebuilt targets ship as platform-specific optional dependencies: Linux glibc (x64, arm64, ppc64le, s390x, riscv64, loong64), Linux musl (x64, arm64), macOS (x64, arm64), Windows (x64, arm64), FreeBSD (x64, arm64), OpenBSD (x64, arm64), and NetBSD (x64).

## More Information

- **GitHub**: [github.com/oschina/mothx](https://github.com/oschina/mothx)
- **Gitee (国内)**: [gitee.com/oschina/mothx](https://gitee.com/oschina/mothx)
- **Documentation**: [docs](https://github.com/oschina/mothx/tree/main/docs)

## Uninstall

```bash
# npm
npm uninstall -g vibecoding-installer

# Linux/macOS (one-line install)
curl -fsSL https://mothx.net/install.sh | bash -s -- --uninstall

# Windows (one-line install)
npm uninstall -g mothx-installer
```

## License

MIT
