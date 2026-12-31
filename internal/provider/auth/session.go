package auth

import (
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

// HTTPError carries only recognized diagnostics, never arbitrary server text.
type HTTPError struct {
	Status int
	Field  string
}

func (e *HTTPError) Error() string {
	message := fmt.Sprintf("OAuth HTTP %d", e.Status)
	if e.Field != "" {
		message += " · " + e.Field
	}
	return message
}

func responseError(res *http.Response) error {
	failure := &HTTPError{Status: res.StatusCode}
	if res.StatusCode != http.StatusBadRequest && res.StatusCode != http.StatusUnprocessableEntity {
		return failure
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 8192))
	if err != nil {
		return failure
	}
	// Validation errors can include submitted values and credentials.
	words := strings.FieldsFunc(strings.ToLower(string(data)), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r == '_') })
	for _, field := range []string{"expired_at", "resources_grant_type", "resources", "namespace", "name", "invalid_grant", "invalid_scope", "invalid_request"} {
		if slices.Contains(words, field) {
			failure.Field = field
			break
		}
	}
	return failure
}

// Never propagate response bodies or request URLs into user-facing errors.
func request(ctx context.Context, method, endpoint, contentType, bearer string, body io.Reader, out any) error {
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
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("OAuth request failed")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return responseError(res)
	}
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) > limit || json.Unmarshal(data, out) != nil {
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
	if err := request(ctx, http.MethodPost, s.reg.TokenURL, "application/x-www-form-urlencoded", "", strings.NewReader(form.Encode()), &result); err != nil {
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
func (s *Session) JSON(ctx context.Context, method, path string, body io.Reader, out any, scopes ...string) error {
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
	return request(ctx, method, s.reg.ManagementURL+path, "application/json", s.access, body, out)
}
