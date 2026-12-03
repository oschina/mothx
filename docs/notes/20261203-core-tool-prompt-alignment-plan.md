# Core 工具签名与系统提示词优化方案

- 日期：2026-12-03
- 状态：阶段 1–3 已实施，阶段 4 暂缓（2026-12-03）
- 对比对象：`/home/free/src/pi`
- MothX 范围：`internal/agent/system_prompt.go`、`internal/agent/agent.go`、`internal/tools/`
- pi 范围：`packages/coding-agent/src/core/system-prompt.ts`、`packages/coding-agent/src/core/agent-session.ts`、`packages/coding-agent/src/core/tools/`
- 目标：借鉴 pi 的可维护性和参数表达力，但不引入第二套 Agent Core、工具执行路径或提示词生命周期。

## 1. 背景与结论

当前 MothX 已经完成一轮系统提示词安全修订：补充项目上下文信任边界、修正 YOLO 权限表述，并让工具指引随 PLAN/OS 模式变化。本文讨论的是后续结构性优化，不重复这些已完成的修改。

与 pi 相比，两边 Core 的现状如下：

- `edit`、`write` 的模型侧参数基本一致，无需为了对齐而修改。
- `read`、`bash` 的公共参数兼容，MothX 另有图像控制、异步任务等增强能力。
- `grep`、`find`、`ls` 的参数名、数量和部分语义不同，不能直接互换模型生成的调用。
- pi 的系统提示词是命名 section 的结构化状态，可单独替换和增量 diff。
- MothX 的系统提示词是构建时冻结的单字符串，请求之间保持稳定，有利于 prompt cache。
- MothX 的模式权限、Expert、Workflow、Sub-Agent、工具并发协议比 pi 的默认提示词更丰富，不应为了“对齐”而删除。

建议采用“保留 MothX 语义和冻结生命周期，吸收 pi 的结构化渲染与边界表达”的方向，分阶段实施。

## 2. 目标与非目标

### 2.1 目标

1. 将系统提示词内部拆分为可测试的命名 section，但保持对外最终字符串和冻结时机不变。
2. 为项目规则、项目上下文、Skill 等内容增加明确定界，降低伪造章节和提示词注入风险。
3. 对工具规则做统一 trim、去空、去重，减少重复和后续漂移。
4. 为 `ls` 增加可选结果上限，避免大目录导致上下文膨胀。
5. 评估增强 `grep` 的过滤和上下文能力，同时保持现有调用兼容。
6. 明确哪些 pi 能力可以后续借鉴，哪些不应引入。

### 2.2 非目标

- 不复制 pi 的 Agent Core、Session 或工具执行生命周期。
- 不新增适配器本地提示词或工具参数转换层。
- 不直接取消 MothX 的冻结系统提示词。
- 不改变 YOLO/PLAN/AGENT/OS 的权限和默认模式语义。
- 不改变 `bash` 的默认超时、异步 Job 或沙箱策略。
- 不在本方案中重写 `read` 的图像处理管线。
- 不把 pi 参数原样移植到 MothX，尤其是 `grep`、`find` 的兼容别名。

## 3. 工具签名比对基线

| 工具 | MothX 当前参数 | pi 当前参数 | 判断 |
|---|---|---|---|
| `read` | `path`、`offset`、`limit`、`imageMode`、`maxLongEdge`、`crop` | `path`、`offset`、`limit` | MothX 为超集，保留现状 |
| `bash` | `command`、`timeout`、`async` | `command`、`timeout` | 公共参数兼容，执行语义不同，保留现状 |
| `edit` | `path`、`edits[].oldText`、`edits[].newText` | 同左 | 无需改动 |
| `write` | `path`、`content` | 同左 | 无需改动 |
| `grep` | `pattern`、`path`、`include`、`maxResults` | `pattern`、`path`、`glob`、`ignoreCase`、`literal`、`context`、`limit` | 仅 `pattern/path` 直接兼容 |
| `find` | `pattern`、`path`、`maxDepth`、`maxResults` | `pattern`、`path`、`limit` | MothX 多深度控制，数量参数不同 |
| `ls` | `path` | `path`、`limit` | pi 更稳健，建议吸收 `limit` |
| `powershell` | 无独立工具 | `command`、`timeout` | 平台策略差异，不纳入本次工具改造 |

补充语义差异：

- 两边 `read` 文本默认上限均为 2000 行或 50KB。
- pi 的 `bash` 默认无工具级超时；MothX 默认 45 秒、最大 600 秒，并支持 `async`。
- MothX `ls` 默认隐藏点文件；pi 明确包含点文件。
- MothX `find` 默认最多 100 条；pi 默认最多 1000 条。
- pi 的 `grep` 支持上下文行、大小写和字面搜索；MothX 当前支持正则失败后自动降级为字面搜索。

## 4. 系统提示词结构化方案

### 4.1 现状

MothX 在 `internal/agent/system_prompt.go` 中按固定顺序拼接一个字符串，并在 `internal/agent/agent.go:546-601` 构建冻结快照。当前顺序为：

```text
identity / environment
mode
available tools
tool execution protocol
tool selection rules
guidelines
sub-agent / delegation / workflow
project rules
expert identity
expert roster
project context
authored trailer
```

pi 在 `system-prompt.ts:128-191` 中生成命名 section，并在 `agent-session.ts:1820-1871` 中按 section diff。它默认包含：

```text
preamble
tools
rules
docs
addendum（可选）
project_context（可选）
skills（可选）
cwd
custom sections（可选）
```

### 4.2 推荐设计：内部 section 化，外部仍冻结

在 `internal/agent` 内增加内部 section 模型，不改变现有 `BuildSystemPrompt()` 和 `BuildSystemPromptWithOptions()` 的调用签名。

建议形态：

```go
type systemPromptSection struct {
    Name    string
    Content string
}
```

构建流程改为：

```text
options
  -> buildSystemPromptSections()
  -> renderSystemPromptSections()
  -> frozenSystemPrompt
```

约束：

1. 现有两个 `BuildSystemPrompt*` 函数继续返回完整字符串，避免大范围修改调用方。
2. `buildFrozenPrompt()` 仍然只在 Agent 构建时调用一次。
3. 每次请求仍使用 `frozenSystemPrompt`，不引入运行中动态 diff。
4. section 顺序集中定义，测试直接断言顺序和内容归属。
5. 每个 section 使用稳定标签，例如 `<mothx_mode>`、`<mothx_tools>`、`<mothx_project_rules>`。
6. 不使用覆盖所有 section 的根标签，确保 `Authored` trailer 仍然是最终文本，保持现有契约。
7. section 内容中的 `<`、`>`、`&` 必须转义；标签属性中的路径也必须转义。

### 4.3 项目上下文渲染

第一步先将已有 `ruleContent` 和 `extraContext` 分别放入：

```xml
<mothx_project_rules>
...信任边界声明...
...项目规则...
</mothx_project_rules>

<mothx_project_context>
...信任边界声明...
...项目上下文和 Skill...
</mothx_project_context>
```

第二步再评估是否进一步渲染为带路径的独立块：

```xml
<mothx_project_context>
  <project_instructions path="...">...</project_instructions>
</mothx_project_context>
```

第二步需要 Runtime 向 Core 传递结构化上下文来源，而不是继续依赖已拼接的字符串。因此不与第一步捆绑实施，避免为了文档美观扩大输入契约改动。

注意：pi 当前直接插入 `path` 和内容，没有转义闭合标签。MothX 实现时必须处理这一点，不能照搬。

### 4.4 规则去重

在 `buildGuidelines()` 或 section 构建阶段统一执行：

- `strings.TrimSpace`
- 丢弃空规则
- 按规范化后的完整文本去重
- 保持首次出现顺序

工具规则、模式规则和通用规则都进入同一规范化流程。去重不应改变规则优先级，也不应把语义相近但文字不同的规则强行合并。

### 4.5 暂不实施的动态刷新

pi 的 section diff 依赖它的 system message、transcript 重放、工具 loadout 和扩展生命周期。MothX 如果直接在 Run 中刷新提示词，会改变冻结快照与工具声明的一致性，并影响 prompt cache。

本方案不建议首期实施。若未来需要，只在 Runtime 重建 Agent 的边界重新生成冻结提示词，不在单次 Run 中热更新。

## 5. 工具优化方案

### 5.1 P1：为 `ls` 增加 `limit`

建议 schema：

```json
{
  "type": "object",
  "properties": {
    "path": { "type": "string" },
    "limit": {
      "type": "integer",
      "minimum": 1,
      "description": "Maximum number of entries to return (default 500)"
    }
  }
}
```

语义建议：

- 未传 `limit`：默认 500。
- 显式传正整数：最多返回该数量。
- `0`、负数、非整数：返回参数错误，不静默忽略。
- 达到上限时在结果末尾追加明确的截断提示。
- 保持当前点文件过滤、排序和大小显示行为，不在本项中改变。
- 只限制返回条目数，不限制底层目录读取；若目录极大，再评估流式读取。

兼容性：现有只传 `path` 的调用保持签名兼容；超过 500 个可见条目时会截断并提示，需要完整列表时显式传入更大的 `limit`。

### 5.2 P2：增强 `grep`，保留 MothX 参数名

建议新增：

```text
glob          可选，文件过滤表达式
ignoreCase    可选，大小写不敏感
literal       可选，强制字面搜索
context       可选，匹配前后上下文行数
```

保留：

```text
pattern
path
include
maxResults
```

不新增 pi 的 `limit` 别名，继续使用 `maxResults` 作为数量参数。若未来跨 Core 复用，应在调用转换层映射 `limit -> maxResults`，不在 MothX schema 中同时维护两个同义参数。

`include` 与 `glob` 的处理需要评审时定案：

- 推荐：`glob` 优先；两者同时出现时忽略 `include`，并在工具结果或测试中明确该行为。
- 或首期不新增 `glob`，仅增加 `ignoreCase/literal/context`，避免引入同义过滤参数。

执行语义：

- 保持当前“非法正则自动降级字面搜索”的兼容行为。
- 新增 `literal=true` 时直接按字面搜索，不尝试正则。
- `context` 需要设置合理上限，避免单个调用返回过大内容。
- 继续受现有输出字节上限约束。

### 5.3 暂不修改

- `read`：保留 MothX 的图像增强参数。
- `bash`：保留 `async`、超时和 Job 语义。
- `edit`、`write`：已经对齐。
- `find`：MothX 的 `maxDepth` 是有价值能力，不为统一参数名而删除。
- `powershell`：作为独立平台策略后续评估，不混入本次 Core 工具对齐。

## 6. 分阶段实施建议

### 阶段 0：已完成的安全基线

- 项目上下文信任边界。
- YOLO 权限表述。
- PLAN/OS 模式化工具指引。

本文不再重复这些工作。

### 阶段 1：提示词 section 化与规则去重

改动范围：

- `internal/agent/system_prompt.go`
- `internal/agent/agent_test.go`
- 必要时调整 `expert_prompt_test.go`

交付：

- 内部 section 构建与渲染。
- 项目规则和上下文标签化、转义。
- 规则去重。
- 冻结快照机制不变。
- `Authored` trailer 仍为最终文本。

验收：

- 最终提示词在无转义内容时保持可读。
- 含 `<`、`>`、`&` 的内容不会逃逸 section。
- 所有既有提示词测试通过。
- 增加顺序、转义、去重和冻结行为测试。

### 阶段 2：`ls.limit`

改动范围：

- `internal/tools/ls.go`
- `internal/tools/tools_test.go` 或新增 focused test

验收：

- 默认 500。
- 自定义上限生效。
- 非法值报错。
- 截断提示清晰。
- 旧调用保持兼容。

### 阶段 3：`grep` 表达力增强

改动范围：

- `internal/tools/grep.go`
- `internal/tools/tools_test.go`

验收：

- 新增参数按声明工作。
- 旧 `include/maxResults` 调用保持兼容。
- 正则降级行为不回归。
- 上下文行和总输出均受限。

### 阶段 4：带路径的项目上下文与动态刷新评估

本阶段只做设计验证，不默认实施：

- Runtime 如何提供结构化上下文来源。
- 是否需要在 Agent 重建边界刷新冻结提示词。
- 对 prompt cache、Expert 切换、Skill 热更新的影响。
- 是否需要跨入口 contract test。

## 7. 测试计划

### 7.1 系统提示词

- section 顺序与现有组装顺序一致。
- PLAN/OS 不出现不可用工具指引。
- YOLO 不承诺绕过安全策略。
- 项目规则和上下文位于各自信任边界声明之后。
- 特殊字符不会破坏标签结构。
- 重复规则只出现一次。
- `Authored` trailer 仍为最终文本。
- Agent 构建后，修改输入字符串或资源不会改变冻结提示词。

### 7.2 工具

- `ls` 默认值、自定义值、非法值、截断行为。
- `grep` 新增参数与旧参数组合。
- `grep` 输出字节上限仍然生效。
- 工具描述、schema 和执行逻辑保持一致。
- 现有工具注册和模式过滤测试通过。

### 7.3 建议命令

```bash
go test ./internal/agent -count=1
go test ./internal/tools -count=1
go test ./internal/architecture -count=1
git diff --check
```

若阶段 3 改变业务执行路径，再运行相关 Agent 集成测试；本方案不要求首期执行全量测试。

## 8. 风险与权衡

| 风险 | 说明 | 缓解 |
|---|---|---|
| 提示词缓存失效 | section 标签化会改变系统提示词文本 | 作为一次明确版本变化接受；实施后保持冻结，不逐轮变动 |
| XML 转义影响可读性 | 内容中的特殊字符会变成实体 | 使用标准 XML 转义；测试同时覆盖渲染和模型可见文本 |
| 规则去重改变顺序 | 不同来源可能产生相同规则 | 只做完全文本去重，保留首次出现位置 |
| `grep` 参数膨胀 | 新增能力增加模型选择成本 | 分阶段实施；先评审是否需要 `glob` |
| `ls.limit` 与现有输出假设冲突 | 调用方可能依赖完整目录 | 默认 500 并提供截断提示；搜索调用方后再定默认值 |
| 跨 Core 对齐变成持续负担 | pi 和 MothX 会继续独立演进 | 对齐目标限定为“清晰、可转换”，不是 schema 完全相同 |

## 9. 已确定的决策

1. 首期只做 section 化、XML 边界和规则去重，不引入动态刷新。
2. 接受 section 标签化带来的一次性 prompt cache 变化。
3. `ls.limit` 默认值采用 500。
4. `grep` 首期新增 `glob`，并规定其优先于 `include`。
5. 不为跨 Core 对齐增加 `limit` 等同义别名。
6. 带路径的项目上下文放到后续阶段，避免扩大 Runtime 输入契约改动。

## 10. 推荐结论

建议优先实施阶段 1 和阶段 2：

- 阶段 1 改善 Core 提示词的可维护性、边界清晰度和测试能力，且不改变冻结生命周期。
- 阶段 2 成本低、收益直接，能避免 `ls` 输出失控。
- 阶段 3 有价值，但应先确定 `glob/include` 的兼容策略。
- 不建议首期引入 pi 的动态提示词 diff、独立 PowerShell 工具或工具 schema 全量对齐。

第 10 节为原推荐结论，最终实施范围与结果以第 11 节为准。

## 11. 实施记录（2026-12-03）

已按推荐路径完成阶段 1–3：

- 系统提示词内部改为命名 section，并统一 XML 转义；最终字符串仍在 Agent 构建时冻结。
- 工具列表与 Guidelines 的 bullet 规则统一 trim、去空、去重。
- `ls` 新增可选 `limit`，默认 500，非法值返回错误，截断时输出提示。
- `grep` 新增 `glob`、`ignoreCase`、`literal`、`context`；`glob` 优先于 `include`，`context` 上限 20，`maxResults` 只统计匹配行。
- 增加 section 顺序、转义、去重、冻结快照，以及 `ls`/`grep` 新参数和兼容行为测试。
- Review 后修复空 guideline 过滤、超大整数 `limit` 转换，以及单行/上下文超过字节上限时的空截断输出。
- 新增提示词 section/转义/去重、工具 schema、整数边界、嵌套 glob、上下文计数和字节上限单元测试。
- 新增 4 个 fuzz 目标，并将 `internal/agent`、`internal/tools` 加入 `make fuzz`。
- Fuzz 发现第三方 `go-ripgrep` 在非法 UTF-8 内容上可能 panic；当前在搜索边界将 panic 转为错误，保留失败 corpus 作为回归种子。

阶段 4（带路径的项目上下文、动态刷新评估）暂缓实施。

验证命令：

```bash
go vet ./internal/agent ./internal/tools
go test -race ./internal/tools -count=1
go test ./internal/agent ./internal/tools ./internal/architecture -count=1
go test ./internal/agent -run='^$' -fuzz=. -fuzztime=5s
go test ./internal/tools -run='^$' -fuzz=. -fuzztime=5s
git diff --check
```

验证结果：vet、tools race test、三个包的完整测试、两个包的 fuzz 短时运行及 `git diff --check` 均通过。
