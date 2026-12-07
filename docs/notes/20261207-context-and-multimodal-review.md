# 上下文管理与多模态输入审查（2026-12-07）

## 上下文压缩与恢复

| 触发条件 | 修复后的行为 |
| --- | --- |
| 请求超窗后，用户取消摘要生成，或摘要请求因鉴权等原因失败 | 保留会话历史。仅当摘要请求本身也超窗时，才进入可能丢弃旧消息的截断路径。 |
| 压缩后保留的第一条消息是临时续写指令，没有持久化 ID | 从保留区向后查找第一条有持久化 ID 的消息，作为回放起点。重开会话后仍能看到摘要未覆盖的回复。 |
| 工具执行期间超窗，从助手的工具调用开始截断会丢掉当前用户指令 | 截断边界最晚到最近一条真实用户消息。无法再移除旧轮次时，尝试缩减工具输出，并保留用户约束及工具调用与结果的对应关系。 |
| 最后一次逻辑迭代在本地预算检查时发现超窗 | 压缩恢复后的重发沿用当前迭代，与供应商报告超窗时的重试行为一致。 |

实现与回归用例见 [上下文恢复](../../internal/agent/agent_context.go)、[Agent 主循环](../../internal/agent/agent.go) 和 [Agent 测试](../../internal/agent/agent_test.go)。

## 多模态输入与历史回放

| 触发条件 | 修复后的行为 |
| --- | --- |
| 音视频附件在接收后、内联发送前被替换 | Runtime 在受限输入目录中打开文件，按记录的大小限量读取，并校验文件类型、长度和 SHA-256。校验失败即返回错误，同长度替换也能检出。 |
| 向 OpenAI Chat 或 DashScope 发送内联音频 | OpenAI Chat 的 `input_audio.data` 使用原始 Base64 字符串，DashScope 使用带 MIME 类型的 data URL。 |
| 含图片的会话切换到纯文本模型 | 构造请求时将历史图片替换为文字说明，预算检查也使用这份请求。原始历史保留图片，切回视觉模型后可以继续使用。 |
| 供应商拒绝图文混合消息中的图片 | 重试请求保留原有文字，并将图片移除原因加入富内容文本块，供应商序列化时会带上这段说明。 |
| 多段音视频进入同一上下文 | 每个媒体块按载荷大小独立估算并累加。当前每 KiB 估算 1 token，向上取整，每块至少 64 token。实际消耗取决于媒体时长、编码和供应商。 |

实现见 [Runtime 输入读取](../../internal/agentruntime/input_materializer.go)、[OpenAI Chat 序列化](../../internal/provider/openai/provider.go)、[请求内容处理](../../internal/agent/agent_context.go) 和 [token 估算](../../internal/context/tokenizer.go)。

## 验证范围

两轮修复中，以下六个包的完整测试均已通过。供应商编码使用本地测试验证，未调用真实供应商端点。

```sh
go test ./internal/agent ./internal/agentruntime ./internal/context \
  ./internal/provider ./internal/provider/openai ./internal/architecture -count=1
```

跨入口用例使用 TUI、CLI、WebUI/API、ACP 和消息渠道五种来源，检查同一音频产生一致的媒体块，并验证文件变化后 Runtime 拒绝构造请求。[输入契约测试](../../internal/agentruntime/input_test.go)
