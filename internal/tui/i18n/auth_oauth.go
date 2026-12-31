package i18n

const (
	MsgOAuthRejected     MessageID = "auth.oauth.rejected"
	MsgOAuthLogin        MessageID = "auth.oauth.login"
	MsgOAuthSwitch       MessageID = "auth.oauth.switch"
	MsgOAuthDisconnect   MessageID = "auth.oauth.disconnect"
	MsgOAuthRemote       MessageID = "auth.oauth.remote"
	MsgOAuthWaiting      MessageID = "auth.oauth.waiting"
	MsgOAuthShow         MessageID = "auth.oauth.show"
	MsgOAuthLoading      MessageID = "auth.oauth.loading"
	MsgOAuthSpaces       MessageID = "auth.oauth.spaces"
	MsgOAuthPersonal     MessageID = "auth.oauth.personal"
	MsgOAuthOrganization MessageID = "auth.oauth.organization"
	MsgOAuthDisabled     MessageID = "auth.oauth.disabled"
	MsgOAuthKeys         MessageID = "auth.oauth.keys"
	MsgOAuthNew          MessageID = "auth.oauth.new"
	MsgOAuthConfirm      MessageID = "auth.oauth.confirm"
	MsgOAuthCreate       MessageID = "auth.oauth.create"
	MsgOAuthReview       MessageID = "auth.oauth.review"
	MsgOAuthRetry        MessageID = "auth.oauth.retry"
	MsgOAuthFailed       MessageID = "auth.oauth.failed"
	MsgOAuthCheck        MessageID = "auth.oauth.check"
	MsgOAuthCost         MessageID = "auth.oauth.cost"
	MsgOAuthOrgsFailed   MessageID = "auth.oauth.orgs_failed"
)

func init() {
	for id, pair := range map[MessageID][2]string{
		MsgOAuthLogin:        {"Sign in with browser (OAuth)", "浏览器登录（OAuth）"},
		MsgOAuthSwitch:       {"Switch space or API key", "切换空间或 API Key"},
		MsgOAuthDisconnect:   {"Disconnect on this device", "断开本机连接"},
		MsgOAuthRemote:       {"The remote key stays active. Local API key settings will apply.", "平台密钥仍有效，恢复使用本机 API Key 配置。"},
		MsgOAuthWaiting:      {"Complete sign-in in your browser · Esc to cancel", "请在浏览器完成授权 · Esc 取消"},
		MsgOAuthShow:         {"Show sign-in link for this device", "显示本机授权链接"},
		MsgOAuthLoading:      {"Working…", "正在处理…"},
		MsgOAuthSpaces:       {"Choose a space · %s", "选择空间 · %s"},
		MsgOAuthPersonal:     {"Personal", "个人空间"},
		MsgOAuthOrganization: {"Organization", "组织空间"},
		MsgOAuthDisabled:     {"Unavailable", "不可用"},
		MsgOAuthKeys:         {"Choose API key · %s", "选择 API Key · %s"},
		MsgOAuthNew:          {"Create a dedicated key", "新建专用密钥"},
		MsgOAuthConfirm:      {"Connect with this key", "使用此密钥连接"},
		MsgOAuthCreate:       {"Create and connect · All resources · 90 days", "创建并连接 · 全部资源 · 90 天"},
		MsgOAuthReview:       {"Account %s · Space %s · Model %s", "账号 %s · 空间 %s · 模型 %s"},
		MsgOAuthRetry:        {"Reload organizations", "重新加载组织"},
		MsgOAuthFailed:       {"Connection failed · %v", "连接失败 · %v"},
		MsgOAuthRejected:     {"Moark rejected the API key request · %v", "Moark 拒绝了创建密钥的请求 · %v"},
		MsgOAuthCheck:        {"Check for %s in the key list before creating another key.", "请先在密钥列表中核对 %s，避免重复创建。"},
		MsgOAuthCost:         {"Replaces the global credential. Usage may incur charges in this space.", "将替换全局凭据。模型调用可能消耗该空间的付费额度。"},
		MsgOAuthOrgsFailed:   {"Organizations unavailable · %v", "无法获取组织列表 · %v"},
	} {
		catalogs[LanguageEN][id] = pair[0]
		catalogs[LanguageZH][id] = pair[1]
	}
}
