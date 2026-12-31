package provider

type moarkAdapter struct{ simpleVendorAdapter }

func (moarkAdapter) OAuthRegistration() OAuthRegistration {
	return OAuthRegistration{
		ClientID:      "d58c413a7a4541ca81516eff518dd990",
		AuthorizeURL:  "https://moark.com/oauth/authorize",
		ManagementURL: "https://moark.com/api/open/v1",
		TokenURL:      "https://moark.com/api/open/oauth/token",
		RedirectURI:   "http://127.0.0.1:17872/oauth/callback/moark",
		Scope:         "user_info organizations api_key:read api_key:create",
	}
}

func init() {
	RegisterVendorAdapter(moarkAdapter{simpleVendorAdapter{
		name:    "moark",
		domains: []string{"ai.gitee.com", "api.moark.com"},
	}})
}
