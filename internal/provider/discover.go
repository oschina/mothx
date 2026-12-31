package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider/auth"
)

// defaultDiscoverTimeout bounds a single model-discovery request.
const defaultDiscoverTimeout = 30 * time.Second

// discoverMaxResponseBytes caps how much of a /models response body is read.
const discoverMaxResponseBytes = 8 << 20

// DiscoveredModel is a model entry normalized from a provider /models listing
// endpoint. It is intentionally separate from config.ModelConfig because
// discovery results are drafts until a user explicitly adds them.
type DiscoveredModel struct {
	ID            string   `json:"id"`
	Name          string   `json:"name,omitempty"`
	ContextWindow int      `json:"contextWindow,omitempty"`
	MaxTokens     int      `json:"maxTokens,omitempty"`
	Input         []string `json:"input,omitempty"`
	Reasoning     bool     `json:"reasoning,omitempty"`
}

// DiscoverModelsOptions describes how to reach a provider /models endpoint.
type DiscoverModelsOptions struct {
	ProviderID  string
	API         string
	BaseURL     string
	APIKey      string // literal key or a ${ENV_VAR} reference
	HTTPProxy   string
	ForceHTTP11 bool
	Headers     map[string]string
	Timeout     time.Duration // zero means defaultDiscoverTimeout
	// BlockUnsafeTargets rejects cloud-metadata/link-local destinations and
	// validates every redirect, for network probes triggered by API clients.
	BlockUnsafeTargets bool
}

// metadataProbeIPs lists cloud metadata addresses that are not link-local.
var metadataProbeIPs = []net.IP{
	net.ParseIP("100.100.100.200"),
	net.ParseIP("fd00:ec2::254"),
}

func isUnsafeProbeIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		return true
	}
	for _, blocked := range metadataProbeIPs {
		if ip.Equal(blocked) {
			return true
		}
	}
	return false
}

func validateProbeHost(ctx context.Context, host string) error {
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if host == "" {
		return fmt.Errorf("host is required")
	}
	lower := strings.ToLower(host)
	if lower == "metadata" || lower == "metadata.google.internal" || lower == "instance-data" {
		return fmt.Errorf("host %q is not allowed for provider probes", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if isUnsafeProbeIP(ip) {
			return fmt.Errorf("address %q is not allowed for provider probes", host)
		}
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(lookupCtx, host)
	if err != nil {
		return nil // let the real request report an unreachable host
	}
	for _, addr := range addrs {
		if isUnsafeProbeIP(addr.IP) {
			return fmt.Errorf("host %q resolves to a disallowed probe address", host)
		}
	}
	return nil
}

// ValidateProbeEndpoint validates a user-supplied provider probe URL (and an
// optional proxy) before the server opens a connection on the caller's behalf.
func ValidateProbeEndpoint(ctx context.Context, rawBaseURL, rawProxyURL string) error {
	endpoint, err := ModelsEndpoint(rawBaseURL)
	if err != nil {
		return err
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return fmt.Errorf("invalid baseUrl: %w", err)
	}
	if u.User != nil {
		return fmt.Errorf("baseUrl must not contain embedded credentials")
	}
	if err := validateProbeHost(ctx, u.Hostname()); err != nil {
		return err
	}
	if proxy := strings.TrimSpace(rawProxyURL); proxy != "" {
		pu, err := url.Parse(proxy)
		if err != nil || pu.Scheme == "" || pu.Host == "" {
			return fmt.Errorf("proxy URL must include scheme and host")
		}
		if pu.User != nil {
			return fmt.Errorf("proxy URL must not contain embedded credentials")
		}
		if err := validateProbeHost(ctx, pu.Hostname()); err != nil {
			return err
		}
	}
	return nil
}

// ModelsEndpoint derives the absolute /models URL from a provider base URL.
func ModelsEndpoint(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("baseUrl must be an absolute http(s) URL")
	}
	path := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(path, "/models") {
		path += "/models"
	}
	u.Path = path
	return u.String(), nil
}

// ResolveSecretRef expands ${ENV_VAR} references against the environment and
// returns any other value unchanged.
func ResolveSecretRef(value string) string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "${") && strings.HasSuffix(value, "}") {
		return os.Getenv(value[2 : len(value)-1])
	}
	return value
}

// ApplyDiscoveryAuthHeaders sets API-type specific auth headers plus any custom
// headers on a discovery request.
func ApplyDiscoveryAuthHeaders(req *http.Request, api, apiKey string, headers map[string]string) {
	api = strings.ToLower(strings.TrimSpace(api))
	switch {
	case strings.HasPrefix(api, "anthropic"):
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	case strings.HasPrefix(api, "google"):
		if strings.HasPrefix(apiKey, "ya29.") || strings.HasPrefix(apiKey, "gya29.") {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		} else {
			req.Header.Set("x-goog-api-key", apiKey)
		}
	default:
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	req.Header.Set("Accept", "application/json")
	ApplyHeaders(req, headers)
}

// FetchDiscoveredModels issues a GET against endpoint using client and parses
// the response. Errors never include the upstream response body: providers can
// return credentials, private diagnostics, or arbitrary HTML there, and the
// HTTP status alone is enough to explain a discovery failure.
func FetchDiscoveredModels(ctx context.Context, client *http.Client, endpoint, api, apiKey string, headers map[string]string) ([]DiscoveredModel, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	ApplyDiscoveryAuthHeaders(request, api, apiKey, headers)
	resp, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetch models: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, discoverMaxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read models response: %v", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("models endpoint returned HTTP %d", resp.StatusCode)
	}
	models, err := ParseDiscoveredModels(body)
	if err != nil {
		return nil, fmt.Errorf("parse models response: %v", err)
	}
	for index := range models {
		models[index].Input = InputsForAPI(api, models[index].Input)
	}
	return models, nil
}

// DiscoverModels validates the base URL, builds an HTTP client honoring proxy
// and HTTP/1.1 options, and fetches the provider /models listing.
func DiscoverModels(ctx context.Context, opts DiscoverModelsOptions) ([]DiscoveredModel, error) {
	endpoint, err := ModelsEndpoint(opts.BaseURL)
	if err != nil {
		return nil, err
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultDiscoverTimeout
	}
	if opts.BlockUnsafeTargets {
		if err := ValidateProbeEndpoint(ctx, opts.BaseURL, opts.HTTPProxy); err != nil {
			return nil, err
		}
	}
	client, err := NewHTTPClientWithOptions(timeout, HTTPClientOptions{ProxyURL: opts.HTTPProxy, ForceHTTP11: opts.ForceHTTP11})
	if err != nil {
		return nil, fmt.Errorf("configure HTTP client: %v", err)
	}
	if opts.BlockUnsafeTargets {
		attachProbeDialGuard(client)
	}
	ref, err := ProbeLogin(opts.ProviderID, &config.ProviderConfig{API: opts.API, BaseURL: opts.BaseURL, APIKey: opts.APIKey, HTTPProxy: opts.HTTPProxy, Headers: opts.Headers})
	if err != nil {
		return nil, err
	}
	key := ResolveSecretRef(opts.APIKey)
	if ref != "" {
		reg, _ := ProviderOAuth(opts.ProviderID)
		key, err = auth.Resolve(opts.ProviderID, reg.ClientID, ref)
		if err != nil {
			return nil, err
		}
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return FetchDiscoveredModels(ctx, client, endpoint, opts.API, key, opts.Headers)
}

// ParseDiscoveredModels normalizes a /models response body from the common
// provider envelope shapes ({"data": [...]}, {"models": [...]}, or a bare
// array) into DiscoveredModel entries.
func ParseDiscoveredModels(body []byte) ([]DiscoveredModel, error) {
	var envelope struct {
		Data   []json.RawMessage `json:"data"`
		Models []json.RawMessage `json:"models"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		var raw []json.RawMessage
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, err
		}
		envelope.Data = raw
	}
	items := envelope.Data
	if len(items) == 0 {
		items = envelope.Models
	}
	result := make([]DiscoveredModel, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for _, raw := range items {
		var item struct {
			ID            string   `json:"id"`
			Name          string   `json:"name"`
			DisplayName   string   `json:"displayName"`
			ContextWindow int      `json:"contextWindow"`
			ContextLength int      `json:"context_length"`
			MaxTokens     int      `json:"maxTokens"`
			MaxOutput     int      `json:"max_output_tokens"`
			MaxTokensAlt  int      `json:"max_tokens"`
			Input         []string `json:"input"`
			InputAlt      []string `json:"input_modalities"`
			Reasoning     *bool    `json:"reasoning"`
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			continue
		}
		id := normalizeDiscoveredModelID(item.ID)
		if id == "" {
			id = normalizeDiscoveredModelID(item.Name)
		}
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		preset := config.PresetModelConfig("", id, nil)
		name := strings.TrimSpace(item.Name)
		if name == "" || normalizeDiscoveredModelID(name) == id {
			name = strings.TrimSpace(item.DisplayName)
		}
		if name == "" {
			name = preset.Name
		}
		input := append([]string(nil), item.Input...)
		if len(input) == 0 {
			input = append([]string(nil), item.InputAlt...)
		}
		if len(input) == 0 {
			input = config.CloneStringSlice(preset.Input)
		}
		contextWindow := item.ContextWindow
		if contextWindow == 0 {
			contextWindow = item.ContextLength
		}
		if contextWindow == 0 {
			contextWindow = preset.ContextWindow
		}
		maxTokens := item.MaxTokens
		if maxTokens == 0 {
			maxTokens = item.MaxOutput
		}
		if maxTokens == 0 {
			maxTokens = item.MaxTokensAlt
		}
		if maxTokens == 0 {
			maxTokens = preset.MaxTokens
		}
		reasoning := preset.Reasoning
		if item.Reasoning != nil {
			reasoning = *item.Reasoning
		}
		result = append(result, DiscoveredModel{ID: id, Name: name, ContextWindow: contextWindow, MaxTokens: maxTokens, Input: input, Reasoning: reasoning})
	}
	return result, nil
}

func attachProbeDialGuard(client *http.Client) {
	if client == nil {
		return
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if req.URL.User != nil {
			return fmt.Errorf("redirect target must not contain embedded credentials")
		}
		return validateProbeHost(req.Context(), req.URL.Hostname())
	}
	transport, ok := client.Transport.(*http.Transport)
	if !ok || transport == nil {
		return
	}
	dialer := &net.Dialer{Timeout: streamConnectTimeout, KeepAlive: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
			if isUnsafeProbeIP(ip) {
				return nil, fmt.Errorf("address %q is not allowed for provider probes", host)
			}
			return dialer.DialContext(ctx, network, addr)
		}
		lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		addrs, err := net.DefaultResolver.LookupIPAddr(lookupCtx, host)
		if err != nil {
			return nil, err
		}
		var lastErr error
		for _, resolved := range addrs {
			if isUnsafeProbeIP(resolved.IP) {
				return nil, fmt.Errorf("host %q resolves to a disallowed probe address", host)
			}
		}
		for _, resolved := range addrs {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(resolved.IP.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		if lastErr == nil {
			lastErr = fmt.Errorf("no addresses resolved for %s", host)
		}
		return nil, lastErr
	}
}

func normalizeDiscoveredModelID(value string) string {
	value = strings.TrimSpace(value)
	if marker := strings.LastIndex(value, "/models/"); marker >= 0 {
		value = value[marker+len("/models/"):]
	} else {
		value = strings.TrimPrefix(value, "models/")
	}
	return strings.TrimSpace(value)
}
