package channels

import "testing"

// Saving one card must not hydrate the others: a typed secret or an unsaved
// edit in another card has to survive until the user saves that card.
func TestApplyViewSectionKeepsOtherCardsDrafts(t *testing.T) {
	panel := NewPanel()
	panel.FeishuAppID = "typed-app-id"
	panel.FeishuAppSecret = "typed-app-secret"
	panel.FeishuWorkDir = "/work/edited"
	panel.WechatCredential = "typed-cred"
	panel.WechatWorkDir = "/work/wechat-edit"

	view := &ConfigView{
		Artifact: true,
		Wechat: WechatView{
			Enabled:              true,
			WorkDir:              "/work/wechat-saved",
			CredentialConfigured: true,
		},
		Feishu: FeishuView{
			Enabled:             true,
			WorkDir:             "/work/feishu-server",
			AppIDConfigured:     true,
			AppSecretConfigured: true,
		},
	}
	panel.ApplyViewSection(view, "wechat")

	if panel.WechatWorkDir != "/work/wechat-saved" || panel.WechatCredential != "" ||
		!panel.WechatCredentialConfigured || panel.WechatClearCredential {
		t.Fatalf("saved wechat card not hydrated: %+v", panel.State)
	}
	if panel.FeishuAppID != "typed-app-id" || panel.FeishuAppSecret != "typed-app-secret" ||
		panel.FeishuWorkDir != "/work/edited" {
		t.Fatalf("unsaved feishu card was overwritten: %+v", panel.State)
	}
}

// A full load still hydrates every card and clears all write-only inputs.
func TestApplyViewHydratesEveryCard(t *testing.T) {
	panel := NewPanel()
	panel.WechatCredential = "typed"
	panel.FeishuAppSecret = "typed"
	panel.ApplyView(&ConfigView{
		Artifact: true,
		Wechat:   WechatView{Enabled: true, WorkDir: "/w", CredentialConfigured: true},
		Feishu:   FeishuView{Enabled: true, WorkDir: "/f", AppSecretConfigured: true},
	})
	if !panel.Loaded || panel.WechatCredential != "" || panel.FeishuAppSecret != "" {
		t.Fatalf("full hydration = %+v", panel.State)
	}
	if panel.WechatWorkDir != "/w" || panel.FeishuWorkDir != "/f" || !panel.Artifact {
		t.Fatalf("full projection = %+v", panel.State)
	}
}

// The clear toggle wins over a typed value, but the UI clears the input when it
// is switched on; this locks the wire rule that the two are never sent together.
func TestClearAndTypedSecretAreMutuallyExclusiveOnTheWire(t *testing.T) {
	panel := &State{WechatWorkDir: "/w", WechatClearCredential: true, WechatCredential: "typed"}
	request, err := BuildWechatRequest(panel)
	if err != nil {
		t.Fatal(err)
	}
	wechat := request["patch"].(map[string]any)["wechat"].(map[string]any)
	if wechat["clearCredPath"] != true {
		t.Fatalf("clear flag missing: %#v", wechat)
	}
	if _, ok := wechat["credPath"]; ok {
		t.Fatalf("typed value must not be sent with a clear flag: %#v", wechat)
	}
}
