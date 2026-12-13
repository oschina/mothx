# Go 依赖版本更新调研

2026-12-13，对根模块 `go.mod` 与 `native/go.mod` 做了一次依赖更新盘点。调研只读，未修改任何依赖或源码。

## 调研方法与局限

- 版本可用性：`go list -m -u all`（root 与 native 各一次），走本地代理 `https_proxy=http://127.0.0.1:7890`。
- 漏洞比对：把两个模块的全部依赖版本批量提交到 OSV（`/v1/querybatch`），再逐条取修复版本。没有安装 `govulncheck`，因此**没有做调用链可达性证明**，只按 `go list -deps ./...` 判断"是否被 import"做粗筛。
- 变更内容：上游 release notes、CHANGELOG（bun）与 GitHub compare 提交列表。
- 结论中的"可达/不可达"仅表示包是否进入构建依赖图，不代表漏洞一定可触发。

## 版本盘点

根模块 25 个直接依赖中 15 个有更新；`cobra v1.10.2`、`rivo/uniseg v0.4.7`、`conpty v0.1.4`、`modernc.org/sqlite v1.64.0` 以及四个 `startvibecoding/*` 自研包已是最新。

| 直接依赖 | 当前 | 可升级 | 主要价值 |
| --- | --- | --- | --- |
| golang.org/x/net | v0.55.0 | v0.65.0 | 安全（`x/net/html` 可达） |
| golang.org/x/image | v0.41.0 | v0.49.0 | 安全（webp/vp8 可达） |
| golang.org/x/text | v0.37.0 | v0.45.0 | 安全 |
| x/sys / x/term / x/mod / x/sync | 0.49 / 0.43 / 0.42 / 0.24 | 0.51 / 0.49 / 0.44 / 0.25 | 常规维护 |
| larksuite/oapi-sdk-go/v3 | v3.9.3 | v3.14.0 | 安全 + 大量修复与新能力 |
| dop251/goja | v0.0.0-20260806115107 | v0.0.0-20261212152308 | 安全 + 241 个提交 |
| uptrace/bun（含 sqlitedialect） | v1.2.15 | v1.3.0 | 安全 + 修复，含破坏性变更 |
| charmbracelet/bubbletea | v1.3.4 | v1.3.11 | 死锁 / 竞态 / 丢输出修复 |
| charmbracelet/x/ansi | v0.10.2 | v0.12.0 | 性能 + 解析加固 |
| spf13/pflag | v1.0.9 | v1.1.0 | 兼容性修复，有破坏风险 |
| creack/pty | v1.1.17 | v1.1.24 | 常规维护 |
| charmbracelet/bubbles | v0.21.0 | v1.0.1 | 几乎无变化 |
| charmbracelet/lipgloss | v1.1.1-0.20250404203927 | v1.1.1 | 零收益 |

间接依赖中值得注意的：`dlclark/regexp2/v2` 2.5.2→2.14.0、`charmbracelet/colorprofile` 0.2.3-pre→0.4.3、`x/cellbuf` 0.0.13→0.0.15、`mattn/go-runewidth` 0.0.17→0.0.33、`lucasb-eyer/go-colorful` 1.3.0→1.4.1、`modernc.org/libc` 1.80.1→1.83.2、`modernc.org/memory` 1.12.1→1.13.2。

native 模块：`egoist/mygo v1.0.0-beta.12` 已是最新；间接依赖可升 `purego` 0.11.1→0.11.3、`klauspost/compress` 1.18.6→1.20.5、`ProtonMail/go-crypto` 1.4.1→1.5.2、`cloudflare/circl` 1.6.2→1.6.5、`ulikunitz/xz` 0.5.15→0.5.18，以及 x/crypto、x/image、x/net、x/sys、x/term、x/text 一整套。

## 安全收益

按"是否进入构建依赖图"过滤后，真正需要关注的是下面这些。

- **Go 工具链本身**：本机 `go1.27.0`，`go.mod` 声明 `go 1.27.0`（native 声明 `go 1.27.4`）。1.27.2 与 1.27.5 修掉了 net/http HTTP/2 的一批问题：Trailer 头导致的服务端内存耗尽、HPACK 编码器竞态导致的服务端崩溃、初始窗口反复变更导致的 CPU 消耗、IDNA 处理耗 CPU、ReverseProxy 转发大量 trailer 耗 CPU。serve 模式直接对外提供 HTTP，**升到 go1.27.5 的收益大于任何单个库**。
- **golang.org/x/image → 0.49**：0.42 修 32 位平台解码大 WEBP 的 panic，0.43 修 VP8 alpha 通道尺寸不匹配与 tiff 越界，0.45 修 VP8L 解码的内存暴涨。仓库确实 import 了 `x/image/webp`、`vp8`、`vp8l`、`draw`、`riff`。
- **golang.org/x/net → 0.65**：0.62 修 `x/net/html` 合并文本节点的二次复杂度与 raw text 渲染时的祖先命名空间检查，0.57 修 idna 对纯 ASCII Punycode 标签的拒绝，0.56 修 dnsmessage 解析非法 SVCB/HTTPS 记录的 panic。仓库 import 了 `x/net/html` 与 `x/net/websocket`。
- **golang.org/x/text → 0.45**：0.39 修非法输入导致的死循环，0.41 修 `secure/precis` 解析构造输入的 panic。
- **uptrace/bun → 1.3.0**：修"行注释 + 负数"的 SQL 注入（CVE-2024-44906 类）、含 NUL 字节的字符串改为 fail-closed、pgdriver 校验服务端证书；1.2.16 另修一处 SQL 注入。`internal/dao` 全部是手写查询，直接相关。
- **larksuite → 3.14.0**：`enforce configured webhook verification tokens`（强制校验配置的 webhook 令牌）、token 缓存按 app secret 隔离、WS 客户端多处 data race 修复。飞书 channel 直接受益。
- **dop251/goja**：修 detached TypedArray 缓冲区的越界访问，以及 32 位平台上 TypedArray / DataView 构造函数的整数溢出。
- **不可达项**：`yuin/goldmark` 的 XSS（GO-2026-5320）与 `golang.org/x/crypto` 的一批告警未进入构建依赖图，可忽略。
- **native 侧**：`klauspost/compress`（s2 越界读、两块帧 panic）与 `cloudflare/circl`（secp384r1 CombinedMult 计算错误）有修复，但目前不在 native 的构建依赖图里，属于模块图卫生，优先级低。

## 稳定性与正确性

- **bubbletea 1.3.4 → 1.3.11**：`p.Wait()` / `p.Kill()` 的死锁与竞态、ctx cancel 期间的消息处理死锁、`tea.Exec` 恢复后输出丢失、嵌套 Sequence / Batch 的 panic、Windows 下 F1–F20 识别、renderer 光标复位、setWindowTitle / windowSize 事件处理。TUI 是重度使用方，这批升级能减少偶发卡死与丢输出。
- **larksuite**：WS 客户端生命周期可取消、连接写有界、静默断连检测、保留生命周期回调与错误契约、OAuth 错误细节保留。
- **goja**（241 个提交）：大量规范一致性修复，包括 `JSON.parse` 大数溢出、`toPrecision` / `toExponential` 舍进位、`Date.parse` 越界日期、`setUTCMilliseconds` 纪元前计算、sticky + unicode 正则空匹配、BigInt `asIntN` / `asUintN`、TypedArray `set` / `at` / `with` 的取值顺序、解构与 for-of let 语法、VM suspend/resume 后栈引用失效。
- **regexp2 2.5.2 → 2.14.0**：修 prefix analyzer 与 required-landmark 搜索**漏掉合法匹配**（正确性问题）、`\G`、RTL replace / split、替换计数为 0 时保留输入、超时后刷新 deadline。
- **bun**：`RunInTx` 传递事务上下文、Clone 复制执行状态与 `whereHasOr`、soft-delete 与 WhereOr 组合时补括号、JSON 扫描到不可寻址值时返回错误而非 panic、map 列类型解析、m2m BasePKs 解析。
- **x/ansi**：`DecodeSequence` 参数收集加界（防内存放大）、颜色函数的 nil 保护、kitty `Options.Quite` 拼写修复。
- **pflag**：Go 1.24 兼容修复、bool 帮助语法、错误改为结构体。

## 性能优化

- **x/ansi**：以 `displaywidth` 取代 `uniseg`、逐 codepoint 测量 wcwidth、按需加载 unicode 表、解析器缓冲降到 4KB。TUI 中 `xansi.Truncate` 出现 26 处、`xansi.StringWidth` 13 处，属于渲染热点。
- **regexp2**：replace 与全 ASCII 匹配大幅优化、减少 rune 转换与各匹配路径的分配、按需加载 unicode 表以降低启动开销。
- **bun**：对带前缀的列名记忆化 `LookupField`。
- **goja**：asciiString / unicodeString 免装箱、BigInt `asIntN` 避免按 bits 分配大数组。
- **modernc libc / memory**：SQLite 驱动底层改进，需与 sqlite 成对升级。

## 新能力

- **larksuite**：content v2 支持、registration app addons（含 preset flag）、动态 webhook 凭据 provider、WS 连接 host 与 handshake header、ClientAssertion（ISV 应用）认证、显式 OAuth audience、VC v1 模型与 bot API 刷新。
- **x/ansi**：OSC 7577 程序恢复协议、OSC 99 桌面通知、OSC 7501、URxvt 扩展、kitty ChunkFormatter。
- **bun**：Go 1.27 标准库 `uuid.UUID` 支持、Tuple / List、materialized CTE、SortDir 类型。

## 风险与破坏性变更

1. **bun 1.3.0 是破坏性版本**。`Limit` / `Offset` / `Count` / `ScanAndCount` 的参数与返回值由 `int` 改为 `int64`；含 NUL 字节的字符串从静默截断改为报错；`Migrations.Discover` 遇到重复 migration ID 直接报错。仓库中 `internal/dao` 约 16 处传入变量（`session.go:423/426/465/468/663/668/673/680/688`、`stats.go:144`、`delivery.go:271`、`esm_guidance.go:37`、`knowledge_bases.go:423`、`response.go:150/238`、`run.go:99`）需要改为 `int64`——好在是编译期报错，不会漏改。migration ID 唯一性需要顺带核查。
2. **pflag 1.1.0** 官方说明"可能存在非预期的破坏"，稳妥做法是先上 v1.0.10。
3. **x/ansi 0.11 / 0.12 有常量重命名**（`UnderlineStyle` → `Underline`、`SlowBlink` → `Blink`、常量前缀化）。本仓库只使用了 `Truncate` / `StringWidth` / `Strip` / `Wrap` / `Hardwrap`，编译面安全；**真正的风险是宽度算法变化**（CJK / emoji 宽度、grapheme 判定）会改变 TUI 的换行与截断结果，需要回归验证，尤其是中文路径截断相关场景。
4. **modernc libc 与 sqlite 必须成对升级**，单独升 libc 可能破坏 sqlite 1.64.0 的构建。
5. **charmbracelet v1 已整体标记 deprecated**，官方指向 `charm.land/*/v2`（bubbletea v2.3.0、bubbles v2.2.2、lipgloss v2.1.1 均已正式发布）。这是 API 级迁移，建议单独立项，不要混进本轮小版本升级。
6. **bubbles v1.0.1 与 lipgloss v1.1.1 收益接近零**：bubbles v1.0.0 自述为 honorary release；lipgloss 从当前伪版本到 v1.1.1 只多一个"弃用旧模块路径"的文档提交。

## 建议的分批顺序

- **P0（安全、低风险）**：Go 工具链升至 1.27.5；x/net、x/image、x/text、x/sys、x/term、x/mod、x/sync；larksuite 3.14.0；goja 最新伪版本。
- **P1（稳定性）**：bubbletea 1.3.11；x/ansi 0.12.0（配 TUI 渲染回归）；regexp2 2.14.0；pflag 先试 1.0.10。
- **P2（数据库）**：bun 1.3.0 + DAO `int64` 改造 + migration ID 核查 + `internal/dao` / `internal/session` 全量测试。
- **P3（native）**：purego、klauspost/compress、circl、go-crypto、xz 与 x/* 同步；mygo 无更新。
- **P4（长期）**：charm.land v2 迁移评估。

升级落地时按 AGENTS.md §7 的要求跑最小相关检查：涉及生产构造、Run 持久化、DAO 访问等边界时跑 `go test ./internal/architecture`；涉及 native 时跑 `make native-test`、`make native-vet`。

## 实施结果（2026-12-13）

按 P0→P3 顺序完成升级，未提交 git。工作区改动：根与 native 的 `go.mod`/`go.sum`，`internal/dao` 9 个文件的 `int64` 适配，`internal/db/db.go` 的方言接入，以及新增的 `internal/db/dialect.go`、`internal/db/dialect_test.go`。

### 实装版本

| 依赖 | 升级后 |
| --- | --- |
| Go 工具链 | 1.27.5（根与 native 的 `go` 指令同步） |
| golang.org/x/net / image / text / sys / term / mod | 0.65.0 / 0.49.0 / 0.45.0 / 0.51.0 / 0.49.0 / 0.44.0 |
| larksuite/oapi-sdk-go/v3 | 3.14.0 |
| dop251/goja | v0.0.0-20261212152308-d06156346660 |
| charmbracelet/bubbletea | 1.3.11 |
| charmbracelet/x/ansi | 0.12.0 |
| charmbracelet/x/cellbuf / colorprofile / x/term | 0.0.15 / 0.4.3 / 0.2.2（随 x/ansi 连带） |
| dlclark/regexp2/v2 | 2.14.0 |
| spf13/pflag | 1.0.10 |
| uptrace/bun（含 sqlitedialect） | 1.3.0 |
| native：purego / compress / circl / go-crypto / xz | 0.11.3 / 1.20.5 / 1.6.5 / 1.5.2 / 0.5.18 |
| native：x/crypto / image / net / sys / text | 0.61.0 / 0.49.0 / 0.65.0 / 0.51.0 / 0.45.0（x/mod、x/sync、x/term、x/tools 经 tidy 后不再需要，已移除） |

未升级：`bubbles`（名义发布，收益为零）、`lipgloss`（只多一条弃用说明）、`modernc.org/libc`（需与 `sqlite` 成对验证，`sqlite` 已是最新）、`pflag` 1.1.0（先停在 1.0.10）。`mygo v1.0.0-beta.12` 已是最新。

### 代码改动

1. **x/ansi 0.12.0 的连带依赖**：单独升 x/ansi 会让 `x/cellbuf v0.0.13` 编译失败（`ansi.Style` 的 `SlowBlink`、`Underline` 等方法签名/名称已变）。同时升到 cellbuf 0.0.15、colorprofile 0.4.3、x/term 0.2.2 后构建通过。这说明 v1 TUI 生态里 x/ansi 已接近 v2 契约，后续再动要留意。
2. **bun 1.3.0 的 `int64` 变更**：`internal/dao` 共 20 处编译错误，全部改为在 DAO 边界显式转换（`Limit`/`Offset` 传 `int64`，`Count`/`ScanAndCount` 返回值转回 `int`）。对外 DAO 方法签名保持不变，调用方无需改动。涉及文件：`conversation_turn.go`、`delivery.go`、`esm_guidance.go`、`knowledge_bases.go`、`response.go`、`run.go`、`session.go`、`session_event_intent.go`、`stats.go`。
3. **bun 1.3.0 的 NUL 拒绝**：升级后 `TestKnowledgeGraphReusePlanClonesOnlyUnchangedFileSubgraph` 失败，报 `unrecognized token: "!"`。原因是 bun 1.3 对含 NUL 的字符串注入 `?!(...)` 错误片段。仓库确实会持久化含 NUL 的文本：知识图谱的 `normalized_label` 用 `\x00` 连接路径与标题（`internal/agentruntime/knowledgebase.go`），会话搜索索引也原样写入消息/工具文本。bun 1.2.x 过去会静默剥离 NUL，因此新增 `internal/db/dialect.go` 的 SQLite 方言包装，在 `AppendString` 中恢复"剥离 NUL"的行为，其余 bun 1.3 行为不变。新增 `internal/db/dialect_test.go` 覆盖单元与真实写入两条路径。
4. **migration ID 唯一性**：本仓库不使用 bun 的 `Migrations.Discover`，迁移由 `internal/session/migrations.go` 的自有切片按版本号执行，因此 bun 1.3 的"重复 migration ID 报错"不适用。
5. **`golang.org/x/sync` 退出根模块依赖图**：bun 1.3.0 之后构建依赖里不再出现 `x/sync`，`go mod tidy` 已移除该 require；当前代码没有直接 import，构建通过。

### CI 与容器

- 根与 native 的 `go 1.27.5` 指令由 `actions/setup-go` 的 `go-version-file` 读取并安装；三条涉及 Go 的 workflow（`release.yml`、`github-npm-publish.yml`、`native-release.yml`）已在 workflow 级显式设置 `GOTOOLCHAIN: auto`，避免工具链补丁落后时直接失败。
- `Dockerfile` 的基础镜像从 `golang:1.27.0-bookworm` 对齐到 `1.27.5-bookworm`（已确认 Docker Hub 存在该标签），并在 go-builder 阶段设置 `GOTOOLCHAIN=auto`。golang 官方镜像默认 `GOTOOLCHAIN=local`，不覆盖会在 `go.mod` 要求更高补丁版本时构建失败；`ghcr-publish.yml` 通过 Dockerfile 构建，自动继承该设置。

### 验证

- `go build ./...`（根与 native）通过；`go vet ./...` 通过。
- 根模块 `go test ./...` 与 `go test -race ./...` 全绿。
- 重点包：`internal/db`、`internal/dao`、`internal/session`、`internal/agentruntime`、`internal/architecture`、`internal/tui/...`、`internal/messaging/...`、`internal/workflow/...` 全绿。
- native：`make native-test`、`make native-vet` 全绿（含 `go tool mygo vet .`）。

### 遗留与后续

- **TUI 宽度目测**：x/ansi 改用 `displaywidth` 并调整 CJK 宽度策略，自动测试未覆盖真实终端的换行/截断观感，建议在中文路径、emoji、组合字符场景手工复测一次。
- **pflag 1.1.0**：官方声明可能有非预期破坏，本轮停在 1.0.10，等有明确需要再评估。
- **modernc.org/libc**：`sqlite` 已是最新 1.64.0，libc 1.83.2 / memory 1.13.2 未单独升级，避免破坏 SQLite 驱动构建；若后续升级需成对验证。
- **charm.land v2 迁移**：bubbletea v2.3.0、bubbles v2.2.2、lipgloss v2.1.1 均已正式发布，v1 生态整体弃用；属于 API 级迁移，仍建议单独立项。
