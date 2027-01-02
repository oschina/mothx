package providers

import (
	"encoding/json"
	"errors"
	"reflect"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/oschina/mothx/native/internal/acp"
	"github.com/oschina/mothx/native/internal/feature/host"
	"github.com/oschina/mothx/native/internal/i18n"
	"github.com/oschina/mothx/native/internal/kit"
)

const oauthMethod = "mothx/manage/providers/oauth"

type oauthChoice struct {
	ID, Label string
	Disabled  bool
}
type oauthView struct {
	Attempt, Stage, URL, Account, Space, NewKey, Warning, PendingName string
	Retry                                                             bool
	Choices                                                           []oauthChoice
}
type oauthDialog struct {
	view   oauthView
	client *acp.Client
	timer  *time.Timer
	busy   bool
	link   string
}

func cancelAttempt(client *acp.Client, attempt string) {
	if client != nil && attempt != "" {
		go client.Call(oauthMethod, map[string]string{"provider": "moark", "action": "cancel", "attempt": attempt})
	}
}
func (p *Panel) cancelOAuth() {
	if d := p.oauth; d != nil {
		if d.timer != nil {
			d.timer.Stop()
		}
		cancelAttempt(d.client, d.view.Attempt)
		p.oauth = nil
	}
}

func (p *Panel) startOAuth(h host.Base, action string) {
	if !h.FeatureEnabled("manageProviderOAuth") || p.OriginalID != "moark" || p.oauth != nil || h.ACP() == nil {
		return
	}
	original := ConfigByID(p.Catalog, p.OriginalID)
	if original == nil || p.Draft == nil || !reflect.DeepEqual(*p.Draft, DraftFromConfig(*original)) || p.Secret != (SecretDraft{}) {
		p.Status = "请先保存供应商修改。"
		p.StatusIsError = true
		return
	}
	p.beginOperation(h)
	p.Status = ""
	p.oauth = &oauthDialog{client: h.ACP()}
	if action == "disconnect" {
		p.oauth.view.Stage = "disconnect"
		return
	}
	p.oauthAction(h, "begin", "")
}

func (p *Panel) oauthAction(h host.Base, action, choice string) {
	d := p.oauth
	if d == nil || d.busy {
		return
	}
	d.busy = true
	seq, reload := p.Seq, h.ReloadSequence()
	params := map[string]string{"provider": "moark", "action": action, "attempt": d.view.Attempt, "choice": choice}
	go func() {
		raw, err := d.client.Call(oauthMethod, params)
		var next oauthView
		if err == nil && (json.Unmarshal(raw, &next) != nil || next.Stage == "") {
			err = errors.New("Invalid OAuth response")
		}
		h.Dispatch(func() {
			if d != p.oauth || !p.Current(h, seq, reload) {
				cancelAttempt(d.client, next.Attempt)
				return
			}
			d.busy = false
			if err != nil || next.Stage == "failed" {
				p.cancelOAuth()
				p.StatusIsError = true
				p.Status = next.Warning
				if err != nil {
					p.Status = err.Error()
				}
				return
			}
			d.view = next
			switch next.Stage {
			case "done":
				p.oauth = nil
				p.dropCachedDraft("moark")
				p.Draft = nil
				p.StartLoad(h)
			case "ready":
				p.oauthAction(h, "finish", "")
			case "browser", "loading", "saving":
				if next.URL != "" {
					d.link = next.URL
					_ = kit.OpenExternalURL(next.URL)
				}
				d.timer = time.AfterFunc(650*time.Millisecond, func() {
					h.Dispatch(func() {
						if p.oauth == d && p.Current(h, seq, reload) {
							p.oauthAction(h, "poll", "")
						}
					})
				})
			}
		})
	}()
}

func (p *Panel) oauthControls(h host.Base, pal kit.Palette) {
	if !h.FeatureEnabled("manageProviderOAuth") || p.OriginalID != "moark" || p.Draft.ID != "moark" {
		return
	}
	d := p.oauth
	button := func(key, label string, disabled bool, click func()) {
		b := kit.PillButtonE(pal, "provider-oauth-"+key, label)
		b.Label(label).Disabled(disabled)
		b.OnClick(func() { click(); kit.Repaint() })
	}
	if d == nil {
		busy := p.Saving || p.Deleting || p.Loading || p.Testing || p.Discovering
		title := "浏览器登录（OAuth）"
		if p.Draft.MaskedKey == "OAuth" {
			title = "切换空间或密钥"
		}
		button("begin", i18n.T(title), busy, func() { p.startOAuth(h, "begin") })
		if p.Draft.MaskedKey == "OAuth" {
			button("disconnect", i18n.T("断开本机连接"), busy, func() { p.startOAuth(h, "disconnect") })
		}
		return
	}
	v := d.view
	note := func(text string) { ui.Text(text).Style(s.FontSize(11), s.TextColor(pal.T.TextMuted)) }
	if v.Warning != "" {
		note(v.Warning)
	}
	switch v.Stage {
	case "disconnect":
		note(i18n.T("断开后，Moark 上的密钥仍然有效。"))
		button("confirm", i18n.T("确认断开"), d.busy, func() { p.oauthAction(h, "disconnect", "") })
	case "browser":
		note(i18n.T("请在浏览器中完成授权。"))
		button("open", i18n.T("打开授权页面"), false, func() { _ = kit.OpenExternalURL(d.link) })
	case "spaces":
		note(v.Account + " · " + i18n.T("选择空间"))
		for i, item := range v.Choices {
			kind := "组织空间"
			if i == 0 {
				kind = "个人空间"
			}
			button(item.ID, i18n.T(kind)+" · "+item.Label, item.Disabled || d.busy, func() { p.oauthAction(h, "space", item.ID) })
		}
		if v.Retry {
			button("retry", i18n.T("重新加载组织"), d.busy, func() { p.oauthAction(h, "retry", "") })
		}
	case "keys":
		note(v.Account + " / " + v.Space)
		note(i18n.T("连接会替换全局凭据，模型调用可能消耗该空间的付费额度。"))
		for _, item := range v.Choices {
			button(item.ID, i18n.T("使用密钥")+" · "+item.Label, d.busy, func() { p.oauthAction(h, "select", item.ID) })
		}
		if v.PendingName != "" {
			note(i18n.T("上次创建结果待确认：") + v.PendingName)
			button("recover", i18n.T("恢复已有密钥"), d.busy, func() { p.oauthAction(h, "recover", "") })
			button("dismiss", i18n.T("忽略待确认记录"), d.busy, func() { p.oauthAction(h, "dismiss", "") })
			note(i18n.T("仅在核对 Moark 后使用；不会删除远端密钥。"))
		} else if v.NewKey != "" {
			note(v.NewKey)
			button("create", i18n.T("创建并连接 · 全部资源 · 90 天"), d.busy, func() { p.oauthAction(h, "create", v.NewKey) })
		}
	default:
		note(i18n.T("正在处理…"))
	}
	if v.Stage != "saving" && v.Stage != "ready" {
		button("cancel", i18n.T("取消"), false, p.cancelOAuth)
	}
}
