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
	"strings"
	"sync"
	"time"
)

var ErrDenied = errors.New("authorization declined")

// Attempt owns one short-lived loopback listener and PKCE verifier.
type Attempt struct {
	URL string
	// RedirectURL is the exact loopback callback URL accepted by this attempt.
	RedirectURL *url.URL
	reg         OAuthRegistration
	verifier    string
	result      chan string
	server      *http.Server
	ctx         context.Context
	cancel      context.CancelFunc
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
	callbackURL := *redirect
	state, verifier := randomValue(), randomValue()
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	a := &Attempt{ctx: ctx, cancel: cancel, RedirectURL: &callbackURL, reg: reg, verifier: verifier, URL: reg.AuthorizationURL(state, verifier), result: make(chan string, 1)}
	writeOAuthAuthorizeDebug(a.URL)
	var once sync.Once
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || r.Method != "GET" || r.Host != redirect.Host || r.URL.EscapedPath() != redirect.EscapedPath() || len(q["state"]) != 1 || q.Get("state") != state || len(q["code"])+len(q["error"]) != 1 || (q.Get("code") == "" && q.Get("error") == "") {
			writeOAuthCallbackDebug(r, http.StatusBadRequest, "invalid")
			w.WriteHeader(http.StatusBadRequest)
			writeCallbackPage(w, callbackPageData{
				TitleZH: "授权回调无效",
				TitleEN: "Authorization callback rejected",
				BodyZH:  "此链接已失效或与本次登录不符。请关闭此页面，返回 MothX 重新登录。",
				BodyEN:  "This link is invalid or belongs to another sign-in. Close this tab and sign in again from MothX.",
				Status:  "HTTP 400 · Bad Request",
			})
			return
		}
		consumed := false
		once.Do(func() {
			consumed = true
			if oauthError := q.Get("error"); oauthError != "" {
				description := strings.TrimSpace(q.Get("error_description"))
				message := sanitizeOAuthMessage(oauthError, nil, 80)
				if description != "" {
					message += ": " + sanitizeOAuthMessage(description, nil, 240)
				}
				writeCallbackPage(w, callbackPageData{
					TitleZH: "授权未完成",
					TitleEN: "Authorization not completed",
					BodyZH:  "授权已取消或失败。可以关闭此页面，返回 MothX 重试。",
					BodyEN:  "Authorization was declined or failed. You can close this tab and try again in MothX.",
					Message: message,
				})
				writeOAuthCallbackDebug(r, http.StatusOK, "denied")
				a.result <- ""
				return
			}
			writeCallbackPage(w, callbackPageData{
				Success: true,
				TitleZH: "授权已完成",
				TitleEN: "Authorization received",
				BodyZH:  "可以关闭此页面，返回 MothX 选择空间或 API Key。",
				BodyEN:  "You can close this tab and return to MothX to choose a space or API key.",
			})
			writeOAuthCallbackDebug(r, http.StatusOK, "received")
			a.result <- q.Get("code")
		})
		if !consumed {
			writeOAuthCallbackDebug(r, http.StatusGone, "duplicate")
			w.WriteHeader(http.StatusGone)
			writeCallbackPage(w, callbackPageData{
				TitleZH: "授权回调已处理",
				TitleEN: "Authorization already received",
				BodyZH:  "可以关闭此页面，返回 MothX 继续操作。",
				BodyEN:  "You can close this tab and return to MothX to continue.",
				Status:  "HTTP 410 · Already handled",
			})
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
