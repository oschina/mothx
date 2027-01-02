# 更新日志

## 未发布

- Native 现在支持 `/browser`、`/subagent` 和 `/esm` 指令，可在对话中开关浏览器与子代理能力，并创建、编辑、暂停、恢复、清除或补充 ESM 目标。子代理能力按会话持久化，绑定主角团时仍然强制开启；ESM 沿用 TUI 与 WebUI 的同一套核心，角色运行会记录 durable Run，运行中不允许暂停、恢复或清除目标。

- 新增 QQ 机器人私聊、群内 @消息、扫码接入、共享附件入库及持久化文本和媒体投递。Native「消息通道」增加 QQ 配置，并通过 ACP 支持渠道服务启停、应用配置、查看连接状态和微信/QQ 扫码登录。

- 修复微信和飞书渠道的跨平台误投、恢复时重复发送、跨进程切换会话后路由失效、长历史漏发和排队提醒中断。微信在消息可靠接收后保存轮询游标，同路径重新登录会替换接收实例，飞书在连接握手完成后报告在线。
- 渠道长回复使用持久化分片进度和稳定消息 ID，微信为最终回复保留发送额度，耗尽额度后可通过 `/more` 在重启后继续接收。Responses 后台任务将结果投递计划与运行终态一起保存，重启恢复沿用原会话目标和回复上下文，并修复空 EventStore 恢复结果写入旧存储的问题。

- 上下文压缩和 AI 代审现在仅使用各自的私有工具，等模型完整响应后才接受提交。压缩支持分页读取长摘要和大量重复文本、中断后续读，以及在只读规划期间运行。压缩后，Responses 从已保存的检查点重新开始，避免旧会话再次超出上下文窗口。

- 新增 `make native-install`，可将 `mothx-native` 和配套运行时一起安装到 Go 可执行文件目录下。

- MothX Native 现在会在 Dock、任务栏和窗口切换器中显示白底原色的 MothX 应用图标，并在右上角系统托盘（macOS 菜单栏）显示同款白底原色标志；点击托盘图标会把主窗口带到前台，菜单提供「显示窗口」和「退出」。启动时会把 `resources/icon.png`（白底圆角 + 原色标志）设为应用与主窗口图标；Linux 上如果没有已安装的 desktop entry（例如源码运行或 `make native-install`），会在用户数据目录写入一个隐藏条目，让 Xfce docklike 等按 `StartupWMClass` 匹配图标的任务栏也能显示。任务完成提醒也改用该应用图标。

- TUI、Native 和 WebUI 现在会在任务完成、失败或未完成时发送系统提醒，提醒中显示任务标题、MothX 标志和任务结果。新增全局 `taskNotifications` 开关，默认开启，可在 TUI `/settings`、Native 或 WebUI 设置中关闭。TUI 优先调用系统通知工具（`osascript`、`notify-send`、`kdialog`、`zenity` 或 PowerShell），不可用或失败时回退到终端 OSC 通知或响铃；Native 发送可点击打开会话的系统通知，WebUI 使用浏览器 Notification API。

- Agent 在沙盒内用 Python、Node.js 内联脚本或静态 heredoc 做常规编辑时可直接执行。识别到删除、上传或启动子进程等风险时仍会送审。

- TUI 的 `/auth`、WebUI 和 Native 的供应商设置支持 Moark 浏览器登录、选择个人或组织空间、复用或创建 API Key 及断开本机连接。使用旧版 Moark 预设保存过 API Key 的用户也可以直接切换到浏览器登录。TUI 与 Web/Native 共用同一 OAuth 流程；TUI 可粘贴本机回调链接，以便在另一台电脑完成授权。登录期间的其他设置修改会保留，结果不明的密钥创建可恢复或显式忽略，切回手动 Key 时会删除本机 OAuth 凭据。

- Moark 浏览器授权结果页内嵌 MothX 和模力方舟的原版 SVG，采用 Native 的浅色和深色配色，并分行显示中英文操作提示。

- AI 代审沿用当前模型的输出预算和推理等级，最多可用 10 轮核实目标并提交结论。MCP 代审可查阅缓存的工具说明和参数类型。同一轮任务中，相同调用代审失败或超时后会跳过重复送审。TUI 会提示如何接管审批。

- 修复 TUI 输入框中输入法候选窗偏离光标的问题，支持自动折行和中文宽字符。终端依赖已切换到 `github.com/startvibecoding/mothx-tui` v0.0.6。

- 修复了 TUI 中 Bash 命令树的长节点折行时，短节点之间出现多余空行的问题。

- Native 的「设置 → 外观」分为「主题与语言」「字体与缩放」「首页与背景」三个页签。在「字体与缩放」中可分别选择整体界面和聊天的系统字体与字号。4K 自动缩放会计入系统已有的缩放比例，可手动关闭。

- 不支持原生标题生成的供应商现在会在收到并接纳首条用户消息时就开始生成会话标题，与 Run 并行执行，标题持久化后立即显示。TUI 完成后立即重绘，WebUI 立即发布 `title_updated`，不再等到 Run 结束。供应商原生内联标题保持不变。

- 修复 TUI 启动页 MothX 字标只有第一行显示青绿色的问题，五行字标现在与右侧信息框边框同色。

- 修复长回答结束后画面跳动、只剩输入框的问题。继续输入时，回答末尾仍显示在输入框上方。

- 连续打字、长按退格和移动光标时，输入框会持续更新。编辑时减少整屏重绘，长回答在内容未变化时复用可见部分的排版。

- 终端界面已迁移到 MothX UI。长回答在完成时一次性写入终端历史，连续键入和粘贴的文字按输入顺序显示。启用括号粘贴模式时，粘贴 `y` 或 `n` 会让审批继续等待手动选择。

- Native 桌面端升级至 MyGo `v1.0.0-beta.18`。将文件拖到输入框上方时，输入框会高亮并提示「松开以添加附件」。附件名、制品名或工具标题显示不全时，悬停可查看全文。聊天中的链接带有下划线，行内代码两侧增加留白。

- 将工作流的 JavaScript 引擎 `goja` 升级至 `bc4beeab621b`，修复回调修改数组时部分数组方法返回错误结果的问题，并通过 `regexp2` v2.19.0 限制正则表达式的嵌套深度。

- 将 `go-ripgrep` 升级至 v0.1.10，`vibe-browser` 升级至 v0.1.9。使用 `waitUntil` 导航或等待元素、文本或 URL 时，即使底层浏览器命令卡住，操作也会在超时后结束。

- TUI 在终端标题栏显示会话名和项目目录名。任务运行时显示转圈动画，等待审批或回答时显示闪动提醒。

- 无人值守任务遇到 Shell 拦截时，Agent 能看到具体步骤和管道、条件、目录及环境依赖，知道整条命令都还没运行，并可单独继续已授权的工作。同一轮任务中，重复提交已被审核拒绝的相同请求会在启动前停止。

- TUI 折叠长命令时会保留被拦截的操作及其前后文。展开详情可查看完整命令。重新打开会话后，可以查看命令结果及当时记录的拦截原因。

- Fish 和 Ksh 现在可直接运行 `cat README.md | grep install` 这样的只读管道。在标准沙盒中，Fish、Ksh 和 PowerShell 将 Go 测试输出写入工作区日志，或切换到子目录后列出文件时，也能减少额外审批。

- Shell 审核现在分别标出复制、移动和重定向涉及的读写或删除目标，能追溯管道传入的目标和上传数据，也能区分常见 Git 变更与只读查询。无人值守任务在执行前会拦截分组条件后的 `find -delete`。

- Bash、Sh、Ash、Zsh、Ksh、Fish 和 PowerShell 的审批证据现在能标出命令在管道中的位置、前置连接符和重定向操作符。审核器可以区分命令名无法确定和参数值无法确定两种情况。

- 升级到 `mothx-ast v0.0.6`。PowerShell 运行 `Get-Content README.md | Select-String install`、`Get-ChildItem ./src | Select-Object Name` 等只读管道时可减少额外审批。审核能识别简单的 `Where-Object` 文件筛选条件，并标出由管道传入目标的下游删除操作。

- Fish 和 Ksh 现在能识别带引号的静态参数，读取带空格或中文的文件名、按名称筛选 Go 测试时可减少额外审批。

- 修复 PowerShell、Fish 和 Ksh 下普通查询与测试命令反复触发审批的问题。PowerShell 可识别常用查询 cmdlet、调用运算符和动态参数。

- Shell 在启动前复核解释器、工作目录、参数和授权范围。审核按操作 ID 核对提交、推送和发布，TUI 会在命令树中标出阻塞位置，并说明整条调用未执行的原因。获准的复合命令由原生 Shell 一次执行，保留条件、管道和目录切换的语义。

- TUI 在 Bash 执行记录和审批窗口中按树形展示复合命令，保留连接符、引号和管道。多个工具并行执行时，每组命令显示在所属工具的分支下。
- Shell 审核会检查后台命令链、条件分支和嵌套替换。同一条命令中的提交、推送和发布会逐项核对授权，任一项被拒绝时整条命令都在执行前停止。
- TUI 查询后台任务时会显示 Bash 的执行理由、单行命令、任务编号、状态和耗时。

- Linux 联调构建将镜像引用交给 Docker 或 Podman 解析，审批展示完整镜像 ID。CLI 和 TUI 可调用原生客户端校验单个 Compose 文件、列出服务和查询版本。
- Bash 现在会区分容器运行目录只读、用户映射失败及存储配置冲突，并在长日志中保留末尾错误线索，减少无效的目录权限申请。

- 修复 Native 审批卡片在手动作答、接管审批、取消或 AI 审查结论返回后仍保留过期按钮的问题，并让展开的推理/工具分组在流式回复期间保持挂载状态。

- 新增[本地兼容性检查](development.md#native-桌面检查)，并在现有 Native 发布任务中用与宿主匹配的内置运行时验证 ACP 空配置冷启动。
- 修复 Native 桌面端在标准输入管道不支持写入期限时无法初始化 ACP 的问题。首次启动无需预先配置 API Key 即可连接并打开设置。
- Native 桌面测试在用例结束时关闭无头窗口，解除全局重绘订阅。[Native 测试目标](development.md#native-桌面检查)改为串行运行，Linux 上必须核实 cgroup 限额后才启动。
- `read` 新增 `mediaMode: "timeline"`，联合扫描已授权视频的画面与音轨，优先列出相距不超过 250 毫秒的画面变化和声音起止，并给出回听区间。可复用同一次 Run 中的场景与静音扫描。详见[联合定位画面与声音变化](tools.md#联合定位画面与声音变化)。
- `read` 新增 `mediaMode: "silence"`，可对已授权的录音或视频音轨按声道扫描最多 5 分钟，以文字列出静音和有声区间，再用 `mediaMode: "audio"` 选择性回听。按音量检测，不识别人声。详见[定位静音与有声片段](tools.md#定位静音与有声片段)。
- `read` 新增 `mediaMode: "scenes"`。在已授权的视频中，先扫描最多 120 秒的画面变化，以文字返回最多 12 个候选时间点，再用 `mediaMode: "video"` 精读。默认等间隔抽帧不变。详见[按需检查音视频](tools.md#按需检查音视频)。
- 请求超过上下文预算或模型图片限制时，优先整组省略已处理过的旧 `read` 媒体，保留文字、时间范围和省略提示。此操作只影响本次请求，不改写历史。上下文压缩时保留音视频标记和画面尺寸，不将媒体数据写入摘要请求。
- `read` 读取视频画面时可用 `crop` 按原始帧像素裁剪，再用 `maxLongEdge`、`width` 和 `imageMode` 控制尺寸与清晰度。`detail` 适合查看录屏中的小字；`raw` 返回提取的 JPEG 帧，不再缩放，不能与裁剪或尺寸参数同时使用。模型和本次 Run 的大小限制仍生效。
- 音视频附件按本次供应商、模型和 API 协议支持的输入类型自动处理，取消 Web 聊天逐条勾选。兼容原件优先直传；Agent 和 Yolo 模式下，主 Agent 可通过 `read` 按需取画面（`image`）或音轨（`audio`）。只有音频能力时，指定视频区间默认读取音轨。不支持的附件只保留工作区路径。
- 提交 Run 时可用 `workspaceMediaPaths: ["clips/demo.mp4"]` 单独指定本次允许 `read` 按需解码的项目文件，不需要上传附件。仅接受主工作区内非隐藏、非符号链接的常规媒体文件，最多 16 个，默认每个不超过 50 MiB。不会自动内联原件，也不会从消息文本推断授权。工作区文件可能变化，重试时需重新提交路径。
- 修复连续提交同类附件时，Chat Completions、未指定幂等键的 Web 请求和重复使用请求编号的 ACP 客户端可能误用上一轮附件标识的问题。
- `read` 按模型能力提供视频和音频参数。`frames` 在一次解码中按时间分区采样 1–4 帧，`width` 限制宽度。每张图标注帧时间和采样区间（含起点、不含终点），时间未知时不猜测，空区间不用相邻帧补齐。取样不代表完整视频。
- 音频文件和视频音轨（`mediaMode: "audio"`）可用 `track` 选音轨、`channel` 单独读取轨内声道，均从 0 开始。默认 `audioMode: "speech"` 输出 16 kHz 单声道；`detail` 保留源采样率和单声道或立体声，超过两个声道时需指定 `channel`。两者均输出 16 位 PCM WAV，每次最多 60 秒。超出预算时提示缩短区间，不自动降低音质。
- 同一次 Run 中，`read` 可复用媒体元数据和相同参数的音视频片段。每次读取仍检查原件，返回片段仍计入输出预算。片段缓存仅驻留内存，最多 16 条、8 MiB 编码数据，超限时优先淘汰最久未使用的结果。
- `read` 支持定位长音视频的后段，也能处理索引在文件末尾的 MP4。优先跳到请求起点前两秒，再按原播放时间轴截取。可跳过前面大量帧的解码，但仍会读取并校验原件。缺少可用索引的文件仍可能较慢。独立 AAC、MP3 和 AMR 音频流的时长标为估算值，不据此截断请求。
- 媒体工具仅在支持标准输入的本地 Linux 沙箱中运行带 `cache` 协议的 `/usr/bin/ffmpeg` 和 `/usr/bin/ffprobe`。两者通过沙箱临时存储缓冲已校验的输入，不直接打开原件路径。每次调用最多 20 秒，每个 Run 最多探测和解码各 16 次、返回 16 MiB 媒体。无法探测的时长标为未知。原件不变，不在沙箱外重试。
- 无法直传且没有按需工具时，兼容沙箱可根据模型能力生成开头的预览（最多 4 个编码关键帧和前 3 分钟音频），每条消息最多尝试 3 个文件，共用 20 秒。
- 点击 Web 或 Native 输入框的 ∞ 按钮，或输入 `/endless`，可取消当前会话主 Agent 的循环次数上限。默认关闭，可用 `/endless on`、`/endless off` 和 `/endless status` 开启、关闭或查看状态。运行时长和子 Agent 的限制保持不变。

- Web 聊天支持在发送前预览音视频，并随模型切换提示能否直传、读取画面或音轨，或只能保存到工作区。超过请求大小限制时保留草稿和已选附件。
- Google AI 和 Vertex AI 的 Gemini 预设现已启用音视频输入。MothX 每次请求最多内联合计 11 MiB 的原始音视频，优先保留最新消息，同一消息内按附件顺序分配。超限文件保留在工作区，不删除历史记录。其他支持音视频的协议仍为单文件 7 MiB。
- Web 和 Chat Completions 的请求体上限均为 16 MiB，包含 Base64 编码和消息文本。Anthropic Messages 协议（包括默认的 MiniMax 接入）不直传音视频，支持图像的模型仍可读取视频帧。
- 在终端中使用 `/mode` 切换执行模式。输入命令时，Tab 只用于补全命令和参数。
- 修复 Linux 沙盒下 OpenSSH 无法按 UID 查找用户、导致审批通过后 `git push` 仍失败的问题。自动兼容两版旧默认拒绝列表，其他自定义列表不变。Git 调用失败时会区分用户查询、公钥认证和主机密钥校验错误。
- 旧配置的 `allowedRead` 与 `deniedPaths` 重叠时，沙盒只屏蔽被拒绝的路径，不再阻止无关命令启动。
- Agent 模式的 AI 代审对中低风险操作默认放行，工作区外路径按实际影响判断。可只读核实一次目标元数据，审查上限延长至 90 秒。拒绝或超时后，主 Agent 会获得原因和调整建议。复合命令可定位受阻步骤，让主 Agent 继续其他获准工作。“下一步”不继承旧授权。
- Agent 模式要求模型为每次 Bash 调用填写执行目的和预期影响。AI 审批会同时收到命令和说明。TUI、Native 和 WebUI 在审批时显示理由，并在执行记录中将理由放在命令前。
- WebUI 工作台可直接新建任务或打开历史对话。新对话先提示选择工作目录，再显示常用操作。设置导航按用途分组，浅色与深色主题统一了按钮和选中状态。
- 修复 Native 背景图预览溢出卡片、拖动滑块时数值停在中途的问题。不透明度和亮度均为 100%、模糊为 0 时，背景按原图颜色显示。
- Native 桌面客户端将 MyGo 从 `v1.0.0-beta.12` 升级到 `v1.0.0-beta.14`。聊天支持右键引用选中的 Markdown，思考和活动摘要的折叠按钮更容易点击，侧栏和会话历史会高亮搜索结果中的匹配文字。
- WebUI 与 Native 聊天将连续的思考和工具调用合并为可展开的摘要。WebUI 批量刷新流式内容，支持长会话断线续传，并标记每次成功运行已保存的最终回答。
- 修复 WebUI 保存 Serve 设置后旧值覆盖修改、工作流和 CORS 等配置在重启后丢失的问题。空工作目录白名单现在仍会禁止覆盖。
- Native 和 WebUI 打开设置时优先显示供应商和模型。TUI 的 `/settings` 将低频选项移入子菜单，保留独立的高级安全入口。终端状态行在 TUI 的「高级设置」中配置，微信和飞书在通道页配置。
- 修复 Serve 重复推送审批事件、部分事件缺少 Run ID 和重连后显示旧请求的问题。多个客户端同时答复时，只有首份成功提交的答复生效。
- TUI、Native 和 WebUI 可查看当前任务的只读权限摘要，区分当前与下次模式。ACP 通过可发现的 `runPermissions` 扩展提供相同信息。
- 修复 Git 单次写授权在关联工作树的回指文件或嵌套仓库的受保护目录被同名替换后仍有效的问题。无法核实的 Git 布局不再按普通仓库授权。
- Linux 本地单次 Git 写授权不再覆盖源码和执行期间新出现的嵌套仓库。检测到关键元数据变化时中止本次命令并提示检查仓库，不自动重试。裸仓库、备用对象库等不受支持的布局不授予写权限。
- 修复设置刷新后已打开会话沿用旧沙箱路径或级别的问题。已受理的本地 Run 保留原后端；Agent 创建工作树时，启动命令也遵守子任务的隔离策略。WebUI 模式选项改由服务端提供。

- 修复强制 Standard 后端不可用时，Serve 会话和工作区重绑可能丢失隔离要求的问题。TUI 记忆命令不再批量批准单次请求。TUI、ACP 和 WebUI 统一记录实际沙盒能力；WebUI 和 Native 在默认模式不是 Agent 时也可设置 Agent AI 代审。
- Serve 重启后可继续查询 WebUI 的首轮 Responses 后台请求，以及上游已确认接收工具结果的后续请求。恢复时核对原端点和各轮请求记录，不重复提交结果或执行命令。
- 修复 Serve 在 Responses 工具执行期间崩溃后，Run 已结束而工具仍显示运行中的问题。副作用未确认时阻止自动重连，WebUI 可经 API 显式确认后开启新 Run，并保留原 provider 配置名。
- 托管命令断线时会区分启动、退出和清理回执丢失。退出未确认时保留已收到的输出，`jobs` 可继续读取缓存，`kill` 不再误报进程已结束。
- 修复 `jobs` 在托管端丢失部分输出时跳过其他已缓存内容、实时读取时拆开 UTF-8 字符的问题。大量标准输出不再遮蔽仍在缓存中的服务连接错误。
- 新增 `mothx doctor --check-readiness`，不启动托管程序、不连接容器服务即可检查受管 v2 配置，并提供修复建议。
- 升级到 `mothx-runner v0.0.5`。Linux 构建内置 `mothx exec-server`，支持本地或 SSH 按需及会话常驻执行，仍需 bwrap，无需另装 Runner。本地按需托管的 Agent 主会话可显式开启受管目标的 Docker 或 Podman 就绪查询，每次单独审批。
- 沙盒为常用构建工具提供独立可写缓存，同一轮相同权限的普通命令可复用；切换工作目录只影响本次命令。
- Bash 新增 `additionalWritablePaths`。在标准沙盒中，Agent 可为一条命令同时申请多个目录的写权限，无需修改会话或全局配置。权限错误不会触发自动重跑。
- 标准沙盒下的 Agent 支持跨目录文件操作和指定 `workDir` 的命令逐次审批。后台任务限当前 Run，最长 600 秒；用户明确要求在外部仓库暂存或提交时，一次审批同时覆盖同步命令和目标仓库的 Git 元数据。
- Windows 沙盒优先使用 PowerShell，内置 `busybox.exe` 既可在 PowerShell 中调用，也可作为备用 Shell。

- 审批加固：工作目录、沙盒或审批策略变化时重新校验待决确认；AI 文件审查增加有界脱敏的变更摘要；未知 MCP 工具和有副作用的浏览器操作在 Agent 模式下进入审批。项目 `allow.json`/`bashWhitelist` 规则恢复对单个非高风险命令生效，但不会覆盖黑名单、高风险或复合命令。关联工作树的 Git 授权补齐提交所需的共享 config/packed-refs；无人值守高风险拦截改用共享 Shell 解析器，引号与注释文本不再误拦。Yolo/OS 界面文案补充可能以宿主进程权限访问工作区外资源的提示。统一的有效策略快照现在携带来源/模式原因、沙盒根目录、有效工具、审批者状态、交互能力、策略版本与摘要，并用于 BuildAgent 以及 Serve/ACP/TUI 的运行意图。ACP 设置 patch 与 Native Serve/知识库选择器不再提供或接受旧 `plan` 作为新的可选默认模式；运行时的旧值兼容读取仍保持只读。
- Agent 模式的 Bash 审批会解析常见 Shell 形式（引号、重定向、管道、变量赋值、关键字以及 `env`/`timeout`/`xargs` 等包装），沙盒内非风险命令直接执行，不再把陌生命令一律当作需要审批。风险命令、危险设备写入和无法静态解析的 Shell 构造仍需要审批，重定向到 `/dev/null` 也不再触发高风险拦截。

- TUI 和 Web 审批历史用当前界面语言解释 AI 代审结果。Native 会翻译已知的 ACP 启动错误和修复建议。

- 个别任务恢复失败不再导致 ACP 报配置无效并退出。其他会话可继续使用，受影响的任务在后台重试恢复。

- 普通新会话默认使用 `agent`，启用标准沙盒。显式配置的 `yolo`、历史会话模式和微信、飞书的强制模式保持不变。Serve/API 的默认模式由 `serve.json` 顶层的 `mode` 单独控制。

- Agent 模式下，旧配置缺少 `approval.aiAutoReview` 时默认启用 AI 代审。显式设置的 `false` 仍然有效。若旧版保存时省略了关闭值，请在升级后重新关闭代审。

- TUI 在 `/settings` →「默认值」中始终显示「Agent AI 自动审批」。开启后，Agent 模式在后台审查，按 `F2` 可接管单次审批。Web 和 Native 在默认模式为 Agent 时显示开关。沙盒开关和等级合并为一个选项，写入确认与 Bash 前缀移至高级安全设置。

- Agent 逐段检查管道和连续命令。常用搜索、指定用例的 Go 测试和 Git 查询在内置沙盒中直接运行，无需审批。

- 模式选择精简为 Agent、Yolo 和 OS。Agent 默认在沙盒内执行常规 Bash 命令，支持在全局设置中开启 AI 代审所有审批请求。`/plan` 支持多轮只读讨论、恢复和按版本确认实施。

### 💥 行为变更

- **内置 `deepseek-openai` 供应商默认改用 OpenAI Responses API。** 其预设的 `api` 从 Chat Completions 改为 `"openai-responses"`，仍指向 `https://api.deepseek.com`，因此新建与默认配置会直接使用 Responses 原生端点（`/responses`）。MothX 会按 DeepSeek 文档应用其无状态兼容配置：省略 `store`、`conversation`、`previous_response_id`、`include`、prompt cache 字段、`service_tier`、`safety_identifier` 与 `truncation`；显式配置的有状态模式（`previous_response_id`、`conversation`）和后台运行会在请求校验阶段直接拒绝，而不是静默丢失上下文；输入中的 assistant 图片与不支持的文件引用会被移除，只发送 function、`apply_patch` 与受支持的联网工具。两个官方预设（`deepseek-openai` 与 `deepseek-anthropic`）现在都只列出当前文档中的 `deepseek-flash`（文本与图片输入）和 `deepseek-v4-pro`（文本）；`deepseek-v4-flash` 与 `deepseek-v4-flash-vision-exp` 已移除，默认模型改为 `deepseek-flash`。仍在使用这些旧 Responses 模型 ID 的会话会在请求时映射到 `deepseek-flash`，因此旧配置继续可用，不会收到 DeepSeek 的 400。两个官方渠道都默认声明 DeepSeek 托管工具 `deepseek_web_search` 与 `deepseek_read_url`，映射 `safety_check: {"level":"high"}`，并解析 `usage.server_tool_use` 计数。当服务端工具与 DeepSeek 保留的函数名（例如 `find`）或 custom 工具冲突时，sanitizer 会保留托管搜索，并把冲突的客户端函数在请求、提示词、工具列表以及执行/历史映射中一致地改名为安全的 wire 名称（例如 `find` → `find_files`），仅在不存在安全别名时才移除，避免静默丢掉托管能力或暴露不可用工具；声明托管 `deepseek_read_url` 时不再暴露本地 `web_fetch`。Provider 预设同时支持可选的 `stopSequences`、`userId`、`safetyCheck` 请求默认值。如需继续使用 Chat Completions 端点，请在配置中显式设置 `api: "openai-chat"`。

- **SQLite 连接改用 Linux OFD 文件锁，并以防御模式打开。** POSIX 记录锁属于（进程, inode）对，因此进程内对某个数据库文件的任意描述符执行 `close(2)` 都会丢掉该进程在该文件上持有的全部锁；MothX 会用普通 `os.OpenFile` 打开 session 数据库（写入路径上的可写性探测、迁移失败时的快照拷贝），这会静默剥离 SQLite 的写锁，使数据库对共享同一 session 目录的其他 MothX 进程失去保护。数据库文件现在使用 Open File Description 锁，可以跨越这类 close 存活；仍使用 POSIX 锁的进程与 OFD 锁依然互相冲突，因此与旧版本共享目录时互斥仍然成立。驱动同时拒绝包含多条语句的 `_pragma` DSN 值，并且所有连接以 SQLite 防御模式打开：`PRAGMA writable_schema=ON`、`PRAGMA journal_mode=OFF`、`PRAGMA schema_version=N` 变为空操作，直接写入虚拟表的影子表与 `sqlite_dbpage` 会被拒绝；通过虚拟表写入的 FTS5 内容、WAL、`REINDEX`、`quick_check` 与 `VACUUM INTO` 不受影响。设置 `MOTHX_SQLITE_OFD_LOCK=0`、`MOTHX_SQLITE_STRICT_PRAGMAS=0` 或 `MOTHX_SQLITE_DEFENSIVE=0` 可回退，`MOTHX_SQLITE_FDATASYNC=1` 可选择改用 `fdatasync(2)` 提交；`mothx doctor` 会报告当前生效的模式。

- **移除 `gitee` 供应商预设，统一使用 `moark`。** Gitee AI 的端点现在会自动重定向到 Moark，因此删除重复的 `gitee` 预设，`moark` 成为唯一的 Gitee 托管网关。`settings.json` 中已有的 `gitee` 条目仍可作为自定义供应商配置继续使用，`ai.gitee.com` 基础地址仍会被识别为 `moark` 厂商，共享厂商适配器也由 `gitee` 重命名为 `moark`。

- **DeepSeek 的 Anthropic 端点改用官方模型目录。** 内置 `deepseek-anthropic` 预设现在提供 `deepseek-flash`（文本+图片输入）与 `deepseek-v4-pro`（仅文本），不再列出未见于官方文档的 `deepseek-v4-flash` 与 `deepseek-v4-flash-vision-exp`。仍在使用旧 ID 的会话会在请求时映射到 `deepseek-flash`，因此旧配置继续可用，不会收到 DeepSeek 的 400。

- **上下文压缩现在按完整请求预算触发并采用新默认值。** 冻结的系统提示词、工具定义、会话信息与待重放消息合计达到 `compaction.threshold`（默认占模型上下文窗口的 `0.65`；输出预留和工具结果保护可能提前触发）时自动压缩，不再等到约 80%。规划使用 `compaction.targetRatio`（默认 `0.35`）与 `compaction.keepRecentTokens`（默认 `0` 按窗口的 20% 推导预算，限制在 4096–65536 tokens 内，再按固定开销调整），保留当前用户消息与最近的完整工具调用组，没有安全切点时跳过摘要；手动强制压缩仍可生成仅含摘要的检查点。文本使用内置 DeepSeek V3 分词器估算，`compaction.template` 默认 `auto`，根据近期请求和工具结果选择摘要侧重点（也可指定 `default`、`code`、`conversation`、`review`、`debug`、`architecture`、`task`、`team`、`research`）。

- **项目级 `.mothx/mcp.json` 的 MCP 服务器需要显式信任，stdio 服务器不再继承宿主凭据。** 项目配置声明的服务器在配置获批前会被跳过；信任账本记录配置内容摘要（通过管理界面保存会自动批准新内容），因此编辑文件会使批准失效。MCP stdio 服务器现在只继承非敏感基础环境白名单（PATH、HOME、区域设置、临时目录和系统/Shell 变量等）以及该服务器显式配置的 `env`，不再继承整个 `os.Environ()`。

- **Serve 端点不再返回明文凭据，并增加本机请求防护。** `GET /api/settings` 与 `GET /api/serve/config` 返回脱敏后的密钥引用/值；将脱敏值原样写回会保留已存密钥，认证 Token 则绑定当前服务进程，服务重启或 Token 被删除后必须重新加载配置再保存。`PUT /api/settings` 只对请求中出现的顶层键做稀疏 patch，保留未知字段，应用失败时回滚，请求体上限 4 MiB。OpenAI 兼容 Serve API 校验 loopback Host、在状态变更和 WebSocket 请求上拒绝外部 Origin/Referer、要求状态变更请求体使用 JSON Content-Type，并把 CORS 预检放在认证外层。ACP `mothx/manage/mcp/set` 立即返回并异步重载 MCP 服务器（每会话超时 15 秒），响应中不再包含 `reloadedSessions`。

- **高危 bash 硬拦截覆盖所有无人值守或强制来源。** 对危险命令的硬拦截不再仅限渠道强制模式：渠道、Cron、CLI 与未知来源的运行都会生效，子代理子树、辅助角色和子运行继承该拦截；交互式审批保持独立。

- **macOS Seatbelt 分离只读与读写路径，容器镜像改为非 root 运行。** 沙箱配置不再授予 `~/.mothx` 写权限，并对 `AllowedRead`/`ReadOnlyPaths` 应用只读规则；Docker 所有 runtime 阶段都以非 root 用户 `mothx` 运行并拥有 `/workspace`。

### ✨ 新功能

- **TUI `/model` 与 `/defaultModel` 走同一个选择流程并继续进入 `/think`。** 两个命令使用同一个 provider → model 选择器（factory 解析的统一模型目录），`/model` 因此也能切换 provider：确认后 `/model` 只作用于当前进程，`/defaultModel [project|global]` 则落盘到对应 scope 的 `settings.json`；`/model <id>` 保留直接切换。只要所选模型支持 reasoning，每次模型变更后都会进入思考等级对话框：`/model` 的等级只保留在本进程，`/defaultModel` 将其保存为对应 scope 的 `defaultThinkingLevel`；在思考步骤按 Esc 跳过等级、模型变更照常生效；不支持 reasoning 的模型在模型步骤后直接结束。旧的单级 `/model` 对话框已移除。

- **`mothx acp` 现在在同一端点上同时支持 ACP v1 与 ACP v2。** 连接在 `initialize` 阶段协商协议版本：v1 客户端保持现有行为不变；v2 客户端获得 v2 握手结构（`capabilities`/`info`，版本不匹配返回 `-32022`）、v2 会话建立响应（`configId` 配置项、带 `type` 的斜杠命令）、v2 Prompt 生命周期（`session/prompt` 在用户消息插入后返回 `{messageId}`，完成通过携带 `stopReason` 的 `state_update` 报告，插入后的失败使用 `error`）、审批/提问阻塞时的 `requires_action` 状态、`session/cancel`/`session/close` 对待决决策发送 `$/cancel_request`、`session/resume` 支持 `replayFrom` 历史重放（含 `replay_complete` 与当前状态快照），以及 v2 工具调用/计划/Diff/配置/权限投影。v2 Prompt 支持 `idempotencyKey`，复用共享持久化提交存储，重试返回原始 `messageId` 而不是重复插入。MothX 制品投影在 v2 连接上改为 `_mothx_artifact` 自定义更新。工具内容以 `tool_call_content_chunk` 流式追加，execute 类工具（bash）投影为 Agent 自有 display terminal（`terminal_update` + `terminal_output_chunk` + `exitStatus`）并通过 `ToolCallContent.terminal` 引用，子代理在父会话使用标准 `subagent_update`，尚未插入用户消息的 prompt 在取消/关闭时以 `-32800` 结束。v2 下会话不存在返回 `-32002` + `data.sessionId`，带 `id: null` 的 `method` 消息以 `-32600` 拒绝，重放的用户消息复用 prompt 返回的 `messageId`。子代理的内容事件投递到其 announce 的子会话 `sessionId`，`state_update.background` 列出会话前台 idle 时仍在运行的子代理，以及投影为 Agent 自有 terminal 的异步 bash job。各类会话请求的会话不存在统一返回 `-32002` + `data.sessionId`，未完成的监督目标（ESM）以合成 `esm_<id>` tool-call 出现在后台列表，能力门控方法在未 advertise 对应能力时返回 `-32601`。内置 ACP v1/v2 schema fixture 与 wire 一致性测试固化两套编码。

- **Moark 新增模型：`deepseek-v4.1-flash-1214`**
  - 在 `moark` 供应商预设列表顶部新增 `deepseek-v4.1-flash-1214`，参数与其他 DeepSeek V4.1 Flash 条目一致：1M 上下文窗口、支持思考、文本/图片输入；默认不发送 max_tokens。由于预设顺序同时是未配置默认模型时的回退顺序，未显式配置的 Moark 会话现在默认使用 `deepseek-v4.1-flash-1214`。

- **Moark 新增模型：`qwen4-35b-a3b`**
  - `moark` 供应商新增 `qwen4-35b-a3b`：多模态推理模型，1M 上下文窗口，支持文本+图片输入，最大输出 65,536 tokens，并通过端点支持的 thinking 开关（而非 `reasoning_effort`）控制思考等级。

- **Moark 新增模型：`MiniMax-M4`**
  - `moark` 供应商新增 `MiniMax-M4`：MiniMax 多模态推理模型，实测 1,048,576 tokens 上下文窗口、262,144 tokens 最大输出，支持文本+图片+视频输入。思考强度通过实测验证的 `reasoning_effort` 参数使用 MiniMax 官方 `low`/`medium`/`high`/`xhigh`/`max` 档位（MothX 的 `minimal` 映射为 `low`）；MiniMax-M4 始终思考（adaptive thinking），显式 off 会保留服务端默认开启状态。

- **Moark 新增模型：`kimi-k3.2-flash`**
  - `moark` 供应商新增 `kimi-k3.2-flash`：多模态推理模型，1M tokens 上下文窗口，262,144 tokens 最大输出，支持文本+图片输入。思考强度通过 `kimi` 思考格式使用经过验证的 `reasoning_effort` 参数（`low`/`high`/`max`；MothX 的 `minimal`/`low` 映射为 `low`，`medium`/`high` 映射为 `high`，`xhigh`/`max` 映射为 `max`）。

- **MiniMax 新增模型：`MiniMax-M4`**
  - 官方 `minimax` 提供商（Anthropic 兼容端点）新增 `MiniMax-M4`，模型侧参数与 Moark 条目一致（实测 1,048,576 tokens 上下文窗口、262,144 tokens 输出上限，支持文本+图片+视频输入）。默认开启思考，思考强度沿用 adaptive `output_config.effort` 格式，其 `low`/`medium`/`high`/`xhigh`/`max` 档位与 MiniMax-M4 官方档位一一对应（MothX 的 `minimal` 映射为 `low`）。

- **火山引擎新增模型：`minimax-m4`**
  - `volcengine`、`volcengine-agentplan` 与 `volcengine-codingplan` 预设新增 `minimax-m4`：MiniMax 推理模型，1,048,576 tokens 上下文窗口，支持文本+图片输入。标准版声明实测 262,144 tokens 输出上限，套餐版沿用统一的 100,000 tokens 输出上限。

- **火山引擎新增模型：`doubao-seed-2-2-turbo-261215`、`coze-2-2-turbo-261215`、`doubao-seed-2.2-turbo`、`coze-2.2-turbo`**
  - 标准版 `volcengine` 新增 `doubao-seed-2-2-turbo-261215` 与 `coze-2-2-turbo-261215`；`volcengine-agentplan` 与 `volcengine-codingplan` 两个套餐版新增 `doubao-seed-2.2-turbo` 与 `coze-2.2-turbo`。四个模型均为推理模型，1,048,576 tokens 上下文窗口，支持文本+图片输入；标准版声明 262,144 tokens 输出上限，套餐版沿用统一的 100,000 tokens 输出上限。
  - `doubao-seed-2.2` 与 `doubao-seed-2-2` 模型 ID 现同样使用 Doubao Seed 的 `minimal`/`low`/`medium`/`high` 思考强度刻度。

- **超出上下文窗口的历史可使用主动阅读式压缩。** 每次摘要请求都在独立的临时 Agent 中运行，不继承主 Agent 的系统提示词、会话元数据或工具；待压缩内容能放入窗口时最多执行 10 轮，唯一可用的工具是 `submit_checkpoint({"summary":"..."})`。如果预计超出窗口或供应商因请求过大而拒绝，临时 Agent 会收到概览，并可用只读的 `context_read` 和 `context_search` 访问内存中的待压缩历史，在翻页之间保留有长度限制的工作笔记，轮数上限根据阅读量在 10 至 100 轮之间调整（末轮只能提交）。传输重试不消耗轮数；预算耗尽或内容仍然放不下时，MothX 沿安全消息边界分段并逐段传递摘要。只有成功提交的检查点才能替换历史，取消或失败绝不提交局部摘要。

### 🔧 改进

- **TUI Ctrl+O 详情弹窗不再因每个事件重排整份转录。** 弹窗现在按块（一条转录消息、一个工具结果、一段子代理活动日志）缓存折行结果，只重排源文本发生变化的块，因此流式 delta 或新的工具结果不再把大详情视图的每一行都重新折行。弹窗关闭期间与关闭时仍会丢弃整份组装缓存；标签页目标与「消息→工具结果」索引改为按内容版本缓存，不再每帧重建；footer 不再仅为测量高度而重复渲染；共享 ANSI 折行器的纯文本路径跳过了它并不需要的 ANSI 解析。40 个工具结果 / 约 8000 行的详情视图下，处理一次流式 delta 从约 23 ms 降到约 0.4 ms，分配从约 14 MB 降到约 0.3 MB。行为与渲染输出不变。

- **`modernc.org/sqlite` 从 v1.55.0 升级到 v1.64.0**（SQLite 3.53.3 → 3.54.1，`modernc.org/libc` v1.74.1 → v1.80.1）。连接以 `SQLITE_OPEN_NOMUTEX` 打开，`Prepare` 出的语句使用 `SQLITE_PREPARE_PERSISTENT`，在 Go 1.27 上数值直接扫描进目标类型而不再逐个装箱；预编译语句不再每次执行都重新生成计划，绑定大量参数也不再是二次方复杂度。零长度 BLOB 现在读为空 `[]byte` 而不是 nil，关闭连接时会 finalize 其仍未关闭的语句。

- **MothX Native 升级到 MyGo v1.0.0-beta.12。** 从 v1.0.0-beta.10 升级带来了 beta.11/beta.12 的 UI 修复（列表重建时保持滚动位置、方向键焦点组导航与 Escape 焦点处理、Linux PRIMARY 选区与中键粘贴、字形光栅稳定性）。助手消息的 Markdown 渲染现在与 TUI 一致保留软换行而不是折叠为空格；Linux/macOS 发行构建也带上 `mygo_nowebview`（该 tag 在这些平台已生效），纯原生 UI 的二进制不再链接或加载 WebKit。

- **`make npm-publish-all` 只复用可证明属于当前发布的本地编译产物。** 发布不再无条件重新编译所有平台，也不会把旧二进制发出去：`build-all` 会把版本（含 `git describe` 的 dirty 标记）与 git revision 写入 `bin/.build-provenance`，发布时只有该标记与当前发布一致、且没有任何 Go/内嵌构建输入比最旧的二进制更新时才复用。不同 commit、新打的 tag、与标记版本不一致的 dirty 工作区、构建后又修改源码或产物缺失都会触发完整重建。设置 `NPM_FORCE_BUILD=1` 可在发布前强制重新构建。

- **`GoStreamingMarkdown` 升级至 v0.1.8**
  - print 模式、本地 TUI 与 Channels 远程 TUI 的流式 Markdown 渲染器从 `v0.0.6` 升级到 `v0.1.8`。正文和表格单元格内的 `<br>`、`<br/>`、`<br />` 现在会换行（标签名不区分大小写），流式标签被拆到多个 chunk 时同样生效，多行表格单元格按行换行而不再溢出。缩进的表格示例仍按代码原样显示，同段落中的 `\(...\)` 公式可跨行，公式内的 `\$` 会保留，全角中文标点旁的强调只作用于被标记文字、标点留在强调之外，结束代码围栏可以比开始围栏更长，强调中转义的星号按字面显示，列表续行中的多行公式保持整体，流式输出中以 `|` 开头的行会暂存为候选表头待下一行确认，反斜杠后的中文字符原样保留，窄屏按字符换行而不再溢出。`gsm.NewStream`/`gsm.Render` 签名不变，`nil` 主题仍为默认深色主题。

- **`vibe-browser` 升级至 v0.1.8**
  - 升级浏览器自动化 SDK，新增可执行的无障碍快照引用（`@N`，以及严格的 `loc=css:`、`xpath=`、`loc=href:`、`loc=role:` 目标）、`snapshot locators=true` 输出的稳定角色/名称定位器，并让直连模式的 SDK 命令串行执行，避免并发调用把导航与操作交错。同时新增 selector/text/URL 等待的可配置超时、按被导航 frame 生命周期事件判定的 `waitUntil` 导航等待（不再被其他页面 load 事件提前唤醒）、直接连接 DevTools page WebSocket 端点，以及新版 Chromium 所需的 `PUT /json/new` 建标签方式。Browser 工具转发 `locators` 快照选项，并为 `wait_for_selector`、`wait_for_text`、`wait_for_url` 转发可选 `timeout`（毫秒，默认 30 秒）；所有 selector 字段接受 v0.1.7 的目标形式，内置 `vibe-browser` Skill 与工具文档同步记录两项能力。

- **配置持久化改为原子写入并支持跨进程互斥。** Settings、`env.json`、允许列表、Serve 与 A2A 配置统一使用 0600 原子替换写入器，结合进程内互斥与操作系统文件锁（Unix flock / Windows LockFileEx）；默认配置创建使用 `O_EXCL`，损坏的 `allow.json` 不再被静默覆盖。稀疏设置 patch 保留未知字段，应用失败时恢复原文件。

- **MCP 客户端与服务端生命周期可控且可取消。** Unix stdio 服务器运行在独立进程组中，Cancel/Close 会终止整个进程组；客户端为被放弃的请求发送 `notifications/cancelled`；stdio 服务端异步处理 `tools/call` 并支持取消。工具/资源/Prompt 分页限制累计条目（5000）、累计字节（32 MiB），并拒绝重复 cursor。

- **供应商重试遵循 `Retry-After` 并加入抖动，SSE 解析更稳健。** OpenAI、Anthropic 与 Google 重试会等待 `Retry-After` 响应头（秒数或 HTTP 日期，上限 1 分钟），并为较大退避加入 ±20% 抖动。共享 SSE 读取器支持无空格的 `data:`、聚合多行 data 帧、兼容每行一个完整事件的网关、限制单行 16 MiB，非法 JSON 会返回错误而不是被静默丢弃。

- **Serve 流式、回放与轨迹请求不再无界加载或阻塞。** WebSocket 回放按 500 条分页读取全部三类事件流，不再在 200 条处截断，broker 的原子 subscribe+resync+seq 接口消除了回放边界竞态。会话轨迹读取改为每类事件流按窗口查询（配合 SQL high-water 查询），不再加载完整历史；请求体设置上限（run 提交 16 MiB、settings 4 MiB、chat 10 MiB、多数 JSON 端点 1 MiB）；SSE/非流式运行监听客户端断开，broker 关闭后停止空转，SSE 写错误会被传播。

- **MothX Native 的 ACP 生命周期修复。** ACP 客户端新增同步的 `Shutdown(timeout)`，等待进程退出并在超时后强杀，Linux 子进程请求父进程死亡信号；`$/cancel_request` 会取消匹配的待决决策卡片，协议版本不兼容时若存在待决回滚则立即触发，新建会话期间禁止切换会话，避免草稿与附件丢失。

- **其他加固与清理。** HTTP stats 的 `pageSize` 在数据库、HTTP 与独立服务器统一限制为 200；安装脚本校验目标目录（Windows 卸载仅通过 PowerShell 删除真正的 MothX 安装，`install.sh` 限制 `MOTHX_NODE_HOME` 位于 `$HOME/.mothx` 下并校验 Node.js 压缩包 SHA-256）；Windows 临时脚本名使用 GUID；npm 脚本通过 argv/env 传值并校验 semver；渠道日志只记录消息长度不记录正文；ACP 标题按 rune 截断；移除 `[diag-submit]` 日志；全仓通过 `gofmt`。

### 🐛 缺陷修复

- **DeepSeek Anthropic 流式响应现在遵循官方兼容规则。** 以最终 `message_delta.usage` 为准，不再采用「首次值优先」，包括显式零值与 `server_tool_use` 搜索计数；保留无名 `data: {"error":...}` 等待超时帧，并在尚未产生可见输出时重试；`tool_choice` 支持 `none`/`required`/`function`（Thinking 模式下 DeepSeek 会拒绝强制调用，因此降级为 `auto`）；DeepSeek Thinking 模式保留请求的 `top_p`、移除 `temperature`；assistant 图片替换为 `[Unsupported Image]`，不再触发 400；用户与工具结果中的文件映射为 document 块，文本内联解码，Files API 引用自动携带所需 beta 请求头。

- **DeepSeek Anthropic 的高级请求能力不再被丢弃。** `ChatParams` 现在承载 `stop_sequences`（限制 16 条 / 单条 512 字节）、Anthropic `metadata.user_id`、DeepSeek 的 `safety_check: {"level":"high"}` 以及工具级 `defer_loading`；当所有工具都延迟加载时，首个客户端工具保持立即可见以满足 API 要求。Tool-search 的 `tool_reference`/`tool_addition` 块可发送并回放；DeepSeek 的工具结果会把图片与 tool-reference 放在 `tool_result.content` 内，其他 Anthropic 兼容端点保持原有的顶层媒体布局；托管工具 `server_tool_use`/网页结果块会在跨轮对话中保留流式输入与原始 wire JSON。DeepSeek 官方 Anthropic 渠道现在默认启用 `deepseek_web_search` 与 `deepseek_read_url`，不会在同一请求中混入其他服务端工具；由于 DeepSeek 不允许这些托管工具与延迟加载共存，客户端工具的 `defer_loading` 会被清除；与 `find` 等 DeepSeek 网页保留动作名冲突的客户端声明会被改名为安全别名（`find` → `find_files`）而不是直接移除。

- TUI 恢复会话时按 Markdown 渲染历史回复，可立即使用 `/btw` 追问或用 `/compact` 压缩历史。`/sessions set` 和 `del` 按解析后的完整 ID 保护当前会话，帮助和补全已列出 `fork`。
- `/allowautoedit` 和 `/alloweditpath` 在保存成功后才更新生效权限，`/allowautoedit` 会拒绝无效作用域。`/cron run` 调用调度器立即执行。`/env list` 打开变量列表，`set`、`unset` 和 `clear` 可直接修改配置。
- `subagent_spawn` 在 yolo 父代理下收到 agent 模式请求时继承 yolo，专家成员声明的能力上限仍然生效。省略工作目录时优先采用成员固定目录。首轮提交失败会释放子代理名额，`subagent_wait(handle)` 在通知已读后仍可返回待回答的问题。
- **ESM 的生命周期、所有权与 steering 现在在 TUI 和 WebUI 中保持一致。** WebUI 为 worker/critic/audit/recovery 每个 Role 分别获取 canonical 执行租约，不再在不同 RunID 之间复用同一租约。ESM 目标新增稳定 revision，编辑或替换目标后会丢弃旧 Role 结果，避免用旧证据完成新目标；Role 状态写入由当前执行租约 fence。用量记账不再重复注入相同的 steering，guidance 不会跨越目标编辑或替换，ESM 完成与准入错误也不再被静默丢弃。
- **TUI `/browser` 在已完成 Run 后不再报“session runtime lease was lost”。** 能力变更现在会先通过共享 mutation lease 重新预留空闲会话再持久化，因此上一次 Run 留下的 released execution lease tombstone 不再把这次变更当作延迟写入而拒绝。Runtime 的内存能力状态只在持久化成功后更新；该修复同样覆盖 ACP `session/set_config_option` 及其他 Runtime 能力开关。
- **Moark `qwen4-35b-a3b` 不再发送不支持的 `reasoning_effort`。** 模型预设改为端点支持的 thinking-only 格式，首次请求即使用 thinking 开关，不再先返回 400 并额外重试一次后才落到相同行为。
- **TUI 执行正确性与生命周期加固。** 系统发起的执行（`/systeminit`、`/compact`、ESM 自动续跑）统一经过共享 `SubmissionCoordinator` 与执行准入，不再直接调用 Agent，避免替换排队 Prompt 的事件流；Serve 与 channels 的 `/compact` 同样持有会话执行租约。回答最后一个待处理问题后会将 durable Run 从 `waiting_for_question` 恢复运行；编号严格解析，`1abc` 不再被当成选项 1；自定义输入选项进入真正的自由文本流程。批准工具不再静默取消排队 Prompt。以命令名开头的多行粘贴按普通 Prompt 提交，而不是执行命令。`/clear` 只清理 TUI 渲染：不取消 Run、不丢弃 Agent、不清空用量统计、不丢待提交附件与已启用技能。会话加载时的决策恢复由共享 Runtime 负责并依据持久化执行事实，打开会话不会误取消其他存活进程的待处理审批/问题；决策注册在 pending 记录持久化失败时回滚。`/reload` 与退出共用有界 shutdown（ESM 中止、Run 终态、打印队列排空）；shutdown 超时时绝不关闭数据库或在其上启动 reload 子进程。剪贴板图片读取异步执行并带超时，迟到结果按会话归属丢弃。后台 Run 回放通过 canonical EventStore 按 RunID 归属消息，不再使用转录长度启发式；Mailbox Wake 投影校验会话身份；编辑器 Up/Down 先在自动换行的视觉行间移动，再回退到输入历史。
- **配置安全与对话框完善。** `/env` 对话框不再用空配置覆盖损坏或不可读的 `env.json`：加载失败禁止保存，并提供显式备份重建路径。`/cron enable|disable|run` 在更新失败时报错，不再显示成功。模型与环境对话框完成中英文翻译；过期的在线模型拉取结果按请求代次丢弃。
- **跨适配器收紧 goroutine 生命周期。** 公开 SDK provider 桥接不再每次模型调用泄漏一个 abort watcher：内部 `provider.ChatParams.Abort` 改为双向 channel，两个转换方向直接透传，公开 `agent.ChatParams` API 不变。Serve 的 `SessionPool.GoCtx` 在后台任务返回时取消 shutdown-context watcher，不再让它常驻到进程退出。WebUI WebSocket 订阅在退订、重订阅、回放失败与断连时都会停止 resync watcher。未认证的 UDP `database_rebuilt` 通知先检查缓存连接集合再派生后台任务，并按 watcher+path 合并。ACP 只读 `mothx/manage/*` 探测与 Cron 定时/手工任务现在都有并发上限（各 4 个槽；满额返回结构化 busy 错误，到期任务无槽时保持未 claim 并留到下一 tick）。六条路径均补充了聚焦回归测试与审查记录。
- **MothX Native 的“仅首页”背景现在覆盖输入框区域。** 背景图作用范围设为“仅首页”时，图片与主题 veil 现在铺满整个首页主体（空状态与输入区），而不是止步于输入框上方；输入框沿用全应用背景下的半透明浮层外观，输入框下方的留白也显示背景而不是纯色底，两种作用域下首页视觉一致。
- **细化 MothX Native 任务监控的会话信息与对话摘要卡片。** 两张卡片之间补上间距不再相互挤压；会话标题最多两行后省略，模型/用量行统一为图标+省略行，不再顶到卡片内边距。对话摘要展开的每一轮「我/AI」行左对齐并填满行宽：短轮次不再被居中错位，长文本在内边距内省略号截断而不再被卡片边缘切开；卡片高度改为按内容推导，收起时不再压掉底部留白，展开时不再留出多余空白。对话区右侧的提问小点轨随任务监控 dock 让位，不再浮在监控卡片上。
- **git 命令定位兼容 Windows/macOS/Linux。** 所有会外调 git 的路径（任务监控工作区变更、Serve 变更/diff、worktree 应用与变更集）统一通过共享解析器寻找 git：先走 PATH（Windows 按 PATHEXT 解析），找不到时回退到各平台的常见安装位置（Git for Windows 的 Program Files/用户目录、Homebrew/MacPorts、/usr/bin、/snap），macOS Finder 启动的应用没有 Homebrew PATH 也能找到 git；Windows 的探测不依赖 Unix 执行位（stat 不带该位），解析不到时保持裸 `git` 让报错信息不变。
- **修复任务监控“变更”误报“当前工作目录不是 Git 仓库”。** 监控此前把 git status 跑在启动时的 quick-start 草稿目录（永远不是仓库）上，而不是会话的真实工作目录；现在工作目录统一由共享解析器裁定（打开会话的 canonical cwd > 可见工作区 > 启动目录，与 worktree 隔离同一优先级），“变更”读取、技能/MCP 查询与环境信息显示都跟会话真实工作目录对齐，真实仓库不再被误判。
- **移除任务监控的“来源”与“网页查阅”分区。** 任务监控精简为会话信息、对话摘要、环境信息、子智能体、后台进程、技能与 MCP、制品与变更；“来源”的附件列表拉取与“网页查阅”的工具投影一并移除，不再为已删分区发起管理请求。
- **MothX Native 任务监控改为直接读取 Git 工作区变更。** 移除了按会话记录的文件效果台账及其 `mothx/session/file-effects` ACP 投影；“变更”分区现在直接执行会话工作目录内的 `git status --porcelain`，显示实时工作区变更（含 shell 命令生成的文件），不再依赖持久化 Run 快照。
- **TUI 发送长行时不再重复显示输入内容。** 交给 Bubble Tea 非受管打印路径的转录行会先按比终端窄一格的宽度硬换行。打印路径是唯一不会把行裁到终端宽度的路径（受管帧每行都会过 `ansi.Truncate`），而 Bubble Tea 只会为窄于终端宽度的打印行擦除行尾：因此刚好占满或超出末列的行由终端自动换行后，会在最后一个物理行尾部留下上一帧的残留内容（正是输入框自己的换行内容），或在两行之间多出一个空行；思考/助手块因为首行是「前缀 + 整行换行宽度」必然正好等于终端宽度而最容易命中。留出一格余量后每条打印行都在终端内，渲染器总会擦除行尾，也不再依赖终端的末列行为，并吸收终端把东亚歧义宽度标点（… — “ ” · →）渲染得比宽度计算宽一格的常见情况。
- **TUI 回车不再被“拆分粘贴”误吞。** 回车只有在仍与前一个输入事件属于同一批机器速度的突发（真实拆分粘贴）时才会被延后并合并为粘贴；用户按下回车后继续输入时，回车会立即提交，后面的按键作为下一条输入重新开始，而不再作为粘贴换行追加到尚未提交的输入框里（表现为输入框多出一行输入内容、且该行少了第一个字）。更新循环卡顿导致按键堆积时（时间戳失真）同样按提交处理。
- **TUI 会话现在可为所有供应商生成并显示标题。** 成功 Run 越过 submission completion barrier 后，会使用实际执行该 Run 的供应商与模型发起一次由 Runtime 统一拥有的 best-effort 标题请求；DeepSeek 的带内标题仍然优先，没有该扩展的供应商改用由 Runtime 构建的 transient 标题 subagent：它不绑定 session manager，不持久化消息、思考内容或工具结果，只注册 `read`、`ls` 和仅内存的 `set_title` 工具，只接受通过 `set_title` tool call 提交的标题，并继承主 Agent 的 thinking level 与实际 max tokens。原生标题缺失、只有 assistant 文本而未调用 `set_title`，或 subagent 失败时，会保持会话无标题并等待后续重试，不再把第一条用户消息冒充 AI 生成标题持久化。已有标题永不覆盖，每个会话只串行一个请求，取消时不会留下迟到的持久化写入。footer 只有在完整的 `mode | model | path | title` 首行超过终端宽度时才截断；先截断（必要时省略）title，仍不够时才截断 path，第二行状态列不再压缩首行可用宽度。TUI 标题链路不输出任何进程日志，best-effort 标题任务不会破坏受管终端 UI。

- **文件访问、探测与令牌处理的安全加固。** skills、contextfiles、expert bundle 与 grep 均在根目录内解析符号链接（`util.ReadFileWithin` 结合 `EvalSymlinks`/`Lstat`），grep 跳过符号链接而不是读取宿主文件。Provider 探测端点校验 scheme/host，阻断 loopback、私网、link-local 与云元数据地址并校验重定向；ACP provider discovery 错误信息对 API Key 脱敏。SkillHub 仅向配置的 HTTPS（或 loopback）来源发送 Bearer Token，跨源重定向时不携带凭据；图像生成仅从同源下载、校验重定向、限制响应体长度，并将 `n` 限制在 1–4。安装/卸载脚本不再把不可信值传给 shell 删除逻辑或可预测的临时路径。

- **运行时正确性与生命周期修复。** 租约丢失 watcher 捕获被监视的 run/generation 并在 transition 锁内复核，旧代信号不再误杀新 Run；决策清理尊重 `resolving`、提交前复核 pending 并拒绝重复 resolver。流失败现在持续退避重试直到取消、丢失租约或不可恢复错误，不再固定重试两次后终止。Follow-up 继续前先持久化中间 assistant 条目；被阻止的工具调用将执行记录标记为 interrupted；ArtifactCollector 在 Register/Close 全程持锁并清理状态写入失败的文件；Shutdown 仅释放自己清空的 SubmissionCoordinator；ownership cache 以 1024 上限淘汰条目；Cron `Stop` 有界等待、`RunNow` 不再与 WaitGroup 竞态、持久化完成失败会反映到作业状态、DOM+DOW 调度遵守月份约束。

- **会话与知识库持久化修复。** 入口写入路径改为检查权限而不打开/关闭数据库文件（避免剥离 POSIX 锁）；删除会话会删除 `session_child_runs`，并在会话已不存在时重试清理 EventStore；版本高于当前构建的 schema 会被拒绝而不触发重建，migration 22 幂等，`requiredSchema` 检查 `rows.Err`，兼容重建只在 schema 形状错误时触发。EventStore manifest 写入失败会留下可恢复布局，而不是在部分状态后让 Append 失败；知识库删除显式级联清理全部 `knowledge_*` 子表与快照/FTS，legacy 迁移增加跨进程锁，后台索引任务在关闭时取消并等待。`RunInTx` 在 Commit 失败时回滚，DAO 动态标识符使用白名单，LIKE 前缀转义元字符。

- **Serve、ACP 与客户端修复。** files/git API 的草稿 `path` 目标按 `allowedWorkDirs` 校验；ACP `manage/mcp/set` 避免在读循环中同步重载造成阻塞；ACP 只读探测与 Cron 任务保持有界并发；macOS Seatbelt 只读路径保持只读；SSE/WebSocket 请求清除继承的 HTTP 超时，CORS 预检不再返回 401；轨迹与 provider tool 端点执行请求上限；Native 的关闭、取消与新建会话流程不再遗留孤儿 ACP 进程或丢失输入。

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

## v1.3.108

### 💥 行为变更

- **Router 不再使用 profile 级 `roles` 或 `writeRoots`。** `role` 现在是每次委派可选传入的语义提示（默认 `investigate`），`write_scope` 是可选任务元数据，用于提示词、审计与重叠检查。写入角色不再强制要求 scope，但只有任务声明非空 scope 时，MothX 才会提供可选的 `fs/write_text_file` 桥。这是正确性修复，而不是声称能够 containment：外部 ACP Agent 会运行自己的工具，上述字段都无法限制它的写入。真正的写入隔离仍是受管独立子级 worktree 加 `subagent_integrate`；主工作区并行写入仍是显式的操作者信任。旧 `settings.json` 中的值仍可解析，但会被忽略，也不再出现在 TUI、Runtime 目录、WebUI 或 Desktop 中。现在只配置 command、enabled 与 permission policy 即可把 MothX 自身作为 ACP worker 使用。
- **主循环的迭代预算初始上限提高到 400 轮，续期后最高 600 轮。** Agent 主循环的默认初始迭代上限从 200 提高到 400，续期天花板为 600，因此在持续有进展的长任务会在预算压力提示出现前多跑一倍轮数。`extend_budget` 仍保留 2 次续期，但每次的放大量改为按 Soft->Hard headroom 推导，使两次续期恰好填满（400 -> 500 -> 600）；不调用续期的 run 就在 400 轮停止。配套上限同步放大：卡住检测的静默轮数阈值提高到 195（原 95），渠道 run 的 `maxTurns` 默认提高到 180（原 90），子代理 / workflow worker 的 `max_iterations` 默认提高到 100（原 50）。显式传入软上限的调用方仍使用惯例的 2 倍硬上限。

### ✨ 新功能

- **内置新增 12 个按职责命名的主角团。** 内置目录现在包含 backend-platform、web-frontend、mobile-crossplatform、systems-lowlevel、enterprise-jvm-dotnet、qa-testing、security-compliance、devops-sre、data-ml-ai、product-architecture、docs-research 与 agent-platform，在原有 software-company 与 frontend-developer 之外新增 58 个职责制角色（例如「后端负责人」「数据库与迁移负责人」）。每个团长获得与「一人公司」相同的名册与调度纪律；成员显示名使用职责而非真人姓名。嵌入式资源使二进制增加约 142 KB；没有复制 ECC 的技能脚本：每个团附带一个原创的聚焦 `SKILL.md`，角色职责则蒸馏为有界 persona。WebUI 同时为这些内置分类补充了本地化标签。
- **新增 SenseNova（商汤日日新）提供商。** 内置 `sensenova` 预设使用 SenseNova Token Plan 端点 `https://token.sensenova.cn/v1` 与 OpenAI 兼容的 `openai-chat` 协议，读取 `${SENSENOVA_API_KEY}`，并注册 `sensenova` 厂商适配器以支持 `sensenova.cn` Base URL 自动识别；内置 `sensenova-6.8-flash` 与 `sensenova-6.8-flash-lite`，均提供 1,000,000 tokens 上下文窗口、131,072 tokens 最大输出、推理支持，以及 `text`/`image` 多模态输入。
- **Router 模式目前仍是 Beta（预览）模式。** Router 以及为它提供 worker 的 `acpAgents` profile 都是评估功能，而非生产契约：工具面、profile 结构与生命周期可能在任何版本中变更，且不提供兼容性迁移路径；Router 仍被有意排除在 `defaultMode` 之外（遗留的 `defaultMode: router` 依旧解析为只读的 `plan`）。请在临时会话中用 Router 试用外部 ACP worker，不要依赖它做无人值守或生产环境的工作流。TUI、CLI、WebUI 与 Desktop 入口投影的都是同一份 Runtime 行为，因此该评估对所有入口同等适用。现在所有 Router 界面都会明示这一点：TUI 状态栏、模式循环、`/router` 面板与 `/mode` 输出，以及 WebUI 与 Desktop 的 composer，都带有 Beta / 预览标记。

- **Desktop 现在可以进入 Router 模式。** composer 新增 Router 控件，列出已配置的外部 ACP worker 并把所选者绑定到会话。Desktop 仍是纯 ACP 投影：目录来自既有的 `mothx/manage/acp/profiles/list`，激活来自新增的加性投影 `mothx/manage/router/activate`，两者都委派给共享的 Runtime 激活路径，因此 Desktop 无法到达 TUI、CLI 或 WebUI 到不了的 Router 状态。该控件以新的 `manageRouter` feature key 为门槛，选择结果绝不进入 Electron 私有存储。
- **WebUI 现在可以进入 Router 模式。** composer 新增 Router 按钮，列出已配置的外部 ACP worker 并把所选者绑定到会话。目录来自 `GET /api/acp/profiles`，它与 TUI 面板渲染的是同一份 Runtime 目录，因此可用性与校验结论保持单一事实，而不是在浏览器端重新计算。激活走 `POST /api/sessions/<id>/router`，它委派给共享的 Runtime 激活路径，因此 WebUI 无法到达 TUI 或 CLI 到不了的 Router 状态：profile 校验、非阻塞审批策略、空闲围栏、来源策略与持久化的 mode 条目都仍由 Runtime 独占。渠道会话按设计仍然排除，因为微信与飞书被来源强制为 yolo，永远不能选择 Router。
- **Router profile 现在可以选择开启并行写入主工作区。** ACP profile 可设置 `allowParallelBaseWorkspaceWrites`，让以会话工作区（而非受管独立 worktree）为目标的写入角色 worker 并发运行，而不再独占它。默认仍为独占，因此每个既有 `settings.json` profile 行为不变。这是显式的可执行代码信任，而不是性能默认值：外部 ACP Agent 会运行自己的工具，MothX 无法把它的写入限制在声明的 `write_scope` 内，两个 worker 仍可能改到同一个文件。配置的 `maxConcurrentChildren` 上限依然生效；Runtime 仍会拒绝与存活 base writer 声明 `write_scope` 重叠的并行 writer，因为这种重叠是静态可见的；`mothx doctor` 与 `/router` 面板会报告该开关，让残余风险保持可见。受管独立 worktree 加 `subagent_integrate` 仍是更安全的默认方案。
- **Router 模式现在支持多个异步外部 ACP worker。** 除阻塞式 `delegate_subagent` 外，Router 还暴露 `subagent_spawn`、`subagent_status`、`subagent_wait`、`subagent_send` 与 `subagent_destroy`。spawn 接受同样的已绑定 `agent` 允许列表与有界 role/scope/deliverable/verification 契约，立即返回 manager handle。Runtime 在创建子级时预留按角色计数的许可：与存活 writer 冲突的 spawn、或 writer 与任意存活 reader 冲突时同步失败；只读 worker 则可并发到 profile 上限。`subagent_wait(handle: ...)` 直接等待既有 manager 状态，不依赖团队 mailbox；`subagent_send` 在同一远程 session 上继续一次后续 turn。外部完成通知也会以 child handle 为身份进入会话 mailbox。Router 会拒绝本地参数（`member`、`mode`、`work_dir`、`worktree`、`tools`、`max_iterations`）；`subagent_answer` 仍不可用，因为 ACP 决策统一走父级 `DecisionService`。Router 与 Expert Team 互斥；单人格 expert 仍兼容。
- **空闲会话现在会在外部 worker 完成时自动唤醒。** Runtime 会把一波 mailbox 完成通知合并成一个规范 lead Run（25ms 防抖，500ms 上限），通过共享 submission coordinator 与 `ExecutionRuntime` 准入，并使用 system-injected 上下文作为种子，而不是伪造用户消息。TUI、ACP 与 Serve/WebUI 投影同一个 Run 的事件；唤醒 Run 的终态由 Runtime 唯一写入，取消、审批与提问继续走既有 execution/decision 路径。不会创建适配器私有队列、定时器或第二套事件流。
- **Router 会话可以绑定一个有序的外部 ACP worker 允许列表。** `/router id1,id2` 与 `mothx --router --acp-agent id1,id2` 会为每个所选 profile 持久化各自的非阻塞审批策略；第一个 profile 是默认目标。`delegate_subagent` 与 `subagent_spawn` 接受任一已绑定 ID（单个 worker 仍是 schema `const`，多个 worker 变为 schema `enum`），已配置但未绑定的 profile 会被拒绝并给出纠正上下文。`ACPChildBackend` 按请求 profile 解析，而不是假定主 profile；任务契约记录实际选中的目标。

- **TUI 与 CLI 现在可以为已配置的外部 ACP worker 激活 Router 模式。** `/router` 打开 ACP worker 面板（列出/新增/编辑/删除/激活 profile）；`/router <profile>` 与 `mothx --router --acp-agent <profile>` 直接激活，三者都走同一条 Runtime 激活路径：profile 必须存在于 `acpAgents`、已启用且使用非交互权限策略；会话必须空闲且来源未被强制为 yolo；Router binding 先于 mode 落盘，因此激活失败会留在非 Router 状态。面板只通过唯一的 `config.SaveACPAgentProfiles` 校验与写入入口持久化，因此空的 `command[0]`、重复 ID 或无效 transport/URL 都会在写入前被拒绝。激活只负责指定 worker，非交互审批策略由 Runtime 按 profile 记录，并拒绝不一致的显式值。手工编辑或旧版本遗留的 `defaultMode: router` 会在加载与解析时被归一化为只读的 `plan` 模式，而不是让每个新会话的 Agent 构建失败；该回退绝不会放大为完全访问。 没有 binding 时，通用模式切换不能选择 `router`：`router` 已从 Tab 模式循环与 `defaultMode` 循环中移除，且 Agent 构建在无可用 binding 时对 Router 失败关闭，因此持久化默认值或过期的适配器取值都不会造出「委派必然失败」的 Router 工具面。TUI 的所有模式写入（`/mode`、Tab 循环、`/systeminit`、修改 `defaultMode` 设置）现在都经过共享 Runtime，适配器不再只改本地状态、导致重开时回放旧模式。会话在其他适配器重新打开、或无模式参数恢复时，会回放持久化模式（包括 Router）。直接编辑 `settings.json` 依然受支持且同样需要谨慎；外部委派已通过 Router 可用。

- **Router 模式可以把任务委派给已配置的外部 ACP 编码 Agent。** Router 绑定的 `delegate_subagent` 通过共享 Runtime 启动一个阻塞式外部 worker：Agent Core 只拿到事件/输入代理，profile 策略、有界任务契约、唯一终态事件与进程 containment 都由 Runtime 负责。Router lead 会看到带 `agent` 身份的文本、思考、工具、计划与用量投影；阻塞返回值附带标记为 `worker-reported` 的有界 `worker` 元数据，子级事件投影保留完整的流式文本，而 lead 只收到有界信封。远端 `session/request_permission` 会写入共享决策账本，并按 profile 的 `auto_allow_once`/`auto_reject` 立即作答，只选择对方实际提供的一次性选项。取消会发送 `session/cancel`、把所有待处理请求回答为 cancelled，并回收整个进程树（Unix 进程组、Windows Job Object）。外部子级传输不依赖持久化、provider 或适配器；`mothx doctor` 现在可在不启动 worker 的情况下校验 profile 形状与可执行文件可用性。ACP profile 的 `maxConcurrentChildren` 现在按会话真实执行：只读角色可以并发到配置上限；在 Runtime 受管独立 worktree 中执行的 `implement` worker 可与 reader 并存，而主工作区 writer 仍双向独占。`mothx doctor` 与 `/router` 面板会分别报告配置值和实际执行值。
- **Router 现在复用同一个 ACP 进程承载多个隔离的远端 session，协商附件投递，并提供有界文件系统/终端桥。** Runtime 连接池对每个 profile/workdir 最多初始化一个进程，在其中创建彼此隔离的远端 session，并按 `sessionId` 分流 `session/update` 与反向权限请求；关闭 Runtime 时连接池只关闭一次。Router 工具接受 Runtime 输入资源 ID 作为 `attachments`；Runtime 会校验归属、大小与 SHA-256，只有 Agent 声明了对应 `promptCapabilities` 时才发送 ACP image、audio 或 embedded resource，嵌入资源使用不透明的 Runtime URN，不会指向一个并不包含会话附件的 worktree `file://` 路径。未支持的内容会连同 Runtime 资源 ID 与会话相对路径明确披露，而不是静默丢弃。绑定 Runtime Registry 时，客户端会声明 `fs.readTextFile`，并通过与本地 read 工具相同的工作区根与符号链接围栏提供有界 UTF-8 读取；带非空 `write_scope` 的写入角色任务可以使用 `fs/write_text_file`，`"terminal": true` 的 profile 获得受进程组回收保护的终端桥。只有 Agent 声明 `sessionCapabilities.additionalDirectories` 时才会发送 `additionalDirectories`。
- **ACP 传输正确性与子级历史已统一。** 反向 `$/cancel_request` 只取消匹配中的请求并返回 ACP `-32800`；`session/close` 把已关闭/未知 session 视为成功。重连时优先使用 `session/resume`，仅当 Agent 只声明历史回放能力时回退 `session/load`。本地子 Agent 现在与 ACP 子级写入同一条 `session_child_runs`，包含 transcript、父 Run、工作目录、状态与时间戳。
- **外部 ACP worker 可以使用标准远程传输。** `acpAgents` profile 可将 `transport` 设为 `websocket` 或 `http` 并提供管理员配置的 `url`；省略时保持现有的受控 stdio 启动。纯传输 ACP client 支持远程 RFD 的 cookie 亲和、`https://` 的 HTTP/2 要求、同步 `initialize` 加异步 POST 响应、connection/session 两级 SSE 流、`Acp-Connection-Id`/`Acp-Session-Id` 路由（包括反向请求响应）、有界帧、JSON-RPC batch 拒绝与 DELETE 关闭。远程 profile 会拒绝 `command`、`environment`、内嵌凭据与 scheme 不匹配。Runtime 连接池按传输和端点建 key，因此远程 session 复用一个已初始化连接而不会与 stdio worker 混用；策略、决策、子级身份、规范事件与终态仍由 Runtime 独占。
- **一个 ACP 连接现在同时服务只读与写角色 session。** 连接池不再按单次任务的 write 标记拆分。只要连接绑定了 Registry，即使第一个任务是只读的，能力并集也会广播 `fs.writeTextFile`；但每个 session 的 handler 仍独立校验自身任务角色、非空写入范围、工作区围栏与符号链接解析后的真实路径。read/terminal 能力同理：连接广播 Runtime 能执行的能力，不允许该能力的 session 会收到 `-32601`。这样保持 ACP 固有的“单进程/单连接、多隔离 session”模型，而不是为每种角色再启动一个 worker。
- **外部 ACP worker 现在会正确使用受管子级 worktree，并保留有界 change-set。** `AgentManager` 解析出的 worktree 会作为可信构建元数据传给 ACP backend，而不再被会话目录覆盖。worker 的 `fs/read_text_file`、受范围约束的 `fs/write_text_file` 与 `terminal/*` 桥使用以该 worktree 为根的隔离 Registry/sandbox，因此不能读写主会话工作区；共享文件锁与原子写入路径保持不变。每次终态路径上，Runtime 都会采集有界快照：base/head revision、变更路径状态、unified/binary patch，以及带 SHA-256 摘要的有界未跟踪文件内容。Migration 56 在 `session_child_runs` 中持久化 `worktree_id`、`base_revision`、`change_set_json` 与 `change_set_error`；截断或失败会显式记录，绝不会被静默集成。Router 的 `subagent_integrate` 通过唯一的独占 Runtime 通道应用选定快照：先重新校验 digest、成功终态、截断状态与受管 worktree 身份，再应用 tracked patch 与 untracked 字节；git 冲突会作为结构化证据返回，并通过 migration 57 记录 `integration_id`、`integration_digest`、`integration_status`、`integration_error` 与 `integrated_at`。多选集成是事务性的：若后续快照冲突，同一请求中已应用的快照会回滚并更新证据。无法采集的未跟踪项（符号链接、特殊文件、不可读路径）会标记快照截断，而不是静默省略。重复选择同一 `{handle, digest}` 是幂等的。


- **Serve Web UI 新增动态多会话工作台。** `/chat` 现支持会话标签、最多 4 个窗格分屏（菜单/拖拽）、每个 pane 独立的 composer 与模型/草稿状态、布局持久化和移动端单窗格投影。应用级唯一的 `session-stream` 调度器是 `/ws/runs` 的唯一消费者并接管 SSE 回退，因此关闭一个 pane 不会中断其他后台会话的流。各 pane 直接渲染 canonical `sessionRunStates`，溢出的标签可通过“全部标签”菜单访问；审批与提问在所属 pane 的浮层中完成，后台待处理只显示标签与全局 attention 徽标，不会抢占焦点；超过 4 个窗格或标签上限的布局操作会被拒绝并提示原因。旧的单会话回退及其 `?workbench=0`/设置开关已移除，`/chat` 始终是工作台；只读 Plan dock 从焦点会话的最新 plan 消息派生，不新增存储、工具或后端端点。composer 文本在切换标签时保留；带 providerRef 的附件可跨刷新恢复，仅带 dataUrl 的附件在刷新后会提示重新选择。标签条内拖拽现在始终按同窗格重排处理，不再被误判为边缘分屏；第二个浏览器标签页会恢复共享的最近布局，并按 last-write-wins 保持可恢复。每个会话的滚动位置在切换标签后保留；关闭仍在运行的会话标签时会给出一次后台继续提示，而不是静默丢弃。 工作台标签条与 icon-only 工具条已收紧并适配明暗主题；composer 对齐 Desktop：折叠的模型+模式入口可展开 plan/agent/yolo/os 模式、Work/Code 显示模式与 provider/model/主角团选择，会话目录移到聊天头部。

- **Serve 新增带认证的交互式终端。** `features.terminal` 通过 `/api/terminals` 与 `/ws/terminals/` 暴露由 `internal/terminal`（Unix 使用 creack/pty，Windows 使用 ConPTY）驱动的 xterm.js PTY 面板。终端绑定焦点会话的 cwd，继承 serve 进程环境，支持 resize/replay/takeover，并按“回环或已认证监听”策略授权；它不创建 Run、不写 transcript、不占 Runtime lease，也不在 sandbox 内运行。Linux 上 shell 还带有 `Pdeathsig`，不会在 serve 退出后残留；Windows 则提供仅在该平台运行的 ConPTY start/input/resize/exit 往返测试作为实机门禁。 终端配置（含显式 `enabled: false`、shell、资源上限与 allowedOrigins）在 `serve.json` 保存/重载后完整保留。状态栏会显示服务端输出反压，不再把它误判为断线；serve 只记录终端创建/退出/终止的生命周期元数据，不记录输入或输出。

- **TUI 状态栏新增实时生成速度。** Agent 流式输出期间，底部状态栏会在耗时旁显示估算的 `tok/s` 速度；该值基于最近一个短窗口内的流式输出增量计算，在没有新 Token 到达时（例如执行工具或等待审批期间）自动隐藏。加载提示行同时显示本次运行的估算生成 Token 总数。

- **TUI 新增就地 MCP 管理面板，远端 MCP 遵循当前 Streamable HTTP 版本。** `/mcpmgr [project|global]` 在当前作用域的 `mcp.json` 上打开面板，可逐字段新增、编辑、删除、启用或关闭服务器（先选传输类型，再填写名称、端点或命令、参数、环境变量、请求头与启用状态），取代旧的 `/init_mcp` 与 `/mcps`；变更仅修改配置，执行 `/reload` 后生效。HTTP MCP 客户端现在会在 `initialize` 阶段协商协议版本，并在 `MCP-Protocol-Version` 中发送该版本，声明 `Accept: application/json, text/event-stream`，拒绝既非 JSON 也非 `text/event-stream` 的响应，且不再跟随已配置端点的重定向，避免凭据与请求体泄漏到其他来源。`tools/call` 结果会保留 `structuredContent` 以及标准 `resource`/`resource_link` 块并转为模型可读文本，而不再丢弃。

### 🐛 问题修复

- **TUI `/settings` 中默认关闭的开关现在可以正常打开。** 设置面板此前会让可选布尔值在“自动”（`nil`）与显式值之间循环，但 `config.LoadSettings()` 会用 `DefaultSettings` 补齐缺失值，因此第一次切换写入的是 `nil`，重新加载后又变回默认的 `false`。`webSearch.enabled`（以及同样形态的 `imageGeneration.enabled` 与 `enableArtifact`）因此无法从 TUI 打开。现在每次切换都会翻转有效值并始终写入显式布尔值。
- **激活 Router ACP profile 不再卡死 TUI。** 此前激活直接在 Bubble Tea 更新循环中同步执行 `SessionRuntime.ActivateRouter`，Runtime 为激活而做的会话 reload 与 binding/mode 写入会使输入、渲染和取消在整个 reload 期间全部阻塞，大体积 `sessions.db` 下可持续数秒。现在激活改为 `tea.Cmd`：更新循环保持响应，面板显示进行中状态并拒绝其他面板按键与并发提交，结果通过消息回到更新循环后才应用 Runtime 解析出的模式与工具面。校验、idle fence、source policy、持久化与写入顺序仍由 Runtime 独占。
- **Router 会话现在可以正常 spawn 外部 ACP worker。** 此前只有当适配器开启了 multi-agent、delegate 或 workflow 能力时，lead agent 才会被注册进 `AgentManager`，但 Router 模式并不依赖这些开关就会装上同样的委派工具面。结果是每次 spawn 都会以 `create sub-agent: parent agent agent-master not found` 失败，已正确配置并激活的 worker 根本不会被执行到。现在该判定由 Runtime 通过 `ManagerBackedToolsEnabled` 独占，Router 与常规能力一并计入，所有入口（TUI、CLI、WebUI/API、ACP/Desktop）都据此注册 lead。此外，TUI、WebUI 与 ACP 的工具组同步现在从 Runtime 而非适配器自有字段解析模式，因此恢复或刚刚激活的 Router 会话装上的是 Router 委派工具面而不是错误的那一套；ACP/Desktop 下的 Router 会话也会获得其按会话绑定 worker 所需的会话级 manager。
- **激活后的 manager 创建与工具组同步现在只有一个 Runtime 入口。** TUI、CLI、WebUI/API、ACP 与 channels 此前各自重复实现同一段“判断是否需要 manager、创建或复用、再安装/卸载 manager 绑定的工具组”逻辑，因此刚激活的 Router 会话可能装上 `delegate_subagent` 却没有一个真正拥有该会话的 manager（专家切换后也可能继续复用旧 manager）。现在 `SessionRuntime.ReconcileManagerBackedTools` 独占该决策：它使用共享能力判定（包含绑定团队与 Router），只在需要或显式重建时构造，构造失败时保留当前句柄，并始终针对最终返回的 manager 重新同步工具组。适配器只提供能力策略、当前句柄与构造工厂；TUI/CLI 通过显式的 `RequireManager` 策略保留 root agent、ESM 与 cron 所需的 manager，而不是再维护一套实现。
- **TUI 的 `/browser` 命令现在能真正启用浏览器自动化。** 该命令此前只修改 TUI 本地的工具注册表，因此浏览器工具会在首次提问创建并绑定会话时再次被悄悄移除：共享 Runtime 会依据过期的能力状态重新加载资源，在构建 Agent 之前注销该工具。现在该命令改为经 Runtime 自身的能力路径执行，工具、对应 Skill 提示词与持久化的会话能力保持为同一个事实。Runtime 也会在构建、附着、能力更新与资源刷新之间保持浏览器能力一致；在首次提问之前打开的浏览器开关会被持久化到该提问所创建的会话上，因此重新打开该会话时浏览器支持依然处于开启状态。
- **注册 MCP 服务器不再需要重启客户端，绑定旧协议版本的远端服务器也能正常连接。** 此前新增或修改 MCP 服务器只写入 `mcp.json`，必须完整重启客户端后 Agent 才能感知；现在 TUI `/mcpmgr` 面板、Serve Web UI 的 `/api/mcp` 端点与 ACP 的 `mothx/manage/mcp/set` 方法都会经共享 Runtime 就地重连受影响的服务器。MCP 工具按服务器归属，重连只替换该服务器自己的工具集合，并会移除已删除或已关闭服务器遗留的工具，不影响其他服务器与内置工具。已在执行的运行仍使用构建时冻结的工具集合，变更在下一次运行时生效。重连失败会保留此前可用的配置，不会把它一并拆除。协议协商也不再强制要求最新版本：服务端以 `2025-06-18`、`2025-03-26` 或 `2024-11-05` 回应 `initialize` 时均被接受，且只有定义了 `MCP-Protocol-Version` 的版本才会发送该请求头。未知版本仍会被拒绝，不会谎称兼容。
- **Router 的外部 ACP worker 路径已完成加固。** ACP 客户端不再在传输读取方可能发送时关闭通知通道，因此 worker 退出或取消不会因并发发送而 panic；当最终响应与传输终态同时就绪时，也会优先返回响应。入站帧改为分片限长读取，超长行在分配完整 payload 之前即被拒绝。单个 Router worker 仍是 schema `const`，多 worker 绑定变为仅限已绑定 ID 的 `enum`。本地子 Agent 参数（`mode`、`work_dir`、`worktree`、`tools`、`max_iterations`）会明确拒绝而不是静默忽略。ACP 权限取消现在也经过 `DecisionService`，解析提交失败时在写入终态行后清除内存中的 pending；输出截断保留 UTF-8 字符边界；Windows worker 以 suspended 状态启动，加入 Job Object 后才恢复线程。
- **异步 spawn 的外部 worker 不再随创建它的 lead turn 一起被取消。** 通过 `subagent_spawn` 启动的 worker 之前从 spawn 方 lead 的 run 派生运行上下文，而该上下文会在 lead run 到达终态时被取消。于是每一个 spawned worker 都在 lead 结束自己那一轮的瞬间被取消：并发扇出从未真正跑到完成，worker 上报的是 `canceled` 而不是结果。现在 spawned worker 运行在与 lead 取消信号脱钩、但保留其 values 的上下文上，同时仍可经 manager 取消，因此 `subagent_destroy` 与 Runtime shutdown 依然能终止它。阻塞式 `delegate_subagent` 路径保持不变：它本就应该随 lead turn 一起结束。该缺陷位于共享的 Agent Core 而非某个适配器，因此影响所有入口。
- **外部 worker 完成通知现在在会话 mailbox 中携带规范 child handle。** 之前 spawn 的 ACP worker 会以空 member ID 入队，导致 mailbox 项无法据此行动，错误提示也会指向不存在的本地成员。现在完成通知使用 child handle，标记为 external，并把后续指引指向 `subagent_status`/`subagent_send`；它仍通过既有 manager monitor 与 mailbox drain 传递，不引入第二套 child 状态机。
- **外部 worker 的终态元数据不再陈旧。** `subagent_status` 与 `subagent_wait` 之前只投影子级创建时的元数据，因此已完成的 worker 从不会显示 `changeSetDigest`、截断标记或 change-set 采集错误。共享 manager 现在会在状态迁移时刷新 backend 元数据，使 `subagent_integrate` 可以直接使用准确证据，而不必只依赖阻塞式 delegate 返回值。
- **TUI 取消与退出路径不再重复写入自动续跑的终态。** mailbox-wake Run 的终态事务由 Runtime 独占，因此即使 `abortPendingRequest`/`finalizeForQuit` 经 `resetAgent` 到达适配器的 `finish`，该投影现在也是 no-op。取消仍会停止同一个 `ExecutionRuntime` Run，只移除了第二次终态写入。

- **ESM 目标编辑不会被并发协调器写入覆盖，孤立 Run 也不再阻塞控制。** ESM 目标的所有读改写路径现在都在 `BEGIN IMMEDIATE` 事务内执行，worker 进度写入不会再把它在用户编辑提交前读到的旧 objective 写回。pause/resume/clear 同时允许一个没有有效 lease、等待恢复的 canonical Run，因此中断的本地准入不会让目标永久不可控制。终端控制还会把不支持平台报告为 `501 terminal_unsupported` 而不是 `terminal_disabled`，Unix PTY 的 build tag 也与受支持平台集合对齐，使 `aix` 等目标编译到显式的 `ErrUnsupported` 实现。

- **交互终端生命周期无数据竞争，会跟随焦点，并持续显示安全边界。** PTY 读取/等待循环现在在创建时直接接收句柄，结束路径在锁内清空终端句柄，既消除了数据竞争，也消除了短命 shell 在启动期间退出时可能触发的空指针窗口；列出/附加终端时通过加锁的 `Size()` 读取尺寸，而不是访问未同步字段。切换工作台焦点会话时，现在会释放旧会话的 shell 并为新 cwd 创建终端，不再留下绑定到上一个会话的旧终端；终端 id 失效（如 serve 重启）后会停止重试，由“重新连接”按钮创建新 shell。终端状态栏现在持续标明 shell 不受沙箱保护、继承 serve 进程用户与环境变量，并展示 `/api/status` 上报的占位认证 token 警告；浏览器冒烟测试对提示与焦点重绑定均有断言。关闭活动 shell 时现在会在进程退出后立即返回，仅在宽限期后升级为 SIGKILL，不再每次都等待 2 秒；浏览器 cookie 会话不再收到长期 terminal token；被拒绝的配置更新在回滚前不会先应用终端限制或杀掉 shell；Windows ConPTY 包装现在保证句柄只关闭一次，并把 shell 加入 kill-on-close Job Object，终端关闭后遗留的后台子进程不会继续运行。

- **交互终端的恢复、焦点与安全提示已补齐。** 终端 dock 会始终提示它与可能正在运行的 Agent 共享焦点会话 cwd，并在 canonical execution 快照为本地或另一进程执行时升级警告。页面刷新会重新 attach 该标签页记录的 detached shell，而不是泄漏旧终端再新建一个；shell 已退出或终端 id 失效后，“重新连接”会创建新终端。xterm 样式已加载，`@xterm/xterm`/`@xterm/addon-fit` 改为精确 pin；PTY read loop 在发布 exit 帧前等待 `cmd.Wait`，非零退出码不再被误报为 0。工作台新增 1000 步 property test，并据此修复 Draft trajectory 模式持久化、删除 group/应用预设后的焦点修复、分隔权重精确夹紧、分页会话标签对账、命令建议重复 DOM id 与移动端右键菜单目标。

- **在 `/chat` 之外创建的新任务不会再因工作台重新挂载而丢失。** 工作台 hydration 改为应用启动时的一次性步骤，不再在懒加载的 Chat 视图每次挂载时重新读取 `localStorage`。此前从 Sidebar/Sessions 新建 Draft 后，若 300ms 持久化防抖尚未触发就切回 `/chat`，旧布局会覆盖内存中的新任务；现在应用启动后内存状态即权威，新开的页面仍会继承共享的最近布局。浏览器与单测均覆盖重新挂载和延迟 hydration 路径。

- **会话内容写入收敛为单一裁决，split 存储可无损修复。** 消息、工具结果、模式/思考层级/标题变更以及对话 turn 边界现在都以持久化的 `sessions.content_store` 为准，不再信任当前 handle 的内存状态；在别的进程迁移之前打开的进程会采纳已提交的事件日志，而不是继续写入已被回收的 SQLite transcript，也不会再误报 `session was modified by another process`。打开会话现在是只读的：不再回收 legacy payload 行、不翻转存储、不重置日志；legacy 重复行只能由持有内容租约的围栏回收删除，且在翻转后的冷静期之后进行，并在 DELETE 内重新校验覆盖关系。旧构建在翻转后追加的行会被识别为 split 存储并完整保留。`mothx doctor` 会报告 split 会话，并单独报告「事件日志侧 turn 边界找不到对应 marker」的会话（内容在事件日志接管之前就已丢失：这些 turn 仍可读取但无法 fork，doctor 会如实报告而不是显示一切正常）。`mothx doctor --repair-session-content [all|SESSION_ID]` 会增量采纳未覆盖内容、翻译 turn 边界并幂等回收已覆盖的重复行，`--json` 输出逐会话结果。新增架构守卫会拒绝第二处 content store 路由、会写入存储的 open 路径，以及任何按内存模式选择写入分支的代码。**升级时请统一所有 MothX 二进制，并在修复前退出并重启每一个正在运行的进程（TUI、serve、Desktop 捆绑的 `mothx acp`）。** 新构建无法阻止混合构建窗口，但不会再丢内容：它会同时保留两份存储，直到修复入口采纳差异。

- **MothX Native 的 Linux 窗口不再出现第二条标题栏，页面外也不再套一圈透明阴影。** 客户端此前请求隐藏标题栏，于是 Wayland 下 GTK 会自己装饰窗口：一条不可见的 header bar 把 CSD 阴影和边框画在页面四周，窗口从页面外侧一点点开始缩放；部分窗口管理器同时还会再加一层自己的装饰，应用自绘的标题栏就叠在两者之上。现在 Linux 窗口改为无边框并关闭 GTK 阴影：向 Wayland 合成器声明由应用自行装饰，合成器不再添加标题栏，GTK 也不再绘制 CSD，标题栏只由应用画一份。无边框 Linux 窗口的最外 5 px 会用于缩放，因此自绘控件与拖拽区现在让开这一圈（标题栏加高 5 px，窗口按钮内缩），点最小化/最大化/关闭不会再变成缩放窗口。macOS 与 Windows 保持原有的隐藏标题栏行为；标题栏同时为自己画的底部分隔线预留了高度，此前它会压住 macOS 控件 1 像素。

- **MothX Native 的内联图片与产物预览不再溢出或塌陷。** 聊天内联图片以不超过其原始尺寸为上限，并被约束在气泡/卡片的可用宽度内；助手消息携带的图片块现在也会渲染。计划面板打开时转录列获得确定高度，虚拟化行不再塌陷或裁剪图片内容。产物预览在窗口内自适应且不放大，首页 logo 完整显示，零透明度的应用背景遮罩不再绘制。

## v1.3.107

### ✨ 新功能

- **源盾已成为默认 SkillHub 市场。** MothX 新增源盾原生客户端，支持搜索、详情、文件、安全审计与下载，并在市场顺序中优先于 SkillHub.cn 与 ClawHub.ai，同时迁移旧的 `skillhub.cn` 默认值。该市场通过 ACP、Serve、TUI、Web UI 与 Desktop 统一投影；Web UI 与 Desktop 还获得新的市场布局与右侧详情抽屉。下载时使用 `X-Client-Source: MothX` 标识 MothX，带 `X-Skill-SHA256` 的归档会在解压前校验。安全审计中的疑似结果改用琥珀色警告样式，与确认风险保持区分。

- **新增 `mothx maintenance` 检查与压缩会话数据库。** `status` 报告转录/工具记录计数、数据库大小与可回收空闲页；`vacuum` 执行 SQLite VACUUM 并报告结果，`--dry-run` 可预览。该命令不会删除消息，也不会按保留期清理工具执行记录；定时维护任务仍是唯一会限制终态工具记录并回填搜索索引的路径。

- **新增 Gitee/Moark 模型：`kimi-k3.1-pro` 与 `kimi-k3.1-pro-highspeed`**
  - 为 `gitee` 与 `moark` 新增 `kimi-k3.1-pro` 与 `kimi-k3.1-pro-highspeed`：默认开启思考，使用 Kimi 的 `low`/`high`/`max` 推理强度档位（MothX 的 `minimal`/`low` 映射为 `low`，`medium`/`high` 映射为 `high`，`xhigh`/`max` 映射为 `max`），支持 1M 上下文与文本+图片输入。两者均通过 `kimi` 思考格式使用经过验证的 `reasoning_effort` 参数。

- **Gitee/Moark 新增模型：`MiniMax-M3.1-Flash`**
  - 为 `gitee` 与 `moark` 新增 `MiniMax-M3.1-Flash`：通过标准 `reasoning_effort` 参数默认开启思考，支持 1M 上下文与文本+图片+视频输入；默认不发送 max_tokens。

### 💥 行为变更

- **Gitee/Moark 模型列表已重新排序以便查找。** `gitee` 与 `moark` 预设现在优先列出 `deepseek-v4.1-flash-1017`、`deepseek-v4.1-flash`，随后是 `qwen3.8-flash`、`qwen3.8-max`、`glm-5.3-flash`、`glm-5.3`、`MiniMax-M3.1-Flash`、`step-3.7-flash` 与 `auto`，其余模型按自然字母顺序排列。由于预设顺序同时是未配置默认模型时的回退顺序，未显式配置的 Gitee/Moark 会话现在会默认使用 `deepseek-v4.1-flash-1017`。

- **Serve 会话列表默认有界。** 未指定 `limit` 的 `/api/sessions` 现在只返回前 100 个会话，并附带 `total`、`limit`、`offset`、`hasMore`；可用 `limit`/`offset` 继续翻页。`scope=active` 与 `/api/sessions/active` 改为只投影内存会话池，不再加载全部历史；会话级 MCP 配置也改为按 ID 单查工作目录。

- **会话存储维护已纳入定时任务，且不会删除转录消息。** MothX 现在会投影每日一次的 `mothx-maintenance:session-storage` 任务，永久保留所有 `entries`/`sub_entries` 转录行。该任务只可能清理早于 `maintenance.toolExecutionRetentionDays` 的已完成/已放弃 `tool_execution_records`（默认 `0`，永久保留），始终保留 running/interrupted/retry-requested 记录以免不确定的工具副作用失去围栏，每次运行 `PRAGMA optimize`，并可在开启 `maintenance.vacuumSessionStorage` 时执行 `VACUUM`。

- **SQLite 启动完整性检查现在可显式关闭。** MothX 默认仍会在使用会话库前执行 `PRAGMA quick_check`。超大数据库可用 `MOTHX_SQLITE_QUICK_CHECK=off` 跳过这项固定开销；`mothx doctor` 仍会执行按需的只读完整性检查，并报告 `sessions.integrity`。

- **非托管网页搜索改用 DeepSeek Search/Fetch。** 原先通过 `webSearch` 的 provider/type/model 配置注册的 provider 搜索工具已被替换为 DeepSeek 官方 `POST /v1/tools/search` 与 `POST /v1/tools/fetch` 支撑的本地 `web_search`、`web_fetch`。OpenAI Responses 的 provider 原生托管搜索保持不变；Anthropic Messages 在 `webSearch` 启用时使用其 provider 原生托管搜索。两者都优先于本地 `web_search`。`webSearch` 现在配置 `provider`、`baseUrl` 与 `token`（未设置 token 时回退到 provider API key）；两个工具均为只读，可在 plan 模式使用。

- **新增腾讯元宝搜索后端。** `webSearch.backend` 现在可选择 `deepseek`（官方 Search/Fetch API）或 `yuanbao`（腾讯元宝 SearchPro，`POST /SearchPro`）。元宝后端发送 `{"Query": ...}`，把返回的 `Pages` 归一化为标题、URL、站点、时间、分数与正文摘要，并使用 `webSearch.token` 或 `${TENCENTCLOUD_WSA_APIKEY}` 鉴权；元宝目前只提供搜索，因此 `web_fetch` 仅在 DeepSeek 后端可用。

### ⚡ 性能

- **打开与列出会话不再重扫整库。** 当前数据库只读取一次迁移账本，打开时不再开启写事务或持有写锁；每次打开复用 EventStore 检查结果；执行事实、列表元数据与消息计数改为批量读取；级联、导出与统计投影不再逐个打开会话；搜索改为一次只读扫描，同时保持 compaction 与 content override 的语义。

- **用户背景图模式降低大面积毛玻璃成本。** 背景图生效时，应用表面遮罩、控制/标题栏、输入框与首页快捷卡使用更小的模糊半径，在保持半透明可读性的同时降低持续的 GPU 合成成本。

- **重复搜索复用未变化的 EventStore 投影。** 按物理日志指纹索引、带字节上限的缓存避免每次搜索都重放同一会话；追加或分段轮转会使缓存失效。

- **重复搜索直接复用已算好的结果页。** 查询/分页结果缓存位于候选扫描之前，因此重复的 Desktop/WebUI 历史查询不再执行列表查询，也不重放任何会话内容。缓存条目按持久化的全库写入版本失效：SQLite 触发器会在会话行、legacy payload、EventStore 投影与项目归属写入时递增版本；追加、标题/绑定/工作目录变更、删除或另一进程的写入都会使结果页失效，而不会返回过期内容。

- **会话列表不再在启动时扫描 EventStore。** 首条用户预览、最新标题与绑定元数据现在持久化到小型 SQLite 展示投影，随每个提交批次更新、随分叉复制、随事件投影重建，并由维护任务回填。列表与绑定读取优先使用投影行，缺失时仍回退到 canonical EventStore 扫描。

- **Desktop 设置页不再因后台流式 chunk 整体重渲染。** 16 个设置面板现在只订阅自己展示的连接/偏好字段，不再订阅整个应用状态。

- **会话内容搜索改为先通过派生 FTS5 索引缩小范围。** 搜索先向 trigram 全文索引查询候选会话，再只对候选做 canonical 重放校验；最终命中仍由重放决定，因此 compaction 丢弃的内容与 content override 的替换语义完全不变。索引与每次写入在同一事务内落库，随事件投影重建、随分叉复制，并在旧会话 attach 时回填；短查询、索引异常与尚未建索引的会话自动退回原全量扫描，搜索本身仍然只读。每日会话存储维护还会按最新优先回填最多 512 个尚未建索引的会话，因此历史会话不需要逐个打开也能被搜索到。

- **Desktop 流式输出与长列表滚动不再重渲染整个外壳。** 渲染进程序列化状态通知,每帧最多提交一次;转录条目改为不可变替换,未变化的 Markdown/工具卡直接跳过渲染;侧边栏、状态栏、输入框与计划面板只订阅自己展示的状态切片;视口外的转录块可跳过布局与绘制;聊天自动跟随滚动与绘制 chunk 的提交合并。

- **Desktop 首次任务列表不再逐个串行扫描会话。** ACP 列表行改用只做结构校验的 EventStore 投影,仅解析首条用户预览与最新标题/绑定,并用有界 worker 池预取当前页;真正打开会话时仍会校验全部 batch 摘要并 fail-closed。

- **Electron 不再强制所有 Linux 打包桌面走软件渲染。** 存在 `DISPLAY`/`WAYLAND_DISPLAY` 时保留 GPU 合成(可用 `MOTHX_DESKTOP_DISABLE_GPU` 显式关闭),仅当 `/dev/shm` 缺失、不可写或小于 128MB 时才启用 `/tmp` 回退。ACP 事件也会按帧合并为一次 IPC 投递,诊断日志仅在日志面板打开时才跨 IPC 推送。

- **Desktop 不再在悬停、切换主题或滚动露出内容时启动成片的过渡/动画。** Tailwind `duration-*` 不再和 `animate-in` 同时出现(此前任意悬停都会让会话行过渡所有继承属性);转录卡片不再在 `content-visibility` 滚动露出时重播入场动画;侧边栏滚动条保持恒定 8px 宽度;切换主题时会临时禁用继承颜色的过渡。

- **长时间运行的 Desktop 窗口保持有界。** 实时转录只渲染末尾 300 条(可在本地继续展开),status/retry/compaction 通知就地更新而不再累积,会话/搜索/子代理/Run 状态缓存都有上限,进度轮询不会重叠,转录查找改用索引避免每个 chunk 全表扫描,超大工具输出在展示副本中截断,`desktop.log` 在启动间按 8MB 轮转。

### 🐛 问题修复

- **卡住检测不再误判仅有推理输出的进展，并保留终止原因。** 产生推理输出的轮次现在也算进展，因此持续调用工具、但没有面向用户文本的推理模型不会再被判为卡住；既无文本也无推理的连续轮次仍会被静默循环守卫终止。`ErrAgentStuck` 现在携带静默轮次数，并通过 Run 结果与错误事件投影，Runtime `ErrorInfo` 与各适配器都可以说明循环守卫为何终止。

- **部分应用过的会话列表迁移现在会自愈。** 有些数据库在 Run 索引被加入 v49 迁移体之前就记录了 schema 版本 49，此后已记录版本会被直接跳过，`idx_session_runs_session_status_started` 永远缺失。版本 50 用 `CREATE INDEX IF NOT EXISTS` 重新声明该索引，这些数据库下次启动时收敛，新库保持不变。

- **后台 Responses 任务在挂接期间收到停止时不再记为失败。** 并发 WAL 读可能让停止操作在后台 coordinator 挂接 Agent 之前把 Run 标为 cancelling。此前该分支会落入默认 `failed` 终态，并可能遗留 provider 侧任务；现在保留 `cancelled`，并显式取消远端 Responses 任务。

## v1.3.106

### 🐛 问题修复

- **Desktop 聊天与首页背景不再渲染画布点阵。** 移除了装饰性点阵覆盖层，使背景图与表面处理在两种视图中保持干净。

## v1.3.105

### 🐛 问题修复

- **Desktop 隐藏窗口样式切换并统一平台默认值。** macOS 主机在 `desktop-store.json` 加载前即解析为 macOS 窗体，Windows/Linux 主机解析为 Windows 11 窗体；手动切换入口暂时隐藏在功能开关后，但保留实现以便后续恢复。

## v1.3.105-pre-7

### 🐛 问题修复

- **在工具调用轮次结束的 Run 现在能进入终态。** 当 assistant 消息与工具结果已经提交时，终态 turn-end 被重新挂到更早的条目下，会被叶子围栏永久拒绝，导致 Run 停留在 terminalizing 且执行租约无法释放。现在 turn-end 锚定到管理器当前叶子，TUI 也会把未完成任务映射为规范的 `RunStateIncomplete` 状态。

## v1.3.105-pre-6

### ✨ 新功能

- **Desktop 显示并查看子代理。** 会话头部现在显示当前会话的子代理数量与运行状态；点击可打开只读面板，列出全部子代理及其状态，并使用聊天窗口同一套消息、工具卡与思考块样式查看单个子代理的转录。ACP 新增 `mothx/subagent/list` 与 `mothx/subagent/messages` 只读投影及 `subagentPanel` 能力键，Desktop 不再只能依赖零散的 started/terminal 卡片。

### 🐛 问题修复

- **停止路径在 TUI/ACP 统一为共享 Runtime 决策，并修复竞态与后台终态。** ACP 的 `session/cancel` 现在在 `cancelMu` 下快照 Run ID，避免与 prompt 安装身份竞争；共享停止投影受有界 context 约束，不再阻塞 JSON-RPC 读循环。TUI 的中止/重置把 canonical stop 与终态写入移出 Bubble Tea 更新循环（退出时等待完成），避免 UI 卡顿。已被其他 owner 终态化的 canonical Run 会被本地执行收养（即使终态不同），并走完整终态广播，不再让会话永久 busy。恢复中的 Responses 后台任务被用户停止时现在记为 `cancelled` 而不是 `failed`。

## v1.3.105-pre-5

### 💥 行为变更

- **内置的 Windows BusyBox 现在要求 Windows 10 及以上。** `busybox-windows-x86.exe` 与 `busybox-windows-x86_64.exe` 改用该 fork 的 UTF-8 配置重新构建（x86_64 用 `mingw64u_defconfig`，x86 用 `mingw32w_defconfig`），带有 UTF-8 应用程序清单（`activeCodePage=UTF-8`）以及 `FEATURE_UTF8_INPUT`、`FEATURE_UTF8_CONSOLE`、`FEATURE_UTF8_AUTODETECT`、`FEATURE_UTF8_CHILD_ENV` 与 `UNICODE_SUPPORT`。非 ASCII 的 `sh -c` 命令文本现在以 UTF-8 传入 argv，不再被降级为系统 ANSI 代码页（简体中文 Windows 上为 GBK），子进程也保持 UTF-8 环境基线。由于构建时设置了 `FEATURE_FAIL_IF_UTF8_MANIFEST_UNSUPPORTED=y`，在 Windows 7/8 上 BusyBox 会拒绝启动；此时 `bash` 工具会像「BusyBox 不可用」一样自动回退到 PowerShell，命令仍可执行（只是没有 UTF-8 基线）。MothX 的支持范围仍标注为 Windows 10/11。

### 🐛 问题修复

- **Windows 捕获输出在捕获边界统一归一化。** 子进程各自决定管道编码——Python、Java、C 运行库与 shell 内建命令常用 ANSI 代码页（简体中文 Windows 上为 GBK），而 Go、Rust、Node.js 及多数 CLI 写 UTF-8，同一条命令还可能混用两者。现在不再注入针对单一运行时的环境变量，而是由 `bash` 工具通过 `platform.DecodeProcessOutput` 归一化捕获到的 stdout/stderr：非合法 UTF-8 的字节用当前代码页解码，合法 UTF-8 直接信任，混合输出则按「最大非 ASCII 连续段」分别判定。`MOTHX_WIN_OUTPUT_ENCODING=utf-8` 可强制 UTF-8，设为数字（如 `936`）可强制该代码页。

- **真正的 UTF-8 文本不再被误当作 GBK 重解码。** 两种编码在双字节序列上存在重叠，此前的「整块」启发式会对整段捕获只做一次判断，把真正的 UTF-8 文本重解码成无关的汉字（`Привет` → `袩褉懈胁械褌`，混有中文的行则变成 `涓枃`）。现在改为按非 ASCII 连续段分别判定，且仅当整条流没有更强的 UTF-8 证据时才可能翻转：只要 UTF-8 读法中存在 CJK 字符或任何 3/4 字节序列，就绝不再二次猜测；只有短的双字节片段才有资格翻转。字节本身与旧编码一致的情形（例如单个 GBK `写`）仍然照旧解码。

- **内置资产变化时会刷新已解压的 Windows BusyBox。** 已解压的副本会按 SHA-256 与内置资产比对，不同则以原子方式替换，因此升级后的 MothX 不会继续运行旧 shell。若正在运行的 BusyBox 锁住可执行映像，则本次运行继续使用旧副本，并在下次启动时重试刷新。

## v1.3.105-pre-1

### ✨ 新功能

- **Gitee/Moark 新增模型：`deepseek-v4.1-flash-1017`**
  - `gitee` 和 `moark` 两个提供商均新增 `deepseek-v4.1-flash-1017`，紧随 `deepseek-v4.1-flash` 之后且参数完全一致：1M 上下文窗口、支持思考、文本/图片输入；默认不发送 max_tokens。

- **MiniMax 新增模型：`MiniMax-M3.1-Flash`**
  - `minimax` 提供商新增 `MiniMax-M3.1-Flash`：支持思考，并经 Anthropic 兼容协议的 `output_config.effort`（adaptive thinking 格式；`minimal` 与 `low` 映射为 `low`，其余档位一一映射为 `medium`/`high`/`xhigh`/`max`）支持思考强度；1M 上下文窗口，文本/图片/视频输入。预设声明 1M 的输出上限（即整个上下文窗口），请求仍使用 MothX 常规输出 token 默认值，除非用户显式调高。

- **火山引擎下线模型移除。** 火山引擎已下线 `kimi-k2.7-code`、`doubao-seed-2.1-turbo` 与 `minimax-m3`，`volcengine`、`volcengine-agentplan`、`volcengine-codingplan` 预设不再列出这些模型（含标准版的 `doubao-seed-2-1-turbo-260628` 快照）。同名模型在 Gitee/Moark 等其他 provider 仍可使用。由于预设顺序也是未配置默认模型时的回退顺序，未配置的标准版 `volcengine` 会话现在默认使用 `doubao-seed-evolving`，而非已下线的快照模型。

- **DeepSeek V4.1 思考强度。** Gitee/Moark 与火山引擎预设中的 DeepSeek V4.1 模型现改用已经验证的 `reasoning_effort` 参数，不再只发送思考开关。MothX 的 `minimal`、`low`、`medium`、`high`、`xhigh`、`max` 与网关刻度一一对应；`off` 会发送 `none`，关闭这些网关默认开启的思考。Gitee/Moark 与火山引擎 Agent Plan 已对完整合法枚举进行实测。所有 DeepSeek V4.1 模型 ID 默认使用该格式（包括第三方网关）；仅接受旧思考开关的部署可将 `thinkingFormat` 设为 `thinking-only` 退回。

- **不支持的 `reasoning_effort` 自动降级。** 当 OpenAI 兼容端点拒绝 `reasoning_effort` 时，MothX 会立即去掉该参数重试（保留 DeepSeek V4.1 的思考开关），在重试提示中说明原因，并把该模型的兼容配置记录为 `thinkingFormat: "thinking-only"` 与 `supportsReasoningEffort: false`，后续运行不再发送该参数。此降级不消耗重试次数。

- **会话更早拒绝不可用的工作目录。** `internal/session` 成为工作目录校验的唯一 owner，Runtime API 仅做委托。创建、重开、重绑定会话，ACP `mothx/session/setWorkDir` 与消息通道解析会话时，都必须先确认目标是存在的绝对目录，才会持久化或组装沙箱及工具资源。ACP 对同目录请求不再因目录已消失而拆掉可用 Runtime；通道运行也会校验已绑定会话持久化的 cwd，而不是平台默认目录。
- **Desktop 使用显式的草稿目录模型。** 移除了遗留的 workspace 默认回退及其设置面板。Quick Start 草稿获得一个进程内 `mkdtemp` 临时目录；New Task 草稿保持未设置，直到原生目录选择器或 worktree 操作提供目录。选择历史只为下一次对话框定位便利；草稿状态携带 generation，迟到的 quick-start、picker 或 ACP 回调不会覆盖更新的 New Task。
- **Runtime 统一协调本地会话提交。** `SessionRuntime` 为每个 `(database identity, session ID)` 持有一个 FIFO `SubmissionCoordinator`，`ExecutionRuntime.Completion` 成为权威完成屏障。TUI 排队输入、ACP prompt admission、Channel/Cron/ESM/Knowledge 的准入交接、关闭、取消以及本地/外部忙碌的结构化分类共享同一生命周期，不再轮询 lease 错误或以 Agent 结束事件启动后继提交。

### 🐛 问题修复

- **会话 transcript 已具备 EventStore 迁移路径。** Runtime 绑定的会话可以把消息、工具、压缩、turn 和终态 payload 保存在按会话隔离的 append-only EventStore 中，同时由 SQLite 保留 fenced Run/lease/decision/turn 控制状态及可重建的 metadata projection。该路径包含 intent 对账、有界 fsync batch、EventStore 分页/fork/recovery 支持和损坏时 fail-closed；旧会话仍通过明确命名的兼容桥读取。读取与修复被严格分开：只有持有 lease 的追加路径才有资格截断不完整尾部或落盘可重建的 manifest，而观测型读取（`EventStore.Inspect`，因而也是会话 load、对账与各入口读取）分类损坏的方式完全相同却不会写目录 —— 打开一个会话不再可能改动其存储字节、与并发 owner 的 fsync 竞争，也不会在退出时残留目录。

- **迁移后的会话仍然保有可用的 turn 边界。** legacy `entries.seq` 是数据库全局 AUTOINCREMENT，会与共享 `sessions.db` 的所有会话交错，因而可能数值上落入另一个存储的区间却不代表任何归属。migration 现在依据持久化的 parent 链重建 transcript 顺序，并在同一个 fenced commit 事务内把每个 `conversation_turns` 区间翻译为 EventStore 位置，使 fork resolution 与 open-turn recovery 仍指向真实存在的 marker。projection 的 `turn_id`/`run_id` 改为由解码后的 marker payload 自身推导（migration 导出的 marker 其批量信封为空，此前每个迁移过的 marker 都丢失 turn 身份，静默破坏 turn 状态读取的 COALESCE 回退与 `ListOpenTurns`）。对账不再是 bind 的副作用：它作为 `ConvergeEventStore` 下沉到共享 load 路径，因此仅仅打开会话的各个入口——serve/chat、后台运行协调器、Channel、ESM、ACP 与 TUI 恢复路径——都会自行清理残留的 legacy payload 副本并修复控制行，而不再回放一份已由 EventStore 拥有的 transcript。`MigrateToEventStore` 据此拆为「对账」与唯一不可逆的 export 步骤（`exportLegacyTranscript`），`Manager.Reload()` 也改由持锁体重新载入，使采纳他路径翻转的动作不会在非可重入的 manager 互斥锁上自死锁。由更早构建翻转的会话因而在下一次 open 而非 bind 自愈；无法回放的 entry 类型（`custom`/`custom_message`）则让整个 export fail closed，而不是把它从 transcript 中静默抹掉。

- **服务端关闭不再与它承诺要 drain 的运行竞争。** 后台运行此前是先做 durable admit、然后才把活儿交给 goroutine，于是夹在这两步之间的 `Shutdown` 会留下一个没有任何人 drain 的活跃 Run，而进程此时已经开始关闭自己的 session 数据库。`SessionPool` 现在把「占用 drain 槽位」与「启动工作」分开：`ReserveBackground` 在 durable admit 之前占住槽位，`LaunchBackground` 把这份所有权搬到 executor goroutine 上，因此槽位从准入起连续持有到 executor 返回，而 `Shutdown` 会等待调用方要么启动、要么归还。释放被拆成两层——`runtimeRelease`（runtime pin 加并发槽）与 `handOffRelease`（drain 交接）——每个 executor 都把 `handOffRelease` 注册为第一个 defer，使它成为最外层因而最后执行的那个，于是 artifact collector 关闭、run context 取消、兜底终态写入与 `FinalizeRun` 全部落在 drain 之内。经 reattach 恢复的孤儿 Responses 运行也遵循同一屏障。`LaunchBackground` 刻意不像 `GoCtx` 那样从停止信号派生可取消上下文：durable Run 持有 fenced execution lease，必须走到自己的终态转换，在此取消只会把它变成孤儿。`Shutdown` 的 drain 等待现在受调用方 context 约束，超时时返回 `ctx.Err()` 而不是无限阻塞——一个永不返回的任务（等不到审批的 agent、无视 context 的 provider 流）是可用性问题，不是让进程变得杀不掉的理由；归属仍由 fenced lease 决定，提前返回绝不会把一个活跃 Run 终态化。这条顺序不变量既无法用类型表达，也无法端到端固定——审批阻塞型 fixture 可以证明永远到不了 executor 的延迟尾部，而能快速终态的 fixture 又让断言变得空洞——因此由 `internal/architecture/drain_release_guard_test.go` 静态守住：它遍历每一处 `LaunchBackground`，沿「wrapper 转发 → executor 执行」的委托链前进，检查 drain 参数是否落在由**被调方签名自身推导**的位置上，以及 executor 是否把它作为第一个 defer；四种变异证明该守卫并非空洞。

- **损坏的会话数据库现在会显示恢复指引。** TUI 不再把 SQLite 完整的 b-tree 错误作为难以理解的创建会话失败直接输出，而是指出数据库路径，明确原文件未被修改，并在停止其他进程后给出 `mothx pure --force` 归档恢复路径。

- **轮换已绑定频道会话时保留其持久目录。** 轮换继承既有会话记录的 cwd，而非平台默认目录；fenced CAS 比较规范化后的路径，因此末尾分隔符等等价存储形式仍可成功轮换，真实并发变更仍会被检测并拒绝。
- **飞书工具图片清理具备并发安全性。** 每次投递都在唯一的私有临时目录下物化图片，并在所有退出路径清理整个目录，避免并行运行互相收集文件，也不会把图片字节残留在工作目录。
- **会话事件存储迁移入口统一。** 旧会话迁移此前只在 `SessionRuntime.BindSession` 触发，因此 ACP/Desktop、Channel、ESM、后台运行等直接装配会话的入口会把老会话留在 legacy SQLite transcript 上，新建会话也停在 `sqlite` 内容存储。现在 `BindSession`、`AttachSessionResources` 与 `Builder.Build` 三条装配路径调用同一个迁移入口 `Manager.MigrateToEventStore`，不再各自新增包装方法或特殊处理：老会话被导出到按会话隔离的 EventStore、新会话被翻转到 EventStore，入口之间不再产生内容归属分歧。该入口现在可无条件调用——当会话正被其他 owner 运行时它是成功的 no-op（不阻塞 attach，legacy store 继续自洽服务，稍后空闲的 attach 再完成迁移），只有损坏或不可回放的老数据才 fail closed。
- **运行处于 terminalizing 时终止会话不再失败。** 当 durable Run 已进入已提交的 `terminalizing` 窗口后一次终态写入失败，它会把 run 行留在只有终态转换才能推进的状态，而 Web UI 的停止路径仍试图强制 `terminalizing` -> `cancelling`——该转换会被 run store 拒绝，于是请求返回 `persist run cancellation: invalid session run transition "terminalizing" -> "cancelling"`，且该 run 看起来永远无法取消。现在 `ExecutionRuntime.CancelDurable` 与关闭时的取消路径会识别已准备好的 terminalizing 终态事务，跳过非法的 cancelling 写入，接受取消请求（仍会取消 loop），并在其重试已停止时重启已准备好的终态写入，使被中断的运行仍能到达终态。
- **向会话 EventStore 追加不再随 transcript 大小平方增长。** EventStore 追加此前每个 batch 都要多次重读整段日志——一次健康检查、一次幂等扫描、一次 next-seq 扫描，以及一次 commit 期有效性扫描——于是追加成本随会话累计内容增长（512 entries：每 batch 3.8ms → 178ms，累计 5.7s），而 legacy SQLite 路径保持恒定。现在健康门在进程内 append-state 缓存对当前物理 revision 新鲜时直接信任它，只需确认每个 SQLite intent 均已 committed；`NextSequence` 读取缓存的 cursor；幂等探测走 projection 索引，只有真正重试时才读全量 committed transcript；`CommitEventIntent` 接收刚 fsync 过的 batch 而不再重扫。追加成本现为 transcript 大小的常数级（同探针：每 batch 约 3ms，累计 0.30s，约 19×），而 intent/lease 协议、围栏与恢复校验保持不变。一个确定性回归测试固定「向已暖机会话追加不做整段扫描」。
- **新建 Web UI 会话不再报 `session_not_found`。** 服务端分配的 Web UI 会话要到首次运行开始才会落盘，但 run event、capability event 与 sub-agent 三个查询会对这个尚未落盘的 id 返回 `session_not_found`，于是新建会话时界面弹出错误。现在这三个查询对已分配的 id 投影空结果——与 trajectory、capabilities、runtime、messages 一致——而任意未知 id 仍然被拒绝。
- **EventStore 迁移有界且可自愈。** 旧会话 transcript 的一次性导出现在按 64 条一批写入，而不是单个无界 batch，因此无论 transcript 多大，单次 fsync 与单个 SQLite projection 事务都有界。导出也不再被残留或中断的状态卡死：在翻转之前内容存储仍是 SQLite，所以上一次中断导出留下的 EventStore 字节与 intent 会被丢弃并重新导出完整 transcript，而不是拒绝迁移、让 attach 失败。

## v1.3.104

### ✨ 新功能

- **新增 StepFun Step 5 Preview 模型。** StepFun provider 目录现已支持 `step-5-preview`。
- **飞书可投递工具生成图片。** 绑定到飞书的运行中产生的受支持 PNG、JPEG、GIF、WebP 图片会经 Runtime artifact 管线物化，并与文本回复一起以图片消息发送。

### 🐛 问题修复

- **ACP 会话恢复历史记录。** ACP 每次 prompt 都构建新 Agent，此前却遗漏共享的历史注入步骤，导致同一会话的追问被当作全新对话。现在 prompt 处理会重载 session manager 并把规范 replay state 注入新 Agent，同时保留 Runtime-owned 的当前用户 entry，既不再失忆也不会重复写 transcript。回归测试通过真实 stdio 进程边界驱动两次 ACP prompt，并同时守护 serve chat 与 WebUI run-submit 路径。
- **存活会话属主可熬过短暂数据库停滞。** 当同步租约总线报告另一存活属主的新鲜公告时，恢复流程即使看到已过期的 SQLite 租约行也会暂缓接管；本进程中仍存活但续期失败的租约会返回 busy，而不是被回收。因此数据库不可用或墙钟过期本身只是可用性故障，不再是所有权丢失的证据；只有 fenced CAS 接管或显式释放能取代存活属主。
- **长时间运行的供应商轮次保留重试预算。** 流式传输与超时恢复计数器在每次成功轮次后重置，跨轮累积的独立瞬态故障不会再耗尽整次运行的续写预算；每轮仍有小上限，以约束反复卡住单轮的上下文增长。
- **ACP 最后注册窗口的取消能够生效。** Run 已注册但取消句柄尚未安装的窄窗口中，admission context 会被重新检查，及时到达的取消会终止 prompt，而不会启动客户端已经放弃的 Run。
- **新建 WebUI 会话不再误报 not found。** 服务端已分配但首次运行尚未持久化的 deferred session ID，现在会从 `/api/sessions/{id}/runtime`、`/capabilities`、`/trajectory` 投影默认能力与空 trajectory。未知、拼错或已删除的 ID 仍返回 404，不会被伪装成空白新会话。

## v1.3.103

### 💥 破坏性变更

- **移除入站 Webhook 支持。** Serve 的入站 webhook 功能（`channels.webhooks` 配置、`/webhook/*` 路由及其 agent 任务处理器）已彻底移除；不再接收 webhook 事件，现有配置文件中的 `webhooks` 段将被忽略。请改用 OpenAI 兼容 API 或微信/飞书消息通道。

### ✨ 新功能

- **跨进程会话归属现通过租约总线在本机多进程间同步**
  - loopback UDP `SessionLeaseBus` 不再只是唤醒：通知带上规范化的 `DatabaseIdentity`、每来源 `Seq` 以及属主 PID/run，每个进程维护以 `(DatabaseIdentity, sessionId)` 为键的全局内存归属视图。属主每 10s 重播持有的租约（`ownership_snapshot`），使丢失的 acquire 自愈、静默属主在 30s 存活窗口内保持新鲜。接收端用 `Seq` 丢弃重复/乱序，遇序号缺口或 epoch 冲突则将该来源条目标为不确定，任何缺失、过期或不确定都回落 SQLite——通知永不授权准入或取消。
  - `agentruntime.InspectSessionExecution` 现在对“新鲜、远端、execution”租约直接由同步缓存作答（标记 `source: "cache"`），否则读 SQLite 并回填视图；快照投影为单一共享函数，两条路径不会漂移。`session.RuntimeLeaseBusMetrics()` 暴露发送/发送失败/接收/非法/自身跳过/去重/应用/缺口/不确定计数。报文版本 3，单包上限 4096 字节。

- **TUI 排队消息在运行期间现在可见渲染**
  - 在会话被当前 run 占有时提交输入一直会按序排队，但队列此前完全不可见：输入框清空后没有任何反馈，直到运行结束。现在 live view 会在 spinner 下方渲染带样式的“⏸ 已排队 N 条”区块，逐条预览待发送内容（最多显示 3 条，超出以“+N …”提示；多行输入压平并按终端宽度截断）。队列排空后区块自动消失，每条消息真正开始时仍渲染标准的“你：” transcript 行——指示器是纯 managed-view 状态，不进入终端 scrollback 也不写入会话历史。
  - 标题通过既有 i18n 目录提供中英双语；新渲染逻辑有聚焦单元测试覆盖（空队列、计数/预览、可见上限、宽度约束）。

- **TUI 与 ACP 现在在准入失败前就能看到跨进程会话所有权**
  - TUI 和 ACP 此前只取消本进程内的 run；被其他存活进程持有的会话、崩溃 owner 遗留的孤儿 run、分离的远程 run 都不可见，直到下一次 prompt 准入被拒才暴露。两个适配器现在都投影共享 Runtime 快照（`agentruntime.InspectSessionExecution`），而不是自建本地所有权状态。
  - TUI：会话对话框与 `/sessions` 列表逐会话渲染紧凑的所有权徽标（运行中 / 他进程运行中 / 已中断 / 远程运行 / 已预留 / 恢复失败）；激活会话时对非 idle 的跨进程状态打印一条说明（已知时附 owner PID）。新增有界批量投影 `agentruntime.InspectSessionExecutions` 支撑列表/分页视图；不可读会话降级为“未知”而不是让整个列表失败。
  - ACP：新增可加性 feature key `sessionExecutionState`。`session/load` 与 `session/resume` 响应在会话非 idle 时携带可选 `execution` 快照；`session/list`/`listAll` 分页仅对非 idle 会话附加 `_meta.execution`。标准 ACP 语义不变，未声明该 key 的客户端可直接忽略。Desktop 对该 key 的消费为后续工作。

- **知识库可用性完善**
  - **忽略规则与发现诊断。** 知识库新增 `ignoreGlobs` 列表，与固定忽略目录以及从源目录根读取的 `.gitignore`/`.mothxignore` 建议规则（只读）合并生效。每次扫描会在快照上记录有界的发现投影（`discovered`/`ignored`/`skipped` 及逐路径原因），因此“静默未索引”变为可解释。超大、二进制/非 UTF-8 或不可读的文件标记为 `skipped` 并给出原因，且不会交给模型。
  - **增量差异摘要。** 每次重建的快照都会持久化 `added`/`modified`/`removed`/`unchanged` 投影（含有限路径样本）；完全未变化的扫描保留既有的快照复用事件，并在事件数据中携带全 0 差异。
  - **图谱与查询增强。** `knowledge_nodes` 新增 `fact`/`candidate` 状态与 `confidence`；新增 `knowledge_entity_aliases` 表把文件节点的 basename 与其路径标签归并为同一实体；Markdown 链接产生确定性、可本地复核的 `references` 边，代码文件的约定测试文件与其 import 语句分别产生确定性 `tested_by` 与 `imports` 边，代码符号声明则产生 `declares` 边（取代泛化的 `contains`），引用已索引配置文件的代码文件产生 `configured_by` 边，同一文件内调用已声明符号的符号产生 `calls` 边，文档中的术语定义与 RFC 2119 要求分别产生确定性 `defines`/`requires` 边，声明取代另一份已索引文档的文档产生 `supersedes` 边。查询现在最多做两跳有界遍历（≤64 节点、≤96 边），按关系类型权重、证据数、查询命中排序，剔除无证据的 candidate，并返回结构化 `uncertainties` 与 `truncated`。Indexer Agent 还可以提议 candidate 实体：标签若在引用的 chunk 中字面出现则落为有证据的 `candidate` 节点（永不成为 fact），否则落为无证据 candidate 并在默认结果中隐藏。Knowledge MCP `search_knowledge_base` 结果每条摘录新增 `relationType`/`confidence`，并投影 `uncertainties`/`truncated`。
  - **管理面。** 新增可加性的 ACP 方法与 HTTP 端点：canonical 索引 Run 历史（`runs/list`、`runs/get`）、文件级来源浏览（`sources/list`，不含正文，含每文件分块数）、清除索引（`clear`，保留配置与源目录）、计划状态投影（`schedule`，复用共享 Cron store 提供下次运行/上次结果与暂停恢复）。新增能力键 `knowledgeRuns`、`knowledgeSources` 用于 Desktop 面板 gate。当知识库根目录不可用时，旧计划会被主动失效。
  - **稳定的索引错误码。** 当索引无法构建所配置的 Indexer provider/model 时，失败 Run 的结构化错误信息会记录稳定错误码 `knowledge_base_model_unavailable`，并在 run 历史中以 `errorCode` 投影；ACP/HTTP 管理面也映射同一错误码，而非泛化的操作失败。
  - **扫描触发合并。** 扫描进行中到达的重索引触发不再被丢弃：它会被合并为恰好一次后续扫描（最新触发来源胜出），而不是启动并行扫描或每个触发排一次运行。基于时间窗的 debounce 未实现。
  - **Desktop 与 Web UI 面板。** Desktop 知识库面板与 Web UI 知识库视图新增索引历史、来源浏览与清除索引，按 `knowledgeRuns`/`knowledgeSources` 能力键 gate；Web UI 同时暴露 schedule 与忽略 glob 字段。
  - **跨入口一致性。** Web UI 不再强制 `schedule=manual` 或 `thinkingLevel=none`：它回显真实 cadence，保存时保留既有 Desktop 计划，并提交忽略 glob。新增架构护栏把遗留的知识上下文迁移桥（`KnowledgeCapsule`/`WithKnowledgeContext`/`knowledgeBaseRefs`）约束到 Runtime owner 与唯一的 ACP 调用方，并写明删除条件。
  - **质量基线。** 新增受控基准（`make knowledge-benchmark`）在确定性夹具上索引，并对索引时长、MCP 查询 p50/p95、tool-result 大小、引用覆盖率、不确定性覆盖率与 token 估算施加文档化回归阈值。
  - 知识库存储 schema 版本升级至 4；旧快照仍可读（新增列带安全默认值），并在下次扫描时重建。

- **Context guard 保留被省略的超大工具输出**
  - 当请求即将超出模型输入预算时，context guard 省略超大 tool result 不再永久丢弃内容：完整输出会先保存到 `<workDir>/.mothx/tmp/context-guard/`（私有 `0700`/`0600` 权限，沿用 `.mothx/tmp/inputs` 的暂存约定），guard 消息中附带文件路径与总行数/字节数，并明确引导模型用 `read` 的 offset/limit 分页读取保存的文件或用 `grep` 检索，而不是重跑可能非幂等的命令（部署、迁移、一次性脚本）。
  - 无法保存时（无工作目录、写入失败）回退为原有的“仅省略”文案；暂存区按最新 50 个文件尽力滚动清理；guard 的状态事件同时展示保存路径。

- **桌面客户端内置 MothX 运行时，并支持选择运行时二进制**
  - **所有桌面包都自带可运行的 `mothx` CLI。** 桌面发布构建会为每个打包架构（macOS arm64 与 x64、Windows/Linux x64）各构建一份源码版运行时，并在打包后、macOS 签名封存前把与目标架构匹配的二进制注入到 `<resources>/app/vendor/mothx/bin/`。此前 macOS x64 包里被塞进去的是构建机的 arm64 运行时，Intel Mac 客户端根本无法启动 ACP 运行时；现在打包步骤会校验内置二进制的 ELF/Mach-O/PE 架构（含小端与 fat Mach-O 头），不匹配就直接构建失败，而不是发布坏包。Windows/Linux 产物中也不再在应用目录旁重复附带一份运行时副本。
  - **运行时二进制设置。** 桌面设置（运行时 → MothX 运行时二进制）可在内置 `mothx` 可执行文件（默认）与自定义 `mothx` 二进制路径之间切换。选择与校验都在特权的 Electron 主进程完成，切换后自动重启 ACP 运行时；自定义路径不可用时回退到内置运行时并给出可见提示，自定义二进制无法启动时回滚选择，保证客户端始终可用。`MOTHX_BINARY` 环境变量仍是优先级最高的开发覆盖项。

### 🐛 问题修复

- **交互式 TUI 启动时不再因缓慢的 MCP 服务器而卡死**
  - 已配置的 MCP 服务器此前在 TUI 起来之前串行且严格地连接：一个不健康或缓慢的服务器（例如首次运行需要下载的 `npx` 服务器，或不可达的远端主机）会各按其 15s 握手超时阻塞首屏，且任一失败都会让整个启动中止。`/reload` 会重新 exec 进程，因此又付一次同样的代价。
  - 现在连接并发执行，一组缓慢的服务器只付出最慢那个的代价而非累加，并可用整体超时兜底——该超时只约束连接建立（握手），不会在连上之后杀掉存活的服务器进程。交互式 TUI 现在完全延迟 MCP：运行时立即就绪，TUI 在程序启动后在后台连接已配置服务器，容忍单个失败（以告警呈现而非中止启动），并重建后续 Agent 以纳入新连上的服务器工具。非交互式 `--print` 保持严格、同步的行为。

- **ACP 在会话加载期间保持取消可达，并让级联关闭与子会话 prompt 串行**
  - ACP 的会话作用域请求运行在按会话串行的异步 lane 上，因此缓慢的 `session/new`/`load`/`fork` 不再头阻塞 JSON-RPC 读循环，`$/cancel_request`/`session/cancel` 保持可达。`session/prompt` 现在也走该 lane；由于它可能在 Run 注册取消句柄之前阻塞在执行 admission（含同进程 draining 等待），其 admission 上下文会在派发前同步登记且可取消，因此「尚未 admit 或正在 admit」时到达的取消会中止该 prompt，而不是启动一个客户端已经取消的 Run。
  - `session/close` 现在把每个级联到的派生会话关闭在该会话自身的 lane 上，因此针对子会话的并发 prompt 不会与其关闭交错。注意响应时序：`session/prompt` 改为异步应答，因此紧接 prompt 之后的下一个请求（包括 `session/list`）不再保证能看到刚启动的 Run——请用 `run_status` 事件或重试。

- **Runtime 租约总线监听器不再因最后一个订阅者的竞态而自我禁用**
  - 当最后一个订阅者在 UDP 监听器仍在 bind 时退订，监听器在延迟清理前提前 return，导致 `started`/`listening` 仍为真、已关闭的 socket 仍被缓存，进程此后静默听不到跨进程归属事件直到重启。现在提前 return 会复位监听状态，下次订阅即可重新 bind。

- **建议性 UDP 总线加固：重建通知收窄、接收端合并与更廉价的发布路径**
  - 未认证的 loopback 租约总线此前对任意路径都接受 `database_rebuilt` 通知，伪造或过期的数据包可让每个对端进程执行 close/checkpoint 尝试，并对一个从未打开过的文件弹出面向用户的“数据库已被替换”警告。现在 watcher 只处理在 `internal/db` 中确实持有缓存连接的路径（新增 `IsCached` 探测）；真实被重建的文件仍照旧淘汰连接，本进程从未打开过的文件则静默忽略。
  - wire 校验器不再接受 `renewed` 类型：心跳续期从未被发布过，保留该死条目会诱使未来的发布者无声地重新引入“每会话每个心跳 tick 一次广播”。回归测试钉住了这两个行为；Windows socket 变体现在注明 `SO_REUSEADDR` 端口劫持最坏只会使建议性总线降级为 SQLite 持久化轮询。
  - 接收端放大现在有界：serve 与 ACP 的唤醒处理器统一走共享的 `session.SessionWakeCoalescer`，每会话至多一个在飞投影外加一次尾部重跑（突发仍能收敛到最新持久化状态），而不是每个数据包都派生一个 goroutine 并做一次全量 DB 重读。
  - 发布不再每条消息新建 UDP socket：每个广播地址缓存一个发送 socket，附 200ms 写超时与 5s 拨号退避，使租约释放/run 终态持久化不再暴露在病态延迟路径上，同时保留同步、退出不丢包以及进程内有序的投递语义。

- **ACP 与 serve 的会话所有权 mutation 策略统一为同一条共享路径**
  - 此前管理类变更存在分叉：serve 的专家/能力补丁通过 `agentruntime.AcquireSessionMutation` 调和孤儿 run，而 ACP（`withSessionMutationLease`、级联删除）与 serve 的会话 Delete/Bind/Unbind/Transfer 直接调用裸 `session.AcquireMutation(s)`。因此前一个持有者崩溃后遗留孤儿 run（活跃 run 行、无存活租约）的会话，在一条 WebUI 路径上会自动恢复，而在 ACP 配置变更与 WebUI 删除/绑定/解绑/转移上却永久报 "session already has an active run" / `session_running` 冲突。
  - 这些调用点现在统一使用共享 Runtime 包装——包括新增的 `agentruntime.AcquireSessionMutationUnlessHeld`（“本进程已持有活跃租约即为权威”的跳过判断收归单一 owner，此前在 ACP 与 serve 各自手写）与 `AcquireSessionMutationGroup`（排序防死锁的多会话获取，逐会话孤儿调和）——所有入口应用同一套 fenced 接管与恢复策略。`responses_run_api.go` 的 Responses run 管理路径保留为文档化桥接：cancel/abandon 绝不能触发对自己目标 run 的恢复。
  - ACP prompt 准入与管理变更错误不再把所有原因坑塌为单一的 "session already has an active run"；底层原因（lease busy、recovery required、detached remote execution）在包装错误中保留。
  - 架构护栏现在拒绝桥接文档之外新增的适配层直接 `session.AcquireMutation`/`AcquireMutations` 调用；回归测试覆盖 unless-held 获取、删除时孤儿 run 恢复、以及分组获取/释放语义。

- **WebUI 对曾属于其他进程的会话设置 mode/能力不再报 "session runtime lease was lost"**
  - 能力持久化（`SaveSessionCapabilities`）及其变更事件是受租约围栏的写入。曾被其他进程执行过的会话——例如在 TUI 中创建并运行后关闭 TUI——会在 `session_runtime_leases` 中留下已释放/过期的租约行，此后 WebUI 的冷路径 PATCH（`/api/sessions/{id}/capabilities`、`/api/sessions/{id}/runtime`）在没有进程持有租约的情况下校验围栏，必然失败并提示 `session runtime lease was lost`。
  - 空闲会话的能力补丁现在通过共享 Runtime mutation 租约（`agentruntime.AcquireSessionMutation`，与专家绑定补丁相同的 fenced epoch 接管机制）回收会话，因此 TUI/serve 交接后补丁可正常生效，而活跃的外部持有者仍会以竞争错误浮现。当前进程已持有租约时（运行中补丁），该租约仍是权威，不会重复获取。
  - 这些端点上的租约竞争现在映射为 HTTP 409 而非 500，并新增回归测试覆盖“前一持有者已释放租约后再补丁”的场景。

- **ACP 不再因默认供应商缺 key 而整体不可用**
  - 此前 `mothx acp` 在启动时把“默认供应商不可用（缺 API key / 未知供应商 / 无可用模型）”当作致命错误：进程直接以结构化启动错误退出，initialize、会话、管理面（`mothx/manage/*`）全部不可用，Desktop 等客户端连“配置供应商”这条路都走不通。
  - 现在 ACP 会正常启动并只提供一条 stderr 警告；管理、设置、会话历史、技能/知识库等全部可用，仅 `session/new`、`session/prompt` 等执行入口返回带 `code`/`fix` 的结构化 RPC 错误（如 `provider_unusable`：“default provider x has no API key”）。已绑定其它可用供应商的会话不受影响。
  - 管理面写入（`mothx/manage/providers/save`、`providers/delete`、涉及 `defaultProvider`/`defaultModel`/`providers` 的 `settings/patch`）会在运行中的进程内即时重建供应商目录：配好 key 后无需重启 ACP 即可开始执行。

- **Desktop 首页背景图大图不再静默不生效**
  - 选定背景此前以 base64 data URL 注入壳层 CSS 变量 `--app-user-image`，而 Chromium 会静默丢弃超过 2MiB 的 CSS 自定义属性值：大于约 1.5MB 的壁纸编码后超限，`background-image` 落空且无任何报错；首页 logo 走 `<img src>` 不受该限制，因此表现为“logo 生效、背景不生效”。
  - 渲染器现在把授权读取到的 data URL 转换为 `blob:` object URL 后再注入 CSS 变量（注入值始终是短字符串，图片字节以 Blob 驻留内存），并在背景替换或清除时 revoke 旧 object URL 避免泄漏；新增回归测试断言该转换与 revoke 路径。

- **上下文压缩不再以 "max iterations (1) exceeded" 失败**
  - 压缩摘要是通过一个 `MaxIterations: 1`（只允许一次 LLM 轮次）的子 Agent 生成的。agent loop 内的恢复重试（空响应重试、输出上限升级与续写、内容拒绝恢复、上下文溢出恢复、Responses 远端状态重放）每次都会重新发起一次供应商请求，却不消耗逻辑迭代计数，于是任何一次恢复都会用掉唯一的迭代，整个压缩以 `generate summary: max iterations (1) exceeded` 中止；而压缩失败后超大的上下文原样保留，错误便会在后续每一轮反复出现。
  - 这些恢复尝试现在不再消耗逻辑迭代预算——每条路径都保留自己的有界重试计数（空响应 2 次、输出续写 3 次、内容拒绝 2 个阶段）——因此 `MaxIterations` 现在表示"产出性 LLM 轮次"，摘要子 Agent 遇到空响应或截断也能正常恢复而不是报错终止。这与既有的传输层恢复规则以及"恢复不得消耗迭代预算"的共享原则保持一致。
  - 摘要子 Agent 的上限保持为 3，作为偶发"幽灵工具调用"轮次的安全余量（其工具集始终为空）；误导性的 `tool result summarization returned empty result` 错误文案也更名为 `summarization returned empty result`。
  - 新增回归测试覆盖：1 次迭代预算内的空响应与输出上限恢复、摘要子 Agent 在空响应后正常恢复。

- **Desktop 任务可并行运行与自由切换**
  - Desktop 之前用一个全局 `promptInFlight` 标志描述"有任务在跑"，因此任务 A 运行期间无法新建任务 B，新建任务输入区被禁用，点侧边栏其他任务只会得到"当前任务还在运行"，必须再点一次"新建任务"才恢复。Run 状态改为按会话投影（`runningSessions`）：后台任务不会让当前任务显示为忙碌、不再阻塞任务切换、也不会覆盖当前任务的运行状态；重新打开仍在运行的任务会保持"执行中"，而不会卡在加载态。
  - 流式内容的路由收敛为唯一规则——内容属于拥有该转录的会话——因此在另一任务流式输出期间新建的任务不会再把两段对话混进同一个视图，当前会话的失败也一定会写进自己的转录，而不是只变一下左上角状态点。
  - 发送改为单飞：回车连按（或按键重复）不再并发创建两个会话，也不会把同一条消息发两次。

- **Desktop 任务列表不再残留已删除的会话**
  - 删除任务后会先把该会话从所有已缓存投影中驱逐，再执行刷新；当新的列表请求正在进行时，排队中的那次请求会被串接执行，而不是复用仍在飞行中的旧响应，因此已删除（或已改组/重命名）的会话不会再留在展开的项目分支里。任务列表刷新失败现在会弹出提示，而不是悄悄把列表冻结在旧数据上。
  - `session/delete` 与 `mothx/session/delete` 变为幂等：删除一个已被移除的会话会成功返回，而不是报 `session "…" not registered in DB`。

- **任务输入区的供应商选择器只显示可用供应商并按使用排序**
  - Desktop 任务输入区此前忽略了 `mothx/manage/providers/list` 已经投影的 `apiKeyConfigured`，于是没有配置 API Key 的供应商与可用的供应商并列出现在新建任务与会话内的选择器里。现在两个选择器都只渲染 Runtime 报告为已配置的供应商；当投影里没有任何已配置供应商（或旧运行时没有该字段）时，菜单仍保留可选项而不会被清空。
  - 供应商顺序改为单一权威投影，取代原本写死的厂商优先级列表：`mothx/manage/providers/list` 按"默认供应商 → 最近一次实际请求 → 从未使用者的稳定目录优先级"排序，并为每个条目附加 `usageCount`/`lastUsedAt`。以最近活跃为主序，是因为刚添加的供应商通常也正是刚开始使用的那一个，而纯按请求次数会把新供应商永远埋在长期老 favourite 之后。Desktop 选择器直接消费该顺序，会话内选择器与新建任务选择器展示相同的优先供应商。

- **`mothx --continue` 能恢复最近真正使用过的会话**
  - `sessions.cwd` 此前按字节精确比较，因此通过 Desktop 目录选择器创建（记录磁盘上的真实大小写）的会话，在 shell 里用另一种大小写书写同一目录时就查不到，`mothx --continue` 会静默地续接了另一个会话。现在会话列表在 Windows 与 macOS 上按大小写不敏感匹配工作目录，在大小写敏感的文件系统上仍保持精确匹配。
  - "最近"此前指"最近创建"：`SessionInfo.ModTime`（所有列表都按"最后使用"语义消费它——TUI 的时间列、Serve 的 `LastUsed`、Desktop 的 `updatedAt`）填的却是创建时间。它现在承载最新一条持久化 entry 的时间，`CreatedAt` 单独保留创建时间，虚拟会话句柄仍以创建时间命名，会话身份保持不变。于是 `--continue` 会续接真正最近使用过的会话。
  - **新增 `mothx --list-sessions`。** 跨全部工作目录列举最近会话（ID、最后使用时间、消息数、工作目录、标题），用于找回从 Desktop、Serve 或消息渠道发起的对话。`--list-sessions-limit` 控制输出条数（默认 20），`--list-sessions-cwd` 可只看某个目录。

- **文档：说明 ChatGPT/Codex 订阅能否在 MothX 中使用**
  - 新增 FAQ 条目与配置章节：ChatGPT Plus/Pro 订阅**不能**直接接到 MothX。它由 Codex 内部后端（`chatgpt.com/backend-api/codex/responses`）提供服务、使用 ChatGPT OAuth access token 并由 OpenAI 控制刷新节奏，两者都与 MothX 的 provider 凭据模型（明文 / `${ENV}` / `!command`）不兼容，且把订阅接入第三方客户端不符合其服务条款。文档同时说明了为什么 Codex CLI 自身可以把 ChatGPT 登录态发往自定义 `base_url`，以及推荐的两条替代路径：使用按 token 计费的 OpenAI API（内置 `openai` provider 已按 Codex 模型系列配置好，含 Responses API 与 Codex User-Agent），或把 MothX 指向任意兼容 OpenAI Responses API 的自建/企业网关。
  - 配置文档新增「指向自建或网关端点」小节，说明 `api: "openai-responses"` + `baseUrl` 的网关用法、显式声明 `models`、凭据形式与 `openai-chat` 回退，以及用 `mothx doctor`/`mothx speedtest` 验证网关。

- **`make desktop-dev` 现在能被 Ctrl+C 彻底关闭**
  - dev runner 原本只在 Electron「先退出」的情况下关闭 Vite renderer 监听；Ctrl+C 时它已把自己标记为退出中，于是该分支被跳过 —— 监听一直开着，`npm run dev` 以及等待它的 `make` 进程永远不退出。现在所有退出路径（包含中断路径）都会关闭监听，并在退出前等待关闭完成，避免 `process.exit` 把关闭过程截断。
  - 关闭逻辑改为显式的、有界状态机，取代单次 `child.kill()`：第一次中断终止 Electron 并启动 4 秒宽限期，超时仍未退出则强制结束，再次按 Ctrl+C 则跳过等待立刻退出。spawn 失败也走同一条路径上报，而不是抛出未处理的 `error` 事件。退出码遵循 128 + 信号约定（130/143/129），让 `make` 正确报告中断。
  - POSIX 下 Electron 以独立进程组启动并按整棵树终止（向进程组发 `SIGTERM`/`SIGKILL`，Windows 用 `taskkill /T` 与 `taskkill /T /F`），因此 renderer/GPU/utility 子进程不再残留为无窗口后台进程。`SIGHUP`（关闭终端窗口）与其他中断一视同仁处理。

- **Desktop 开发运行器在缺少显示服务器时给出说明，而不是白屏**
  - 在没有可用显示服务器的 Linux 主机上（SSH 会话、X 服务已退出、X11 转发未连通），Chromium 会在平台初始化阶段直接退出并因 SIGSEGV 崩溃。由于窗口是无边框且背景为白色，用户能看到的现象只有一个白色窗口加一段段错误提示，而且还要先等完整构建。`npm run dev` 现在会先检查显示服务器，1 秒内打印可执行的说明并以退出码 1 结束（完全不做构建）；当 `DISPLAY` 有值但连不上时（环境检查无法预判的情况），改为识别 Chromium 自己的 stderr 报错并附加同一段说明。Chromium 原始诊断信息仍原样输出，说明中列出可行方案：本机真实桌面会话、`ssh -X` 转发、虚拟显示器（`Xvfb`，可再叠 VNC/x11vnc），或在无显示器主机上改用 TUI / `mothx serve` Web UI。

- **技能引用不再能逃逸技能目录**
  - 从 SKILL.md 内容解析的引用路径（`### 标签 (路径) [已加载]` 标题或 Markdown 链接）此前直接拼接到技能目录、没有围栏检查，第三方或 skillhub 安装的技能可以通过 `../../../…` 之类的引用把技能目录之外的任意 `.md`/`.txt` 文件自动注入系统提示词。现在解析出的引用与 `skill_ref` 按需加载执行相同的目录围栏检查，绝对路径与逃逸路径会被拒绝。

- **文件工具路径解析增加符号链接围栏**
  - `read`/`write`/`edit`/`insert`/`grep`/`find`/`ls` 的工作区围栏检查此前只做词法校验，工作区内指向会话根目录之外的符号链接可以通过检查，让未沙箱化的宿主进程读写围栏之外的文件。`ResolvePath` 现在会对目标路径与会话根目录做符号链接规范化（新建文件尚不存在的尾部路径也能正确处理），并在规范路径上重新做围栏检查。

- **SSE 流内错误事件现在纳入 provider 重试**
  - provider 在流中途发出带内错误事件/分片时（Anthropic 的 `event: error`（如 `overloaded_error`）、Google 的 `error` 分片（如 `UNAVAILABLE`、`RESOURCE_EXHAUSTED`）、OpenAI 兼容网关的 `{"error":…}` 分片），此前会立即终止 run——OpenAI chat 流甚至会静默忽略错误分片、把被截断的流当正常完成上报。现在这些错误会返回给调用方的重试分类逻辑：在尚未产生可见输出时按有界退避策略重试，否则作为普通流错误呈现。`IsRetryable` 同时新增了 `unavailable`、`resource_exhausted`、`internal error` 子串匹配。

- **修复 TUI 排队提示词误报“lease is held by another process”**
  - run 进入终态后，如果带围栏的终态持久化写入需要重试，Runtime 会（按设计）继续持有执行租约并在后台重试；此时 TUI 中排队的提示词会立即尝试下一次 admission，并被 `session runtime lease is held by another process` 拒绝——这实际是同进程的收尾窗口，却被误报为跨进程占用错误，排队的输入还会被丢弃。
  - 共享执行 admission 现在能区分“正在收尾”与“被占用”：如果 busy 的租约仍由当前进程持有、且该执行已选定终态，排队的后继请求（admission 与会话 mutation）会等待 Runtime 自行释放租约，会话因此保留在本进程内，排队输入正常执行。对同进程内真正活跃的执行或其他进程持有的租约，未开启等待的调用方仍然立即失败。

- **Desktop 取消与审批状态收敛到 Runtime 权威终态**
  - 取消任务后，Desktop 现在维护一个在途的 `cancelling` 运行状态并持续阻塞提交，直到 Runtime 发布权威终态；迟到的 `running` 脉冲、已解决的审批或 prompt 响应都不会再把会话重新打开为可提交。
  - 会话未打开时到达的后台反向审批/提问请求按会话保留，打开该会话时一次性物化（按请求 ID 对 ACP 重放去重、终态后清除），后台任务的审批不再丢失；后台的 available-commands 更新被忽略。
  - `session/load` 增加迟加载防护：延迟返回的 load 不会覆盖当前活动会话的配置、模式与 transcript。ACP 子进程 spawn/restart 加围栏：被替换的旧子进程的残留 error/exit/stdout/stderr 事件不再能污染新子进程状态，显式 start/restart 会清除挂起的自动重启定时器。
  - 首页背景图路径只允许特权原生选择器写入非空值，通用 renderer 存储通道只能清除；更换背景图时回收上一个 blob object URL。
  - 新建任务的默认目录从 `~/projects` 改为 `~/MothX`。

- **ACP 已取消的排队 prompt 不会在会话加载完成后"复活"**
  - `session/cancel` 到达时，排队在 `session/load` 之后的 prompt（admission 上下文已登记、Runtime 尚未安装进会话表）此前会被当作 unknown session 拒绝，随后在 load 完成时照常启动。现在取消先作用于在途 admission 上下文并成功应答，已取消的 prompt 不再启动。
  - run 绑定执行租约（Bind）时，租约到期时间只作为建议性恢复边界：保持与续期（Renew）相同的 owner/epoch/token CAS，不再要求 `expires_at` 仍在未来。因 SQLite 短暂不可用而错过心跳的存活属主，不会被一次延迟的 admission 误判为所有权丢失；所有权仍只由 fenced epoch 接管决定。

- **Desktop macOS 标题栏不再与红绿灯按钮重叠**
  - darwin 标题栏偏移规则此前位于 `@layer components`，被 Tailwind utilities 层的 `pl-3` 覆盖，logo/版本徽标滑到原生红绿灯按钮下面。偏移规则移入 utilities 层，测试同时断言规则所在 layer 以防回归。

- **Windows 内置 busybox 资产更换为 startvibecoding/agentbusybox**
  - Windows 平台内置的 busybox 可执行文件由 rmyorston/busybox-w32 更换为 startvibecoding/agentbusybox 的发布资产（`busybox-windows-x86.exe`/`busybox-windows-x86_64.exe`），嵌入资产名、架构映射、来源 README 与测试同步更新；二进制为 vendored 资产，不做手工修改。

## v1.3.102

### 💥 破坏性变更

- **仓库迁移至 `oschina` 组织**
  - 项目从 `github.com/startvibecoding/mothx` 迁移至 `github.com/oschina/mothx`。Go 使用者需更新模块路径与导入（`github.com/oschina/mothx/...`），`go install github.com/oschina/mothx/cmd/mothx@latest` 取代此前的安装路径。
  - 文档、安装片段、容器镜像（`ghcr.io/oschina/mothx`）、徽章、Gitee 镜像（`gitee.com/oschina/mothx`）与安装包元数据均已指向新组织。`mothx`/`vibecoding` 命令与 npm/PyPI 包名保持不变，已有安装不受影响。

### ✨ 新功能

- **多模态模型原生音视频输入**
  - 声明支持 `audio`/`video` 输入的模型（如 `qwen3.8-omni-flash`）现在可直接接收附件中的音频和视频文件作为原生媒体内容——Chat 走 OpenAI 兼容的 `input_audio`/`video_url`（Responses 走 `input_audio`/`input_video`），Gemini 走 `inlineData`——而不再只有工作区路径。TUI、CLI、WebUI/API、ACP、微信/飞书共享同一套 Runtime 摄入与转换路径，各适配器仅传输解码不同。
  - 音视频摄入在 Runtime 层归一化（携带 `audio/*` 或 `video/*` 载荷的通用文件上传会归为媒体输入），按声明类型校验媒体类型，并在单文件 7MB 限额内内联发送；更大的录音/录像保留为工作区文件并在清单中明确说明。不支持音视频的模型继续使用路径清单；会话中切换到纯文本模型时，不支持的媒体块会替换为可见占位文本，而不是让请求失败。
  - Serve chat-completions API 接受 `input_audio`（裸 base64 或 data URL，带 `format`）与 `video_url`（data URL）内容片段；远程媒体 URL 一律拒绝且不会被拉取。Assistant 消息仍仅限文本；音频输出不在本次变更范围内。

- **Serve：模板 API Token 的替换警告**
  - `mothx serve init-config` 生成的模板 token 是公开值，一旦启用 auth 而未替换，等同于公开 API key —— 此前对此没有任何提示。该 token 现在是具名常量（`serve.PlaceholderAuthToken`）并配有显式判定（`IsPlaceholderAuthToken`/`UsesPlaceholderAuthToken`）：创建模板时（`mothx serve init-config` 与 CLI 的 `--init-serve` 路径）打印替换警告，`mothx serve` 启动时若 `api.auth.enabled` 为真且 token 仍未替换，会再次打印同一条警告。
  - 启动检查只在 auth 启用时生效，默认模板（auth 关闭、仅监听本机）保持安静，已替换的 token 永不误报。`serve init-config` 改为写入命令自身的 stderr，警告随命令输出一起可见。

- **成员在交互式界面上会等待 lead**
  - 能派生成员、但未绑定专家团的会话，在交互式来源（TUI、Web UI、ACP）上会在收尾轮为仍在运行的成员保持 run 打开，让成员在同一次 run 内完成或提问，而不必等到 lead 的下一次 run。无头与异步来源（CLI、cron、微信/飞书）仍正常结束回合，在下一个迭代或下一次 run 投递成员通知；绑定专家团的会话始终等待。

- **绑定团队始终保留完整 sub-agent 工具集**
  - 绑定专家团后始终暴露完整的规范 sub-agent 工具集（`subagent_spawn`、`subagent_status`、`subagent_send`、`subagent_wait`、`subagent_answer`、`subagent_destroy`）。逐工具关闭只对非团队的多 Agent 会话生效；团队能力是权威的，不会因关闭单个工具而从团队会话移除工具。

- **Gitee/Moark 新增模型：`auto`**
  - `gitee` 和 `moark` 两个提供商均新增 `auto` 自动路由模型，支持 1M 上下文窗口、思考（reasoning）与多模态（`text,image`）输入；默认不发送 max_tokens。

- **Gitee/Moark 新增模型：`deepseek-v4.1-flash`**
  - `gitee` 和 `moark` 两个提供商均新增 `deepseek-v4.1-flash`，支持 1M 上下文窗口与文本/图片输入；默认不发送 max_tokens。

- **小米 MiMo 新增模型：`mimo-v2.6-pro` 与 `mimo-v2.6-flash`**
  - `xiaomi` 提供商及三个 MiMo Token Plan 渠道（`xiaomi-token-plan-ams`、`xiaomi-token-plan-cn`、`xiaomi-token-plan-sgp`）均新增 `mimo-v2.6-pro` 与 `mimo-v2.6-flash`。两者均声明 1M tokens 上下文窗口、128K tokens 最大输出、支持思考（reasoning）与多模态（`text,image`）输入。

- **Gitee/Moark 新增模型：`qwen3.8-omni-flash`**
  - `gitee` 和 `moark` 两个提供商均新增 `qwen3.8-omni-flash`，支持 1M 上下文窗口、128K 最大输出，以及多模态输入（`text,image,audio,video`）。

- **火山引擎新增模型：`deepseek-v4.1-flash`**
  - `volcengine`、`volcengine-agentplan`、`volcengine-codingplan` 三个火山引擎渠道均新增 `deepseek-v4.1-flash`，支持思考、1M 上下文窗口与文本/图片输入；标准版 MaxTokens 为 262K，两个套餐版为 100K。

- **Gitee/Moark 模型顺序改为旗舰优先**
  - `gitee` 与 `moark` 的内置模型列表改为旗舰模型优先（`deepseek-v4.1-flash`、`qwen3.8-flash`、`glm-5.3-flash`、`qwen3.8-max-0902`、`glm-5.3`、`kimi-k3`、`minimax-m3`），其余模型按上下文窗口（其次按最大输出）从大到小排列。由于预设顺序同时是未配置默认模型时的回退顺序，未配置的 `gitee`/`moark` 会话现在默认使用 `deepseek-v4.1-flash`，而非此前的 `auto`。

- **小米 MiMo 渠道仅保留 V2.6 模型**
  - `xiaomi` 提供商及三个 MiMo Token Plan 渠道（`xiaomi-token-plan-ams`、`xiaomi-token-plan-cn`、`xiaomi-token-plan-sgp`）现在仅保留 `mimo-v2.6-flash` 与 `mimo-v2.6-pro`，并将 `mimo-v2.6-flash` 放在首位。已移除 `mimo-v2.5`、`mimo-v2.5-pro` 与 `mimo-v2.5-pro-ultraspeed`，因此未配置的小米会话默认使用 `mimo-v2.6-flash`。

- **新增渠道：B.AI（`bai`）**
  - 新增内置 `bai` 供应商预设，指向 OpenAI 兼容的 B.AI 聚合平台 `https://api.b.ai/v1`（API Key `${BAI_API_KEY}`），并支持按 baseUrl 自动识别厂商。模型清单与 `https://api.b.ai/v1/models` 实时接口一致——涵盖 OpenAI、Claude、Gemini、DeepSeek、Kimi、GLM、Qwen、MiniMax、混元与 MiMo 系列共 49 个聊天模型（已排除仅用于图像生成的 `gpt-image-2`），上下文窗口 / MaxTokens / 输入能力字段参考各模型公开规格填写。

- **新增 Agnes AI 供应商（国际版 + 国内版）**
  - 通过新的 `agnes` OpenAI 兼容厂商适配器新增 `agnes`（`https://apihub.agnes-ai.com/v1`，`${AGNES_API_KEY}`）与 `agnes-cn`（`https://api.agnes-ai.cn/v1`，`${AGNES_CN_API_KEY}`）两个提供商，均提供 `agnes-2.5-flash`（200K 上下文）、`agnes-2.5-pro`（256K 上下文）和 `agnes-3.0-flash`（512K 上下文，最大输出 65535 tokens）。
  - 三个模型均标记为支持思考（reasoning）与多模态（`text,image`）。`agnes-2.5-flash` 和 `agnes-2.5-pro` 自身不发送默认 `max_tokens`，使用供应商默认值；`agnes-3.0-flash` 最大输出为 65535 tokens。

- **数据库被重建时通知其他 mothx 进程**
  - 某个进程因 schema 迁移失败而备份并重建数据库后，现在会通过已有的 advisory UDP 总线广播 `database_rebuilt` 通知。其他共享同一会话目录的 mothx 进程收到后会丢弃自己缓存的数据库连接（否则会继续通过旧句柄读写已被替换的文件）、记录日志，并在 TUI 中提示用户。通知只带被替换的文件路径，迁移原因和备份路径仍保留在重建进程侧。
  - 总线仍是仅限本机：`127.255.255.255` 定向广播且只接受 loopback 来源，报文不会离开本机。

- **迭代预算对模型可见，并可有界续期**
  - Agent 主循环的 `MaxIterations` 此前是一个隐藏的硬计数器：预算压力事件只被适配器渲染、从未到达模型，run 内也没有任何路径能提高上限，于是确实在推进的长任务仍会在恰好 200 轮被判为 `incomplete`，模型既没有机会收敛也无法说明。
  - 现在当剩余轮数跨过压力阈值时，预算会以一条尾部追加的瞬时系统消息注入 run 上下文，模型因此能看到倒计时。该消息不写入 transcript，缓存断点也会跳过它，因此不破坏 prompt cache 前缀。新增经 Runtime 确定性 clamp 的 `extend_budget` 工具，模型可附上具体理由申请更多轮数，由 Runtime 决定是否放行。
  - `IterationBudgetPolicy`（软/硬上限、放大幅度、最大续期次数、最小间隔、16 小时墙钟）在共享 Runtime 中统一规范化，且只对会话的对话 lead 生效：瞬时构建、辅助角色、子代理与专家团成员保持其能力上限，且不会拿到该工具。每条退出路径仍只产生一个终态事件；渠道 run 看门狗与后台轮询的默认时长同步提升到 57600s，与墙钟预算一致。

- **`mothx pure`：归档会话数据库并重新开始**
  - 此前要重新开始只能手动删除 `sessions.db`，既具破坏性又容易出错：残留的 `-wal` 或 `-shm` 附属文件会被下一个数据库继承。新增 `mothx pure` 子命令会把共享的 `sessions.db` 及其附属文件移走，并在原位置创建全新的、已完成迁移的数据库。不会删除任何内容：每个被移动的文件都会重命名为 `sessions.db.pure-<时间戳>.bak` 保存在新数据库旁边（附属文件保留自己的后缀），因此原有会话仍可恢复。`--session-dir` 可指定目录，默认使用已配置的会话目录。
  - 主数据库已丢失的孤立附属文件（重置被打断或被手工删除）也会被同样归档，因此新数据库不会继承残留的 WAL，启动结果也不再取决于 SQLite 如何处置这些残留。
  - 若目标目录仍有其他进程持有活跃的会话运行，命令会拒绝重置，并列出会话 ID、归属进程 pid 与运行 ID；`--force` 可跳过该检查。无法读取的数据库属于“所有权未知”，不能据此认定没有进程正在写入，因此同样会拒绝，需显式 `--force`。
  - `pure` 现在还会说明它留下了什么，而留下的原因各目录不同：`channels/` 是自带 `sessions.db` 的独立会话根目录，每个 `knowledge-bases/<id>.db` 就是该知识库自己的权威存储，只有 `artifacts/` 的内容会在记录被归档后变得无法寻址。因此仅最后一类可回收：它会连容量一起列出，其余两类是重置不得当作垃圾的数据，仅如实报告。
  - 若文件已归档但新数据库创建失败，错误会列出归档路径，重置失败不会再被误读为数据丢失。

- **回收无引用的附件存储**
  - 此前附件字节只能通过“由数据库行驱动”的过期路径删除，因此删除会话、内容已提交但记录写入失败、或数据库被归档后留下的存储既无法寻址也永不会被回收。现在 Runtime 还会从目录侧对私有存储做一致性清扫：在附件写入路径上触发（每进程每小时至多一次），并由一个 Runtime 拥有的 cron 维护任务（`mothx-maintenance:artifact-storage`，每日一次；属主机维护而非用户自动化任务，因此不会出现在用户 cron 列表里）每天执行一次；只删除没有任何行引用、**且**最后写入时间早于附件保留期外加 24 小时缓冲的目录——正是这个下限保证回收不会删掉“恢复归档后仍可用”的数据。无法读取会话数据库时一律不删，不跟随符号链接，也只处理与自己生成的 ID 形状一致的目录，因此不可能波及无关数据。`mothx pure --prune-unreferenced` 可按需执行同一次清扫，并报告回收量与因太新而保留的数量；`channels/` 与 `knowledge-bases/` 不在其范围内。
  - 新增可选的 `settings.json` 子对象 `maintenance` 控制它：`reclaimAttachmentStorage`（默认 `true`，因此现有配置文件不会改变行为）与 `storageReconcileSchedule`（默认 `@daily`，由调度器校验，无法解析时回退默认值并输出日志）。关闭后会在下次调度器启动时移除该计划任务，即使旧进程留下的任务行被触发也不会删除任何东西；只改频率时保留任务的运行次数与状态。

### 🐛 问题修复

- **Runtime 租约回收需先确认无存活执行引用**
  - 同进程回收此前只要 `owner_instance_id` 匹配就可能从仍持有存活执行引用的会话手中夺走租约，从而把仍在运行的执行隔离掉。现在回收必须先确认不存在存活的执行引用（`hasLiveRuntimeLease`）才允许回收，因此被保留的引用不会被顶替。

- **知识库快照只在其所索引的配置下发布**
  - 索引器运行期间知识库可能被重新配置，导致基于旧配置构建的图谱成为活动快照。知识库数据库 schema 现在带有 `config_revision`：更新基础配置会递增该值，快照激活会比对索引器加载时的版本（`BaseConfigRevision`），因此过期的索引器会以 `ErrKnowledgeBaseConfigurationChanged` 失败，而不会发布与当前基础配置不再匹配的图谱。

- **Fork 与项目元数据改为原子写入**
  - Fork 的幂等指纹现在会纳入非空的专家覆盖项，因此换用不同专家重新 fork 不会再被去重进第一次请求，fork 事务辅助函数也会透传调用方 context。项目会话元数据在单个事务内以引用 `EXISTS` 校验做 upsert，`DeleteWithMetadata` 落实 `ON DELETE SET NULL` 语义，会话绑定/cwd 变更在整个数据库操作期间持有写锁，而不再走内存回滚。

- **供应商流超时在各类运行中保持一致恢复**
  - 调用方 deadline（包括曾经包在 ESM 角色外层的 deadline）此前可能被显示成供应商响应超时，并误称“已重试 0 次”。现在调用方取消和 deadline 会保持为已取消的运行，不再被误归类为供应商传输故障。
  - ESM worker、critic 与 audit 角色不再施加 30 分钟 deadline：长任务目标会持续执行，直到完成或被显式取消；受限的 recovery observer 仍保留有界时长。
  - 供应商流真正停滞时，Agent Core 现在会以指数退避持续重试，直至取消。若已输出部分文本或思考，则先持久化安全的部分响应并携带续写指令；这些恢复重试不消耗 Agent 迭代预算。该共享恢复路径同样适用于普通运行、ESM 和其他适配器运行，不会重新执行已经发出的工具调用。

- **ESM 长任务不再被内部熔断器中断**
  - worker、critic 与 audit 角色现在使用 Agent Core 明确定义的无界迭代策略。角色以 `incomplete` 结束时会被标记为未完成并记录为可恢复工作，绝不会投影成成功。
  - 恢复次数和完成拒绝次数仍会展示以便诊断，但都不会暂停活跃 ESM 目标。完成声明被拒绝代表仍有工作，下一次续跑会从持久化状态继续。

- **会话删除由 Runtime 变更租约进行栅栏保护**
  - 删除会话（TUI `/sessions`、ACP `session/delete`、Serve `/clear` 与会话删除、CLI）此前会直接移除其数据行与句柄，不检查是否有其他进程仍持有该会话执行，因此并发运行可能在脚下失去会话。现在删除会先获取该会话的共享 Runtime 变更租约，并在删除事务内再次校验带栅栏的 `owner`/`epoch`/`token` 身份；多会话级联删除复用已持有的租约组，不再为每个子会话重复获取进程内锁。
  - `mothx pure` 使用的租约预检现在以只读方式打开会话数据库，不执行迁移、完整性修复或 WAL 设置，因此安全检查不会修改它所检查的数据库。

- **未对外声明的工具调用在执行前被拒绝**
  - 供应商响应属于不可信输入：此前只要供应商发出工具调用，agent 就会执行，即使当前模式并未对外声明该工具，因此幻觉或被注入的调用仍可能进入审批、持久化声明与注册表。现在执行前会先检查该运行的冻结注册快照，对未注册到该运行的工具调用直接返回工具错误，注册表变更只对后续构建的 Agent 生效。

- **会话身份只在准备工作全部成功后才提交**
  - `BindSession` 会在加载会话的专家绑定与上下文资源之前就发布新的会话身份，因此加载失败时 Runtime 已挂在一个初始化到一半的会话上，而调用方却认为绑定失败。现在先解析这些依赖会话的资源，全部成功后才发布身份；TUI 的 `activateSession` 也改为在决策恢复与 Runtime 绑定都成功之后才提交 `session`/`cwd`，失败的切换不会再让适配器与 Runtime 停留在不同会话上。
  - 绑定时会为新绑定的会话重建 Runtime 拥有的附件与输入服务。因此长生命周期的 Runtime（TUI 在 `/sessions` 切换时复用一个，CLI 的 `--shared-runtime` 也复用同一个）在切换会话后，不会再把新的上传写入第一个会话的附件目录。
  - Serve 的 `/clear` 会创建新的会话管理器，却仍把会话的 Runtime 绑定在已删除的旧管理器上，导致下一次提示在一个已不存在的会话上执行。现在清除会话后会在复用前把 Runtime 重新绑定到新的管理器。

- **SQLite：过期二级索引会被修复，而不是阻断启动**
  - 写入被中断后，即使所有表页完好，`PRAGMA quick_check` 也可能报出 `wrong # of entries in index`，此前完整性检查会直接让启动失败且无路可走。索引内容由表行派生，因此现在对这一精确情形执行 `REINDEX` 并复检后才继续；其他完整性失败仍会中止启动，因为它们可能影响规范数据。
  - 拿不到写锁的修复现在会被归为争用（另一进程仍持有该数据库，索引未被重建），而不再看起来像“修复一个损坏文件失败”。重试窗口复用托管连接本就携带的 busy 预算；锁释放后，未被改动的数据库仍能被正常修复。
  - 已完成的修复现在会“恰好一次”上报（CLI 与 TUI 的启动提示，serve/ACP/渠道的日志），因为需要修复索引意味着这个数据库已经经受过一次写入中断。

- **会话运行时租约不再被短暂的数据库抖动打断**
  - 长任务偶尔会被 `session runtime lease was lost` 中断，即使并没有其他进程占用该会话。“每租约一个心跳”被合并为“每个会话目录一个调度器”时引入了一个竞态：只要某个 tick 观察到该目录为空，调度器就退出循环，即便片刻前刚申请到的租约仍然存活；它在调度器注册表里留下一个“已停止但仍被登记”的条目，后续申请再也无法替换它，于是该租约永远得不到续期，之后某次执行期写入便发现它已过期。
  - 现在调度器只有在真正把自己从空闲目录的注册表中注销后才退出；而仅因数据库繁忙/不可达导致的续期超时会在下一个心跳 tick 继续重试，不再被当作归属丢失。归属由 `owner`/`epoch`/`token` 的 fenced CAS 判定，而非墙钟过期：抢占必然 bump epoch，所以“过期但仍带自己身份”的行依然属于自己。只有真正的 fenced 抢占或已 release 才判定丢失。心跳重试预算改由共享的 `busy_timeout`（`db.BusyTimeout`）推导，使单个 tick 能完整消化一次被争用的 begin，并且租约丢失现在会带原因打日志。

- **渠道子代理的终态事件在父 run 结束后仍能送达观察者**
  - 渠道会话派生的子代理可能比父 run 的事件流活得更久（例如随 run 结束被取消）。此前 dispatcher 在父 run 一结束就删除 root-agent → session 映射，因为它检查的是 dispatcher 级别的 manager，而不是真正持有子代理的会话级 manager；于是迟到的终态事件无法再路由，观察者会永远停在 “running”，已完成或失败的成员也永远不会被上报。现在只要 root 仍在运行或还有子 agent 存活，映射就会保留；当 root 已结束且最后一个子代理进入终态后才释放。

- **Web UI：知识库扫描状态在刷新后不再丢失**
  - 在 Web UI 知识库页面点击重新扫描时，HTTP 请求会一直阻塞到整个索引完成，且没有记录任何进行中的作业信息，于是该知识库只会显示为「未索引」，刷新页面后扫描状态就完全消失了。
  - 现在 serve 处理器通过进程级缓存的 Runtime service 把扫描作为后台索引作业提交并立即返回运行中的作业投影，list/get 接口使用与 ACP 相同的投影暴露实时的 `indexing` 进度（阶段、已完成/总文件数）。知识库页面会渲染当前阶段，并在扫描进行时轮询，因此刷新页面会继续显示状态，而不是把它丢掉。
  - serve 端缓存的 service 现在会在 settings.json 变更时刷新自身的 settings 快照，因此后续扫描会使用更新后的 Indexer provider/model，同时保留进行中的后台作业注册表。

- **被内容审核拒绝的图片不再让整个会话失效**
  - 供应商的内容策略拒绝——例如 DashScope/千问的 `InternalError.Algo.DataInspectionFailed: Input image data may contain inappropriate content`——以 HTTP 400 返回，但此前所有 4xx 都被当作可重试。同一张被拒的图片会在 provider 的退避重试与 Agent 的流失败重试中被反复发送（数分钟的 "Retrying…"），而拒绝是永久性的，最终 run 仍然失败；更糟的是，出问题的图片留在持久化历史里，之后的每一轮都会重发它，于是什么都无法继续，只有新建会话才能恢复——连 `/clear` 都不行，因为它会重新加载同一份历史。
  - `provider.IsContentRejectionError` 现在单独识别这一窄类文案（data inspection、content policy/moderation/filter、"inappropriate content"），并让 `IsRetryable` 对它返回 false，失败因此立即浮现而不再消耗重试预算。Agent Core 随后就地自愈：先剥离本轮新增的图片，若仍被拒再剥离整个对话中的图片，把每张替换为模型可见的说明（告知该图片被供应商内容过滤拦截、像素已不可用），并追加一条可重放的 `content_override` 会话记录，使重放（同进程或重新加载后）都不会再次发送该图片。run 会在不含该图片的情况下重试，会话得以继续；若该回合已经流出可见输出，则只做自愈不再重跑，避免输出重复。

- **Serve：Windows 上保存配置不再报 "Access is denied"**
  - 在 Windows（包括把数据放在 exFAT 移动磁盘上的便携部署）上，通过 Web UI 启用微信/飞书通道或保存任何 `serve.json` 变更都会失败，提示 `sync config directory: Access is denied`。原子配置写入在重命名后会对父目录执行 fsync——这是 POSIX 的持久化惯例——但在 Windows 上，`FlushFileBuffers` 作用于只读目录句柄时，在任何文件系统（包括 exFAT）上都必然返回 `ERROR_ACCESS_DENIED`。由于失败发生在配置文件已经替换到位之后，接口返回了错误，但新配置从未应用到运行时。
  - 现在在 Windows 上跳过重命名后的目录刷新（与 etcd/bolt 的做法一致）；配置文件本身仍在重命名前 fsync，持久性不受影响，Unix 平台行为不变。

- **MCP：图片类工具结果不再退化为占位符，模型能看到真实图像**
  - 返回图片内容的 MCP 工具，到达模型时只剩字面量 `[image content: image/png]`。base64 载荷其实已经在 MCP 响应里，但客户端把所有内容块一律解码成文本，工具也只返回文本结果，于是截图类 MCP server 能报告坐标、模型却看不到画面。`resources/read` 的二进制资源更彻底：`blob` 字段没有对应的结构体字段，反序列化时整个载荷被丢弃，连占位符都不会出现。
  - 现在 `tools/call` 与 `resources/read` 会把 image 块投影为 `tools.ToolResult.Contents` 中真实的 provider 图片内容，复用与 `read`、`browser` 截图工具完全相同的 provider 感知预处理，并补上 `blob`/`uri` 资源字段的解码。无图片的结果保持历史文本形态，现有文本类 MCP 工具行为不变；解码失败、超限或超量（单次上限 4 张，与 ACP 投影上限一致）的图片降级为文本说明而非让调用失败。非视觉模型是否接收图片仍由 Agent Core 的图片能力闸门决定。

- **SQLite：瞬时 busy 的事务开启会重试**
  - 多个进程打开同一个会话目录时会争抢唯一的写锁。DSN 对所有非只读事务使用 `BEGIN IMMEDIATE`，因此当其他进程在 `synchronous(FULL)` 下持续提交时，某次 begin 的等待可能超过连接的 `busy_timeout`，让健康的数据库直接报 `database is locked (5)`。
  - 重试策略现在与 DSN 归属一起放在 `internal/db`：`BeginTx`（Bun）、`BeginSQLTx`（原生 `*sql.DB`）与 `RunInTx` 只对 `SQLITE_BUSY`/`SQLITE_LOCKED` 在有限预算（90 秒）内退避重试（200ms 起、上限 2s）；非瞬时错误原样返回，调用方的 context deadline 优先。
  - DAO 的 `Begin`/`BeginTx`/`RunInTx`（含 bindings 助手）、`internal/db.Write` 以及 session 的建表与迁移边界全部改走该策略，并发启动与普通写入不再把瞬时写锁冲突变成硬失败。

- **Workflow：失控 DSL 脚本受墙钟预算约束**
  - 当调用方的 context 不带 deadline 时，`while (true) {}` 这类 workflow 源码会让评估一直跑下去、把进程挂死。源码评估（只构建节点图，worker agent 之后原生执行）现在同时受两道边界约束：调用方 context 与墙钟预算，谁先触发谁中断 VM。
  - 预算为：workflow 运行 30 秒，交互式创作检查 `workflow_lint` 5 秒（必须快速失败）；超时映射为 sentinel `ErrJSEvaluationTimeout`（lint 结果是稳定可读的错误），调用方取消仍按原契约返回 context 错误。`Runner.EvalTimeout` 允许调用方收紧预算，零值保持上述默认常量。

- **已取消/已过期的决策不再阻塞分叉**
  - 若会话唯一的决策其实已被取消或超时，此前仍被当作存在待处理决策，导致分叉被以 `source session is active` 拒绝。现在所有决策账本读者共享同一套词汇表，取消/超时决策（以及旧的渠道请求事件名）都能正确清除，分叉得以继续。决策事件名与 `{"decision": …}` 信封各自有了单一属主，因此无论哪个界面写入，跨入口的决策恢复都读取同一批记录。

- **流中途网络中断自动重试，不再直接终止回复**
  - 供应商流在已输出正文/思考内容之后遭遇瞬时传输错误（`connection reset by peer`、意外 EOF、网关 5xx 等）时，此前整个 Run 直接以 `stream read error: ...` 失败：供应商级重试只覆盖尚未出现可见输出的流，Agent 级重试只覆盖空闲流超时。
  - 现在 Agent 循环会对这类瞬时错误做有限续写重试（最多 2 次）：已输出的部分内容被持久化进历史，并注入引用精确后缀的续写指令，模型从中断点直接继续生成，不会重复用户已经看到的内容；尚无可见输出时则直接重跑整轮。已发出工具调用的回合、上下文溢出（有专门的压缩恢复路径）与空闲流超时（有专门的重试路径）保持原有行为，Responses 远端状态回合也继续沿用既有的 failover 路径。

- **Desktop：技能市场默认选中 SkillHub.cn 而非 ClawHub**
  - Desktop 技能页的市场此前取 ACP 市场列表的第一个条目，而该列表按字母序排列，`clawhub.ai` 排在 `skillhub.cn` 之前，于是即使全局配置的 `skillHub.defaultMarket`（产品默认即 SkillHub.cn）另有指定，目录也会默认落在 ClawHub。默认市场是规范配置状态，适配器不应按列表顺序猜测。
  - `mothx/manage/skillhub/markets` 现在增量投影按 settings 解析的 `defaultMarket`（留空时回落产品默认 `skillhub.cn`），Desktop 目录引导按「用户已选 → ACP 投影的默认市场 → 首个市场」解析；categories/search/detail/install 的兑底市场也改走同一解析器，显式留空的配置不再报 `unsupported skill market`。

- **数据库迁移失败时改为备份并重建，不再阻塞启动**
  - 当 `sessions.db` 的 schema 无法被当前版本升级时（迁移不可应用，或表缺少必需列），此前每条命令都会以 `database schema is incompatible` 失败，用户除了手动删库没有别的出路。现在 `internal/db` 会对每个数据库做一次恢复：把无法迁移的库快照到原文件旁边（`sessions.db.migration-failed-<时间戳>.bak`，优先使用 SQLite `VACUUM INTO`，VACUUM 本身失败时回退为 checkpoint 加原始文件拷贝），删除旧文件集（含 `-wal`/`-shm`/`-journal`），再在其位置新建空库。
  - 恢复会明确告知用户而非静默处理：`internal/db` 记录日志，CLI/TUI 在启动时打印 “Database migration error” 提示并给出备份文件路径（旧会话都还在里面）。只有 schema 拥有者（`internal/session`）能把失败标记为可重建；写锁竞争、迁移被取消、只读文件等情况一律保持数据库原样，并把原因附在错误信息里，因此健康数据库在外部压力下永远不会被替换。

- **流式工具调用参数非法时会被修复，绝不猜测执行**
  - 供应商可能流式发出参数为空或非 JSON 的工具调用，而 Go 1.27 的 JSON v2 编码器会校验 `json.RawMessage`（`jsontext.Value`），非 nil 的空值会让整条记录在会话与重放边界以 `unexpected end of JSON input` 失败。`provider.NormalizeToolCallArguments`/`NormalizeMessage` 现在会把这类调用修复为安全的空对象 `{}`，同时把原始载荷保留在 `InvalidArguments` 供诊断；所有持久化与重放路径都会在存储前规范化 —— Agent 循环的用户与消息输入、`AppendMessage`/`AppendMessages`/`AppendContentOverride`/clone、run 的用户/助手记录，以及持久化 turn/message 写入。
  - 非法调用不再被当作「猜测的副作用」重放：Agent 会把它记录为失败的工具结果并注入一条瞬时恢复提示，使下一次请求重建合法的 JSON 参数，而不是假定已发生任何副作用。`marshalSessionEntry` 在修复后重试一次失败的 marshal，作为最后一道防线。

### 🔧 改进

- **统一供应商/模型目录到 `docs/provider-model-list.md`**
  - `docs/provider-model-list.md` 现在是唯一的供应商/模型参考：原先基于 OpenRouter 快照的 `docs/models.md` 已删除并合并进内置目录。该文件由 `docs/scripts/generate-models.py`（`make docs-models`）从 `internal/config/settings.go` 生成，覆盖全部内置供应商（API 协议、vendor、thinking 格式、BaseURL、API Key 环境变量）以及每个模型的上下文窗口、最大输出、推理、输入模态与价格，并保留 Quick Reference 与配置字段说明。

- **模型预设统一新模型的初始默认值**
  - `config.PresetModelConfig` 现在是某个模型 ID 草稿默认值的唯一来源：优先采用当前提供商的配置，其次匹配内置目录中的同 ID 模型，最后回退到安全的通用默认值（256K 上下文、默认开启思考、文本输入）。模型发现、provider factory、TUI 认证设置、WebUI 提供商编辑器、Serve 模型目录与 ACP 提供商目录都会以相同方式为新录入的模型填充默认值，并通过 `modelDefaults` 把通用默认值投影给客户端，使客户端编辑器从同一组值起步。

- **工具注册收敛到共享 Runtime**
  - 管理器绑定的工具组（sub-agent 工具集、`delegate_subagent`、workflow 工具）的安装、卸载与换代重装现在由 `agentruntime.SynchronizeToolGroups` 统一负责：TUI、CLI/WebUI（serve）、channels、ACP 只提供策略和当前 AgentManager 句柄。管理器更换会重装工具组，确保工具实例始终指向当前管理器；逐工具开关在重注册后不丢失；绑定专家团队仍强制启用完整规范 sub-agent 工具集。
  - Registry 装配只剩一套实现：`agentruntime.BuildRegistry` 统一负责 plan/skill_ref/browser/image_generation/question 工具策略，`Builder.Build` 直接复用，资源刷新会对账 image_generation 的设置开关。因此 ACP 会话在设置启用时也能获得 `image_generation` 工具（此前仅 TUI/WebUI/serve 会话有）。
  - 规范工具名不再手抄：`workflow.ToolNames()`/`workflow.RemoveTools` 与统一的内置工厂清单取代了多处重复的注册/卸载名单。`internal/architecture` 新增守卫，禁止在构造所有者和一个已记录的 TUI `/btw` 桥接之外直接调用 `tools.NewRegistry`/`tools.NewRegistryWithConfig`。
  - `extend_budget` 与 `plan` 同列为本地工具：其调用不再消耗持久化工具执行记录，与其无副作用语义一致。内容块克隆在各处补齐了 `FileContent`，与 image/audio/video 一致。

- **SQLite：会话库写压力三阶段优化**
  - 连接持久化策略从 `synchronous(FULL)` 调整为 WAL 推荐的 `synchronous(NORMAL)`：提交不再在持有唯一写锁期间 fsync（fsync 集中到 checkpoint），多进程共享同一会话目录时的写锁占用从 fsync 级收缩到 page-cache 级，此前记录的「其他进程持续提交导致 begin 等待超过 busy_timeout 而报 database is locked」的场景基本消除。进程崩溃仍然零丢失；OS 崩溃/断电可能回退最近一次 checkpoint 之后的秒级提交（数据库不损坏，缺失的 run 终态由既有的租约过期 → orphan → 有界恢复路径收敛）。`MOTHX_SQLITE_SYNCHRONOUS=FULL` 可按进程一键恢复旧持久性，新旧版本进程混布共享同一库文件是安全的。
  - 工具结果合批落盘：会话域新增 `AppendMessages`，agent 一轮迭代的多条工具结果以父子链单事务写入（每事务上限 64 条，超出自动分批），租约围栏与叶子乐观检查仍在写入同一事务内完成；工具密集轮次的写事务从 N+3 降到约 3。assistant 消息先于工具副作用落盘、批量失败即 `session_save` 失败的语义保持不变。
  - 租约心跳合并：从每个活跃租约独立 goroutine 每 3 秒一次续期事务，改为每会话目录一个调度器把本进程在该库的全部租约放进单事务批量续期（每租约 owner/epoch/token CAS 围栏不变，被顶替或已释放的租约仍只影响自己）；稳态后台心跳写从 N 事务/3s 降为 1 事务/3s/进程。TTL、心跳间隔、重试预算与 30 秒有界恢复保证全部不变，最后一个租约释放后调度器自动退出。
  - `internal/db` 新增进程级 busy 重试与事务 begin 等待指标（`BusyRetryStats`/`BeginWaitStats`），经 expvar 以 `mothx_sqlite` 发布，`--debug` 启动时可在 pprof 服务器的 `/debug/vars` 直接读取，跨进程写锁竞争从此可观测。
  - 完整方案、多进程论证与压测矩阵见 `docs/proposal/sqlite-write-pressure-reduction-proposal.md`。

### ✅ 测试

- 数据库：`internal/db` 固化 begin 重试策略 —— 只有 SQLITE_BUSY/SQLITE_LOCKED 会重试，其他驱动错误与到期 context 原样上抛，驱动码经错误自身的 `Code()` 分类，`RunInTx` 保持提交/回滚语义。
- Workflow：失控脚本在 50ms 预算下被中断（修复前该用例会挂死），正常源码评估行为不变，lint 路径返回 invalid 与超时文案。
- Serve：生成的模板与判定使用同一常量，带首尾空白的占位符仍被识别而真实/空 token 不会误报，`serve init-config` 的输出必须包含警告。
- Agent 循环：十个真实 `bash echo` 调用经由同一个并行批次执行（同步屏障只在十个 worker 同时存活时放行），并以顺序启动用例固化启动语义 —— 按模型声明顺序上报启动、进行中的调用不被更早的审批等待阻塞、更早调用失败时释放排队调用、后台工具调用复用同一套顺序句柄。
- Runtime：跨进程接管用例改为在有限预算内重试「过期 + 接管」这一对操作，并给 helper 启动留出容忍负载的窗口，因此慢机器上的失败会停在有明确诊断的 setup 阶段，而不是误判被测不变量。
- 决策账本：覆盖共享事件名、信封与读取器的往返与重放，遗留渠道事件名仍可解码，且已取消决策不再阻塞分叉。
- 成员等待：交互式（TUI）非团队 lead 会为运行中的成员保持 run 打开，无头（CLI）则正常结束。
- 架构：新增守卫拒绝适配器测试中新增使用 legacy session run/lease API 或低层 `agent.New`，其余夹具由带原因的 allowlist 冻结。
- systeminit：固化共享 `/systeminit` 提示词 —— 交互式才有的 question 指引、去空白的附加指令置于 finalNote 之前、空白输入忽略、确定性。
- 流失败恢复：流中途 connection reset 经由续写重试恢复 —— 已输出部分被持久化并从精确后缀继续，无可见输出时整轮重跑，预算耗尽后上报原始错误 —— 而已经发出工具调用或错误不可重试的回合不会重试。
- SQLite 写压力：`internal/db` 固化 synchronous 默认 NORMAL、`MOTHX_SQLITE_SYNCHRONOUS=FULL` 覆盖与 busy 重试计数（永久错误不计数）；会话域覆盖 `AppendMessages` 的父链与重放顺序、stale writer 整批拒绝且不落任何行、超过事务上限自动分批、子代理表隔离；租约心跳调度器覆盖单目录单调度器、同批续期、epoch 被顶替的租约单独 lost 而幸存租约照常续期、最后一个租约释放后调度器退出。另新增写压力压测形状 A/B/C（多进程写不同会话、FULL/NORMAL 混布、单进程多会话多租约）并报告 busy/begin 竞争指标，`MOTHX_WRITE_PRESSURE_SCALE` 可放大负载用于基线对比。
- 工具调用参数：`provider` 固化空参数与非 JSON 的修复（原始载荷保留在 `InvalidArguments`）；Agent 将非法调用记为失败的工具结果并注入恢复提示，而不是执行猜测的副作用；会话 append/重放保证修复后的记录仍可 marshal。
## v1.3.100

### ✨ 新功能

- **独立的制品发布开关**
  - TUI/CLI、WebUI/API、Desktop/ACP 与消息渠道现在分别拥有制品发布开关，且全部默认关闭。每个入口只启用共享 Runtime 托管的 `publish_artifact` 路径，不会联动其他入口。

- **TUI、WebUI 与 Desktop 全端主角团**
  - 会话可通过 `--expert <id>` 或 TUI `/expert list|show|bind|unbind|switch` 命令绑定可复用主角包。团队包会注入 lead 身份与名册并自动启用成员调度；单人包只改变 lead 身份。
  - 替换已绑定主角会创建分叉，而不会覆盖源会话。WebUI 主角面板和 Desktop ACP 的 **Expert** 选项复用同一条 Runtime 绑定与分叉路径。
  - 成员生命周期投影现在携带成员名称、emoji、角色和主角身份，供 TUI、WebUI 与 Desktop 卡片展示。成员完成会在 lead 的边界投递，绝不会自行启动新 run。
  - ESM 仅在目标可运行且会话真正空闲时续跑；待处理输入、决策或成员终态事件都不能绕过该 gate。
  - 新增内置 `expert-creater` Skill：通过 TUI/WebUI 的 `/skill expert-creater` 或 Desktop/ACP 的 `/expert-creater` 启用后，当前 Agent 会在项目 `.mothx/experts/` 中创建并安装经校验的主角团。

- **WebUI：聊天输入框斜杠命令建议**
  - 在聊天输入中键入 `/` 即弹出建议下拉框，覆盖全部支持的斜杠命令（`/clear`、`/mode`、`/model`、`/defaultModel`、`/models`、`/sessions`、`/status`、`/compact`、`/delegate`、`/alloweditpath`、`/allowautoedit`、`/workflows`、`/skill`、`/skills`、`/rule`、`/esm`、`/help`），并对 `/esm` 提供专门的子命令过滤（objective/edit/pause/resume/clear/guide）。
  - 使用 ↑/↓ 导航，Tab 或 Enter 补全（当输入与选中项完全一致时 Enter 直接发送），Esc 关闭，或点击选中；选中后光标定位到插入命令的末尾。输入框保持完整的 combobox/listbox 无障碍状态（`aria-expanded`、`aria-activedescendant`、`aria-selected`）。
  - 运行进行中、API 被禁用或输入包含换行时不显示建议。

- **WebUI：Runtime 托管的知识库管理**
  - 新增 **知识库** 工作区：通过与 ACP 和 Desktop 相同的 Runtime/session 服务完成目录知识库的列表、新建、编辑、扫描、查询和删除。原生目录选择器不可用时回退到内置目录浏览器；源文件与索引存储始终由服务端持有。

- **Desktop：精简首页预设，快捷操作一键填入提示词**
  - 首页预设标签精简为「办公 / 代码 / 创作」，中英文预设描述同步收紧。
  - 快捷操作改为将完整、可直接发送的提示词（含可替换的 `[主题]` 占位符）填入输入框，一键即可开始真实任务，而不再是空泛的标签文案。

- **Desktop：开发模式（`make desktop-dev` / `npm run dev`）**
  - 新增开发运行器：监听 `renderer/src/`、`renderer/index.html` 与 `renderer/styles.css`，变更后自动重建 `dist/renderer` 并无缓存刷新 Electron，ACP 子进程无需重启；`main/` 与 `preload/` 仅在启动时构建一次，修改后需手动重启。
  - 开发模式（`MOTHX_DESKTOP_DEV=1`）自动打开 DevTools（以独立外部窗口打开，不嵌入主窗口），Chrome DevTools Protocol 仅监听 `127.0.0.1:9223`（可用 `MOTHX_DESKTOP_DEBUG_PORT` 更换本地端口），renderer 产物变化时自动重载窗口；不启动 `mothx serve`，也不向 renderer 增加任何 HTTP/API 通道。
  - 开发实例使用独立的 `desktop/.dev-user-data/` 用户数据目录（可用 `MOTHX_DESKTOP_USER_DATA` 覆盖），不会与已安装的 Desktop 争夺单实例锁，也不会复用其本地展示状态。

- **Desktop：在线技能市场（SkillHub Catalog）**
  - 新增 ACP 特性键 `manageSkillHubCatalog` 与增量式 `mothx/manage/skillhub/*` 方法族（markets/categories/official/search/detail/targets/installed/install/activate/uninstall），为共享 SkillHub 服务的纯 ACP 投影；请求必须绑定活跃会话，Desktop 无法任意选择安装目录。
  - Desktop 技能页新增「在线市场」区块：市场/分类筛选、关键词搜索、官方推荐，以及安装/更新/启用到当前会话/卸载，可装入当前会话的项目或全局技能目录。
  - ACP 会话现在跟踪多个已激活技能（此前启用新技能会顶替上一个），同一会话可同时启用多个技能。

- **Desktop：应用背景图片扩展选项**
  - 背景图可应用于整个应用或仅首页，支持适配方式（填满裁切 / 完整显示 / 拉伸铺满 / 循环平铺）与对齐位置（中 / 左 / 右 / 上 / 下）。
  - 背景遮罩与表面毛玻璃随图片透明度自适应减弱；全局背景下的标题栏使用可读性更强的对比表面与文字阴影，保证窗口控制按钮清晰可辨。
  - 外观设置独立为单独的「外观」设置分类。

- **主角团成员提问直达 lead**
  - 成员需要决策时向 lead 提问，而不是向用户提问：问题进入会话邮箱，以 `[MEMBER_QUESTION]` steering 消息（或 `subagent_wait` 中 `status: question` 的待处理条目）投递，并由 lead 用 `subagent_answer(handle: "<成员>", question_id: "…", answer: "…")` 回答；用户只在 lead 事件流上看到该提问的投影。
  - 该邮箱通路在所有能派生成员的会话中生效 —— 多 Agent、delegate 与 workflow 模式 —— 不限于绑定主角团的会话；`subagent_wait` 在这些会话中同样能报告待处理的成员活动。只有绑定主角团的会话会在收尾轮为仍在运行的成员保持 run 打开；其他会话正常结束本轮，并在下一个迭代或下一次 run 时看到通知。
  - 回答一个已不在待处理的提问（已回答、已过期或属于其他成员）会返回错误而不是静默成功。阻塞式 `delegate_subagent` 子 Agent 不会提问，因为它的调用方正停在工具调用里，无人能作答。

- **在 Desktop 与 WebUI 重试失败的消息投递**
  - Desktop 的通道设置列出当前会话失败的持久化投递（平台、操作类型、状态、失败码、尝试次数与最后更新时间），并提供逐条重试；WebUI 在通道设置中通过 `GET /api/deliveries/failures` 与 `POST /api/deliveries/retry` 暴露同一份 Runtime 事实。
  - 两个入口都投影 Runtime 自己的判定：只有 failed 且传输级的操作才提供重试，进行中、已投递与永久失败的操作会被拒绝，而不会被打回重试队列（拒绝原因与持久化 fence 一致）。

### 🐛 问题修复

- **Browser：内置 Skill 不再写入项目目录**
  - Browser 指引现随内置 `vibe-browser` Skill 提供。在 TUI、WebUI、Desktop、ACP 或频道中启用 Browser 不再创建 `.skills/vibe-browser/SKILL.md`；用户主动创建的同名项目或全局 Skill 仍可覆盖内置指引。

- **频道：Browser 选择在 Runtime 重装配后保持有效**
  - 频道会话持久化的 Browser 选择现在同时驱动初始 Registry 构建和 Runtime 资源重装配。显式启用 Browser 后，Session Runtime 附着时不再将该工具移除。

- **TUI：运行期间提交的提示词排队执行，不再顶替当前运行**
  - 同一会话同一时刻只允许一个前台执行。此前在运行进行中提交输入会直接替换内存中的运行句柄，导致活跃运行的终态清理与运行时租约被孤立。现在此类提交会在 TUI 中排队，仅当前一个运行到达规范终态并释放租约后，才启动下一个排队提示词 —— 覆盖所有终态分支（成功、失败、未完成与取消）。
  - 排队的提示词保留 Runtime 预制的附件（`agentruntime.PreparedInput`），并通过同一输入契约重新提交，附件在延迟期间保持不变。

- **TUI：`/defaultModel` 与 `/model` 共用同一模型目录逻辑**
  - `/defaultModel` 选择器现在通过 `providerfactory.ResolvedModels` 解析每个 Provider 的模型列表 —— 与 `/model` 和 WebUI 选择器背后同一套工厂解析目录（内置预设与 settings 覆盖合并）—— 不再直接解析原始 `settings.json` 的 models。settings 条目仅配置凭据或部分模型的 Provider 不再丢失其余内置模型。

- **被取消的运行不再被记为成功**
  - 在等待成员期间、或最后一轮进行中被取消的运行，现在以 `aborted` 原因记为 cancelled，而不再被投影为正常完成；从终态事件推导状态的入口（ACP/Desktop）会显示用户请求的取消结果。
  - 因输出上限被截断、但已通过升级或续写恢复的那一轮，不再被判为 incomplete：截断标志现在只作用于自己那一轮，不会泄漏到下一轮。
  - TUI：已退役的事件流会继续被排空，让被取消的运行总能完成终态记账；被取消的缓存 Agent 会在下次提交前丢弃；因运行提前结束而残留的运行中工具行会被终态化。

- **消息频道：有界投递重试窗口**
  - 持久化投递操作改为在可配置窗口（默认 10 分钟）内重试，而不是在固定尝试次数后放弃。传输级失败会自动重试、由 serve 重连恢复路径重新打开，或由运维通过 ACP `mothx/manage/deliveries/retry` 重开。
  - 永久性失败（平台 4xx、不支持的媒体类型、投影损坏）保持 failed：失败投影返回 `retryable` 标记，重试入口会拒绝非 failed 或不可重开的操作而不是把它们打回 `retry_wait`，持久化层执行同样的 fence。仅因依赖失败而终止的操作会随依赖一同恢复。

- **频道：被显式关闭的 sub-agent 工具不再被重新打开**
  - 把 sub-agent 工具重新指向会话级 manager（它拥有会话邮箱）时，不再复活用户关闭的工具：普通多 Agent 选择保留逐工具开关，绑定主角团的会话仍以完整工具集为权威。

- **并行工具调用按声明顺序上报启动**
  - 并行工具批次现在按模型给出的顺序上报每个调用的启动，参数解析与 worker 调度不再让后面的调用看起来先启动。该顺序只约束启动、不阻塞执行：调用之间仍然并发运行，各自独立等待审批与持久化执行记录，完成顺序不受限制；结果、transcript 顺序与 provider 续写消息维持原有的顺序保证。Responses 后台运行也使用同一套顺序句柄。

### ✅ 测试

- TUI：新增测试断言运行期间提交的输入仅排队而不替换租约持有者，且排队提示词只有在取消流程完成持久化运行终态并释放租约之后才会启动。
- TUI：`/defaultModel` 新增覆盖，断言对话框模型列表与工厂创建的 Provider 列表（`/model` 路径）一致，覆盖部分模型覆盖与仅凭据两类 settings 条目。
- 主角团：覆盖 Runtime 绑定/分叉、命名成员事件、TUI 与 Serve 的“成员终态不直接开 run”守卫、ACP bind/fork 进程路径、Desktop 投影与跨入口 ESM 空闲 gate。
- 频道：全“可选工具”契约测试验证每个可用的持久化工具选择都会出现在解析后的会话 Registry 中。
- 主角团：成员提问 → lead → `subagent_answer` 闭环、已失效提问的拒绝、邮箱归属（会话 lead vs 辅助角色、定时任务、团队绑定的 ESM worker），以及非团队会话在不为成员等待的前提下投递成员通知。
- Agent 循环：成员等待期间取消、以及被后续轮次恢复的截断轮的终态覆盖。
- 频道：sub-agent 工具与 lead 共享同一会话邮箱；部分工具选择不会被重新注册复活。
- 投递：永久失败的重开拒绝，覆盖运维入口与持久化 fence 两层。
- 投递：WebUI 端点覆盖列表、重试成功以及永久失败/进行中/未知操作的拒绝；Desktop 投影覆盖同一判定与双语文案。
- Runtime：孤儿恢复并发用例改用同步屏障证明 worker 重叠，不再依赖时间窗口，因此不会在高负载下抖动。

## v1.2.99

### ✨ 新功能

- **WebUI 与 TUI 统一使用服务端解析的模型目录**
  - 新增 `GET /api/models/catalog` 端点，通过 `providerfactory.ResolvedModels`/`SortProviderIDs` 解析全部可选 Provider/模型 —— 与构建 TUI Provider 模型列表使用的是同一套共享逻辑 —— 并返回规范化默认值与排序后的 Provider 列表。即使当前活跃 Provider 来自内置预设或 serve 参数而非 settings 的 providers 映射，也依然可选。
  - `stores.js` 由 `models` 迁移为 `modelCatalog`；Chat 新会话选择器改为直接消费服务端目录，不再在客户端合并原始 settings JSON，移除本地 `buildModelCatalog`/settings 兜底推导。设置页各入口（默认 Provider/模型下拉、Provider 编辑器）消费同一 store，继承的内置预设模型新增专用中英文标签。
  - TUI 认证对话框的 Provider 排序委托给 `providerfactory.ProviderSortPriority`，TUI 对话框与 WebUI 目录共用同一套排序逻辑。

- **Enable Supervisor Mode（ESM）：斜杠命令控制、共享引导与证据追踪**
  - WebUI 的 ESM 控制改为与 TUI 相同的 `/esm` 斜杠命令（`/esm <objective>`、`/esm status|edit|pause|resume|clear|guide`），不再使用专用图形控件 —— 移除 500 行的 `ESMControls` 组件，聊天输入与 ESM REST API 共享同一条服务端 objective 路径。
  - 新增引导（guidance）模块：`/esm guide <text>` 将用户引导排队并打上 objective 当前版本戳；Supervisor 将待处理引导注入每个非恢复角色（role）的提示词，并在角色结果应用后恰好消费一次 —— 由核心统一持有生命周期，TUI 与 WebUI 适配器共享。
  - 新增证据（evidence）模块：共享的 `EvidenceTracker` 按角色运行累积工具调用证据（唯一工具调用 ID、按工具的计数/错误），使 `ApplyWorkerResult`/`ApplyReviewResult` 中“工具支撑证据”校验不会在适配器之间产生分歧。
  - ESM 不再强制 token/时间预算：移除 `budget_limited` 状态、`SetBudget`/预算提示词与 TUI `/esm budget` 子命令；`TokensUsed`/`TimeUsedMS` 仅作可观测性计数。阻塞审计阈值集中为 `BlockedAuditLimit`（连续 3 次运行报告相同 blocker 后置为 blocked）。
  - 无人值守派生运行通过 `agentruntime.ResolveUnattendedMode` 解析执行模式：仅 `os` 从会话模式继承，其余会话模式一律回退为 `yolo`，ESM 角色子代理不会因交互式审批而停摆（高危命令硬防护仍与模式无关）。
  - Supervisor 以基础 Run ID 执行 continuation（角色运行使用由其派生的带后缀 ID），由 Supervisor 统一持有两个适配器的终态 `FinishRun` 调用，并在 continuation 结束时清理更早 continuation 遗留的过期连续计数。

### 🐛 问题修复

- **ESM：失败 objective 转为暂停，杜绝静默重跑**
  - 不可重试的角色失败现在会将 objective 置为暂停，须显式 `/esm resume` 才能再次运行 —— 排队的引导或后续触发器不再静默重跑已失败的任务。超时与可重试的传输错误仍走受 `RecoveryLimit` 约束的恢复路径。
  - Serve 启动时不再重放历史上持久化为 "active" 的 ESM objective：角色可能在进程退出前刚刚失败，因此 `Create`/`Edit`/`ResumeESM` 成为仅有的显式执行入口。
  - `esmCoordinator` 新增带 done 通道与有界等待的 `stop`/`stopAll`；Serve 关闭时取消所有 ESM worker 并等待其释放会话/运行时引用（`SessionRuntime.Shutdown` 仍是最终资源边界），已关闭的协调器拒绝启动新 worker。

- **无桌面服务器上的原生目录选择器**
  - Unix 环境下缺少 `DISPLAY`/`WAYLAND_DISPLAY` 时，原生选择器明确报告不可用而非静默失败，让 Web UI 回退到内置目录浏览器。启动失败且 stderr 带诊断信息的场景现在会作为错误暴露，不再被误判为对话框取消。

### 🔧 改进

- **目录浏览器：Windows 盘符根目录与按路径解析的允许根**
  - `/api/browse` 的允许根（allowed-root）解析现在接收请求路径；Windows 各盘符根目录通过虚拟浏览根列出（盘符根之间没有可供导航的公共父目录）。`DirBrowser` 新增 `initialPath` 属性、一次性打开语义、服务端返回的 `selectable` 标志与刷新支持。

- **工具恢复审计记录**
  - `RequestToolExecutionRecoveryRecords` 记录用户的显式确认并仅返回匹配的中断调用；记录作为审计证据保留，恢复则以全新执行开始。新增 DAO 列表接口（`ListRequestedToolRecoveries`）向 Serve 暴露已请求的恢复记录。终态 Run 绝不会被重新激活来消费这些记录。

### ✅ 测试

- ESM：新增/扩充引导生命周期（版本戳、注入、一次性消费）、证据追踪、不可重试失败即暂停、基础 Run ID continuation、预算移除、`/esm` 斜杠命令一致性，以及协调器 `stop`/`stopAll`（含已关闭协调器拒绝启动）的覆盖。
- Serve：进程级测试断言启动绝不重放历史 ESM objective；browse-root 测试覆盖允许根解析与 Windows 盘符根列出；原生选择器测试覆盖无桌面不可用与 stderr 诊断场景。
- Provider factory：目录解析与 Provider 排序测试；settings：`qwen3.8-max-0902` 预设断言。
## v1.2.98

### ✨ 新功能

- **Gitee/Moark 新增模型：`qwen3.8-max-0902`**
  - `gitee` 和 `moark` 两个提供商均新增 `qwen3.8-max-0902`，支持 1M 上下文窗口、128K 最大输出与文本/图片输入。

### 🔧 改进

- **TUI：死代码清理与决策生命周期对齐**
  - 移除未使用的函数（`renderLiveAssistantMessage`、`renderPlanPanel`、`formatPlanForDisplay`、`normalizeHistoryLineEndings`、`resolveESMStoreDir`、`updateViewportContentWithFollow`），并精简对应的 plan/ESM 测试覆盖。
  - 问题请求现在通过 `DecisionService` 注册，挂起的问题与审批一样可持久化、可重放；重复的问题请求会被拒绝。
  - 终态决策状态根据实际运行状态映射，不再一律将挂起决策标记为 `cancelled` —— 只有显式取消才记录 `cancelled`，其它任何终态记录 `timed_out`。
  - 延迟打印循环新增 `stopPrintLoop` 退出路径，退出与重载前排空已排队的转录内容再清理。
  - 外部状态行刷新推迟到实际渲染时执行，将高密度事件突发合并为一次刷新。
  - `sessionsDel` 改为通过防御性的 `getSessionDir()` 辅助函数解析会话目录。

- **WebUI：设置页模型列表与新会话选择器保持一致**
  - 设置页的“默认 Provider / 默认模型”下拉改为复用新会话模型选择器背后的服务端解析目录（`GET /api/models/catalog`），因此内置预设 Provider 及其默认模型也可在此选择；表单中尚未保存的编辑会追加在目录之后，可在保存前直接选用。
  - 供应商设置同样复用该目录：左侧模型数量徽标显示解析后的模型数，模型列表额外以只读行展示未写入配置的内置预设模型（与新会话选择器一致，保存时不会持久化；添加相同 ID 的模型即可覆盖）。

### 🐛 问题修复

- **Serve Responses 恢复保持 Run 终态不变**
  - 恢复经用户确认的中断工具调用时，不再把已完成或失败的 durable Run 改回 `queued`，也不再重新接管其已终止的远端 Responses 任务。Serve 现在通过正常 Runtime 输入路径提交一条新的、幂等的恢复消息，并启动新的本地 AgentLoop Run；原 Run 保持不可变。
  - 移除仅供恢复使用的“终态转活跃”Run 存储 API，防止后续调用方绕过规范的单调生命周期。

### ✅ 测试

- TUI：新增问题决策注册（挂起类型、持久化、重复拒绝）与 ESM 存储目录解析测试。
- Serve：Responses 恢复测试覆盖原终态 Run 保持不变、新 AgentLoop 收到恢复消息，以及重复恢复请求幂等返回同一个新 Run。
## v1.2.97

### ✨ 新功能

- **Provider 在线模型发现**
  - 模型发现能力下沉到 `internal/provider`，提供共享辅助函数（`ModelsEndpoint`、`ResolveSecretRef`、`DiscoverModels`），可拉取并规范化 provider 的 `/models` 列表为 `DiscoveredModel`。OpenAI 兼容的 `/v1/provider/models` 与 model-test 接口改为调用这些共享实现，不再各自重复探测逻辑。

- **TUI：在认证对话框中拉取并搜索在线模型**
  - provider 模型列表与模型设置视图新增 "Fetch Online Models" 入口：以后台命令对草稿 provider 的 Base URL / API 类型执行发现，并打开 "Add Model · Online List" 视图，可将拉取到的模型加入或移出草稿。保存 provider 之前不会持久化任何内容，关闭对话框或切换 provider 后的过期结果会被丢弃，加载中/空/错误状态均有 zh/en 文案。
  - 在在线列表中输入即可过滤拉取到的模型，按模型 ID 与显示名以 精确 > 前缀 > 子串 排序，同分保持发现顺序；Esc 清空查询，无匹配时显示 "No models match." 提示。

### 🔧 改进

- **公共 SDK 边界：`agent/` 不再依赖 internal 包**
  - provider 桥接从公共 `agent/` 包移入 `bootstrap/`（外部模块本来就通过空白导入使用它），在 init 时注册 provider 解析钩子与具体工厂。
  - `agent.Builder` 不再预先解析平台会话目录（由内部 builder 在 Build 时解析默认值），钩子未注册时给出明确错误；示例改为空白导入 `bootstrap` 而非 internal 包。

- **会话存储完整性加固**
  - `DeleteSession` 现在通过其会话归属的父表级联清理没有 `session_id` 列的子表（`delivery_operations`、`attachment_deliveries`），删除会话后不再残留孤儿行。
  - schema 迁移按版本号升序执行，不再按切片顺序；前向建表引用不再依赖 FK 强制关闭。
  - Run 的非终态/终态状态集合集中在 `run_store.go`，作为唯一事实来源；SQL 字面量、部分唯一索引、fork、轨迹与恢复路径全部从中派生。
  - `EndConversationTurn` 对已关闭的回合幂等；会话条目 ID 扩展为 64 位；`IdentityLocks` 委托给引用计数的锁注册表；运行时租约总线在最后一个处理器退订后关闭 UDP 监听。

### 🐛 问题修复

- **TUI：单独回车即时提交**
  - 排队中的 Enter 曾被当作换行证据，导致每次快速输入后回车发送都要等满 120ms 的分片粘贴合并窗口。现在扩展空闲窗口仅在队列中存在真实粘贴证据（含换行的字符块或紧邻文本的 Enter）时启用；单独的延迟 Enter 保持正常 16ms 窗口并立即提交。

- **被放弃的 Durable 运行缺失错误原因**
  - 工具执行被中断后放弃的后台运行可能在进入终态时未持久化原因。现在通过专用注解边界（`RunDAO.UpdateErrorIfEmpty` → `session.AnnotateSessionRunError` → `agentruntime.AnnotateDurableRunError`）仅在错误仍为空时写入——不改变运行状态、不复活终态运行、不触碰活跃运行，首个记录的原因保持权威。Responses API 的放弃路径经该边界持久化原因。

- **后台运行协调器重复用户条目**
  - 准入阶段原子追加的用户条目在管理器重载后已存在于重放状态中；协调器现在按确定性 `RunUserEntryID` 匹配并复用该条目作为续接消息，不再向会话转录与 provider 请求追加重复条目。该检查在重试、恢复与进程重启间保持幂等。

- **通道轮换租约目标目录**
  - `AcquireRuntimeForRotate` 现在显式从生命周期属主获取会话目录（为空时回退到 dispatcher 配置的目录），使变更租约与强制释放等待作用于权威的 Session，而非 dispatcher 持有的任意目录。

### ✅ 测试

- 架构：新增 `public_sdk_boundary_test`，公共 `agent/` 包或 `example/` 模块再次导入 internal 包时失败。
- 新增会话测试：删除完整性（无孤儿行）、迁移升序执行、Run 状态集合一致性、引用计数锁注册表、租约总线监听器清理；`-race` 下放宽孤儿恢复的时序余量。
- 新增快速单独回车提交（分片粘贴续接仍受保护）与 durable 运行错误注解的回归测试。

## v1.2.96

### ✨ 新功能

- **运行时工作区输入物化**
  - 现在所有入口点（CLI、TUI、WebUI/API、ACP、微信、飞书）的用户文件统一由一个前端无关的输入契约负责。适配器提交源流，`internal/agentruntime` 将接收的文件物化到项目工作区，首条用户消息声明文件路径与元数据，由 Agent 决定是否以及如何读取每个文件。
  - 图片不再在摄入时就自动转换为厂商图片内容；输入资源通过 `input_resources` 表持久化，并拥有 Runtime 托管的完整生命周期（`PrepareInput`/`AttachPreparedInput`、丢弃/删除/清理、`input_resource_events`）。
  - TUI 的 `/paste-image` 现在提交由 Runtime 写入的流；Web UI 新增聊天附件上传/预览；ACP 的提示内容（文本/图片/文件/音频/视频）与微信/飞书入站媒体都统一走同一入口。

- **基于租约的执行准入与孤儿运行恢复**
  - 旧的 `TryLockRuntime`/`TryLockRuntimes` 路径被显式、按用途和运行绑定的运行时租约取代，覆盖 CLI、TUI、ACP、Serve、通道和定时任务：带引用计数的 durable 租约守卫（`AcquireExecutionAdmission`/`AcquireFork`/`AcquireMutations`、运行绑定）以及针对陈旧/孤儿运行的恢复与协调模式。
  - 新增 `RecoveryCoordinator`，通过启动扫描和周期/唤醒驱动的重试以租约优先方式收敛孤儿运行，并由 `session_run_recoveries` 表提供持久化状态、重试计数与幂等重放。
  - 会话运行时快照现在暴露准入/恢复事实（`reserved`、`local`、`external`、`detached_remote`、`orphaned`、`recovery_failed`、`inconsistent`）；Web UI 显示对应状态徽标，并在会话忙碌时禁用删除/fork。

- **Durable 投递发件箱**
  - 新增投递意图与有序操作（`delivery_intents`/`delivery_operations`），支持确定性的 `PlanDelivery` 序列（caption/上传/发送/回退）、Runtime 的 claim/fence/重试协调器、助手消息/Run/回合/事件/意图的终态原子提交，以及服务启动恢复。
  - 微信（图片/视频/文件）与飞书（图片/文件）出站媒体通过冻结的传输上下文原生投递；发布产物移动到工作目录之外的私有存储，打开时校验完整性（大小 + SHA-256）。

- **幂等的运行提交**
  - 新增 `runtime_submissions` 表，冲突时进行对账处理：submit-key 冲突复用已有提交而不是创建重复记录，使 Run 准入具备重试安全性。

- **火山引擎新增模型：`glm-5.3-flash`**
  - `volcengine`、`volcengine-agentplan` 和 `volcengine-codingplan` 三个提供商均新增 `glm-5.3-flash`，支持 1M 上下文窗口与文本/图片输入；与 `glm-5.3` 一致，默认不发送 max_tokens。

- **Gitee/Moark 新增模型：`glm-5.3-flash`**
  - `gitee` 和 `moark` 两个提供商均新增 `glm-5.3-flash`，支持 1M 上下文窗口、128K 最大输出与文本/图片输入。

- **新增 AMD Radeon 厂商支持**
  - 新增 `amd-radeon` 厂商，Base URL `https://developer.amd.com.cn/radeon/api/v1`，OpenAI 兼容协议。
  - 新增 `DeepSeek-V4-Flash`（1M 上下文）与 `Qwen3.8-Flash-Next`（1M 上下文）模型。

### 🔧 改进

- **仅 DAO 的 SQL 迁移**
  - `internal/db` 现在统一管理进程级 SQLite/Bun 连接生命周期与事务边界；会话、定时任务、用量统计、ESM 与投递相关 SQL 全部迁移到 `internal/dao` 持久化对象。
  - 移除 `internal/commondb` 兼容包与投递遗留桥接；架构守卫以最小迁移归属 allowlist 强制 DAO-only 边界。

- **Web UI 加载与状态稳定性**
  - 路由视图（Chat/Sessions/Stats/Cron/Skills/Settings/Login）改为懒加载，只拉取当前路由的 chunk；lucide/bits-ui/svelte 依赖合并为稳定的 vendor chunk。
  - 会话运行时状态（加载/PATCH/轮询/模式切换）抽成可单测的管理器；历史快照逐字段合并，陈旧的持久化投影不会覆盖实时助手文本。

### 🐛 问题修复

- **缓存输入 token 重复计费**
  - 用量统计现在通过 `UncachedInputTokens` 正确计算未缓存输入 token，避免在 Anthropic、OpenAI 兼容与 Google 三种线上格式中重复收取缓存读取费用。

- **ListSessionRuns 连接死锁**
  - `ListSessionRuns` 在 `session_runs` 行循环内查询 `input_resources`，在单连接池（MaxOpenConns(1)）下永久阻塞，导致带运行记录的会话在 TUI 启动时挂起。现在先耗尽外层行再一次性批量查询，并新增断言其正常完成的回归测试。

- **Durable 运行终态事件稳定性**
  - `RunExecutor.Finalize` 不再为 durable 运行发布终态流事件；`FinalizeRun` 在 `FinishDurable` 提交助手消息后保持唯一发布者，避免 WebUI 历史重载与数据库写入竞争。当内存标记已清除时从规范 Run 行恢复 durable 身份；终态化期间容忍已关闭的会话回合，幂等重试仍能提交最终条目与终态事件。

### ✅ 测试

- 架构：`input_contract_guard_test` 在 TUI、CLI、WebUI/API、ACP 与 Channel 入口点强制单一输入契约。
- 扩展准入/恢复测试：租约优先的孤儿收敛、执行快照、停止处理、幂等性与跨进程租约行为；投递进程集成测试覆盖 claim/fence/重试与协调器恢复。
- 新增缓存输入 token 计费与 `ListSessionRuns` 死锁的回归测试。

## v1.2.95

### ✨ 新功能

- **新增 Gitee/Moark 模型：`qwen3.8-flash`**
  - 支持 1M 上下文、文本/图片输入，默认不发送 max-token 上限。

- **CLI 持久化运行**
  - CLI `runPrint` 现在通过 `agentruntime.ExecutionRuntime` 持久化规范的 durable run，与 WebUI、消息通道和 ACP 的运行生命周期保持一致。

- **UDP 运行时租约总线**
  - 新增尽力而为的 UDP `SessionLeaseBus`，在运行时租约和运行状态变化时唤醒本地进程。
  - 使用定向回环广播和去重；SQLite 租约与 durable 记录仍是唯一权威。

- **按运行选择厂商/模型（API 与 Web UI）**
  - `POST /v1/responses` 运行新增可选 `provider` 字段；支持解析并校验 `provider/model` 限定 ID，厂商与模型不匹配时返回结构化错误。
  - 运行使用请求厂商的 Agent，通过共享 `SessionRuntime` 构建；运行策略快照与请求指纹记录厂商。
  - `/v1/models` 现在返回每个模型的所属厂商。

### 🔧 改进

- **ClawHub 歧义技能 slug 自动解析**
  - 当 ClawHub 对无归属前缀的技能 slug 返回 `409 AMBIGUOUS_SKILL_SLUG` 时，客户端现在会自动解析唯一精确匹配的 slug，并使用解析出的归属者重试一次，安装 `clawhub.ai/custom-mail-fresh100` 这类技能不再需要手写 `@owner/slug` 形式。
  - 当匹配项无法确定唯一候选时，将返回列出所有候选 ref 的可读错误，而不是直接暴露原始 409 响应。

- **统一 Bun 数据库访问**
  - 新增共享的 `internal/db` SQLite/Bun 连接与事务层，并为定时任务、用量统计、ESM 目标和通道绑定增加 DAO 持久化对象。
  - 移除 `internal/commondb` 兼容包；共享连接与关闭统一由 `internal/db` 管理，已迁移表由 Bun DAO 负责访问，会话事务辅助统一使用 DAO 持有的 Bun 句柄。

- **事件代理重同步**
  - 事件代理新增 `SubscribeWithResync`；订阅者溢出时关闭 WebSocket，让客户端重连并重放 durable SQLite 游标。

- **运行时租约心跳**
  - 租约心跳现在对瞬态 SQLite 失败进行有界重试，并发布 `acquired`/`released`/`lost` 通知。

- **会话能力开关（沙箱/浏览器/联网搜索）**
  - `SessionRuntime` 新增 `CapabilitySnapshot`、`ConfigureCapabilities` 与 `SetCapabilityOption`；浏览器与联网搜索能力通过 `session_capabilities` 持久化并在加载时重放，同时同步核心工具。
  - ACP 会话在运行时租约下恢复持久化能力与额外目录；沙箱仍由进程策略拥有。

- **Web UI 厂商感知的模型选择器**
  - 新增可搜索的 `ModelPicker` 组件，带文本/图片/音频/视频/文件模态图标，替换原有模型菜单。
  - 聊天输入框基于 `/v1/models` 与已配置厂商构建级联模型目录，选择厂商后模型列表随之收窄，并在每次运行提交时携带厂商。

- **ACP 会话扩展方法**
  - 新增 `session/fork` 与 `mothx/session/setTitle` 处理、工作区窗口协商（`cwd`/额外目录）、fork 血缘级联删除以及 `available_commands_update` 通知。
  - 可选的编辑器上下文以有界的不可信上下文块注入；已释放运行时租约的历史会话加载时不再改写持久化绑定。

### 🐛 问题修复

- **后台运行乐观并发**
  - 在 durable admission 之后重新加载共享会话管理器，使后台协调器将用户消息附加到新叶子，而不是因乐观并发校验失败。

- **微信 iLink 入站连接恢复**
  - 微信适配器现在发送 iLink 上线/下线生命周期通知；仅在 `getupdates` 轮询成功后报告已连接；采用服务端建议的长轮询超时，并在重启后恢复 iLink 同步游标。
  - 请求现在携带 MothX 通道版本和 bot agent；iLink 返回畸形响应时会显式报错，不再静默当作空轮询处理。

### ✅ 测试

- 在 `TestResponsesRunAPIAbandonMarksInterruptedToolsWithoutRetry` 中检查废弃工具记录前获取运行时租约，与生产环境的 recovery caller 模式一致。
- 新增 ACP 测试：已释放租约的历史会话加载不得持久化默认值、运行时租约下的目录更新、历史会话标题修改。
- 新增 serve 测试：按运行选择厂商、厂商/模型不匹配、限定模型解析。

## v1.2.93

### 🐛 问题修复

- **GHCR 镜像构建改用 Go 1.27**
  - Docker 构建镜像现在使用 `golang:1.27.0-bookworm`，与 `go.mod` 一致，避免 GHCR 打包时出现 `go.mod requires go >= 1.27 (running go 1.26.1; GOTOOLCHAIN=local)`。

- **桌面端版本跟随 Git Tag**
  - 桌面端 `package.json` 只保留 `0.0.0` 占位符，不再写死发行号。
  - 打包时从 `MOTHX_VERSION`（如已设置）或当前 git tag（`git describe --tags --abbrev=0`）解析真实版本，并在构建时写入 `package.json`、`package-lock.json` 和 `mothxRuntime.version`。
  - 桌面端 CI 不再把分支名当作版本，而是使用显式 tag 覆盖或检出仓库的 git tag。

### 🔧 改进

- **ACP 安装诊断**
  - `initialize.agentInfo` 现在报告真实的 MothX 身份和构建版本。
  - 新增无需会话的 `mothx/doctor`、`mothx doctor --json` 和结构化 `MOTHX_ACP_ERROR` 启动诊断，检查结果不包含密钥原文。

- **清理 CI 测试工作流**
  - 移除了每次提交都会运行的 GitHub Actions 测试工作流，推送不再自动跑测试。

## v1.2.92

### ✨ 新功能

- **会话分叉与消息分支**
  - 会话现在可以从任意消息分叉并扩展出替代分支；执行意图通过带运行时锁的分叉路径传递。
  - 会话 schema 与迁移、运行/响应存储、条目处理、ESM 指引、后台运行协调器和 dispatcher 均支持分叉；TUI 会话命令/运行时与 WebUI 聊天/会话视图同步更新。

- **WebUI 轨迹视图与会话日志导出**
  - Serve WebUI 新增只读轨迹投影，将会话消息、工具事件和运行事件按运行/回合/步骤组织，不复制 Agent/Runtime 状态。
  - 服务端会话轨迹与导出端点位于现有会话路由下，会话头部新增日志下载操作（可选包含子会话）。

- **WebUI 现代化改造（shadcn-svelte 与 lucide）**
  - 引入 Tailwind CSS v4 和 shadcn-svelte 风格组件（button、badge、card、dialog、input、switch、tabs、tooltip），并新增 `$lib` 别名与 `cn()` 工具函数。
  - 用 lucide-svelte 图标替换侧边栏、会话、设置和列表编辑视图中的文本符号；新增品牌标志、工作区筛选菜单（全部/项目/未分组）以及 Ctrl+Shift+K 新建对话快捷键。

- **署名提交 Co-Author 设置**
  - 新增全局 "authored" 设置（默认关闭），在系统提示中附加 MothX 共同作者标记，引导模型创建 git 提交时包含 `Co-Authored-By: MothX <harness@mothx.net>`。
  - 已接入配置持久化、TUI 设置对话框和 WebUI 设置表单，并提供双语标签。

- **新增提供商模型**
  - DeepSeek（anthropic + openai）：新增 `deepseek-v4-flash-vision-exp`，支持 1M 上下文、文本+图片输入，默认不发送 max_tokens。
  - 火山引擎 codingplan：新增 `doubao-seed-evolving`，支持 1M 上下文和文本+图片输入。

### 🔧 改进

- **默认模式改为 YOLO**
  - 新安装和空 mode 回退现在使用 `yolo` 而不是 `agent`：包括 `settings.json` 的 `defaultMode`、Serve/API `DefaultMode`、CLI/TUI/ACP/WebUI、公共 SDK `Builder`，以及 `agentruntime` 的策略解析。
  - 显式 `--mode`、已持久化的会话 mode，以及微信/飞书强制 `yolo` 仍然优先。已有配置中的 `defaultMode: "agent"` 不会被改写。

- **Serve 原生目录选择器**
  - Serve 现在通过操作系统原生目录选择器（macOS、Windows、Unix）选择工作目录，无需手动输入路径。

- **统一设置组件**
  - 抽取共享的 `SettingsField`、`SettingsSection`、`SettingsSwitch` 和 `ProviderEditorDetail` 组件，统一 AppSettings、ServeConfig、Channels、Env、Logs、Memory、Overview、SkillHub 和 WorkDir 的设置视图布局与样式。

### 🐛 问题修复

- **WebUI 侧边栏与会话 ID 修复**
  - 侧边栏折叠状态现在持久化到 localStorage，并补充折叠/展开标签。
  - 移除未使用的轨迹时间线模式、状态、翻译和布局辅助函数。
  - 修复 `AllocateSessionID`：`sessions.db` 已存在但 ID 未注册时视为可用，并补充回归测试。

## v1.2.91

### ✨ 新功能

- **ACP 会话准入控制**
  - ACP prompt 现在先获取共享的会话运行时锁并检查持久化的活跃运行记录，再开始运行，使 ACP 入口与 TUI、WebUI 和消息通道串行化。
  - 运行时锁在已准入运行的整个生命周期内持有，其他适配器无法用新运行抢占其终态持久化；存在活跃运行的会话会被拒绝，返回 `session already has an active run`。

- **WebUI 服务端分配的会话 ID**
  - WebUI 现在通过 `POST /api/session-id` 从服务器请求会话 ID，而非在浏览器端生成，使会话身份保持规范统一，同时保留延迟创建的"新建对话"体验。
  - 服务端分配会对保留中及已存在的会话 ID 去重，并在 10 分钟后清理过期保留；浏览器端随机 ID 生成仅保留用于运行请求键。

- **会话重复 ID 拒绝**
  - 使用已存在的 ID 创建会话现在会失败并返回 `ErrSessionIDExists`，而不会将新头部静默合并进旧会话导致对话分叉。
  - 自动生成的 ID 在冲突时会重试（最多 8 次）；会话头部写入改用普通 INSERT，从而可靠地检测重复 ID。

### 🔧 改进

- **统一会话创建**
  - TUI、serve 和 CLI 现在通过 `agentruntime.CreateSession` 创建会话，取代直接的 `session.New(...).Init()`，将会话创建集中到共享运行时。

## v1.2.90

### ✨ 新功能

- **新增 Gitee/Moark 模型：`qwen3.8-27b`**
  - 支持 1M 上下文、文本/图片/视频输入，默认不发送 max-token 上限。

- **ACP 会话配置选项**
  - ACP 新增 `session/set_config_option` 和 `session/set_mode` RPC 方法，客户端可在不重建 agent 或 provider 的情况下更改每个会话的模型、模式和思考级别。
  - 每个会话在 `session/new`、`session/load` 和 `session/resume` 结果中携带一致的 `configOptions` 目录，`session/set_config_option` 会通知所有已连接的客户端更新后的选项。
  - 配置持久化到会话历史（`model_change`、`mode_change`、`thinking_level_change` 条目），在会话加载时回放，确保绑定在重启后和跨多个适配器共享同一会话时保持不变。
  - 稳定的流式消息 ID（`agent_message_chunk`、`agent_thought_chunk` 和 `user_message_chunk` 更新上的 `messageId`），将每个 prompt 回合的块分组为逻辑消息。

- **ACP 附加目录支持**
  - `session/new`、`session/load` 和 `session/resume` 接受 `additionalDirectories` 数组（绝对路径的工作区根目录）。工具注册表在这些根目录内解析路径，沙箱将其挂载为只读（严格模式）或可写路径。
  - 目录集作为 `additional_directories` 会话条目持久化，并在重新加载时恢复。
  - 会话列表端点（`session/list`）为每个会话暴露 `additionalDirectories`。

- **ACP 标准 Elicitation 表单协议**
  - 当客户端在能力声明中声明 `elicitation.form` 时，问题请求使用标准 ACP `elicitation/create` 方法，而非遗留的 `_mothx/request_question` 扩展，并带有类型化的 `requestedSchema` 信封。
  - 回放时，若重连客户端未声明表单支持，则优雅回退到旧扩展格式。

- **ACP 文件差异协议投射**
  - 工具调用更新现在包含 `diff` 内容类型，包含 `path`、`oldText` 和 `newText` 字段用于语义差异表示，同时保留现有文本内容。新建文件时 `oldText` 为 `null`。
  - 工具调用更新在存在差异时携带 `locations` 包含受影响文件路径。

### 🔧 改进

- **会话模式与思考级别持久化**
  - 新增 `EntryModeChange` 和 `EntryAdditionalDirectories` 会话条目类型，将模式切换和目录绑定记录到会话历史，实现完整回放和跨会话一致性。
  - `SessionRuntime` 拥有 `Model`、`Mode`、`ThinkingLevel` 和 `AdditionalDirectories` 作为会话级绑定，提供 `ConfigureSession`、`ConfigSnapshot`、`SetConfigOption` 和 `SetAdditionalDirectories` 方法实现原子读写。
  - `BuildAgent` 在适配器未提供覆盖时继承会话级模型、模式和思考级别，确保 ACP、TUI 和 WebUI 间一致的 Agent 构建。

- **ACP 严格 JSON-RPC 2.0 校验**
  - ACP 服务器现在强制要求：`initialize` 必须在任何其他方法之前调用、`initialize` 只能调用一次、空消息静默跳过、通知（空 ID）不发送响应、请求 ID 校验为 JSON-RPC 标量类型。
  - `cancel` 需要 `sessionId` 参数，对未知会话返回错误。

- **ACP 跨连接唯一运行 ID**
  - Prompt 运行 ID 现在包含随机后缀，防止 ACP SDK 请求 ID 在连接间重复时产生运行 ID 冲突。

- **CI 发布说明使用更新日志**
  - GitHub release 工作流现在使用 `docs/changelog_online_en.md` 作为发布正文，而非自动生成的发布说明，确保发布携带精心编写的更新日志。

- **FileDiff 新增 OldText/NewText**
  - `FileDiff` 现在保留完整的文件内容（`OldText` 和 `NewText`），用于需要语义差异而非展示补丁的协议投射。新建文件时 `OldText` 为 `nil`。

- **ContentBlock 文件字段扩展**
  - `FileContent` 新增 `Title`、`Description` 和 `Size` 字段，ACP `resource_link` prompt 类型将这些字段映射到 provider 中立的文件表示。

### 🐛 修复

- **ACP 空 Prompt 主体拒绝**
  - 仅包含空文本的 prompt 现在会被拒绝，返回 `empty prompt` 错误，而非进入 agent 循环。

- **ACP 不稳定测试与 CI 稳定性**
  - 修复了 wrapped thinking text 断言和 CI 中不稳定的 Go 测试。

## v1.2.89

### 🐛 修复

- **错误信息泄露防护**
  - Serve API 中的模型发现错误不再透传上游响应体，防止凭据、私有诊断信息或任意 HTML 泄露给客户端。仅 HTTP 状态码足以说明模型发现失败原因。
  - 运行提交中的预检错误信息现已清空 `Detail` 字段，确保原始解析/存储诊断不会通过 `DisplayErrorMessage` 投射到适配层。

### 🔧 改进

- **ACP 会话模型配置**
  - ACP 现在解析 `HARBOR_ACP_REQUESTED_MODEL`，声明会话级模型/模式/思考级别选项，并通过共享 Session Runtime 持久化配置和构建 Agent。标准 config/mode 更新、能力门控的 form elicitation 与 `session_info_update`、稳定流式消息 ID、多会话隔离与非法模型错误均由 Go stdio 进程测试覆盖。Harbor 兼容验证保持为显式外部检查，不进入默认测试或 CI。

- **CI 分支版本解析**
  - `Makefile` 现在优先使用 `GITEE_BRANCH` 环境变量进行版本字符串解析，回退到 `git describe` 再到 `dev`，确保 CI 构建携带正确的发布标签。

## v1.2.88

### ✨ 新功能

- **ModelScope 模型列表刷新**
  - `modelscope` 供应商扩展为 `https://api-inference.modelscope.cn/v1` 提供的完整 45 个模型目录：DeepSeek V4 Pro / Pro-0813 / Flash-0731、Qwen3.5-27B / 35B-A3B / 122B-A10B / 397B-A17B、Qwen3.8-27B、Qwen3 base / Instruct / Thinking / VL / Next / Coder 系列、Intern-S1 / S1-mini / S2-Preview、InternVL3.5-241B-A28B、MiniMax M1-80k / M3、GLM-4.7-Flash / GLM-5.2、Step 3.5 / 3.7 Flash、腾讯 Hy3、ERNIE-4.5 PT 系列等，并为每个模型配置了上下文、推理与输入（text/image/video）能力。

### 🔧 改进

- **运行失败中的 Provider 错误详情**
  - `ErrorInfo` 新增 `Detail` 字段，在安全回退的 `Message` 之外保留有界（最大 4KB）且已脱敏凭据的 provider 诊断信息。新增的 `DisplayErrorMessage()` 将两者合并供适配层使用，运行失败不再丢失 provider 上下文。
  - 该详情已贯通 ACP、频道、TUI、Serve API（事件、chat handler、run executor、run API 与 session stream）以及 Web UI，本地化消息会附加诊断输出。
  - `IsRetryable` 现在将所有 4xx/5xx HTTP 状态码视为可重试，并在错误字符串中做数字状态码匹配。

### 🐛 修复

- **TUI 紧凑视图隐藏思考内容**
  - 修复了紧凑事件显示将思考消息渲染为空字符串、导致推理内容在转录中丢失的问题。现在思考内容在紧凑与完整事件视图中都会渲染，推理不再丢失，切回完整视图时也不会重复显示。

- **Web UI 图片预览无障碍修复**
  - 消息中的图片缩略图改为带正确标签、可通过键盘激活的按钮，不再是无标签的可点击图片；灯箱浮层也支持键盘聚焦，可用 Enter/空格键关闭，解决无障碍告警并改善键盘导航。

- **全新检出时内嵌 Web UI 修复**
  - `ui/dist` 中现在跟踪一个占位文件，保证在构建生产 UI 之前 `//go:embed` 指令始终能匹配，同时锚定了 dist 忽略规则。

## v1.2.87

### ✨ 新功能

- **可配置并发数的并行工具执行**
  - 单个 agent 回合内的多个本地函数/自定义工具调用现在通过有界并行工作池执行。新增顶层 `toolExecution` 设置：`mode`（`"parallel"` 或 `"sequential"`）与 `maxConcurrency`（默认 `10`；`1` 为串行执行）。
  - 该设置在 Web UI 的 Settings > Tools 与 TUI 的 `/settings` > Behavior 中开放，适用于 TUI、Web UI/Serve、频道和 ACP 运行，并由子代理与临时代理继承。
  - 工具完成事件可能乱序到达，而回传给 provider 的续接消息会按原始调用顺序恢复。

- **TUI 紧凑事件视图**
  - 新建与已有会话现在默认启用紧凑事件显示。常规生命周期、usage、托管工具和压缩细节默认隐藏，可用 `Ctrl+G` 切换到完整事件视图；运行中的工具行会由完成结果替换。

- **OS 执行模式**
  - 在共享 Runtime、TUI、WebUI、频道、ACP 与子 Agent 中新增仅提供 bash、且不启用沙箱的 `os` 模式。普通 bash 调用会自动执行，配置的黑名单规则仍需审批，硬性高风险命令阻断也继续生效。

- **新增模型：`deepseek-v4-pro-0813`**
  - 在 Gitee 与 Moark 供应商中新增 `deepseek-v4-pro-0813` 快照模型，支持 1M 上下文窗口与推理，且默认不传 max-token（最大输出 token 上限由供应商发布）。

- **Web UI 图片灯箱**
  - 新增图片灯箱浮层，支持键盘导航（Esc/方向键）、上一张/下一张按钮、新标签页打开与图片计数。
  - 消息中的图片缩略图加大并带悬停放大提示，输入区图片预览卡片样式同步优化。

### 🔧 改进

- **Provider 并行工具调用支持**
  - Anthropic、Google 和 OpenAI 适配器现在在受支持时发送并行工具调用请求，并对拒绝该标志的网关遵守 `supportsParallelToolCalls: false`。

- **Anthropic tool-choice 兼容标志**
  - 新增 `supportsToolChoice` 兼容标志；当模型将其设为 `false` 时，Anthropic Messages 会整体省略 `tool_choice`（适用于拒绝该字段的网关），与并行工具调用控制相互独立。

- **设置 compat 深拷贝修复**
  - `cloneModelCompat` 现在深拷贝所有兼容字段（`SupportsToolChoice`、`SupportsParallelToolCalls`、托管工具、supported include、reasoning-effort/strict-mode 等标志），解析出的模型配置不再与原始设置共享引用。

- **频道 OS 模式审批对齐**
  - 频道中 `os` 模式的运行现在遵循与 `yolo` 相同的自动审批规则；高风险 bash 命令仍需审批。

- **TUI Bash 工具结果显示优化**
  - Bash 工具结果现在内联显示命令状态：`(执行中)`、`(执行成功)` 或 `(执行失败（退出码 N）)`。
  - 状态根据工具执行状态、错误和退出码推断，提供准确反馈。

- **系统提示词中的工具执行协议**
  - 系统提示词现在会声明工具执行协议（并行/串行以及每批并发上限），使模型的工具调用分组与本地执行器保持一致。
  - 有界并行工作池新增单项快速路径，跳过 goroutine/通道开销，覆盖常见的单工具回合。

- **审批/提问快照投递**
  - 审批与提问事件现在会附带运行时快照一起发布，错过实时帧的客户端（断开的 WebSocket、延迟订阅）仍能通过运行时投影看到待处理决策。
  - WebSocket 订阅/恢复时会发送重放后的运行时快照，弥合持久化重放与实时事件转发之间的空档。
  - 409 冲突响应会携带活动运行 ID，客户端可据此对齐视图并呈现停止控件。

- **跨端 CI**
  - 新增 GitHub Actions 工作流，覆盖 Go、Web UI、桌面端与安装包任务，并提供 `make test-all`/`test-ui`/`test-desktop`/`test-npm`/`test-pypi` 目标。

### 🐛 修复

- **审批记录自死锁**
  - 审批请求现在在 `approvalMu` 之外持久化，记录审批不再因自身互斥锁阻塞 Agent。

- **运行取消时审批自动拒绝**
  - 审批持久化期间发现运行已被取消时，请求会自动拒绝并留下决议记录，不再泄漏为待处理状态。

- **会话执行并发加固**
  - `APISession.Execution` 现在通过 `ensureExecution()`/`executionRuntime()` 访问器由 RWMutex 保护，后台工具进度与请求处理不再并发竞争会话执行。
  - ESM 协调器 `RunRole` 增加 agent manager 空值保护，并修复了 Web UI 中 SSE `readSSE` 的 CR/LF 分块边界处理。

## v1.2.86

### ✨ 新功能

- **OpenAI 后台运行重试**
  - OpenAI Responses 后台运行请求现在携带幂等键，并对可重试的失败按照配置的重试策略以指数退避自动重试。

- **频道运行时配置同步**
  - 频道（微信/飞书）运行和子代理现在使用与 Web UI 相同的 provider/模型/重试配置；通过 serve API 应用设置时会重建频道分发器运行时。

### 🔧 改进

- **重试设置即时生效**
  - TUI 在保存重试设置后会立即应用到当前 provider，无需重启。

- **Serve 设置 API 错误上报**
  - serve 设置 API 在应用设置失败时现在返回 HTTP 500 并携带错误详情，而不是仅记录日志。

- **GLM 5.3 替换 GLM 5.2**
  - `glm-5.2` 已被大部分厂商下线，现已在所有受影响供应商中替换为 `glm-5.3`：智谱 AI（`zai`、`zai-coding-cn`）、Gitee AI、Moark、火山引擎 AgentPlan/CodingPlan（仅保留已有的 `glm-5.3` 条目）、阿里百炼 Token Plan、华为云 ModelArts、京东智联云 JD Plan、百度千帆 Token Plan、CodePlayz（`opencode-go`）、OpenRouter（`z-ai/glm-5.3`）、Vercel AI Gateway（`zai/glm-5.3`）与 Cloudflare Workers AI（`@cf/zai-org/glm-5.3`）。均为纯文本输入模型。

### 🐛 修复

- **TUI Esc 中止并终结持久化运行**
  - 按 Esc 现在会在接受下一条输入之前取消并终结持久化运行；运行启动失败会以错误提示呈现，而不再静默卡住。
  - 已取消运行流中缓冲的过期事件会被忽略（新运行已安装新的事件通道），不再干扰或污染下一次运行。

- **Web UI 过期运行事件过滤**
  - 在接受替代运行或刷新后，被取代运行的延迟事件会被过滤，废弃流不再覆盖活动运行的对话记录或状态。
  - 运行生命周期版本号保护历史重新加载、运行时快照、响应运行轮询和停止处理，避免过时响应覆盖最新状态。

## v1.2.83

### ✨ 新功能

- **统一的 Agent Runtime**
  - 引入 `internal/agentruntime` 作为 TUI、Web UI/Serve、Channels、ACP 和 A2A 共享的权威运行时层。
  - 将 session 生命周期、持久化 run、决策/审批状态、run 事件和投递统一为同一条路径。
  - 各适配器现在将权威事件投影到各自的协议，而不是维护并行的状态机。

- **Web UI 项目会话管理**
  - 新增项目作用域的会话列表，支持搜索、重命名和删除。
  - 空或未命名的会话从历史中过滤；生成的会话标题会被持久化。
  - 会话元数据现在通过 serve API 存储和暴露。

- **ESM 后端任务系统**
  - 新增 Extended Streaming Mode 后端任务，并提供统一的运行时适配器。
  - ESM 目标、进度和恢复状态现在通过共享运行时流转。

- **Web UI Cookie 认证**
  - Serve 现在支持基于 Cookie 的 Web UI 认证。

### 🔧 改进

- **运行时控制**
  - 新增最大思考层级配置，并在重连后稳定运行时控制状态。
  - 任务启动期间现在显示工作进度。

- **错误处理**
  - 统一所有适配器的错误处理和重试逻辑。

### 🐛 修复

- **SkillHub 预检**
  - SkillHub 安装预检现在保持只读。
- **会话标题**
  - 最新生成的会话标题现在被正确保留。

## v1.1.82

### ✨ 新功能

- **交互式 TUI 国际化**
  - `settings.json` 新增 `tuilang` 配置，支持 `auto`、`zh` 和 `en`。`auto` 仅在 UTC+08:00 使用中文；`/settings` 菜单支持全局/项目保存范围，修改成功后立即生效。
  - 无论选择哪种界面语言，slash 命令语法始终保持英文。

### 🔧 改进

- **统一任务终态**
  - 每次 agent 运行都会发出唯一的规范事件 `EventRunFinished`，并携带 `success`、`incomplete`、`failed` 或 `canceled` 之一的 `TaskStatus`。
  - TUI、Web UI/Serve、channels、A2A、ACP、子代理和 workflow 现在都基于该事件判定结果；旧版 `EventDone`/`EventError` 事件仍保留以兼容现有消费者。
  - 用户中断、超时或 context 取消现在明确报告为 `canceled`；TUI 显示状态提示，不再显示红色错误。
  - 事件流在未发出终态事件时关闭，现在报告协议失败，不再被视为成功完成。

- **Provider 稳定性**
  - OpenAI Responses 流现在会对流事件报告的可重试失败进行重试。

- **调试体验**
  - 交互式 TUI 启用 `--debug` 时，会在启动阶段向终端打印一次 pprof 服务地址；持续的 provider 调试输出仍通过 `VIBECODING_DEBUG_LOG_ONLY` 写入 `debug.log`。

## v1.1.79

### 💥 不兼容变更

- **Workflow DSL 迁移到 JavaScript**
  - 将基于 Emacs Lisp 的 workflow DSL 替换为使用 goja 运行时的 JavaScript 实现。
  - 移除了 `vibeEmacsLispVm` 依赖和 Elisp 解释器。
  - 提供内置函数：`agent`、`phase`、`parallel`、`series` 用于 workflow 定义。
  - **不兼容变更**：Workflow DSL 语法从 Elisp 变为 JavaScript。用户需要相应地更新他们的 workflow 定义。
  - 保持了现有的 workflow 语义和 API 兼容性。

### 🐛 问题修复

- **Channel 运行状态同步**
  - 修复 channel（微信/飞书）运行状态不同步：取消 channel run 现在会同时 Abort agent（与 background 运行时对齐），不响应 context 取消的等待不再永久持有 session 运行时锁，`/new` 不再误报任务仍在执行。
  - 根治子代理终态事件丢失：`AgentManager` 新增终态生命周期监听器，channel dispatcher 将每次运行的根 agent 映射到所属会话；当子代理比父事件流活得更久（异步 `subagent_spawn`、运行取消、强制轮转）时，`done`/`error` 终态仍会送达观察者，子代理不再永远卡在 “运行中”；外部子代理接收端对事件流与监听器双路径投递的终态事件去重。
  - 修复测试基件竞态：channel 子代理测试 provider 原先按全局调用顺序分发响应，而父 agent 的后续调用与子的首个调用存在先后竞争；现改为按请求内容路由，子代理观察者相关测试转为确定性。

### ✨ 新功能

- **Channel 运行管理**
  - 新增 channel 运行看门狗：超过 `agent.run_stale_timeout_secs`（默认 600s）无 agent 事件、或总时长超过 `agent.run_max_duration_secs`（默认 4h）的 run 会被强制停止，持久化 run 状态收敛到终态。
  - 新增 channel `/stop` 命令、`/new force` 与 `/clear force`（先取消当前任务并等待宽限期再轮转）、非强制轮转时的占用提示、`/status` 展示运行状态，以及上一条消息仍在执行时的排队提示。
  - dispatcher 回退路径的会话轮转不再阻塞等待运行时锁；两条轮转路径统一为 try-lock + force 语义。
  - durable background 轮询新增全局上限（`api.backgroundRunMaxSeconds`，默认 6h），实时循环与重启恢复循环均生效；远端永不终态的 run 会以 `incomplete` 收尾并释放运行时锁。
  - agent 提问等待现在同时响应 context 取消，无人值守的运行时不会因等不到回答而永久挂起 run。

## v1.1.78

- 后台 run 的 `Idempotency-Key` 现在会在已有 run event 中记录非敏感请求指纹；同一 key 搭配不同消息会明确返回冲突，兼容重试仍复用原 run，不新增表结构。
- 工具执行记录复用前新增 session/turn/provider/tool/args 一致性校验；execution key 碰撞时拒绝复用，避免损坏记录导致错误的副作用结果。
- 工具结果写回增加状态条件保护；旧进程在 abandon 或新恢复后迟到的结果不会覆盖当前记录。
- TUI 现在会从共享 session 数据库发现未终态的 durable background run，并在终态回放提交后的 assistant 文本，重启后不再丢失后台结果。
- Channels background 完成事件现在记录 canonical assistant entry 和待投递标记；dispatcher 重启后收到下一条入站消息时会补投最终文本/附件，并通过 run event 防止重复投递。
- Channels background 的受限工具开始/结束状态也会写入 run event，重启补投时按事件顺序恢复后再发送最终结果。
- Channels background 运行期间也会通过原有 `ProgressFunc` 实时收到受限工具状态，断线后仍以 run event 补投。
- Responses attachment 的 provider 归一化与 WebUI 现在都会拒绝 localhost、私网、loopback 和 link-local HTTPS URL，同时保留 provider reference 供审计。
- 新增可选 provider-specific file resolver：Serve 仅允许 session 已归档的 file ref 下载，WebUI 提供文件附件下载入口，不把任意 URL 或 ref 变成代理。
- 附件下载入口增加非 OpenAI provider 的可选 resolver 回归验证，公共 Provider 接口仍保持不变。
- OpenAI Responses hosted item 现在由包内 descriptor registry 统一声明 capability、恢复策略和 attachment policy；未知上游类型仍保留归档但不会被猜测执行或下载。
- Background Responses 的 `incomplete` 终态现在保留已生成的部分文本、附件和 `incomplete_reason`，不会再被错误转换为 `failed`。
- Background poll/recovery 遇到明确的远端状态失效（权限、404/410、lineage 或 expired）现在也会复用本地 replay；普通 429/5xx 不会误触发回退，单个本地 run 最多自动 replay 一次。
- Code Interpreter 支持现有 hosted 配置 map 内的 MothX 私有 `mothx.maxCalls`/`mothx.timeoutSecs`；这些字段不会发送给上游，超额后台结果保留为 `incomplete`，超时会取消 runtime。
- Remote MCP hostname 增加确认式 DNS 私网预检；明确解析到私网/loopback/link-local 才拒绝，DNS 失败或超时保持放行，不把本地预检冒充上游 egress 控制。
- Code Interpreter file citation 现在保留 `container_id` provenance，并在 OpenAI resolver 中使用容器文件下载接口；普通 file ref 行为不变。
- WebUI 现在读取 `/api/capabilities` 的 Responses attachment download 能力；只有服务端明确报告不支持时才隐藏下载入口，未知 provider 不会被误判为不支持。
- WebUI capability 请求现在独立降级；旧服务或 capability API 不可用时不会阻断会话列表和聊天数据加载。
- `/api/capabilities` 现在同时暴露 provider-neutral `attachmentDownload`；非 OpenAI provider 只要实现可选 resolver 也能正确声明下载能力。
### 🔧 改进

- **Responses hosted 生命周期与恢复审计**
  - hosted item 的 added/done 生命周期现在贯通 provider、agent、Serve、TUI、channels、WebUI 和 public SDK；状态可通过 SSE/transcript 观察，并在 run event 中重连重放。
  - hosted 状态投影使用统一的字段白名单、标量限制和长度限制；工具执行中断会明确显示为 `interrupted`，不会伪装成普通失败或隐式重试。
  - 工具恢复会记录自动只读恢复或用户确认恢复原因；channels 平台提供稳定消息 ID 时支持作用域幂等键。

### 🧪 测试

- 增加 hosted lifecycle fixture、capability profile、恢复审计、跨入口事件 bridge 和 race 测试覆盖。

### ✨ 新功能

- **Web UI MCP 配置**
  - 在设置页面新增全局 MCP 配置编辑，并可从当前会话打开项目级 MCP 配置；两者共用现有 `mcp.json` schema。
  - 支持 `stdio`、streamable HTTP 和 legacy SSE 传输方式，以及命令参数、请求头、环境变量、配置模板、校验和原子持久化。
  - 新建 Serve 会话会加载保存的全局/项目 MCP 配置，并在 agent prompt 冻结前注册 MCP 工具。

- **原生 OpenAI Responses Web Search**
  - OpenAI Responses provider 现在会自动暴露原生 hosted `web_search` 能力，不再要求启用 MothX 本地 web search 设置。
  - 原生 provider 工具与可配置的本地搜索开关保持区分；当两者最终映射到同一上游 hosted tool 时会自动去重。

- **大工具结果预压缩摘要**
  - 超过大结果阈值的工具输出会在整段对话压缩前分别生成摘要，保留文件路径、标识符、命令、错误、决策及其他继续任务所需的关键信息。
  - 摘要请求采用有界并发，并会对临时限流错误重试；同时保持原有工具结果的顺序和身份，降低上下文压力。

### 🔧 改进

- **Provider 流式响应空闲超时与自动重试**
  - 流式 HTTP client 不再设置固定的 30 分钟总时长限制，只有上游长时间没有发送数据时才会超时，因此持续输出的长 SSE 流可以继续运行。
  - 在产生可见输出前发生流式超时的 agent 回合会自动重试最多两次，并向消息 channel 展示进度；重试耗尽后返回友好的错误信息。

- **上下文压缩超时与配置清理**
  - 压缩不再使用独立的五分钟截止时间；改由 provider 流式超时和调用方取消信号统一控制。
  - 移除未使用的空闲压缩配置和 UI 控件。上下文压缩现在仅在上下文压力达到阈值或显式请求时触发。

### 🧪 测试

- 新增流式空闲超时处理、自动重试与恢复、大工具结果压缩、限流重试及更新后上下文压缩行为的测试覆盖。

### ✨ 新功能

- **Web UI 中展示 Channel 子 Agent**
  - Channel 自有的子 Agent 事件现在会桥接到 Web UI 会话运行时；现有子 Agent 页面和 API 可以查看实时进度、工具调用、结果、完成状态及 transcript。
  - Channel 命令新增 `/help`，并同步子 Agent 生命周期更新，同时不转移 channel dispatcher 对运行时的所有权。

### 🔧 改进

- **微信消息投递**
  - 长回复现在会在安全的 UTF-8 边界拆分，并显示剩余投递次数。达到单条消息推送上限后，额外内容会排队，可通过 `/more` 继续接收。
  - 进度消息也会共用同一投递额度，并保留入站微信消息 ID，用于 channel 作用域的幂等与投递跟踪。
  - 截断的 HTTP/SSE 响应（`io.ErrUnexpectedEOF`）现在会被视为可重试的 provider 失败。

### 🧪 测试

- 增加 channel 子 Agent 集成、外部子 Agent HTTP、dispatcher 生命周期、MCP editor、session view、微信分片/投递及截断流重试测试覆盖。

## v1.1.77

### ✨ 新功能

- **模型级 `disableSamplingParams` 兼容标志（默认开启）**
  - 模型配置新增 `compat.disableSamplingParams`（三态）。默认开启：除非模型显式设置 `"disableSamplingParams": false` 选择启用，否则不再向任何模型发送 `temperature`/`top_p`。
  - 可在 TUI(`/auth` → 模型 → E. Compatibility → Disable Sampling Params，循环 auto → enabled → disabled）和 Web UI 设置的模型表格（允许采样列，勾选 = 发送参数）中配置。
  - 注意：通过 serve API 传递 `temperature`/`top_p` 的 OpenAI 兼容客户端，现在需要模型显式 opt-in 后这些值才会传给 provider。

### 🔧 改进

- **Web UI 历史会话排序与时间显示**
  - 会话列表现在按最后使用时间倒序排列，最近回复的会话显示在最上方。
  - Web UI 会话管理页面显示每个会话的最后回复时间；左侧历史会话仅保留最新优先的排序，不额外显示时间。

- **思考/推理模型自动抑制采样参数**
  - Anthropic：开启 extended thinking 时自动丢弃 `temperature`/`top_p`，符合 API 对 thinking 与采样参数互斥的要求。
  - OpenAI:chat completions 使用 OpenAI 风格 `reasoning_effort`、以及 Responses API 携带 `reasoning` 块时，自动省略 `temperature`/`top_p`(OpenAI 推理模型会拒绝这些参数）。

### 🧪 测试

- 为 Anthropic、OpenAI(chat completions + Responses)、Google 三个 provider 增加采样参数抑制测试，覆盖默认丢弃、显式 opt-in 透传与 deepseek 格式保留场景。

### 🐛 修复

- **Web UI 会话模式更新即时生效**
  - 修改会话运行时模式或能力后，Web UI 现在会立即应用服务端返回的权威运行时状态，不再等待会话列表刷新完成。与此同时会更新本地会话缓存；即使后台刷新暂时失败，模式控件也不会保持禁用或显示过期状态。

- **长会话上下文超限后永久卡死（微信/飞书 channel 尤为明显）**
  - 当 provider 因上下文窗口超限拒绝请求时（token 估算低估真实用量时可能发生，中文聊天场景更常见），agent 现在会先尝试 LLM 压缩后重试一次；如果压缩请求本身也超限，则降级为确定性截断（丢弃最旧的消息、仅在用户/助手轮次边界切割）再重试，而不是每条后续消息都报 `responses stream failed` 直到 `/new`。
  - 本地估算超过输入预算时的 context guard 错误路径同样接入该恢复逻辑。
  - 截断结果会作为 compaction 条目持久化，channel 会话（每条消息重建 agent）重载后不会再次加载超限的历史。
  - OpenAI Responses API 的 `response.failed` 事件现在会解析嵌套在 `response.error` 中的错误详情（Kimi 等服务端将失败原因放在此处），不再只显示笼统的 `responses stream failed`；channel 会话也会把压缩/恢复进度推送到消息平台。

- **Web UI 聊天丢失会话上下文**
  - Web UI 聊天使用的 submit-run API 从未将持久化的会话历史回放到 agent 中，导致每轮都以空上下文开始，模型表现得像全新会话（在切换 mode 后尤其明显）。后台 run 现在会加载会话 replay 状态，与 chat-completions 路径行为一致。
  - submit-run 请求体中的 `images`、`tools`、`skills` 字段此前被解析但静默忽略，现已生效：图片会按模型输入能力校验并作为图像内容块发送；`tools` 数组作为会话权威的能力开关集合应用；`skills` 用于激活会话技能（未知的 tool/skill 名称返回 400）。
  - 请求体中显式传入的 `mode` 现在会持久化到会话，后续 run 继续生效。

### ✨ 新功能

- **完整的 OpenAI Responses 运行时**
  - `api: "openai-responses"` 从基础流式支持扩展为完整的 Responses 运行时：支持原生 response item 回放、`previous_response_id` 与 conversation 状态模式、reasoning context/mode、prompt cache 控制、service tier、结构化输出、hosted tools 及工具调用控制；请求发送前会按当前模型的兼容能力进行校验。
  - Responses 会以原生 item 形式归档并关联到本地 turn，在 session 回放中保留 reasoning、引用/产物、工具输入和 response lineage。工具执行以 response turn 为幂等范围，provider 重复发送 function-call item 时不会重复执行工具。
  - Provider 配置 `responses.background: true` 可在 Serve 中启用可持久恢复的远程 Responses 后台运行。MothX 会轮询任务、在服务重启后恢复、执行本地 function/custom tool、持久化生命周期事件和结果，并通过 Responses run API 支持查询、取消、重连和放弃任务。

- **`-P --json` 打印模式流式 NDJSON 输出**
  - 在 `-P`（打印模式）下新增 `--json` 标志，将响应以 JSON Lines / NDJSON 流式输出到 stdout——每个事件一行 JSON，消费方可在事件到达时逐行读取，无需等待运行结束。
  - 每个 agent 事件各占一行：`start`（provider/model/mode）、`text_delta`、`think_delta`、`tool_call`、`tool_execution_start`、`tool_execution_end`、`tool_result`（含 `name`/`arguments`/`result`/`error`/`diff`）、`plan_update`、`usage`（token 与费用）、`context_usage`、`compaction_start`/`compaction_end`，以及作为流结束信号的 `done` 或 `error` 事件。所有进度、调试与诊断信息仍走 stderr，stdout 始终为纯 NDJSON。
  - 适用于 CI、自动化脚本和与外部程序集成场景。拼接助手文本：`mothx -P --json "总结" | jq -r 'select(.type=="text_delta").text' | tr -d '\n'`。以类型化对象查看整条流：`mothx -P --json "总结" | jq -s '.'`。

- **Serve 状态与能力中的 Web Search 可用性**
  - serve API 现在在 `/api/status`、session capabilities 和默认 session 创建中同时反映 `serve.json` 与 app-level `settings.json` 的 web search 配置。
  - Web UI 工具开关和状态快照在保存设置或 serve 配置后保持同步刷新。

- **桌面端 Release Workflow**
  - 新增 `.github/workflows/desktop-release.yml`，在推送 tag 时自动构建并发布桌面端安装包。
  - 支持 macOS 代码签名（`CSC_LINK` 支持 base64 或文件路径）、Windows 和 Linux 构建，使用 `electron-builder`。
  - 自动生成 SHA-256 checksums，并根据 tag 是否包含 `pre` 自动设置 prerelease 与 release notes，上传到 GitHub Releases。

- **新增模型：`deepseek-v4-flash-0731`**
  - 在 Gitee 与 Moark 供应商中新增 `deepseek-v4-flash-0731` 快照模型，支持 1M 上下文窗口与推理（最大输出 token 上限由供应商发布）。

### 🔧 改进

- **Responses 可靠性与重试处理**
  - Responses 流错误现在会纳入共享 provider 重试策略，而非立即失败。Cloudflare HTTP `524` 源站超时同样可重试，提升了短暂上游或网关异常时的稳定性。

- **Web UI 设置体验优化**
  - 保存 provider、app 和 serve 配置后立即刷新相关设置视图，使功能标志和运行时状态即时更新。
  - 聊天 Composer 的工具开关增加 title 提示，提升可发现性。

- **桌面端构建加固**
  - 提升 Electron 安装重试次数，并增加镜像源 fallback（`ELECTRON_MIRROR` → `npmmirror` → 默认源），提高 CI 稳定性。
  - 修复构建脚本中的 ESM 路径解析，并修正 macOS Electron 可执行文件路径检测。
  - 新增 `version:set` 脚本，从 release tag 同步更新 `package.json`、`package-lock.json` 和 runtime 版本元数据。

- **Serve Session 创建一致性**
  - 统一 `getOrCreateSession`、`defaultSessionCapabilities` 和 channel runtime status snapshot 中的 web search 能力解析逻辑。

- **Channels 会话选择器改为原生下拉框**
  - 将 Channels 设置页面的自定义会话下拉菜单替换为原生 `<select>` 控件，提升可访问性、键盘导航和移动端体验。

### 🧪 测试

- 新增 `settings.json` 和 serve config 对 `getOrCreateSession` 及 status handler 中 web search 行为的覆盖测试。

### 🐛 修复

- **Responses 工具调用与 Channel 会话选择器**
  - 在每个 response turn 内去重原生 Responses function/custom tool 调用，避免上游重复 item 导致工具重复执行，同时不同 turn 中合理的相同调用仍会执行。
  - 修复切换 channel 配置时 Channels 设置页面的会话选择器可见性问题。

- **Web UI 聊天与后台运行**
  - 修复 Web UI 后台运行不加载持久化会话历史的问题。提交的 run 现在会在调用 provider 前回放 session，包括切换运行模式后的下一轮对话。
  - submit-run 请求现在支持可选的 `images`、`tools` 和 `skills`：图片会按模型输入能力校验，`tools` 作为会话能力的权威集合，未知 tool 或 skill 返回 `400`；显式 `mode` 会持久化到后续运行。
  - 刷新页面后，如果服务端 run 处于 queued、running、cancelling 或 terminalizing 状态，会话仍保持忙碌。回放和实时 WebSocket 流中的生命周期事件统一处理，重连后停止按钮和运行状态保持正确。
  - 移除聊天界面重复的工具流卡片；工具活动仍可通过会话事件和工具结果视图查看。运行期间输入框会显示运行中提示。

- **Web UI 设置与模型选择器**
  - 移除设置概览中重复的功能开关卡片；功能配置仍可在 Serve 配置页面中使用。
  - 修复默认模型搜索选择器选择模型后重新展开的问题。现在会在更新选择值前可靠收起，并阻止焦点转移导致选择器重新打开。

## v1.1.76

### ✨ 新功能

- **空响应自动检测与重试**
  - 当 provider 返回空响应时，Agent 会自动重试请求，避免因网络抖动或上游短暂异常导致对话中断。

- **`vibe-browser` 升级至 v0.1.5**
  - 更新浏览器自动化技能，带来更好的页面交互和截图能力。

### 🔧 改进

- **Web UI 与 serve API 渲染 `insert` 工具**
  - Web UI 现在以专用调用视图渲染 `insert` 工具调用，展示目标路径、结构化位置（head/tail/before_line/after_line + 行号）、内容大小以及 `dry_run`/`dedupe`/`create_if_missing` 标志。
  - serve API 折叠模式工具格式化现在会渲染 `insert` 的 diff（此前仅 `edit`/`write`）；messaging channel 的进度行也会带上 `insert` 的路径。

- **Provider 预设回退统一**
  - 统一 `ResolveKey`、`ResolveProviderHeaders` 和 factory 中的预设回退逻辑，确保不同 entry point 使用相同的 provider 检测与 header 注入行为。

- **腾讯混元套餐移除 `hy3-preview`**
  - 从 `tencent-hy-plan` 与 `tencent-hy-plan-anthropic` 中移除 `hy3-preview`；腾讯云套餐目前仅提供 `hy3`。

- **文档图片优化**
  - 将架构、对比、模式等宣传图片转换为 webp 格式，减少文档体积并改善加载速度。

### 🐛 修复

- **GLM-5.2 与 Kimi K2.7 Code 为纯文本模型**
  - 修正了 `glm-5.2` 与 `kimi-k2.7-code`（含 `kimi-k2.7-code-highspeed` 变体、Fireworks 的 `accounts/fireworks/models/kimi-k2p7-code` 与 `accounts/fireworks/routers/kimi-k2p7-code-fast` 路由，以及路由 ID `moonshotai/kimi-k2.7-code`、`zai/glm-5.2`、`@cf/moonshotai/kimi-k2.7-code`、`@cf/zai-org/glm-5.2`）在多个供应商下被错误标记为多模态的问题。这些模型仅支持文本输入，`Input` 能力现改为仅 `text`，不再向其投递图片/附件载荷。已同步更新 `internal/config/settings.go`、`docs/provider-model-list.md` 与 `docs/models.md`。`glm-5v-turbo` 等真正的多模态模型保持不变。

## v1.1.75

### ✨ 新功能

- **输出 Token 截断自动恢复**
  - 当模型触达输出 token 上限时，Agent 会自动提升 max_tokens 上限（最高到模型原生输出限制）并重试；若仍截断，则进入「从中断处续写」恢复循环（最多 3 次），指示模型从中断位置继续输出，不重复已生成的内容。
  - 所有已知模型默认使用保守的 8192 token 输出上限，避免过度消耗 token；用户显式设置的 max_tokens 值始终原样保留。重试和截断状态通过事件推送到 TUI、serve API（SSE）和 Web UI。

- **内置模型与自定义模型列表合并**
  - 服务商模型列表现在会合并内置预设与用户自定义模型，而不是完全替换内置列表。自定义模型按 ID 优先覆盖；未被显式配置的内置模型仍会保留其完整预设参数。

### 🔧 改进

- **移除旧版配置目录迁移**
  - 删除了 `.vibe` → `.mothx` 和 `.vibecoding` → `.mothx` 的一次性自动迁移逻辑。项目路径工具函数现在位于 `internal/config/paths.go`，不再携带迁移副作用。

- **TUI 与 Web UI 截断状态提示**
  - TUI 在响应因输出 token 上限被截断时显示警告，并在自动重试进行中显示状态行。
  - Web UI 在聊天运行事件列表中显示来自 SSE 流的重试/状态事件。
  - serve API 在输出截断时返回 `finish_reason: "length"`，而不是一律返回 `"stop"`。

- **`insert` 工具在 Web UI 与 serve 侧的渲染适配**
  - Web UI 现在以专用调用视图渲染 `insert` 工具调用，展示目标路径、结构化位置（head/tail/before_line/after_line + 行号）、内容大小以及 `dry_run`/`dedupe`/`create_if_missing` 标志，并提供与 `write` 一致的内容预览。
  - serve API 折叠模式工具格式化现在会渲染 `insert` 的 diff（此前仅 `edit`/`write`）；messaging channel 的进度行也会带上 `insert` 的路径。

- **腾讯混元套餐模型列表**
  - 从 `tencent-hy-plan` 与 `tencent-hy-plan-anthropic` 中移除 `hy3-preview`；腾讯云套餐目前仅提供 `hy3`。

## v1.1.74

### ✨ 新功能

- **结构化文本插入工具 `insert`**
  - 新增专用文本插入工具，用于在已有 UTF-8 文本文件的头部、尾部、指定行之前或之后插入内容。
  - 支持自动换行、`exact`/`trimmed`/`line` 去重、`dry_run` 预览、结构化插入结果和 diff。
  - 对大于 32 MiB 的文件使用流式插入，配合文件锁、UTF-8/二进制校验、并发修改检测、`fsync` 和原子 rename，避免破坏原文件。
  - 与 `edit` 保持明确边界：文本匹配、替换和删除继续使用 `edit`；`insert` 不提供 `match`、正则或 occurrence 模式。

### 🔧 改进

- **火山引擎 Doubao 模型更新**
  - AgentPlan / CodingPlan 下线 `doubao-seed-2-0-code` 和 `doubao-seed-2-0-pro`，新增 `doubao-seed-2.1-turbo`。
  - 新增 `doubao-seed` 思考格式：`reasoning_effort` 支持 `minimal`（不思考）、`low`、`medium`、`high`（默认）四种模式，适用于 Doubao Seed 2.1 / Evolving 模型，按模型 ID 自动检测。

- **npm 发布代理可见性**
  - npm 按需发布脚本使用 `all_proxy`、`https_proxy` 或 `http_proxy`（包括大写变体）时，现在会输出 `use [proxy ...]`；日志会脱敏代理凭据。

### 🐛 修复

- **Windows SQLite 会话路径**
  - 修复 Windows 盘符路径被序列化为错误 SQLite file URI authority 的问题，避免创建会话时报 `invalid uri authority: C:`。

## v1.1.73

### ✨ 新功能

- **MCP PATH 命令解析与健壮的客户端生命周期**
  - stdio MCP 服务器命令不再需要绝对路径；命令通过 `PATH` 解析，并正确合并环境变量（Windows 下大小写不敏感，且无重复项）。
  - 新增入站请求队列，为 sampling 和 notification 消息提供背压机制。
  - 现在会校验 JSON-RPC 响应 ID 是否与请求 ID 匹配；不匹配的响应将被拒绝。
  - HTTP 响应体解析上限为 16 MiB；SSE 多行 data 负载以换行符连接。
  - 客户端生命周期使用按客户端隔离的 context 与 cancel；`Close` 会取消进行中的请求并关闭空闲 HTTP 连接。
  - 资源和 prompt 发现错误（非 method-not-found）现在会导致 `ConnectServers` 失败，不再被静默忽略。
  - MCP 配置文件现在通过临时文件 + rename 原子写入，权限为 `0600`。
  - ACP 新建会话时 MCP 失败会回滚已持久化的会话。
  - SSE `messageUrl` 被校验为 `http`/`https`；任意 scheme 均被拒绝。

### 🔧 改进

- **统一会话 Schema 管理**
  - 用 `schema.go` 中的统一完整 schema 定义替换了增量迁移逻辑（`migrations.go`），使用 `EnsureCurrentSchema()` 实现幂等初始化。
  - 实现了健壮的 SQLite 连接处理，启用 WAL 模式和 busy timeout。
  - 新增 `CloseDatabases()` 用于退出和重载时的正确清理，以及 `OpenStandaloneDB()` 供调用方管理数据库连接。
  - 修复了 cron 调度器 goroutine 生命周期管理，使用 `WaitGroup` 防止提前退出。

- **Web UI 审批与会话取消**
  - 取消运行中的 Web UI 会话时，现在会中止该会话的活动 Agent，包括尚未进入待处理队列的审批等待，避免会话一直停留在运行状态。
  - 审批请求与终态决议严格归属于对应 session 和 run，并持久化到 `session.db`；run 结束时，所有未决审批都会记录为已取消。
  - 审批面板现在会自动选中队列中的第一个待处理审批；当审批队列清空时，也会清理过期的审批状态。
  - 刷新页面或重新进入运行中的 session 后，仍可通过发送按钮旁的“停止”按钮取消服务端运行；终止完成后可继续发起新对话。

- **安装包版本管理**
  - npm、PyPI 及所有平台专用 npm 安装包版本统一升级至 `1.1.72`。

- **Web UI 移动端响应式适配**
  - 侧边栏在 ≤ 900px 屏幕下折叠为移动端抽屉（汉堡菜单模式），采用 Svelte 原生 `matchMedia` store + `{#if}` 条件渲染 + `transition:fly`/`fade` 动画；遮罩层和抽屉仅在展开时存在于 DOM 中，避免点击穿透问题。
  - 统计页面移动端适配：KPI 网格切换为 2 列，趋势图/排行网格纵向堆叠，图表内边距适配窄屏，最近请求表格渲染为卡片列表。
  - 历史对话页面在移动端从表格转换为卡片列表，包含紧凑的元信息行和内联操作按钮。
  - 输入框区域移动端适配：控件自然换行不使用滚动容器（避免 select 下拉被裁切），textarea 使用 16px 字号防止 iOS 自动缩放，runtime/skill 弹出面板使用 `position: fixed` 底部弹层模式防止溢出屏幕。
  - 更新 AGENTS.md，新增 WebUI 相关约定文档，说明 Svelte 原生移动端适配方案。

## v1.1.72

### ✨ 新功能

- **扩展项目技能目录**
  - 项目本地技能现在支持从 `.agents/skills/<name>/SKILL.md` 加载，并继续兼容已有的 `.mothx/skills`、`.skills` 和 `skills` 目录。

- **Web UI 聊天与技能控制**
  - 聊天界面新增按会话启用技能的选择器；选中的技能会随 completion 请求发送，并立即刷新会话上下文。
  - 新增服务端会话运行取消功能，Web UI 的停止操作在重连或刷新页面后仍可生效。
  - 流式请求失败时现在会发送结构化 SSE 错误事件，并在聊天记录中显示失败状态和原因。
  - Markdown 消息、技能引用和编辑预览新增可折叠的语法高亮代码块及复制按钮。

- **SkillHub 安装目标选择**
  - Web UI 现在支持在安装单个技能或技能集前，明确选择项目技能目录或全局技能目录。
  - 新增 SkillHub API，用于列出可安装目标并替换会话的启用技能集合。

### 🔧 改进

- **运行时 Sandbox 配置**
  - 保存 Serve 配置后会立即刷新 API 服务和所有存活会话的 sandbox manager 与工具注册表，无需重启服务。
  - API 会话现在按各自工作目录隔离 sandbox manager，确保已允许的非默认工作目录及其子 Agent 使用正确的策略。

### 🐛 修复

- **Sandbox Git 与设备兼容性**
  - 启用 Git 保护时，sandbox 内的 Git 元数据保持可见，既保留正常 Git 操作，也继续支持一次性 Git 访问处理。
  - 不再将主机 `/dev` 路径重新绑定到 Bubblewrap，避免 Git 等工具拿到不可用的只读设备文件。
  - 修正 Linux `/home` 拒绝规则的规范化逻辑，避免默认 sandbox 策略错误拒绝位于 `/home` 下的项目。

## v1.1.71

### ✨ 新功能

- **扩充 Provider 模型列表**
  - 同步 `docs/provider-model-list.md` 与 `internal/config/settings.go`，反映最新模型可用性。
  - 新增多个 provider 的大量模型支持，包括：
    - **OpenAI**：新增 `gpt-4o-2024-05-13` 变体。
    - **Google Gemini**：更新模型列表与数量。
    - **Gitee / Moark**：新增独立章节并扩充模型列表，包含 `glm-5` 系列、`qwen3.x` 系列与 `kimi-k2.x` 系列。
    - **阿里百炼**：在 Token Plan 中新增 `qwen3.8-max-preview`、`qwen3.7-plus` 与 `glm-5.2`。
    - **腾讯混元**：新增 `hy3` 与 `hy3-preview` 模型。
    - **百度千帆**：新增 `Token Plan` 子章节并扩充模型支持（`deepseek-v4`、`glm-5.2`、`kimi-k2.6`、`ernie-5.1`）。
    - **Kimi Coding**：显式新增 `ThinkingFormat: kimi` 支持。
  - 更新快速参考表，反映准确的模型数量与新增的 `kimi` 思考格式。

### 🐛 修复

- **显式零值 maxTokens 支持**
  - 修复了模型配置中 `maxTokens: 0` 与未设置值无法区分的问题，此前用户无法通过设为零来禁用输出 token 限制。
  - 为 `ModelConfig` 新增 `fieldSet` 追踪机制，确保显式设置的零值在 JSON 序列化/反序列化过程中被保留，并正确传递给 provider。
  - Anthropic provider 的 `max_tokens` 字段改为 `*int` + `omitempty`。由于 Anthropic Messages API 强制要求 `max_tokens` 且会拒绝超过模型输出上限的值，显式零值会回退到默认值 16384，而不是省略该字段；OpenAI/Google 风格端点则会省略字段并遵循禁用限制的语义。
  - 更新 `ResolveMaxTokens` 和 serve API handler，识别显式零值并跳过 fallback 默认值；客户端传入的负数 `max_tokens` 会先归一化为零。
  - TUI 模型编辑器现在能在编辑状态往返中正确保留显式零值 maxTokens。

- **Web UI 会话历史与失败原因展示**
  - 修复从默认会话发起新 Web UI 聊天时，新建 session 不会立即出现在侧边栏/历史列表中的问题。
  - 新增 Web UI 新会话启动阶段的乐观会话列表更新，并在后续自动与服务端持久化会话列表对齐。
  - Web UI 任务失败时现在会直接在聊天记录中显示失败原因，包括 completion 请求失败、会话流错误以及失败的运行事件。
  - 为失败的 assistant 消息新增错误样式，便于识别已停止或失败的任务。

## v1.1.69

### ✨ 新功能

- **Web UI 会话运行时控制与审批**
  - 新增按会话控制运行模式，可在不重启 Serve 的情况下切换 `plan`、`agent` 和 `yolo` 模式。
  - 新增浏览器、Web 搜索、delegate、多 Agent、workflow 和 A2A master 工具的实时能力状态，显示可用性及禁用原因。
  - 新增 Web UI 审批中心，支持处理 bash、文件写入/编辑、删除和 Git 访问请求，并提供一次性批准/拒绝以及持久化命令/路径放行规则。
  - 新增审批和工具执行会话流事件、运行时快照、运行事件审计记录，以及重连/会话恢复支持。

### 🔧 改进

- **Kimi K3 支持**
  - 在内置 Kimi 和 Kimi Coding provider 模型列表中加入 Kimi K3，支持 1M 上下文。
  - 新增 Kimi 推理等级映射，支持 `low`、`high` 和 `max` reasoning effort 值。

- **Web UI 与 Stats 品牌资源**
  - 为 Web UI、Stats 仪表盘和文档资源新增 MothX small favicon。
  - 从持久化会话运行事件恢复 Web UI 审批审计历史。

## v1.1.68

### 🐛 修复

- **Sandbox 隔离与策略一致性**
  - 将配置的 sandbox 策略应用到 Linux Bubblewrap，包括自定义二进制路径、网络访问、额外读写路径、拒绝路径、环境变量透传及临时文件系统大小。
  - OpenAI 兼容 API 改为按会话工作目录创建 sandbox manager，确保允许的非默认工作目录能够正确挂载，子 Agent 也会继承相同限制。
  - 修复 Channels 中已启用 sandbox 时子 Agent 未复用会话 sandbox manager、可能绕过隔离的问题。
  - 阻止通过额外 sandbox 路径选项重新绑定已拒绝的路径，并改进 sandbox 可用性错误信息。

### ✨ 新功能

- **SkillHub / ClawHub 技能市场集成**
  - 新增内置技能市场，支持在 TUI `/skillhub` 和 `mothx serve` Web UI 中浏览、搜索、查看详情、查看文件与安全评估、安装、更新、卸载及激活 SkillHub.cn / ClawHub.ai 技能。
  - 新增技能市场缓存与 Registry 工厂，可扩展额外市场；serve 模式提供市场、搜索、详情、安装、技能集和会话激活等 API。
  - 安装器校验压缩包大小、路径穿越、绝对路径、Windows 驱动器路径和符号链接，并保护手写技能目录不被覆盖。

### 🔧 改进

- **Sandbox 策略与 Git 保护**
  - 增加 sandbox 策略规范化、路径冲突校验、临时文件系统大小解析以及 Bubblewrap 能力探测；严格 sandbox 无法执行时会明确报告原因，不再静默降级。
  - sandbox 配置现在统一应用于 CLI、ACP、A2A、Channels、serve API 和子 Agent；serve API 默认不启用 sandbox，启用后按会话工作目录隔离。
  - 启用 Git 保护时默认拒绝访问 `.git` 元数据；需要 Git 操作时通过一次性审批临时放行，避免普通命令修改仓库内部状态。
  - 简化 sandbox 网络配置和 TUI 设置项，并修正 Linux 项目目录及 `/proc` 挂载规则。

### 🐛 修复

- **SkillHub 会话与渠道支持**
  - 修复 serve Web UI / Channels 中技能安装和激活的工作目录、会话状态及子 Agent 复用问题，确保当前会话能够及时加载已激活技能。

## v1.1.67

### ✨ 新功能

- **统一在线安装入口**
  - Unix 类系统在线安装统一使用 `https://mothx.net/install.sh`，Windows 使用 `https://mothx.net/install.bat`。
  - 脚本会复用已有 Node.js；缺少 Node.js 时先安装 Node.js LTS，再执行 `npm install -g mothx-installer` 安装最新版。

### 🐛 修复

- **损坏配置自动恢复**
  - 全局或项目级 `settings.json` 解析失败时，只要损坏文件能够成功备份，就不再阻止 MothX 启动。
  - 自动将损坏文件重命名为带时间戳的备份，例如 `settings.json.bak_20260715-143000`；文件名冲突时会追加数字序号。
  - Warning 会显示适配当前操作系统格式的真实绝对备份路径。全局配置损坏时回退到默认设置，项目配置损坏时忽略该配置并保留有效的全局设置。

- **TUI 托管 Agent 状态**
  - 修复 TUI 中托管主 Agent 的状态同步：multi-agent、delegate 和 workflow 模式下，回合开始会标记为 `running`，结束时会标记为 `done` 或 `error`。
  - workflow 模式失败时现在会把托管 Agent 状态更新为 `error`，避免标签页/状态 UI 一直停留在 `running`。

- **Delegate 子 Agent 完成等待**
  - 新增回归测试，确保 delegate 子 Agent 工具会阻塞等待子 Agent 完成，并返回子 Agent 的最终结果，而不是提前返回。

## v1.1.66

### ✨ 新功能

- **Fuzz 测试目标与 Make 目标**
  - 为 ESM 报告解析（`internal/esm/report_fuzz_test.go`）、MCP JSON-RPC 消息处理（`internal/mcp/mcp_fuzz_test.go`）以及工具类截断函数（`internal/util/truncate_fuzz_test.go`）新增 fuzz 测试。
  - 新增 `make fuzz` 目标，按可配置时长（`FUZZTIME`，默认 `10s`）依次运行所有已注册的 fuzz 目标，适配 Go fuzzing 每次只能跑一个包的限制。

### 🔧 改进

- **按模型配置输出 Token 上限**
  - 从 `settings.json` 中移除全局 `maxOutputTokens` 设置。输出上限现在完全由当前模型的 `maxTokens` 决定，避免因一个全局值在不同 provider 上造成截断或超长输出。
  - 简化 `agent.ResolveMaxTokens`，仅接收 model 参数；去掉 `MaxTokensSet` 门限，内建模型默认值自动生效，无需用户额外配置。
  - 更新 CLI/print、ACP 服务、TUI（`/model` 切换、`ensureAgent`、`?`/BTW 帮助）、OpenAI 兼容 API（`/compact` 与 chat completions）、AgentFactory 以及 ESM 子代理路径以使用新签名。
  - 从 TUI `/settings` 的 Behavior 面板移除 Max Output Tokens 字段；`SaveGlobalSettingsPatch` 会在重写稀疏配置时自动清理遗留的 `maxOutputTokens` 键。
  - 同步更新 `docs/en/configuration.md`、`docs/en/faq.md`、`README_zh.md`，移除该已废弃设置；FAQ 改为指引用户在对应模型上配置 `maxTokens`。

- **火山方舟 Plan 默认 Max Tokens 调整**
  - 将 `volcengine-agentplan` 与 `volcengine-codingplan` 下所有模型（Ark Code、Doubao Seed 2.0 系列、GLM-5.2、Kimi K2.x、DeepSeek V4 Pro/Flash、MiniMax M3/M2.7）的默认 `MaxTokens` 下调至 100K，对齐当前上游限制并统一 CodingPlan 的模型说明。
  - 修正 CodingPlan 文档备注（排除的是 MiniMax M2.7 而非 M3），新增 `TestVolcenginePlanModelsUseSharedMaxTokens` 回归测试。

- **TUI Debug 输出清理**
  - 启用 `--debug` 时，交互式 TUI 不再把流式 JSON 调试行混入 Bubble Tea 视图：调试信息仍然写入 `debug.log`，pprof 服务也照常启动，但通过新增的 `VIBECODING_DEBUG_LOG_ONLY` 环境变量抑制 stderr 输出。
  - CLI `--print` 模式（及其他非 TUI 入口）继续在 stderr 输出 `[DEBUG]` 行和 pprof 状态，启动时的 “Debug logging enabled” 横幅也仅限 print 模式。
  - `DebugCompleteResponse` 在 `json.Marshal` 失败时（例如工具调用在流式过程中累积了非法的 `json.RawMessage` 参数）会回退到结构化字符串 dump，确保畸形负载不会从 `debug.log` 中消失。
  - `debugpprof.Start` 支持传入日志写入 writer；新增 marshal 失败调试路径的测试覆盖。

- **测试套件维护**
  - 将 stats 面板的迁移期望值更新为 15（ESM 恢复列之后）。
  - 重写 TUI auth-dialog、settings-sparse 以及 zero-override 测试，改用 `maxContextTokens` 替代已移除的 `maxOutputTokens` 字段。

## v1.1.65

### 🔧 改进

- **GitHub Release 自动化**
  - 新增 `.github/workflows/release.yml`，在推送 Git tag 时自动构建并发布发布产物。
  - 工作流会先构建 Web UI（Node.js 22）和 Go 二进制文件（通过 `make dist`），然后创建 GitHub Release，并附带上 tar.gz 压缩包、`.deb` 安装包、zip 压缩包以及 SHA-256 校验和文件。
  - 包含 `-` 的预发布 tag（例如 `v1.1.65-pre`）会在 GitHub 上自动标记为 prerelease；release notes 由合并的 PR 自动生成。
- **GitHub npm 包发布工作流**
  - 新增 `.github/workflows/github-npm-publish.yml`，在每次 tag 推送时构建并发布 npm 安装包（各平台二进制包装器 + `@scope/mothx` 元包）到 GitHub Packages，并提供 `workflow_dispatch` 输入用于手动覆盖版本号。
  - 加入幂等的 `publish_if_needed` 检查，对已发布版本重复运行工作流会跳过而不是报错失败。

### 🐛 修复

- **CI npm 包构建路径**
  - 修复 GitHub npm 发布工作流在打包各平台二进制 tarball 时 `package.json` 路径解析错误的问题，避免因工作目录不正确导致发布失败。

## v1.1.63

### ✨ 新功能

- **ESM 自动恢复中断角色**
  - 新增 `RecoveryObserver` 只读子代理，在 ESM 角色（worker、critic 或 audit）因超时或传输故障中断后检查仓库状态。
  - 新增 `RecoveryObserverTaskPrompt`、`RecoveryReport` 和 `ParseRecoveryReport`，用于结构化的恢复决策（`resume` / `blocked`）。
  - TUI `recoverInterruptedESMRole` 将有限的可恢复角色失败转化为干净的 supervisor 完成，使下次 ESM 续跑可以启动新 worker。
  - 超时触发的恢复会启动 RecoveryObserver（5 分钟超时）来验证仓库状态并列出具体剩余任务。
  - 传输故障（provider 内建重试后的错误）自动恢复而无需启动 observer；新 worker 从当前状态重试。
  - DB 迁移 015 为 `session_esm_objectives` 表新增 `recovery_count` 和 `recovery_reason` 列。
  - `RecoveryLimit = 2` 允许的连续自动恢复次数；超过后暂停续跑，需 `/esm resume` 恢复。
  - 恢复状态显示在 TUI 底部栏（`recover N/2`）并包含在 steering/worker prompt 中。
  - Worker 进度成功续跑时重置恢复计数器。
  - Recovery observer 使用和 critic/audit 子代理相同的只读工具限制。

### 🔧 改进

- **TUI ESM 面板与工具弹窗增强**
  - 在 agent activity 中追踪 `FullThink`、`FullText`、`FullResult`、`LastToolName`、`LastToolArgs`，便于在 ESM 面板中完整查看子代理活动。
  - ESM 面板新增 `Now / Progress / Next` 状态，展示流水线阶段计数和剩余任务。
  - 工具弹窗直接渲染主代理的原始 assistant/thinking 内容；活动时间线条目不截断保留。
  - 工具参数键按字母序排序，确保显示结果稳定。

### 🐛 修复

- **OpenAI 兼容 Provider 工具参数解析**
  - 修复部分 OpenAI 兼容 provider（如火山引擎 Ark）以原始 JSON 对象而非 OpenAI 约定的转义字符串流式返回工具参数时，参数缓冲不是合法 JSON 导致工具执行失败的问题。
  - 引入 `openAIToolArguments`，通过自定义 `UnmarshalJSON` 同时接受字符串编码和原始对象两种形式，统一归一为原始 JSON。
  - 直接将原始参数字节流写入工具调用缓冲；在出站消息中回 Marshal 为 OpenAI 字符串形式，保持会话历史的 wire 兼容。
  - 新增覆盖字符串、对象、null 以及流式工具调用往返场景的单元测试。
  - 将火山引擎 Ark 注册为已知 provider 默认项，并加入 provider/model 文档列表。

## v1.1.62

### ✨ 新功能

- **ESM（Supervisor Mode）**
  - 新增 `internal/esm` 包，提供 Event State Memory 用于长期目标的持久化状态管理。
  - 新增 `/esm` 命令，支持 `edit`、`pause`、`resume`、`clear`、`budget` 子命令。
  - ESM 目标激活时注册 `get_esm` 和 `update_esm` 工具。
  - 通过 `AgentLoopConfig.GetSteeringMessages` 注入 ESM 引导消息。
  - TUI 底部栏显示 ESM 状态。
  - SQLite 持久化存储，新增 `session_esm_objectives` 表（迁移 010）。

- **ESM 完成审查工作流**
  - 新增 worker → critic → audit 审查流水线，用于验证完成候选。
  - 新增 `StatusCompleteCandidate`，支持结构化的 `WorkerReport`/`AuditReport` 解析与校验。
  - Objective schema 新增 `completion_review`、`completion_run_id`、`completion_reason`、`blocked_run_id` 字段（迁移 011/012）。
  - TUI ESM 编排完整审查流水线，仅审计通过才标记目标完成。
  - 限制 critic/audit 子代理仅使用只读工具，并要求报告中包含具体的阻塞项。
  - 抑制父 TUI 流中冗余的角色代理生命周期事件，输出更清爽。
  - AgentFactory 追踪 `providerName`/`Vendor`，确保子 Agent 运行时同步。
  - 新增 `withRuntimeConfig` 用于灵活的工厂克隆。
  - Worker 报告同时兼容 `remaining_work` 与 `missing_work`；存在任何遗留任务或 blocker 时，会在进入 Critic 前拒绝完成候选。
  - 持久化当前 ESM 阶段、最新 Worker 进度、结构化遗留任务和连续完成驳回状态。
  - 新增连续 3 次驳回熔断，自动暂停续跑，用户执行 `/esm resume` 后可恢复。
  - 新增 `Ctrl+E` 打开的实时可滚动 ESM 进度面板，展示流水线阶段、遗留任务、阻塞点、审查详情、用量和当前子 Agent 活动。

- **上下文压缩改进**
  - `/compact` 现在在 TUI、Channels 和 OpenAI API 运行时中立即执行（此前为延迟执行）。
  - 新增 `CompactForced`，支持用户显式请求的压缩，当近期保留窗口外无旧历史时允许仅生成摘要检查点。
  - 自动压缩触发点移至构建下一个请求之前，确保纯文本轮次不会错过触发点。
  - 自动压缩阈值改为基于百分比（上下文窗口的 80%），通过 `ShouldCompactPercent` 控制。
  - 修复会话回放，正确处理 `FirstKeptEntry` 为空的纯摘要压缩条目。

- **Docker 支持**
  - 新增 `Dockerfile`（默认 Ubuntu，支持 Debian/Fedora/Alpine 变体），多阶段构建。
  - 新增 `.github/workflows/ghcr-publish.yml`，支持 CI/CD 发布到 GHCR。
  - 新增 `.dockerignore`，确保干净构建。
  - README 和入门指南新增 Docker 安装文档（中英文）。

- **子代理会话隔离存储**
  - 新增 `sub_session` 和 `sub_entries` 专用表，用于子代理、cron、webhook 和 ESM worker 会话（迁移 013）。
  - `AgentOptions` 新增 `IsSubAgent` 标志；factory 自动将子代理路由到隔离存储，避免污染主会话列表。
  - Cron 调度器、webhook 分发器和 ESM worker 流水线均启用子会话存储。

### 🔧 改进

- **TUI 粘贴处理优化**
  - 默认禁用括号粘贴，防止终端丢弃结束标记时 TUI 假死。
  - 改进分割粘贴的 Enter 延迟：仅在最近有文本输入时（空闲延迟窗口内）才排队 Enter，而非缓冲区非空时始终排队。
  - 新增 macOS 专属 `console_darwin.go`，在括号粘贴结束标记不可靠的终端中保持 `WithoutBracketedPaste`。
  - 从通用 Unix（`console_unix.go`）移除 `WithoutBracketedPaste`，输入队列现在无需禁用括号粘贴即可处理分割粘贴。
  - 新增分割粘贴合并和延迟 Enter 提交的测试。

- **Web UI 侧边栏修复**
  - 修复侧边栏：历史列表自动隐藏滚动条，flex-shrink 修复提升布局稳定性。

- **AgentFactory 增强**
  - AgentFactory 现在追踪 `providerName` 和 `Vendor`，确保子 Agent 运行时同步。
  - 修复 `Vendor` 为空时使用量统计中 provider 名称提取的问题。

- **Serve API 安全加固**
  - 默认监听地址改为回环地址（`127.0.0.1:8080`），默认模式改为 `agent`，默认启用沙箱。
  - 公网（非回环）监听现在需要 Bearer token 认证，除非传入 `--unsafe`。
  - 新增符号链接安全的 `IsWithinPath` 辅助函数；工作目录解析和 `allowedWorkDirs` 检查拒绝符号链接逃逸。
  - 持久化的会话工作目录在加载时重新校验，防止过期路径逃逸。
  - 请求处理期间固定会话，防止空闲淘汰竞争；为 `Touch`/使用计数器添加锁，修复并发 list/evict 数据竞争。

- **沙箱清理**
  - 新增 `CommandCleanupProvider` 接口；macOS Seatbelt 沙箱现在在每条命令退出后清理临时配置文件。
  - Bash 工具在同步和异步命令路径上都会调用沙箱清理。

- **Cron 调度器可靠性**
  - SQLite cron 存储新增原子 `ClaimDue`，防止多调度器实例重复执行同一任务。
  - 内存中跟踪运行中的 claim，避免同一任务重叠触发。

- **A2A 任务取消**
  - 注册每次运行的 cancel，使 `tasks/cancel` 能传播到执行器 context。
  - 新增 `TaskStore.Finish`/`Cancel` 辅助函数，并补充终态测试。

- **统计面板热力图**
  - 将 30 天柱状图替换为 7 天 / 2 小时分桶的火焰式热力图，更直观展示使用强度。

### 📚 文档

- 移除过时的 `docs/proposal/codex-goal-mode.md`。
- 新增 `docs/proposal/enable-supervisor-mode.md`。
- 更新配置文档，反映 `/compact` 立即执行和纯摘要检查点行为。

## v1.1.61

### ✨ 新功能

- **按会话工具能力**
  - `/v1/chat/completions` 新增 `x_tools` 扩展，支持按会话启用 webSearch、browser、a2aMaster、delegate 和 multiAgent。
  - 新增 `GET /api/capabilities` 和 `GET/PATCH /api/sessions/{id}/capabilities` API，用于查询和更新会话工具开关。
  - 新增 `session_capabilities` 持久化表（迁移 007），存储在 `sessions.db` 中。
  - 新增 CLI 标志 `--web-search`、`--browser`、`--enable-a2a-master`。
  - `serve.json` 配置新增 `webSearch`、`browser`、`a2aMaster` 字段。
  - Web UI 作曲家栏新增会话工具开关，通过 PATCH 更新能力 API。
  - 通过 `settingsForSession` 为会话注入 `webSearch` 设置。
  - 新增 `x_session_id` + `x_working_dir` 工作目录冲突检测（HTTP 409）。
  - 新增 `/api/sessions?scope=all|active` 和 `/api/sessions/active` 端点。
  - `/mode` 和 `/delegate` 命令现在按会话持久化能力变更。

- **会话流式传输与统计面板**
  - 新增基于 SSE 的会话流式传输，支持实时聊天更新（`session_stream.go`）。
  - 新增基于游标的消息/事件有序回放。
  - 新增 `/api/stats/` 端点（摘要、时间序列、按厂商/模型、最近请求）。
  - 跟踪会话运行状态，向流发布运行/能力事件。
  - 使用统计新增缓存读取/写入 token 计数。
  - Web UI：Chat 视图 SSE 流式传输、Stats 面板、Channels/Logs 设置。
  - Serve 配置中 `WorkingDir` 重命名为 `DefaultWorkDir`。
  - 新增旧版配置目录规范化（会话/skills 目录）。

- **运行与能力事件追踪**
  - 新增 `session_run_events` 和 `session_capability_events` 表（迁移 008）。
  - 记录每次聊天完成的运行生命周期事件（started/finished/failed/canceled）。
  - 记录 `/mode`、`/delegate`、`x_tools` 和 PATCH API 的能力变更事件。
  - 新增端点：`GET /api/sessions/{id}/run-events`、`GET /api/sessions/{id}/capability-events`。
  - Web UI 显示最近的运行和能力事件。
  - 新增 `make serve` Makefile 目标。

- **聊天 Transcript SSE 事件**
  - `ChatCompletionRequest` 新增 `x_transcript` 字段，启用 transcript 模式流式传输。
  - 启用后，流式处理器发送 `event: transcript` 帧（`assistant_delta` 和 `message` 类型），替代旧的 `tool_status` 事件。
  - Web UI 发送 `x_transcript:true`，通过共享的 `upsertTranscriptMessage` 路径路由 transcript 事件。
  - 重构流式处理器以根据 transcript 标志分支，新增构建 transcript toolCall/toolResult 条目的辅助函数。

- **Web UI 资源嵌入二进制**
  - Web UI 资源现在通过 `go:embed` 嵌入二进制文件，不再需要磁盘上的 dist 文件。
  - 新增 `ui` 包，提供 `DistFS()` 和 `fs.FS` 抽象，支持嵌入和覆盖路径。
  - `--web-ui-dir` 标志仍可用于覆盖嵌入资源。

- **--port 支持外部绑定地址**
  - `--port` 现在接受完整地址（如 `0.0.0.0:8080`）。
  - 移除了将 `0.0.0.0` 重写为 `127.0.0.1` 的 `displayListenAddr` 逻辑。
  - 新增 `mothx serve --unsafe`，用于本次进程关闭认证，并把 loopback/default 监听地址暴露到所有网卡。

- **Web UI 键盘快捷键与会话分页**
  - 侧边栏：Cmd/Ctrl+K 聚焦搜索，Shift+Cmd/Ctrl+K 新建聊天。
  - 平台感知的快捷键标签（macOS 与其他），Escape 清除搜索。
  - Sessions 视图：分页列表（每页 25 条），带页面导航控件。

- **微信二维码登录 API 与通道设置 UI**
  - 新增微信二维码登录 API 端点（登录状态、二维码代理、base64 模式）。
  - 新增 `wechatLoginSession` 管理二维码扫描流程状态。
  - 重写 Channels.svelte，实现完整的微信二维码登录流程（轮询、显示、错误处理）。
  - 新增飞书配置表单（appId/appSecret/workspace/allowedUsers）和 WebSocket 通道开关。
  - 新增 `ProviderSettings.svelte` 包装器和通道设置的完整 i18n 字符串。
  - 启动平台前增加 dispatcher nil 检查。

- **子 Agent 分离与规则守卫修复**
  - `AgentManager` 新增 `DetachChild()`，从父级活动列表移除子级但保留子 Agent 供后续查看。
  - `AgentManager` 新增 `HasRunning()`，检查是否有 Agent 正在执行。
  - `DelegateSubAgentTool` 改用 `DetachChild` 替代 `Destroy`，使已完成的委派子 Agent 仍可通过句柄查看。
  - 委派结果现在返回句柄，用于跟踪委派子 Agent。
  - 修复 `/rule` 命令守卫，使用 `HasRunning()` 替代 `Count() > 0`，仅保留已完成的子 Agent 时允许规则变更。

- **Cron 存储迁移到 SQLite**
  - 用 `SQLiteCronStore`（sessions.db）替换 `FileCronStore`（cron.json），实现可靠的事务性 Cron 任务持久化。
  - 新增 `SessionScopedStore`，将 Cron 任务绑定到会话，实现按会话隔离和自动继承 workDir。
  - 新增 `--cron` CLI 标志，作为独立选项（与 `--multi-agent` 分离）。
  - Cron 现在在 Serve 模式下默认启用，无需 multi-agent。
  - 调度器在 `SessionID` 设置时将定时本地运行附加到已有会话。
  - sessions.go 新增 `cron_jobs` 表迁移。
  - Cron 工具支持按名称查找任务（含歧义检测）进行启用、禁用、删除和运行。
  - Dispatcher 为仅 Cron 的会话延迟初始化 `AgentManager`。

- **Serve 设置热重载与工作流开关**
  - 新增 `Server.ApplySettings()`，保存设置后热重载 provider/model。
  - Serve 新增 `workflows` 会话工具选项和功能标志。
  - 默认工作目录不存在时，新增 `nearestExistingBrowseDir` 回退。
  - 截断逻辑重构为 `util.TruncateWithSuffix`（UTF-8 安全）。

- **系统提示重命名为 MothX**
  - 系统提示中的身份标识从 VibeCoding 更改为 MothX。

### 🔧 改进

- **Web UI 设置扩展**
  - 新增 `ListEditor` 可复用组件，用于编辑设置中的字符串列表。
  - `AppSettings` 扩展为完整的表单编辑器，覆盖 defaults、web search、context files、compaction、sandbox、retry、approval 和 provider 配置。
  - `ServeConfig` 扩展为完整的表单编辑器，覆盖 features、API、cron、memory、security、agent、hooks、channels 和 lobster mode。
  - Web UI：Sessions 表格固定列和省略布局。
  - Web UI：skill_ref 和 workflow_lint 工具调用/结果显示。
  - Web UI：微信二维码简化为新标签页打开，不再内嵌。
  - Web UI：会话切换和设置保存时重置 `resetSelectedModelToDefault`。
  - Web UI：工作目录设置保存后刷新，更清晰的限制逻辑。
  - i18n：新增 workflow 和 skill_ref 工具的中英文字符串。

- **Web UI 国际化与主题支持**
  - 新增完整的 Web UI 国际化（i18n）系统，支持中英文切换。
  - 新增偏好设置面板（`PreferenceControls`），可调整语言和主题。
  - 全面替换所有视图和组件中的硬编码字符串为翻译键。
  - 新增 CSS 变量驱动的主题系统，支持 Dark/Light 主题切换。

- **Web UI 工具调用与计划卡片渲染**
  - Web UI 聊天界面现在可以渲染工具调用、工具结果和计划（plan）卡片。
  - 工具调用以运行中/已完成状态标签展示，工具结果支持折叠/展开（摘要显示首行，点击按需加载完整输出）。
  - 计划工具调用渲染为可实时更新的待办清单。
  - 后端新增 `/api/sessions/:id/tool-results/:callId` 端点，支持按需加载完整工具输出。
  - `ListActiveSessions` 现在同时返回历史会话，Sessions 页面可展示所有持久化对话。

- **Serve 模式更丰富的工具状态流**
  - SSE 流式事件现在携带更丰富的工具状态信息，前端可实时展示工具执行进度。
  - 工具状态事件包含工具名称、参数和执行结果。

- **调试模式 pprof 服务器**
  - 新增 `--debug` 标志，在所有入口（CLI、TUI、Serve、ACP、A2A）上启动本地 pprof 性能分析服务器。

- **Speedtest 命令**
  - 新增 `vibecoding speedtest` CLI 子命令，用于测试模型响应速度。

- **新增阶跃星辰厂商支持**
  - 新增 `stepfun` 厂商，Base URL `https://api.stepfun.com/step_plan/v1`，OpenAI 兼容协议。
  - 新增 `step-3.7-flash` 模型，256K 上下文，支持多模态（text + image）输入。

- **多模态图片输入**
  - Serve 模式现在支持多模态（图片）输入，可通过 API 上传图片进行对话。
  - 改进了会话持久化，确保多模态消息正确存储。

- **Serve init-config 子命令**
  - 新增 `mothx serve init-config` 子命令，支持初始化全局和项目级 `serve.json` 配置。

- **TUI 输入队列按需启动**
  - 输入队列定时器改为按需启动，空闲时自动停止，减少不必要的 CPU 占用。

- **TUI Backspace/Delete 删除认证模型**
  - 认证对话框模型列表中新增 Backspace/Delete 快捷键，可删除选中的模型条目。
  - `+ Add Model` 和 `Done` 等操作行不会被误删。

- **粘贴合并可配置化**
  - 分割粘贴事件合并（split-paste coalescing）现在可通过测试参数配置，便于单元测试验证。

### 🔒 安全

- **Browse API 限制**
  - Browse API 现在限制在 `allowedWorkDirs` 白名单目录内，拒绝越界访问。
  - 无 token 时拒绝认证请求，避免未授权访问。

- **代码扫描修复**
  - 修复了潜在的不安全引号问题（Code Scanning Alert #3）。

### 🔄 重构

- **Gateway 与 Hermes 合并为统一 Serve 模式**
  - 移除 `internal/gateway` 和 `internal/hermes` 包，合并到统一的 `internal/serve/` 架构中。
  - CLI 入口点移除 `gateway`/`hermes` 子命令。
  - 新增 `internal/serve/openaiapi`（OpenAI 兼容 API 运行时）、`internal/serve/channels`（消息通道调度）、`internal/serve/ws`（WebSocket 通道运行时）。
  - 移除 Hermes 内置终端 WebSocket 客户端。

- **WebUI 组件拆分**
  - 将单体 `App.svelte` 拆分为独立的组件（components）、视图（views）和工具库（lib），提升可维护性。

### 📦 依赖

- 升级 `golang.org/x/image` 从 v0.36.0 到 v0.41.0。

## v1.1.60

### ✨ 新功能

- **统一 Serve 模式与 Web UI**
  - 新增 `mothx serve` CLI 命令，启动统一服务器，同时提供 OpenAI 兼容 API、Web UI 管理面板和消息通道（微信/飞书）。
  - 新增 `internal/serve/` 包，统一管理 Serve、Channels 通道和 Web UI 的配置与运行时。
  - 配置文件 `serve.json`（全局 `~/.mothx/serve.json`，项目 `.mothx/serve.json`），支持 Serve、通道、Web UI、Cron、Memory、Security、Hooks 和 Agent 配置。
  - 内置 Svelte Web UI 面板，采用 Dark 主题，提供健康检查、通道状态、配置编辑、设置编辑和聊天界面（支持 SSE 流式输出）。
  - Web UI 新增完整管理 API：`/api/status`、`/api/sessions`、`/api/cron`、`/api/memory` 和 `/ws/logs` 实时日志流。
  - WebSocket 网关挂载到 `/ws`，复用 Channels 事件协议实现实时通信。
  - Cron API 支持 CRUD 操作并与调度器联动。
  - Serve SessionPool 新增 List/Delete 管理接口。
  - 新增 `--web-ui-dir` CLI 标志，可覆盖 Web UI 静态资源目录。
  - 新增 Lobster 模式（`--lobster`），自动启用 yolo 模式、禁用沙箱、开启子 Agent。
  - Serve 新增 `ExtraRoutes` 钩子，支持 Serve 模式注入自定义 API 路由（`/api/serve/config`、`/api/settings`、`/api/channels`）。

- **新增厂商支持**
  - 新增华为云厂商（`huawei`、`huawei-plan`），共 13 个模型，包含标准版和 Plan 推理模式。
  - 新增摩尔线程厂商（`mthreads-plan`），提供 GLM-4.7 模型（1M 上下文）。
  - 新增天翼云厂商（`ctyun-plan`），3 个模型含 GLM-5-Turbo。
  - 新增京东智联云厂商（`jd-plan`），10 个模型含 JoyAI-LLM-Flash。
  - Gitee/Moark 新增 Kimi-K2.5 和 MiMo-V2.5-Pro；修复 JD Plan 配置，补充缺失模型。

### 🐛 Bug 修复

- **TUI 分割粘贴事件合并**
  - 部分终端会将粘贴文本拆分为多个独立按键事件。新增空闲检测，在输入队列刷新前等待静默期。
  - 当流中出现 Enter 且后跟更多文本时，分割的粘贴事件现在会被合并为单次粘贴。
  - 提取 `handleInputSubmit()` 辅助函数，使 Enter 键处理更清晰。

- **旧版 `VIBECODING_DIR` 环境变量处理**
  - `ConfigDir()` 当 `VIBECODING_DIR` 设为旧版默认值 `~/.vibecoding` 时，现在会回退到默认的 `.mothx/` 路径，避免意外覆盖新配置目录。
  - `ConfigDirOverridden()` 当 `VIBECODING_DIR` 等于旧版默认路径时不再报告为自定义覆盖。
  - stats CLI 现在从 `config.LoadSettings()` 读取 `sessionDir`，而非直接调用 `platform.SessionDir()`，确保尊重配置中的会话目录。

### 🧪 测试

- 新增 `TestConfigDirIgnoresLegacyDefaultEnvDir` 和 `TestConfigDirHonorsCustomLegacyEnvDir`，验证 `ConfigDir` 在 `VIBECODING_DIR` 为旧版默认值或自定义路径时的正确行为。
- 新增 `TestLoadSettingsWithLegacyDefaultEnvCreatesMothXConfig`，验证当 `VIBECODING_DIR` 指向旧版默认值时，设置迁移会创建 `.mothx/` 配置。
- 新增 `TestOpenStatsDBUsesConfiguredSessionDir`，验证 stats 命令从设置中解析会话数据库路径。

## v1.1.59

### ✨ 新功能

- **系统提示新增工具选择规则**
  - 在 agent 系统提示中新增"工具选择规则"章节，指导模型优先使用专用工具（`read`、`ls`、`grep`、`find`）进行文件检查与发现，而非 `bash`。
  - 明确不鼓励通过 `bash` 运行 `cat`、`sed`、`awk`、`grep`、`find`、`ls`、`pwd` 等命令（当存在等效专用工具时）。

- **目录迁移到 `.mothx/`**
  - 安装脚本（`install.sh`、`install.ps1`）默认目录改为 `~/.mothx/`（原为 `~/.vibecoding/`）。
  - 新增 `MOTHX_INSTALL_DIR` 环境变量，`VIBECODING_INSTALL_DIR` 作为旧版兼容保留。
  - 卸载时同时检查旧目录（`~/.vibecoding/`、`./.vibe`）与新目录（`~/.mothx/`、`./.mothx`），确保向后兼容。
  - npm postinstall 脚本与 README 更新为引用 `~/.mothx/settings.json`。

### 🔧 改进

- **Bash 子进程非交互式与进程组终止**
  - bash 工具的子进程现在以非交互模式运行：stdin 设为空（`read` 看到 EOF 而非阻塞），并注入非交互环境变量默认值（`GIT_TERMINAL_PROMPT=0`、`GIT_ASKPASS=true`、`SSH_ASKPASS=true`、`SSH_ASKPASS_REQUIRE=never`、`SUDO_ASKPASS=true`），除非用户已显式设置。
  - Unix 平台使用 `Setsid` 让 shell 拥有独立会话；取消时通过 `kill(-pid)` 终止整个进程组，确保认证助手和孙进程不会残留。
  - 新增 `killCommandProcess` 辅助函数，`BashTool` 和 `JobManager` 共享统一的进程终止逻辑。

- **TUI 认证对话框重构**
  - 认证输入字段（API key、provider ID、模型名等）从 `SetMaxLines(3)` 改为 `SetMaxLines(1)`，强制单行输入。
  - 新增 `newAuthInput()` 辅助函数，统一编辑器创建逻辑，减少 `auth_dialog.go`、`auth_model.go`、`auth_provider.go`、`auth_settings_top.go` 中的重复代码。
  - 移除不再直接使用 `editor` 包的冗余导入。

- **测试**
  - 新增 `TestAuthAPIKeyInputStaysSingleLine`，验证认证输入不会换行成多行。
  - 新增 `TestLoadSettingsCreatesMothXConfigDir`，验证设置创建使用 `.mothx/` 而非 `.vibecoding/`。

## v1.1.58

### 🔧 改进

- npm 平台二进制包从 `mothx-*` 改名为 `mothx-installer-*`，与根包 `mothx-installer` 命名保持一致。
- PyPI 安装包从 `vibecoding-installer` 改名为 `mothx-installer`；Python 包装器现在以 `mothx` 作为主命令，并保留 `vibecoding` 兼容别名。

## v1.1.57

### ✨ 新功能

- **图片预处理与多模态增强**
  - 统一的图片预处理流水线，元数据在整个工具链中传递。
  - 新增图片裁剪、浏览器截图预处理，以及 OpenAI `detail` 参数透传，支持 `auto`/`low`/`high` 质量控制。
  - 图片输出尺寸校验，带厂商特定的坐标映射提示，用于边界框标注。
  - 新增 Qwen 专用的 28px patch 图片 token 估算和多图片累加，确保 token 统计准确。
  - 新增 `/paste-image` 命令，支持 `Ctrl+R` 预览。

- **统计面板改进**
  - 新增分享按钮、Token 趋势图和整体 UI 优化。
  - 新增 2.5 小时时间桶分组和最近请求页的筛选功能。

- **首次运行自动打开认证对话框**
  - 未配置任何 provider 时，首次运行自动弹出认证对话框。

- **MothX npm 改名过渡**
  - 新增面向后续更新的 npm 包 `mothx-installer`。
  - 本版本保留 `vibecoding-installer` 作为兼容包，并提示用户后续使用 `npm install -g mothx-installer@latest` 更新。
  - npm 平台二进制包从 `vibecoding-installer-*` 改名为 `mothx-installer-*`。

### 🔧 改进

- `MaxTokens` 现在从模型默认值解析，并限制在上下文窗口大小范围内。
- 新增压缩超时和摘要 token 上限设置。
- 命令建议和 `/mode` / `/agent` 描述更清晰，避免混淆。
- 将 HTTP 500 加入可重试状态码列表。
- 更新 `vibe-browser` 到 v0.1.3，移除本地 replace 指令。
- 默认设置文件现在以更精简的方式写入，省略未设置的字段。

## v1.1.56

### ✨ 新功能

- **交互式会话选择对话框**
  - `/sessions` 现在打开交互式选择对话框，支持方向键上下导航、回车切换、`n` 新建会话、`d` 删除会话。原有 `/sessions ls`、`/sessions set <id>`、`/sessions clear`、`/sessions del <id>` 命令仍然保留。
  - TUI 启动时延迟创建会话，直到用户发送第一条消息时才初始化。`--continue`、`--resume`、`--session` 和 `/sessions set` 仍会绑定已有会话。
  - 在 TUI 中继续或切换会话时，会把加载到的会话历史打印到终端 scrollback 中。

- **统计 Web 面板**
  - `mothx stats` 启动 Web 面板，默认监听 `127.0.0.1:7878`，含图表与筛选功能。
  - 纯 HTML/CSS/JS 面板，无外部依赖，图表通过 `<canvas>` 绘制。
  - 显示总体概览（请求数、token、费用、时长）、时间序列图、按厂商/模型分类统计，以及分页的最近请求列表。
  - 支持按时间范围（今日/本周/本月/全部）、厂商和协议筛选。
  - `mothx stats --cli` 直接在终端打印统计信息。
  - `mothx stats --db <path>` 可打开指定的 sessions.db 文件。

- **统计面板：协议与厂商分离**
  - 统计面板中的「Provider」列已按语义拆分为**厂商**（公司名称）和**协议**（API 协议类型，如 `openai-chat`、`anthropic-messages`、`google-gemini`）。
  - 新增 `Provider.API()` 接口方法，在 `request_stats` 中同时记录协议类型与厂商名称。
  - 新增厂商与协议筛选下拉框；饼图与表格现在同时展示两个维度。
  - 数据库迁移 006 为 `request_stats` 表添加 `protocol` 列（已有数据回填为空字符串）。

- **LongCat 厂商支持**
  - 新增 `longcat` 厂商适配器，支持 OpenAI 兼容协议（`https://api.longcat.chat/openai`）与 Anthropic 兼容协议（`https://api.longcat.chat/anthropic`）两种接入方式。
  - 默认设置中注册了两个内置 provider：`longcat`（OpenAI 协议，`LONGCAT_API_KEY`）与 `longcat-anthropic`（Anthropic 协议，`LONGCAT_ANTHROPIC_API_KEY`）。
  - 默认模型 `LongCat-2.0`：上下文长度 1M，最大输出长度 128K Tokens。
  - TUI 授权对话框中，在 `longcat` 厂商下提供 OpenAI / Anthropic 两种 BaseURL 的选择。

- **OpenAI 兼容模型的内联 `<think>` 推理**
  - 为 OpenAI 兼容供应商新增 `parseReasoningInContent` 模型兼容标志。启用后，正文流中以 `<think>...</think>` 包裹的推理内容会被提取并作为思考增量输出，而不再作为普通文本。
  - 流式解析器能正确处理跨多个 SSE 分块的标签，并在流结束时将残留的不完整标签按字面文本处理。

- **Auth V2 设置追踪**
  - 为 `ProviderConfig` 和 `ModelConfig` 新增 `fieldSet` 字段追踪，通过自定义 `UnmarshalJSON` 实现对 JSON 显式设置字段的检测，支持 auth V2 合并逻辑。
  - 自定义 `Settings.UnmarshalJSON` 处理映射风格的 `providers` 键，无需修改结构体字段。

- **项目级 Bash 自动审批规则**
  - `allow.json` 新增 `bashCommands`（精确匹配）和 `bashPrefixes`（前缀匹配），支持在 agent 模式下为项目配置 bash 自动审批。
  - 审批对话框新增「始终允许此命令」和「始终允许命令前缀」选项，规则持久化到 `.vibe/allow.json`。
  - 设置级 `bashBlacklist` 优先级高于项目允许规则（黑名单命令始终需要审批）。
  - `allow.json` 中 `autoEdit` 默认值改为 `true`（文件不存在时），更贴合开发者日常工作流。

- **完整的 `/settings` 设置对话框**
  - `/settings` 现在打开结构化根菜单，而非直接跳入 provider 列表。分类包括：Providers、Defaults、Behavior、Web Search、Context Files、Status Line、Compaction、Sandbox、Paths、Retry 和 Approval。
  - 每个顶层设置分组拥有独立的子菜单，支持字段编辑、布尔切换和列表编辑。
  - 顶层设置编辑使用 `SaveGlobalSettingsPatch()` 仅更新受影响的 JSON 键，防止无关默认值被展开写入 `settings.json`。

- **交互式审批对话框**
  - 用专用对话框替代了行内「y/n」审批提示，支持 ↑/↓ 导航、Enter 确认、y/n 快捷操作和 Esc 中止。
  - 审批对话框按工具类型展示结构化详情：bash 命令附带 timeout/async 元数据；edit/write 展示参数摘要。
  - 底部提示改为「! APPROVAL REQUIRED: ↑/↓ Enter」以反映新的交互方式。

### 🔧 改进

- 将约 1000 行内嵌仪表板 HTML 从 `internal/stats/dashboard.go` 提取至独立的 `internal/stats/dashboard.html` 文件，启动时通过 `go:embed` 加载。
- 每次 LLM 调用后 agent loop 自动记录统计数据。stats 服务器启动时调用 `session.ApplyMigrations()` 确保 `request_stats` 表存在。
- 更新火山引擎 provider：新增 `agentplan` 和 `codingplan` 供应商，统一 gitee/moark 适配器，移除 `seed` 供应商。
- PyPI 构建新增 venv 隔离（`.venv-build`），使构建脱离系统 Python。
- 抽取 `bashCommandArg()` 辅助函数，在审批路径中统一支持 `command` 和 `cmd` 两种参数键名。
- 将 TUI Esc 处理重构为 `abortPendingRequest()`，正确清理审批和问题状态。
- 修复 auth 对话框切换视图时 `ParamField` / `ParamFieldKey` 残留问题；切换和子菜单不再残留输入模式。
- 修复默认 provider 配置中模型切片的缩进问题。
- 新增 auth 对话框和配置字段追踪的测试。

## v1.1.54

### ✨ 新功能

- **Serve 多工作区会话隔离**
  - HTTP 网关的默认会话（x_session_id 为空时）改为按工作目录（`workDir`）进行隔离，不再共享全局唯一的默认会话，从而防止不同工作区的客户端混用会话上下文。
  - 新增 `OpenByIDExact` 接口，支持忽略当前工作目录限制、直接通过精确会话 UUID 加载并重建会话元数据。
  - 网关内增加了并发会话创建序列化锁，防止客户端并发高频调用时创建出重复的会话。
  - 优化 `/sessions del` 斜杠命令，支持对会话 ID 的前缀模糊匹配，并防止误删当前正在使用的活跃会话。
  - `/clear` 斜杠命令改为清空会话历史消息，但保持会话卡槽（Session Slot）不变，无需重建。

- **PyPI 安装包**
  - 新增 `vibecoding-installer` 的 PyPI 包装器，提供兼容用的 `vibecoding` 命令入口，并通过内嵌原生二进制的平台 wheel 分发。
  - 新增 `make pypi-*` 发布目标，以及版本同步和 wheel 构建脚本，在流程上对齐 npm 发布方式，同时使用 pip 原生的平台 wheel 选择机制。
  - 更新安装与发布文档，补充 `pipx install vibecoding-installer`。

### 💅 优化

- **更可靠的后备工具调用 ID 生成机制**
  - 后备工具调用 ID（Tool Call ID）生成机制改为“进程级原子计数器 + 高精度时间戳”组合，彻底杜绝高并发多工具调用场景下因 ID 重复而触发的 Anthropic/OpenAI Schema 校验报错。
  - 更新了部分默认模型及配置，并解决了 Gemini 特定的工具调用 ID 唯一性要求。
  - TUI 授权对话框（Auth Dialog）在保存时，现在会完整保留用户自定义的模型参数，而不是重置为厂商默认值。

### 🐛 修复

- **思维深度（Thinking Level）归一化**
  - 引入了 `thinkingLevel` 归一化步骤。当配置值为空或非法时，自动优雅回退至 `medium` 而不是静默禁用思维，从而保证推理模型默认行为符合预期。


## v1.1.53

### ✨ 新功能

- **可嵌入 agent：宿主提供的外部工具**
  - 新增公开的 `agent.ExternalTool` 接口，嵌入方应用可将自身受控能力暴露给 agent，与内置编码工具并存（或完全替代）。
  - 新增 `ExternalToolResult`（文本/错误 + 可选的富 `Contents` 内容块）以及可选的 `ExternalToolPromptInfo` 接口，用于贡献系统提示词信息（`PromptSnippet`、`PromptGuidelines`）。
  - 新增 `Builder.WithExternalTools(...)` 用于注册自定义工具，`Builder.WithoutBuiltinTools()` 用于禁用全部内置工具，从而构建只能使用宿主工具的 agent。
  - 外部工具通过内部 factory 的 `externalToolAdapter` 接入，内部包现在通过 `CreateFromPublicOptions` 从公开 `Builder` 配置构建 agent。
  - 新增 `bootstrap` 包：外部模块只需空白导入 `github.com/oschina/mothx/bootstrap` 一次即可注册内部 builder 与 provider 解析 hook（因为内部包无法被直接导入）。

### 💅 优化

- **端到端遵循已配置的 provider 模型**
  - 在公开与内部的 `ChatParams` 中贯穿 `ModelID` 字段，使所选模型能一路传递到 provider 请求。
  - OpenAI 与 Anthropic 兼容 provider 现在会在存在配置时从 provider 配置解析模型列表与 `compat` 标志，否则回退到内置默认值。
  - provider 工厂改为通过 `init` hook 注册，使 `ResolveProvider` 能通过全局 registry 按名称构建 provider，并简化了回退链，对不支持的 `api` 直接报错。

- **Provider 指南文档**
  - 新增 provider 指南（`docs/en/provider-guide.md`、`docs/zh/provider-guide.md`），介绍 provider/vendor 配置。

- **bash 执行体验优化**
  - 将同步执行的 `bash` 默认超时收紧到 45 秒，保留 `async=true` 作为后台任务模式，并将 `timeout=0` 明确为“不设置工具层 deadline”。
  - 更新了 `bash` 的提示语，强调长驻服务应使用 `async=true`，网络探测和其他容易挂住的命令应显式设置超时。
  - TUI 现在会把工具执行拆成“即将运行”和“运行结果”两条独立消息，长命令执行中也能直接看见状态。

- **内部模块拆分**
  - 将 agent、TUI 与命令文件拆分为更聚焦的模块（agent 审批/上下文、TUI 粘贴/渲染、会话/状态行命令），便于维护，行为不变。

### 🐛 修复

- **自定义 provider 认证流程**
  - 修复自定义 provider 认证流程，使其能正确从 API key 步骤推进到模型选择步骤。

## v1.1.52

### 💅 优化

- **Provider HTTP/1.1 fallback 配置**
  - 新增 `providers.<name>.forceHTTP11`，可为单个 provider HTTP client 禁用 HTTP/2。
  - 当代理或 API 网关偶发将 HTTP/2 SSE 流重置并报出 `stream ID ... INTERNAL_ERROR` 时，可用该配置提升稳定性。

- **早期 provider SSE 读流失败遵守 retry 配置**
  - OpenAI 兼容、Anthropic 与 Google 流在尚未输出任何可见内容前遇到暂时性读流错误时，会按已配置的 `retry` 规则自动重试。
  - HTTP/2 `INTERNAL_ERROR` stream reset 现在会被归类为可重试网络错误。
  - 一旦文本、思考、工具调用或 usage 已输出，读流错误仍会立即失败，以避免重复输出。

- **移除内嵌 rg/fd 二进制，切换为纯 Go SDK**
  - 将内嵌的 `rg` 二进制替换为 [`go-ripgrep`](https://github.com/startvibecoding/go-ripgrep) 包。`grep` 工具现在以纯 Go 方式在进程内执行 ripgrep 兼容搜索，不再回退到系统 `grep`。
  - 将内嵌的 `fd` 二进制替换为 [`go-fd`](https://github.com/startvibecoding/go-fd) SDK（`gofd.Find()`）。`find` 工具现在以纯 Go 方式在进程内执行 fd 兼容的文件发现，不再回退到系统 `find`。
  - 删除整个 `internal/vendored/` 包（embed 文件、二进制提取逻辑、`RgPath`/`FdPath`/`Ensure` 辅助函数）以及全部 12 个平台的 `rg`/`fd` 二进制文件（约 42 MB）。
  - 移除 `scripts/prepare-vendored.sh`、`scripts/extract-vendored-tool.sh`、`scripts/download-ripgrep.sh`、`scripts/download-fd.sh` 以及 `pkgs/` 目录（缓存的压缩包）。
  - 移除 Makefile 中的 `prepare-vendored` 和 `test-vendored` 目标；`build`、`build-all`、`test` 不再依赖二进制提取。
  - `bash` 工具不再将 `~/.vibecoding/bin` 注入 `PATH`，因为已无提取的二进制需要暴露。
  - `grep` 和 `find` 仍保持按行输出；无效根路径和搜索初始化错误会直接作为工具错误返回。

- **FreeBSD 编译与打包**
  - 在构建矩阵中新增 FreeBSD `amd64` 和 `arm64`（`make build-freebsd`）、tarball 分发（`make dist-freebsd`），并接入完整的 `make dist` / `make build-all` 流程。
  - 新增 FreeBSD 平台 npm 包（`vibecoding-installer-freebsd-x64`、`vibecoding-installer-freebsd-arm64`）作为可选依赖，并在 npm wrapper 和 `install.sh` 中加入平台识别。
  - FreeBSD 使用纯 Go 的 `grep`/`find` 实现，并回退到 no-op 沙箱，因为 bwrap/seatbelt 仅支持 Linux/macOS。

- **Windows 内嵌 BusyBox 支持**
  - 为 Windows 平台内嵌 `busybox32u.exe` 和 `busybox64u.exe` 资产，运行时解压后作为 `bash` 工具的默认 shell。
  - BusyBox 不可用时回退到 PowerShell。
  - bash 工具输出现在包含运行时标签，指示当前使用的是 BusyBox 还是系统 shell。

- **交互式 Model 选择器**
  - `/model` 不带参数时现在会打开交互式选择对话框，而非以纯文本列出模型。
  - 支持搜索过滤、方向键导航、当前模型指示，以及回车切换。

- **ccstatusline 原生支持**
  - 新增 `statusLine` 配置（`type`、`command`、`padding`、`refreshInterval`、`timeoutMs`、`fallback`），用于外部状态行渲染器。
  - 以 Claude 兼容的 JSON stdin payload 执行状态行命令；支持多行输出、ANSI 颜色和 OSC 8 超链接。
  - 新增 `/statusline` 斜杠命令（`on`/`off`/`status`/`test`/`refresh`），可在运行时控制状态行。

## v1.1.51

### ✨ 新功能

- **新增 Provider: 火山引擎 (Volcengine)**
  - 新增火山引擎 Provider，通过方舟 API 平台接入豆包 Seed 系列模型。
  - 支持模型：豆包 Seed 2.1 Turbo（`doubao-seed-2-1-turbo-260628`，256K 上下文，纯文本）、豆包 Seed Evolving（`doubao-seed-evolving`，256K 上下文，文本+图片）、豆包 Seed 2.1 Pro（`doubao-seed-2-1-pro-260628`，256K 上下文，文本+图片）。
  - 使用 OpenAI 兼容 API 端点 `https://ark.cn-beijing.volces.com/api/v3`。
  - 通过 `ark.cn-beijing.volces.com` 域名自动识别供应商。

- **SQLite 会话存储**
  - 新增和恢复会话统一使用 SQLite（`modernc.org/sqlite`），提升查询性能和元数据管理能力。
  - 对于 CLI 和 Serve，所有会话的元数据和条目日志均存储在单个统一的 `sessions.db` 数据库文件中，列表/切换/删除时使用虚拟的 `.db` 路径句柄；只有 Channels 会在用户目录下写入物理的会话句柄文件（如 `active.db` 与归档的 `*_corrupt.db`）。
  - `OpenByID` 和 `OpenByPathOrID` 新增快速精确/前缀匹配，支持歧义检测，并可直接基于统一 SQLite 数据库还原会话结构。
  - ACP 历史重放现在会在加载存储对话历史时流式传输工具执行事件（`toolCall`/`toolResult`）。
  - `DeleteSession` 清理 SQLite 中的会话与条目记录，并在物理句柄文件存在时（如 Channels）将其删除，同时拒绝将共享的 `sessions.db` 作为会话句柄删除。
  - Channels 现在使用 `active.db` 会话物理句柄，损坏会话归档为 `*_corrupt.db`，并移除旧版 `active.jsonl` fallback。
  - 移除旧版 JSONL 加载/写入路径，新增和恢复会话仅使用 SQLite。

### 🐛 Bug 修复

- **ACP Systeminit Plan Mode 写权限**
  - 修复 ACP systeminit 在 plan 模式下允许文件写入，使 TUI/ACP 可在使用 `/systeminit` 生成 `AGENTS.md` 时不受模式限制错误影响。

### ✨ 新功能

- **`/systeminit` 与 `/reload` 指令**
  - 新增 `/systeminit`：生成或刷新项目级 `AGENTS.md`。在 TUI、ACP 以及 `mothx systeminit` CLI 子命令中均可用。TUI 与 ACP 下会启发式地使用 `question` 工具先向用户提问几个关键问题，再生成更优质的 `AGENTS.md`；CLI 为非交互式直接生成。支持传入附加说明，例如 `/systeminit 用中文提问我，用英文写 AGENTS.md`。
  - `question` 工具现在在 `agent` 模式下也可用（以前仅 plan），并为 ACP 服务器注册，ACP 通过 `session/request_permission` 通道呈现问题。
  - 新增 `/reload`（TUI）：以全新进程重启并开启新 session，重新加载配置、上下文文件、skills 与 MCP，等同于重新启动程序。

- **Mode 边界增强：`/btw` 旁路问答 + 可编辑路径白名单 + 全自动编辑**
  - 新增 `/btw <问题>`：在不中断主任务的前提下，继承主任务对话历史（只读）快速启动一个一次性 sub-agent 回答临时问题。答案显示在临时浮动层，不写回主 session，不增加主任务上下文窗口占用与 token 统计；sub-agent 仅拥有只读工具（read/grep/find/ls/skill_ref）。主历史过长时会自动裁剪注入快照以控制旁路开销。
  - 新增 `/alloweditpath [add <glob>|remove <glob>|clear]`：维护可编辑路径白名单（支持 `**`/`*` 通配符），agent 模式下命中白名单的 `write`/`edit` 无需逐次申请、自动放行。
  - 新增 `/allowautoedit [on|off] [global]`：打开 agent 模式下的全自动编辑（相当于只有 bash 需要申请权限）。
  - 白名单与全自动开关落盘到独立的 `allow.json`：`/alloweditpath` 与默认的 `/allowautoedit` 写项目级 `.vibe/allow.json`；`/allowautoedit on global` 写全局 `allow.json`。加载顺序为全局→项目覆盖（`editPaths` 仅项目级）。新会话启动时自动载入。
  - 仅放宽审批层，不改变 sandbox / allowedWorkDirs 物理边界，也不改变 plan / yolo 语义。

- **基于 npm 接口的版本更新检测**
  - MothX 现在会通过 npm registry（`vibecoding-installer`）检测是否有新版本，并在启动时给出非阻塞的更新提醒。
  - 网络检测在后台进行（最多每 24 小时一次），仅刷新本地缓存（`update-check.json`），前台不会因网络请求而阻塞。
  - 提醒会显示在 TUI 启动信息中，`--print` 模式下输出到 stderr，并提示执行 `npm install -g vibecoding-installer@latest`。
  - 可在配置文件 `settings.json` 中设置 `"updateCheck": false` 关闭，也可通过 `VIBECODING_NO_UPDATE_CHECK=1` 关闭；通过 `VIBECODING_NPM_REGISTRY` 覆盖 registry 地址。

### 📚 文档

- 更新会话文档、CLI 示例、FAQ 清理建议、架构图、Channels 文档和 README 功能摘要，说明 SQLite 存储、`.db` 句柄文件和 Channels `active.db` 会话。
- 新增内置火山引擎/豆包 provider 配置文档，并刷新 provider 适配器列表，加入火山引擎、Mistral、GitHub Copilot、Cloudflare 和 Amazon Bedrock。

### 💅 优化

- **TUI 头部与底部美化**
  - 放大 ASCII logo 并在头部区域垂直居中显示。
  - 弱化底部分隔线，并统一模式/模型/路径的配色，界面更清爽。

## v1.1.50

### ✨ 新功能

- **流式 Delta Builder 优化**
  - 用 `strings.Builder` 替代字符串拼接来累积助手和思考文本 delta，避免长回复时 O(n²) 的内存增长。
  - Builder 在轮次结束、审批和错误事件时先 finalize 再打印，确保输出一致性。

- **新增 Provider: Mistral**
  - 新增 Mistral AI Provider，支持模型包括：Mistral Large、Mistral Medium 3.5、Mistral Small、Codestral、Devstral、Magistral Medium/Small 和 Pixtral Large。
  - 使用 OpenAI 兼容 API 端点 `https://api.mistral.ai/v1`。

- **新增 Provider: GitHub Copilot**
  - 新增 GitHub Copilot Provider，支持 Claude Sonnet 4.6/4.5、Claude Opus 4.8、Claude Haiku 4.5、Claude Fable 5、GPT-5.5/5.4/5.2、Gemini 2.5 Pro 和 Gemini 3.5 Flash 模型。
  - 使用 OpenAI 兼容 API 端点 `https://api.individual.githubcopilot.com`。

- **新增 Provider: Cloudflare AI Gateway**
  - 新增 Cloudflare AI Gateway Provider，支持 Claude、GPT、Gemini 和 Llama 4 Scout 模型。
  - 支持通过 Cloudflare AI Gateway 路由来自 Anthropic、OpenAI、Google 和 Meta 的模型。

- **新增 Provider: Cloudflare Workers AI**
  - 新增 Cloudflare Workers AI Provider，支持 Llama 4 Scout 17B、Llama 3.3 70B、Gemma 4 26B、Mistral Small 3.1 24B、GPT OSS 120B/20B、Kimi K2.7 Code 和 GLM 5.2 模型。
  - 使用 Cloudflare Workers AI 推理端点。

- **新增 Provider: Amazon Bedrock**
  - 新增 Amazon Bedrock Provider，支持 Claude Sonnet 4.6/4.5、Claude Opus 4.8、Claude Haiku 4.5、Claude Fable 5、Amazon Nova Pro/Micro/Lite 以及 DeepSeek V3.2/R1 模型。
  - 使用 OpenAI 兼容跨区域推理端点。

- **紧凑 TUI 底栏与输入分隔线**
  - 将 mode、model 和 path 合并为单行底栏（原来 3 行）。
  - 在 transcript 和输入区域之间新增半块分隔线，增强视觉区分。
  - 编辑器光标和 placeholder 样式新增背景色。
  - npm 新增 postinstall 脚本，安装后显示快速开始信息。

### 🐛 Bug 修复

- **TUI 输入框宽度对齐**
  - 修复输入框宽度与上方分隔线不对齐的问题，布局更一致。
  - 编辑器宽度设为完整终端宽度以匹配分隔线。
  - 修复编辑器 Width 计算中双重 padding 扣减的问题，改用 `m.width` 作为最终渲染宽度。

- **TUI `compactBashOutput` 尾部空白**
  - 修复 `compactBashOutput` 在空行去重后写入原始未 trim 行而非 trim 后行的问题，避免保留尾部空白字符。

- **TUI Program 模式下转录内容重复**
  - 当 Bubble Tea program 活跃时清空受管 liveContent，避免通过 `Program.Println` 打印到原生 scrollback 的已完成转录块在 live 视图中重复显示。

- **Sandbox 状态标签**
  - 移除"无沙箱"状态显示中多余的 "YOLO mode" 文本。

---

## v0.1.47

### ✨ 新功能

- **扩展模型目录**
  - Anthropic 新增模型：Claude Opus 4.8、Claude Opus 4.1、Claude Opus 4、Claude Sonnet 4.0、Claude Haiku 4.5、Claude Fable 5，以及 Claude 3 系列遗留模型。
  - OpenAI 新增模型：GPT-5.5、GPT-5.5 Pro、GPT-5.4 系列、GPT-5.3 Codex/Spark、GPT-5.2 Pro/Codex、GPT-5.1 Codex 系列、GPT-4.1 系列、o4-mini、o3/o3-pro/o3-deep-research、o1-pro，以及 GPT-4 系列遗留模型。
  - OpenRouter 新增模型：Claude Sonnet 4.6/4.5、Claude Opus 4.8、Claude Haiku 4.5、GPT-5.5/5.5 Pro/5.4、Gemini 3.5 Flash/2.5 Pro、DeepSeek V4 Flash/Pro、Qwen 3.7 Plus、Kimi K2.7 Code、MiniMax M3、Llama 4 Scout、GLM 5/5.2、Grok 4.3、GPT-OSS-120B（免费）。
  - Vercel AI Gateway 新增模型：Claude Sonnet 4.6/4.5、Claude Opus 4.8、Claude Haiku 4.5、GPT-5.5/5.4、Gemini 3.5 Flash、DeepSeek V4 Flash/Pro、Qwen3.6 Plus、MiniMax M3、Kimi K2.7 Code、Grok 4.3、GLM 5.2。
  - Anthropic 和 OpenAI 模型列表重新排序，最新模型排在前面。

### 🐛 Bug 修复

- **TUI 审批详情在实时视图中可见性**
  - 修复排队审批请求在等待用户输入时不在实时 transcript 中显示详情的问题。
  - 现在跟踪当前审批消息索引，确保审批提示期间保持可见。
  - 审批完成后正确清除索引，并在状态重置/清除路径中重置。

- **TUI 工具弹窗性能与显示**
  - 工具弹窗渲染输出新增行级缓存，避免每次渲染时重新解析完整 transcript。
  - 新增按条目缓存展开的工具结果，避免重复格式化。
  - 所有 transcript 状态变更点现在都会调用 `invalidateToolModalCache()` 保持缓存一致。
  - 修复展开视图中 edit 工具结果重复显示 diff 片段的问题，提取了专用的 edit header 格式化函数。
  - 工具弹窗现在默认在顶部（offset 0）打开，而不是滚动到底部。

### 🧪 测试

- 新增回归测试，验证展开的 edit 输出不会重复 diff 片段。

---

## v0.1.46

### ✨ 新功能

- **Workflow Agent 实例 Key**
  - 新增重复逻辑 workflow agent 的 `:key`，有界 `while` 循环可以保持 agent 名称为字面量，同时将每轮结果保存为 `phase.agent[key]`。
  - 新增 `result-key`、`result-latest`，并支持 `(result "phase.agent" :key "r0")`，用于显式读取 keyed 结果或最新实例结果。
  - Keyed workflow worker 使用带实例的运行时 ID，例如 `agent-worker[r0]`，避免循环中的重复 worker 碰撞，同时保留稳定的逻辑 agent 名称。

- **Workflow Lint 工具**
  - 新增 `workflow_lint`，可在不运行 worker agents 的情况下验证 workflow JavaScript DSL。
  - Lint 会检查 JavaScript 语法、workflow/phase/agent 表单、关键字参数、必需 prompt，以及 result 引用。
  - 将 lint 工具与 workflow run/status/cancel 工具一起注册，并更新 workflow prompt 指引：非平凡的生成或修改后 workflow 应先 lint 再执行。

- **可配置上下文压缩**
  - 新增 `tokenizer`、`tokenizerModel` 和 `template` 压缩配置，并贯通 CLI、print 模式、ACP、Serve、Channels、TUI 模式切换和 delegate agent factory。
  - 新增内置压缩摘要模板：`default`、`code` 和 `conversation`，长会话可按任务类型保留更合适的 checkpoint。
  - 引入 token 估算器抽象，同时保持 `auto` 和 `generic` 使用现有 chars/4 通用估算器。
  - Compaction entry 现在记录 summary version、previous compaction ID 和 last summarized entry ID，便于 session replay 与调试。

### 🐛 Bug 修复

- **Context Compaction Replay**
  - Print 模式现在会在运行 agent 前恢复 session replay 历史，保留此前对话上下文。
  - 手动和强制 compaction 现在会检查是否真的存在可压缩的旧历史，避免只剩近期上下文时仍触发压缩。
  - Replay 已压缩消息时会移除保留消息中的旧 usage metadata，避免过期 token 统计泄漏到后续运行。

- **并发文件写入**
  - 新增进程级内存文件锁管理器，默认 tool registry 共享同一个管理器。
  - `write` 和 `edit` 在读取和修改文件前会获取按文件粒度的锁，避免多个 agent 并发写同一目标文件时互相交错覆盖。
  - 等待锁时支持 context 取消和 deadline；等待被中断时会报告当前锁持有者。

### 🔧 重构

- **预发布包发布**
  - `npm-publish-pre` 现在会先同步并使用 `-pre` 版本后缀构建 npm packages，再发布预发布包。
  - 更新 npm package metadata 和各平台 optional dependency 版本为预发布版本。

- **命名 Workflow Worker Agents**
  - Workflow worker agent 现在使用由 DSL agent 名称派生的确定性 ID（`agent-<name>`），改善事件归属和后台 agent 可见性。
  - Workflow skill 指引已记录该 ID 映射，并建议在同一个 workflow 内保持 agent 名称唯一。

### 📚 文档

- 更新 Workflow 模式文档、工具参考和 `workflow-javascript` skill，记录 `:key`、keyed 结果读取，以及有界 while 循环写法。
- 记录 context compaction 的 `tokenizer`、`tokenizerModel` 和 `template` 配置，包括内置模板选项，以及 idle compaction 设置当前为预留/弃用字段的状态。
- 澄清 Ctrl+O 详情弹窗中的按键提示，包括切换目标、翻页、滚动和关闭。
- 记录 TUI scrollback 的取舍：已完成 transcript block 会打印到原生终端 scrollback，以保证选择和历史滚动稳定；用户输入仍应按 block 打印，而不是无缓存流式输出，避免干扰 Bubble Tea 的 live view 重绘。

### 🧪 测试

- 新增 workflow runner、lint、集成和 skill 覆盖，验证 keyed 重复 agent 和 keyed result 查询。
- 新增 context compaction 测试，覆盖自定义 token estimator、模板解析、配置化摘要 prompt、compaction metadata、可压缩性检查，以及 session replay usage 清理。
- 新增 Serve 和 Channels 测试覆盖 `/compact` 在只剩近期上下文可保留时的行为。
- 新增 workflow lint 测试，覆盖有效 source 收集和缺失 result 引用错误。
- 新增 workflow 集成测试，验证 DSL agent 名称会反映到运行时 worker agent ID。
- 新增文件锁测试，覆盖等待/取消行为、默认管理器共享，以及 `write`/`edit` 的 context 处理。

---

## v0.1.45

### ✨ 新功能

- **Workflow Skill 渐进式参考文档**
  - 将 workflow JavaScript/DSL 文档从 system prompt 中提取为独立的 `workflow-javascript` skill，减少 system prompt 体积。
  - 引入渐进式参考结构：skill 索引页列出 9 个参考文件，按需加载，核心规则默认加载。
  - 8 个模式指南：研究与调研、串行与并行组合、决策路由、有界 While 循环、水平多 Agent 协作、主从小团队、评估优化器评审轮次、治理与人审检查点。
  - 每个参考文件包含可直接复制的 JavaScript 骨架示例和模式选择指引。
  - `EnsureProjectSkill` 自动在项目 `.skills/workflow-javascript/` 下创建 skill 和所有参考文件，不覆盖用户已有的自定义内容。
- **Workflow 超时控制**
  - `workflow_run` 新增可选 `timeoutSeconds` 参数，有明确上限的长 workflow 可设置合适的超时时间；需要持续运行的 workflow 可设置为 `0`，避免触发默认 agent 级 deadline。

- **goja v0.0.2 升级**
  - `goja` 依赖从 v0.0.1 升级到 v0.0.2，扩展了 JavaScript 支持范围。
  - 新增 backquote/comma、`let*`/`while`/`cond`/`catch`/`throw`/`lambda`/`defun`/`defmacro`/`with-current-buffer`/`save-current-buffer` 等特殊形式支持。
  - 新增内置函数：`cons`/`car`/`cdr`/`nth`/`append`/`reverse`/`member`/`assoc`/`funcall`/`apply`/`macroexpand`、算术与谓词函数、以及内存缓冲区 + marker 内置函数。
  - 新增 v0.0.2 JavaScript 特性的全面测试覆盖。

### 🔧 重构

- **Serve Session 级 Skills 支持**
  - Serve session 现在支持独立的 `SkillsMgr` 和 `ExtraContext`，使 delegate 子 Agent 继承 session 级状态。
  - `/skill` 和 `/skills` 命令改为操作 session 级 skills，而非全局 server 级。

- **System Prompt 精简**
  - Workflow JavaScript VM 语法和 DSL 表单的详细说明从 system prompt 移除，改为引用 `workflow-javascript` skill。
  - system prompt 中仅保留关键约束和调用说明，显著减少 token 占用。

- **Workflow Skill 参考文件职责澄清**
  - 重命名参考文件标题以更清晰："连续循环与迭代任务" → "有界 While 循环"，"评估优化器与评论家循环" → "评估优化器评审轮次"。
  - 拆分模式选择指引：有界 while 循环用于带停止条件的运行时重复；评估优化器用于单轮草稿/评审/修订流水线。
  - 新增约束：不要用编号 phase 模拟循环。
  - 渐进式参考状态标签统一为英文（"loaded" / "load on demand"），保持与 skill 其余内容一致。

### 📚 文档

- 新增 Workflow 模式使用指南和最佳实践文档（中英文），覆盖快速入门、核心概念、常见模式和避坑指南。
- 同步各文档页面的 workflow 引用：在功能概览中新增动态 Workflow 章节，在使用场景中新增 workflow 编排场景，并从工具参考文档添加交叉链接。
- 在 `workflow-javascript` skill 和文档中澄清 workflow 隐式默认值与限制：worker `:max-iterations` 默认值和失败行为、`workflow_run timeoutSeconds`、`concurrency` 默认值、继承的 `:mode`、默认 `:tools`、当前工作目录行为、禁用嵌套编排，以及不支持的 per-worker 选项。

### 🧪 测试

- 新增 workflow skill 测试，验证 skill 文件和 8 个参考文件的创建、不覆盖已有文件、缺失引用自动补全。
- 扩展 workflow runner 和 JavaScript 测试覆盖。
- 新增参考内容清晰度测试，验证循环与评估优化器模式不重叠。

---

## v0.1.44

### ✨ 新功能

- **Dynamic Workflows**
  - 新增独立 `--workflows` 模式，支持 CLI、ACP 和 Serve，不依赖 `--multi-agent`。
  - 新增 JavaScript workflow 工具：`workflow_run`、`workflow_status` 和 `workflow_cancel`。
  - Workflow runtime 支持 phase、series/parallel 执行、并发限制、worker agent 任务、结果汇总和运行日志。
  - 新增 workflow run 状态持久化，并在 TUI 与 Serve 中提供 `/workflows` 状态命令。
  - 新增进程内 active run 取消能力，`workflow_cancel` 和 `/workflows cancel <id>` 可中断运行中的 workflow。

- **Z.AI 供应商适配器**
  - 新增 `vendor_zai.go`，注册 `zai` 供应商适配器，域名 `api.z.ai` 和 `open.bigmodel.cn`，设置 `thinkingFormat: zai`。
  - 更新 `zai` 和 `zai-coding-cn` 供应商配置：设置 `Vendor: "zai"`、`ThinkingFormat: "zai"`，更新 base URL 为 coding 端点，新增 `glm-5v-turbo` 视觉模型。

- **Kimi 供应商更新**
  - `kimi` 供应商适配器新增 `api.kimi.com` 域名，支持自动供应商检测。
  - `kimi-coding` 供应商配置新增 `User-Agent: KimiCLI/1.5` 请求头。
  - `moonshotai`、`moonshotai-cn`、`fireworks`、`opencode-go` 供应商新增 Kimi K2.7 Code 和 K2.7 Code HighSpeed 模型。

- **新模型**
  - `opencode-go` 供应商新增 `GLM-5.2` 模型（1M 上下文窗口，262K 最大输出）。
  - `fireworks` 供应商新增 Kimi K2.7 Code Fast 模型。

### 🐛 Bug 修复

- **TUI Agent 事件处理**
  - 修复了在流式响应中途发生错误事件时，部分响应文本未提交到终端 scrollback 的问题，确保部分内容不会丢失。
  - 新增回归测试，验证错误发生时流索引和打印队列行为正确。

- **版本号字符串**
  - 修复 `Makefile` 中 `git describe` 使用 `--abbrev=0`，确保生成干净的标签版本号，不附带 commit 数量和 hash 后缀。
  - 修复 `sync-npm-version.sh`，去除版本号中的 commit 数量和 hash 后缀。
  - 更新 `npm/bin/mothx`，使用 GitHub raw URL 作为安装脚本的 fallback。

### 🔧 重构

- **Agent Manager 确定性排序**
  - `AgentManager.List` 现在按启动时间和 ID 排序，确保列表顺序稳定可预测。
  - 提取 `resetAgent`/`abortAndResetAgent` 辅助函数，减少 TUI commands 中的代码重复。
  - TUI 创建 Agent 时现在会在 config 中设置 Agent ID。

### 📦 依赖

- 新增 `github.com/startvibecoding/goja v0.0.1`，作为 workflow DSL 执行使用的内嵌 JavaScript 子集解释器。

### 📚 文档

- 在 `docs/proposal/` 下新增 dynamic workflows JavaScript 方案文档。
- 更新中英文工具文档，补充 workflow 工具用法、仅支持 JavaScript DSL 的约束和取消范围说明。

### 🧪 测试

- 新增 workflow runner/store/tool 测试，覆盖 JavaScript 执行、并行 worker、结果汇总、持久化、工具注册隔离和 active run 取消。
- 新增 prompt 与 CLI flag 测试，确认 workflow 模式不会污染 multi-agent、delegate 或 worker agent prompt。
- 新增 `VendorFromBaseURL` 测试用例：`api.kimi.com`、`api.z.ai`、`open.bigmodel.cn`。
- 新增 agent manager 测试，验证列表排序的确定性。

---

## v0.1.43

### 🐛 Bug 修复

- **TUI 输入 Flush**
  - 修复 TUI 中 `flushInputQueue` 未将其返回值作为 `tea.Cmd` 返回的问题，确保排队的按键在处理 `Enter`、`Tab`、`Up`、`Down` 等事件前正确刷新。

### 🔧 重构

- **移除未使用的 `mergeSettings`**
  - 移除未使用的 `mergeSettings()` 函数及相关测试；项目 settings 合现已由 `LoadSettings` 直接处理。
  - 重写 `settings_zero_test`，改为通过实际文件 I/O 调用 `LoadSettings()` 进行测试，而非直接 JSON 反序列化。

### 📦 依赖

- **GoStreamingMarkdown 更新**
  - 将 `github.com/startvibecoding/GoStreamingMarkdown` 从 `v0.0.2` 更新到 `v0.0.3`。

### 🧪 测试

- 新增测试验证 `Enter` 键在应用命令建议前先刷新排队输入。

---

## v0.1.42

### ✨ 新功能

- **TUI 多行输入**
  - 将 prompt 输入框替换为可复用的 TUI editor 组件，支持真正的多行 prompt 编写。
  - `Alt+Enter` 和 `Ctrl+J` 现在用于插入换行；`Enter` 仍用于提交 prompt。
  - 小型多行粘贴现在会保留换行，不再压平成空格；大型粘贴仍使用 paste marker。
  - `Up` / `Down` 会优先在多行输入内移动光标，只在输入边界处浏览 prompt 历史。

### 🐛 Bug 修复

- **TUI 输入编辑**
  - `Home` / `End` 编辑键现在能正确传递到输入 editor，不再被顶层 TUI 处理吞掉。
  - 修复在排队按键尚未 flush 时浏览 prompt 历史会丢失当前草稿的问题。
  - `/clear` 在输出清空确认后会重置 printed-message 记录，避免清空对话后复用陈旧的 transcript 打印状态。

### 📚 文档

- 更新 TUI 键盘快捷键文档，补充多行输入、插入换行、历史导航和工具 Modal 行为说明。

### 🧪 测试

- 新增多行 prompt 输入、`Alt+Enter` / `Ctrl+J`、小型多行粘贴保留、prompt 历史边界导航、Home/End 输入编辑和 `/clear` transcript 状态重置相关测试。

---

## v0.1.41

### ✨ 新功能

- **TUI 界面重设计**
  - 新增启动 Header，展示 Vibe Logo、版本、Provider/Model 和当前工作目录。
  - 重设计 Footer，展示模式、模型、cwd、当前/上次请求耗时、沙箱、上下文窗口用量、缓存指标和快捷键提示。
  - Agent 运行时新增内联 Loading 指示器，包含 spinner、耗时和取消提示。
  - `plan` 工具新增 sticky todo list，只展示未完成步骤，长任务执行时仍能持续看到当前计划。
  - 多 Agent 场景新增 Agent Tab Bar，当存在多个 Agent 时展示活跃 Agent 和状态。
  - 新增紧凑工具显示模式，可用 `Ctrl+G` 切换；工具输出折叠为单行摘要，详细内容仍可通过 `Ctrl+O` 查看。

- **终端原生 Scrollback Transcript**
  - 已完成的 transcript block 现在通过 Bubble Tea `Program.Println` 打印到终端原生 scrollback，只把实时流式内容保留在受管理的 TUI 视图中。
  - 改善长对话中的鼠标滚动、终端选择/复制和历史查看体验。

- **TUI 组件基础设施**
  - 在 `internal/tui/components/` 下新增可复用的 editor、suggestion list 和 vertical scroll 组件，包含 CJK 感知的 buffer 与渲染行为。

- **回复格式指南**
  - System prompt 新增格式约束，减少不必要的粗体、标题和列表，除非用户明确要求或内容确实需要结构化表达。

### 🐛 Bug 修复

- **TUI 工具结果打印**
  - 工具结果更新现在通过一次性 transcript 打印路径输出，而不是只刷新内存中的 live content，避免已完成工具输出从终端 scrollback 中消失。

- **Viewport 清理**
  - 在 TUI 历史迁移到终端原生 scrollback 后，移除过时的 viewport 状态重置逻辑。

### 📦 打包

- 更新 npm installer 包元数据及各平台 optional package 版本到 `0.1.40`。

### 🧪 测试

- 新增 TUI editor、suggestion list 和 vertical scroll 模型的组件测试。
- 更新 TUI cache/render 测试，覆盖 Header、Footer、终端原生 scrollback transcript 打印、紧凑显示模式和简化后的 viewport 行为。

---

## v0.1.40

### ✨ 新功能

- **GoStreamingMarkdown 渲染器**
  - 将 print 模式、本地 TUI 和 Channels 远程 TUI 的 Markdown 渲染从 Glamour 替换为 `github.com/startvibecoding/GoStreamingMarkdown`（`gsm`）。
  - 移除本地模块替换，改为直接依赖远程 `github.com/startvibecoding/GoStreamingMarkdown` 模块。

- **Delegate 模式（阻塞式单子 Agent 委托）**
  - 新增 `delegate_subagent` 工具：同步运行一个子 Agent，等待其完成并返回摘要结果，同时限制同一时间只能运行一个 delegate。
  - Root、ACP、Serve 命令新增 `--delegate` CLI 参数。
  - TUI 与 Serve 新增 `/delegate [on|off|status]` 斜杠命令。
  - Serve 配置（`serve.json`）新增 `enableDelegate` 选项。
  - System prompt 新增专门的 **Delegation Mode** 章节，包含上下文成本启发式、正反示例和结果解读指南。
  - 新增 `AgentFactoryOptions.DelegateEnabled`，便于程序化启用。
  - 子 Agent system prompt 现在使用结构化汇报格式（`Result`、`Evidence`、`Changes`、`Risks`），并补充负向搜索结果、测试执行和简洁性的说明。
  - `delegate_subagent` 结果中新增 `tool_calls` 计数和按工具名统计的 `tool_breakdown`。

- **子 Agent 执行模式继承**
  - `subagent_spawn` 与 `delegate_subagent` 现在会继承父 Agent 的执行模式（`plan`/`agent`/`yolo`），不再硬编码为 `agent`。
  - `executeSingleToolCall` 通过 context 注入父 Agent 模式。
  - 子 Agent policy 的 `AllowedModes` 从 `["agent"]` 扩展为 `["plan", "agent", "yolo"]`。

- **多 Agent 审批处理改进**
  - 移除了容易造成死锁的 `newApprovalForwarder`（基于 Mutex pending map 的同步审批 handler）。
  - 子 Agent 审批请求现在通过事件通道（`sendParentEvent`）转发，不阻塞工具执行。
  - TUI 在 `pendingApproval` 中跟踪 `agentID`，并通过 `handleApprovalResponse` 将审批响应分发给正确的子 Agent。

### 🐛 Bug 修复

- **TUI 中止原因显示**
  - 当 TUI Agent 会话被中止（用户按 Esc 或切换模式）时，错误信息现在会包含中止原因，例如：`"Error: aborted (reason: user pressed Esc)"`。
  - TUI `App` 结构中新增 `pendingAbortReason`，并在 `EventError` 后清理。

### 🧪 测试

- 更新 TUI Markdown 渲染断言以匹配 `gsm` 行为，同时保留内容完整性和视口宽度限制的覆盖。
- 新增 `TestDelegateSubAgentTool` 和 `TestDelegateSubAgentToolMissingTask`，验证阻塞式子 Agent 委托。
- 更新 `TestSubAgentPolicyDefault`，期望扩展后的允许模式 `["plan", "agent", "yolo"]`。
- 更新 `TestAgentManagerEnforcesSubAgentPolicy`，默认允许 `yolo` 模式。
- 新增 `TestAgentErrorIncludesAbortReason`，覆盖 TUI 中止原因渲染。

---

## v0.1.39

### ✨ 新功能

- **子 Agent 继承 Skills 与 Plan 工具设置**
  - `AgentFactory` 新增 `skillsMgr` 参数，子 Agent 现在自动继承父会话的 `skill_ref` 工具。
  - `RegistryConfig` 新增 `EnablePlanTool` 字段，`settings.json` 中的 `enablePlanTool` 设置现在会正确传播到子 Agent 注册表，确保父子 Agent 之间工具可用性一致。

- **会话压缩重放状态持久化**
  - 会话现在会持久化压缩重放状态（`ReplayState`），压缩后的会话可以在重启后正确恢复。
  - `LoadHistoryState` / `GetHistoryState` 跟踪每条消息的 Session Entry ID，使压缩边界（`firstKeptEntryID`）在会话重载后不会丢失。
  - Serve 和 Channels 现在使用 `LoadHistoryState` 替代 `LoadHistoryMessages`，确保压缩后的会话重放准确。
  - TUI 在手动压缩期间阻塞用户输入，将 `agentStartMsg`/`compactionStartMsg` 合并为统一的 `agentStreamStartMsg`。


- **TUI 视口重写与 CJK 支持**
  - 使用 `bubbles/viewport` 和 `charmbracelet/x/ansi` 替换自定义 ANSI 解析和换行逻辑，修复快速流式输出时 CJK/ASCII 混合文本的字符交错问题。
  - Think 消息与 Assistant 消息现在使用独立的渲染路径。
  - 长路径和 URL 现在能正确按词换行，不会在 token 中间截断。
  - Markdown 渲染不再溢出视口宽度。
  - 新增 `renderutil` 工具包，包含混合 CJK/ASCII 换行、ANSI 序列完整性和完整文件渲染的全面测试覆盖。

- **Grep 工具输出限制**
  - `grep` 工具在流式输出时现在会限制输出大小，防止大型结果集消耗过多上下文。

### 🐛 Bug 修复

- **Google 工具结果分组**
  - 修复 Google/Gemini Provider 的工具结果分组逻辑，正确配对工具调用与其结果。

- **TUI Compact 命令**
  - `/compact` 命令现在立即触发压缩，不再等待下一个 Agent 轮次。

- **Agent 退出路径一致性**
  - 抽取 `agentEndEvent()` 辅助函数，消除 8 个退出路径中的重复事件发射代码。
  - 修复 Session 保存错误路径上缺失的 `EventAgentEnd` 事件。
  - 在 `ShouldStopAfterTurn` 路径中补充缺失的 `usage`/`contextUsage` 元数据。

### 🧪 测试

- 新增 `TestAgentFactorySubAgentsRespectPlanToolSetting` 测试，验证 `enablePlanTool` 设置正确传播到子 Agent 注册表。
- 新增 `TestAgentFactorySubAgentsRegisterSkillRef` 测试，验证配置了 Skills Manager 时子 Agent 继承 `skill_ref` 工具。
- 新增 `agentEndEvent` 一致性和 `ShouldStopAfterTurn` 元数据的测试。
- 新增 TUI 固定高度渲染、CJK 换行和 ANSI 完整性的全面测试。

---

## v0.1.38

### ✨ 新功能

- **自定义 Provider 模型自动回退（Fallback）**
  - 当显式指定了自定义 Provider（通过 CLI、Serve 或 Channels）但没有指定 Model ID 时，Factory 现在会自动回退并使用该 Provider 下的**首个可用模型**，而不是错误地采用 `settings.DefaultModel`（默认模型通常属于默认 Provider）。
  - 避免了在使用非默认 Provider 且未指定具体模型时，因加载了不匹配的全局默认模型而导致“未找到模型”的错误。

- **Channels 默认配置解析优化**
  - 优化了 Channels 的 `GetDefaultModel` 逻辑：当 `serve.json` 中配置了 `DefaultProvider` 但 `DefaultModel` 留空时，系统现在能正确返回空字符串，从而触发上述自定义 Provider 首选模型的回退逻辑，不再强行透传 `settings.json` 中的全局默认模型。

- **完善公开的 Agent SDK 包与示例代码**
  - 完整补全了公开 `agent` 包与底层实现之间的流事件字段桥接映射（支持 `Messages`、`TurnMessage`、`TurnToolResults`、`Message`、`ToolCall`、`ToolDiff`、`ToolError`、`PartialResult`、`Plan`、`Usage` 和 `ContextUsage`）。
  - 修复了因内部流事件特有类型（如 `StreamThinkSignature`）导致的公开 `StreamEventType` 枚举下标错位问题，实现了健壮的显式双向转换。
  - 实现了 `PublicProviderAdapter` 适配器，将内部 Provider 无缝桥接到公开 `agent.Provider` 接口，并在初始化时自动关联，完美规避了 Go 包循环导入问题。
  - 在顶层新增了 `example/` 目录，设计并编写了两个极具代表性的高阶演示程序（`simple_agent` 和 `custom_provider`）以及详尽的中英文双语 `README` 文档，直观演示了如何自定义 LLM 后端、挂载内置工具框架并启动流式 Agent。

### 🧪 测试

- 在 `internal/provider/factory_test.go` 中新增 `TestCreateFallbackToFirstModel` 测试，覆盖当模型 ID 为空时，自定义 Provider 和内置 Provider 自动回退到其首选模型的行为。
- 在 `internal/serve/channels/config_test.go` 中新增针对 `GetDefaultModel` 方法的测试用例，覆盖 Channels 配置中仅指定 `DefaultProvider` 时的行为。

---

## v0.1.37

### ✨ 新功能

- **Vertex AI API Key 认证支持**
  - 新增对 Google Vertex AI 使用 API key（通过 `x-goog-api-key` 请求头）直接认证的支持，无需强制要求使用 gcloud OAuth 凭证（`ya29.`）。
  - 当配置了 API key 时，默认 baseUrl 会自动路由到 `https://aiplatform.googleapis.com/v1/publishers/google/models`（无需传入 project/location 参数）。
  - 完美保持对现有 OAuth bearer token 的向下兼容。

### 🐛 Bug 修复

- **Google 工具思维签名（Thought Signatures）**
  - 正确提取并在工具调用中传递 Gemini 的思维/推理签名，避免签名丢失或不匹配的问题。

- **TUI 原始 Bash 输出保留**
  - 在 Bubble Tea TUI 中渲染 `bash` 工具执行结果时，完美保留 ANSI 转义着色和原始的空格/换行符，避免被 TUI 框架误附加斜体等全局样式。

---

## v0.1.36

### ✨ 新功能

- **Doctor 子命令** (`mothx doctor`)
  - 新增诊断命令，检查环境、配置、Provider、沙箱、MCP 服务器、Session、技能和上下文文件
  - 报告 OS/架构、Go 版本、Shell、Home/工作目录
  - 校验 settings、serve 和 MCP 配置文件，带解析检查
  - 列出已配置的 Provider（API key 脱敏显示）、模型及其上下文窗口/最大 token/推理标志
  - 检查 bwrap 沙箱可用性和版本
  - 展示 MCP 服务器、Session 数量、技能目录和已发现的上下文文件
  - 未配置的 Provider（无 API key）静默跳过

### 🐛 Bug 修复

- **TUI 会话状态**
  - 修复 `/clear` 未清理 transcript 渲染状态、工具结果、助手 Markdown 缓存、活动流索引、Plan 面板和工具详情 Modal 状态的问题，与会话切换保持一致
  - 抽取共享的 transcript/input 重置辅助函数，减少不同清理路径的行为差异

- **TUI 模式切换**
  - 使用 Tab 循环切换模式时，现在会先中止正在运行的请求，与 `/mode` 行为一致，避免审批/提问响应发送到旧 agent

- **TUI Question 工具**
  - 提问工具的数字选项现在会解析为对应的选项文本，不再把原始数字发回给模型
  - 清理提问状态时也会清空当前问题元数据

- **TUI 警告与详情 Modal**
  - TUI 现在会显示 Context 压力和预算压力事件
  - Ctrl+O 在没有可展示的会话详情时会提示用户，而不是打开空 Modal

- **Context Pressure 阈值比较**
  - 修复 Context Pressure 阈值比较时单位不一致的 bug：`Percent`（0-100）与 `threshold`（0-1）直接比较，导致仅 ~0.5% 使用率就触发警告而非预期的 55%
  - 修复 `InitChannelsConfig` 项目模板，显式写入 `context_pressure_threshold` 和 `budget_pressure_threshold` 默认值，避免序列化为 0 导致禁用

- **实时消息渲染**
  - 实时助手消息会将 fenced code block 按 Markdown 渲染，同时普通文本保留 plain-text wrapping 路径，避免中英文被异常拆词换行

- **模型校验与 Compaction 修复**
  - 在 `ChatParams` 中传递 `ModelID`，让 Provider 知晓当前活跃模型
  - 将模型信息透传到 compaction/summary 生成，避免静默回退到默认模型
  - 模型未找到时返回错误并列出可用模型列表，不再静默回退
  - 统一 factory、serve 和 TUI 的模型错误提示

- **Google/OpenAI 工具结果文本提取**
  - 修复 Google 和 OpenAI Provider 在工具结果使用富 `Contents` 块而非纯 `Content` 字符串时发送空内容的问题
  - Google Provider 新增 `googleToolResultText()` 从 `Contents` 块提取文本
  - 修复 OpenAI 富工具结果分支中 `responseToolOutput()` 的使用

### 🧪 测试

- 新增 `/clear` transcript 清理、提问状态跟踪、空详情 Modal、压力警告、实时代码块渲染和普通文本换行的回归测试
- 新增 agent 级集成测试（`TestToolResultIsIncludedInNextProviderTurn`），验证含富 `Contents` 块的工具结果能正确传递到下一轮 provider 调用
- 新增 Google 和 OpenAI Provider 从 `Contents` 块提取工具结果文本的单元测试

## v0.1.35

### 🐛 Bug 修复

- **TUI 打印顺序修复**
  - 将分散的 `go program.Println(...)` 协程替换为单一 drain 协程（`printCh`），防止在 Bubble Tea 无缓冲 channel 上发生消息交错
  - `flushPendingPrints` 改用 `tea.Sequence` 替代 `tea.Batch`，保持打印顺序

- **显示宽度准确性**
  - `truncate()` 改用 `lipgloss.Width` 替代字节长度计算，CJK 字符（2 格）和 ANSI 转义序列（0 格）在 TUI 网格中正确对齐
  - 工具详情 Modal 标题分隔线使用 `lipgloss.Width` 计算正确行宽

- **工具输出改进**
  - `ls` 工具结果在折叠视图中显示 compact 摘要（去除空行），与 `bash` 输出行为一致
  - 工具结果渲染对多行摘要使用换行分隔符，不再强制压缩到单行

### 🧪 测试

- 新增 `formatters_test.go`，覆盖 ASCII、CJK 及混合内容的显示宽度截断测试

## v0.1.34

### ✨ 新功能

- **Channels 远程 TUI 客户端**
  - 将纯文本 WebSocket 客户端替换为 serve WebSocket 通道的 Bubble Tea TUI
  - 通过 Glamour 实现 Markdown 渲染与语法高亮
  - 可滚动的工具详情 Modal（Ctrl+O）、审批提示（Enter/Esc）和 question 工具支持
  - Plan 更新展示、Context 压力/预算警告和请求计时器
  - 已完成消息输出到终端原生 scrollback
  - 支持斜杠命令（`/clear`、`/mode`、`/model`、`/compact`、`/help` 等）
  - 新增 `internal/serve/channels/remotetui` 包：`app.go`、`render.go`、`input.go`、`remote.go`、`agent_events.go`、`approval.go`、`commands.go`、`formatters.go`、`tool_modal.go`、`events.go`

- **WebSocket 协议增强**
  - 新增 `question_request` / `question_response` 事件，支持 Plan 模式下通过 WebSocket 使用 question 工具
  - 新增 `plan_update` 事件，携带结构化 plan 步骤数据
  - 新增 `compaction_start` / `compaction_end` 事件，展示上下文压缩进度
  - `connected` 事件新增 `model` 和 `work_dir` 元数据
  - `approval_request` 事件新增 `approval_tool` 和 `approval_args`，丰富客户端展示

- **Dispatcher 重构**
  - 将 `buildAgent()` 从 `runAgent()` 中提取，改善消息平台与 WebSocket 路径间的 agent 创建复用

- **Provider 自定义 Header**
  - 新增 `providers.<name>.headers`，支持为 provider 请求携带自定义 HTTP header
  - Header 值支持与 `apiKey` 相同的 `${ENV}` 和需显式开启的 `!cmd` 解析

### 🧪 测试

- 新增 WebSocket Serve 服务器测试，覆盖连接、认证、聊天、审批、提问和命令流程

## v0.1.33

### ✨ 新功能

- **多项目技能目录支持**
  - Skills 管理器现支持从项目根目录下的 `.skills/` 和 `skills/` 两个目录加载技能
  - 优先级顺序：`.skills/` > `skills/` > 全局技能目录
  - 新增 `NewManagerWithProjectDirs` 构造函数，接受按优先级排列的项目目录列表
  - 新增 `ProjectSkillDirs` 辅助函数，返回标准项目技能目录列表
  - 更新所有调用点：CLI、ACP、Serve、Channels
  - 新增多目录优先级和普通 `skills/` 目录加载的测试

## v0.1.32

### ✨ 新功能

- **工具系统完整性**
  - 补充所有已注册工具的完整文档：`jobs`、`kill`、`question`、`memory`、`cron` 及 MCP 动态工具
  - `jobs` 工具：列出并查看通过 `bash async=true` 启动的后台任务，支持清理已完成任务
  - `kill` 工具：通过 Job ID 终止正在运行的后台任务
  - `question` 工具：Plan 模式下 AI 可向用户提出多选问题以澄清需求
  - `memory` 工具（Channels）：通过 `memory.md` 实现跨会话持久记忆，支持 read/add/update/delete 操作
  - `cron` 工具（Channels/多 Agent）：通过子 Agent 执行定时后台任务，支持 `@daily`、`@weekly`、`@every N` 调度及单次执行
  - MCP 动态工具：来自 MCP 服务器的 tools/resources/prompts 在会话中自动发现和注册

- **Plan 模式提问工具**
  - 新增 `question` 工具，仅在 TUI + plan 模式下注册
  - AI 可向用户提出多选问题，用户选择预设选项或输入自定义答案
  - 用于在制定方案前澄清需求，形成更优质的计划
  - 通过 `QuestionHandler` 可选接口暴露（类型断言），不污染公共 `Agent` 接口

### 🐛 Bug 修复

- **Bash 工具输出安全**
  - 同步 bash 模式新增 1GB 输出限制，使用 `limitedBuffer` 防止无界 `bytes.Buffer` 导致 OOM

- **Channels `/compact` 命令**
  - 实现 Channels 消息模式下的 `/compact` 斜杠命令（之前是 TODO 桩）
  - 在 session 上设置 `ForceCompact` 标志，下次 agent 运行时消费以触发上下文压缩

- **Session 持久性**
  - `writeEntry` 写入后调用 `f.Sync()`，保证崩溃或断电后数据不丢失
  - 损坏的 session 行现在记录为 warning 并跳过，不再阻止 session 加载

- **Channels 审批竞态修复**
  - `ResolveApproval` 使用 `select` 发送，避免超时与审批竞态时写入已消费的 channel

- **子代理 Panic 日志**
  - `sendParentEvent` 在 recover 前记录 panic 值，便于诊断关闭 channel 的竞态

- **原子文件写入清理**
  - `writeFileAtomic` 移除 `defer os.Remove(tmpPath)`，改为各错误路径显式清理，避免成功后尝试删除已重命名的文件

- **Agent 循环检测可配置化**
  - `MaxConsecutiveNoText`（卡住检测阈值）可通过 `AgentLoopConfig` 配置（默认 95）
  - 修复错误消息中错误地将前后警告计数器相加的问题

- **Job Manager 自动清理**
  - `AddJob` 时自动 GC 30 分钟前完成的 job（每 5 分钟检查一次）

- **Cron 调度器错误日志**
  - `checkAndRun` 现在记录 store 错误，不再静默吞掉

- **TUI Bash 输出显示**
  - 压缩 bash 工具输出摘要，去除空行，避免 TUI 折叠视图中占用过高垂直空间

- **内嵌搜索工具**
  - 当当前架构没有内嵌 `rg` / `fd` 时，退回使用系统 `grep` / `find`

### 📦 分发

- 新增 Linux LoongArch64 (`loong64`) 构建与打包目标，包括 tarball、Debian 和 npm 包元数据

### ✅ 测试

- 新增 `limitedBuffer` 截断、`JobManager` GC、`writeFileAtomic` 清理、`sendParentEvent` panic 恢复、`MaxConsecutiveNoText` 可配置性、session fsync 持久性、损坏行容忍、`QuestionTool` 元数据/模式过滤/执行/错误处理的单元测试


## v0.1.31

### 🐛 Bug 修复

- **终端输入**
  - 输入框支持 Home/End 光标移动
  - 修复在权限审批提示中按 Esc 取消后，第一次回车提交的输入被吞掉的问题
  - 输入框支持 Up/Down 历史记录导航，并可反复上下选择历史输入

- **A2A 安全与可靠性**
  - A2A 默认监听地址从 `0.0.0.0` 改为 `127.0.0.1`
  - 为 `/a2a`、REST A2A 路由和 SSE 事件添加 Bearer token 认证，同时保持 Agent Card 公开
  - 将基于时间戳的 A2A task ID 替换为抗碰撞的随机 ID
  - A2A task store 读写改为使用 task 快照，避免外部意外修改共享状态

- **路径与 Session 安全**
  - 路径包含校验改为使用路径边界，而不是字符串前缀匹配
  - 禁止 context `extraFiles` 逃逸工作目录
  - 对 Channels session 路径组件进行安全编码，并在创建 session 时强制校验 `allowed_work_dirs`
  - 限制 session 删除只能删除配置 session 目录下的 `.db` 文件

- **认证、审批与资源限制**
  - Channels HTTP/WebSocket token 校验改为常量时间比较
  - Channels WebSocket 客户端改为通过 `Authorization: Bearer ...` 发送认证信息，不再放入 query string
  - ACP 权限请求超时后清理 pending 状态，并向调用方传播写入错误
  - 为 ACP、read 工具图片文件、微信响应和 cron A2A 响应增加大小限制
  - 为 cron A2A HTTP 请求增加超时

- **Memory、Context 与并发**
  - 为 memory store 操作增加锁
  - 修复 `memory.WriteAll()` 路径处理，并将 memory update/delete 限制在指定 section 内
  - Serve 在请求级 `temperature`/`top_p` 覆盖前克隆模型配置
  - Agent callback 使用 context/message 快照，避免共享引用
  - Cron job 状态变更通过 job store 串行化

- **配置与 Serve 加固**
  - `!command` API key 解析现在必须显式设置 `VIBECODING_ALLOW_SHELL_CONFIG=1`
  - 修复 Serve CORS，使其只回显被允许的请求 origin
  - Serve 在非 loopback 监听、`yolo` 模式且未开启认证时输出启动警告
  - 加固 platform home/shell fallback 行为

### 🧪 测试

- 增加 A2A 认证、task ID 唯一性、task 快照隔离和 working task message 持久化回归测试
- 增加路径逃逸、危险 session ID、memory section 操作、ACP 清理、CORS、UTF-8 截断和 shell-config opt-in 测试
- 已运行聚焦包测试，以及 A2A、agent、serve、cron 的 race 测试

### 📝 文档

- 更新 A2A、Channels、Serve、配置和安全文档，说明新的认证和加固行为

## v0.1.30

### ✨ 新功能

- **Provider 级 HTTP 代理**
  - 新增 `providers.<name>.httpProxy`，支持为不同 provider 配置不同 HTTP 代理
  - 未配置 `httpProxy` 时继续保留默认环境变量代理行为

- **Google Gemini 和 Vertex 厂商适配器**
  - 新增原生 `google-gemini` 和 `google-vertex` provider，使用 Google `streamGenerateContent`
  - 支持 Gemini API 和 Vertex AI 原生 Gemini 端点的 baseUrl 自动识别
  - 新增 Gemini API key 和 Vertex bearer token 的默认 Google provider 模板
  - 更新 provider 文档与识别测试覆盖

- **Hosted Web Search 工具**
  - 为 CLI 和 ACP 运行新增 `--web-search`
  - 新增顶层 `webSearch` 配置，包含 `enabled`、`provider`、`providerType` 和 `model`
  - 仅在启用时注册 hosted `web_search`，并与本地 function tools 保持隔离
  - 新增 OpenAI Responses API 映射到 `web_search`
  - 将 Responses web search 映射改为 provider-neutral 的 `web_search`，兼容 provider 不必命名为 `openai`
  - 新增 Anthropic Messages API 映射到 `web_search_20250305`
  - 将 `webSearch.model` 保留为 provider-neutral metadata，用于后续路由和成本展示扩展

- **默认 Provider 模板**
  - 新增 OpenAI、Anthropic 和 Xiaomi MiMo 默认 provider 配置
  - 保留 DeepSeek providers，并继续使用 `deepseek-openai` 作为默认 provider/model
  - 首次生成的 `settings.json` 现在包含默认关闭的 web search 配置，以及 OpenAI/Anthropic/Xiaomi provider 模板

### 🧪 测试

- 增加 OpenAI Responses 和 Anthropic Messages hosted web search 序列化测试
- 增加 web search 配置默认值、CLI flag 解析和 hosted tool metadata 传递测试
- 增加 macOS 默认配置目录解析测试

### 🐛 Bug 修复

- **macOS 配置目录**
  - 将 macOS 默认全局配置目录与 Linux 统一为 `~/.vibecoding`

- **发布版本号**
  - npm 和发行包版本检测默认不再附加 `dirty` 后缀
  - 将 npm package metadata 规范化为 `0.1.30`

## v0.1.29

### 🐛 Bug 修复

- **NPM 包装修复**
  - 修复 `npm/bin/mothx` 入口脚本，确保安装包正确附带可执行包装器
  - 调整 `build-npm.sh` 和 `build-npm-packages.sh` 保证包装器一致性

## v0.1.28

### ✨ 新功能

- **Per-Model 温度/Top-P 配置**
  - 为 `ModelConfig` 和 `Model` 新增 `temperature` 和 `top_p` 字段，支持逐模型参数调优
  - 在 OpenAI 和 Anthropic 提供商中打通，使用 `omitempty` — `nil` 表示使用 API 默认值
  - 在 provider factory、agent loop、ACP 模式中打通
  - Serve 模式支持请求级 `temperature`/`top_p` 覆盖（通过 `ChatParams`）
  - 未配置时完全省略参数（不会向 API 发送零值）

- **OpenAI Responses API 支持**
  - 新增独立的 OpenAI Responses provider 路径，通过 `api: "openai-responses"` 启用
  - 支持 Responses 流式输出、工具调用、reasoning summary 和 prompt cache 参数
  - 在 provider `responses` 配置中暴露 Responses 专用设置，默认启用 prompt cache
  - 新增模型兼容标志 `supportsPromptCacheKey` 和 `supportsReasoningSummary`

### 🧪 测试

- 提升 OpenAI Responses API 和 Anthropic 请求解析相关测试覆盖
- 将 Anthropic 测试改为内存 HTTP mock，避免依赖本地端口监听

### 📝 文档

- 更新 `AGENTS.md` 版本至 v0.1.28

## v0.1.27

### ✨ 新功能

- **Serve 模式** (`mothx serve`)
  - 新增消息平台网关模式，支持微信、飞书和 WebSocket
  - 持久化 per-user session，`/new` 时自动归档
  - 默认 `yolo` 模式，适合无人值守场景
  - 智能审批分级策略（low/medium/high 风险等级）
  - 用户白名单访问控制
  - WebSocket 流式推送：text_delta/think_delta/tool_call/tool_result/tool_diff/usage/done

- **A2A 协议** (`mothx a2a`)
  - 新增 Agent-to-Agent 协议服务器（JSON-RPC 2.0 over HTTP + SSE 流式）
  - 独立模式：`mothx a2a start`（端口 8093）
  - Agent Card：`/.well-known/agent.json`
  - Task 生命周期：submitted → working → completed/failed/canceled
  - REST 端点：`/a2a/send`、`/a2a/task`、`/a2a/task/cancel`、`/a2a/events`
  - **A2A Client**：`mothx a2a send <message>` 向其他 A2A Server 发送任务
  - **A2A 发现**：`mothx a2a discover <url>` 获取远程 Agent Card
  - **A2A 调度**：Cron 任务支持 `--a2a-target` 参数，定时向 A2A Server 发送任务

- **A2A Master 模式** (`--enable-a2a-master`)
  - 通过 `a2a-list.json` 配置多个远程 A2A Agent
  - 注册 `a2a_dispatch` tool，LLM 可自动向远程 agent 分发任务
  - 支持全局（`~/.vibecoding/a2a-list.json`）和项目级（`.vibe/a2a-list.json`）配置
  - `--init-a2a-master-config` 生成示例配置文件
  - 默认关闭，需显式启用

- **A2A 配置初始化**
  - `mothx a2a --init-a2a-config` 生成 `a2a.json` 配置模板
  - `mothx --init-serve` 生成 `serve.json` 配置模板（已有）
  - `mothx --init-a2a-master-config` 生成 `a2a-list.json` 配置模板
  - 所有 `--init-*` 支持 `--force` 覆盖已存在的文件

- **场景演示文档**
  - 新增 `docs/scenarios.md`（中英文），覆盖 9 种实际使用场景
  - 涵盖：日常编码、CI 集成、多 Agent、VS Code ACP、A2A 服务器、
    A2A Master 跨机器调度、Serve HTTP 网关、Channels 消息平台、组合模式

- **文档全面更新**
  - `architecture.md`：补全全部模块（a2a/acp/serve/mcp/memory/messaging/vendored）
  - `tools.md`：新增 `a2a_dispatch` 和 `skill_ref` 工具文档
  - `cli-reference.md`：新增 `--enable-a2a-master`、`--init-a2a-master-config`、
    `--init-serve`、`--force`、`a2a` 子命令文档
  - `README.md`：架构图补全、新增运行模式总览

- **压力系统**
  - Context Pressure：55% context 使用率时触发 `EventContextPressure`（可通过 `context_pressure_threshold` 配置）
  - Budget Pressure：剩余 20% 迭代时触发 `EventBudgetPressure`（可通过 `budget_pressure_threshold` 配置）
  - 一次性触发：每个阈值越界只触发一次，非每轮触发
  - 消息平台通过进度回调接收压力警告

- **智能审批（分级策略）**
  - low 风险：自动批准
  - medium 风险：自动批准 + 通知用户
  - high 风险（WebSocket）：发送 `approval_request`，等待用户 `approval_response`（5 分钟超时）
  - high 风险（消息平台）：自动拒绝 + 通知用户
  - 命令风险分类：基于 bash 命令模式的 low/medium/high 分级

- **Provider/Model 配置**
  - `serve.json` 新增 `default_provider` / `default_model`（覆盖 `settings.json`）
  - `mothx serve` 新增 `-p`/`--provider` 和 `-m`/`--model` CLI 标志
  - 优先级：CLI 标志 > `serve.json` > `settings.json`

- **多 Agent 模式** (`--multi-agent`)
  - 启用子 Agent 工具（spawn/status/send/destroy）
  - 通过 `serve.json` 的 `multi_agent` 字段或 `--multi-agent` CLI 标志配置

- **Sandbox 模式** (`--sandbox`)
  - 可选 bwrap 沙箱隔离（默认关闭）
  - 通过 `serve.json` 的 `sandbox` 字段或 `--sandbox` CLI 标志配置

- **MCP 工具继承**
  - Channels 自动加载全局/项目 `mcp.json` 中的 MCP 服务器
  - MCP 工具按 session 注册，session 移除时自动关闭连接

- **消息平台进度事件推送**
  - agent 执行过程中实时向微信/飞书推送工具执行进度
  - 格式：`[tool]: args ✅/❌`（工具）、`💭 ...`（思考过程）
  - agent 完成后发送完整总结

- **memory 工具**
  - `memory` 工具支持 read/add/update/delete 操作
  - section 级操作（User Profile、Working Memory、Lessons Learned）
  - 默认写入 `.vibe/memory.md`（项目目录）
  - 查找优先级：`memory.path` 配置 → `.vibe/memory.md` → `<GLOBAL_DIR>/memory.md`
  - `/api/memory` HTTP 端点（GET/PUT）用于 memory 访问

- **Serve 通道管理**
  - `mothx serve` — 启动统一 API、Web UI 和消息通道运行时
  - `mothx serve init-config` — 生成 `serve.json`
  - Web UI 和 serve API 管理通道状态、会话、memory、webhook 和 cron 任务
  - `a2a start/stop/status/card` — A2A 服务器管理

### 📝 变更

- 微信 iLink 协议实现，零外部依赖（5 个文件：types/protocol/auth/crypto/wechat）
- 飞书 Bot 使用官方 SDK + WebSocket 长连接
- Shell Hooks 支持 pre/post tool call 外部脚本（JSON stdin/stdout）
- Webhook 入站路由，支持 HMAC-SHA256 签名验证
- WebSocket 使用 `golang.org/x/net/websocket`（标准库兼容）
- Serve 运行时进程生命周期管理

### 🐛 问题修复

- **NPM 安装包修复**
  - 修复发布流水线，确保 `vibecoding-installer` 始终包含可执行入口 `bin/mothx`。
  - 新增 `scripts/npm-installer-wrapper.js` 作为统一的 wrapper 逻辑源，并被 `scripts/build-npm.sh`
    与 `scripts/build-npm-packages.sh` 复用，避免实现分叉。
  - 调整 `npm/.npmignore` 与 `npm/bin` 的处理方式，避免误打包非发布文件，并通过 `files` 字段显式声明要发布内容。

- **Channels Webhook 投递与过滤**
  - 当 webhook 路由无法识别事件类型时，除非显式允许 `*`，否则按不匹配处理。
  - 为 webhook 路由新增 `delivery_target`，让微信/飞书投递拥有明确接收者。
  - 路由列表和配置模板会在存在投递目标时一并展示。

- **OpenAI Responses thinking 映射**
  - 将 `--thinking xhigh` 在 OpenAI Responses API 中映射为 `reasoning.effort: "high"`。

### 🧪 测试

- 将 webhook router 测试改为等待 handler 完成，去掉 `time.Sleep` 带来的竞态和不稳定。
- 增加无法推断事件类型时的 webhook 拒收测试。
- 增加 webhook delivery target 相关测试覆盖。

## v0.1.26

### ✨ 新功能

- **Serve 模式** (`mothx serve`)
  - 新增 HTTP 服务，对外暴露标准 OpenAI Chat Completions API (`/v1/chat/completions`、`/v1/models`、`/health`)
  - 任何兼容 OpenAI SDK 的客户端（Cursor、Continue、Open WebUI、Python SDK 等）可直接接入
  - 完整支持 Streaming (SSE) 和 Non-streaming 响应
  - 后端由 MothX agent 循环驱动，tool 执行对调用方透明

- **多 Session 支持**
  - 内置 `SessionPool` 支持并发 session，每个 session 拥有独立的 agent、工具和消息历史
  - 通过请求体中的 `x_session_id` 关联 session，未指定时自动创建
  - 可配置空闲超时 (`session.idleTimeoutSeconds`) 和最大 session 数 (`session.maxSessions`)

- **Serve Sub-Agent 支持**
  - 可选 `enableSubAgents` 配置，在 serve 模式下启用多 Agent 编排
  - 复用现有 `AgentFactory` / `AgentManager` / 子Agent 工具，无需改动核心 agent 逻辑

- **Bearer Token 认证**
  - 通过 `serve.json` 的 `auth.enabled` 和 `auth.tokens` 列表配置
  - 默认关闭；`/health` 端点始终不需认证

- **API 指令系统 (Slash Commands)**
  - `/clear`、`/mode`、`/model`、`/models`、`/sessions`、`/compact`、`/status`、`/skill`、`/skills`、`/help`
  - 当最后一条用户消息以 `/` 开头时触发，在 serve HTTP 层直接处理，不调用 LLM
  - 响应使用标准 OpenAI 格式，附加 `x_command` 扩展字段

- **Tool 可见性配置** (`toolVisibility.mode`)
  - `"content"` (默认): streaming 时通过 `content` 字段发送 tool 状态文本
  - `"sse_event"`: 通过扩展 SSE event 发送，适合自定义客户端
  - `"none"`: 完全透明，客户端只见最终文本

- **System Prompt 处理策略** (`systemPromptMode`)
  - `"append"` (默认): 客户端 system message 追加到内置 system prompt 末尾
  - `"ignore"`: 完全忽略客户端 system message

- **安全: allowedWorkDirs 白名单**
  - 请求级 `x_working_dir` 的目录白名单，支持路径分隔符感知的前缀匹配
  - 三层安全模型: L1 认证 + L2 目录管控 + L3 沙箱 (bwrap)

- **Serve Sandbox 支持**
  - 通过 `serve.json` 的 `sandbox.enabled` / `sandbox.level` 或 `--sandbox` flag 配置
  - 细节配置（allowedRead、deniedPaths 等）继承 `settings.json`

- **Serve 配置文件** (`serve.json`)
  - 独立配置文件，位于 `~/.vibecoding/serve.json`
  - 覆盖: 监听地址、认证、模式、沙箱、工作目录、目录白名单、session 管理、CORS、tool 可见性、system prompt 策略、请求超时、并发限制、日志
  - `mothx --init-serve` 生成配置模板；`--force` 强制覆盖

- **请求超时与并发控制**
  - `requestTimeoutSeconds` (默认 1800s)；streaming 有数据流动不超时
  - `maxConcurrentRequests` (默认 0 = 不限制)

### 📝 文档

- 新增 API 服务设计方案，包含完整架构、API 设计、安全模型和实现计划
- 更新 `AGENTS.md` 版本标注

## v0.1.25

### ✨ 新功能

- **多 Agent 模式**
  - 在 CLI、TUI、ACP 模式中新增可选的 `--multi-agent` 支持
  - 新增 `AgentManager`、`EventRouter` 和每个 Agent 独立的 registry，隔离工具、job manager、session、messages 与 context
  - 新增 `subagent_spawn`、`subagent_status`、`subagent_send`、`subagent_destroy` 工具，用于派生后台子任务
  - 新增多 Agent system prompt 指引，并限制子 Agent 继续派生子 Agent

- **Cron 定时任务**
  - 新增 `internal/cron`，支持 cron store 持久化与调度器测试覆盖
  - 在多 Agent TUI 工作流中新增 `/cron` 命令入口

- **Provider 厂商适配层**
  - 新增 `internal/provider/vendor*.go` 厂商适配注册机制
  - 将 provider/model 创建逻辑统一到 `internal/provider/factory`
  - 新增 DeepSeek、Xiaomi、Kimi、MiniMax、Seed、Qianfan、Bailian、Gitee、OpenRouter、Together、Groq、Fireworks、OpenAI、Anthropic 等厂商识别
  - 保持现有 provider 配置格式不变，同时支持厂商默认值和通用 OpenAI/Anthropic 兼容 fallback
  - 新增模型 `compat` 处理，覆盖 thinking 格式、reasoning effort、max token 字段、自适应 Anthropic thinking，以及 DeepSeek/Xiaomi assistant `reasoning_content`

### 🐛 问题修复

- session 首次 append 时自动初始化，避免子 Agent 写入 session 前必须显式初始化
- 修复子 Agent 测试中的后台运行清理顺序，确保临时目录删除前已等待并销毁派生 Agent
- 在 provider 创建逻辑迁移到共享 factory 后，保留 ACP Anthropic cache-control 行为

### 📝 文档

- 更新 `AGENTS.md`，补充 provider factory 与 vendor adapter 工作约定
- 将多 Agent 实施 checklist 更新为已落地架构/状态说明
- 删除已过时的根目录 `todo.md`

### 🧪 测试

- 新增 provider vendor 解析、provider factory 创建、OpenAI/Anthropic compat、多 Agent manager/router/sub-agent 流程、cron 存储/调度、session 自动初始化等测试覆盖
- 已通过 `make test`（`go test -v -race ./...`）

---

## v0.1.24

### ✨ 新功能

- **API 重试与指数退避**
  - 对暂时性错误（5xx、网络故障、速率限制）在初始 HTTP 连接阶段自动重试
  - 指数退避策略：`baseDelay × 2^attempt`，上限 30 秒
  - 不会重试：用户中止（`context.Canceled`）、4xx 客户端错误、流传输中途失败
  - 通过 `retry` 配置项（`maxRetries`、`baseDelay`、`maxDelay`）灵活调整
  - Agent 将重试事件作为状态更新透出到 TUI 和 print 模式
  - ACP 模式同样接收重试配置

### 🐛 问题修复

- **Anthropic `cache_control` 改为显式启用**
  - 默认关闭 `cache_control`（此前会根据官方 API base URL 自动启用）
  - 需在 provider 配置中显式设置 `cacheControl: true` 才能启用 prompt 缓存
  - ACP provider 创建时显式为 Anthropic 启用 `cache_control`

- **Anthropic Tool Result 分组**
  - 修复连续 `toolResult` 消息未合并为单条 `user` 消息的问题
  - Anthropic API 要求前一轮 `tool_use` 对应的所有 `tool_result` 块在后续内容之前集中出现
  - 工具结果中的图片块现在会在同一消息中追加到所有结果块之后
  
- **Agent 纯工具循环告警顺序**
  - 将无文本输出的工具循环告警改为在 tool result 追加之后再注入
  - 保持 assistant -> toolResult -> warning 的消息顺序，确保 provider 与 session transcript 都合法
  - 告警消息现在也会持久化写入 session 存储

### 📝 文档

- **配置文档全面重写**
  - 补充缺失配置项：`cacheControl`、空闲压缩、完整沙箱字段（`bwrapPath`、`allowedRead`、`allowedWrite`、`deniedPaths`、`passEnv`、`tmpSize`）、`shellPath`、`shellCommandPrefix`、`sessionDir`、`skillsDir`、`theme`、`retry`
  - 记录 shell 命令格式的 `apiKey`（`!cmd`），支持密码管理器集成
  - 修正密钥解析顺序：优先使用配置中的 `apiKey`，其次使用推导的环境变量
  - 更新 macOS 配置路径文档
  - 新增顶层字段参考表及所有默认值
  - 新增各平台沙箱路径与环境变量默认值
  - 改进示例：Claude provider `cacheControl`、空闲压缩、项目级覆盖、自定义沙箱路径

### 🧪 测试

- 新增重试测试，覆盖 `IsRetryable`、`RetryDelay` 和 `FormatRetryMessage`
- 新增 Anthropic provider 测试，覆盖连续 tool result 分组
- 新增回归测试，覆盖 tool result 之后的纯工具循环告警插入位置

---

## v0.1.23

### 🛠 改进

- **DeepSeek Thinking 格式**
  - 新增 `thinkingFormat: "deepseek"`，用于 DeepSeek 推理请求
  - OpenAI 兼容请求现在会发送 `thinking: {type: "enabled"}` 和 `reasoning_effort`
  - Anthropic 兼容请求现在会发送 `thinking: {type: "enabled"}` 和 `output_config.effort`
  - 保留 `thinkingFormat: "xiaomi"` 作为旧的 thinking-only 格式

### 🧪 测试

- 新增 provider 测试，覆盖 OpenAI 与 Anthropic 兼容请求下的 `deepseek` thinking 格式

### 📝 文档

- 更新 `anthropic-api` skill 与配置文档中关于 `thinkingFormat` 选项的说明

---

## v0.1.22

### ✨ 新功能

- **CLI/TUI MCP 自动加载**
  - CLI/TUI 启动时现在会加载全局与项目 `mcp.json`，连接已配置的 MCP 服务器，并在 agent 工具列表冻结前注册 MCP 工具

### 🐛 问题修复

- **Markdown 渲染样式**
  - 将 CLI print 模式和 TUI 的 Markdown 渲染从 Glamour 自动样式检测改为固定 `dark` 样式，提升不同终端中的显示一致性

### 🧪 测试

- 新增 MCP 配置加载测试，覆盖模板占位服务器过滤

### 🛠 改进

- **共享 MCP 运行时**
  - 将 MCP 连接与工具注册从 ACP 私有实现提取为共享运行时，ACP 与普通 CLI/TUI 会话复用同一套逻辑
  - 自动启动加载时会忽略 starter 模板中的占位 MCP 服务器

---

## v0.1.21

### ✨ 新功能

- **Plan/Apply 工作流**
  - 新增内置 `plan` 工具，用结构化任务计划表达 `pending`、`running`、`done` 和 `failed` 步骤状态
  - TUI 现在会展示当前任务计划，并把计划更新记录到对话历史中
  - Print 模式和 ACP 现在也会透出计划更新，支持非交互和编辑器客户端流程

- **Apply 确认**
  - 新增 `approval.confirmBeforeWrite`，用于在 Agent 模式下要求 `write` 和 `edit` 执行前审批
  - 新生成的默认配置会启用写入/编辑确认
  - TUI 审批提示会用字节数摘要写入内容，避免直接展示完整文件内容

- **MCP 配置命令**
  - 新增 `/init_mcp`，支持创建项目/全局 `mcp.json`，并提供 `basic`/`full` 模板及 `--force` 覆盖
  - 新增 `/mcps`，用于列出全局与项目 `mcp.json` 中的 MCP 服务器
  - MCP 配置改为独立 `mcp.json`（不与 `settings.json` 混用）

### 🧪 测试

- 新增 `plan` 工具和 write/edit 审批门控测试覆盖
- 新增基于 HTTP 的 MCP 集成测试，覆盖 tool/resource/prompt 注册与回调链路
- 新增基于 SSE 的 MCP 集成测试，覆盖流通知回调与 message endpoint 请求/响应链路

### 🛠 改进

- **ACP MCP 健壮性增强**
  - 新增 `http` 和 `sse` MCP 传输支持（保留现有 `stdio`）
  - 为 MCP 初始化与工具发现增加超时控制，避免 ACP 会话长时间挂起
  - 为 `tools/list` 增加分页拉取与页数上限保护
  - 新增 MCP `resources/*` 与 `prompts/*` 发现和工具注册
  - 增加 MCP 服务器重名检测与 MCP 工具名去重注册
  - 增加 MCP 入站请求/通知处理（`ping`、progress/logging/cancel 通知）
  - 新增入站 `sampling/createMessage` 到当前 ACP provider/model 的桥接
  - 收紧关闭/错误传播行为

---

## v0.1.20

### ✨ 新功能

- **结构化文件变更报告**
  - `write` 和 `edit` 现在会在工具结果中附带结构化文件 diff 元数据
  - TUI 工具详情中展示完整 unified diff，折叠工具行保留简洁的 `+N -N` 摘要
  - Print 模式现在会为非交互运行输出清晰的文件变更摘要
  - ACP 工具更新会在 raw output 中包含 diff 元数据，方便兼容客户端使用

### 🧪 测试

- 新增 `write` 和 `edit` 结构化 diff 元数据测试覆盖

---

## v0.1.19

### ✨ 新功能

- **TUI 工具详情 Modal**
  - 将 `Ctrl+O` 切换展开替换为可滚动的全屏 modal overlay，展示所有工具调用及结果
  - 支持 PgUp/PgDn、Up/Down、Home/End 导航；Esc/Ctrl+O/q 关闭
  - 工具标题现在显示文件路径；移除了工具参数中的内容截断
  - Write 工具结果在摘要行显示 diff 信息
  - Modal 打开时屏蔽键盘输入，防止误操作

- **Write 工具 Diff 摘要**
  - `write` 工具现在在覆盖文件时基于 LCS 算法计算行级 diff
  - 在工具结果中返回结构化 diff 信息（`+N -N` 及行范围）
  - 对超大文件（>20 万行对）跳过 diff 计算，避免内存压力

### 🛠 改进

- **沙箱后端统一 Shell 参数**
  - 所有沙箱后端（`none`、`mac`、`windows`）现在统一使用 `platform.ShellArgs()` 构造 cmd.exe/PowerShell 参数
  - 修复沙箱模式下 Windows cmd.exe 和 PowerShell 命令执行问题
  - `ShellArgs` 现在在匹配前将 shell 名称转为小写

### 🧪 测试

- 新增 `TestNoneSandboxWrapCommandUsesPlatformShellArgs`，覆盖 cmd.exe 和 PowerShell 参数生成

---

## v0.1.18

### 🐛 问题修复

- **TUI Nil 指针 panic**
  - 修复 `printMessageOnce` 在 `printedMessageIdx` map 未初始化时导致的 nil 指针 panic
  - 添加 nil 检查，确保在消息打印逻辑中安全访问 map

- **工具执行前提交流**
  - 添加 `commitActiveStream()` 方法，用于在工具执行前将流式内容（thinking 和 assistant 消息）刷新到输出
  - 现在在 `EventToolCall` 和 `EventToolApprovalRequest` 处理前正确提交活跃的流
  - 确保在工具运行或请求审批时能看到 thinking 和部分 assistant 响应

### 🧪 测试

- 新增 `TestHandleAgentEventCommitsStreamBeforeApproval` 回归测试，覆盖流提交顺序

---

## v0.1.17

### 🛠 改进

- **TUI 原生滚动历史**
  - 重构 TUI 历史渲染：已完成消息会输出到终端原生 scrollback，而不是固定高度 viewport
  - 移除虚拟滚动条与鼠标捕获方案，鼠标滚轮现在使用终端自身的历史滚动行为
  - 保留实时流式内容、输入框、footer、上下文/缓存状态以及工具输出控制

- **TUI 请求计时器**
  - 响应运行期间显示本次请求耗时
  - 请求完成后在 footer 保留上一次请求耗时

- **事件循环解耦**
  - 新增共享的 agent event 消费辅助逻辑
  - 将 TUI 的 agent event bridge 从主 app 文件拆出，并让 CLI print 模式复用同一套事件消费逻辑

- **Windows 控制台兼容性**
  - 在可用时启用 Windows Virtual Terminal 控制台模式，改善 Windows 10 PowerShell 下的显示兼容性

### 🐛 问题修复

- 修复 TUI 启动时在 Bubble Tea 开始消费消息前打印初始/会话历史导致的卡死问题
- 修复 `go test -race` 发现的 agent 消息历史数据竞争
- 修复 mock provider 在 context 已取消时未稳定返回取消错误的问题

### 🧪 测试

- 全量 `make test` 已通过 race detection
- 新增 TUI 启动历史打印不阻塞的回归测试
- 增强受限环境下依赖本地 HTTP listener 或默认 home 目录会话路径的测试稳定性

---

## v0.1.16

### 🛠 改进

- **通过 ID 或路径打开会话**
  - 新增 `OpenByPathOrID` 函数，支持通过文件路径或会话 ID 打开会话
  - `OpenByID` 现在支持前缀匹配，并具备歧义检测
  - `ContinueRecent` 在创建新会话时立即初始化，确保可直接写入消息

- **会话保存错误处理**
  - `AppendMessage` 和 `AppendCompaction` 现在会向调用方返回错误
  - Agent 循环将会话保存失败作为 `EventError` 上报，不再静默丢弃

- **内嵌工具测试守卫**
  - Makefile `test` 目标现在依赖 `prepare-vendored` 和新增的 `test-vendored` 检查
  - 若当前平台缺少 `rg`/`fd` 二进制文件，测试会提前失败并给出明确提示

### 🧪 测试

- 新增 CLI flag 解析测试，覆盖 root 和 ACP 子命令
- 新增配置合并测试，覆盖项目级覆盖和环境变量
- 新增会话测试，覆盖 `OpenByPathOrID`、前缀歧义、损坏行和父链追踪

---

## v0.1.15

### 🐛 问题修复

- **内嵌搜索工具可用性**
  - 修复 `grep` 和 `find`：当内嵌的 `rg` / `fd` 尚未释放到本地时，会按需准备二进制文件，而不是直接失败
  - 为已释放的内嵌二进制补齐可执行权限，避免复用时出现 `permission denied` 错误

- **Bash 工具结果处理**
  - 修复 bash 工具返回内容，稳定输出 stdout、stderr、工作目录和退出码等结构化信息
  - 将命令非零退出保留为正常工具结果，并通过明确的 `exit_code` 字段表达，而不是混入传输级错误
  - 统一将空 stdout/stderr 渲染为 `(no output)`，便于下游稳定处理

---

## v0.1.14

### 🐛 问题修复

- **继续会话上下文注入（`-c`）**
  - 修复 TUI 状态耦合问题：继续会话时可能只显示历史记录，但后续提问未将历史真正注入模型上下文
  - 将会话历史状态拆分为“UI 展示标记”和“Agent 注入标记”，确保恢复会话后可持续携带上下文
  - 在 agent 重建场景（中止/模式切换/模型切换/技能切换/会话切换）统一重置历史注入状态
  - 补充 `EventStatus` 与 `EventMessageStart` 的 TUI 事件处理，确保状态/警告消息稳定渲染

### 🧪 测试

- 新增回归测试覆盖：
  - UI 历史已加载时的历史注入
  - 继续会话真实启动时序（`Init()` 先加载历史，再处理后续输入）

---

## v0.1.13

### 🐛 问题修复

- **流式事件与工具调用健壮性**
  - 保留 TUI 事件监听器中的 agent 事件，避免流式过程中丢失 done/error/status 处理
  - 为 Anthropic 增加 thinking signature 的流式接收与多轮回放支持，并将 SSE `error` 事件正确上报为流错误
  - 当 OpenAI 兼容 provider 在流式工具调用中省略 ID 时，自动生成回退 ID，并在 agent 循环中增加额外防御性回退

- **沙箱环境继承**
  - 修复 `none` 沙箱执行未继承父进程环境的问题，包括 `$HOME` 等环境变量
  - 明确 bubblewrap 环境变量覆盖逻辑，使实现与实际运行行为一致

### 🛠 改进

- **内嵌工具构建流程**
  - 围绕 `prepare-vendored` 统一构建与发包流程
  - 移除旧的 `vendored-tools` 发布步骤，并废弃过时的提取辅助脚本

- **文档站点布局**
  - 扩大文档首页内容区宽度，提升大屏阅读体验

- **包元数据**
  - 更新 npm 安装器相关包版本

### 📖 文档

- 更新 README 与文档首页，突出更安全的审批处理、统一缓存指标和一致的 provider 调试行为
- 精简仓库内 agent 使用说明 `AGENTS.md`

### 🧪 测试

- 为 bash 工具补充仅 stdout、仅 stderr、无输出、非零退出码等输出场景覆盖
- 为 TUI 增加状态/警告渲染与 done/error 事件透传的回归测试
- 为缺失 ID 的 OpenAI 流式工具调用增加回归测试

---

## v0.1.12

### 🐛 问题修复

- **统一缓存命中率语义**
  - 将缓存命中率计算恢复为基于完整 prompt 输入足迹（`CacheRead / TotalInputTokens()`）
  - 让 CLI print 模式的 token 显示与 TUI 的缓存感知总量保持一致
  - 更新 Anthropic 缓存测试与通用 provider usage 测试，使其与统一定义对齐

- **非交互与 YOLO 流程中的审批安全性**
  - 让 `bashBlacklist` 在审批检查中真正生效，且优先级高于 `bashWhitelist`
  - 在 `yolo` 模式下，命中黑名单的 bash 命令仍然要求审批
  - `--print` 模式遇到本应需要用户确认的命令时，改为直接报错退出，而不是自动批准

### 🛠 改进

- **调试输出一致性**
  - `--debug` 现在会同时启用 provider 级请求/响应调试输出
  - ACP 模式下也采用相同行为

- **跨平台路径处理**
  - 将 `.skills` 路径构造从字符串拼接改为 `filepath.Join(...)`

### 📖 文档

- 更新 CLI 参考文档，说明更严格的 `--print` 行为与 debug 输出行为
- 更新配置文档，说明审批优先级与 `VIBECODING_DEBUG`
- 更新根 README 与文档首页，突出更安全的审批处理、统一缓存指标和 provider 调试行为

### 🧪 测试

- 新增白名单/黑名单及 `yolo` 模式下的审批行为测试
- 新增 print 模式中需审批工具调用的回归测试
- 扩展 cache 相关 provider 测试，覆盖统一后的缓存命中率定义

---

## v0.1.11

### 🛠 改进

- **命令结构重构**
  - 将根命令创建提取为独立函数，提升可测试性
  - 新增命令初始化和配置的单元测试
  - 提高代码模块化和可维护性

### 📖 文档

- **许可证与文档更新**
  - 新增 MIT 许可证文件
  - 新增中文 README（README_zh.md），提升中文用户体验
  - 更新 npm 包版本

---

## v0.1.10

### ✨ 新功能

- **ACP 支持文档**
  - 在 README 中添加 ACP（Agent Client Protocol）支持文档
  - MothX 可作为 ACP stdio Agent 运行，用于编辑器集成
  - 兼容 VS Code、Zed 和 JetBrains IDE（IntelliJ IDEA/WebStorm），通过 ACP 兼容插件接入

### 📖 文档

- 更新主 README.md 添加 ACP 支持特性
- 更新英文 README 添加功能特性部分
- 更新中文 README 添加功能特性部分

---

## v0.1.9

### 🐛 问题修复

- **TUI 延迟渲染协程安全**
  - 修复 `scheduleRender` 从后台协程直接调用 `updateViewportContent` 而未归队到 Bubble Tea UI 协程的问题
  - 新增 `renderRequestMsg` 类型和 `program.Send()` 方法，确保 UI 更新正确归队
  - 新增 `program *tea.Program` 字段和 `SetProgram()` 方法支持延迟 UI 调度

### 🛠 改进

- **TUI 中止时清空输入队列**
  - 手动中止和模式切换时清空输入队列并重置输入状态
  - 防止缓冲按键在中止后继续执行

- **助手消息槽位预留**
  - 新增 `EventTurnStart` 处理，在文本增量到达前预留显示槽位
  - 防止工具输出在流式传输过程中改变助手消息索引
  - 在 `updateViewportContent` 中增加空原始 markdown 检查

- **工具提示片段优化**
  - 为 `read`、`ls`、`grep`、`find` 工具描述添加 "(preferred for ...)" 提示
  - 调整工具注册顺序：只读工具优先注册在 write/edit/bash 之前

### 🧪 测试

- 新增 `TestHandleAgentEventReservesAssistantSlotBeforeTextDelta` 测试
- 新增 `TestAbortClearsQueuedInput` 测试

---

## v0.1.8

### 🐛 问题修复

- **缓存感知的 Token 计算修复**
  - 修复 Anthropic `TotalTokens` 计算未包含 `CacheRead` 和 `CacheWrite` 的问题
  - 为 `Usage` 结构体添加 `PromptTokens()` 和 `TotalInputTokens()` 辅助方法
  - 更新 `CacheInfo()` 使用 `TotalInputTokens()` 作为分母，确保缓存命中率准确
  - 更新 TUI 显示正确的 token 计数（包含缓存 token）

### 🧪 测试

- 添加 `PromptTokens()` 和 `TotalInputTokens()` 辅助方法的综合测试
- 更新 Anthropic provider 测试以验证 `TotalTokens`

---

## v0.1.7

### 🐛 问题修复

- **Anthropic Provider Tool Use 序列化**
  - 修复 `tool_use` 内容块在 tool 无参数时缺少 `input` 字段的问题
  - 将 `Input` 字段从 `map[string]interface{}` 改为 `*map[string]interface{}`，使 `omitempty` 仅检查指针是否为 nil，而非空 map
  - 修复使用小米 MiMo 等 Anthropic 兼容端点时的 API 错误

---

## v0.1.6

### ✨ 新功能

- **会话管理命令**
  - 新增 `/sessions` 命令，用于浏览和管理项目会话
  - 支持列出、切换、清除和删除会话
  - 显示会话详情，包括文件路径和消息数量

### 🐛 问题修复

- **沙箱初始化**
  - 修复沙箱初始化验证和 bwrap 多架构兼容性问题
  - 改进沙箱设置的错误处理

### 📖 文档

- 更新 AGENTS.md 中的当前版本信息
- 格式化 Go 代码以保持一致性

---

## v0.1.5

### ✨ 新功能

- **DeepSeek V4 默认模型**
  - 更新默认模型规格为 DeepSeek V4（Flash 和 Pro）
  - 100 万上下文窗口，最高 38.4 万最大输出 token
- **安装脚本改进**
  - 安装完成后显示配置目录路径

### 🐛 问题修复

- **Windows IME 支持**
  - 修复 Windows 终端的 IME（中日韩输入法）支持
  - 修复 Windows 上的 shell 命令解析
  - 新增配置加载诊断信息，便于排查问题
- **Musl Deb 包**
  - 修复 musl deb 包使用无效 dpkg 架构名的问题

### 🛠 改进

- **配置简化**
  - 移除 `auth.json` 支持 — 所有凭据统一使用 `settings.json`
  - 更简洁的配置路径，单一数据源

### 📖 文档

- 明确说明 OpenAI/Anthropic 兼容 API 服务也受支持
- 从文档和安装脚本中移除所有 `auth.json` 引用
- 新增 Windows `%APPDATA%` 路径的详细示例
- 清晰区分 Windows 与 Linux/macOS 的配置路径

---

## v0.1.4

### ✨ 新功能

- **Linux musl 构建支持**
  - 新增 `make build-linux-musl` 目标，静态链接 musl 二进制文件（amd64 + aarch64）
  - 通过 `dist-tarball` 和 `dist` 目标生成 musl tarball 包
  - 通过 `dist-deb` 目标生成 musl Debian 包（amd64-musl / arm64-musl）
  - npm 包：`vibecoding-installer-linux-musl-x64` 和 `vibecoding-installer-linux-musl-arm64`
  - npm 使用 `libc` 字段实现 musl/glibc 正确解析（npm >=9.4）
  - postinstall.js 自动检测 Linux 上的 musl 与 glibc

---

## v0.1.3

### ✨ 新功能

- **版本规则**
  - 新增版本号管理规则：版本号采用十进制进位（如 v0.1.9 -> v0.2.0）
  - 明确 changelog 编写规则：只在 docs/en/changelog.md 和 docs/zh/changelog.md 中编写
  - 不创建单独的 release notes 文件

---

## v0.1.2

### ✨ 新功能

- **Prompt Cache 优化**
  - 实现了基于 LLM_Agent_Cache.md 策略的提示缓存优化
  - 跨多轮对话缓存系统提示和静态上下文
  - 通过重用缓存 token 减少 API 成本

- **TUI Markdown 语法高亮**
  - TUI 中的助手消息现在支持 markdown 语法高亮
  - 代码块、标题和格式化内容有视觉区分
  - 提升 LLM 响应的可读性

### 🐛 问题修复

- **安全与正确性**
  - 解决了关键的安全、竞态条件和正确性问题
  - 修复了代码库中的高、中严重性正确性问题
  - 移除了死代码，提高了整体代码正确性

- **TUI 稳定性**
  - 修复了在不支持的 stdin 上 `clearStdin` 阻塞导致的 TUI 启动挂起
  - 修复了 ANSI 转义码在前缀检查中导致的 TUI 助手消息渲染损坏

### 🛠 改进

- **代码质量**
  - 修复了代码库中剩余的中等严重性问题
  - 更新了 npm 包版本

---

## v0.1.1

### ✨ 新功能

- **缓存命中率显示**
  - 状态栏现在显示所有轮次的累计缓存命中百分比
  - 缓存命中率 ≥ 50% 时高亮显示，便于快速识别
  - 每轮 token 使用行新增缓存读写数量显示

- **代理兼容性**
  - 支持在 `message_delta` 而非 `message_start` 中发送 usage 字段的代理
  - 支持将 usage 拆分到多个 SSE chunk 的 OpenAI 代理（每个字段取首次出现的值）
  - 修复 print 模式 token 汇总行 `$` 前缺少空格的问题

### 🛠 改进

- **代码质量**
  - 提取 `Usage.CacheInfo()` 消除 3 处重复的缓存显示逻辑
  - npm 包版本号改为 `v` 前缀格式（如 `v0.1.1`）
  - 统一所有 npm package.json 的 JSON 格式

### 🧪 测试

- 新增 37 个单元测试覆盖 `CacheInfo()`、`formatCachePercent()` 和 `renderFooter()` 缓存部分
- 新增 12 个 httptest 集成测试覆盖 Anthropic 和 OpenAI SSE 缓存 token 解析

---

## v0.1.0

### ✨ 新功能

- **小米 MiMo thinking 格式支持**
  - 新增 `thinkingFormat` 配置选项，支持小米 MiMo API 格式
  - OpenAI provider: 小米端点使用 `thinking: {type: "enabled"}` 格式
  - Anthropic provider: 小米端点省略 `budget_tokens`
  - URL 自动检测：未设置 `thinkingFormat` 时自动检测 `xiaomimimo` 端点
  - 调试日志：通过 `VIBECODING_DEBUG` 环境变量启用

### 🛠 改进

- **配置灵活性**
  - `thinkingFormat` 从配置传递到 provider，不再仅依赖 URL 检测
  - Anthropic `budget_tokens` 从必需改为可选（指针类型 + `omitempty`）

---

## v0.0.9

### ✨ 新功能

- **工具图像支持**
  - `read` 工具现在支持读取图像文件（PNG、JPEG、GIF、WebP）
  - 图像以 base64 编码数据和 MIME 类型信息返回
  - LLM 现在可以分析和理解图像内容
  - 支持格式：`.png`、`.jpg`、`.jpeg`、`.gif`、`.webp`

- **富内容工具结果**
  - 新的 `ToolResult` 结构体支持纯文本和富内容块
  - 工具现在可以在单个结果中返回文本 + 图像
  - 新增工厂函数：`NewTextToolResult()` 和 `NewImageToolResult()`

- **模型切换**
  - `/model <id>` 命令允许在交互模式下切换模型
  - `/model` 不带参数显示当前模型和可用选项
  - 切换模型时自动重置 Agent

- **增强的帮助系统**
  - `/help` 命令现在显示详细的命令说明
  - 新增键盘快捷键参考（Tab、Esc、Ctrl+O、PgUp/PgDn）

### 🛠 改进

- **上下文 Token 估算**
  - 修复了同时存在 `Content` 和 `Contents` 时的重复计算问题
  - 图像 token 估算为每张图约 1200 token

- **提供商消息转换**
  - OpenAI：工具结果中的图像作为补充用户消息发送
  - Anthropic：图像作为单独的用户消息与 tool_result 一起发送

### 🧪 测试

- 新增 `TestReadToolImage` 测试用例验证图像读取功能
- 所有工具测试已更新为新的 `ToolResult` 返回类型

---

## v0.0.8

### ✨ 新功能

- **NPM 多架构分包优化**
  - 将 npm 包从单包全平台（~60MB）拆分为 6 个平台独立包（每个 ~10MB）
  - 用户安装时只下载当前平台的二进制文件，体积减少 83%
  - 利用 npm `optionalDependencies` + `os`/`cpu` 字段自动匹配平台
  - 主包 `vibecoding-installer` 仅 ~2KB，通过 `postinstall` 链接正确的平台包

### 🛠 改进

- **构建系统**
  - 新增 `scripts/build-npm-packages.sh` 生成平台独立 npm 包
  - 新增 `make npm-packages`、`make npm-pack`、`make npm-publish-all` 目标
  - `sync-npm-version.sh` 同步更新所有平台包版本

---

## v0.0.7

### ✨ 新功能

- **跨平台沙箱支持**
  - 沙箱现在除 Linux 外还支持 macOS 和 Windows
  - macOS 使用 `sandbox-exec` 进行进程隔离
  - Windows 使用受限进程创建，禁止网络访问
  - 自动选择平台特定的沙箱实现

- **仓库重命名**
  - 模块路径更名为 `github.com/oschina/mothx`
  - 所有导入、文档和脚本已同步更新

### 🛠 改进

- **平台特定进程处理**
  - 将 `SysProcAttr` 配置提取到构建标签文件（`bash_unix.go`、`bash_windows.go`）
  - 后台子进程清理现在在所有平台上正常工作
  - `Setpgid` 仅在 Unix 系统上设置；Windows 使用 `CREATE_NEW_PROCESS_GROUP`

### 📖 文档

- 更新所有 GitHub URL 至新仓库地址
- 新增 v0.0.6 和 v0.0.7 发布说明

---

## v0.0.6

### 🛠 改进

- **Bash 工具可靠性**
  - 修复后台子进程挂起问题
  - 添加 `WaitDelay` 防止 shell 无限等待后台子进程
  - 正确处理 `exec.ErrWaitDelay` 错误

- **NPM 安装**
  - 新增 npm 包，支持通过 `npm install -g vibecoding-installer` 安装
  - `postinstall` 时自动下载二进制文件

### 📖 文档

- 新增 npm 安装说明
- 移除 docs 根目录下冗余的 markdown 文件
- 新增 v0.0.5 更新日志

---

## v0.0.5

### ✨ 新功能

- **非 root 安装**
  - `install.sh` 现在支持无需 root 或 sudo 权限安装
  - 自动检测可写安装目录：优先使用 `/usr/local/bin`，若不可写则回退到 `~/.vibecoding/bin`
  - 移除所有 `sudo` 调用 — 用户级安装不再需要提升权限

- **自动 PATH 配置**
  - 自动检测用户 shell（bash、zsh、fish）并在相应配置文件中配置 PATH
  - 支持 `.bashrc`、`.bash_profile`、`.zshrc`、`.zshenv`、`config.fish` 和 `.profile`
  - 若 PATH 条目已存在则跳过配置（避免重复）
  - Fish shell 使用 `set -gx PATH` 语法；bash/zsh 使用 `export PATH=...`

### 🛠 改进

- **环境变量**
  - `INSTALL_DIR` — 覆盖安装目录（不变）
  - `AUTO_SETUP_PATH=0` — 禁用自动 PATH 配置
  - 更好的权限问题错误提示

- **安装体验**
  - 开始时显示安装目录和 PATH 自动配置状态
  - 更清晰的彩色状态消息输出

### 📖 文档

- 新增 v0.0.5 发布说明

---

## v0.0.4

### ✨ 新功能

- **Agent 模式审批机制**
  - Agent 模式下执行 bash 命令需要用户审批
  - 支持 `bashWhitelist` 配置，白名单中的命令自动批准
  - 支持 `bashBlacklist` 配置，黑名单中的命令始终需要审批
  - TUI 中显示审批提示，用户输入 `y`/`yes` 或 `n`/`no` 响应
  - 审批请求支持 `abort` 取消

- **模式权限矩阵**
  - Plan 模式: 只读工具 (read, grep, find, ls)
  - Agent 模式: 读写自动执行，bash 需审批
  - YOLO 模式: 所有工具自动执行
  - 更新系统提示词，明确每个模式的权限

### 🛠 改进

- **默认审批白名单**
  - 默认白名单: `go`, `make`, `git`, `npm`, `yarn`, `node`, `python`, `pip`
  - 可在 `settings.json` 中自定义

- **模式切换反馈**
  - 切换模式时显示详细权限说明
  - `/mode` 命令显示当前模式的完整权限列表

### 📖 文档

- 新增审批配置章节
- 更新安全文档，说明审批机制
- 新增 v0.0.4 发布说明

---

## v0.0.3

### ✨ 新功能

- **会话历史加载**
  - 继续或打开会话时显示会话信息（文件路径和消息数量）
  - 在 TUI 中加载并显示历史会话消息
  - 将历史消息加载到 Agent 上下文中以保持连续性
  - 中止时重置 Agent 以确保下次请求状态干净

### 🛠 改进

- **构建与分发系统**
  - 重构 Makefile，按平台划分构建和分发目标
  - 新增 `dist-linux`、`dist-darwin`、`dist-windows` 目标
  - 新增 `build-zip.sh` 用于 Windows zip 打包
  - 新增 `checksums` 目标用于发布校验
  - 更新 `build-deb.sh` 和 `build-tarball.sh` 支持全平台

### 📖 文档

- 文档网站右上角新增 GitHub 仓库跳转按钮
- 新增 v0.0.2 更新日志

---

## v0.0.2

### ✨ 新功能

- **一键安装脚本**
  - `install.sh` 适用于 Linux/macOS，自动从 GitHub Releases 下载
  - `install.ps1` 适用于 Windows PowerShell，支持通过 `VIBECODING_INSTALL_DIR` 自定义安装目录
  - 两个脚本均可自动检测平台/架构、校验完整性并配置 PATH

- **文档站重新设计**
  - 采用 Google Material Design 风格重新设计
  - 默认语言改为英文
  - 新增 Hash 路由，方便文档分享（如 `#/en/README`、`#/zh/configuration`）
  - 头部和 README 新增 Logo

- **品牌素材**
  - 新增 `docs/assets/icon.svg`（512×512）用于打包
  - 新增 `docs/assets/mothx.png` 用于 README 和小尺寸显示
  - 简洁专业的石板色调设计

- **构建系统**
  - 新增 `make build-windows` 目标（amd64 + arm64）
  - 新增 `make build-linux` 和 `make build-darwin` 目标
  - 更新 `make build-all` 使用平台专用目标

- **文档**
  - 新增 `docs/en/skills.md` 技能系统文档
  - 更新 README 和快速入门中的安装说明

### 🐛 问题修复

- 将素材移至 `docs/assets/` 以支持 GitHub Pages 部署

---

**完整变更日志**: https://gitee.com/oschina/mothx/compare/v0.1.26...v0.1.27

