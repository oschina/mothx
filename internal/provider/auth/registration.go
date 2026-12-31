package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"net/url"
)

// OAuthRegistration describes the public client registered by a vendor adapter.
type OAuthRegistration struct {
	ClientID      string
	AuthorizeURL  string
	TokenURL      string
	ManagementURL string
	RedirectURI   string
	Scope         string
}

// AuthorizationURL binds the browser request to the login attempt's state and
// PKCE verifier. Only the S256 challenge goes to the browser.
func (r OAuthRegistration) AuthorizationURL(state, verifier string) string {
	digest := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {r.ClientID},
		"redirect_uri":          {r.RedirectURI},
		"scope":                 {r.Scope},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(digest[:])},
		"code_challenge_method": {"S256"},
	}
	return r.AuthorizeURL + "?" + query.Encode()
}
