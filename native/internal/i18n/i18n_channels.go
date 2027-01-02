package i18n

// channelsEnglish keeps the Native QQ, live channel runtime, and QR login
// labels in a dedicated dictionary so this feature can be translated without
// touching the shared Desktop dictionaries.
var channelsEnglish = map[string]string{
	"当前运行时不支持 QQ 通道。":               "This runtime does not support QQ channels.",
	"微信、飞书、QQ 消息通道":                 "WeChat, Feishu and QQ channels",
	"QQ 配置":                         "QQ configuration",
	"保存 QQ 配置":                      "Save QQ configuration",
	"配置 QQ 应用 ID、App Secret 与工作目录。": "Configure the QQ app ID, app secret and working directory.",
	"例如 /home/user/qq-workspace":    "e.g. /home/user/qq-workspace",
	"控制 WeChat、Feishu 和 QQ 会话是否可发布并发送生成的制品。": "Controls whether WeChat, Feishu and QQ sessions may publish and send generated artifacts.",

	"保存后点击「应用已保存配置」启用更改，也可以扫码连接微信或 QQ。": "After saving, choose Apply saved config to activate changes. You can also scan to connect WeChat or QQ.",

	"消息通道服务": "Channel service",
	"管理消息通道连接，关闭应用后服务停止。": "Manage channel connections. The service stops when the app closes.",
	"运行状态": "Runtime state",
	"未运行":  "Not running",
	"刷新状态": "Refresh status",
	"正在读取消息通道运行状态…":   "Loading channel runtime status…",
	"运行时未返回通道状态。":     "The runtime returned no channel status.",
	"启动服务":            "Start service",
	"停止服务":            "Stop service",
	"应用已保存配置":         "Apply saved config",
	"正在启动消息通道服务…":     "Starting channel service…",
	"正在停止消息通道服务…":     "Stopping channel service…",
	"正在应用已保存的消息通道配置…": "Applying saved channel configuration…",
	"消息通道服务已启动":       "Channel service started",
	"消息通道服务已停止":       "Channel service stopped",
	"已应用已保存的消息通道配置":   "Applied the saved channel configuration",
	"当前运行时不支持消息通道运行控制（manageChannelRuntime）。": "This runtime does not support channel runtime control (manageChannelRuntime).",

	"扫码登录":      "QR login",
	"等待二维码…":    "Waiting for QR code…",
	"登录二维码":     "Login QR code",
	"扫码连接":      "Scan to connect",
	"刷新扫码状态":    "Refresh scan status",
	"取消扫码":      "Cancel scan",
	"未开始扫码":     "Not started",
	"等待扫码":      "Waiting for scan",
	"已扫码，等待确认":  "Scanned; confirm on your phone",
	"二维码已过期":    "QR code expired",
	"登录失败":      "Login failed",
	"正在请求二维码…":  "Requesting QR code…",
	"正在刷新扫码状态…": "Refreshing scan status…",
	"正在取消扫码…":   "Cancelling QR login…",
}

var channelsEnglishPrefixes = []nativeEnglishPrefix{
	{"刷新登录后的通道配置失败：", "Failed to refresh channel config after login: "},
	{"应用已保存的消息通道配置失败：", "Failed to apply the saved channel configuration: "},
	{"读取消息通道运行状态失败：", "Failed to load channel runtime status: "},
	{"启动消息通道服务失败：", "Failed to start channel service: "},
	{"停止消息通道服务失败：", "Failed to stop channel service: "},
	{"消息通道扫码登录响应无效：", "Invalid channel login response: "},
	{"消息通道运行状态响应无效：", "Invalid channel runtime status response: "},
	{"不支持的扫码登录平台：", "Unsupported QR login platform: "},
	{"不支持的扫码登录操作：", "Unsupported QR login action: "},
	{"不支持的通道服务操作：", "Unsupported channel service action: "},
	{"二维码数据无效：", "Invalid QR code data: "},
	{"扫码登录失败：", "QR login failed: "},
}

func init() {
	if nativeEnglishExtra == nil {
		nativeEnglishExtra = make(map[string]string)
	}
	for zh, en := range channelsEnglish {
		if _, exists := nativeEnglish[zh]; exists {
			continue
		}
		if _, exists := nativeEnglishExtra[zh]; exists {
			continue
		}
		nativeEnglishExtra[zh] = en
	}
	// Check the channel-specific prefixes before the shared generic stems.
	nativeEnglishPrefixes = append(append([]nativeEnglishPrefix{}, channelsEnglishPrefixes...), nativeEnglishPrefixes...)
}
