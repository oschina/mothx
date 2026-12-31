package factory

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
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

type OAuthChoice struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Disabled bool   `json:"disabled,omitempty"`
}

type OAuthView struct {
	Attempt string        `json:"attempt,omitempty"`
	Stage   string        `json:"stage"`
	URL     string        `json:"url,omitempty"`
	Account string        `json:"account,omitempty"`
	Space   string        `json:"space,omitempty"`
	Choices []OAuthChoice `json:"choices,omitempty"`
	NewKey  string        `json:"newKey,omitempty"`
	Warning string        `json:"warning,omitempty"`
}

type browserLogin struct {
	ctx     context.Context
	cancel  context.CancelFunc
	edit    *config.ProviderCredentialEdit
	attempt *auth.Attempt
	login   *provider.Login
	view    OAuthView
	ref     string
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
	if err != nil {
		b.view.Warning = err.Error()
	}
	if len(spaces) == 0 {
		b.view.Stage = "failed"
		return
	}
	b.login = login
	b.view.Stage = "spaces"
	b.view.Account = spaces[0].Login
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
		b.view.Stage = "failed"
		b.view.Warning = err.Error()
		var response *auth.HTTPError
		if errors.As(err, &response) && (response.Status == 400 || response.Status == 422) {
			b.view.Stage = "keys"
		} else if name != "" {
			b.view.Warning += " · " + name
		}
		return
	}
	b.ref = ref
	b.view.Stage = "ready"
}

// Handle returns only display metadata and attempt-scoped choices. A ready
// credential is activated on the settings writer lane by the finish action.
func (f *OAuthFlow) Handle(in OAuthRequest, apply func(*config.Settings) error) (OAuthView, error) {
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
			return saveLogin(edit, in.Provider, "", apply)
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
	case "finish":
		if b.view.Stage != "ready" || b.ref == "" {
			return OAuthView{}, invalid
		}
		view, err := saveLogin(b.edit, in.Provider, b.ref, apply)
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
	default:
		return OAuthView{}, invalid
	}
	b.view.Warning = ""
	return b.view, nil
}

var errRollback = errors.New("could not restore previous settings")

func saveLogin(edit *config.ProviderCredentialEdit, id, ref string, apply func(*config.Settings) error) (OAuthView, error) {
	undo, err := edit.Apply(ref, "")
	if err != nil {
		return OAuthView{}, err
	}
	settings, err := config.LoadSettingsFor(".")
	if err == nil && config.ResolveProviderConfig(id, settings).CredentialRef != ref {
		err = errors.New("project overrides browser login")
	}
	if err == nil && ref != "" {
		_, _, err = Create(settings, id, "")
	}
	if err == nil {
		if apply(settings) != nil {
			err = errors.New("could not reload provider settings")
		}
	}
	if err != nil {
		if restoreErr := undo(); restoreErr != nil {
			return OAuthView{}, errors.Join(err, errRollback)
		}
		if previous, loadErr := config.LoadSettingsFor("."); loadErr == nil {
			_ = apply(previous)
		}
		return OAuthView{}, err
	}
	if old := edit.PreviousReference(); old != "" && old != ref {
		_ = auth.Forget(old)
	}
	return OAuthView{Stage: "done"}, nil
}
