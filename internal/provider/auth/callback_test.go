package auth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCallbackRejectsWrongStateAndConsumesDenial(t *testing.T) {
	reg := OAuthRegistration{
		ClientID: "client", AuthorizeURL: "https://example.test/authorize",
		RedirectURI: "http://127.0.0.1:0/callback",
	}
	attempt, err := Begin(context.Background(), reg)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(attempt.URL)
	if err != nil {
		t.Fatal(err)
	}
	redirect := u.Query().Get("redirect_uri")
	state := u.Query().Get("state")
	check := func(query string, want int) {
		t.Helper()
		res, err := http.Get(redirect + "?" + query)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("callback status = %d, want %d", res.StatusCode, want)
		}
	}
	check("state=wrong&code=x", http.StatusBadRequest)
	check("state="+url.QueryEscape(state)+"&error=access_denied", http.StatusOK)
	check("state="+url.QueryEscape(state)+"&error=access_denied", http.StatusGone)
	if _, err := attempt.Wait(); !errors.Is(err, ErrDenied) {
		t.Fatalf("Wait error = %v, want ErrDenied", err)
	}
}

func TestCallbackTimesOutAndClosesListener(t *testing.T) {
	parent, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	reg := OAuthRegistration{
		ClientID: "client", AuthorizeURL: "https://example.test/authorize",
		RedirectURI: "http://127.0.0.1:0/callback",
	}
	attempt, err := Begin(parent, reg)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(attempt.URL)
	redirect := u.Query().Get("redirect_uri")
	if _, err := attempt.Wait(); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Wait error = %v, want deadline exceeded", err)
	}
	if _, err := http.Get(redirect); err == nil {
		t.Fatal("callback listener remained open after timeout")
	}
}

func TestOAuthDebugLogsAuthorizeAndCallbackSteps(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	t.Setenv("OAUTH_DEBUG", "1")
	reg := OAuthRegistration{
		ClientID: "client", AuthorizeURL: "https://example.test/authorize",
		RedirectURI: "http://127.0.0.1:0/callback",
	}
	attempt, err := Begin(context.Background(), reg)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(attempt.URL)
	redirect := u.Query().Get("redirect_uri")
	state := u.Query().Get("state")
	for _, target := range []string{
		redirect + "?state=wrong&code=wrong-code",
		redirect + "?state=" + url.QueryEscape(state) + "&error=access_denied",
	} {
		res, err := http.Get(target)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	if _, err := attempt.Wait(); !errors.Is(err, ErrDenied) {
		t.Fatalf("Wait error = %v, want ErrDenied", err)
	}
	events, raw := readOAuthDebugLog(t)
	if len(events) != 3 {
		t.Fatalf("debug events = %d, want authorize + 2 callbacks", len(events))
	}
	steps := []string{events[0]["step"].(string), events[1]["step"].(string), events[2]["step"].(string)}
	if steps[0] != "authorize" || steps[1] != "callback" || steps[2] != "callback" {
		t.Fatalf("steps = %#v", steps)
	}
	if strings.Contains(raw, state) || strings.Contains(raw, "wrong-code") {
		t.Fatalf("callback debug leaked state/code: %s", raw)
	}
}

func callbackPageResponse(t *testing.T, target string) (int, http.Header, string) {
	t.Helper()
	res, err := http.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, res.Header, string(body)
}

func TestCallbackPageInlineBranding(t *testing.T) {
	// Compare against the original, not the copy bundled with the page.
	mothx, err := os.ReadFile("../../../docs/assets/mothx.svg")
	if err != nil {
		t.Fatal(err)
	}
	moark, err := callbackAssets.ReadFile("callback/logo-moark-full.svg")
	if err != nil {
		t.Fatal(err)
	}
	var page strings.Builder
	writeCallbackPage(&page, callbackPageData{Success: true})
	body := page.String()
	if !strings.Contains(body, string(mothx)) || !strings.Contains(body, string(moark)) {
		t.Fatal("callback must inline both original SVGs")
	}
	for _, forbidden := range []string{"-gradient(", "<img", "<link", "<script", "@import"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("unexpected %q in the self-contained callback page", forbidden)
		}
	}
}

func TestCallbackPageSuccessPage(t *testing.T) {
	reg := OAuthRegistration{
		ClientID: "client", AuthorizeURL: "https://example.test/authorize",
		RedirectURI: "http://127.0.0.1:0/callback",
	}
	attempt, err := Begin(context.Background(), reg)
	if err != nil {
		t.Fatal(err)
	}
	defer attempt.Cancel()
	u, _ := url.Parse(attempt.URL)
	redirect := u.Query().Get("redirect_uri")
	state := u.Query().Get("state")
	status, header, body := callbackPageResponse(t, redirect+"?state="+url.QueryEscape(state)+"&code=test-code")
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	if got := header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("content type = %q", got)
	}
	if header.Get("Content-Security-Policy") == "" || header.Get("X-Content-Type-Options") != "nosniff" || header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers: %#v", header)
	}
	for _, want := range []string{"class=\"mothx-mark\"", "class=\"moark-mark\"", "授权已完成", "Authorization received", "You can close this tab", "可以关闭此页面"} {
		if !strings.Contains(body, want) {
			t.Fatalf("success page missing %q", want)
		}
	}
}

func TestCallbackPageDeniedShowsEscapedError(t *testing.T) {
	reg := OAuthRegistration{
		ClientID: "client", AuthorizeURL: "https://example.test/authorize",
		RedirectURI: "http://127.0.0.1:0/callback",
	}
	attempt, err := Begin(context.Background(), reg)
	if err != nil {
		t.Fatal(err)
	}
	defer attempt.Cancel()
	u, _ := url.Parse(attempt.URL)
	redirect := u.Query().Get("redirect_uri")
	state := u.Query().Get("state")
	desc := "<script>alert(1)</script> 用户取消授权"
	status, _, body := callbackPageResponse(t, redirect+"?state="+url.QueryEscape(state)+"&error=access_denied&error_description="+url.QueryEscape(desc))
	if status != http.StatusOK {
		t.Fatalf("status = %d", status)
	}
	for _, want := range []string{"授权未完成", "Authorization not completed", "access_denied", "&lt;script&gt;alert(1)&lt;/script&gt;", "class=\"mothx-mark\"", "class=\"moark-mark\""} {
		if !strings.Contains(body, want) {
			t.Fatalf("denied page missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Fatal("callback page reflected unescaped error_description")
	}
	if _, err := attempt.Wait(); !errors.Is(err, ErrDenied) {
		t.Fatalf("Wait error = %v, want ErrDenied", err)
	}
}

func TestCallbackPageInvalidAndDuplicate(t *testing.T) {
	reg := OAuthRegistration{
		ClientID: "client", AuthorizeURL: "https://example.test/authorize",
		RedirectURI: "http://127.0.0.1:0/callback",
	}
	attempt, err := Begin(context.Background(), reg)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(attempt.URL)
	redirect := u.Query().Get("redirect_uri")
	state := u.Query().Get("state")
	status, _, body := callbackPageResponse(t, redirect+"?state=wrong&code=wrong-code")
	if status != http.StatusBadRequest || !strings.Contains(body, "授权回调无效") || !strings.Contains(body, "Authorization callback rejected") || !strings.Contains(body, "HTTP 400") || strings.Contains(body, "wrong-code") {
		t.Fatalf("invalid callback page: status=%d body=%s", status, body)
	}
	status, _, body = callbackPageResponse(t, redirect+"?state="+url.QueryEscape(state)+"&error=access_denied")
	if status != http.StatusOK {
		t.Fatalf("denied callback status = %d", status)
	}
	status, _, body = callbackPageResponse(t, redirect+"?state="+url.QueryEscape(state)+"&code=repeat")
	if status != http.StatusGone || !strings.Contains(body, "授权回调已处理") || !strings.Contains(body, "Authorization already received") || !strings.Contains(body, "HTTP 410") {
		t.Fatalf("duplicate callback page: status=%d body=%s", status, body)
	}
	if _, err := attempt.Wait(); !errors.Is(err, ErrDenied) {
		t.Fatalf("Wait error = %v, want ErrDenied", err)
	}
}
