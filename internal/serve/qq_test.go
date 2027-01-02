package serve

import (
	"bytes"
	"encoding/json"
	"github.com/oschina/mothx/internal/cron"
	"image"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/session"
)

func TestQQConfigRoundTripAndMask(t *testing.T) {
	for _, input := range []string{
		`{"channels":{"qq":{"enabled":true,"appId":"test-id","appSecret":"synthetic-secret","workDir":"/qq"}}}`,
		`{"channels":{"qq":{"enabled":true,"app_id":"test-id","app_secret":"synthetic-secret","work_dir":"/qq"}}}`,
	} {
		cfg := DefaultConfig()
		if err := DecodeConfigBytesInto(cfg, []byte(input)); err != nil {
			t.Fatal(err)
		}
		normalize(cfg)
		if !cfg.Features.QQ || cfg.Channels.QQ.AppID != "test-id" || cfg.Channels.QQ.AppSecret != "synthetic-secret" || buildConfigFromServeConfig(cfg).GetPlatformWorkDir("qq") != "/qq" {
			t.Fatal("QQ configuration lost")
		}
		data, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		roundtrip, err := DecodeConfigBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		if roundtrip.Channels.QQ != cfg.Channels.QQ {
			t.Fatal("QQ configuration roundtrip differs")
		}
		masked := MaskServeConfigForAPI(cfg)
		data, _ = json.Marshal(masked)
		if strings.Contains(string(data), "synthetic-secret") {
			t.Fatal("API exposed QQ secret")
		}
		if err := RestoreMaskedServeConfigSecrets(cfg, masked); err != nil {
			t.Fatal(err)
		}
		if masked.Channels.QQ.AppSecret != cfg.Channels.QQ.AppSecret {
			t.Fatal("mask echo overwrote QQ secret")
		}
	}
}

func TestQQBindingUniquenessAndRotation(t *testing.T) {
	dir, work := t.TempDir(), t.TempDir()
	t.Cleanup(func() { _ = session.CloseDatabases() })
	first, err := session.CreateBound(work, dir, "qq", "group:one")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := session.CreateBound(work, dir, "qq", "group:one"); err == nil {
		t.Fatal("duplicate QQ binding accepted")
	}
	bindings, err := session.ListBindings(dir)
	if err != nil || len(bindings) != 1 || bindings[0].ChannelType != "qq" {
		t.Fatalf("bindings %#v %v", bindings, err)
	}
	rotated, err := session.RotateBoundSession(dir, "qq", "group:one", first.GetHeader().ID)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := session.FindBindingBySessionID(dir, rotated.GetHeader().ID)
	if err != nil || binding == nil || binding.ChannelID != "group:one" {
		t.Fatalf("rotated binding %#v %v", binding, err)
	}
}

func TestChannelServiceStatusDoesNotStartRuntime(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	settings := config.DefaultSettings()
	settings.SessionDir = t.TempDir()
	service := NewChannelService(settings, "test")
	status, err := service.Status()
	if err != nil || status.Running || len(status.Channels) != 3 || service.runtime != nil {
		t.Fatalf("status %#v %v", status, err)
	}
	view, err := service.Login(t.Context(), "qq", "status")
	if err != nil || view.State != "idle" || service.runtime != nil {
		t.Fatalf("login status %#v %v", view, err)
	}
	service.Close()
	service.Close()
}

func TestChannelLoginProjectsQRCodeAndCancels(t *testing.T) {
	sess, _ := newWechatLoginSession()
	sess.update("pending", func() { sess.qrURL = "https://q.qq.com/qqbot/openclaw/connect.html?task_id=test" })
	rt := &channelRuntime{cfg: DefaultConfig(), platforms: NewPlatformSupervisor(), qqLogin: sess}
	view, err := rt.channelLogin(t.Context(), "", "qq", "status")
	if err != nil || view.State != "pending" || !strings.HasPrefix(view.QRDataURL, "data:image/png;base64,") {
		t.Fatalf("QR projection failed %v", err)
	}
	view, err = rt.channelLogin(t.Context(), "", "qq", "cancel")
	if err != nil || view.State != "cancelled" || view.QRDataURL != "" {
		t.Fatalf("cancel projection %#v %v", view, err)
	}
}

func TestChannelServiceReusesHostCronAndFreshSettings(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	settings := config.DefaultSettings()
	settings.SessionDir = t.TempDir()
	service := NewChannelService(settings, "test")
	if _, err := service.Status(); err != nil {
		t.Fatal(err)
	}
	settings.DefaultProvider = "channel-test"
	settings.DefaultModel = "model"
	settings.Providers = map[string]*config.ProviderConfig{"channel-test": {
		APIKey: "synthetic-test-key", API: "openai-chat", BaseURL: "http://127.0.0.1:1/v1",
		Models: []config.ModelConfig{{ID: "model", ContextWindow: 32768, MaxTokens: 1024}},
	}}
	if err := service.RefreshSettings(settings); err != nil {
		t.Fatal(err)
	}
	store := cron.NewSQLiteCronStore(settings.SessionDir)
	shared := cron.NewSchedulerWithSessionDirAndHandler(store, nil, time.Hour, settings.SessionDir, nil)
	shared.Start()
	defer shared.Stop()
	service.scheduler = shared
	cfg := DefaultConfig()
	cfg.API.DefaultWorkDir = t.TempDir()
	if err := SaveConfig(ConfigPath(), cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Start(); err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	if service.runtime.cronScheduler != shared || !service.runtime.externalCron {
		t.Fatal("channel host created another scheduler")
	}
	if _, err := service.Apply(); err != nil {
		t.Fatal(err)
	}
	if service.runtime.cronScheduler != shared {
		t.Fatal("config apply replaced host scheduler")
	}
	if _, err := service.Stop(); err != nil {
		t.Fatal(err)
	}
	if !shared.IsRunning() {
		t.Fatal("channel stop shut down host scheduler")
	}
}

func TestChannelQRCodeNormalizesJPEGToPNG(t *testing.T) {
	var input bytes.Buffer
	if err := jpeg.Encode(&input, image.NewRGBA(image.Rect(0, 0, 64, 64)), nil); err != nil {
		t.Fatal(err)
	}
	data, err := channelQRPNG(input.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(data)); err != nil {
		t.Fatal("Native QR payload is not a PNG")
	}
	if _, err := channelQRPNG([]byte("invalid")); err == nil {
		t.Fatal("invalid image accepted")
	}
}
