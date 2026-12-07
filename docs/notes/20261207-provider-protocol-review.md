# Anthropic 与 OpenAI 客户端协议审查（2026-12-07）

本次审查覆盖 MothX 向上游发送请求、解析流事件，以及 Agent 在工具调用后构造下一轮请求的过程。

## Anthropic Messages

| 问题与触发条件 | 修复后的行为 |
| --- | --- |
| SSE 在 `message_stop` 前正常断开时，部分回答被标记为完成 | 返回 `io.ErrUnexpectedEOF`，交由现有流恢复逻辑处理。 |
| 手动思考预算可能大于或等于 `max_tokens`，导致请求被拒绝 | 预算上限为 `max_tokens - 1`。若 `max_tokens <= 1024`，在发送前报告参数错误。 |
| 工具续轮丢失 `redacted_thinking`，多个思考块也可能共用最后一个签名 | 保留加密 `data` 和各已签名思考块，在后续请求中回传。 |
| 托管网页搜索声明只有类型，缺少工具名 | 同时发送 `type: web_search_20250305` 和 `name: web_search`。 |
| 起始输出 token 数非零时，后续累计数被忽略 | 使用 `message_delta.usage.output_tokens` 更新输出计数，并据此计算总量。 |

实现与回归用例见 [Anthropic Provider](../../internal/provider/anthropic/provider.go)、[Agent 流处理](../../internal/agent/agent.go) 和 [Provider 测试](../../internal/provider/anthropic/provider_test.go)。协议参考 [流式消息](https://platform.claude.com/docs/en/build-with-claude/streaming)、[扩展思考](https://platform.claude.com/docs/en/build-with-claude/extended-thinking) 和 [网页搜索](https://platform.claude.com/docs/en/agents-and-tools/tool-use/web-search-tool)。

## OpenAI Chat Completions 与 Responses

| 接口与问题 | 修复后的行为 |
| --- | --- |
| Chat 在缺少结束信号时遇到 EOF，仍提交缓冲的工具调用并发送完成事件 | 未收到 `finish_reason` 或 `[DONE]` 中的任何一个时返回 `io.ErrUnexpectedEOF`，不提交缓冲的调用。 |
| Chat 忽略 `choices[].delta.refusal`，导致只有拒绝说明的回答显示为空 | 将拒绝说明作为带 `refusal` 标记的文本增量传给上层。 |
| Responses 在终态事件前遇到 EOF 或单独的 `[DONE]`，仍提交工具调用并报告完成 | 此时返回 `io.ErrUnexpectedEOF`。`response.completed`、`response.incomplete` 和 `response.failed` 分别走已有的终态处理路径。 |
| Responses 把 `response.incomplete` 一律解释为长度限制，内容过滤也可能触发扩容续写 | 读取 `incomplete_details.reason`，仅将 `max_output_tokens` 映射为 `length`，保留 `content_filter` 等其他原因。缺少原因时使用 `incomplete`。 |

实现与回归用例见 [Chat 解析](../../internal/provider/openai/provider.go)、[Responses 解析](../../internal/provider/openai/responses.go) 和 [Provider 测试](../../internal/provider/openai/provider_test.go)。协议参考 [Chat 流事件](https://developers.openai.com/api/reference/resources/chat/subresources/completions/streaming-events) 和 [Responses 流事件](https://developers.openai.com/api/reference/resources/responses/streaming-events)。

### Responses 托管工具

| 问题与触发条件 | 处理结果 |
| --- | --- |
| Agent 自动加入的 `web_search` 只有工具类型，按类型去重时会跳过用户配置，导致 `filters.allowed_domains` 等限制丢失 | 合并同类型搜索工具时使用配置中的完整描述，保留域名过滤等参数。 |
| 多个远程 MCP server 的工具类型都是 `mcp`，按类型去重只保留第一个 | 按配置顺序将各 server 的工具描述加入请求，保留各自的 `server_label`。 |
| 上游已发出托管调用事件，但在首段文本或推理到达前断流，自动重发可能重复执行远端操作 | Provider 将已识别的托管工具 `output_item.added` 或 `output_item.done` 计为可见输出。Agent Core 收到对应事件后若遇到流错误，会终止本次运行并报告执行结果不确定。此保护以本地已收到调用事件为前提。 |
| 远程 MCP 默认使用 `require_approval: always`，上游可能返回 `mcp_approval_request` | **部分处理。** 流式解析会明确报告审批续跑不可用。仍需将审批请求接入 Runtime 的 `DecisionService`，并用原请求 ID 回传用户的批准或拒绝决定（`mcp_approval_response`）。 |

工具合并见 [Responses 配置](../../internal/provider/openai/responses_config.go)，断流处理见 [Responses 流解析](../../internal/provider/openai/responses.go) 和 [Agent Core](../../internal/agent/agent.go)，审批错误见 [Responses 编解码](../../internal/provider/openai/responses_codec.go)。

本轮使用 Go 1.27.0 验证了 `./internal/provider/openai`、`./internal/agent` 和 `./internal/architecture`，均通过。新增回归用例检查搜索参数与两个 MCP server 同时保留，以及收到 `mcp_call` 后遇到 EOF 时解析器返回可见输出标记和 `io.ErrUnexpectedEOF`。[托管工具回归测试](../../internal/provider/openai/hosted_merge_test.go)

## 验证范围

使用 Go 1.27.0 运行了以下包的测试，均通过。

```sh
go test ./internal/provider/anthropic ./internal/provider/openai ./internal/agent ./internal/architecture ./agent
```

流协议回归使用模拟上游覆盖截断、终态和内容回传。真实 Anthropic、OpenAI 端点及第三方兼容网关的线上行为尚未联调验证。
