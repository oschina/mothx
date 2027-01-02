# Moark OAuth 三端接入进度（2026-12-31，2027-01-02 更新）

当前分支 `oauth`，本轮修复仍在本地工作区、尚未提交。首期 Moark 浏览器登录已覆盖 TUI、WebUI 和 Native；真实 Moark 联调、创建 Key 的 HTTP 400 原因及文末的收敛项仍待处理。

## 2027-01-02 本轮修复

- **并发配置保存**：`ProviderCredentialEdit` 不再比较整个 `settings.json` 字节；改为在文件锁内校验目标供应商的 `apiKey`/`credentialRef`，只合并认证字段，保留其他供应商、未知字段、默认值和其他并发编辑。见 `internal/config/provider_credentials.go`。
- **结果不明的远端创建**：创建 POST 前写入本机 pending 记录（账号、空间、随机名称）；400/422 明确拒绝时删除，超时、取消或未知结果时保留。密钥页显示待确认名称，支持「恢复已有密钥」（要求同账号/空间内唯一同名 Key）和「忽略待确认记录」，不会自动重发。只有在本地凭据写入并成功切换全局配置后才提交删除 pending。见 `internal/provider/auth/pending.go`、`internal/provider/vendor_moark_auth.go`、`internal/provider/factory/oauth.go`。
- **凭据清理**：TUI/Web/ACP 在切换空间、断开、切回手动 Key、保存/删除供应商时清理不再引用的凭据文件；OAuth 保存失败时，若回滚成功则删除新凭据，回滚失败则保留以保证配置仍可用。见 `internal/provider/auth/credentials.go`、`internal/serve/run.go`、`internal/acp/manage.go`、`internal/tui/auth_oauth.go`。
- **跨入口一致性**：TUI 在线模型发现传入 `ProviderID`；speedtest、doctor 和 ACP 错误脱敏识别 OAuth；Web 模型测试使用原始 API Key 判断手动凭据优先级。TUI 密钥列表失败不再销毁整个 OAuth 会话；Web/Native 增加组织列表重试、待确认恢复/忽略；Web 状态区分过期，TUI 显示需要重新登录。
- **OAuth 编排收敛**：TUI 改为直接使用 Web/Native 共享的 `providerfactory.OAuthFlow`（`HandleWithOptions`/`Cancel`/`Close`），不再维护第二套登录、密钥选择、待确认和回滚状态机；TUI 只保留 Review、模型选择和文案展示。新增 `OAuthFlow.PasteAuthorization`，支持在浏览器无法于本机打开时粘贴本次登录的本机回调完整 URL，由共享服务校验 Host、路径、state 后转发到本机监听器。
- **OAuth 调试日志**：设置 `OAUTH_DEBUG=1` 时把带时间戳的 JSONL 写入配置目录 `oauth/oauth.log`（目录 0700、文件 0600）。每行包含操作步骤、请求方法、URL/query、脱敏 headers 和请求参数、响应状态、耗时和脱敏返回参数；token、API Key、授权码、state、PKCE verifier 和凭据值不会写入。未设置时不创建日志。
- **错误信息展示**：从 Moark/OAuth JSON 错误响应提取脱敏后的 `message`/`error_description` 和字符串 `error` code，清理控制字符并限制长度；TUI、WebUI 和 Native 现在显示如 `OAuth HTTP 400 · 已超过最大生成数`，不再只显示状态码。纯文本 400/422 继续使用既有的字段识别兜底。
- **回调页体验**：本机回调页改为自包含 HTML，内嵌 MothX/Moark 标志，区分成功、拒绝、无效和重复回调，展示清理并 HTML 转义后的错误信息并提示用户可关闭页面；不加载外部资源，不使用脚本，带 no-store/no-referrer/CSP 等响应头。
- **测试**：新增回调 wrong state/重复/拒绝/超时释放、回调链接粘贴、配置并发字段合并与撤销、pending 存取与清理、OAuth 待恢复流程、过期状态、TUI 共享流程驱动、serve/ACP/TUI 凭据清理和 OAuth 脱敏等测试。中英文配置文档与 changelog 已同步。

## 回来后先试

1. 在仓库根目录运行 `make serve`，用运行 Serve 的电脑打开 WebUI，进入「设置 → 供应商 → moark → 浏览器登录」。回调地址为 `http://127.0.0.1:17872/oauth/callback/moark`，等待上限 5 分钟。各端依次测试，避免占用同一端口。
2. 选择已启用的组织，核对该组织的密钥列表，先复用已有 Key。连接会替换全局 Moark 凭据。刷新后核对账号与空间，尝试发现模型。模型连通性测试会发起推理，可能计费。
3. 在 Native 的供应商设置选择 moark，必要时切到「全部」。确认 Native 使用本分支构建的 `mothx acp`，旧版缺少 `manageProviderOAuth` 时会隐藏入口。验证浏览器拉起、切换至个人空间、取消、断开、组织重试和待确认恢复。TUI 可用 `make run` 后输入 `/auth` 复测。
4. 验证结果不明的创建：在创建请求未返回或被取消后，确认密钥页显示待确认名称且不会自动重发；用同一账号/空间登录后「恢复已有密钥」，以及核对后「忽略待确认记录」。若再遇 HTTP 400，记录失败步骤、空间类型、状态码和脱敏字段提示，排查 `internal/provider/vendor_moark_auth.go` 的 `Login.Connect`。请求仍使用东八区 `YYYY-MM-DD HH:mm:ss` 的 `expired_at`、`resources_grant_type=all` 和空数组 `resources`；真实接口 400 原因待确认。 [Moark 接口文档](https://moark.com/docs/oauth#tag/oauth/post/oauth/token)

## 代码位置与兼容性

- `internal/provider/auth/` 负责 PKCE、本机回调、Token 交换、待确认记录和凭据存储。`internal/provider/vendor_moark_auth.go` 负责账号、组织、空间、密钥列表/详情/创建和恢复。OAuth Token 只用于管理接口，模型请求使用选定空间的 API Key。
- `internal/provider/factory/oauth.go` 管理 TUI、WebUI 和 Native 共享的登录流程、取消、待确认恢复/忽略、回调链接粘贴和保存回滚。WebUI 使用 `POST /api/provider/oauth`，Native 通过 ACP 的 `mothx/manage/providers/oauth`，TUI 通过同一 `OAuthFlow` 驱动展示层。界面分别在 `ProviderOAuth.svelte`、`native/internal/feature/providers/oauth.go` 和 `internal/tui/auth_oauth.go`。
- 手动 `apiKey` 和 `MOARK_API_KEY` 继续可用，旧配置无需迁移。选用 OAuth 后，全局 `providers.moark.credentialRef` 指向本机配置目录 `credentials/` 下受文件权限保护的明文凭据；切回手动 Key 会删除本地 OAuth 凭据。断开本机绑定后平台 Key 仍有效。
- 设计见 [供应商 OAuth 方案](../proposal/provider-oauth-proposal.md)，其中已补充「实现核对（2027-01-02）」。工作区还有此前提交携带的 Agent Runtime 改动，提交前按文件和差异块检查。

## 已验证与待验证

- 2027-01-02 已通过：`go test -count=1 -p=1 ./internal/config ./internal/provider ./internal/provider/auth ./internal/provider/factory ./internal/tui ./internal/doctor ./cmd/mothx ./internal/architecture`；`./internal/serve`、`./internal/serve/openaiapi` 和 `./internal/acp` 的 OAuth 定向测试；`make ui-build` 与 `(cd ui && npm run e2e)`；`make native-vet`；Native `./internal/feature/providers` 与 `./internal/desktop` 的 OAuth/Provider 聚焦测试。
- `make native-test` 本轮仅失败于既有的无关用例 `native/internal/desktop/session_paging_failure_test.go:33`（`TestFailedSidebarPageRequestDisarmsAutomaticFill`），其余 Native 包通过；未修改该用例。此前运行 `GOFLAGS=-p=4 make test-all` 也在此处失败，之后未执行 npm/PyPI 阶段。
- 真实 Moark 授权回调、个人及组织 login→namespace 映射、密钥列表 `expired_at` 类型/单位、详情返回完整 `api_key`、创建 Key HTTP 400、计费推理和 Native 真机界面仍待验证。`make test-npm test-pypi` 及完整 `GOFLAGS=-p=4 make test-all` 未重跑。

## 仍需收敛或人工处理

- 同一账号/空间的本机绑定复用尚未单独实现；目前以全局单绑定和远端密钥列表为准。
- 凭据记录未单独保存推理目标（由固定 Moark 适配器和 `LoginRegistration` 复核）；远端创建前也未预检凭据目录可写性。
- Windows 当前用户 ACL 未单独验证；Native 的过期状态仍主要通过模型请求/测试失败体现。
- 复现与完整回归可按需执行：

```sh
(cd native && go test -count=10 -run '^TestFailedSidebarPageRequestDisarmsAutomaticFill$' ./internal/desktop)
make test-npm test-pypi
GOFLAGS=-p=4 make test-all
```
