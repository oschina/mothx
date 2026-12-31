package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

var ErrDenied = errors.New("authorization declined")

// Attempt owns one short-lived loopback listener and PKCE verifier.
type Attempt struct {
	URL      string
	reg      OAuthRegistration
	verifier string
	result   chan string
	server   *http.Server
	ctx      context.Context
	cancel   context.CancelFunc
}

func randomValue() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func Begin(parent context.Context, reg OAuthRegistration) (*Attempt, error) {
	redirect, err := url.Parse(reg.RedirectURI)
	if err != nil || redirect.Scheme != "http" || redirect.Hostname() != "127.0.0.1" || redirect.Port() == "" || redirect.User != nil || redirect.RawQuery != "" || redirect.Fragment != "" || redirect.Path == "" {
		return nil, errors.New("invalid loopback redirect URI")
	}
	var lc net.ListenConfig
	listener, err := lc.Listen(parent, "tcp4", redirect.Host)
	if err != nil {
		return nil, fmt.Errorf("listen for browser login: %w", err)
	}
	redirect.Host = listener.Addr().String()
	reg.RedirectURI = redirect.String()
	state, verifier := randomValue(), randomValue()
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	a := &Attempt{ctx: ctx, cancel: cancel, reg: reg, verifier: verifier, URL: reg.AuthorizationURL(state, verifier), result: make(chan string, 1)}
	var once sync.Once
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || r.Method != "GET" || r.Host != redirect.Host || r.URL.EscapedPath() != redirect.EscapedPath() || len(q["state"]) != 1 || q.Get("state") != state || len(q["code"])+len(q["error"]) != 1 || (q.Get("code") == "" && q.Get("error") == "") {
			http.Error(w, "Invalid callback", http.StatusBadRequest)
			return
		}
		consumed := false
		once.Do(func() {
			consumed = true
			fmt.Fprintln(w, "Return to MothX. You can close this tab. 请返回 MothX，可关闭此页面。")
			a.result <- q.Get("code")
		})
		if !consumed {
			http.Error(w, "Already received", http.StatusGone)
		}
	})
	a.server = &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 16 << 10}
	context.AfterFunc(ctx, func() { a.server.Close() })
	go func() {
		if err := a.server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			cancel()
		}
	}()
	return a, nil
}

func (a *Attempt) Cancel() { a.cancel(); a.server.Close() }

// Wait consumes the callback and stops listening before exchanging the code.
func (a *Attempt) Wait() (*Session, error) {
	defer a.Cancel()
	select {
	case <-a.ctx.Done():
		return nil, a.ctx.Err()
	case code := <-a.result:
		stop, cancel := context.WithTimeout(a.ctx, time.Second)
		_ = a.server.Shutdown(stop)
		cancel()
		if code == "" {
			return nil, ErrDenied
		}
		s := &Session{reg: a.reg}
		err := s.exchange(a.ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {a.reg.RedirectURI}, "code_verifier": {a.verifier}})
		if err != nil {
			return nil, err
		}
		return s, nil
	}
}
