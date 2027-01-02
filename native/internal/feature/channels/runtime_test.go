package channels

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/feature/hosttest"
	"github.com/oschina/mothx/native/internal/i18n"
)

func TestPanelInvalidateResetsRuntimeAndLogins(t *testing.T) {
	panel := NewPanel()
	panel.RuntimeSeq = 4
	panel.RuntimeLoaded = true
	panel.RuntimeLoading = true
	panel.RuntimeAction = "start"
	panel.RuntimeStatus = RuntimeStatus{Running: true, Channels: []RuntimeChannel{{Name: "qq", Enabled: true}}}
	panel.RuntimeErr = "boom"
	panel.RuntimeNotice = "ok"
	panel.WechatLogin.Seq = 5
	panel.WechatLogin.State = "pending"
	panel.WechatLogin.QRDataURL = "data:image/png;base64,AAAA"
	panel.WechatLogin.Message = "scan"
	panel.WechatLogin.Err = "err"
	panel.WechatLogin.Action = "start"
	panel.QQLogin.Seq = 6
	panel.QQLogin.State = "connected"
	panel.pendingSectionRefresh = "qq"
	panel.SectionRefreshSeq = 2

	panel.Invalidate()

	if panel.RuntimeSeq != 5 || panel.RuntimeLoaded || panel.RuntimeLoading || panel.RuntimeAction != "" ||
		panel.RuntimeStatus.Running || len(panel.RuntimeStatus.Channels) != 0 ||
		panel.RuntimeErr != "" || panel.RuntimeNotice != "" {
		t.Fatalf("runtime state was not invalidated: %+v", panel.State)
	}
	if panel.WechatLogin.Seq != 6 || panel.WechatLogin.Platform != LoginPlatformWechat ||
		panel.WechatLogin.State != "" || panel.WechatLogin.QRDataURL != "" ||
		panel.WechatLogin.QRImage != nil || panel.WechatLogin.Message != "" ||
		panel.WechatLogin.Err != "" || panel.WechatLogin.Action != "" {
		t.Fatalf("wechat login state was not invalidated: %+v", panel.WechatLogin)
	}
	if panel.QQLogin.Seq != 7 || panel.QQLogin.Platform != LoginPlatformQQ || panel.QQLogin.State != "" {
		t.Fatalf("qq login state was not invalidated: %+v", panel.QQLogin)
	}
	if panel.pendingSectionRefresh != "" || panel.SectionRefreshSeq != 3 {
		t.Fatalf("section refresh state was not invalidated: pending=%q seq=%d",
			panel.pendingSectionRefresh, panel.SectionRefreshSeq)
	}
}

func TestRuntimeAndLoginCurrentGuardGenerationsNotVisibility(t *testing.T) {
	panel := NewPanel()
	h := hosttest.New()
	h.SettingsVisible = true
	h.SettingsTabName = "channels"
	h.Reload = 7
	panel.RuntimeSeq = 5
	panel.WechatLogin.Seq = 3
	panel.QQLogin.Seq = 4

	if !panel.RuntimeCurrent(h, 5, 7) {
		t.Fatal("fresh runtime response rejected")
	}
	if panel.RuntimeCurrent(h, 4, 7) || panel.RuntimeCurrent(h, 5, 6) {
		t.Fatal("stale runtime response accepted")
	}
	if !panel.LoginCurrent(h, LoginPlatformWechat, 3, 7) {
		t.Fatal("fresh wechat login response rejected")
	}
	if panel.LoginCurrent(h, LoginPlatformWechat, 2, 7) || panel.LoginCurrent(h, LoginPlatformWechat, 3, 6) {
		t.Fatal("stale wechat login response accepted")
	}
	if !panel.LoginCurrent(h, LoginPlatformQQ, 4, 7) {
		t.Fatal("fresh qq login response rejected")
	}
	if panel.LoginCurrent(h, "unknown", 4, 7) {
		t.Fatal("unknown platform must not have a login generation")
	}
	h.SettingsVisible = false
	if !panel.RuntimeCurrent(h, 5, 7) || !panel.LoginCurrent(h, LoginPlatformQQ, 4, 7) {
		t.Fatal("a still-current response must still apply after the surface closes; otherwise its busy flag latches")
	}
}

func TestRuntimeCapabilityGateAndOfflineErrors(t *testing.T) {
	panel := NewPanel()
	h := hosttest.New()
	h.SettingsVisible = true
	h.SettingsTabName = "channels"
	h.Features["manageChannels"] = true

	if panel.RuntimeCapable(h) {
		t.Fatal("runtime must require manageChannelRuntime")
	}
	panel.StartRuntimeLoad(h)
	if panel.RuntimeLoading || !panel.RuntimeLoaded || !strings.Contains(panel.RuntimeErr, "manageChannelRuntime") {
		t.Fatalf("gated runtime load = %+v", panel.State)
	}
	panel.RuntimeErr = ""
	panel.StartRuntime(h)
	if panel.RuntimeAction != "" || !strings.Contains(panel.RuntimeErr, "manageChannelRuntime") {
		t.Fatalf("gated runtime start = %+v", panel.State)
	}
	panel.RuntimeErr = ""
	panel.StartLogin(h, LoginPlatformQQ)
	if panel.QQLogin.Action != "" || !strings.Contains(panel.QQLogin.Err, "manageChannelRuntime") {
		t.Fatalf("gated qq login = %+v", panel.QQLogin)
	}

	h.Features["manageChannelRuntime"] = true
	if !panel.RuntimeCapable(h) {
		t.Fatal("runtime capability did not follow manageChannelRuntime")
	}
	panel.StartRuntimeLoad(h)
	if panel.RuntimeLoading || !strings.Contains(panel.RuntimeErr, "尚未连接到 MothX ACP") {
		t.Fatalf("offline runtime status = %+v", panel.State)
	}
	panel.RuntimeErr = ""
	panel.StartRuntime(h)
	if panel.RuntimeAction != "" || !strings.Contains(panel.RuntimeErr, "尚未连接到 MothX ACP") {
		t.Fatalf("offline runtime start = %+v", panel.State)
	}
	panel.RuntimeErr = ""
	panel.StopRuntime(h)
	if panel.RuntimeAction != "" || !strings.Contains(panel.RuntimeErr, "尚未连接到 MothX ACP") {
		t.Fatalf("offline runtime stop = %+v", panel.State)
	}
	panel.RuntimeErr = ""
	panel.ApplyRuntime(h)
	if panel.RuntimeAction != "" || !strings.Contains(panel.RuntimeErr, "尚未连接到 MothX ACP") {
		t.Fatalf("offline runtime apply = %+v", panel.State)
	}
	panel.QQLogin.Err = ""
	panel.StartLogin(h, LoginPlatformQQ)
	if panel.QQLogin.Action != "" || !strings.Contains(panel.QQLogin.Err, "尚未连接到 MothX ACP") {
		t.Fatalf("offline qq login start = %+v", panel.QQLogin)
	}
	panel.QQLogin.Err = ""
	panel.RefreshLogin(h, LoginPlatformQQ)
	if panel.QQLogin.Action != "" || !strings.Contains(panel.QQLogin.Err, "尚未连接到 MothX ACP") {
		t.Fatalf("offline qq login refresh = %+v", panel.QQLogin)
	}
	panel.QQLogin.Err = ""
	panel.CancelLogin(h, LoginPlatformQQ)
	if panel.QQLogin.Action != "" || !strings.Contains(panel.QQLogin.Err, "尚未连接到 MothX ACP") {
		t.Fatalf("offline qq login cancel = %+v", panel.QQLogin)
	}
}

func TestRuntimeAndLoginRejectInvalidActionsLocally(t *testing.T) {
	panel := NewPanel()
	h := hosttest.New()
	h.Features["manageChannels"] = true
	h.Features["manageChannelRuntime"] = true

	panel.RunRuntimeAction(h, "bogus")
	if !strings.Contains(panel.RuntimeErr, "不支持的通道服务操作") || panel.RuntimeAction != "" {
		t.Fatalf("invalid runtime action = %+v", panel.State)
	}

	panel.RunLogin(h, "bogus", LoginActionStart)
	if !strings.Contains(panel.Status, "不支持的扫码登录平台") || !panel.StatusIsError {
		t.Fatalf("invalid login platform = %+v", panel.State)
	}
	panel.Status = ""
	panel.StatusIsError = false
	panel.RunLogin(h, LoginPlatformWechat, "bogus")
	if !strings.Contains(panel.WechatLogin.Err, "不支持的扫码登录操作") || panel.WechatLogin.Action != "" {
		t.Fatalf("invalid login action = %+v", panel.WechatLogin)
	}
}

func TestParseRuntimeStatus(t *testing.T) {
	status, err := ParseRuntimeStatus(json.RawMessage(`{
		"running": true,
		"channels": [
			{"name": "wechat", "enabled": true, "connected": false},
			{"name": "feishu", "enabled": false, "connected": false},
			{"name": "qq", "enabled": true, "connected": true}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !status.Running || len(status.Channels) != 3 {
		t.Fatalf("runtime status = %+v", status)
	}
	if got := status.Channels[2]; got.Name != "qq" || !got.Enabled || !got.Connected {
		t.Fatalf("qq runtime channel = %+v", got)
	}
	if _, err := ParseRuntimeStatus(json.RawMessage(`{"running":`)); err == nil {
		t.Fatal("malformed runtime status must be rejected")
	}
	empty, err := ParseRuntimeStatus(json.RawMessage(`{"running": false}`))
	if err != nil || empty.Running || len(empty.Channels) != 0 {
		t.Fatalf("empty runtime status = %+v, %v", empty, err)
	}
}

func TestParseLoginResponseIsSecretFreeAndValidated(t *testing.T) {
	raw := json.RawMessage(`{
		"platform": "qq",
		"state": "pending",
		"qrDataUrl": "data:image/png;base64,AAAA",
		"message": "scan the code",
		"appId": "secret-app-id",
		"appSecret": "secret-app-secret",
		"credPath": "/secret/cred.json"
	}`)
	view, err := ParseLoginResponse(raw, LoginPlatformQQ)
	if err != nil {
		t.Fatal(err)
	}
	if view.Platform != "qq" || view.State != "pending" ||
		view.QRDataURL != "data:image/png;base64,AAAA" || view.Message != "scan the code" {
		t.Fatalf("login view = %+v", view)
	}
	encoded, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-app-id", "secret-app-secret", "/secret/cred.json", "appSecret", "credPath"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("login response projection leaked %q: %s", secret, encoded)
		}
	}

	for _, state := range []string{"idle", "pending", "scanned", "connected", "expired", "cancelled", "error"} {
		if _, err := ParseLoginResponse(json.RawMessage(`{"platform":"wechat","state":"`+state+`"}`), LoginPlatformWechat); err != nil {
			t.Fatalf("valid login state %q rejected: %v", state, err)
		}
	}
	for name, raw := range map[string]string{
		"malformed":       `{"platform":`,
		"bad state":       `{"platform":"qq","state":"starting"}`,
		"bad platform":    `{"platform":"slack","state":"pending"}`,
		"platform switch": `{"platform":"wechat","state":"pending"}`,
	} {
		if _, err := ParseLoginResponse(json.RawMessage(raw), LoginPlatformQQ); err == nil {
			t.Fatalf("%s login response must be rejected", name)
		}
	}
}

func TestDecodeQRCodeDataURLBoundedPNG(t *testing.T) {
	valid := testQRPNG(t, 8, 8, png.BestSpeed)
	source, err := DecodeQRCodeDataURL("data:image/png;base64," + base64.StdEncoding.EncodeToString(valid))
	if err != nil {
		t.Fatal(err)
	}
	if source == nil {
		t.Fatal("decoded QR image is nil")
	}
	if w, h := ui.ImageSize(source); w != 8 || h != 8 {
		t.Fatalf("decoded QR size = %vx%v, want 8x8", w, h)
	}
}

func TestDecodeQRCodeDataURLRejectsUnsafeOrOversized(t *testing.T) {
	valid := base64.StdEncoding.EncodeToString(testQRPNG(t, 2, 2, png.BestSpeed))
	oversized := strings.Repeat("A", base64.StdEncoding.EncodedLen(MaxQRCodeImageBytes)+4)
	tooManyPixels := base64.StdEncoding.EncodeToString(testQRPNG(t, 2049, 2048, png.BestSpeed))

	cases := map[string]string{
		"empty":           "",
		"http url":        "https://example.com/qr.png",
		"file url":        "file:///tmp/qr.png",
		"missing comma":   "data:image/png;base64",
		"empty body":      "data:image/png;base64,",
		"wrong media":     "data:image/svg+xml;base64," + valid,
		"wrong encoding":  "data:image/png," + valid,
		"bad base64":      "data:image/png;base64,!!!!",
		"not png":         "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("not a png")),
		"oversized":       "data:image/png;base64," + oversized,
		"too many pixels": "data:image/png;base64," + tooManyPixels,
	}
	for name, dataURL := range cases {
		if _, err := DecodeQRCodeDataURL(dataURL); err == nil {
			t.Fatalf("unsafe/oversized QR %q was accepted", name)
		}
	}
}

func TestAfterLoginConnectedDefersSectionRefresh(t *testing.T) {
	panel := NewPanel()
	h := hosttest.New()
	h.Features["manageChannels"] = true
	h.Features["manageChannelRuntime"] = true
	if got := loginSection(LoginPlatformQQ); got != "qq" {
		t.Fatalf("qq login section = %q", got)
	}

	panel.Saving = "feishu"
	panel.afterLoginConnected(h, LoginPlatformQQ, h.Reload)
	if panel.pendingSectionRefresh != "qq" {
		t.Fatalf("connected login did not defer while saving: %+v", panel.State)
	}
	panel.Loading = true
	panel.flushPendingSectionRefresh(h)
	if panel.pendingSectionRefresh != "qq" {
		t.Fatalf("deferred refresh started while another load was active: %+v", panel.State)
	}
	panel.Loading = false
	panel.Saving = ""
	panel.flushPendingSectionRefresh(h)
	if panel.pendingSectionRefresh != "" {
		t.Fatalf("deferred refresh did not clear: %+v", panel.State)
	}
}

func TestChannelRuntimeAndLoginLabelsLocalize(t *testing.T) {
	i18n.SetLocale("en")
	t.Cleanup(func() { i18n.SetLocale("zh") })

	if got := LoginStateLabel("pending"); got != "Waiting for scan" {
		t.Fatalf("pending label = %q", got)
	}
	if got := LoginStateLabel("connected"); got != "Connected" {
		t.Fatalf("connected label = %q", got)
	}
	if got := LoginStateLabel("cancelled"); got != "Cancelled" {
		t.Fatalf("cancelled label = %q", got)
	}
	if got := LoginStateLabel("error"); got != "Login failed" {
		t.Fatalf("error label = %q", got)
	}
	if got := LoginActionLabel(LoginActionStart); got != "Requesting QR code…" {
		t.Fatalf("start action label = %q", got)
	}
	if got := RuntimeActionLabel("stop"); got != "Stopping channel service…" {
		t.Fatalf("stop action label = %q", got)
	}
	for raw, want := range map[string]string{
		"启动消息通道服务失败：boom":                        "Failed to start channel service: boom",
		"二维码数据无效：bad":                            "Invalid QR code data: bad",
		"控制 WeChat、Feishu 和 QQ 会话是否可发布并发送生成的制品。": "Controls whether WeChat, Feishu and QQ sessions may publish and send generated artifacts.",
	} {
		if got := i18n.T(raw); got != want {
			t.Fatalf("translation of %q = %q, want %q", raw, got, want)
		}
	}
}

func testQRPNG(t *testing.T, width, height int, level png.CompressionLevel) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, width, height))
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: level}
	if err := encoder.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
