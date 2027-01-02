// Package qq implements the QQ Bot gateway and messaging API.
package qq

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultAPIURL    = "https://api.sgroup.qq.com"
	defaultTokenURL  = "https://bots.qq.com"
	maxResponseBytes = 1 << 20
)

type apiError struct{ Status, Code int }

func (e *apiError) Error() string { return fmt.Sprintf("QQ API HTTP %d (code %d)", e.Status, e.Code) }

// Client keeps credentials and token refresh inside the transport.
type Client struct {
	appID, appSecret string
	apiURL, tokenURL string
	http             *http.Client
	mu               sync.Mutex
	token            string
	expires          time.Time
}

func newClient(appID, secret string) *Client {
	return &Client{appID: appID, appSecret: secret, apiURL: defaultAPIURL, tokenURL: defaultTokenURL, http: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.expires) {
		return c.token, nil
	}
	var result struct {
		Token   string          `json:"access_token"`
		Expires json.RawMessage `json:"expires_in"`
	}
	if err := c.request(ctx, http.MethodPost, c.tokenURL+"/app/getAppAccessToken", "", map[string]string{"appId": c.appID, "clientSecret": c.appSecret}, &result); err != nil {
		return "", err
	}
	raw := strings.Trim(string(result.Expires), `"`)
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds <= 0 || result.Token == "" {
		return "", errors.New("QQ token response is incomplete")
	}
	c.token = result.Token
	c.expires = time.Now().Add(time.Duration(seconds) * time.Second * 9 / 10)
	return c.token, nil
}

func (c *Client) call(ctx context.Context, method, path string, body, result any) error {
	token, err := c.accessToken(ctx)
	if err != nil {
		return err
	}
	err = c.request(ctx, method, c.apiURL+path, token, body, result)
	var apiErr *apiError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized {
		c.mu.Lock()
		if c.token == token {
			c.token = ""
		}
		c.mu.Unlock()
		// A rejected authentication request performed no message operation.
		token, refreshErr := c.accessToken(ctx)
		if refreshErr != nil {
			return refreshErr
		}
		return c.request(ctx, method, c.apiURL+path, token, body, result)
	}
	return err
}

func (c *Client) request(ctx context.Context, method, endpoint, token string, body, result any) error {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, payload)
	if err != nil {
		return errors.New("invalid QQ endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "QQBot "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return errors.New("QQ transport request failed")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil || len(data) > maxResponseBytes {
		return errors.New("invalid QQ response")
	}
	var status struct {
		Code int `json:"code"`
	}
	_ = json.Unmarshal(data, &status)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || status.Code != 0 {
		return &apiError{Status: resp.StatusCode, Code: status.Code}
	}
	if result != nil && json.Unmarshal(data, result) != nil {
		return errors.New("invalid QQ response JSON")
	}
	return nil
}

func targetPath(target, resource string) (string, error) {
	kind, id, ok := strings.Cut(target, ":")
	if !ok || id == "" {
		return "", errors.New("QQ target must be c2c:<openid> or group:<openid>")
	}
	switch kind {
	case "c2c":
		return "/v2/users/" + url.PathEscape(id) + "/" + resource, nil
	case "group":
		return "/v2/groups/" + url.PathEscape(id) + "/" + resource, nil
	default:
		return "", errors.New("unsupported QQ target")
	}
}
