package serve

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/oschina/mothx/internal/config"
)

const tokenMaskPrefix = "***mothx:"

var tokenMaskKey = rand.Text()

func maskedAuthToken(token string) string {
	if token == "" {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(tokenMaskKey))
	mac.Write([]byte(token))
	return fmt.Sprintf("%s%x", tokenMaskPrefix, mac.Sum(nil)[:16])
}

// MaskServeConfigForAPI returns a copy of the serve configuration whose
// credentials are masked for management API responses.
func MaskServeConfigForAPI(cfg *Config) *Config {
	if cfg == nil {
		return nil
	}
	out := cloneServeConfig(cfg)
	if out == nil {
		return nil
	}
	for i, token := range out.API.Auth.Tokens {
		out.API.Auth.Tokens[i] = maskedAuthToken(token)
	}
	out.Channels.Feishu.AppSecret = config.MaskSecret(out.Channels.Feishu.AppSecret)
	out.Channels.QQ.AppSecret = config.MaskSecret(out.Channels.QQ.AppSecret)
	return out
}

// RestoreMaskedServeConfigSecrets restores stored credentials where incoming
// echoed their masked projection unchanged.
func RestoreMaskedServeConfigSecrets(existing, incoming *Config) error {
	if existing == nil || incoming == nil {
		return nil
	}
	rawTokens := make(map[string]string, len(existing.API.Auth.Tokens))
	for _, token := range existing.API.Auth.Tokens {
		if token == "" {
			continue
		}
		rawTokens[maskedAuthToken(token)] = token
	}
	for i, token := range incoming.API.Auth.Tokens {
		if raw, ok := rawTokens[token]; ok {
			incoming.API.Auth.Tokens[i] = raw
		} else if strings.HasPrefix(token, tokenMaskPrefix) {
			return fmt.Errorf("stale authentication token reference, reload the serve configuration")
		}
	}
	incoming.Channels.Feishu.AppSecret = config.RestoreMaskedSecret(incoming.Channels.Feishu.AppSecret, existing.Channels.Feishu.AppSecret)
	incoming.Channels.QQ.AppSecret = config.RestoreMaskedSecret(incoming.Channels.QQ.AppSecret, existing.Channels.QQ.AppSecret)
	return nil
}

func maskChannelConfigured(platform string, configured map[string]any) map[string]any {
	if (platform != "feishu" && platform != "qq") || configured == nil {
		return configured
	}
	out := make(map[string]any, len(configured))
	for key, value := range configured {
		out[key] = value
	}
	if secret, ok := out["appSecret"].(string); ok {
		out["appSecret"] = config.MaskSecret(secret)
	}
	return out
}
