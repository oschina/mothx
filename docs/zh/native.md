# MothX Native 桌面客户端

MothX Native 是 MothX 的**主力桌面客户端**。它是用
[MyGo](https://github.com/egoist/mygo) 的 `ui` 包编写的纯 Go 应用：所有控件都由
应用自绘——没有 HTML、没有 JavaScript、没有 webview、没有 Electron。
它是**纯 ACP（Agent Client Protocol）客户端**：通过 stdio
启动 `mothx acp` 子进程，使用 ACP v1（newline-delimited JSON-RPC 2.0）与增量
`mothx.dev` 扩展通信。会话、运行、设置、供应商、技能、知识库与全部管理面都由
Runtime 持有；Native 只做投影。

> **状态：** Native 是主要的桌面客户端。版本 tag 的发布页自动发布 Native 桌面产物。


## 消息通道

打开「设置 → 消息通道」配置微信、飞书或 QQ。先配置模型，再保存渠道工作目录和凭据，点击「应用已保存配置」启动渠道服务并启用设置。「启动服务」「停止服务」和「刷新状态」用于控制、查看 ACP 子进程内的渠道服务。关闭 Native 后该服务停止。

微信和 QQ 可点击「扫码连接」显示二维码，再点击「刷新扫码状态」查看手机确认结果。登录成功后服务端保存凭据并启用渠道，点击「刷新状态」检查传输连接。已有凭据以「已配置」状态显示。投递列表显示失败操作，并支持重试符合条件的暂时性失败。

运行时通过 `manageChannels` 公布配置能力、`manageQQChannel` 公布 QQ 配置能力、`manageChannelRuntime` 公布服务控制能力。全部操作使用现有 ACP 连接上的 `mothx/manage/channels/*` 协议。

## 安装

从发布页下载对应平台产物（`mothx-native-<版本>-<平台>-<架构>`）：

- **Linux amd64：** 裸二进制、`.deb`、`.tar.gz` 或 `PKGBUILD`。
- **macOS universal：** `.dmg`。
- **Windows amd64：** 便携 `.exe` 或 `-setup.exe` 安装包。

Native 需要一个 `mothx` 运行时二进制。解析顺序：启动参数 `--mothx-bin`、
设置 → 运行时中持久化的选择、`MOTHX_BIN`、内置运行时、`PATH`、仓库 `../bin/mothx`
开发回退。持久化选择只是客户端外壳的启动状态，绝不写入
`settings.json`/`serve.json`。所选二进制启动或初始化失败时，Native 会自动
回退到之前的选择。

首次检出仓库后，在仓库根目录依次运行 `make ui-install` 和 `make ui-build`，
构建运行时内嵌的 Web UI。

```sh
make native-install      # 安装客户端和配套运行时
make native-build        # native/build/ 下的 stripped 二进制
make native-dist         # 当前平台打包
make native-dist-linux   # linux/amd64（deb、tar.gz、PKGBUILD）
make native-dist-darwin  # darwin/universal
make native-dist-windows # windows/amd64
```

`make native-install` 将 `mothx-native` 安装到 `go env GOBIN` 返回的目录
（默认 `$GOPATH/bin`），将配套运行时安装到该目录下的 `<os>-<arch>/bin/`。
将 Go 可执行文件目录加入 `PATH` 后，运行 `mothx-native` 即可启动。

## 功能一览

- **任务：** 项目/最近/未归类侧栏与会话菜单、cursor 分页、置顶、项目分组、
  重命名、Fork、删除、改工作目录。侧栏搜索时会实时高亮会话标题和项目名中的匹配文字。
  会话历史支持分页和范围筛选，点击「搜索」后会高亮标题、工作区、供应商和模型中的匹配文字。
- **聊天**支持流式 Markdown。连续的思考和工具调用可折叠成一条摘要，实时预览
  最新思考，有计时数据时显示思考耗时。展开后可按顺序查看各步骤。选中回复或展开的
  思考文字，右键选择「引用到输入框」，即可将选区以 Markdown 引用的形式加入当前草稿。
  回复和展开的思考中，链接带有下划线，行内代码两侧留有空白。工具标题或制品文件名
  显示不全时，悬停可查看全文。
  聊天中还可查看含输入、diff 和输出的工具卡、计划卡与计划进度侧栏
  （含 Runtime 提供的计划标题和备注）、带截止
  时间的内联审批/提问卡（多 property elicitation form 按 schema 每 property
  渲染一个字段，按 property 名 keyed content 应答）、内联子代理生命周期卡与
  头部运行中/总数计数、结构化错误卡、内联图片、制品预览/保存、完整转录复制
  与导出。
- **输入区：** 模式、供应商/模型/思考级别选择（带能力徽标）、主角团绑定
  （替换非空绑定会 fork）、沙箱/浏览器/Web 搜索能力、附件（工作区内文件走
  link，工作区外文件与剪贴板图片内嵌）、斜杠指令、带最近目录历史的工作区菜单。
  将文件拖到输入框上方，看到「松开以添加附件」后松手，文件就会加入草稿。
  附件名显示不全时，悬停可查看完整名称。
  斜杠指令可在对话中直接输入：`/browser [on|off|status]` 与
  `/subagent [on|off|status]` 开关会话能力，`/esm` 创建、查看或控制 ESM 目标
  （`/esm <目标>`、`/esm edit <目标>`、`/esm pause`、`/esm resume`、
  `/esm clear`、`/esm guide <文本>`）。指令由 Runtime 与共享 ESM 核心执行，
  Native 只渲染结果；运行中的会话不允许暂停、恢复或清除 ESM 目标。
- **页面：** 技能（指令卡 + SkillHub 市场）、自动化（cron）、资料库（知识库
  状态），均带页面级管理对话框。
- **设置：** 完整的管理面——应用默认、供应商、MCP、技能、
  SkillHub、主角团、环境变量、消息通道 + 投递、记忆、定时任务、
  serve、知识库、统计——以及本地外观（主题、语言、首页预设/Logo/背景，背景
  可选全应用或仅首页作用域）、运行时（连接、doctor、日志、二进制选择）、关于。
  在「外观」的「首页背景」中，将不透明度和亮度设为 100%、模糊设为 0，可保留原图颜色和细节。
  降低不透明度会透出主题底色，亮度和模糊可单独调节。
- **协作：** 隔离 git worktree 与只读子代理名册/转录。
- **外壳：** 深/浅/跟随系统主题、中英文界面、Toast、按会话缓存后台运行、
  后台审批待处理徽标。

新进程的首个草稿获得私有 `~/MothX/mothx_projects_*`
quick-start 目录；显式选择过的目录只作为选择器历史被记住。**新任务**草稿不
继承目录：创建任务时外壳会询问一次，发送时若仍未设置会再问一次（取消则保留
草稿）。在目录存在之前，供应商/模型菜单直接从供应商目录
投影（`draft-config-options` 需要 cwd）。两者都属于
`native-preferences.json` 中的展示状态（主题、语言、首页外观、运行时二进制、
目录历史）——绝不是会话或配置权威。

能力门控面板的行为不变：面板缺失说明运行时没有声明对应能力键——应更新
运行时二进制，而不是外壳。

## 故障排查

- **Linux：** Native 自绘窗口，但仍需要显示服务器（X11/Wayland）。无显示器
  主机请使用 TUI 或 `mothx serve` + Web UI。
- **运行时无法启动：** 在设置 → 运行时查看解析到的二进制与来源；自定义
  二进制切换失败会自动回滚。
- **审批/提问一直不结束：** Runtime 决策超时
  （`MOTHX_ACP_PERMISSION_TIMEOUT` / `MOTHX_ACP_QUESTION_TIMEOUT`）不变；
  无法恢复的 pending decision 由 Runtime 终止化。

## 开发

```sh
make native-dev    # 从源码运行
make native-test   # 转录 reducer + 无头 UI 测试
make native-vet    # go vet + MyGo 生命周期/goroutine 检查
```

无头 tester 离线渲染全部页面；英文扫描对任何未翻译中文 UI 直接失败，像素
探针固定背景图层顺序。
## 代码结构

`native/main.go` 只是入口。实现位于私有 `internal/` 包：`internal/acp`
（stdio JSON-RPC 传输与 wire payload）、`internal/i18n`、`internal/icons`、
`internal/kit`（共享配色/控件），以及 `internal/feature/*` 下按 Runtime 管理
业务拆分的包（供应商、技能、SkillHub、MCP、知识库、主角团、定时任务、通道、
环境变量、记忆、统计、Serve、ACP 工作器）。`internal/desktop` 是组合外壳，
负责应用生命周期、会话/运行状态、转录/输入区、任务树、历史、worktree、协作
与页面布局。其实现按关注点拆分到 `app_*.go`（状态/生命周期、连接、会话目录与
流程、输入区、决策、设置）与 `view_*.go`（根视图、窗口装饰、侧栏、页面、聊天、
转录、消息卡片、输入区）；alias 文件只保留外壳的薄业务词汇，
`internal/feature/hosttest` 为各业务包 guard 测试提供共享 fake Host。业务包不得
反向 import 外壳；外壳实现各业务包声明的窄 `Host` 接口。
