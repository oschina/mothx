# Moark OAuth 三端接入进度（2026-12-31）

当前分支 `oauth`，改动在本地工作区，尚未提交。下次优先用已有组织密钥验证登录，再排查创建密钥时的 HTTP 400。

## 回来后先试

1. 在仓库根目录运行 `make serve`，用运行 Serve 的电脑打开 WebUI，进入「设置 → 供应商 → moark → 浏览器登录」。回调地址为 `http://127.0.0.1:17872/oauth/callback/moark`，等待上限 5 分钟。各端依次测试，避免占用同一端口。
2. 选择已启用的组织，核对该组织的密钥列表，先复用已有 Key。连接会替换全局 Moark 凭据。刷新后核对账号与空间，尝试发现模型。模型连通性测试会发起推理，可能计费。
3. 在 Native 的供应商设置选择 moark，必要时切到「全部」。确认 Native 使用本分支构建的 `mothx acp`，旧版缺少 `manageProviderOAuth` 时会隐藏入口。验证浏览器拉起、切换至个人空间、取消和断开。TUI 可用 `make run` 后输入 `/auth` 复测。
4. 若需要新建 Key，先按上次提示的名称核对该空间的密钥列表，避免重复创建。确认后会在 Moark 创建一把全部资源、90 天有效的 Key。若再遇 HTTP 400，记录失败步骤、空间类型、状态码和脱敏字段提示，排查 `internal/provider/vendor_moark_auth.go` 的 `Login.Connect`。请求已改为东八区 `YYYY-MM-DD HH:mm:ss` 格式的 `expired_at`、`resources_grant_type=all` 和空数组 `resources`。真实接口的 400 原因仍待确认。 [Moark 接口文档](https://moark.com/docs/oauth#tag/oauth/post/oauth/token)

## 代码位置与兼容性

- `internal/provider/auth/` 负责 PKCE、本机回调、Token 交换和凭据存储。`internal/provider/vendor_moark_auth.go` 负责账号、组织和空间下的密钥操作。OAuth Token 用于管理接口，模型请求使用选定空间的 API Key。
- `internal/provider/factory/oauth.go` 管理 WebUI 和 Native 共享的登录流程、取消和保存回滚。WebUI 使用 `POST /api/provider/oauth`，Native 通过 ACP 的 `mothx/manage/providers/oauth`。界面分别在 `ProviderOAuth.svelte` 和 `native/internal/feature/providers/oauth.go`。TUI 入口在 `internal/tui/auth_oauth.go`。
- 手动 `apiKey` 和 `MOARK_API_KEY` 继续可用，旧配置无需迁移。选用 OAuth 后，全局 `providers.moark.credentialRef` 指向本机配置目录 `credentials/` 下受文件权限保护的明文凭据。断开本机绑定后平台 Key 仍有效。手动填写新 Key 会切回手动模式。
- 设计见 [供应商 OAuth 方案](../proposal/provider-oauth-proposal.md)。工作区还有其他 Agent Runtime 改动，提交前按文件和差异块检查。

## 验证与待跑项目

- 已通过 OAuth 定向测试、ACP 进程测试、`go test ./internal/provider/...`、`go test ./internal/architecture`、`make ui-build`、WebUI Chromium E2E、单独的 `make native-test` 和 `make native-vet`。覆盖本地模拟回调、组织选 Key、拒绝重复提交、保存失败回滚、设置往返和自定义地址拦截。真实 Moark 授权、创建 Key、计费推理和 Native 真机界面待验证。
- 两次 `GOFLAGS=-p=4 make test-all` 均通过根模块竞态检测和 UI 测试，随后在 `native/internal/desktop/session_paging_failure_test.go:33` 的 `TestFailedSidebarPageRequestDisarmsAutomaticFill` 失败。首次绘制并清空队列后分页状态仍为空，期望 `Loaded=true` 且有错误。原因待查。两次均未执行后续 npm 和 PyPI 阶段。

从仓库根目录按需复现和补跑，最后一行用于完整回归。

```sh
(cd native && go test -count=10 -run '^TestFailedSidebarPageRequestDisarmsAutomaticFill$' ./internal/desktop)
make test-npm test-pypi
GOFLAGS=-p=4 make test-all
```
