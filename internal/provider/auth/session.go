package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Session holds the management grant in memory for the duration of a login.
// The wizard serializes operations and discards the session on exit.
type Session struct {
	reg             OAuthRegistration
	access, refresh string
	expires         time.Time
	scopes          []string
}

var client = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// HTTPError carries recognized diagnostics and a sanitized, redacted server
// message when the fixed OAuth endpoint provides one.
type HTTPError struct {
	Status  int
	Field   string
	Code    string
	Message string
}

func (e *HTTPError) Error() string {
	message := fmt.Sprintf("OAuth HTTP %d", e.Status)
	seen := map[string]bool{}
	status := fmt.Sprintf("%d", e.Status)
	for _, part := range []string{e.Code, e.Message, e.Field} {
		if part == "" || seen[part] {
			continue
		}
		if e.Status > 0 && part == status {
			continue
		}
		seen[part] = true
		message += " · " + part
	}
	return message
}

func responseError(res *http.Response, secrets []string) error {
	data, err := io.ReadAll(io.LimitReader(res.Body, 8192))
	if err != nil {
		return responseErrorData(res.StatusCode, nil, err, secrets)
	}
	return responseErrorData(res.StatusCode, data, nil, secrets)
}

func responseErrorData(status int, data []byte, readErr error, secrets []string) error {
	failure := &HTTPError{Status: status}
	if readErr != nil {
		return failure
	}
	if len(data) > 8192 {
		data = data[:8192]
	}
	failure.Code, failure.Message = parseOAuthErrorPayload(data, secrets)
	if failure.Code == "" && failure.Message == "" && (status == http.StatusBadRequest || status == http.StatusUnprocessableEntity) {
		responseErrorFields(failure, data)
	}
	return failure
}

func responseErrorFields(failure *HTTPError, data []byte) {
	// Validation errors can include submitted values and credentials.
	words := strings.FieldsFunc(strings.ToLower(string(data)), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r == '_') })
	for _, field := range []string{"expired_at", "resources_grant_type", "resources", "namespace", "name", "invalid_grant", "invalid_scope", "invalid_request"} {
		if slices.Contains(words, field) {
			failure.Field = field
			break
		}
	}
}

func parseOAuthErrorPayload(data []byte, secrets []string) (string, string) {
	var payload struct {
		Error            json.RawMessage `json:"error"`
		Message          string          `json:"message"`
		ErrorDescription string          `json:"error_description"`
	}
	if json.Unmarshal(data, &payload) != nil {
		return "", ""
	}
	var code string
	if len(payload.Error) > 0 {
		var codeText string
		if json.Unmarshal(payload.Error, &codeText) == nil {
			code = sanitizeOAuthMessage(codeText, secrets, 80)
		}
	}
	message := payload.Message
	if message == "" {
		message = payload.ErrorDescription
	}
	return code, sanitizeOAuthMessage(message, secrets, 240)
}

func sanitizeOAuthMessage(raw string, secrets []string, maxRunes int) string {
	raw = strings.TrimSpace(scrubDebugString(raw, secrets))
	if raw == "" {
		return ""
	}
	raw = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, raw)
	raw = strings.Join(strings.Fields(raw), " ")
	if raw == "" {
		return ""
	}
	runes := []rune(raw)
	if maxRunes > 0 && len(runes) > maxRunes {
		raw = string(runes[:maxRunes]) + "…"
	}
	return raw
}

const oauthResponseLimit = 2 << 20

// Never propagate raw response bodies or request URLs into user-facing errors.
func request(ctx context.Context, step, method, endpoint, contentType, bearer string, body io.Reader, out any) error {
	debug := oauthDebugEnabled()
	var requestBody []byte
	if body != nil {
		var err error
		requestBody, err = io.ReadAll(body)
		if err != nil {
			return errors.New("invalid OAuth request")
		}
		body = bytes.NewReader(requestBody)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return errors.New("invalid OAuth endpoint")
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	req.Header.Set("Accept", "application/json")
	secrets := collectDebugSecrets(req.URL, bearer, contentType, requestBody)
	started := time.Now()
	res, err := client.Do(req)
	if err != nil {
		if debug {
			writeOAuthRequestDebug(step, req, contentType, bearer, requestBody, 0, nil, time.Since(started), err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("OAuth request failed")
	}
	defer res.Body.Close()
	if debug {
		data, readErr := io.ReadAll(io.LimitReader(res.Body, oauthResponseLimit+1))
		writeOAuthRequestDebug(step, req, contentType, bearer, requestBody, res.StatusCode, data, time.Since(started), readErr)
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return responseErrorData(res.StatusCode, data, readErr, secrets)
		}
		if readErr != nil || len(data) > oauthResponseLimit || json.Unmarshal(data, out) != nil {
			return errors.New("invalid OAuth response")
		}
		return nil
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return responseError(res, secrets)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, oauthResponseLimit+1))
	if err != nil || len(data) > oauthResponseLimit || json.Unmarshal(data, out) != nil {
		return errors.New("invalid OAuth response")
	}
	return nil
}

func (s *Session) exchange(ctx context.Context, form url.Values) error {
	form.Set("client_id", s.reg.ClientID)
	var result struct {
		Access   string `json:"access_token"`
		Refresh  string `json:"refresh_token"`
		Type     string `json:"token_type"`
		Lifetime int64  `json:"expires_in"`
		Scope    string
	}
	step := "token.exchange"
	if form.Get("grant_type") == "refresh_token" {
		step = "token.refresh"
	}
	if err := request(ctx, step, http.MethodPost, s.reg.TokenURL, "application/x-www-form-urlencoded", "", strings.NewReader(form.Encode()), &result); err != nil {
		return fmt.Errorf("token exchange: %w", err)
	}
	if !strings.EqualFold(result.Type, "Bearer") || result.Lifetime <= 0 || result.Lifetime > int64((1<<63-1)/time.Second) || strings.TrimSpace(result.Access) == "" {
		return errors.New("invalid OAuth grant")
	}
	if result.Scope != "" {
		s.scopes = strings.Fields(result.Scope)
	} else if s.access == "" {
		s.scopes = strings.Fields(s.reg.Scope)
	}
	s.access = result.Access
	if result.Refresh != "" {
		s.refresh = result.Refresh
	}
	s.expires = time.Now().Add(time.Duration(result.Lifetime) * time.Second)
	return nil
}

func (s *Session) HasScope(scope string) bool { return slices.Contains(s.scopes, scope) }

// JSON sends a scoped request to the adapter's fixed management API.
func (s *Session) JSON(ctx context.Context, step, method, path string, body io.Reader, out any, scopes ...string) error {
	if time.Until(s.expires) < 15*time.Second && s.refresh != "" {
		if err := s.exchange(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {s.refresh}}); err != nil {
			return err
		}
	}
	if time.Now().After(s.expires) {
		return errors.New("OAuth session expired")
	}
	for _, scope := range scopes {
		if !s.HasScope(scope) {
			return fmt.Errorf("missing OAuth scope %s", scope)
		}
	}
	return request(ctx, step, method, s.reg.ManagementURL+path, "application/json", s.access, body, out)
}
