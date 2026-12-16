package skillhub

import (
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/oschina/mothx/internal/config"
)

// ClientsForSettings constructs the enabled built-in market clients from settings.
// Custom IDs are reserved for future adapters and are ignored rather than silently
// treating an incompatible API as SkillHub or ClawHub.
func ClientsForSettings(settings config.SkillHubSettings) []MarketClient {
	markets := settings.Markets
	if len(markets) == 0 {
		return defaultMarketClients()
	}
	clients := make([]MarketClient, 0, len(markets))
	for _, market := range markets {
		if !market.Enabled {
			continue
		}
		baseURL := strings.TrimSpace(market.APIURL)
		if baseURL == "" {
			switch Market(market.ID) {
			case MarketYuandun:
				baseURL = YuandunDefaultBaseURL
			case MarketSkillHub:
				baseURL = skillHubDefaultURL
			case MarketClawHub:
				baseURL = clawHubDefaultURL
			}
		}
		client := httpClientWithToken(market.APIToken, baseURL)
		switch Market(market.ID) {
		case MarketYuandun:
			clients = append(clients, NewYuandunClient(baseURL, client))
		case MarketSkillHub:
			clients = append(clients, NewSkillHubClient(baseURL, client))
		case MarketClawHub:
			clients = append(clients, NewClawHubClient(baseURL, client))
		}
	}
	return clients
}

func defaultMarketClients() []MarketClient {
	return []MarketClient{
		NewYuandunClient("", nil),
		NewSkillHubClient("", nil),
		NewClawHubClient("", nil),
	}
}

// MarketAvailable reports whether a market can actually be used with the current
// settings. Every built-in market has a default deployment origin, so an enabled
// entry is usable unless a caller explicitly disables it.
func MarketAvailable(settings config.SkillHubSettings, market Market) bool {
	if len(settings.Markets) == 0 {
		return market == MarketYuandun || market == MarketSkillHub || market == MarketClawHub
	}
	for _, entry := range settings.Markets {
		if !entry.Enabled || Market(entry.ID) != market {
			continue
		}
		return true
	}
	return false
}

func hasMarket(markets []config.SkillHubMarketSettings, market Market) bool {
	for _, entry := range markets {
		if Market(entry.ID) == market {
			return true
		}
	}
	return false
}

// ResolveDefaultMarket applies the configured preference, then falls back to the
// highest-priority enabled market.
func ResolveDefaultMarket(settings config.SkillHubSettings) Market {
	preferred := Market(strings.TrimSpace(settings.DefaultMarket))
	if preferred == MarketSkillHub && (len(settings.Markets) == 0 || hasMarket(settings.Markets, MarketYuandun)) {
		// skillhub.cn was the implicit pre-源盾 product default. Migrate it
		// unless the user has a custom market list without 源盾.
		preferred = MarketYuandun
	}
	if preferred != "" && MarketAvailable(settings, preferred) {
		return preferred
	}
	for _, market := range []Market{MarketYuandun, MarketSkillHub, MarketClawHub} {
		if MarketAvailable(settings, market) {
			return market
		}
	}
	return MarketSkillHub
}

type tokenTransport struct {
	token string
	host  string
	next  http.RoundTripper
}

func tokenRequestAllowed(req *http.Request, allowedHost string) bool {
	if req == nil || req.URL == nil || allowedHost == "" {
		return false
	}
	host := strings.ToLower(req.URL.Hostname())
	if host != strings.ToLower(allowedHost) {
		return false
	}
	if strings.EqualFold(req.URL.Scheme, "https") {
		return true
	}
	if !strings.EqualFold(req.URL.Scheme, "http") {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (t tokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	// Attach the bearer token only to the configured API origin over HTTPS (or
	// loopback HTTP for local development), never to redirect targets/CDNs.
	if tokenRequestAllowed(clone, t.host) {
		clone.Header.Set("Authorization", "Bearer "+t.token)
	} else {
		clone.Header.Del("Authorization")
	}
	return t.next.RoundTrip(clone)
}
func httpClientWithToken(token, baseURL string) *http.Client {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	host := ""
	if u, err := url.Parse(strings.TrimSpace(baseURL)); err == nil {
		host = u.Hostname()
	}
	return &http.Client{Timeout: defaultRequestTimeout, Transport: tokenTransport{token: token, host: host, next: http.DefaultTransport}}
}
