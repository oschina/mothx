package channels

import (
	"strings"
	"testing"
)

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

// QQ omits empty write-only inputs so a stored app id/secret is preserved;
// typed values are trimmed and clear flags always win over typed input.
func TestBuildQQRequestOmissionSetAndClear(t *testing.T) {
	panel := &State{QQEnabled: true, QQWorkDir: " /qq/wd "}
	request, err := BuildQQRequest(panel)
	if err != nil {
		t.Fatal(err)
	}
	qq := request["patch"].(map[string]any)["qq"].(map[string]any)
	if qq["enabled"] != true || qq["workDir"] != "/qq/wd" {
		t.Fatalf("qq patch = %#v", qq)
	}
	if _, ok := qq["appId"]; ok {
		t.Fatalf("empty app id must be omitted: %#v", qq)
	}
	if _, ok := qq["appSecret"]; ok {
		t.Fatalf("empty app secret must be omitted: %#v", qq)
	}

	panel.QQAppID = " typed-id "
	panel.QQAppSecret = " typed-secret "
	request, err = BuildQQRequest(panel)
	if err != nil {
		t.Fatal(err)
	}
	qq = request["patch"].(map[string]any)["qq"].(map[string]any)
	if qq["appId"] != "typed-id" || qq["appSecret"] != "typed-secret" {
		t.Fatalf("qq typed patch = %#v", qq)
	}
	if _, ok := qq["clearAppId"]; ok {
		t.Fatalf("qq patch must not set and clear app id together: %#v", qq)
	}
	if _, ok := qq["clearAppSecret"]; ok {
		t.Fatalf("qq patch must not set and clear app secret together: %#v", qq)
	}

	panel.QQClearAppID = true
	panel.QQClearSecret = true
	request, err = BuildQQRequest(panel)
	if err != nil {
		t.Fatal(err)
	}
	qq = request["patch"].(map[string]any)["qq"].(map[string]any)
	if qq["clearAppId"] != true || qq["clearAppSecret"] != true {
		t.Fatalf("qq clear patch = %#v", qq)
	}
	if _, ok := qq["appId"]; ok {
		t.Fatalf("clear must win over typed app id: %#v", qq)
	}
	if _, ok := qq["appSecret"]; ok {
		t.Fatalf("clear must win over typed app secret: %#v", qq)
	}

	if _, err := BuildQQRequest(nil); err == nil {
		t.Fatal("nil qq panel must be rejected")
	}
	if _, err := BuildQQRequest(&State{QQWorkDir: "   "}); err == nil || !strings.Contains(err.Error(), "工作目录") {
		t.Fatalf("empty qq workDir error = %v", err)
	}
}

// Saving only QQ must hydrate the QQ card, clear its relevant write-only
// fields, and leave every other card's typed/unsaved state untouched.
func TestApplyViewSectionQQPreservesOtherCards(t *testing.T) {
	panel := NewPanel()
	panel.QQAppID = "typed-qq-id"
	panel.QQAppSecret = "typed-qq-secret"
	panel.QQClearAppID = true
	panel.QQClearSecret = true
	panel.FeishuAppID = "typed-feishu-id"
	panel.FeishuWorkDir = "/work/feishu-edit"
	panel.WechatCredential = "typed-wechat-cred"

	panel.ApplyViewSection(&ConfigView{
		Wechat: WechatView{Enabled: true, WorkDir: "/work/wechat-server"},
		Feishu: FeishuView{Enabled: true, WorkDir: "/work/feishu-server"},
		QQ: QQView{
			Enabled:             true,
			WorkDir:             "/work/qq-server",
			AppIDConfigured:     true,
			AppSecretConfigured: false,
		},
	}, "qq")

	if !panel.QQEnabled || panel.QQWorkDir != "/work/qq-server" ||
		panel.QQAppID != "" || panel.QQAppSecret != "" ||
		panel.QQClearAppID || panel.QQClearSecret ||
		!panel.QQAppIDConfigured || panel.QQAppSecretConfigured {
		t.Fatalf("saved qq card not hydrated: %+v", panel.State)
	}
	if panel.FeishuAppID != "typed-feishu-id" || panel.FeishuWorkDir != "/work/feishu-edit" ||
		panel.WechatCredential != "typed-wechat-cred" || panel.WechatWorkDir != "" {
		t.Fatalf("unsaved/other cards were overwritten: %+v", panel.State)
	}
}

// A full load hydrates QQ and clears all of its write-only inputs as well.
func TestApplyViewHydratesQQ(t *testing.T) {
	panel := NewPanel()
	panel.QQAppID = "typed-id"
	panel.QQAppSecret = "typed-secret"
	panel.QQClearAppID = true
	panel.QQClearSecret = true
	panel.ApplyView(&ConfigView{
		QQ: QQView{Enabled: true, WorkDir: "/qq", AppIDConfigured: true, AppSecretConfigured: true},
	})
	if !panel.Loaded || !panel.QQEnabled || panel.QQWorkDir != "/qq" ||
		!panel.QQAppIDConfigured || !panel.QQAppSecretConfigured ||
		panel.QQAppID != "" || panel.QQAppSecret != "" || panel.QQClearAppID || panel.QQClearSecret {
		t.Fatalf("full qq hydration = %+v", panel.State)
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
