# 供应商浏览器登录设计（TUI 首发，Moark）

状态：首期 Moark 实现已收敛到共享 `OAuthFlow` 并存在于当前 `oauth` 分支工作区（TUI / WebUI / Native），真实 Moark 联调与剩余项见文末「实现核对」。首个入口沿用 [TUI /auth 向导](auth-command-proposal.md)，首期支持同机浏览器和 Moark 个人及组织空间。

## Moark 接入兼容性

API Key 和浏览器 OAuth 共用供应商 ID `moark`、模型列表和模型选择。升级后，已有配置沿用 Settings.ResolveKey 的解析顺序，包括手填 API Key、环境变量引用和内置 MOARK_API_KEY。用户可直接沿用原配置，也可在 /auth 中选择浏览器登录。

只有用户确认且新凭据保存成功后才切换接入方式。取消、授权失败或保存失败时继续使用原凭据。用户可随时在同一凭据页切回 API Key。回归测试覆盖旧配置直接启动、两种方式双向切换、取消和失败后继续使用原配置。

## 用户路径

1. 在 /auth 选择内置 Moark，凭据页提供「浏览器登录」和「填写 API Key」。已连接时显示账号、空间和「断开本机连接」，密钥列表展示有效期。
2. 选择登录后先启动本机回调，再打开默认浏览器。等待页显示「在浏览器完成授权」「显示本机授权链接」「粘贴本机回调链接」「Esc 取消」。浏览器启动失败时可复制链接到另一台机器授权，再把浏览器最终回调地址粘贴回 TUI；SSH 用户仍可用原有手填方式。粘贴只接受本次登录的 127.0.0.1 回调地址、路径和 state，不接受远端地址或任意 URL。
3. 用户授权后浏览器提示「已收到授权，请返回 MothX」。TUI 列出个人空间及所属组织，显示组织名和登录名。用户选定空间后，可选择该空间下的可用密钥；需要创建远端密钥时，在现有 Review 页显示选定空间、密钥名称、有效期、资源范围和可能产生的模型费用，保存按钮明确写「创建密钥并连接」。返回编辑或取消不会提前创建密钥。
4. 成功后自动关闭向导并切换模型。分别报告「已连接」「配置被项目覆盖」「需要重新登录」。仅在实际模型请求成功后才能声称推理可用。断开本机连接清除本机绑定和相应凭据，提示远端密钥仍有效并指明管理位置。

## 协议与凭据生命周期

Moark 的 OAuth access token 用于开放平台管理接口，推理接口使用平台 API Key。平台支持公开客户端授权码模式 public_pkce。发行包仅需公开 client_id。依据见 [接入指南](https://moark.com/docs/integrations/oauth2)、[接口参考](https://moark.com/docs/oauth#tag/oauth/post/oauth/token) 和 [OpenAPI 定义](https://moark.com/api/open/yaml)。

| 阶段 | Moark 请求与结果 |
| --- | --- |
| 登录 | GET https://moark.com/oauth/authorize，带 response_type=code、client_id、redirect_uri、state、code_challenge、code_challenge_method=S256 和空格分隔的 scope |
| 换码 | POST https://moark.com/api/open/oauth/token，以表单发送 grant_type=authorization_code、client_id、code、原样 redirect_uri 和 code_verifier。验证 Bearer、有效期和实际授权范围 |
| 确认身份 | GET /api/open/v1/userinfo，使用 OAuth Bearer。以 id 绑定账号，login 作为个人 namespace 候选，联调确认映射。校验单个路径段并转义 |
| 列出组织 | GET /api/open/v1/organizations，按 total 和 items 分页读取，按组织 id 去重。仅 status=enable 的组织可选，禁用项标明状态 |
| 选择密钥 | GET /api/open/v1/{namespace}/tokens 展示名称和脱敏密钥，用户选定后通过同一路径下的 /{id} 读取详情 |
| 创建 | POST /api/open/v1/{namespace}/tokens，使用 OAuth Bearer 和 JSON。发送不超过 32 字符的唯一名称及明确的 expired_at，保存响应中的 id、api_key 和有效期 |
| 推理 | 内置 moark 的 openai-chat 连接 https://api.moark.com/v1，使用 API Key 作为 Bearer |

首期申请 user_info organizations api_key:read api_key:create。组织列表和组织空间的密钥接口均要求 organizations。新密钥拟定有效期 90 天。Moark 默认资源范围为 all，省略有效期会创建永久密钥。创建前展示实际范围。远端更新与删除需要 api_key:manage，留给后续独立操作。

### 空间选择和切换

- 登录服务把本次返回的个人和组织空间映射为可选项。TUI 回传选项 ID，服务验证归属和可用状态，使用选定项的 login 作为 namespace 候选。密钥列表、详情、创建和恢复均使用同一空间。切换时清空旧选择并丢弃迟到的列表响应。
- 确认仅有个人空间时直接进入个人空间的凭据页。组织授权缺失或列表读取失败时，提供重试、重新授权或明确选择个人空间。组织拒绝访问时停止该空间的操作，提示重新选择，禁止自动改用个人额度。
- /auth 展示当前空间并提供「切换空间」。重新授权获取最新组织列表，确认后再切换活动绑定。取消或失败时保留原绑定。

OAuth 凭据只存活于本次登录。等待确认时若临近过期，向同一 token 端点发送 grant_type=refresh_token、client_id 和 refresh_token，接收轮换结果。失败则回到登录，结束后释放临时凭据。推理密钥按自身有效期管理，过期或被撤销时提示重新连接。401 不触发创建或重放模型请求。

## 代码归属与扩展点

| 位置 | 职责 |
| --- | --- |
| internal/tui/auth_dialog.go 及凭据页 | 展示登录方式、调用系统浏览器、异步投递进度、接收取消、复用 Review 和模型选择。中英文文案走 i18n |
| internal/provider/auth（新增） | 持有一次登录的上下文、回调监听、PKCE、换码、超时和私有凭据存取。仅暴露不含密钥的进度、账号摘要、待确认操作和绑定引用 |
| internal/provider/vendor_moark.go | 为内置供应商声明登录能力，定义固定端点、scope、账号解析和 API Key 创建策略。通用 auth 包无需导入父包 |
| internal/config | 解析全局绑定和配置来源，按锁内字段补丁持久化。仅保存不透明引用 |
| internal/provider/factory | 在 CreateWithOptions 解析最终协议和地址后验证绑定并装配推理凭据。所有运行入口共享此路径 |

共享服务 `OAuthFlow` 通过 `HandleWithOptions(request, apply, options)` 暴露动作状态机（begin/poll/space/select/create/recover/dismiss/retry/finish/disconnect/status），以随机 attempt ID 串行化取消和提交；另提供 `Cancel`、`Close` 和 `PasteAuthorization`。begin 先绑定监听器并返回临时授权 URL 和随机操作 ID；poll 返回身份、空间、密钥和待确认摘要；finish 消费一次确认并写入绑定引用。适配器忽略已关闭或被替换操作的消息，敏感值留在服务内部，避免进入 UI 消息、历史、会话、诊断和错误正文。当前 TUI、WebUI 和 Native 均使用 `internal/provider/factory/oauth.go` 的同一个 `OAuthFlow` 实现；TUI 仅保留展示层的 Review、模型选择和回调链接输入。

登录方式与推理协议独立。新增供应商声明授权端点、权限和授权后如何取得推理凭据。若后续供应商直接接受短期 OAuth Bearer，再给工厂装配请求级凭据源，按绑定合并并发刷新、跨进程加锁重读并原子替换轮换令牌。Moark 只需静态推理密钥。登录交互仅由用户主动发起，后台任务遇到失效绑定只返回可识别的认证错误。

## 本机回调与信任边界

- 拟登记 http://127.0.0.1:17872/oauth/callback/moark。先验证平台是否接受该地址。仅在平台确认允许可变端口时使用系统分配端口。端口占用时在打开浏览器前报错。
- 每次独立生成 32 字节随机 state 和 32 字节随机 verifier，使用无填充 base64url 和 SHA-256 生成 S256 challenge。仅接受目标 Host、路径、GET、唯一匹配的 state，以及互斥的单个 code 或 error。无关请求继续等待，匹配的拒绝或成功只消费一次。
- 建议等待上限 5 分钟，设置 HTTP 读头超时和大小限制。取消、退出、超时及终态关闭监听并回收 goroutine。回调页使用本地自包含静态 HTML、no-store、no-referrer 和 CSP；不回显 code/state 等敏感参数，仅在 OAuth 提供错误时展示清理并转义后的 error code/description。浏览器用系统参数调用，避免 shell 拼接。
- 授权、换码和管理地址由内置适配器固定。管理请求限制响应体、超时并拒绝重定向。推理发送前验证最终 HTTPS 主机、端口、路径及协议，拒绝凭据跨域重定向和自定义鉴权头冲突。项目改写 baseUrl、代理或请求目标时重新校验，禁止借用全局凭据向其他服务发请求。

## 保存、切换和恢复

全局 providers.moark 增加可选 credentialRef，指向用户私有目录中随机 ID 命名的记录。记录绑定 provider、client_id、账号 ID、空间类型、空间 ID、namespace、远端密钥 ID、有效期与推理密钥；推理目标由固定适配器决定并在工厂创建时重新校验。引用按固定格式解析，禁止传入路径。私有目录和文件在 Unix 分别使用 0700 和 0600，Windows 依赖配置目录访问控制；凭据文件使用原子替换，配置写入使用跨进程文件锁。文件方案属于本机明文存储，须纳入沙箱私有路径保护。

- 显式选择登录方式后只激活一种来源。切换时说明将替换的全局配置。手填密钥、环境变量和既有引用继续走 Settings.ResolveKey。有效绑定走工厂的专用分支，缺失或过期直接报错，防止空值触发 OpenAI 客户端的环境变量回退。项目显式配置的 API Key 优先，项目提供的 credentialRef 无权读取全局凭据。
- 复用 auth_dialog.go 的保存后重载和 syncAgentManagerRuntime。提交前检查工厂配置、项目覆盖和本机存储可写性。在 config.SaveGlobalSettingsPatch 的文件锁内按供应商合并字段并校验原绑定版本，必要时扩展嵌套补丁。保留其他供应商、未知字段和并发编辑。重载后用 providerfactory.Create 验证生效结果，再同步 App、AgentManager 和当前 Agent。
- 远端创建前，在本机写入待完成记录，包含账号、空间身份和随机名称。用账号及供应商锁防止重复提交。先落盘新凭据，再切换全局引用。写配置失败时保留原绑定和待关联记录，下次可重新授权后恢复关联。已发送创建请求后即使用户关闭窗口，待确认记录仍保留，用户可显式恢复或忽略，不会自动重发。
- 创建超时或崩溃导致结果未知时显示名称并暂停创建。提供显式「恢复已有密钥」，重新授权并核对空间权限，按同一应用、账号、空间和记录名称查列表，唯一匹配后按 ID 取详情。列表只有 masked_api_key，详情接口声明返回完整 api_key。若详情无法取回，引导用户到平台核对。任何结果未知的创建都禁止自动重发。
- doctor、ACP 配置投影、测速和在线模型列表等路径统一查询凭据状态或复用受约束的请求客户端。状态查询只返回来源与可用性。原有 ResolveKey 的字符串返回值无法表达登录状态。

## 实现顺序与验收

1. 用本地假服务实现授权码流程与 Moark 策略。断言表单、S256、scope、两种 Bearer 的目标隔离、拒绝、错误 state、重复回调、超时、端口占用及取消释放。
2. 接入凭据存储、配置和工厂。覆盖重启、多进程冲突、创建结果未知、恢复、项目覆盖、重定向、失效、环境变量回退和日志脱敏。用不同入口创建同一供应商验证行为一致。
3. 接入 TUI 凭据页和 Review。验证组织分页、禁用组织、授权缺失、同名密钥跨空间隔离、组织拒绝访问、切换时迟到响应、浏览器启动失败、取消后迟到消息、重复确认、保存失败恢复、切换模型及断开。运行 provider、config、TUI、architecture 定向测试和 make test。
4. 用已注册的 MothX 客户端联调回调地址、个人及组织 login 到 namespace 的映射、详情返回及密钥有效期。真实创建和计费推理单独授权。发布前记录验证平台和结果。

## 实现核对（2027-01-02）

已落地：

- PKCE 授权码、本机回调校验、5 分钟超时、刷新令牌、固定管理端点、响应体/重定向限制和回调释放测试。
- Moark 账号/组织空间、密钥列表与详情、90 天全资源 Key 创建；创建前落盘待确认记录，超时/取消后支持「恢复已有密钥」和「忽略待确认记录」，不会自动重发。
- `credentialRef` 私有存储、按供应商认证字段 CAS 合并、保留并发编辑、项目覆盖拦截、推理重定向禁用，以及切换空间/断开/切回手动 Key/删除供应商时的凭据清理。
- TUI、WebUI、Native 共用 `providerfactory.OAuthFlow` 承载登录、断开、重试组织、待确认恢复/忽略和错误脱敏；speedtest、doctor、在线模型发现和 ACP 配置投影已识别 OAuth 凭据。
- TUI 支持在浏览器无法本机拉起时粘贴本次登录的本机回调链接；共享服务校验目标 Host、路径、state 后才转发到本机监听器。
- `OAUTH_DEBUG=1` 时在配置目录 `oauth/oauth.log` 记录逐行 JSON 调试日志（时间、步骤、请求/URL/query/参数、响应状态/参数/耗时），敏感值按字段和已知值双重脱敏；默认不写日志。
- OAuth 错误响应中的 JSON `message`/`error_description` 和字符串 `error` code 经控制字符清理、长度限制和请求密钥脱敏后进入 `HTTPError`，由 TUI/Web/Native 展示；纯文本 400/422 保留字段识别兜底。
- 本机回调页使用自包含 HTML（内嵌 MothX/Moark 标志），展示成功、拒绝、无效和重复回调状态，错误信息经清理和 HTML 转义后显示，并提示用户可关闭页面。

仍待收敛或验证：

- 同一账号/空间的本机绑定复用尚未单独实现；当前以全局单绑定和远端密钥列表为准。
- 凭据记录不保存推理目标字段，依赖固定 Moark 适配器与工厂复核；远端创建前也未预检凭据目录可写性。
- Windows 当前用户 ACL 未单独验证；Native 过期状态仍主要通过模型请求/测试失败体现。
- 真实 Moark 授权回调、login→namespace 映射、密钥创建 HTTP 400、`expired_at` 类型/单位、详情返回、计费推理和 Native 真机界面仍待联调。
