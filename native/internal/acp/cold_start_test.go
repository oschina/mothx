package acp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBundledACPColdStart(t *testing.T) {
	binary := os.Getenv("MOTHX_TEST_ACP_BINARY")
	if binary == "" {
		t.Skip("set MOTHX_TEST_ACP_BINARY to an existing host mothx executable")
	}
	if !filepath.IsAbs(binary) {
		t.Fatal("MOTHX_TEST_ACP_BINARY must be an absolute path")
	}
	home := filepath.Join(t.TempDir(), "首次 启动")
	work := filepath.Join(home, "测试 项目")
	if err := os.MkdirAll(work, 0700); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"HOME=" + home, "USERPROFILE=" + home, "APPDATA=" + home, "LOCALAPPDATA=" + home,
		"TMPDIR=" + home, "TMP=" + home, "TEMP=" + home, "MOTHX_DIR=" + filepath.Join(home, ".mothx"),
	}
	for _, key := range []string{"SystemRoot", "PATH"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	wantLevel := "high"
	for attempt := 0; attempt < 2; attempt++ {
		client := NewClient(nil, nil, nil)
		if err := client.Start(binary, work, env); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { client.Shutdown(2 * time.Second) })
		call := func(method string, params map[string]any) json.RawMessage {
			t.Helper()
			raw, err := client.CallContext(ctx, method, params)
			if err != nil {
				t.Fatalf("start %d, %s: %v", attempt+1, method, err)
			}
			return raw
		}
		var init InitializeResult
		raw := call("initialize", map[string]any{"protocolVersion": 1})
		if json.Unmarshal(raw, &init) != nil || init.ProtocolVersion != 1 {
			t.Fatal("expected ACP v1 handshake")
		}
		var settings struct {
			ThinkingLevel string `json:"thinkingLevel"`
		}
		if err := json.Unmarshal(call("mothx/manage/settings/get", map[string]any{}), &settings); err != nil {
			t.Fatal(err)
		}
		if attempt == 0 {
			var catalog struct {
				Providers []json.RawMessage `json:"providers"`
			}
			raw = call("mothx/manage/providers/list", map[string]any{})
			if json.Unmarshal(raw, &catalog) != nil || catalog.Providers == nil {
				t.Fatal("provider list unavailable before configuration")
			}
			if settings.ThinkingLevel == wantLevel {
				wantLevel = "low"
			}
			call("mothx/manage/settings/patch", map[string]any{"patch": map[string]string{"thinkingLevel": wantLevel}})
		} else if settings.ThinkingLevel != wantLevel {
			t.Fatal("settings did not survive ACP restart")
		}
		client.Close()
		select {
		case <-client.exited:
			if !client.cmd.ProcessState.Success() {
				t.Fatal("ACP child did not exit cleanly")
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
