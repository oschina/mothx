// Package channels owns the Native projections of ACP channel configuration
// (mothx/manage/channels/*), live channel runtime/login management, and
// transport-level delivery failures (mothx/manage/deliveries/*).
package channels

import (
	"encoding/json"
	"strings"
	"sync/atomic"

	"github.com/oschina/mothx/native/internal/feature/host"
	"github.com/oschina/mothx/native/internal/i18n"
)

// This file owns the Native projection of the ACP channels management contract
// (mothx/manage/channels/get and mothx/manage/channels/patch). Channel settings
// are a thin, secret-safe projection of the global serve.json; this panel only
// reads and writes them through ACP and never touches serve.json. Saving config
// never starts or logs in a channel; explicit runtime and QR-login actions live
// in runtime.go and are separately gated by manageChannelRuntime.
//
// Secrets are write-only. The server projects only "configured" booleans for
// the WeChat credential and the Feishu/QQ app id and app secret, so the view
// types below intentionally have no field for a stored secret. Native keeps the
// user's typed value only in the panel state long enough to submit it, then
// clears it on every hydrated response.

// WechatView mirrors the WeChat section of a channels get/patch
// response. AutoTyping is a pointer so a missing field keeps the Desktop
// default of true instead of silently disabling auto typing.
type WechatView struct {
	Enabled              bool   `json:"enabled"`
	WorkDir              string `json:"workDir"`
	AutoTyping           *bool  `json:"autoTyping"`
	CredentialConfigured bool   `json:"credentialConfigured"`
}

// FeishuView mirrors the Feishu section of a channels get/patch
// response. Stored app ids and secrets are never projected; only the boolean
// configured flags are available to the panel.
type FeishuView struct {
	Enabled             bool   `json:"enabled"`
	WorkDir             string `json:"workDir"`
	AppIDConfigured     bool   `json:"appIDConfigured"`
	AppSecretConfigured bool   `json:"appSecretConfigured"`
}

// QQView mirrors the QQ section of a channels get/patch response. It has the
// same shape as FeishuView: only configured booleans are projected, never the
// stored app id or app secret.
type QQView struct {
	Enabled             bool   `json:"enabled"`
	WorkDir             string `json:"workDir"`
	AppIDConfigured     bool   `json:"appIDConfigured"`
	AppSecretConfigured bool   `json:"appSecretConfigured"`
}

// ConfigView mirrors the full mothx/manage/channels get/patch response.
type ConfigView struct {
	Artifact bool       `json:"artifact"`
	Wechat   WechatView `json:"wechat"`
	Feishu   FeishuView `json:"feishu"`
	QQ       QQView     `json:"qq"`
}

type State struct {
	Artifact bool

	WechatEnabled              bool
	WechatWorkDir              string
	WechatAutoTyping           bool
	WechatCredentialConfigured bool
	// WechatCredential is the write-only input; it is never filled from a
	// server response and is cleared after a successful save.
	WechatCredential      string
	WechatClearCredential bool

	FeishuEnabled             bool
	FeishuWorkDir             string
	FeishuAppIDConfigured     bool
	FeishuAppSecretConfigured bool
	// FeishuAppID and FeishuAppSecret are write-only inputs, for the same
	// reason as WechatCredential.
	FeishuAppID       string
	FeishuAppSecret   string
	FeishuClearAppID  bool
	FeishuClearSecret bool

	QQEnabled             bool
	QQWorkDir             string
	QQAppIDConfigured     bool
	QQAppSecretConfigured bool
	// QQAppID and QQAppSecret are write-only inputs, for the same reason as
	// FeishuAppID and FeishuAppSecret.
	QQAppID       string
	QQAppSecret   string
	QQClearAppID  bool
	QQClearSecret bool

	Loaded  bool
	Loading bool
	// Saving names the section currently being saved ("artifact", "wechat",
	// "feishu", or "qq"); an empty value means no save is in flight.
	Saving        string
	Err           string
	Status        string
	StatusIsError bool

	// Seq guards every asynchronous channels call. Bumping it invalidates any
	// in-flight get/patch response, which is how tab exits, settings close,
	// and reconnects prevent stale state from landing.
	Seq int64

	// Live runtime and QR-login projections are owned by runtime.go. Config
	// reads never start a channel; runtime actions are explicit and separately
	// gated by manageChannelRuntime.
	RuntimeLoaded         bool
	RuntimeLoading        bool
	RuntimeAction         string
	RuntimeStatus         RuntimeStatus
	RuntimeErr            string
	RuntimeNotice         string
	RuntimeSeq            int64
	WechatLogin           LoginState
	QQLogin               LoginState
	pendingSectionRefresh string
	SectionRefreshSeq     int64

	// Delivery failures are a separate additive projection
	// (mothx/manage/deliveries/*) shown on the same panel. They are never part
	// of channels config and use their own in-flight guard.
	Deliveries        []DeliveryFailureView
	DeliveriesLoaded  bool
	DeliveriesLoading bool
	DeliveriesErr     string
	RetryingDelivery  string
	DeliveriesSeq     int64
}

type Panel struct {
	State
}

func NewPanel() Panel {
	return Panel{State: State{
		WechatAutoTyping: true,
		WechatLogin:      LoginState{Platform: LoginPlatformWechat},
		QQLogin:          LoginState{Platform: LoginPlatformQQ},
	}}
}

func (p *Panel) Capable(h host.Base) bool {
	return h.FeatureEnabled("manageChannels")
}

// Current reports whether an async response still owns the panel
// generation that issued it. Visibility is deliberately not part of the
// guard: a still-current response must be applied (and release its busy
// flags) even after the user leaves the tab, or the abandoned request
// would leave the panel loading forever. Invalidate is the only path that
// abandons a generation.
func (p *Panel) Current(h host.Base, seq, reloadSeq int64) bool {
	return seq == atomic.LoadInt64(&p.Seq) &&
		reloadSeq == h.ReloadSequence()
}

// Invalidate drops transient state and makes every in-flight
// channels response stale. Loaded is reset so re-entering the tab reloads.
func (p *Panel) Invalidate() {
	atomic.AddInt64(&p.Seq, 1)
	p.Artifact = false
	p.WechatEnabled = false
	p.WechatWorkDir = ""
	p.WechatAutoTyping = true
	p.WechatCredentialConfigured = false
	p.WechatCredential = ""
	p.WechatClearCredential = false
	p.FeishuEnabled = false
	p.FeishuWorkDir = ""
	p.FeishuAppIDConfigured = false
	p.FeishuAppSecretConfigured = false
	p.FeishuAppID = ""
	p.FeishuAppSecret = ""
	p.FeishuClearAppID = false
	p.FeishuClearSecret = false
	p.QQEnabled = false
	p.QQWorkDir = ""
	p.QQAppIDConfigured = false
	p.QQAppSecretConfigured = false
	p.QQAppID = ""
	p.QQAppSecret = ""
	p.QQClearAppID = false
	p.QQClearSecret = false
	p.Loaded = false
	p.Loading = false
	p.Saving = ""
	p.Err = ""
	p.Status = ""
	p.StatusIsError = false
	atomic.AddInt64(&p.SectionRefreshSeq, 1)
	p.pendingSectionRefresh = ""
	p.resetRuntimeView()
	p.resetLoginState(LoginPlatformWechat)
	p.resetLoginState(LoginPlatformQQ)
	atomic.AddInt64(&p.DeliveriesSeq, 1)
	p.Deliveries = nil
	p.DeliveriesLoaded = false
	p.DeliveriesLoading = false
	p.DeliveriesErr = ""
	p.RetryingDelivery = ""
}

// StartLoad starts one capability-gated channels read. It is
// called from the UI thread on tab entry.
func (p *Panel) StartLoad(h Host) {
	if !h.SettingsOpen() || h.SettingsTab() != "channels" {
		return
	}
	if p.Loading {
		return
	}
	if !p.Capable(h) {
		p.Loaded = true
		p.Err = "当前运行时不支持消息通道管理（manageChannels）。"
		return
	}
	seq := atomic.AddInt64(&p.Seq, 1)
	p.Loading = true
	p.pendingSectionRefresh = ""
	p.Err = ""
	p.Status = ""
	p.StatusIsError = false
	startReloadSeq := h.ReloadSequence()
	go p.load(h, seq, startReloadSeq)
}

func (p *Panel) load(h Host, seq, startReloadSeq int64) {
	client := h.ACP()
	if client == nil {
		h.Dispatch(func() {
			if !p.Current(h, seq, startReloadSeq) {
				return
			}
			p.Loading = false
			p.Err = "尚未连接到 MothX ACP。"
		})
		return
	}
	raw, err := client.Call("mothx/manage/channels/get", map[string]any{})
	h.Dispatch(func() {
		if !p.Current(h, seq, startReloadSeq) {
			return
		}
		p.Loading = false
		if err != nil {
			p.Err = "读取消息通道失败：" + err.Error()
			p.flushPendingSectionRefresh(h)
			return
		}
		var view ConfigView
		if err := json.Unmarshal(raw, &view); err != nil {
			p.Err = "消息通道响应无效：" + err.Error()
			p.flushPendingSectionRefresh(h)
			return
		}
		p.ApplyView(&view)
		p.StartDeliveriesLoad(h)
		if p.RuntimeCapable(h) {
			p.StartRuntimeLoad(h)
		}
		p.flushPendingSectionRefresh(h)
	})
}

// ApplyView replaces the local projection with a server response and
// clears every write-only input. Stored credentials and app secrets are not
// part of the response, and Native never reconstructs them from a configured
// flag.
func (p *Panel) ApplyView(view *ConfigView) {
	if view == nil {
		return
	}
	p.applyArtifactView(view.Artifact)
	p.applyWechatView(view.Wechat)
	p.applyFeishuView(view.Feishu)
	p.applyQQView(view.QQ)
}

// ApplyViewSection hydrates only the card a save just wrote. A full ApplyView
// would clear every write-only input, silently discarding a secret typed into
// another card and reverting that card's unsaved edits.
func (p *Panel) ApplyViewSection(view *ConfigView, section string) {
	if view == nil {
		return
	}
	switch section {
	case "artifact":
		p.applyArtifactView(view.Artifact)
	case "wechat":
		p.applyWechatView(view.Wechat)
	case "feishu":
		p.applyFeishuView(view.Feishu)
	case "qq":
		p.applyQQView(view.QQ)
	default:
		return
	}
	p.Loaded = true
	p.Loading = false
	p.Err = ""
}

func (p *Panel) applyArtifactView(artifact bool) {
	p.Artifact = artifact
	p.Loaded = true
	p.Loading = false
	p.Err = ""
}

func (p *Panel) applyWechatView(view WechatView) {
	p.WechatEnabled = view.Enabled
	p.WechatWorkDir = view.WorkDir
	p.WechatAutoTyping = true
	if view.AutoTyping != nil {
		p.WechatAutoTyping = *view.AutoTyping
	}
	p.WechatCredentialConfigured = view.CredentialConfigured
	p.WechatCredential = ""
	p.WechatClearCredential = false
}

func (p *Panel) applyFeishuView(view FeishuView) {
	p.FeishuEnabled = view.Enabled
	p.FeishuWorkDir = view.WorkDir
	p.FeishuAppIDConfigured = view.AppIDConfigured
	p.FeishuAppSecretConfigured = view.AppSecretConfigured
	p.FeishuAppID = ""
	p.FeishuAppSecret = ""
	p.FeishuClearAppID = false
	p.FeishuClearSecret = false
}

func (p *Panel) applyQQView(view QQView) {
	p.QQEnabled = view.Enabled
	p.QQWorkDir = view.WorkDir
	p.QQAppIDConfigured = view.AppIDConfigured
	p.QQAppSecretConfigured = view.AppSecretConfigured
	p.QQAppID = ""
	p.QQAppSecret = ""
	p.QQClearAppID = false
	p.QQClearSecret = false
}

// WorkDirValid mirrors the required-working-directory rule enforced by
// the Desktop panel before it issues a channel patch.
func WorkDirValid(workDir string) bool {
	return strings.TrimSpace(workDir) != ""
}

func BuildArtifactRequest(artifact bool) map[string]any {
	return map[string]any{
		"patch": map[string]any{"artifact": artifact},
	}
}

// BuildWechatRequest projects the WeChat card into a patch envelope.
// A typed credential is submitted only when it is non-empty and the clear
// toggle is off, so credPath and clearCredPath can never be sent together.
func BuildWechatRequest(panel *State) (map[string]any, error) {
	if panel == nil {
		return nil, i18n.LocalizedError("通道配置不存在")
	}
	workDir := strings.TrimSpace(panel.WechatWorkDir)
	if !WorkDirValid(workDir) {
		return nil, i18n.LocalizedError("工作目录不能为空")
	}
	wechat := map[string]any{
		"enabled":    panel.WechatEnabled,
		"workDir":    workDir,
		"autoTyping": panel.WechatAutoTyping,
	}
	if panel.WechatClearCredential {
		wechat["clearCredPath"] = true
	} else if credential := strings.TrimSpace(panel.WechatCredential); credential != "" {
		wechat["credPath"] = credential
	}
	return map[string]any{"patch": map[string]any{"wechat": wechat}}, nil
}

// BuildFeishuRequest projects the Feishu card into a patch envelope.
// Set and clear fields are mutually exclusive for both app id and app secret.
func BuildFeishuRequest(panel *State) (map[string]any, error) {
	if panel == nil {
		return nil, i18n.LocalizedError("通道配置不存在")
	}
	workDir := strings.TrimSpace(panel.FeishuWorkDir)
	if !WorkDirValid(workDir) {
		return nil, i18n.LocalizedError("工作目录不能为空")
	}
	feishu := map[string]any{
		"enabled": panel.FeishuEnabled,
		"workDir": workDir,
	}
	if panel.FeishuClearAppID {
		feishu["clearAppId"] = true
	} else if appID := strings.TrimSpace(panel.FeishuAppID); appID != "" {
		feishu["appId"] = appID
	}
	if panel.FeishuClearSecret {
		feishu["clearAppSecret"] = true
	} else if appSecret := strings.TrimSpace(panel.FeishuAppSecret); appSecret != "" {
		feishu["appSecret"] = appSecret
	}
	return map[string]any{"patch": map[string]any{"feishu": feishu}}, nil
}

// BuildQQRequest projects the QQ card into a patch envelope. Empty write-only
// inputs are omitted so a previously stored app id or secret is preserved; set
// and clear fields are mutually exclusive for both credentials.
func BuildQQRequest(panel *State) (map[string]any, error) {
	if panel == nil {
		return nil, i18n.LocalizedError("通道配置不存在")
	}
	workDir := strings.TrimSpace(panel.QQWorkDir)
	if !WorkDirValid(workDir) {
		return nil, i18n.LocalizedError("工作目录不能为空")
	}
	qq := map[string]any{
		"enabled": panel.QQEnabled,
		"workDir": workDir,
	}
	if panel.QQClearAppID {
		qq["clearAppId"] = true
	} else if appID := strings.TrimSpace(panel.QQAppID); appID != "" {
		qq["appId"] = appID
	}
	if panel.QQClearSecret {
		qq["clearAppSecret"] = true
	} else if appSecret := strings.TrimSpace(panel.QQAppSecret); appSecret != "" {
		qq["appSecret"] = appSecret
	}
	return map[string]any{"patch": map[string]any{"qq": qq}}, nil
}

// SaveSection submits one card's patch. Only one save is allowed at a
// time so a second section cannot overwrite the first response's hydration.
func (p *Panel) SaveSection(h Host, section string) {
	if !p.Capable(h) {
		p.Status = "当前运行时不支持消息通道管理（manageChannels）。"
		p.StatusIsError = true
		return
	}
	if p.Loading || p.Saving != "" {
		return
	}

	var (
		request map[string]any
		err     error
		label   string
	)
	switch section {
	case "artifact":
		request = BuildArtifactRequest(p.Artifact)
		label = "Channel 制品设置"
	case "wechat":
		request, err = BuildWechatRequest(&p.State)
		label = "WeChat 配置"
	case "feishu":
		request, err = BuildFeishuRequest(&p.State)
		label = "Feishu 配置"
	case "qq":
		if !h.FeatureEnabled("manageQQChannel") {
			p.Status = "当前运行时不支持 QQ 通道。"
			p.StatusIsError = true
			return
		}
		request, err = BuildQQRequest(&p.State)
		label = "QQ 配置"
	default:
		return
	}
	if err != nil {
		p.Status = "保存失败：" + err.Error()
		p.StatusIsError = true
		return
	}

	client := h.ACP()
	if client == nil {
		p.Status = "保存失败：尚未连接到 MothX ACP。"
		p.StatusIsError = true
		return
	}

	seq := atomic.AddInt64(&p.Seq, 1)
	startReloadSeq := h.ReloadSequence()
	p.Saving = section
	p.Status = i18n.Tf("正在保存 %s…", i18n.T(label))
	p.StatusIsError = false
	go func() {
		raw, err := client.Call("mothx/manage/channels/patch", request)
		h.Dispatch(func() {
			if !p.Current(h, seq, startReloadSeq) {
				return
			}
			p.Saving = ""
			if err != nil {
				p.Status = i18n.Tf("保存 %s失败：%s", i18n.T(label), err.Error())
				p.StatusIsError = true
				p.flushPendingSectionRefresh(h)
				return
			}
			var view ConfigView
			if err := json.Unmarshal(raw, &view); err != nil {
				p.Status = "保存后消息通道响应无效：" + err.Error()
				p.StatusIsError = true
				p.flushPendingSectionRefresh(h)
				return
			}
			p.ApplyViewSection(&view, section)
			p.Status = "渠道配置已保存"
			p.StatusIsError = false
			p.flushPendingSectionRefresh(h)
		})
	}()
}
