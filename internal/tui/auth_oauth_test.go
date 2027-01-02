package tui

import (
	"errors"
	"strings"
	"sync"
	"testing"

	mothxui "github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/config"
	providerfactory "github.com/oschina/mothx/internal/provider/factory"
	"github.com/oschina/mothx/internal/tui/i18n"
)

type fakeOAuthFlow struct {
	mu       sync.Mutex
	handler  func(providerfactory.OAuthRequest, func(*config.Settings) error, providerfactory.OAuthOptions) (providerfactory.OAuthView, error)
	requests []providerfactory.OAuthRequest
	options  []providerfactory.OAuthOptions
	pastes   []string
	cancels  int
	closes   int
}

func (f *fakeOAuthFlow) HandleWithOptions(req providerfactory.OAuthRequest, apply func(*config.Settings) error, opts providerfactory.OAuthOptions) (providerfactory.OAuthView, error) {
	f.mu.Lock()
	f.requests = append(f.requests, req)
	f.options = append(f.options, opts)
	f.mu.Unlock()
	return f.handler(req, apply, opts)
}

func (f *fakeOAuthFlow) Cancel() {
	f.mu.Lock()
	f.cancels++
	f.mu.Unlock()
}

func (f *fakeOAuthFlow) PasteAuthorization(_ string, rawURL string) error {
	f.mu.Lock()
	f.pastes = append(f.pastes, rawURL)
	f.mu.Unlock()
	return nil
}

func (f *fakeOAuthFlow) Close() {
	f.mu.Lock()
	f.closes++
	f.mu.Unlock()
}

func (f *fakeOAuthFlow) lastRequest(t *testing.T) (providerfactory.OAuthRequest, providerfactory.OAuthOptions) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("shared OAuth flow was not called")
	}
	return f.requests[len(f.requests)-1], f.options[len(f.options)-1]
}

func newOAuthTestApp(fake *fakeOAuthFlow) *App {
	settings := config.DefaultSettings()
	settings.DefaultProvider = "moark"
	settings.DefaultModel = "model-x"
	settings.Providers["moark"] = &config.ProviderConfig{
		API: "openai-chat", BaseURL: "https://api.moark.com/v1", APIKey: "manual",
		Models: []config.ModelConfig{{ID: "model-x", Name: "Model X"}},
	}
	a := &App{
		settings:         settings,
		translator:       i18n.New(i18n.LanguageEN),
		providerOAuth:    fake,
		oauthOpenBrowser: func(string) bool { return false },
	}
	a.openAuthDialog()
	a.initAuthForProvider("moark")
	a.pushAuthView(authViewProviderGroupList)
	return a
}

func runOAuthCmd(t *testing.T, cmd mothxui.Cmd) oauthMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected OAuth command")
	}
	msg, ok := cmd().(oauthMsg)
	if !ok {
		t.Fatalf("unexpected OAuth message type %T", cmd())
	}
	return msg
}

func pollOAuthNow(t *testing.T, a *App, d *oauthDialog) providerfactory.OAuthView {
	t.Helper()
	cmd := a.handleOAuth(oauthMsg{dialog: d, poll: true})
	msg := runOAuthCmd(t, cmd)
	if msg.err != nil {
		t.Fatal(msg.err)
	}
	if msg.poll {
		t.Fatal("poll request returned another poll tick")
	}
	return msg.view
}

func TestOAuthMoarkWizardUsesSharedFlow(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	var pollCount int
	fake := &fakeOAuthFlow{}
	fake.handler = func(req providerfactory.OAuthRequest, apply func(*config.Settings) error, opts providerfactory.OAuthOptions) (providerfactory.OAuthView, error) {
		switch req.Action {
		case "begin":
			return providerfactory.OAuthView{Attempt: "attempt-1", Stage: "browser", URL: "https://moark.test/authorize"}, nil
		case "poll":
			pollCount++
			switch pollCount {
			case 1:
				return providerfactory.OAuthView{
					Attempt: "attempt-1", Stage: "spaces", Account: "personal",
					Choices: []providerfactory.OAuthChoice{
						{ID: "personal", Label: "personal"},
						{ID: "inactive", Label: "inactive", Disabled: true},
						{ID: "team", Label: "team · Team"},
					},
				}, nil
			case 2:
				return providerfactory.OAuthView{
					Attempt: "attempt-1", Stage: "keys", Account: "personal", Space: "team · Team",
					Choices:     []providerfactory.OAuthChoice{{ID: "key-1", Label: "existing · #4"}},
					PendingName: "existing",
				}, nil
			default:
				return providerfactory.OAuthView{Attempt: "attempt-1", Stage: "ready"}, nil
			}
		case "space":
			if req.Choice != "team" {
				t.Errorf("space choice = %q, want team", req.Choice)
			}
			return providerfactory.OAuthView{Attempt: "attempt-1", Stage: "loading"}, nil
		case "recover":
			return providerfactory.OAuthView{Attempt: "attempt-1", Stage: "loading"}, nil
		case "finish":
			if opts.DefaultModel != "model-x" || !opts.SetDefault {
				t.Errorf("finish options = %#v", opts)
			}
			applied := config.DefaultSettings()
			applied.Providers["moark"] = &config.ProviderConfig{
				API: "openai-chat", BaseURL: "https://api.moark.com/v1", APIKey: "inference-key",
				Models: []config.ModelConfig{{ID: "model-x", Name: "Model X"}},
			}
			if err := apply(applied); err != nil {
				t.Fatal(err)
			}
			return providerfactory.OAuthView{Stage: "done"}, nil
		default:
			return providerfactory.OAuthView{}, errors.New("unexpected action " + req.Action)
		}
	}
	a := newOAuthTestApp(fake)
	a.handleOAuth(runOAuthCmd(t, a.startOAuth()))
	d := a.auth.OAuth
	if d == nil || d.step != oauthBrowser || !d.showURL || d.link != "https://moark.test/authorize" {
		t.Fatalf("browser dialog = %#v, error = %q", d, a.auth.Error)
	}
	a.auth.Cursor = 1
	a.selectAuthOption()
	if !d.pasteInput {
		t.Fatal("paste option did not open input")
	}
	a.authInput = a.authInput.SetValue("http://127.0.0.1:17872/oauth/callback/moark?code=x&state=y")
	a.submitOAuthPaste()
	if d.pasteInput || len(fake.pastes) != 1 {
		t.Fatal("pasted callback was not delegated to the shared flow")
	}

	a.handleOAuth(oauthMsg{dialog: d, view: pollOAuthNow(t, a, d)})
	if d.step != oauthSpaces || len(a.oauthOptions()) != 4 || a.oauthOptions()[1].Value != "disabled" {
		t.Fatalf("spaces options = %#v, error = %q", a.oauthOptions(), a.auth.Error)
	}

	a.auth.Cursor = 2
	a.handleOAuth(runOAuthCmd(t, a.selectAuthOption()))
	a.handleOAuth(oauthMsg{dialog: d, view: pollOAuthNow(t, a, d)})
	if d.step != oauthKeys || d.view.PendingName != "existing" {
		t.Fatalf("keys state = %#v, error = %q", d, a.auth.Error)
	}
	if a.auth.Cursor != len(d.view.Choices) || a.oauthOptions()[a.auth.Cursor].Value != "recover" {
		t.Fatalf("pending cursor = %d, options = %#v, want recover", a.auth.Cursor, a.oauthOptions())
	}
	if opts := a.oauthOptions(); len(opts) < 3 || opts[1].Value != "recover" || opts[2].Value != "dismiss" {
		t.Fatalf("pending options = %#v", opts)
	}

	a.auth.Cursor = 1
	if cmd := a.selectAuthOption(); cmd != nil {
		t.Fatal("pending recovery review unexpectedly started a request")
	}
	if d.step != oauthReview || !strings.Contains(a.renderAuthDialog(), "Restore existing key") {
		t.Fatalf("review = %#v", d)
	}
	a.auth.Cursor = 0
	a.handleOAuth(runOAuthCmd(t, a.selectAuthOption()))
	ready := pollOAuthNow(t, a, d)
	finishCmd := a.handleOAuth(oauthMsg{dialog: d, view: ready})
	if finishCmd == nil {
		t.Fatal("ready state did not request finish")
	}
	a.handleOAuth(runOAuthCmd(t, finishCmd))
	if a.auth.Open || a.providerName != "moark" || a.settings.Providers["moark"].APIKey != "inference-key" {
		t.Fatalf("activation failed: open=%v provider=%q err=%q", a.auth.Open, a.providerName, a.auth.Error)
	}
	last, opts := fake.lastRequest(t)
	if last.Action != "finish" || last.Attempt != "attempt-1" || opts.DefaultModel != "model-x" || !opts.SetDefault {
		t.Fatalf("last shared flow call = %#v, %#v", last, opts)
	}
}

func TestOAuthDisconnectUsesSharedFlow(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("MOARK_API_KEY", "fallback")
	fake := &fakeOAuthFlow{}
	fake.handler = func(req providerfactory.OAuthRequest, apply func(*config.Settings) error, opts providerfactory.OAuthOptions) (providerfactory.OAuthView, error) {
		if req.Action != "disconnect" {
			return providerfactory.OAuthView{}, errors.New("unexpected action " + req.Action)
		}
		if err := apply(config.DefaultSettings()); err != nil {
			t.Fatal(err)
		}
		return providerfactory.OAuthView{Stage: "done"}, nil
	}
	a := newOAuthTestApp(fake)
	a.settings.Providers["moark"].CredentialRef = "ref"
	a.initAuthForProvider("moark")
	a.pushAuthView(authViewProviderGroupList)
	a.startDisconnect()
	a.handleOAuth(runOAuthCmd(t, a.selectAuthOption()))
	if a.auth.Open || a.settings.ResolveKey("moark") != "fallback" {
		t.Fatalf("disconnect failed: open=%v key=%q err=%q", a.auth.Open, a.settings.ResolveKey("moark"), a.auth.Error)
	}
}

func TestOAuthCancelIgnoresLateResult(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	fake := &fakeOAuthFlow{handler: func(req providerfactory.OAuthRequest, _ func(*config.Settings) error, _ providerfactory.OAuthOptions) (providerfactory.OAuthView, error) {
		return providerfactory.OAuthView{Attempt: "attempt-1", Stage: "browser", URL: "https://moark.test/authorize"}, nil
	}}
	a := newOAuthTestApp(fake)
	a.handleOAuth(runOAuthCmd(t, a.startOAuth()))
	d := a.auth.OAuth
	a.backOAuth()
	a.handleOAuth(oauthMsg{dialog: d, view: providerfactory.OAuthView{Stage: "done"}})
	fake.mu.Lock()
	cancels := fake.cancels
	fake.mu.Unlock()
	if cancels == 0 || a.auth.View != authViewProviderGroupList || a.auth.OAuth != nil || a.auth.Provider.CredentialRef != "" {
		t.Fatal("canceled OAuth flow was not isolated")
	}
}

func TestOAuthWarningShowsServerMessage(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	a := newOAuthTestApp(&fakeOAuthFlow{})
	d := a.newOAuthDialog(oauthKeys)
	a.handleOAuth(oauthMsg{dialog: d, view: providerfactory.OAuthView{
		Stage:   "keys",
		Warning: "OAuth HTTP 400 · 已超过最大生成数",
	}})
	if !strings.Contains(a.auth.Error, "已超过最大生成数") {
		t.Fatalf("auth error = %q, want server message", a.auth.Error)
	}
	if !strings.Contains(a.renderAuthDialog(), "已超过最大生成数") {
		t.Fatal("rendered dialog did not show server message")
	}
}

func TestOAuthKeysCursorDefaultsToNewToken(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MOTHX_DIR", t.TempDir())
	a := newOAuthTestApp(&fakeOAuthFlow{})
	d := a.newOAuthDialog(oauthKeys)
	view := providerfactory.OAuthView{
		Attempt: "attempt-1", Stage: "keys", Account: "personal", Space: "team",
		Choices: []providerfactory.OAuthChoice{{ID: "key-1", Label: "existing"}},
		NewKey:  "MothX-new",
	}
	a.auth.Cursor = 0
	a.handleOAuth(oauthMsg{dialog: d, view: view})
	opts := a.oauthOptions()
	if a.auth.Cursor != len(view.Choices) || opts[a.auth.Cursor].Value != "new" {
		t.Fatalf("cursor = %d, options = %#v, want new token", a.auth.Cursor, opts)
	}
	if cmd := a.selectAuthOption(); cmd != nil {
		t.Fatal("selecting new token should open review without a command")
	}
	if d.step != oauthReview {
		t.Fatalf("step = %v, want review", d.step)
	}
	a.backOAuth()
	if d.step != oauthKeys || a.auth.Cursor != len(view.Choices) {
		t.Fatalf("back cursor = %d, step = %v, want new token row", a.auth.Cursor, d.step)
	}
}
