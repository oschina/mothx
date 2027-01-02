package factory

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/provider/auth"
)

// OAuthFlow holds the browser attempt for one management server. Network
// operations run outside the transport loop so cancellation stays responsive.
type OAuthFlow struct {
	mu     sync.Mutex
	active *browserLogin
	closed bool
}

type OAuthRequest struct {
	Action   string `json:"action"`
	Provider string `json:"provider"`
	Attempt  string `json:"attempt"`
	Choice   string `json:"choice"`
}

// OAuthOptions carries adapter-only activation choices. Web and Native use the
// zero value; TUI can select its active model and update the default provider.
type OAuthOptions struct {
	DefaultModel string
	SetDefault   bool
}

type OAuthChoice struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Disabled bool   `json:"disabled,omitempty"`
}

type OAuthView struct {
	Attempt     string        `json:"attempt,omitempty"`
	Stage       string        `json:"stage"`
	URL         string        `json:"url,omitempty"`
	Account     string        `json:"account,omitempty"`
	Space       string        `json:"space,omitempty"`
	Choices     []OAuthChoice `json:"choices,omitempty"`
	NewKey      string        `json:"newKey,omitempty"`
	Warning     string        `json:"warning,omitempty"`
	Retry       bool          `json:"retry,omitempty"`
	PendingName string        `json:"pendingName,omitempty"`
}

type browserLogin struct {
	ctx       context.Context
	cancel    context.CancelFunc
	edit      *config.ProviderCredentialEdit
	attempt   *auth.Attempt
	login     *provider.Login
	view      OAuthView
	ref       string
	pendingID string
}

func (f *OAuthFlow) clearLocked() {
	if b := f.active; b != nil {
		f.active = nil
		b.cancel()
		b.attempt.Cancel()
		if b.ref != "" {
			_ = auth.Forget(b.ref)
		}
	}
}

func (f *OAuthFlow) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	f.clearLocked()
}

// Cancel stops the active login without closing the shared flow for reuse.
func (f *OAuthFlow) Cancel() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.closed {
		f.clearLocked()
	}
}

// PasteAuthorization accepts the full loopback callback URL pasted by a user
// after the browser could not be launched on the machine running MothX.
func (f *OAuthFlow) PasteAuthorization(attemptID, rawURL string) error {
	debugStep := "paste_authorization"
	f.mu.Lock()
	b := f.active
	if f.closed || b == nil || b.view.Attempt != attemptID || b.ctx.Err() != nil {
		f.mu.Unlock()
		auth.DebugEvent(debugStep, debugPasteRequest("POST", nil, map[string]any{"attempt": "***"}), nil, "invalid or expired browser login")
		return errors.New("invalid or expired browser login")
	}
	redirect := b.attempt.RedirectURL
	f.mu.Unlock()
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "http" || parsed.Host != redirect.Host || parsed.User != nil || parsed.EscapedPath() != redirect.EscapedPath() || parsed.RawQuery == "" || parsed.Fragment != "" {
		auth.DebugEvent(debugStep, debugPasteRequest("POST", redirect, map[string]any{"submitted_url": "***"}), nil, "invalid callback URL")
		return errors.New("paste the full localhost callback URL from the browser")
	}
	res, err := (&http.Client{
		Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
		Timeout:       time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}).Get(parsed.String())
	if err != nil {
		auth.DebugEvent(debugStep, debugPasteRequest(http.MethodGet, parsed, nil), nil, "callback delivery failed")
		return errors.New("could not deliver the pasted authorization callback")
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		auth.DebugEvent(debugStep, debugPasteRequest(http.MethodGet, parsed, nil), map[string]any{"status": res.StatusCode}, "callback rejected")
		return errors.New("authorization failed or the callback was already used")
	}
	auth.DebugEvent(debugStep, debugPasteRequest(http.MethodGet, parsed, nil), map[string]any{"status": res.StatusCode}, "")
	return nil
}

func debugURLForFactory(target *url.URL) string {
	if target == nil {
		return ""
	}
	copyURL := *target
	query := copyURL.Query()
	redacted := url.Values{}
	for key, values := range query {
		lower := strings.ToLower(key)
		if lower == "code" || lower == "state" || lower == "error" || strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
			redacted[key] = []string{"***"}
		} else {
			redacted[key] = values
		}
	}
	copyURL.RawQuery = redacted.Encode()
	return copyURL.String()
}

func debugPasteRequest(method string, target *url.URL, extra map[string]any) map[string]any {
	params := map[string]any{}
	if target != nil {
		for key, values := range target.Query() {
			lower := strings.ToLower(key)
			if lower == "code" || lower == "state" || lower == "error" || strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
				params[key] = "***"
				continue
			}
			if len(values) == 1 {
				params[key] = values[0]
			} else {
				params[key] = append([]string(nil), values...)
			}
		}
	}
	for key, value := range extra {
		params[key] = value
	}
	return map[string]any{
		"method": method,
		"url":    debugURLForFactory(target),
		"params": params,
	}
}

func (f *OAuthFlow) begin(id string, reg auth.OAuthRegistration) (OAuthView, error) {
	if f.active != nil {
		return OAuthView{}, errors.New("browser login already in progress")
	}
	edit, err := config.BeginProviderCredentialEdit(id)
	if err != nil {
		return OAuthView{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	attempt, err := auth.Begin(ctx, reg)
	if err != nil {
		cancel()
		return OAuthView{}, err
	}
	b := &browserLogin{ctx: ctx, cancel: cancel, edit: edit, attempt: attempt, view: OAuthView{Attempt: rand.Text(), Stage: "browser", URL: attempt.URL}}
	f.active = b
	context.AfterFunc(ctx, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.active == b {
			f.clearLocked()
		}
	})
	go f.authorize(b)
	return b.view, nil
}

func (f *OAuthFlow) authorize(b *browserLogin) {
	session, err := b.attempt.Wait()
	var login *provider.Login
	var spaces []provider.LoginSpace
	if err == nil {
		login, err = provider.NewLogin(b.ctx, session)
	}
	if err == nil {
		spaces, err = login.Spaces(b.ctx)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.active != b {
		return
	}
	b.view.URL = ""
	b.view.Retry = false
	if err != nil {
		b.view.Warning = err.Error()
	}
	if len(spaces) == 0 {
		b.view.Stage = "failed"
		return
	}
	b.login = login
	b.view.Stage = "spaces"
	b.view.Retry = err != nil
	b.view.Account = spaces[0].Login
	b.view.Choices = nil
	for _, s := range spaces {
		label := s.Login
		if s.Name != "" && s.Name != s.Login {
			label += " · " + s.Name
		}
		b.view.Choices = append(b.view.Choices, OAuthChoice{ID: rand.Text(), Label: label, Disabled: s.Organization && s.Status != "enable"})
	}
}

func (f *OAuthFlow) keys(b *browserLogin, index int) {
	keys, err := b.login.Keys(b.ctx, index)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.active != b {
		return
	}
	if err != nil {
		b.view.Stage = "spaces"
		b.view.Warning = err.Error()
		b.pendingID = ""
		b.view.PendingName = ""
		b.view.NewKey = ""
		return
	}
	b.view.Space = b.view.Choices[index].Label
	b.view.Stage = "keys"
	b.view.Choices = nil
	for _, key := range keys {
		label := fmt.Sprintf("%s · #%d", key.Name, key.ID)
		if key.ExpiresAt > 0 {
			label += " · " + time.UnixMilli(key.ExpiresAt).Format(time.DateOnly)
		}
		b.view.Choices = append(b.view.Choices, OAuthChoice{ID: rand.Text(), Label: label})
	}
	f.refreshPendingLocked(b)
}

func (f *OAuthFlow) refreshPendingLocked(b *browserLogin) {
	b.pendingID = ""
	b.view.PendingName = ""
	b.view.NewKey = ""
	pending, err := b.login.Pending()
	if err != nil {
		b.view.Warning = err.Error()
		return
	}
	if len(pending) > 0 {
		b.pendingID = pending[0].ID
		b.view.PendingName = pending[0].Name
		return
	}
	b.view.NewKey = provider.NewKeyName()
}

func (f *OAuthFlow) connect(b *browserLogin, index int, name string) {
	ref, err := b.login.Connect(b.ctx, index, name)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.active != b {
		if ref != "" {
			_ = auth.Forget(ref)
		}
		return
	}
	if err != nil {
		b.view.Warning = err.Error()
		preserved := b.view.Warning
		f.refreshPendingLocked(b)
		var response *auth.HTTPError
		rejected := errors.As(err, &response) && (response.Status == 400 || response.Status == 422)
		switch {
		case rejected:
			b.view.Stage = "keys"
		case name != "":
			b.view.Stage = "keys"
			b.view.Warning = preserved + " · " + name
		default:
			b.view.Stage = "failed"
		}
		return
	}
	b.ref = ref
	b.pendingID = ""
	b.view.Stage = "ready"
}

func (f *OAuthFlow) recover(b *browserLogin) {
	ref, err := b.login.Recover(b.ctx, b.pendingID)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.active != b {
		if ref != "" {
			_ = auth.Forget(ref)
		}
		return
	}
	if err != nil {
		b.view.Stage = "keys"
		b.view.Warning = err.Error()
		preserved := b.view.Warning
		f.refreshPendingLocked(b)
		b.view.Warning = preserved
		return
	}
	b.ref = ref
	b.pendingID = ""
	b.view.Stage = "ready"
}

// Handle returns only display metadata and attempt-scoped choices. A ready
// credential is activated on the settings writer lane by the finish action.
func (f *OAuthFlow) Handle(in OAuthRequest, apply func(*config.Settings) error) (OAuthView, error) {
	return f.HandleWithOptions(in, apply, OAuthOptions{})
}

// HandleWithOptions is Handle with adapter-only activation options.
func (f *OAuthFlow) HandleWithOptions(in OAuthRequest, apply func(*config.Settings) error, opts OAuthOptions) (OAuthView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	invalid := errors.New("invalid or expired browser login")
	if f.closed || in.Provider != "moark" {
		return OAuthView{}, invalid
	}
	if in.Action == "begin" || in.Action == "disconnect" || in.Action == "status" {
		settings, err := config.LoadSettingsFor(".")
		if err != nil {
			return OAuthView{}, err
		}
		pc := config.ResolveProviderConfig(in.Provider, settings)
		switch in.Action {
		case "status":
			v := OAuthView{Stage: "idle"}
			if pc.CredentialRef != "" {
				global, err := config.LoadGlobalSettingsSparse()
				if err != nil {
					return OAuthView{}, err
				}
				saved := global.GetProviderConfig(in.Provider)
				if saved == nil || saved.CredentialRef != pc.CredentialRef {
					return v, nil
				}
				reg, err := provider.LoginRegistration(in.Provider, pc)
				if err != nil {
					return OAuthView{}, err
				}
				if _, err := auth.DescribeValid(pc.CredentialRef, in.Provider, reg.ClientID); err != nil {
					v.Stage = "expired"
					return v, nil
				}
				v.Stage = "linked"
				if binding, err := auth.Describe(pc.CredentialRef); err == nil {
					v.Account = binding.Account
					v.Space = binding.Namespace
				}
			}
			return v, nil
		case "disconnect":
			if f.active != nil || pc.CredentialRef == "" {
				return OAuthView{}, invalid
			}
			edit, err := config.BeginProviderCredentialEdit(in.Provider)
			if err != nil {
				return OAuthView{}, err
			}
			if edit.PreviousReference() != pc.CredentialRef {
				return OAuthView{}, invalid
			}
			return saveLogin(edit, in.Provider, "", apply, opts)
		default:
			reg, err := provider.LoginRegistration(in.Provider, pc)
			if err != nil {
				return OAuthView{}, err
			}
			return f.begin(in.Provider, reg)
		}
	}
	b := f.active
	if b == nil || b.view.Attempt != in.Attempt || b.ctx.Err() != nil {
		return OAuthView{}, invalid
	}
	switch in.Action {
	case "cancel":
		f.clearLocked()
		return OAuthView{Stage: "idle"}, nil
	case "poll":
		view := b.view
		view.URL = ""
		if view.Stage == "failed" {
			f.clearLocked()
		}
		return view, nil
	case "retry":
		if b.view.Stage != "spaces" || !b.view.Retry {
			return OAuthView{}, invalid
		}
		b.view.Stage = "loading"
		b.view.Warning = ""
		go f.retryOrganizations(b)
		return b.view, nil
	case "finish":
		if b.view.Stage != "ready" || b.ref == "" {
			return OAuthView{}, invalid
		}
		view, err := saveLogin(b.edit, in.Provider, b.ref, apply, opts)
		if err == nil && b.login != nil {
			if commitErr := b.login.CommitPending(); commitErr != nil {
				provider.DebugLogf("OAuth pending credential cleanup: %v", commitErr)
			}
		}
		if err == nil || errors.Is(err, errRollback) {
			b.ref = ""
		}
		f.clearLocked()
		return view, err
	}
	index := -1
	for i, c := range b.view.Choices {
		if c.ID == in.Choice && !c.Disabled {
			index = i
			break
		}
	}
	switch {
	case in.Action == "space" && b.view.Stage == "spaces" && index >= 0:
		b.view.Stage = "loading"
		go f.keys(b, index)
	case in.Action == "select" && b.view.Stage == "keys" && index >= 0:
		b.view.Stage = "saving"
		go f.connect(b, index, "")
	case in.Action == "create" && b.view.Stage == "keys" && in.Choice != "" && in.Choice == b.view.NewKey:
		b.view.Stage = "saving"
		go f.connect(b, -1, b.view.NewKey)
	case in.Action == "recover" && b.view.Stage == "keys" && b.pendingID != "":
		b.view.Stage = "saving"
		b.view.Warning = ""
		go f.recover(b)
	case in.Action == "dismiss" && b.view.Stage == "keys" && b.pendingID != "":
		if err := auth.ForgetPending(b.pendingID); err != nil {
			return OAuthView{}, err
		}
		b.pendingID = ""
		b.view.Warning = ""
		f.refreshPendingLocked(b)
		return b.view, nil
	default:
		return OAuthView{}, invalid
	}
	b.view.Warning = ""
	return b.view, nil
}

func (f *OAuthFlow) retryOrganizations(b *browserLogin) {
	spaces, err := b.login.Spaces(b.ctx)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.active != b {
		return
	}
	b.view.Warning = ""
	b.view.Stage = "spaces"
	b.view.Retry = err != nil
	if err != nil {
		b.view.Warning = err.Error()
	}
	b.view.Choices = nil
	if len(spaces) == 0 {
		b.view.Stage = "failed"
		return
	}
	b.view.Account = spaces[0].Login
	for _, s := range spaces {
		label := s.Login
		if s.Name != "" && s.Name != s.Login {
			label += " · " + s.Name
		}
		b.view.Choices = append(b.view.Choices, OAuthChoice{ID: rand.Text(), Label: label, Disabled: s.Organization && s.Status != "enable"})
	}
}

var errRollback = errors.New("could not restore previous settings")

func saveLogin(edit *config.ProviderCredentialEdit, id, ref string, apply func(*config.Settings) error, opts OAuthOptions) (OAuthView, error) {
	defaultModel := ""
	if ref != "" && opts.SetDefault {
		defaultModel = opts.DefaultModel
	}
	undo, err := edit.Apply(ref, defaultModel)
	if err != nil {
		return OAuthView{}, err
	}
	settings, err := config.LoadSettingsFor(".")
	if err == nil && config.ResolveProviderConfig(id, settings).CredentialRef != ref {
		err = errors.New("project overrides browser login")
	}
	if err == nil && ref != "" {
		_, _, err = Create(settings, id, opts.DefaultModel)
	}
	if err == nil {
		if apply != nil && apply(settings) != nil {
			err = errors.New("could not reload provider settings")
		}
	}
	if err != nil {
		if restoreErr := undo(); restoreErr != nil {
			return OAuthView{}, errors.Join(err, errRollback)
		}
		if previous, loadErr := config.LoadSettingsFor("."); loadErr == nil {
			if apply != nil {
				_ = apply(previous)
			}
		}
		return OAuthView{}, err
	}
	if old := edit.PreviousReference(); old != "" && old != ref {
		_ = auth.Forget(old)
	}
	return OAuthView{Stage: "done"}, nil
}
