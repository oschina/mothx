# 更新日志（当前版本）

本文件仅记录**当前版本**的变更。所有版本的完整历史见 [docs/zh/changelog.md](zh/changelog.md)。

## v1.3.109

### 💥 行为变更

- **Desktop（Electron）已弃用，MothX Native 成为主力桌面客户端。** `desktop-release.yml` 不再随版本 tag 自动运行，仅保留手动兼容构建桥，且不能再把 release 标记为 latest；`native-release.yml` 是桌面产物的唯一自动发布入口（Linux 二进制/deb/tar.gz/PKGBUILD、macOS dmg、Windows exe/setup）。根 Makefile help 将 Native 置前并把 Desktop targets 标记为弃用。新增双语指南（`docs/en/native.md`、`docs/zh/native.md`）覆盖安装、功能面与迁移；`desktop.md` 带弃用横幅与明确移除条件（完整一个发布周期不发布 Desktop 产物且无需手动兼容构建后删除 `desktop/` 及其入口）。没有任何权威数据需要搬移：会话、转录与配置都在共享 Runtime 中，Desktop 用户换壳即可，无需迁移。

### ✨ 新功能

- **Router 的 ACP profile 现在可以设置外部 worker 的默认模型。** `acpAgents` 新增可选 `model` 字段，由 Runtime 在创建远程 worker session 时应用。MothX 优先使用标准 ACP `configOptions` 的 model 选项（`category: "model"`）；只有当 worker 不提供现代选项时，才回退到已废弃的 `models`/`session/set_model` 协议。`model` 留空时保留第三方 Agent 自己的默认行为。若配置的模型不在 worker 提供列表中，委派会带着可用模型列表失败，而不是静默使用其他模型；恢复会话时若 Agent 不返回选项列表，则沿用其已保存的选择。该模型可从 TUI `/router` 面板、WebUI Router Worker 设置与 Desktop Router Workers 编辑，并投影在共享 Runtime 目录中。
- **Router 收敛为单一 worker 管理签名，并新增 loopback MCP bridge。** Router 模式只注册一个工具 `delegate_worker_mgr`，其 `delegate`/`spawn`/`status`/`list`/`send`/`wait`/`destroy`/`integrate`/`answer` action 覆盖完整的外部 ACP worker 生命周期；本地 `delegate_subagent` 与 `subagent_*` 工具不再出现在 Router，也不再广告 Router 专用字段。本地 stdio worker 可在 `session/new|load|resume` 收到一个名为 `mothx-worker` 的 MCP server，使用仅存内存的 per-child bearer token 鉴权；唯一工具 `worker_mgr` 支持 `context`、`report`（notice/progress/finding）与 `ask`（durable `DecisionQuestion`，由 lead 通过 `delegate_worker_mgr(action=answer)` 回答），并有 body 上限、每 child 限流、dedupe key 与会话私有的 JSONL 证据（`worker-messages/<sessionId>/worker_messages.jsonl`，随会话删除）。finding 以 `[WORKER_FINDING]` 进入 lead 上下文并可唤醒空闲 lead；notice/progress 永不进入。bridge 惰性绑定 `tcp4 127.0.0.1:0`，不使用 stdio/SSE/public URL，以 `mcpBridge=unavailable|unreachable|disabled` 投影且不阻塞任务（bridge 注册或 listener 启动失败时同样降级），并在会话 shutdown 时撤销 token。token 的生命周期是 worker 的 remote session，而不是单个 turn：turn 结束后的 bridge 调用返回 `child_terminal` MCP tool error，下一次 `send` 会重新启用同一凭证；destroy/close、会话 shutdown 或进程退出时撤销。`delegate_worker_mgr` 的描述会发布由同一解析状态生成的简短能力摘要（report/ask、attachments、write、terminal、resume），并说明 bridge 不可用的原因。 worker 活动在 TUI `/router` 面板、ACP `mothx/worker/messages`、WebUI `GET /api/sessions/<id>/router` 与 Desktop Router composer 中只读投影；只有 lead 能回答问题。Profile 的 `driver`、`mcpBridge` 与 `capabilityOverrides` 可在 TUI 面板、WebUI 的 Router Worker 设置（`PATCH /api/acp/profiles`）与 Desktop 的 Router Workers 设置（`mothx/manage/acp/profiles/patch`）中编辑。`mothx doctor` 现在还会验证 listener 在最后一个 token 撤销后关闭。详见 `docs/zh/tools.md` 与 `docs/zh/configuration.md`。

- **MothX Native 支持从其他应用拖拽文件到 Composer 作为附件。** 把图片、视频、音频或文档拖到窗口任意位置（或直接拖到 Composer 上，拖入时 Composer 会高亮）都会走与文件选择器相同的 Native 附件入口：工作区内文件以 `resource_link` 发送，工作区外文件与剪贴板图片在请求预算内内嵌，重复附件自动忽略。文件夹会被拒绝而不是被遍历，因为展开任意目录可能把密钥、点文件或用户从未选择的文件带入上下文；请打开文件夹后只拖入需要的文件。两个同名文件会保留最短的区分路径后缀（例如 `a/foo.jpg` 与 `b/foo.jpg`），让 prompt 与附件 chip 都保留裸文件名会丢失的路径信息；之后拖入的文件产生重名时，也会同步重命名之前的附件，移除冲突后恢复裸文件名。
- **MothX Native 的所有浮窗共享非线性弹出动画与 Backdrop Filter。** 所有绘制的对话框、计划进度悬浮窗以及弹出/上下文菜单（包括输入区的附加菜单）都以非线性弹簧从略大的尺寸落回原位，关闭时直接缩小；对话框与菜单使用模糊加半透明着色的 Backdrop Filter 代替不透明底色，模态遮罩在面板缩放时独立淡入淡出。
- **MothX Native 的项目分支现在以非线性弹簧展开和收起。** 点击侧栏项目时，会话分支的高度由临界阻尼弹簧驱动，内容随进度裁切并淡入，下方任务树平滑让位；箭头沿同一进度旋转四分之一圈，不再瞬间换成另一个图标。展开状态仍是 Native 的显示偏好，弹簧在系统减少动效偏好下直接到位。
- **MothX Native 的侧栏与任务监控栏现在以弹簧动画改变宽度。** 展开/收起侧栏时，左侧列在 220 与 52 DIP 之间由临界阻尼弹簧驱动，工作区表面跟随平滑让位；全宽侧栏内容随裁切逐步揭示，收起时再淡出交给图标栏，不再出现空白条或瞬间切换。右侧任务监控 Dock 收起时同样先滑出再离场。系统要求减少动效时弹簧直接到位。
- **MothX Native 的设置页切换现在带有滑动选中与内容过渡。** 设置左侧“分类/条目”两栏的选中底片改为单一弹簧滑动的指示块，图标与文字随指示块移动渐变强调色，不再瞬间换行高亮；切换分类时条目栏的新列表同步淡入，右侧详情面板按所选条目的上下方向滑入并淡入，切换条目只动详情面板。主侧栏 tab 的页面切换也按点击方向滑入 10 DIP 并从 0.88 淡入。系统要求减少动效时直接到位。

- **新增 Gitee/Moark 模型：`hy4`**
  - 在 `gitee` 与 `moark` 供应商中新增 `hy4`：推理模型，1M 上下文，仅文本输入，使用 `deepseek-v4.1` 推理强度档位，不发送默认 max_tokens。

- **新增 Gitee/Moark 模型：`step-5`**
  - 在 `gitee` 与 `moark` 供应商中新增 `step-5`：阶跃星辰旗舰推理模型，支持 1M tokens 上下文、64K 最大输出以及文本+图片+视频输入。思考强度通过已验证的 `reasoning_effort` 参数使用 StepFun 官方 `low`/`medium`/`high`/`xhigh`/`max` 档位（MothX 的 `minimal` 映射为 `low`）；Step 5 始终思考，显式 off 会保留服务端默认开启状态。

- **小米 MiMo Token Plan 新增模型：`mimo-v2.6-pro-ultraspeed`**
  - 三个 MiMo Token Plan 渠道（`xiaomi-token-plan-ams`、`xiaomi-token-plan-cn`、`xiaomi-token-plan-sgp`）均新增 `mimo-v2.6-pro-ultraspeed`，作为 `mimo-v2.6-pro` 的极速版本，保持 1M tokens 上下文窗口、128K tokens 最大输出、思考（reasoning）与多模态（`text,image`）输入。

- **火山引擎新增模型：`deepseek-v4.1-flash-economy`**
  - `volcengine`、`volcengine-agentplan`、`volcengine-codingplan` 三个火山引擎渠道均新增 `deepseek-v4.1-flash-economy`，支持思考、1M 上下文窗口与文本/图片输入；标准版 MaxTokens 为 262K，两个套餐版为 100K。

- **火山引擎新增模型：`glm-5.4`**
  - `volcengine`、`volcengine-agentplan`、`volcengine-codingplan` 三个火山引擎渠道均新增 `glm-5.4`，支持思考、1M 上下文窗口与文本/图片输入；默认不发送 max_tokens，使用供应商默认值。

- **Gitee/Moark 新增模型：`glm-5.4`**
  - `gitee` 与 `moark` 供应商均新增 `glm-5.4`：推理模型，1M 上下文窗口，支持文本与图片输入，最大输出 131,072 tokens。

- **Gitee/Moark 新增模型：`mimo-v2.6-pro-ultraspeed`**
  - `gitee` 与 `moark` 供应商均新增 `mimo-v2.6-pro-ultraspeed`，作为 `mimo-v2.6-pro` 的极速版本，保持 1M tokens 上下文窗口、128K tokens 最大输出、思考（reasoning）与多模态（`text,image`）输入。

- **腾讯云套餐现在只提供 `hy4` 与 `hy4-flash`。**
  - `tencent-hy-plan` 与 `tencent-hy-plan-anthropic` 预设现在列出 `hy4` 与 `hy4-flash`，不再提供 `hy3`。`hy4` 仅支持文本，`hy4-flash` 支持文本与图片；两者均支持推理，上下文为 1M，并保留 65,536 输出上限。

- **阿里云百炼 Token Plan 预设改用千问 AI 端点并刷新模型目录。**
  - `alibaba-token-plan` 现在使用 `https://token-plan.maas.qianwenaiapi.com/compatible-mode/v1`，提供 `auto`、`qwen4-max`、`qwen3.8-max`、`qwen3.8-flash`、`deepseek-v4.1-flash-1017`、`deepseek-v4.1-flash` 与 `glm-5.3`，替换原先的 Qwen/Kimi/DeepSeek/GLM/MiniMax 列表。Qwen 与 DeepSeek 条目支持文本与图片输入、1M 上下文；`qwen4-max` 使用原生 Qwen 思考开关；`glm-5.3` 保留 131,072 输出上限。内置 `bailian` 厂商适配器也会自动识别新域名。

- **DeepSeek 会话可以使用原生会话标题。** 当解析后的供应商指向 `api.deepseek.com` 时，尚无标题的会话在第一次模型请求中会启用 DeepSeek 的内联 `title` 扩展，覆盖 Chat Completions、Responses 与 Anthropic Messages 三种协议。Agent Core 捕获响应中的标题；若拒答或出错导致没有标题，则回退到首条用户消息。共享 Runtime 只会将它持久化为一次 `auto` 会话标题。Serve 会发布 `title_updated`；TUI、CLI、WebUI/API、ACP/Desktop、渠道与公共 SDK 都复用同一条 Runtime 路径，因此没有任何适配器新增第二套标题请求或生成器。对于不支持该扩展的供应商，Serve 仍使用原有的独立标题请求。

- **MothX Native 补齐剩余 Desktop parity 缺口并修复背景图层顺序。** Native 现在把 canonical `subagent` 生命周期事件投影为内联子代理卡、按会话的实时名册（上限 200、保留运行中子代理）与头部运行中/总数计数和失败红点，并在 terminal 事件与会话加载后重读权威 `mothx/subagent/list`；后台团队继续写入各自缓存会话。计划携带 Runtime 的 `mothx.dev` 标题/备注进入侧栏、卡片与导出；折叠的流式思考显示紧凑 live 尾部预览；工具文本/diff 入库按 Desktop 口径截断（20k/40k 字符）。外观新增全应用/仅首页背景作用域与可读的主题 veil、启动 quick-start 私有草稿目录与 Composer 工作区菜单中的最近目录历史、用户所选运行时二进制启动/初始化失败时自动回滚。在繁忙照片感背景上的验收渲染发现并修复了 paint-order bug（MyGo 默认把 absolute 子节点画在 flow 兄弟之上，背景层曾遮住整个外壳）；负 ZIndex 分层加像素探针与无头回归现在固定两种主题、两种作用域下图片/veil/外壳的顺序。
- **MothX Native 对齐 Desktop 的新任务目录契约并补全 elicitation form。** 新任务草稿不再继承上一个目录：保持未设置直到原生选择器（或 worktree 动作）提供目录；创建时询问一次、发送时若仍未设置再问一次，取消则保留草稿而不是发往未知 cwd；启动 quick-start 私有目录仍是唯一免询问默认。草稿没有目录期间，供应商/模型菜单从 `mothx/manage/providers/list` 投影（已配置供应商优先、保持目录顺序、草稿 > 现有 > 默认偏好），因为 `draft-config-options` 需要 cwd。多 property 的 `elicitation/create` schema 现在按 property 渲染输入/枚举字段，并以 property 名 keyed content 应答；单 property 与 replay 的对象 enum schema 继续可用，空 form 走 decline。

### ♻️ Runtime 与架构

- **启动时的 SQLite 完整性检查不再阻塞大体积会话库。** `internal/db` 此前在数据库可用之前同步执行 `PRAGMA quick_check`，在大库上这段扫描主导了启动耗时：一个 1.24 GB 的 `sessions.db` 会让 `mothx acp` 约 17 秒才响应 `initialize`，其中几乎全部时间都在重新校验 trigram 搜索索引。现在打开数据库最多等待结论 1 秒，超时后检查转入后台继续，同一个库的启动降到约 1 秒。结论本身没有变化：失效的二级索引会被重建，表数据损坏永远不会被自动修改，`MOTHX_SQLITE_QUICK_CHECK=sync` 恢复完全阻塞的检查（`async` 完全不等待，`off` 仍然跳过）。由于后台得出的结论无法再让打开失败，它改为被报告出来：TUI 显示提示，一次性命令打印到 stderr，ACP 发送附加的 `mothx/database/integrity` 通知（特性键 `databaseIntegrity`），Native 对数据损坏和未能重建的索引在对话中显示系统行。检查尚未出结论时失败的 schema 迁移会先等结论，因此损坏的数据库会让打开失败，而不是被备份后重建成空库；关闭连接会中断检查而不是等待它。

- **ACP worker 能力改为类型化解析模型。** `internal/agentruntime/workerdriver` 拥有 `WorkerCapabilities`、显式 `generic-acp` adapter 与 profile ∩ advertised ∩ policy 解析器；业务代码读取能力而不是探测原始 `agentCapabilities` map。Profile 新增可选 `driver`、`mcpBridge` 与只能收紧的 `capabilityOverrides`。解析结果、降级原因与 bridge 状态写入 `session_child_runs`（migration 58）并投影到 child metadata。`mothx doctor` 检查 loopback `tcp4` 可绑定性与 profile driver/bridge/override 合法性；`internal/architecture` 守护 workerdriver 叶子边界并禁止业务代码按 driver 身份分支。2026-11-10 的真实 interop 使用 OpenCode 2.0.16 与 codex-acp 0.16.0 验证了 loopback bridge（OpenCode 写入了真实 `worker_mgr` finding，codex-acp 完成了 MCP handshake）；两者均可由 `generic-acp` 描述，因此没有新增未经验证的 flavor。

### 🐛 问题修复

- **MothX Native 连续切换多个会话后界面恢复响应，不再整窗卡死。** 侧栏的「未归类」与项目分支会在每一帧检查自己是否需要首屏分页，而失败（例如 ACP 子进程尚未连上、已退出或请求被拒）只清除了 loading 标记、保留 `Loaded=false`：于是下一帧又发一次请求，失败回包再重绘一帧，形成逐帧自我重触发的重绘风暴，主线程被持续占满，窗口看起来就是“卡死”。现在一次失败对该分支是终止状态（保留错误文案供显示，和转录更早消息的失败处理一致），自动补齐不会再重试；分支内出现「重试」按钮作为唯一的显式恢复入口，重试会保留已加载的行、只重取失败的那一页。

- **MothX Native 滚动到转录顶部时自动加载更早消息。** 移除了「加载更早消息」按钮：滚动到已加载的第一行就会自动请求 Runtime 的下一页历史，虚拟化且带 key 的列表在页面前插时保持正在阅读的行不动。一次滚动只加载一页（短于视口的转录会继续补齐直到覆盖视口），已加载的页面会保留在转录中，不再因 300 条渲染窗口而被裁掉；唯一保留的翻页 UI 是请求在途时的一行淡色「正在加载更早消息…」。分页失败后不会再因短转录自动补齐而逐帧重试：失败会关闭自动加载并显示重试入口，只有显式重试或先滚动离开顶部再回来才会再次请求；ACP Client 不存在时同样会关闭自动加载，而不是逐帧重触发；响应返回未前进的 cursor 会被视为历史已结束。切换会话后才返回的分页响应会清理该会话缓存的 loading 状态，切回来时不会永久停在加载中。

- **MothX Native 新任务草稿选定的模型不再被替换。** 在首条消息前于 Composer 选择模型，实际运行时仍可能换成另一个模型：草稿菜单与模型选择器把原始模型 ID 发给 `session/set_config_option`，而该配置项的值是 `provider/model` 限定形式。原始 ID 自身含斜杠时（如 Magpie 这类网关暴露的 `vendor/model`）会被当成供应商限定名解析，从而切到别的供应商/模型；切换失败时则保留原（默认）模型。现在草稿的供应商/模型选项始终投影为规范的 `provider/model` 值，搜索选择器也会先补上供应商，且延迟返回的无目录供应商投影不会再在已选目录后覆盖目录感知的草稿选项。

- **聚合商供应商中带斜杠的模型 ID 重新可以正常载入会话。** 绑定到 `magpie` 这类网关的会话，在上游模型以 `vendor/model` 形式暴露（例如启用网关的 “Provider Name” 后得到 `mygensou/deepseek/deepseek-v4.1-flash`）时，重启后会无法载入会话：保存的模型 ID 被当成 `provider/model` 限定名解析，并报出 `model "mygensou/deepseek/deepseek-v4.1-flash" belongs to provider "mygensou", current provider is "magpie"`。现在按语义拆成两条解析路径：持久化绑定、派生角色模型与运行时目录刷新按原始模型 ID 解析，不再把斜杠当供应商限定；ACP `model` 配置项则显式按 `provider/model` 解析。聚合商模型会保留自带的上游前缀（`magpie/openai/gpt-4o` 仍留在 Magpie），真正用于切换供应商的 `provider/model` 仍然有效（`openai/gpt-4o` 会切到 OpenAI 供应商），指向其他供应商的前缀也仍会被拒绝。这样聚合商中名为 `openai/gpt-4o` 的模型也不会再遮蔽真正的 `openai` 供应商选择。

- **聚合商提供的 MiMo 模型会随 `tool_calls` 回传 `reasoning_content`。** MiMo 要求携带 `tool_calls` 的 assistant 消息在下一轮请求中原样回传 `reasoning_content`。此前仅根据 `xiaomimimo` base URL 判定，因此 B.AI、Gitee/Moark、OpenRouter 等聚合商提供的 `mimo-*` 模型在会话没有记录到 reasoning 时可能缺少该字段。现在也会按模型 ID 识别 MiMo（包括网关目录中未列出的模型），并在没有记录到 reasoning 的回放 assistant 消息上补空的 `reasoning_content` 占位。

- **思考开关与 reasoning effort 现在严格按各厂商的文档契约发送。** 显式关闭思考时，DeepSeek Chat Completions/Anthropic Messages 现在发送 `thinking: {type: "disabled"}`，Qwen 混合思考模型发送 `enable_thinking: false`，不再静默保持思考开启；DeepSeek V4.1 在 Responses API 上使用 `reasoning_effort: "none"`；GLM 的 effort 映射为 `low`/`high`/`max`，不会再发送 `medium`。DeepSeek 的 effort 遵循官方映射（`minimal`/`low` → `low`，`medium`/`high`/`xhigh` → `high`，`max` → `max`），聚合商提供的 Qwen3.5+ 与 GLM 模型 ID 会被识别用于 thinking 格式解析，配置的模型列表也不再按相同下标继承内置预设的 `compat`。

- **MothX Native 的运行与传输可靠性修复。** 会话加载与会话列表响应现在带连接代际：用户已离开的会话即使加载较慢或失败，也不会清空当前会话或复用其缓存 transcript；在途刷新期间请求的会话列表刷新会重新排队而不是静默丢弃。ACP 客户端以原子指针保存子进程，普通请求默认 5 分钟超时（仅 `session/prompt` 保持无界），并通过持有的 `os.Process` 句柄延迟关闭子进程，避免 PID 复用误杀。重连后过期供应商/草稿配置响应会被忽略；SkillHub 图标抓取在 URL 校验与拨号时都拒绝 loopback/私网/link-local 目标。Native 各 feature 包补齐 guard 测试，并新增跨模块 wire 测试：真实执行管理 handler，校验 Native 期望的每个响应 key 仍与 Runtime 契约一致。

- **MothX Native 的 ACP 传输与连接生命周期修复。** ACP 客户端改为自行持有子进程的 stdout/stderr 管道，并让读取器排空后再判定挂起调用失败，Runtime 退出前写出的最后一条响应不再丢失（此前在多核机器上约三分之一的退出会丢失）。超过读取器上限的一行会使连接失败并走正常重启路径，不再静默留下一个无人读取的存活子进程。连接尝试串行化：握手尚未完成时到达的新请求会取代旧尝试，被取代尝试的失败不会再把健康连接刷成错误卡或触发重启，被替换的子进程总会被关闭，不会带着 Runtime 调度器继续在后台运行。

- **MothX Native 的转录与 prompt 修复。** 实时文本分片始终追加，代码围栏和重复词元不再被前缀启发式破坏；历史重放会合并进任务的缓存转录，不再把任务打开期间实时流过的每一轮再追加一份。prompt 的完成与失败只作用于它所属的任务：长任务在用户切换任务后结束，不再把当前任务标成空闲或写入其转录；已取消运行的迟到应答也不会结束随后的新运行。从草稿新建会话时，如果用户已打开别的任务，不再把界面拽回新会话；发送失败会把未发出的文本和附件还回空输入框而不是丢失。待确认卡片在运行结束时关闭；仅有附件、没有文字的 prompt 可以像 Desktop 一样发送；诊断运行期间重连不再让按钮一直卡住。

- **MothX Native 的设置与管理修复。** 保存应用设置时保留审批与路径条目的原文：`go ` 这样的放行前缀不再被放宽成 `go`，未改动的列表也不再被判定为已修改。MCP 参数改为可识别引号的字段往返，含空格的参数在编辑后不再被拆散。内嵌附件保持在 Runtime 10 MiB 请求上限之内；更大的 prompt 此前会永远等不到应答。被取代的供应商、定时任务与知识库操作会释放忙碌标志，不再让按钮一直禁用到面板重开；连接诊断日志记录标识符而非中文展示文本；native 发布工作流改为注入二进制实际读取的版本符号。

- **TUI 排队消息现在只有一个调度者和稳定的会话绑定。** TUI 不再在 Runtime 的 `SubmissionCoordinator` 之外维护第二套队列/调度：每条交互输入都会在 run 启动前同步注册；首会话创建期间暂存的输入会在会话激活后统一送入 coordinator；运行中的 slash command 会被拒绝，而不是入队后当作普通 prompt 发给模型；暂存附件也不会被后续消息抢走。会话切换会退役旧 coordinator 并清空投影，排队消息不会再跑到另一个会话里。

- **未配置 provider 时打开定时任务面板不再报错。** ACP 调度器需要已解析的 provider 才能执行任务，因此此前 `mothx/manage/cron/list` 会返回 `-32000「cron runtime prerequisites are unavailable」`，但 `initialize` 仍广告了 `manageCron`，面板显示错误卡而不是空列表。现在 list 改为返回空任务数组，带 `ready: false` 和 `cron_unavailable` 原因，面板显示空态与提示；create、update、delete 在配置 provider 之前仍会失败。
