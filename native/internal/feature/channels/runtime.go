package channels

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/feature/host"
	"github.com/oschina/mothx/native/internal/i18n"
)

// This file owns the Native projections of the live channel runtime contract
// (mothx/manage/channels/status, /start, /stop, /apply) and QR login
// (mothx/manage/channels/login). All of these methods are separately gated by
// manageChannelRuntime. Configuration reads and saves stay config-only: only an
// explicit runtime action asks the ACP child to start or stop the shared
// channel service, and only an explicit QR login action starts a scan session.
// No network requests, filesystem access, shell commands or client timers are
// used here.

const (
	LoginPlatformWechat = "wechat"
	LoginPlatformQQ     = "qq"

	LoginActionStart  = "start"
	LoginActionStatus = "status"
	LoginActionCancel = "cancel"

	runtimeActionStart = "start"
	runtimeActionStop  = "stop"
	runtimeActionApply = "apply"

	methodChannelsStatus = "mothx/manage/channels/status"
	methodChannelsStart  = "mothx/manage/channels/start"
	methodChannelsStop   = "mothx/manage/channels/stop"
	methodChannelsApply  = "mothx/manage/channels/apply"
	methodChannelsLogin  = "mothx/manage/channels/login"

	runtimeUnsupportedMessage = "当前运行时不支持消息通道运行控制（manageChannelRuntime）。"

	// MaxQRCodeImageBytes bounds the decoded PNG behind a QR data URL.
	MaxQRCodeImageBytes = 4 << 20
	// MaxQRCodeImagePixels bounds the decoded dimensions of a QR image so a
	// compressed image cannot force an unbounded allocation in the decoder.
	MaxQRCodeImagePixels = 4 << 20
)

// RuntimeChannel mirrors one entry in a channels status response.
type RuntimeChannel struct {
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	Connected bool   `json:"connected"`
}

// RuntimeStatus mirrors the mothx/manage/channels/{status,start,stop,apply}
// response.
type RuntimeStatus struct {
	Running  bool             `json:"running"`
	Channels []RuntimeChannel `json:"channels"`
}

// LoginView mirrors the secret-free mothx/manage/channels/login response.
// Credentials are persisted by the Runtime; the RPC never returns them and
// this projection deliberately has no secret field.
type LoginView struct {
	Platform  string `json:"platform"`
	State     string `json:"state"`
	QRDataURL string `json:"qrDataUrl,omitempty"`
	Message   string `json:"message,omitempty"`
}

// LoginState is the Native projection of one platform's QR login session.
type LoginState struct {
	Platform  string
	State     string
	QRDataURL string
	// QRImage is decoded locally from QRDataURL with a bounded decoder. The
	// URL is never fetched; only data:image/png;base64 payloads are accepted.
	QRImage ui.ImageSource
	Message string
	Err     string
	// Action names the in-flight login RPC ("start", "status", "cancel"), or
	// is empty when no login action is running.
	Action string
	Seq    int64
}

type runtimeActionSpec struct {
	method  string
	running string
	failure string
	notice  string
}

var runtimeActionSpecs = map[string]runtimeActionSpec{
	runtimeActionStart: {
		method:  methodChannelsStart,
		running: "正在启动消息通道服务…",
		failure: "启动消息通道服务失败：",
		notice:  "消息通道服务已启动",
	},
	runtimeActionStop: {
		method:  methodChannelsStop,
		running: "正在停止消息通道服务…",
		failure: "停止消息通道服务失败：",
		notice:  "消息通道服务已停止",
	},
	runtimeActionApply: {
		method:  methodChannelsApply,
		running: "正在应用已保存的消息通道配置…",
		failure: "应用已保存的消息通道配置失败：",
		notice:  "已应用已保存的消息通道配置",
	},
}

func (p *Panel) RuntimeCapable(h host.Base) bool {
	return h.FeatureEnabled("manageChannelRuntime")
}

// RuntimeCurrent reports whether an async runtime response still owns this
// panel generation. Visibility is deliberately not part of the guard: a
// still-current response must apply and release its busy flag even after the
// tab closes, while Invalidate abandons the generation.
func (p *Panel) RuntimeCurrent(h Host, seq, reloadSeq int64) bool {
	return seq == atomic.LoadInt64(&p.RuntimeSeq) &&
		reloadSeq == h.ReloadSequence()
}

func (p *Panel) resetRuntimeView() {
	atomic.AddInt64(&p.RuntimeSeq, 1)
	p.RuntimeLoaded = false
	p.RuntimeLoading = false
	p.RuntimeAction = ""
	p.RuntimeStatus = RuntimeStatus{}
	p.RuntimeErr = ""
	p.RuntimeNotice = ""
}

// StartRuntimeLoad refreshes the read-only status projection. It is the only
// way status is read besides an explicit runtime action, and it never starts
// the service.
func (p *Panel) StartRuntimeLoad(h Host) {
	if !h.SettingsOpen() || h.SettingsTab() != "channels" {
		return
	}
	if p.RuntimeLoading || p.RuntimeAction != "" {
		return
	}
	if !p.RuntimeCapable(h) {
		atomic.AddInt64(&p.RuntimeSeq, 1)
		p.RuntimeLoaded = true
		p.RuntimeLoading = false
		p.RuntimeStatus = RuntimeStatus{}
		p.RuntimeErr = runtimeUnsupportedMessage
		p.RuntimeNotice = ""
		return
	}
	client := h.ACP()
	if client == nil {
		atomic.AddInt64(&p.RuntimeSeq, 1)
		p.RuntimeLoaded = true
		p.RuntimeLoading = false
		p.RuntimeErr = "读取消息通道运行状态失败：尚未连接到 MothX ACP。"
		p.RuntimeNotice = ""
		return
	}
	seq := atomic.AddInt64(&p.RuntimeSeq, 1)
	startReloadSeq := h.ReloadSequence()
	p.RuntimeLoading = true
	p.RuntimeErr = ""
	p.RuntimeNotice = ""
	go func() {
		raw, err := client.Call(methodChannelsStatus, map[string]any{})
		var status RuntimeStatus
		parseFailure := false
		if err == nil {
			status, err = ParseRuntimeStatus(raw)
			parseFailure = err != nil
		}
		h.Dispatch(func() {
			if !p.RuntimeCurrent(h, seq, startReloadSeq) {
				return
			}
			p.RuntimeLoading = false
			if err != nil {
				if parseFailure {
					p.RuntimeErr = "消息通道运行状态响应无效：" + err.Error()
				} else {
					p.RuntimeErr = "读取消息通道运行状态失败：" + err.Error()
				}
				return
			}
			p.RuntimeStatus = status
			p.RuntimeLoaded = true
			p.RuntimeErr = ""
		})
	}()
}

// RunRuntimeAction performs one explicit start/stop/apply request. The shared
// Runtime returns the resulting status, which replaces the local projection.
func (p *Panel) RunRuntimeAction(h Host, action string) {
	action = strings.TrimSpace(action)
	spec, ok := runtimeActionSpecs[action]
	if !ok {
		p.RuntimeErr = "不支持的通道服务操作：" + action
		p.RuntimeNotice = ""
		return
	}
	if !p.RuntimeCapable(h) {
		p.RuntimeErr = runtimeUnsupportedMessage
		p.RuntimeNotice = ""
		return
	}
	if p.RuntimeLoading || p.RuntimeAction != "" {
		return
	}
	client := h.ACP()
	if client == nil {
		p.RuntimeErr = spec.failure + "尚未连接到 MothX ACP。"
		p.RuntimeNotice = ""
		return
	}
	seq := atomic.AddInt64(&p.RuntimeSeq, 1)
	startReloadSeq := h.ReloadSequence()
	p.RuntimeAction = action
	p.RuntimeErr = ""
	p.RuntimeNotice = ""
	go func() {
		raw, err := client.Call(spec.method, map[string]any{})
		var status RuntimeStatus
		parseFailure := false
		if err == nil {
			status, err = ParseRuntimeStatus(raw)
			parseFailure = err != nil
		}
		h.Dispatch(func() {
			if !p.RuntimeCurrent(h, seq, startReloadSeq) {
				return
			}
			p.RuntimeAction = ""
			if err != nil {
				if parseFailure {
					p.RuntimeErr = "消息通道运行状态响应无效：" + err.Error()
				} else {
					p.RuntimeErr = spec.failure + err.Error()
				}
				return
			}
			p.RuntimeStatus = status
			p.RuntimeLoaded = true
			p.RuntimeErr = ""
			p.RuntimeNotice = spec.notice
		})
	}()
}

func (p *Panel) StartRuntime(h Host) { p.RunRuntimeAction(h, runtimeActionStart) }
func (p *Panel) StopRuntime(h Host)  { p.RunRuntimeAction(h, runtimeActionStop) }
func (p *Panel) ApplyRuntime(h Host) { p.RunRuntimeAction(h, runtimeActionApply) }

// ParseRuntimeStatus decodes the status response and rejects malformed JSON.
func ParseRuntimeStatus(raw json.RawMessage) (RuntimeStatus, error) {
	var status RuntimeStatus
	if err := json.Unmarshal(raw, &status); err != nil {
		return RuntimeStatus{}, err
	}
	return status, nil
}

func RuntimeActionLabel(action string) string {
	if spec, ok := runtimeActionSpecs[action]; ok {
		return i18n.T(spec.running)
	}
	return ""
}

func RuntimeChannelLabel(name string) string {
	switch name {
	case LoginPlatformWechat:
		return "WeChat"
	case "feishu":
		return "Feishu"
	case LoginPlatformQQ:
		return "QQ"
	default:
		return name
	}
}

func (p *Panel) loginState(platform string) *LoginState {
	switch platform {
	case LoginPlatformWechat:
		return &p.WechatLogin
	case LoginPlatformQQ:
		return &p.QQLogin
	default:
		return nil
	}
}

// LoginStateFor exposes the per-platform login projection for views and tests.
func (p *Panel) LoginStateFor(platform string) *LoginState {
	return p.loginState(platform)
}

func (p *Panel) resetLoginState(platform string) {
	state := p.loginState(platform)
	if state == nil {
		return
	}
	seq := atomic.AddInt64(&state.Seq, 1)
	*state = LoginState{Platform: platform, Seq: seq}
}

// LoginCurrent reports whether an async login response still owns the
// platform's login generation and the current ACP connection.
func (p *Panel) LoginCurrent(h Host, platform string, seq, reloadSeq int64) bool {
	state := p.loginState(platform)
	if state == nil {
		return false
	}
	return seq == atomic.LoadInt64(&state.Seq) &&
		reloadSeq == h.ReloadSequence()
}

func ValidLoginPlatform(platform string) bool {
	switch platform {
	case LoginPlatformWechat, LoginPlatformQQ:
		return true
	default:
		return false
	}
}

func ValidLoginAction(action string) bool {
	switch action {
	case LoginActionStart, LoginActionStatus, LoginActionCancel:
		return true
	default:
		return false
	}
}

func ValidLoginState(state string) bool {
	switch state {
	case "idle", "pending", "scanned", "connected", "expired", "cancelled", "error":
		return true
	default:
		return false
	}
}

// ParseLoginResponse decodes the secret-free login response and validates the
// platform/state vocabulary. Unknown states are rejected rather than rendered.
func ParseLoginResponse(raw json.RawMessage, expectedPlatform string) (LoginView, error) {
	var view LoginView
	if err := json.Unmarshal(raw, &view); err != nil {
		return LoginView{}, err
	}
	expectedPlatform = strings.TrimSpace(expectedPlatform)
	platform := strings.TrimSpace(view.Platform)
	if platform == "" {
		platform = expectedPlatform
	}
	if !ValidLoginPlatform(platform) {
		return LoginView{}, fmt.Errorf("unsupported login platform %q", platform)
	}
	if expectedPlatform != "" && platform != expectedPlatform {
		return LoginView{}, fmt.Errorf("login platform mismatch: got %q, want %q", platform, expectedPlatform)
	}
	view.Platform = platform
	view.State = strings.TrimSpace(view.State)
	if !ValidLoginState(view.State) {
		return LoginView{}, fmt.Errorf("unsupported login state %q", view.State)
	}
	view.QRDataURL = strings.TrimSpace(view.QRDataURL)
	view.Message = strings.TrimSpace(view.Message)
	return view, nil
}

// DecodeQRCodeDataURL decodes a bounded PNG data URL locally. It never fetches
// a URL: non-data URLs, non-PNG payloads, oversized base64 strings and images
// over the byte or pixel budget are rejected before or during decoding.
func DecodeQRCodeDataURL(dataURL string) (ui.ImageSource, error) {
	raw := strings.TrimSpace(dataURL)
	if raw == "" {
		return nil, fmt.Errorf("empty QR data URL")
	}
	header, body, ok := strings.Cut(raw, ",")
	if !ok {
		return nil, fmt.Errorf("invalid QR data URL")
	}
	header = strings.ToLower(strings.TrimSpace(header))
	if !strings.HasPrefix(header, "data:") {
		return nil, fmt.Errorf("QR must be a data URL")
	}
	media, params, ok := strings.Cut(strings.TrimPrefix(header, "data:"), ";")
	if !ok || strings.TrimSpace(media) != "image/png" || !strings.EqualFold(strings.TrimSpace(params), "base64") {
		return nil, fmt.Errorf("QR data URL must be base64 PNG")
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, fmt.Errorf("empty QR image")
	}
	if len(body) > base64.StdEncoding.EncodedLen(MaxQRCodeImageBytes) {
		return nil, fmt.Errorf("QR image exceeds %d bytes", MaxQRCodeImageBytes)
	}
	data, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(body)
	}
	if err != nil {
		return nil, fmt.Errorf("invalid QR base64: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("empty QR image")
	}
	if len(data) > MaxQRCodeImageBytes {
		return nil, fmt.Errorf("QR image exceeds %d bytes", MaxQRCodeImageBytes)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("invalid QR image: %w", err)
	}
	if config.Width <= 0 || config.Height <= 0 ||
		int64(config.Width)*int64(config.Height) > MaxQRCodeImagePixels {
		return nil, fmt.Errorf("QR image dimensions exceed the %d-pixel budget", MaxQRCodeImagePixels)
	}
	decoded, err := ui.DecodeImage(data)
	if err != nil {
		return nil, fmt.Errorf("invalid QR image: %w", err)
	}
	return decoded, nil
}

func LoginStateLabel(state string) string {
	switch state {
	case "idle":
		return i18n.T("未开始扫码")
	case "pending":
		return i18n.T("等待扫码")
	case "scanned":
		return i18n.T("已扫码，等待确认")
	case "connected":
		return i18n.T("已连接")
	case "expired":
		return i18n.T("二维码已过期")
	case "cancelled":
		return i18n.T("已取消")
	case "error":
		return i18n.T("登录失败")
	default:
		return i18n.T("未知")
	}
}

// RunLogin issues one explicit QR-login action for a platform. The response is
// parsed and its QR image decoded off the UI thread, then applied only if the
// generation and ACP connection are still current.
func (p *Panel) RunLogin(h Host, platform, action string) {
	platform = strings.TrimSpace(platform)
	action = strings.TrimSpace(action)
	state := p.loginState(platform)
	if state == nil {
		p.Status = "不支持的扫码登录平台：" + platform
		p.StatusIsError = true
		return
	}
	if !p.RuntimeCapable(h) {
		state.Err = runtimeUnsupportedMessage
		return
	}
	if state.Action != "" {
		return
	}
	if !ValidLoginAction(action) {
		state.Err = "不支持的扫码登录操作：" + action
		return
	}
	client := h.ACP()
	if client == nil {
		state.Err = "扫码登录失败：尚未连接到 MothX ACP。"
		return
	}
	seq := atomic.AddInt64(&state.Seq, 1)
	startReloadSeq := h.ReloadSequence()
	state.Action = action
	state.Err = ""
	params := map[string]any{"platform": platform, "action": action}
	go func() {
		raw, callErr := client.Call(methodChannelsLogin, params)
		var (
			view     LoginView
			qrImage  ui.ImageSource
			parseErr error
			qrErr    error
		)
		if callErr == nil {
			view, parseErr = ParseLoginResponse(raw, platform)
			if parseErr == nil && view.QRDataURL != "" {
				qrImage, qrErr = DecodeQRCodeDataURL(view.QRDataURL)
			}
		}
		h.Dispatch(func() {
			if !p.LoginCurrent(h, platform, seq, startReloadSeq) {
				return
			}
			state.Action = ""
			if callErr != nil {
				state.Err = "扫码登录失败：" + callErr.Error()
				return
			}
			if parseErr != nil {
				state.Err = "消息通道扫码登录响应无效：" + parseErr.Error()
				return
			}
			state.State = view.State
			state.Message = view.Message
			state.Err = ""
			state.QRDataURL = ""
			state.QRImage = nil
			if view.QRDataURL != "" {
				if qrErr != nil {
					state.Err = "二维码数据无效：" + qrErr.Error()
				} else {
					state.QRDataURL = view.QRDataURL
					state.QRImage = qrImage
				}
			}
			if view.State == "connected" {
				state.QRDataURL = ""
				state.QRImage = nil
				p.afterLoginConnected(h, platform, startReloadSeq)
			}
		})
	}()
}

func (p *Panel) StartLogin(h Host, platform string)   { p.RunLogin(h, platform, LoginActionStart) }
func (p *Panel) RefreshLogin(h Host, platform string) { p.RunLogin(h, platform, LoginActionStatus) }
func (p *Panel) CancelLogin(h Host, platform string)  { p.RunLogin(h, platform, LoginActionCancel) }

func loginSection(platform string) string {
	switch platform {
	case LoginPlatformWechat:
		return "wechat"
	case LoginPlatformQQ:
		return "qq"
	default:
		return ""
	}
}

// afterLoginConnected refreshes only the card whose channel login succeeded.
// A full ApplyView would clear write-only inputs and unsaved edits in other
// cards; section hydration keeps them intact.
func (p *Panel) afterLoginConnected(h Host, platform string, reloadSeq int64) {
	section := loginSection(platform)
	if section == "" {
		return
	}
	if p.Loading || p.Saving != "" {
		p.pendingSectionRefresh = section
		return
	}
	p.startSectionRefresh(h, section, reloadSeq)
}

func (p *Panel) flushPendingSectionRefresh(h Host) {
	if p.pendingSectionRefresh == "" || p.Loading || p.Saving != "" {
		return
	}
	section := p.pendingSectionRefresh
	p.pendingSectionRefresh = ""
	p.startSectionRefresh(h, section, h.ReloadSequence())
}

func (p *Panel) startSectionRefresh(h Host, section string, reloadSeq int64) {
	client := h.ACP()
	if client == nil {
		return
	}
	baseSeq := atomic.LoadInt64(&p.Seq)
	seq := atomic.AddInt64(&p.SectionRefreshSeq, 1)
	go func() {
		raw, err := client.Call("mothx/manage/channels/get", map[string]any{})
		var view ConfigView
		if err == nil {
			err = json.Unmarshal(raw, &view)
		}
		h.Dispatch(func() {
			if seq != atomic.LoadInt64(&p.SectionRefreshSeq) ||
				reloadSeq != h.ReloadSequence() {
				return
			}
			if baseSeq != atomic.LoadInt64(&p.Seq) {
				// A newer load or save owns the panel generation now. Queue this
				// section refresh so it runs after that operation instead of
				// overwriting the newer response.
				if p.pendingSectionRefresh == "" {
					p.pendingSectionRefresh = section
				}
				p.flushPendingSectionRefresh(h)
				return
			}
			if err != nil {
				p.Status = "刷新登录后的通道配置失败：" + err.Error()
				p.StatusIsError = true
				return
			}
			p.ApplyViewSection(&view, section)
		})
	}()
}
