package provider

func init() {
	RegisterVendorAdapter(simpleVendorAdapter{
		name:    "aiapi-network",
		domains: []string{"api.aiapi.network"},
	})
}
