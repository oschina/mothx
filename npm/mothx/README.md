> **Rename notice:** VibeCoding is now **MothX**. Install name: `mothx-installer` (`npm install -g mothx-installer`).

# MothX

🚀 一个二进制文件搞定一切 — 你的终端 AI 编程助手

A terminal-based AI coding assistant. One binary, multiple providers, sandbox, sessions, skills, and more.

## Installation

> ⚠️ **重要提醒 / Important notice:** 当前 npm 无法登陆，疑似遭受了供应链攻击，请勿通过 npm 安装，当前正在寻求 npm 申诉账号中。 / We cannot currently log in to npm, which appears to have suffered a supply-chain attack. Please do not install via npm; we are currently appealing the npm account.

```bash
npm install -g mothx-installer
```

## Quick Start

```bash
# Set API key
export DEEPSEEK_API_KEY=sk-...

# Start interactive mode
mothx

# Non-interactive (print mode)
mothx -P "Write a hello world in Go"

# Specify provider and model
mothx --provider deepseek-openai --model deepseek-v4-flash

# Change mode
mothx --mode plan    # Read-only planning
mothx --mode agent   # Standard
mothx --mode yolo    # Full access (default)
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

Seventeen prebuilt targets are published as platform-specific optional dependencies:

| OS | Architectures |
|----|---------------|
| Linux (glibc) | x64, arm64, ppc64le, s390x, riscv64, loong64 |
| Linux (musl, static) | x64, arm64 |
| macOS | x64, arm64 |
| Windows | x64, arm64 |
| FreeBSD | x64, arm64 |
| OpenBSD | x64, arm64 |
| NetBSD | x64 |

The npm package detects the libc variant on Linux and installs the matching binary. PyPI wheels cover 10 of these targets; LoongArch64, RISC-V64, and the BSDs are npm/archive-only.

## More Information

- **GitHub**: [github.com/oschina/mothx](https://github.com/oschina/mothx)
- **Gitee (国内)**: [gitee.com/oschina/mothx](https://gitee.com/oschina/mothx)
- **Documentation**: [docs](https://github.com/oschina/mothx/tree/main/docs)

## Uninstall

```bash
# npm
npm uninstall -g mothx-installer

# Linux/macOS (one-line install)
curl -fsSL https://mothx.net/install.sh | bash -s -- --uninstall

# Windows (one-line install)
npm uninstall -g mothx-installer
```

## License

MIT
