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
			writeCallbackError(w, "HTTP 400 · Bad Request",
				"授权回调无效 · Authorization callback rejected",
				"当前回调不匹配本次登录或缺少 state/code。请关闭页面并返回 MothX 重新登录。 This callback does not match the current MothX sign-in request.",
				"Invalid or stale OAuth callback. 回调无效、已过期或不属于当前登录请求。")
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
					Title:   "授权未完成 · Authorization not completed",
					Body:    "授权被取消或失败，请关闭页面并返回 MothX 重试。 The authorization request was declined or failed.",
					Message: message,
				})
				writeOAuthCallbackDebug(r, http.StatusOK, "denied")
				a.result <- ""
				return
			}
			writeCallbackPage(w, callbackPageData{
				Success: true,
				Title:   "授权已完成 · Authorization received",
				Body:    "MothX 已收到 Moark 授权。返回 MothX 继续选择空间或 API Key。 Return to MothX to continue.",
			})
			writeOAuthCallbackDebug(r, http.StatusOK, "received")
			a.result <- q.Get("code")
		})
		if !consumed {
			writeOAuthCallbackDebug(r, http.StatusGone, "duplicate")
			w.WriteHeader(http.StatusGone)
			writeCallbackError(w, "HTTP 410 · Already handled",
				"授权回调已处理 · Authorization already received",
				"此回调已经处理，请关闭页面并返回 MothX 窗口。 An earlier callback already reached MothX.",
				"This callback was already consumed. 此回调已经处理过，请勿重复提交。")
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
