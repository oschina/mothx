package tui

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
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

type oauthFlow interface {
	HandleWithOptions(providerfactory.OAuthRequest, func(*config.Settings) error, providerfactory.OAuthOptions) (providerfactory.OAuthView, error)
	PasteAuthorization(attemptID, rawURL string) error
	Cancel()
	Close()
}

type oauthDialog struct {
	view         providerfactory.OAuthView
	step         oauthStep
	showURL      bool
	launched     bool
	pasteInput   bool
	link         string
	model        string
	reviewKind   string
	reviewChoice string
	reviewName   string
	reviewCursor int
}

type oauthMsg struct {
	dialog  *oauthDialog
	view    providerfactory.OAuthView
	applied *config.Settings
	err     error
	poll    bool
}

func (a *App) oauthActions() []authOption {
	if _, ok := provider.ProviderOAuth(a.auth.ProviderID); !ok || a.auth.Mode == "custom" {
		return nil
	}
	tr := a.translator.Text
	if a.auth.Provider.CredentialRef == "" {
		return []authOption{{Title: tr(i18n.MsgOAuthLogin), Value: "oauth"}}
	}
	description := a.auth.bindingLabel
	if description == "" {
		description = tr(i18n.MsgOAuthExpired)
	}
	return []authOption{
		{Title: tr(i18n.MsgOAuthSwitch), Description: description, Value: "oauth"},
		{Title: tr(i18n.MsgOAuthDisconnect), Value: "disconnect"},
	}
}

func (a *App) cancelOAuth() {
	if a.auth.OAuth != nil {
		a.oauthService().Cancel()
		a.auth.OAuth = nil
	}
}

func (a *App) oauthService() oauthFlow {
	if a.providerOAuth == nil {
		a.providerOAuth = &providerfactory.OAuthFlow{}
	}
	return a.providerOAuth
}

func (a *App) backOAuth() {
	d := a.auth.OAuth
	a.auth.Error = ""
	if d != nil && d.pasteInput {
		d.pasteInput = false
		a.authInput = a.newAuthInput("")
		a.auth.Cursor = 0
		a.scheduleRender()
		return
	}
	if d != nil && d.step == oauthReview {
		d.step = oauthKeys
		d.reviewKind = ""
		d.reviewChoice = ""
		d.reviewName = ""
		a.auth.Cursor = d.reviewCursor
		a.scheduleRender()
		return
	}
	a.auth.Cursor = 0
	a.cancelOAuth()
	a.popAuthView()
	a.scheduleRender()
}

func (a *App) oauthDefaultModel() string {
	model := ""
	if a.settings != nil && a.settings.DefaultProvider == a.auth.ProviderID {
		model = a.settings.DefaultModel
	}
	if model == "" && len(a.auth.ModelOrder) > 0 {
		model = a.auth.ModelOrder[0]
	}
	return model
}

func (a *App) newOAuthDialog(step oauthStep) *oauthDialog {
	d := &oauthDialog{step: step, model: a.oauthDefaultModel()}
	a.auth.OAuth = d
	a.pushAuthView(authViewOAuth)
	a.scheduleRender()
	return d
}

func (a *App) startDisconnect() mothxui.Cmd {
	a.cancelOAuth()
	a.oauthService().Cancel()
	a.newOAuthDialog(oauthDisconnect)
	return nil
}

func (a *App) startOAuth() mothxui.Cmd {
	a.cancelOAuth()
	a.oauthService().Cancel()
	d := a.newOAuthDialog(oauthSaving)
	return a.oauthRequest(d, providerfactory.OAuthRequest{Provider: a.auth.ProviderID, Action: "begin"})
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

func (a *App) oauthRequest(d *oauthDialog, req providerfactory.OAuthRequest) mothxui.Cmd {
	opts := providerfactory.OAuthOptions{
		DefaultModel: d.model,
		SetDefault:   a.auth.SetDefault,
	}
	var applied *config.Settings
	return func() mothxui.Msg {
		view, err := a.oauthService().HandleWithOptions(req, func(settings *config.Settings) error {
			applied = settings
			return nil
		}, opts)
		return oauthMsg{dialog: d, view: view, applied: applied, err: err}
	}
}

func (a *App) pollOAuth(d *oauthDialog) mothxui.Cmd {
	return a.tick(250*time.Millisecond, func(time.Time) mothxui.Msg {
		return oauthMsg{dialog: d, poll: true}
	})
}

func (a *App) handleOAuth(msg oauthMsg) mothxui.Cmd {
	d := a.auth.OAuth
	if d == nil || d != msg.dialog || !a.auth.Open || a.auth.View != authViewOAuth {
		return nil
	}
	if msg.poll {
		return a.oauthRequest(d, providerfactory.OAuthRequest{
			Provider: "moark", Action: "poll", Attempt: d.view.Attempt,
		})
	}
	if msg.err != nil {
		a.failOAuth(msg.err)
		return nil
	}
	d.view = msg.view
	a.auth.Error = d.view.Warning
	switch d.view.Stage {
	case "browser":
		d.step = oauthBrowser
		if d.view.URL != "" && !d.launched {
			d.launched = true
			d.link = d.view.URL
			d.showURL = !a.openOAuthBrowser(d.link)
		}
		return a.pollOAuth(d)
	case "loading", "saving":
		d.step = oauthSaving
		return a.pollOAuth(d)
	case "spaces":
		d.step = oauthSpaces
		if len(d.view.Choices) == 1 && !d.view.Retry {
			d.step = oauthSaving
			return a.oauthRequest(d, providerfactory.OAuthRequest{
				Provider: "moark", Action: "space", Attempt: d.view.Attempt, Choice: d.view.Choices[0].ID,
			})
		}
		return nil
	case "keys":
		if d.step != oauthReview {
			d.step = oauthKeys
			a.auth.Cursor = a.oauthKeysDefaultCursor(d)
		}
		return nil
	case "ready":
		d.step = oauthSaving
		return a.oauthRequest(d, providerfactory.OAuthRequest{
			Provider: "moark", Action: "finish", Attempt: d.view.Attempt,
		})
	case "disconnect":
		d.step = oauthDisconnect
		return nil
	case "failed":
		reason := d.view.Warning
		if reason == "" {
			reason = "browser login failed"
		}
		a.failOAuth(errors.New(reason))
		return nil
	case "done":
		a.activateOAuthResult(d, msg.applied)
		return nil
	default:
		return nil
	}
}

func (a *App) oauthKeysDefaultCursor(d *oauthDialog) int {
	if d.view.PendingName != "" || d.view.NewKey != "" {
		return len(d.view.Choices)
	}
	return 0
}

func (a *App) openOAuthBrowser(link string) bool {
	if a.oauthOpenBrowser != nil {
		return a.oauthOpenBrowser(link)
	}
	return launchLoginBrowser(link)
}

func (a *App) failOAuth(err error) {
	a.cancelOAuth()
	a.popAuthView()
	a.auth.Error = a.translator.Text(i18n.MsgOAuthFailed, err)
}

func (a *App) activateOAuthResult(d *oauthDialog, applied *config.Settings) {
	if applied == nil {
		var err error
		applied, err = config.LoadSettingsFor(".")
		if err != nil {
			a.failOAuth(err)
			return
		}
	}
	id := a.auth.ProviderID
	p, m, err := providerfactory.Create(applied, id, d.model)
	if err != nil {
		a.failOAuth(err)
		return
	}
	a.activateAuthProvider(applied, p, m)
}

func (a *App) oauthTitle() string {
	d := a.auth.OAuth
	tr := a.translator.Text
	if d.step == oauthSaving {
		return tr(i18n.MsgOAuthLoading)
	}
	switch d.step {
	case oauthBrowser:
		return tr(i18n.MsgOAuthWaiting)
	case oauthSpaces:
		return tr(i18n.MsgOAuthSpaces, d.view.Account)
	case oauthKeys:
		space := d.view.Space
		if space == "" {
			space = d.view.Account
		}
		return tr(i18n.MsgOAuthKeys, space)
	case oauthDisconnect:
		return tr(i18n.MsgOAuthDisconnect)
	default:
		return tr(i18n.MsgOAuthReview, d.view.Account, d.view.Space, d.model)
	}
}

func (a *App) oauthOptions() []authOption {
	d := a.auth.OAuth
	if d.step == oauthSaving {
		return nil
	}
	tr := a.translator.Text
	var opts []authOption
	switch d.step {
	case oauthBrowser:
		link := ""
		if d.showURL {
			link = d.link
		}
		return []authOption{{Title: tr(i18n.MsgOAuthShow), Description: link, Value: "show"}}
	case oauthSpaces:
		for i, item := range d.view.Choices {
			kind := i18n.MsgOAuthPersonal
			action := "space:" + item.ID
			if i > 0 {
				kind = i18n.MsgOAuthOrganization
			}
			if item.Disabled {
				kind = i18n.MsgOAuthDisabled
				action = "disabled"
			}
			opts = append(opts, authOption{Title: tr(kind) + " · " + item.Label, Value: action})
		}
		if d.view.Retry {
			opts = append(opts, authOption{Title: tr(i18n.MsgOAuthRetry), Value: "retry"})
		}
	case oauthKeys:
		for _, item := range d.view.Choices {
			opts = append(opts, authOption{Title: item.Label, Value: "select:" + item.ID})
		}
		if d.view.PendingName != "" {
			opts = append(opts,
				authOption{Title: tr(i18n.MsgOAuthRecover), Description: d.view.PendingName, Value: "recover"},
				authOption{Title: tr(i18n.MsgOAuthDismiss), Description: tr(i18n.MsgOAuthDismissHint), Value: "dismiss"},
			)
		} else if d.view.NewKey != "" {
			opts = append(opts, authOption{Title: tr(i18n.MsgOAuthNew), Value: "new"})
		}
	case oauthReview:
		action := i18n.MsgOAuthConfirm
		switch d.reviewKind {
		case "create":
			action = i18n.MsgOAuthCreate
		case "recover":
			action = i18n.MsgOAuthRecover
		}
		opts = append(opts, authOption{
			Title:       tr(action),
			Description: d.reviewName + "\n" + tr(i18n.MsgOAuthCost),
			Value:       "confirm",
		})
		if d.reviewKind == "recover" {
			opts = append(opts, authOption{Title: tr(i18n.MsgOAuthDismiss), Description: tr(i18n.MsgOAuthDismissHint), Value: "dismiss"})
		}
	case oauthDisconnect:
		opts = append(opts, authOption{Title: tr(i18n.MsgOAuthDisconnect), Description: tr(i18n.MsgOAuthRemote), Value: "forget"})
	}
	return append(opts, authOption{Title: tr(i18n.MsgAuthBack), Value: "back"})
}

func (a *App) oauthChoiceLabel(d *oauthDialog, id string) string {
	for _, item := range d.view.Choices {
		if item.ID == id {
			return item.Label
		}
	}
	return ""
}

func (a *App) selectOAuth(action string) mothxui.Cmd {
	d := a.auth.OAuth
	if d == nil {
		return nil
	}
	defer a.scheduleRender()
	switch {
	case action == "back":
		a.backOAuth()
	case action == "show":
		d.showURL = true
	case action == "paste":
		d.pasteInput = true
		a.authInput = a.newAuthInput("")
		a.auth.Error = ""
	case action == "disabled":
		return nil
	case action == "retry":
		d.step = oauthSaving
		return a.oauthRequest(d, providerfactory.OAuthRequest{
			Provider: "moark", Action: "retry", Attempt: d.view.Attempt,
		})
	case strings.HasPrefix(action, "space:"):
		d.step = oauthSaving
		return a.oauthRequest(d, providerfactory.OAuthRequest{
			Provider: "moark", Action: "space", Attempt: d.view.Attempt, Choice: strings.TrimPrefix(action, "space:"),
		})
	case strings.HasPrefix(action, "select:"):
		choice := strings.TrimPrefix(action, "select:")
		d.reviewCursor = a.auth.Cursor
		d.reviewKind = "select"
		d.reviewChoice = choice
		d.reviewName = a.oauthChoiceLabel(d, choice)
		d.step = oauthReview
		a.auth.Cursor = 0
		a.auth.Error = ""
	case action == "new":
		d.reviewCursor = a.auth.Cursor
		d.reviewKind = "create"
		d.reviewChoice = ""
		d.reviewName = d.view.NewKey
		d.step = oauthReview
		a.auth.Cursor = 0
		a.auth.Error = ""
	case action == "recover":
		if d.step == oauthKeys {
			d.reviewCursor = a.auth.Cursor
			d.reviewKind = "recover"
			d.reviewChoice = ""
			d.reviewName = d.view.PendingName
			d.step = oauthReview
			a.auth.Cursor = 0
			a.auth.Error = ""
			return nil
		}
		if d.reviewKind != "recover" {
			return nil
		}
		d.step = oauthSaving
		return a.oauthRequest(d, providerfactory.OAuthRequest{
			Provider: "moark", Action: "recover", Attempt: d.view.Attempt,
		})
	case action == "dismiss":
		d.step = oauthSaving
		return a.oauthRequest(d, providerfactory.OAuthRequest{
			Provider: "moark", Action: "dismiss", Attempt: d.view.Attempt,
		})
	case action == "confirm":
		choice := d.reviewChoice
		if d.reviewKind == "create" {
			choice = d.view.NewKey
		}
		d.step = oauthSaving
		return a.oauthRequest(d, providerfactory.OAuthRequest{
			Provider: "moark", Action: d.reviewKind, Attempt: d.view.Attempt, Choice: choice,
		})
	case action == "forget":
		d.step = oauthSaving
		return a.oauthRequest(d, providerfactory.OAuthRequest{
			Provider: "moark", Action: "disconnect",
		})
	}
	return nil
}

func (a *App) submitOAuthPaste() {
	d := a.auth.OAuth
	if d == nil {
		return
	}
	value := strings.TrimSpace(a.authInput.Value())
	if value == "" {
		a.auth.Error = a.translator.Text(i18n.MsgOAuthPasteInvalid)
		return
	}
	if err := a.oauthService().PasteAuthorization(d.view.Attempt, value); err != nil {
		a.auth.Error = a.translator.Text(i18n.MsgOAuthFailed, err)
		return
	}
	d.pasteInput = false
	a.authInput = a.newAuthInput("")
	a.auth.Error = ""
	a.scheduleRender()
}
