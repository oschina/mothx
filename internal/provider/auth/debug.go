package auth

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/oschina/mothx/internal/config"
)

const maxDebugBodyLog = 64 << 10

type oauthDebugEvent struct {
	Time     string         `json:"time"`
	Step     string         `json:"step"`
	Request  map[string]any `json:"request,omitempty"`
	Response map[string]any `json:"response,omitempty"`
	Error    string         `json:"error,omitempty"`
}

var oauthDebugMu sync.Mutex

func oauthDebugEnabled() bool {
	return strings.TrimSpace(os.Getenv("OAUTH_DEBUG")) == "1"
}

func writeOAuthDebug(event oauthDebugEvent) {
	if !oauthDebugEnabled() {
		return
	}
	event.Time = time.Now().Format(time.RFC3339Nano)
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	dir := filepath.Join(config.ConfigDir(), "oauth")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	_ = os.Chmod(dir, 0o700)
	path := filepath.Join(dir, "oauth.log")
	oauthDebugMu.Lock()
	defer oauthDebugMu.Unlock()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	_ = os.Chmod(path, 0o600)
	_, _ = file.Write(append(data, '\n'))
	_ = file.Close()
}

// DebugEvent records an orchestration step when OAUTH_DEBUG=1. Callers must
// only pass display-safe request metadata and response summaries.
func DebugEvent(step string, request, response map[string]any, errText string) {
	if !oauthDebugEnabled() {
		return
	}
	writeOAuthDebug(oauthDebugEvent{
		Step:     step,
		Request:  request,
		Response: response,
		Error:    errText,
	})
}

func debugSensitiveKey(key string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(key), "-", "_"))
	switch normalized {
	case "masked_api_key", "masked_key", "token_type", "code_challenge", "code_challenge_method":
		return false
	case "access_token", "refresh_token", "id_token", "token", "api_key", "apikey",
		"client_secret", "secret", "password", "credential", "credentials", "key",
		"code", "code_verifier", "state", "verifier", "authorization",
		"proxy_authorization", "cookie", "set_cookie":
		return true
	}
	return strings.Contains(normalized, "secret") ||
		strings.Contains(normalized, "password") ||
		strings.HasSuffix(normalized, "_token") ||
		(strings.Contains(normalized, "api_key") && !strings.HasPrefix(normalized, "masked_"))
}

func debugSensitiveHeader(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "authorization" || lower == "proxy-authorization" || lower == "cookie" || lower == "set-cookie" || lower == "referer" {
		return true
	}
	for _, fragment := range []string{"token", "secret", "api-key", "apikey", "password", "credential"} {
		if strings.Contains(lower, fragment) {
			return true
		}
	}
	return false
}

func debugURL(target *url.URL) string {
	if target == nil {
		return ""
	}
	copyURL := *target
	if copyURL.User != nil {
		copyURL.User = url.User("***")
	}
	query := copyURL.Query()
	redacted := url.Values{}
	for key, values := range query {
		if debugSensitiveKey(key) {
			redacted[key] = []string{"***"}
		} else {
			redacted[key] = values
		}
	}
	copyURL.RawQuery = redacted.Encode()
	return copyURL.String()
}

func debugURLParams(query url.Values) map[string]any {
	params := map[string]any{}
	for key, values := range query {
		if debugSensitiveKey(key) {
			params[key] = "***"
			continue
		}
		if len(values) == 1 {
			params[key] = values[0]
		} else {
			params[key] = append([]string(nil), values...)
		}
	}
	return params
}

func debugHeaders(header http.Header) map[string]any {
	headers := map[string]any{}
	for name, values := range header {
		if debugSensitiveHeader(name) {
			if strings.EqualFold(name, "Authorization") && len(values) > 0 {
				if scheme, _, ok := strings.Cut(values[0], " "); ok && scheme != "" {
					headers[name] = scheme + " ***"
					continue
				}
			}
			headers[name] = "***"
			continue
		}
		if len(values) == 1 {
			headers[name] = values[0]
		} else {
			headers[name] = append([]string(nil), values...)
		}
	}
	return headers
}

func collectDebugSecrets(target *url.URL, bearer string, contentType string, body []byte) []string {
	var secrets []string
	add := func(value string) {
		if len(value) >= 4 && !strings.Contains(value, "***") {
			secrets = append(secrets, value)
		}
	}
	if target != nil {
		for key, values := range target.Query() {
			if !debugSensitiveKey(key) {
				continue
			}
			for _, value := range values {
				add(value)
			}
		}
	}
	add(bearer)
	if len(body) == 0 {
		return secrets
	}
	lowerType := strings.ToLower(contentType)
	if strings.Contains(lowerType, "application/x-www-form-urlencoded") {
		if form, err := url.ParseQuery(string(body)); err == nil {
			for key, values := range form {
				if !debugSensitiveKey(key) {
					continue
				}
				for _, value := range values {
					add(value)
				}
			}
		}
		return secrets
	}
	if strings.Contains(lowerType, "json") {
		var value any
		if json.Unmarshal(body, &value) == nil {
			collectDebugJSONSecrets(value, add)
		}
	}
	return secrets
}

func collectDebugJSONSecrets(value any, add func(string)) {
	switch typed := value.(type) {
	case map[string]any:
		for key, nested := range typed {
			if debugSensitiveKey(key) {
				if text, ok := nested.(string); ok {
					add(text)
				}
				continue
			}
			collectDebugJSONSecrets(nested, add)
		}
	case []any:
		for _, nested := range typed {
			collectDebugJSONSecrets(nested, add)
		}
	}
}

func scrubDebugString(value string, secrets []string) string {
	ordered := append([]string(nil), secrets...)
	sort.Slice(ordered, func(i, j int) bool { return len(ordered[i]) > len(ordered[j]) })
	for _, secret := range ordered {
		if secret != "" {
			value = strings.ReplaceAll(value, secret, "***")
		}
	}
	return value
}

func redactDebugValue(value any, secrets []string) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, nested := range typed {
			if debugSensitiveKey(key) {
				out[key] = "***"
				continue
			}
			out[key] = redactDebugValue(nested, secrets)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, nested := range typed {
			out[i] = redactDebugValue(nested, secrets)
		}
		return out
	case string:
		return scrubDebugString(typed, secrets)
	default:
		return value
	}
}

func debugBodyParams(contentType string, body []byte, secrets []string) any {
	if len(body) == 0 {
		return nil
	}
	if len(body) > maxDebugBodyLog {
		return map[string]any{
			"truncated": true,
			"raw":       scrubDebugString(string(body[:maxDebugBodyLog]), secrets),
		}
	}
	lowerType := strings.ToLower(contentType)
	if strings.Contains(lowerType, "application/x-www-form-urlencoded") {
		form, err := url.ParseQuery(string(body))
		if err != nil {
			return map[string]any{"raw": scrubDebugString(string(body), secrets)}
		}
		params := map[string]any{}
		for key, values := range form {
			if debugSensitiveKey(key) {
				params[key] = []string{"***"}
				continue
			}
			params[key] = append([]string(nil), values...)
		}
		return params
	}
	var value any
	if json.Unmarshal(body, &value) == nil {
		return redactDebugValue(value, secrets)
	}
	return map[string]any{"raw": scrubDebugString(string(body), secrets)}
}

func writeOAuthRequestDebug(step string, req *http.Request, contentType, bearer string, requestBody []byte, status int, responseBody []byte, duration time.Duration, err error) {
	if !oauthDebugEnabled() {
		return
	}
	secrets := collectDebugSecrets(req.URL, bearer, contentType, requestBody)
	event := oauthDebugEvent{
		Step: step,
		Request: map[string]any{
			"method":  req.Method,
			"url":     debugURL(req.URL),
			"headers": debugHeaders(req.Header),
			"params":  debugBodyParams(contentType, requestBody, secrets),
		},
	}
	if query := req.URL.Query(); len(query) > 0 {
		event.Request["query"] = debugURLParams(query)
	}
	if status != 0 {
		event.Response = map[string]any{
			"status":     status,
			"durationMs": duration.Milliseconds(),
			"params":     debugBodyParams("application/json", responseBody, secrets),
		}
	}
	if err != nil {
		event.Error = scrubDebugString(err.Error(), secrets)
	}
	writeOAuthDebug(event)
}

func writeOAuthAuthorizeDebug(authorizationURL string) {
	if !oauthDebugEnabled() {
		return
	}
	target, err := url.Parse(authorizationURL)
	if err != nil {
		return
	}
	writeOAuthDebug(oauthDebugEvent{
		Step: "authorize",
		Request: map[string]any{
			"method": http.MethodGet,
			"url":    debugURL(target),
			"params": debugURLParams(target.Query()),
		},
	})
}

func writeOAuthCallbackDebug(r *http.Request, status int, result string) {
	if !oauthDebugEnabled() {
		return
	}
	target := &url.URL{
		Scheme:   "http",
		Host:     r.Host,
		Path:     r.URL.Path,
		RawQuery: r.URL.RawQuery,
	}
	writeOAuthDebug(oauthDebugEvent{
		Step: "callback",
		Request: map[string]any{
			"method":  r.Method,
			"url":     debugURL(target),
			"headers": debugHeaders(r.Header),
			"params":  debugURLParams(r.URL.Query()),
		},
		Response: map[string]any{
			"status": status,
			"params": map[string]any{"result": result},
		},
	})
}
