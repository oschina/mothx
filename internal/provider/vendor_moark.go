package provider

func init() {
	RegisterVendorAdapter(simpleVendorAdapter{
		name:    "moark",
		domains: []string{"ai.gitee.com", "api.moark.com"},
	})
}
