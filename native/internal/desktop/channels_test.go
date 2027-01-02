package desktop

import (
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
)

func channelsTestApp(t *testing.T, features map[string]bool) *nativeApp {
	t.Helper()
	a := testApp()
	a.themeSet = true
	a.dark = true
	a.setFeatures(features)
	a.settingsOpen = true
	a.settingsCategory = "integrations"
	a.settingsTab = "channels"
	a.ensureSettingsTabVisible()
	a.channels.Artifact = true
	a.channels.WechatEnabled = true
	a.channels.WechatWorkDir = "/home/user/wechat"
	a.channels.WechatAutoTyping = false
	a.channels.WechatCredentialConfigured = true
	a.channels.FeishuEnabled = true
	a.channels.FeishuWorkDir = "/home/user/feishu"
	a.channels.FeishuAppIDConfigured = true
	a.channels.FeishuAppSecretConfigured = true
	a.channels.QQEnabled = true
	a.channels.QQWorkDir = "/home/user/qq"
	a.channels.QQAppIDConfigured = true
	a.channels.QQAppSecretConfigured = true
	a.channels.Loaded = true
	return a
}

func TestChannelsViewDecodeIsSecretFree(t *testing.T) {
	raw := json.RawMessage(`{
		"artifact": true,
		"wechat": {
			"enabled": true,
			"workDir": "/wechat/wd",
			"autoTyping": false,
			"credentialConfigured": true,
			"credPath": "/secret/cred.json"
		},
		"feishu": {
			"enabled": true,
			"workDir": "/feishu/wd",
			"appIDConfigured": true,
			"appSecretConfigured": true,
			"appId": "app-id-secret",
			"appSecret": "app-secret-secret"
		},
		"qq": {
			"enabled": true,
			"workDir": "/qq/wd",
			"appIDConfigured": true,
			"appSecretConfigured": true,
			"appId": "qq-app-id-secret",
			"appSecret": "qq-app-secret"
		}
	}`)
	var view channelsConfigView
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	if !view.Artifact || !view.Wechat.Enabled || view.Wechat.WorkDir != "/wechat/wd" ||
		view.Wechat.AutoTyping == nil || *view.Wechat.AutoTyping || !view.Wechat.CredentialConfigured {
		t.Fatalf("wechat view = %+v", view.Wechat)
	}
	if !view.Feishu.Enabled || view.Feishu.WorkDir != "/feishu/wd" ||
		!view.Feishu.AppIDConfigured || !view.Feishu.AppSecretConfigured {
		t.Fatalf("feishu view = %+v", view.Feishu)
	}
	if !view.QQ.Enabled || view.QQ.WorkDir != "/qq/wd" ||
		!view.QQ.AppIDConfigured || !view.QQ.AppSecretConfigured {
		t.Fatalf("qq view = %+v", view.QQ)
	}

	a := testApp()
	a.applyChannelsView(&view)
	if a.channels.WechatCredential != "" || a.channels.FeishuAppID != "" ||
		a.channels.FeishuAppSecret != "" || a.channels.QQAppID != "" || a.channels.QQAppSecret != "" {
		t.Fatalf("stored secrets must never be reconstructed: %+v", a.channels)
	}
	if !a.channels.Loaded || a.channels.WechatWorkDir != "/wechat/wd" ||
		!a.channels.WechatCredentialConfigured || a.channels.QQWorkDir != "/qq/wd" ||
		!a.channels.QQAppIDConfigured || !a.channels.QQAppSecretConfigured {
		t.Fatalf("hydrated channels state = %+v", a.channels)
	}

	a.themeSet = true
	a.settingsOpen = true
	a.settingsCategory = "integrations"
	a.settingsTab = "channels"
	a.setFeatures(map[string]bool{"manageChannels": true, "manageQQChannel": true})
	tt := newTestWindow(t, a.view, 1180, 900)
	for _, secret := range []string{"/secret/cred.json", "app-id-secret", "app-secret-secret", "qq-app-id-secret", "qq-app-secret"} {
		for _, text := range tt.Texts() {
			if strings.Contains(text, secret) {
				t.Fatalf("channels panel rendered secret %q: %q", secret, tt.Texts())
			}
		}
	}
}

func TestChannelsMissingAutoTypingDefaultsTrue(t *testing.T) {
	raw := json.RawMessage(`{"artifact": false, "wechat": {"enabled": false, "workDir": "", "credentialConfigured": false}}`)
	var view channelsConfigView
	if err := json.Unmarshal(raw, &view); err != nil {
		t.Fatal(err)
	}
	a := testApp()
	a.applyChannelsView(&view)
	if !a.channels.WechatAutoTyping {
		t.Fatalf("missing autoTyping must keep the Desktop default of true: %+v", a.channels)
	}
}

func TestChannelsRequestBuilders(t *testing.T) {
	artifact := buildChannelsArtifactRequest(true)
	artifactPatch, ok := artifact["patch"].(map[string]any)
	if !ok || artifactPatch["artifact"] != true {
		t.Fatalf("artifact request = %#v", artifact)
	}

	panel := &channelsPanelState{
		WechatEnabled:    true,
		WechatWorkDir:    " /wechat/wd ",
		WechatAutoTyping: false,
		WechatCredential: " /secret/new-cred.json ",
		FeishuEnabled:    true,
		FeishuWorkDir:    " /feishu/wd ",
		FeishuAppID:      " new-id ",
		FeishuAppSecret:  " new-secret ",
	}
	request, err := buildChannelsWechatRequest(panel)
	if err != nil {
		t.Fatal(err)
	}
	patch := request["patch"].(map[string]any)
	wechat := patch["wechat"].(map[string]any)
	if wechat["enabled"] != true || wechat["workDir"] != "/wechat/wd" ||
		wechat["autoTyping"] != false || wechat["credPath"] != "/secret/new-cred.json" {
		t.Fatalf("wechat patch = %#v", wechat)
	}
	if _, hasClear := wechat["clearCredPath"]; hasClear {
		t.Fatalf("wechat patch must not set and clear together: %#v", wechat)
	}

	panel.WechatClearCredential = true
	request, err = buildChannelsWechatRequest(panel)
	if err != nil {
		t.Fatal(err)
	}
	wechat = request["patch"].(map[string]any)["wechat"].(map[string]any)
	if wechat["clearCredPath"] != true {
		t.Fatalf("wechat clear patch = %#v", wechat)
	}
	if _, hasSet := wechat["credPath"]; hasSet {
		t.Fatalf("clear must win over a typed credential: %#v", wechat)
	}

	request, err = buildChannelsFeishuRequest(panel)
	if err != nil {
		t.Fatal(err)
	}
	feishu := request["patch"].(map[string]any)["feishu"].(map[string]any)
	if feishu["enabled"] != true || feishu["workDir"] != "/feishu/wd" ||
		feishu["appId"] != "new-id" || feishu["appSecret"] != "new-secret" {
		t.Fatalf("feishu patch = %#v", feishu)
	}
	if _, hasClear := feishu["clearAppId"]; hasClear {
		t.Fatalf("feishu patch must not set and clear app id together: %#v", feishu)
	}
	if _, hasClear := feishu["clearAppSecret"]; hasClear {
		t.Fatalf("feishu patch must not set and clear app secret together: %#v", feishu)
	}

	panel.FeishuClearAppID = true
	panel.FeishuClearSecret = true
	request, err = buildChannelsFeishuRequest(panel)
	if err != nil {
		t.Fatal(err)
	}
	feishu = request["patch"].(map[string]any)["feishu"].(map[string]any)
	if feishu["clearAppId"] != true || feishu["clearAppSecret"] != true {
		t.Fatalf("feishu clear patch = %#v", feishu)
	}
	if _, hasSet := feishu["appId"]; hasSet {
		t.Fatalf("clear must win over a typed app id: %#v", feishu)
	}
	if _, hasSet := feishu["appSecret"]; hasSet {
		t.Fatalf("clear must win over a typed app secret: %#v", feishu)
	}

	qqPanel := &channelsPanelState{
		QQEnabled: true,
		QQWorkDir: " /qq/wd ",
	}
	request, err = buildChannelsQQRequest(qqPanel)
	if err != nil {
		t.Fatal(err)
	}
	qq := request["patch"].(map[string]any)["qq"].(map[string]any)
	if qq["enabled"] != true || qq["workDir"] != "/qq/wd" {
		t.Fatalf("qq omission patch = %#v", qq)
	}
	if _, hasSet := qq["appId"]; hasSet {
		t.Fatalf("empty qq app id must be omitted: %#v", qq)
	}
	if _, hasSet := qq["appSecret"]; hasSet {
		t.Fatalf("empty qq app secret must be omitted: %#v", qq)
	}

	qqPanel.QQAppID = " new-qq-id "
	qqPanel.QQAppSecret = " new-qq-secret "
	request, err = buildChannelsQQRequest(qqPanel)
	if err != nil {
		t.Fatal(err)
	}
	qq = request["patch"].(map[string]any)["qq"].(map[string]any)
	if qq["appId"] != "new-qq-id" || qq["appSecret"] != "new-qq-secret" {
		t.Fatalf("qq typed patch = %#v", qq)
	}
	if _, hasClear := qq["clearAppId"]; hasClear {
		t.Fatalf("qq patch must not set and clear app id together: %#v", qq)
	}
	if _, hasClear := qq["clearAppSecret"]; hasClear {
		t.Fatalf("qq patch must not set and clear app secret together: %#v", qq)
	}

	qqPanel.QQClearAppID = true
	qqPanel.QQClearSecret = true
	request, err = buildChannelsQQRequest(qqPanel)
	if err != nil {
		t.Fatal(err)
	}
	qq = request["patch"].(map[string]any)["qq"].(map[string]any)
	if qq["clearAppId"] != true || qq["clearAppSecret"] != true {
		t.Fatalf("qq clear patch = %#v", qq)
	}
	if _, hasSet := qq["appId"]; hasSet {
		t.Fatalf("clear must win over typed qq app id: %#v", qq)
	}
	if _, hasSet := qq["appSecret"]; hasSet {
		t.Fatalf("clear must win over typed qq app secret: %#v", qq)
	}

	empty := &channelsPanelState{}
	if _, err := buildChannelsWechatRequest(empty); err == nil || !strings.Contains(err.Error(), "工作目录") {
		t.Fatalf("empty wechat workDir error = %v", err)
	}
	if _, err := buildChannelsFeishuRequest(empty); err == nil || !strings.Contains(err.Error(), "工作目录") {
		t.Fatalf("empty feishu workDir error = %v", err)
	}
	if _, err := buildChannelsQQRequest(empty); err == nil || !strings.Contains(err.Error(), "工作目录") {
		t.Fatalf("empty qq workDir error = %v", err)
	}
	if _, err := buildChannelsWechatRequest(nil); err == nil {
		t.Fatal("nil wechat panel must be rejected")
	}
	if _, err := buildChannelsQQRequest(nil); err == nil {
		t.Fatal("nil qq panel must be rejected")
	}
}

func TestChannelsPanelHeadlessRendersCardsAndConfiguredFlags(t *testing.T) {
	a := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true})
	tt := newTestWindow(t, a.view, 1180, 1000)
	for _, want := range []string{
		"消息通道", "Channel 制品", "启用 Channel 制品发布", "保存制品设置",
		"WeChat", "启用", "工作目录", "自动输入（autoTyping）",
		"凭据文件路径", "凭据已配置（留空保持）", "清除凭据", "保存 WeChat 配置",
		"Feishu", "App ID", "App ID 已配置（留空保持）", "清除 App ID",
		"App Secret", "App Secret 已配置（留空保持）", "清除 App Secret", "保存 Feishu 配置",
		"QQ", "配置 QQ 应用 ID、App Secret 与工作目录。", "保存 QQ 配置",
		"保存后点击「应用已保存配置」",
	} {
		if !textPresent(tt, want) {
			t.Fatalf("channels panel missing %q: %q", want, tt.Texts())
		}
	}
	if a.channels.WechatWorkDir != "/home/user/wechat" || a.channels.FeishuWorkDir != "/home/user/feishu" ||
		a.channels.QQWorkDir != "/home/user/qq" {
		t.Fatalf("work directories must remain in panel state: %+v", a.channels)
	}
	if tt.HasText("需要 ACP 能力 manageChannels") {
		t.Fatalf("supported channels panel rendered the unsupported gate: %q", tt.Texts())
	}

	// A typed write-only value must never be exposed as rendered text.
	a.channels.WechatCredential = "typed-credential-value"
	a.channels.FeishuAppSecret = "typed-app-secret-value"
	repaintAll()
	tt.Frame()
	for _, secret := range []string{"typed-credential-value", "typed-app-secret-value"} {
		if textPresent(tt, secret) {
			t.Fatalf("channels panel rendered write-only value %q: %q", secret, tt.Texts())
		}
	}
}

func TestChannelsCapabilityGatePreventsLoadAndHidesTab(t *testing.T) {
	a := testApp()
	a.setFeatures(nil)
	a.settingsOpen = true
	a.settingsTab = "channels"
	a.startChannelsPanelLoad()
	if a.channelsCapable() {
		t.Fatal("manageChannels must be required")
	}
	if a.channels.Loading || !a.channels.Loaded || !strings.Contains(a.channels.Err, "manageChannels") {
		t.Fatalf("gated load state = %+v", a.channels)
	}

	a.settingsCategory = "integrations"
	a.settingsTab = "channels"
	a.ensureSettingsTabVisible()
	if a.settingsTab == "channels" {
		t.Fatalf("channels tab must be hidden without manageChannels: %+v", a.channels)
	}
}

func TestChannelsSaveValidatesWorkDirAndReportsOfflineErrors(t *testing.T) {
	a := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true})
	a.setClient(nil)

	a.channels.WechatWorkDir = "   "
	a.saveChannelsSection("wechat")
	if a.channels.Saving != "" || !a.channels.StatusIsError || !strings.Contains(a.channels.Status, "工作目录") {
		t.Fatalf("empty wechat workDir save state = %+v", a.channels)
	}

	a.channels.Status = ""
	a.channels.StatusIsError = false
	a.channels.WechatWorkDir = "/home/user/wechat"
	a.saveChannelsSection("wechat")
	if a.channels.Saving != "" || !a.channels.StatusIsError || !strings.Contains(a.channels.Status, "尚未连接") {
		t.Fatalf("offline wechat save state = %+v", a.channels)
	}

	a.channels.Status = ""
	a.channels.FeishuWorkDir = ""
	a.saveChannelsSection("feishu")
	if a.channels.Saving != "" || !a.channels.StatusIsError || !strings.Contains(a.channels.Status, "工作目录") {
		t.Fatalf("empty feishu workDir save state = %+v", a.channels)
	}

	a.channels.Status = ""
	a.channels.FeishuWorkDir = "/home/user/feishu"
	a.saveChannelsSection("feishu")
	if a.channels.Saving != "" || !a.channels.StatusIsError || !strings.Contains(a.channels.Status, "尚未连接") {
		t.Fatalf("offline feishu save state = %+v", a.channels)
	}

	a.channels.Status = ""
	a.saveChannelsSection("artifact")
	if a.channels.Saving != "" || !a.channels.StatusIsError || !strings.Contains(a.channels.Status, "尚未连接") {
		t.Fatalf("offline artifact save state = %+v", a.channels)
	}
}

func TestChannelsHydrationClearsWriteOnlyInputs(t *testing.T) {
	a := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true})
	a.channels.WechatCredential = "typed-credential"
	a.channels.WechatClearCredential = true
	a.channels.FeishuAppID = "typed-app-id"
	a.channels.FeishuAppSecret = "typed-app-secret"
	a.channels.FeishuClearAppID = true
	a.channels.FeishuClearSecret = true
	a.channels.QQAppID = "typed-qq-id"
	a.channels.QQAppSecret = "typed-qq-secret"
	a.channels.QQClearAppID = true
	a.channels.QQClearSecret = true

	a.applyChannelsView(&channelsConfigView{
		Artifact: true,
		Wechat:   channelsWechatView{Enabled: true, WorkDir: "/wechat", CredentialConfigured: false},
		Feishu:   channelsFeishuView{Enabled: true, WorkDir: "/feishu", AppIDConfigured: true, AppSecretConfigured: false},
		QQ:       channelsQQView{Enabled: true, WorkDir: "/qq", AppIDConfigured: true, AppSecretConfigured: true},
	})
	if a.channels.WechatCredential != "" || a.channels.WechatClearCredential ||
		a.channels.FeishuAppID != "" || a.channels.FeishuAppSecret != "" ||
		a.channels.FeishuClearAppID || a.channels.FeishuClearSecret ||
		a.channels.QQAppID != "" || a.channels.QQAppSecret != "" ||
		a.channels.QQClearAppID || a.channels.QQClearSecret {
		t.Fatalf("write-only inputs must be cleared after hydration: %+v", a.channels)
	}
	if a.channels.WechatCredentialConfigured || !a.channels.FeishuAppIDConfigured || a.channels.FeishuAppSecretConfigured ||
		!a.channels.QQAppIDConfigured || !a.channels.QQAppSecretConfigured {
		t.Fatalf("configured flags = %+v", a.channels)
	}
}

func TestChannelsPanelSequenceGuardsAndInvalidation(t *testing.T) {
	a := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true})
	seq := atomic.LoadInt64(&a.channels.Seq)
	reloadSeq := atomic.LoadInt64(&a.reloadSeq)
	if !a.channelsPanelCurrent(seq, reloadSeq) {
		t.Fatal("current channels request should be accepted")
	}
	atomic.AddInt64(&a.reloadSeq, 1)
	if a.channelsPanelCurrent(seq, reloadSeq) {
		t.Fatal("a response from the previous ACP connection must be rejected")
	}

	b := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true})
	b.channels.Saving = "wechat"
	b.channels.Status = "正在保存 WeChat 配置…"
	b.channels.WechatCredential = "typed-secret"
	b.channels.FeishuAppSecret = "typed-secret"
	b.channels.WechatClearCredential = true
	b.channels.FeishuClearSecret = true
	oldSeq := atomic.LoadInt64(&b.channels.Seq)
	b.setSettingsTab("appearance")
	if atomic.LoadInt64(&b.channels.Seq) <= oldSeq {
		t.Fatal("leaving the channels tab must invalidate in-flight state")
	}
	if b.channels.Loaded || b.channels.Saving != "" || b.channels.Status != "" ||
		b.channels.WechatCredential != "" || b.channels.FeishuAppSecret != "" ||
		b.channels.WechatClearCredential || b.channels.FeishuClearSecret {
		t.Fatalf("channels state was not invalidated on tab exit: %+v", b.channels)
	}

	c := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true})
	c.closeSettings()
	if c.channels.Loaded || c.channels.Saving != "" {
		t.Fatalf("closing settings must invalidate channels state: %+v", c.channels)
	}

	d := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true})
	oldSeq = atomic.LoadInt64(&d.channels.Seq)
	d.setSettingsCategory("agent")
	if atomic.LoadInt64(&d.channels.Seq) <= oldSeq || d.channels.Loaded {
		t.Fatalf("changing settings category must invalidate channels state: %+v", d.channels)
	}

	e := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true})
	e.channels.Saving = "feishu"
	oldSeq = atomic.LoadInt64(&e.channels.Seq)
	e.setFeatures(nil)
	e.ensureSettingsTabVisible()
	if e.settingsTab == "channels" {
		t.Fatal("capability fallback did not leave the channels tab")
	}
	if atomic.LoadInt64(&e.channels.Seq) <= oldSeq || e.channels.Saving != "" {
		t.Fatalf("capability fallback must invalidate channels state: %+v", e.channels)
	}
}

func TestChannelsRuntimePanelGateAndControls(t *testing.T) {
	a := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true})
	tt := newTestWindow(t, a.view, 1180, 1100)
	for _, want := range []string{"消息通道服务", "扫码登录", "扫码连接", "启动服务", "刷新状态"} {
		if tt.HasExactText(want) {
			t.Fatalf("runtime/login control %q must be hidden without manageChannelRuntime: %q", want, tt.Texts())
		}
	}
	if a.channelsRuntimeCapable() {
		t.Fatal("manageChannelRuntime must be required for runtime controls")
	}
	a.startChannelsRuntimeLoad()
	if a.channels.RuntimeLoading || !strings.Contains(a.channels.RuntimeErr, "manageChannelRuntime") {
		t.Fatalf("gated runtime load = %+v", a.channels)
	}
	a.runChannelsRuntimeAction("start")
	if a.channels.RuntimeAction != "" || !strings.Contains(a.channels.RuntimeErr, "manageChannelRuntime") {
		t.Fatalf("gated runtime start = %+v", a.channels)
	}
	a.startChannelLogin("qq")
	if a.channels.QQLogin.Action != "" || !strings.Contains(a.channels.QQLogin.Err, "manageChannelRuntime") {
		t.Fatalf("gated qq login = %+v", a.channels.QQLogin)
	}

	b := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true, "manageChannelRuntime": true})
	b.channels.RuntimeLoaded = true
	b.channels.RuntimeStatus = channelsRuntimeStatus{
		Running: true,
		Channels: []channelsRuntimeChannel{
			{Name: "wechat", Enabled: true, Connected: true},
			{Name: "feishu", Enabled: true, Connected: false},
			{Name: "qq", Enabled: false, Connected: false},
		},
	}
	b.channels.RuntimeNotice = "消息通道服务已启动"
	b.channels.WechatLogin = channelsLoginState{
		Platform: "wechat", State: "pending", Message: "scan with WeChat",
	}
	b.channels.QQLogin = channelsLoginState{
		Platform: "qq", State: "scanned", Message: "confirm on QQ",
		QRDataURL: "data:image/png;base64,AAAA",
	}
	tt = newTestWindow(t, b.view, 1180, 1300)
	for _, want := range []string{
		"消息通道服务", "运行状态", "运行中", "WeChat", "Feishu", "QQ",
		"已启用", "未启用", "已连接", "未连接",
		"启动服务", "停止服务", "应用已保存配置", "刷新状态", "消息通道服务已启动",
		"扫码登录", "等待扫码", "等待二维码…", "已扫码，等待确认",
		"scan with WeChat", "confirm on QQ", "扫码连接", "刷新扫码状态", "取消扫码",
	} {
		if !textPresent(tt, want) {
			t.Fatalf("channels runtime panel missing %q: %q", want, tt.Texts())
		}
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "data:image/png") {
			t.Fatalf("QR data URL must never render as text: %q", tt.Texts())
		}
	}

	// A decoded QR image renders as an image without echoing the data URL.
	b.channels.QQLogin = channelsLoginState{
		Platform: "qq", State: "pending", Message: "confirm on QQ",
		QRDataURL: "data:image/png;base64,AAAA", QRImage: testBackgroundImage(t),
	}
	repaintAll()
	tt.Frame()
	if !textPresent(tt, "登录二维码") {
		t.Fatalf("decoded QR image was not rendered: %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "data:image/png") {
			t.Fatalf("QR data URL leaked while rendering an image: %q", tt.Texts())
		}
	}
}

func TestChannelsRuntimeAndLoginOfflineActions(t *testing.T) {
	a := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true, "manageChannelRuntime": true})
	a.setClient(nil)

	a.startChannelsRuntimeLoad()
	if a.channels.RuntimeLoading || !strings.Contains(a.channels.RuntimeErr, "尚未连接") {
		t.Fatalf("offline runtime status = %+v", a.channels)
	}
	a.channels.RuntimeErr = ""
	a.runChannelsRuntimeAction("apply")
	if a.channels.RuntimeAction != "" || !strings.Contains(a.channels.RuntimeErr, "尚未连接") {
		t.Fatalf("offline runtime apply = %+v", a.channels)
	}

	a.startChannelLogin("wechat")
	if a.channels.WechatLogin.Action != "" || !strings.Contains(a.channels.WechatLogin.Err, "尚未连接") {
		t.Fatalf("offline wechat login start = %+v", a.channels.WechatLogin)
	}
	a.channels.WechatLogin.Err = ""
	a.refreshChannelLogin("wechat")
	if a.channels.WechatLogin.Action != "" || !strings.Contains(a.channels.WechatLogin.Err, "尚未连接") {
		t.Fatalf("offline wechat login refresh = %+v", a.channels.WechatLogin)
	}
	a.channels.WechatLogin.Err = ""
	a.cancelChannelLogin("wechat")
	if a.channels.WechatLogin.Action != "" || !strings.Contains(a.channels.WechatLogin.Err, "尚未连接") {
		t.Fatalf("offline wechat login cancel = %+v", a.channels.WechatLogin)
	}

	a.channels.QQLogin.Err = ""
	a.runChannelLogin("qq", "bogus")
	if a.channels.QQLogin.Action != "" || !strings.Contains(a.channels.QQLogin.Err, "不支持的扫码登录操作") {
		t.Fatalf("invalid qq login action = %+v", a.channels.QQLogin)
	}
	a.channels.Status = ""
	a.channels.StatusIsError = false
	a.runChannelLogin("bad", "start")
	if !a.channels.StatusIsError || !strings.Contains(a.channels.Status, "不支持的扫码登录平台") {
		t.Fatalf("invalid login platform = %+v", a.channels)
	}
}

func TestChannelsRuntimeAndLoginSequenceGuards(t *testing.T) {
	a := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true, "manageChannelRuntime": true})
	runtimeSeq := atomic.LoadInt64(&a.channels.RuntimeSeq)
	reloadSeq := atomic.LoadInt64(&a.reloadSeq)
	if !a.channelsRuntimeCurrent(runtimeSeq, reloadSeq) {
		t.Fatal("current runtime response should be accepted")
	}
	atomic.AddInt64(&a.reloadSeq, 1)
	if a.channelsRuntimeCurrent(runtimeSeq, reloadSeq) {
		t.Fatal("runtime response from the previous ACP connection must be rejected")
	}

	loginSeq := atomic.LoadInt64(&a.channels.WechatLogin.Seq)
	reloadSeq = atomic.LoadInt64(&a.reloadSeq)
	if !a.channelsLoginCurrent("wechat", loginSeq, reloadSeq) {
		t.Fatal("current login response should be accepted")
	}
	atomic.AddInt64(&a.reloadSeq, 1)
	if a.channelsLoginCurrent("wechat", loginSeq, reloadSeq) {
		t.Fatal("login response from the previous ACP connection must be rejected")
	}

	b := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true, "manageChannelRuntime": true})
	b.channels.RuntimeLoaded = true
	b.channels.RuntimeAction = "start"
	b.channels.RuntimeNotice = "消息通道服务已启动"
	b.channels.WechatLogin.State = "connected"
	b.channels.QQLogin.State = "pending"
	oldRuntime := atomic.LoadInt64(&b.channels.RuntimeSeq)
	oldWechat := atomic.LoadInt64(&b.channels.WechatLogin.Seq)
	oldQQ := atomic.LoadInt64(&b.channels.QQLogin.Seq)
	b.setSettingsTab("appearance")
	if atomic.LoadInt64(&b.channels.RuntimeSeq) <= oldRuntime ||
		atomic.LoadInt64(&b.channels.WechatLogin.Seq) <= oldWechat ||
		atomic.LoadInt64(&b.channels.QQLogin.Seq) <= oldQQ {
		t.Fatal("leaving the channels tab must invalidate runtime and login generations")
	}
	if b.channels.RuntimeLoaded || b.channels.RuntimeAction != "" || b.channels.RuntimeNotice != "" ||
		b.channels.WechatLogin.State != "" || b.channels.QQLogin.State != "" {
		t.Fatalf("runtime/login state was not invalidated on tab exit: %+v", b.channels)
	}
}

func TestEnglishChannelsRuntimeAndLoginHaveNoUntranslatedChinese(t *testing.T) {
	SetLocale("en")
	t.Cleanup(func() { SetLocale("zh") })
	a := channelsTestApp(t, map[string]bool{"manageChannels": true, "manageQQChannel": true, "manageChannelRuntime": true})
	SetLocale("en")
	a.channels.RuntimeLoaded = true
	a.channels.RuntimeStatus = channelsRuntimeStatus{
		Running: true,
		Channels: []channelsRuntimeChannel{
			{Name: "wechat", Enabled: true, Connected: true},
			{Name: "feishu", Enabled: true, Connected: false},
			{Name: "qq", Enabled: false, Connected: false},
		},
	}
	a.channels.RuntimeAction = "start"
	a.channels.RuntimeErr = "读取消息通道运行状态失败：boom"
	a.channels.RuntimeNotice = "消息通道服务已启动"
	a.channels.WechatLogin = channelsLoginState{
		Platform: "wechat", State: "pending", Action: "start", Message: "scan",
		Err: "二维码数据无效：bad",
	}
	a.channels.QQLogin = channelsLoginState{
		Platform: "qq", State: "error", Err: "扫码登录失败：boom",
	}
	tt := newTestWindow(t, a.view, 1180, 1400)
	tt.SetSystemMenus(true)
	assertNoChineseUI(t, "channels runtime/login", tt.Texts())
	for _, want := range []string{
		"Channel service", "Start service", "Stop service", "Apply saved config", "Refresh status",
		"QR login", "Scan to connect", "Refresh scan status", "Cancel scan",
		"Waiting for scan", "Login failed", "Starting channel service…", "Requesting QR code…",
	} {
		if !textPresent(tt, want) {
			t.Fatalf("english channels runtime/login missing %q: %q", want, tt.Texts())
		}
	}
}

func TestChannelsQQRequiresAdvertisedCapability(t *testing.T) {
	a := channelsTestApp(t, map[string]bool{"manageChannels": true})
	window := newTestWindow(t, a.view, 1180, 1000)
	if textPresent(window, "保存 QQ 配置") {
		t.Fatal("QQ config shown by an older runtime")
	}
	a.saveChannelsSection("qq")
	if a.channels.Saving != "" || !a.channels.StatusIsError {
		t.Fatal("QQ save bypassed capability gate")
	}
}
