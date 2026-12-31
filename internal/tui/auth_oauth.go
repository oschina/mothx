package tui

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"time"

	"github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/provider/auth"
	providerfactory "github.com/oschina/mothx/internal/provider/factory"
	"github.com/oschina/mothx/internal/tui/i18n"
)

type oauthStep int

const (
	oauthBrowser oauthStep = iota
	oauthSpaces
	oauthKeys
	oauthReview
	oauthSaving
	oauthDisconnect
)

type oauthDialog struct {
	ctx                     context.Context
	cancel                  context.CancelFunc
	edit                    *config.ProviderCredentialEdit
	attempt                 *auth.Attempt
	login                   *provider.Login
	step                    oauthStep
	showURL, busy, orgError bool
	spaces                  []provider.LoginSpace
	keys                    []provider.LoginKey
	space, key              int
	createName, model       string
}

// Only the currently open dialog may apply an asynchronous result.
type oauthMsg struct {
	dialog *oauthDialog
	login  *provider.Login
	spaces []provider.LoginSpace
	keys   []provider.LoginKey
	ref    string
	err    error
}

func (a *App) oauthActions() []authOption {
	if _, ok := provider.ProviderOAuth(a.auth.ProviderID); !ok || a.auth.Mode == "custom" {
		return nil
	}
	tr := a.translator.Text
	if a.auth.Provider.CredentialRef == "" {
		return []authOption{{Title: tr(i18n.MsgOAuthLogin), Value: "oauth"}}
	}
	return []authOption{{Title: tr(i18n.MsgOAuthSwitch), Description: a.auth.bindingLabel, Value: "oauth"}, {Title: tr(i18n.MsgOAuthDisconnect), Value: "disconnect"}}
}

func (a *App) cancelOAuth() {
	if d := a.auth.OAuth; d != nil {
		d.cancel()
		if d.attempt != nil {
			d.attempt.Cancel()
		}
		a.auth.OAuth = nil
	}
}

func (a *App) backOAuth() {
	d := a.auth.OAuth
	a.auth.Error = ""
	a.auth.Cursor = 0
	switch {
	case d.step == oauthReview:
		d.step = oauthKeys
	case d.step == oauthKeys && !d.busy && (len(d.spaces) > 1 || d.orgError):
		d.step = oauthSpaces
	default:
		a.cancelOAuth()
		a.popAuthView()
	}
	a.scheduleRender()
}

func (a *App) newOAuthDialog(step oauthStep) *oauthDialog {
	id := a.auth.ProviderID
	edit, err := config.BeginProviderCredentialEdit(id)
	if err != nil {
		a.auth.Error = a.translator.Text(i18n.MsgOAuthFailed, err)
		return nil
	}
	model := ""
	if a.settings.DefaultProvider == id {
		model = a.settings.DefaultModel
	}
	if model == "" && len(a.auth.ModelOrder) > 0 {
		model = a.auth.ModelOrder[0]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	d := &oauthDialog{ctx: ctx, cancel: cancel, edit: edit, step: step, model: model}
	a.auth.OAuth = d
	a.pushAuthView(authViewOAuth)
	a.scheduleRender()
	return d
}

func (a *App) startDisconnect() mothxui.Cmd {
	a.newOAuthDialog(oauthDisconnect)
	return nil
}

func (a *App) startOAuth() mothxui.Cmd {
	id := a.auth.ProviderID
	reg, err := provider.LoginRegistration(id, config.ResolveProviderConfig(id, a.settings))
	if err != nil {
		a.auth.Error = a.translator.Text(i18n.MsgOAuthFailed, err)
		return nil
	}
	d := a.newOAuthDialog(oauthBrowser)
	if d == nil {
		return nil
	}
	d.attempt, err = auth.Begin(d.ctx, reg)
	if err != nil {
		a.backOAuth()
		a.auth.Error = a.translator.Text(i18n.MsgOAuthFailed, err)
		return nil
	}
	d.showURL = !launchLoginBrowser(d.attempt.URL)
	return d.wait
}

func launchLoginBrowser(link string) bool {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", link)
	case "darwin":
		cmd = exec.Command("open", link)
	default:
		cmd = exec.Command("xdg-open", link)
	}
	if cmd.Start() != nil {
		return false
	}
	go cmd.Wait()
	return true
}

func (d *oauthDialog) wait() mothxui.Msg {
	msg := oauthMsg{dialog: d}
	session, err := d.attempt.Wait()
	if err != nil {
		msg.err = err
		return msg
	}
	msg.login, msg.err = provider.NewLogin(d.ctx, session)
	if msg.err == nil {
		msg.spaces, msg.err = msg.login.Spaces(d.ctx)
	}
	return msg
}

func (a *App) oauthTitle() string {
	d := a.auth.OAuth
	tr := a.translator.Text
	if d.busy {
		return tr(i18n.MsgOAuthLoading)
	}
	switch d.step {
	case oauthBrowser:
		return tr(i18n.MsgOAuthWaiting)
	case oauthSpaces:
		return tr(i18n.MsgOAuthSpaces, d.spaces[0].Login)
	case oauthKeys:
		return tr(i18n.MsgOAuthKeys, d.spaces[d.space].Login)
	case oauthDisconnect:
		return tr(i18n.MsgOAuthDisconnect)
	default:
		return tr(i18n.MsgOAuthReview, d.spaces[0].Login, d.spaces[d.space].Login, d.model)
	}
}

func (a *App) oauthOptions() []authOption {
	d := a.auth.OAuth
	if d.busy {
		return nil
	}
	tr := a.translator.Text
	var opts []authOption
	switch d.step {
	case oauthBrowser:
		link := ""
		if d.showURL {
			link = d.attempt.URL
		}
		return []authOption{{Title: tr(i18n.MsgOAuthShow), Description: link, Value: "show"}}
	case oauthSpaces:
		for _, space := range d.spaces {
			kind := i18n.MsgOAuthPersonal
			action := "space"
			if space.Organization {
				kind = i18n.MsgOAuthOrganization
				if space.Status != "enable" {
					kind = i18n.MsgOAuthDisabled
					action = "disabled"
				}
			}
			opts = append(opts, authOption{Title: tr(kind) + " · " + space.Login, Description: space.Name, Value: action})
		}
		if d.orgError {
			opts = append(opts, authOption{Title: tr(i18n.MsgOAuthRetry), Value: "retry"})
		}
	case oauthKeys:
		for _, key := range d.keys {
			desc := fmt.Sprintf("#%d", key.ID)
			if key.ExpiresAt > 0 {
				desc += " · " + time.UnixMilli(key.ExpiresAt).Format(time.DateOnly)
			}
			opts = append(opts, authOption{Title: key.Name, Description: desc, Value: "key"})
		}
		opts = append(opts, authOption{Title: tr(i18n.MsgOAuthNew), Value: "new"})
	case oauthReview:
		action, name := i18n.MsgOAuthCreate, d.createName
		if d.key >= 0 {
			action = i18n.MsgOAuthConfirm
			name = d.keys[d.key].Name
		}
		opts = append(opts, authOption{Title: tr(action), Description: name + "\n" + tr(i18n.MsgOAuthCost), Value: "confirm"})
	case oauthDisconnect:
		opts = append(opts, authOption{Title: tr(i18n.MsgOAuthDisconnect), Description: tr(i18n.MsgOAuthRemote), Value: "forget"})
	}
	return append(opts, authOption{Title: tr(i18n.MsgAuthBack), Value: "back"})
}

func (a *App) loadOAuthKeys(index int) mothxui.Cmd {
	d := a.auth.OAuth
	d.space = index
	d.busy = true
	d.keys = nil
	d.createName = ""
	a.auth.Cursor = 0
	a.auth.Error = ""
	return func() mothxui.Msg {
		keys, err := d.login.Keys(d.ctx, index)
		return oauthMsg{dialog: d, keys: keys, err: err}
	}
}

func (a *App) selectOAuth(action string) mothxui.Cmd {
	d := a.auth.OAuth
	defer a.scheduleRender()
	switch action {
	case "back":
		a.backOAuth()
	case "show":
		d.showURL = true
	case "retry":
		d.busy = true
		return func() mothxui.Msg {
			spaces, err := d.login.Spaces(d.ctx)
			return oauthMsg{dialog: d, login: d.login, spaces: spaces, err: err}
		}
	case "space":
		return a.loadOAuthKeys(a.auth.Cursor)
	case "key", "new":
		d.key = a.auth.Cursor
		d.createName = ""
		if action == "new" {
			d.key = -1
			d.createName = provider.NewKeyName()
		}
		d.step = oauthReview
		a.auth.Cursor = 0
		a.auth.Error = ""
	case "confirm":
		d.busy = true
		d.step = oauthSaving
		return func() mothxui.Msg {
			ref, err := d.login.Connect(d.ctx, d.key, d.createName)
			return oauthMsg{dialog: d, ref: ref, err: err}
		}
	case "forget":
		a.applyOAuth("")
	}
	return nil
}

func (a *App) handleOAuth(msg oauthMsg) mothxui.Cmd {
	d := a.auth.OAuth
	if d == nil || d != msg.dialog || !a.auth.Open || a.auth.View != authViewOAuth {
		if msg.ref != "" {
			_ = auth.Forget(msg.ref)
		}
		return nil
	}
	d.busy = false
	a.auth.Cursor = 0
	a.auth.Error = ""
	if msg.login != nil {
		d.login = msg.login
		d.spaces = msg.spaces
		d.step = oauthSpaces
		d.orgError = msg.err != nil
		if msg.err != nil {
			a.auth.Error = a.translator.Text(i18n.MsgOAuthOrgsFailed, msg.err)
		} else if len(d.spaces) == 1 {
			return a.loadOAuthKeys(0)
		}
		return nil
	}
	if msg.err != nil {
		var failure *auth.HTTPError
		if d.step == oauthSaving && d.createName != "" && errors.As(msg.err, &failure) && (failure.Status == 400 || failure.Status == 422) {
			d.step = oauthKeys
			d.createName = ""
			a.auth.Error = a.translator.Text(i18n.MsgOAuthRejected, msg.err)
			return nil
		}
		a.cancelOAuth()
		a.popAuthView()
		a.auth.Error = a.translator.Text(i18n.MsgOAuthFailed, msg.err)
		if d.createName != "" {
			a.auth.Error += "\n" + a.translator.Text(i18n.MsgOAuthCheck, d.createName)
		}
		return nil
	}
	if d.step == oauthSaving {
		a.applyOAuth(msg.ref)
		return nil
	}
	d.keys = msg.keys
	d.step = oauthKeys
	return nil
}

func (a *App) applyOAuth(ref string) {
	d := a.auth.OAuth
	old := a.auth.Provider.CredentialRef
	id := a.auth.ProviderID
	defaultModel := ""
	if a.auth.SetDefault && ref != "" {
		defaultModel = d.model
	}
	rollback, err := d.edit.Apply(ref, defaultModel)
	if err == nil {
		var effective *config.Settings
		effective, err = config.LoadSettingsFor(".")
		if err == nil && config.ResolveProviderConfig(id, effective).CredentialRef != ref {
			err = errors.New("credential overridden by project settings")
		}
		if err == nil {
			p, m, buildErr := providerfactory.Create(effective, id, d.model)
			if buildErr == nil {
				a.activateAuthProvider(effective, p, m)
				if old != "" && old != ref {
					if err := auth.Forget(old); err != nil {
						a.addCommandError(a.translator.Text(i18n.MsgOAuthFailed, err))
					}
				}
				return
			}
			err = buildErr
		}
		err = errors.Join(err, rollback())
	}
	a.cancelOAuth()
	a.popAuthView()
	a.auth.Error = a.translator.Text(i18n.MsgOAuthFailed, err)
	if d.createName != "" {
		a.auth.Error += "\n" + a.translator.Text(i18n.MsgOAuthCheck, d.createName)
	}
}
