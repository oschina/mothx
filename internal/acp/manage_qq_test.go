package acp

import (
	"strings"
	"testing"
)

func TestACPStdioProcessQQChannelManagement(t *testing.T) {
	dir, work := t.TempDir(), t.TempDir()
	writeManageWireSettings(t, dir, "http://127.0.0.1:1/v1", nil)
	writeManageServeConfig(t, dir, `{"cron":{"enabled":false},"channels":{"qq":{"appId":"qq-test-id","appSecret":"qq-synthetic-secret","workDir":"`+work+`"}}}`)
	process := startManageProcess(t, dir, work)
	defer process.closeAndWait(t)
	send := func(id int, method string, params any) map[string]any {
		process.send(t, map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		return process.result(t, float64(id))
	}
	send(1, "initialize", map[string]any{"protocolVersion": 1})
	view := send(2, "mothx/manage/channels/get", map[string]any{})
	qq := view["qq"].(map[string]any)
	if qq["appIDConfigured"] != true || qq["appSecretConfigured"] != true {
		t.Fatal("QQ configured flags missing")
	}
	view = send(3, "mothx/manage/channels/status", map[string]any{})
	if view["running"] != false {
		t.Fatal("reading config started channels")
	}
	view = send(4, "mothx/manage/channels/start", map[string]any{})
	if view["running"] != true {
		t.Fatal("channels did not start")
	}
	send(5, "mothx/manage/channels/patch", map[string]any{"patch": map[string]any{"qq": map[string]any{"clearAppSecret": true}}})
	view = send(6, "mothx/manage/channels/apply", map[string]any{})
	if view["running"] != true {
		t.Fatal("apply stopped channels")
	}
	view = send(7, "mothx/manage/channels/login", map[string]any{"platform": "qq", "action": "status"})
	if view["state"] != "idle" {
		t.Fatal("status started a login")
	}
	view = send(8, "mothx/manage/channels/stop", map[string]any{})
	if view["running"] != false {
		t.Fatal("channels did not stop")
	}
	process.assertNoSecrets(t, "qq-test-id", "qq-synthetic-secret")
}

func TestManageQQPatchRejectsConflictingCredentials(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MOTHX_DIR", dir)
	writeManageServeConfig(t, dir, `{}`)
	output := &syncedBuffer{}
	srv := newManageFixtureServer(output, dir)
	for index, fields := range []map[string]any{
		{"appId": "new", "clearAppId": true},
		{"appSecret": "new", "clearAppSecret": true},
		{"appSecret": " "},
		{"enabled": "true"},
		{"token": "new"},
	} {
		message := callManageFixture(t, srv, output, index+1, "mothx/manage/channels/patch", map[string]any{"patch": map[string]any{"qq": fields}})
		code, _ := manageFixtureError(t, message)
		if !strings.Contains(code, "invalid") {
			t.Fatalf("conflict accepted %v", message)
		}
	}
}
