package serve

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/cron"
	"github.com/oschina/mothx/internal/messaging/qq"
	"github.com/skip2/go-qrcode"
)

// ChannelService exposes the existing channel runtime to stdio hosts. It owns
// no Agent, queue or persistence path beyond channelRuntime's shared services.
type ChannelService struct {
	mu        sync.Mutex
	runtime   *channelRuntime
	settings  *config.Settings
	version   string
	scheduler *cron.Scheduler
}

type ChannelRuntimeStatus struct {
	Running  bool            `json:"running"`
	Channels []channelStatus `json:"channels"`
}

type ChannelLoginView struct {
	Platform  string `json:"platform"`
	State     string `json:"state"`
	QRDataURL string `json:"qrDataUrl,omitempty"`
	Message   string `json:"message,omitempty"`
}

func NewChannelService(settings *config.Settings, version string, sharedCron ...*cron.Scheduler) *ChannelService {
	service := &ChannelService{settings: settings, version: version}
	if len(sharedCron) > 0 {
		service.scheduler = sharedCron[0]
	}
	return service
}

// RefreshSettings applies the shared settings update to subsequent channel turns.
func (s *ChannelService) RefreshSettings(settings *config.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = settings
	if s.runtime != nil && s.runtime.dispatcher != nil {
		s.runtime.settingsMu.Lock()
		defer s.runtime.settingsMu.Unlock()
		return s.runtime.dispatcher.ApplySettings(settings)
	}
	return nil
}

func (s *ChannelService) Status() (ChannelRuntimeStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked()
}
func (s *ChannelService) statusLocked() (ChannelRuntimeStatus, error) {
	if s.runtime != nil {
		return ChannelRuntimeStatus{Running: true, Channels: s.runtime.channelStatuses()}, nil
	}
	cfg, err := LoadConfigFrom(ConfigPath())
	if err != nil {
		return ChannelRuntimeStatus{}, err
	}
	rt := &channelRuntime{cfg: cfg, platforms: NewPlatformSupervisor()}
	return ChannelRuntimeStatus{Channels: rt.channelStatuses()}, nil
}

func (s *ChannelService) Start() (ChannelRuntimeStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runtime == nil {
		state, err := loadServeConfigState(RunOptions{ConfigPath: ConfigPath()})
		if err != nil {
			return ChannelRuntimeStatus{}, err
		}
		rt, err := startChannels(state.Snapshot(), s.settings, s.version, s.scheduler)
		if err != nil {
			return ChannelRuntimeStatus{}, err
		}
		rt.setConfigState(state)
		s.runtime = rt
		rt.startPlatforms()
	}
	return s.statusLocked()
}

func (s *ChannelService) Apply() (ChannelRuntimeStatus, error) {
	if _, err := s.Start(); err != nil {
		return ChannelRuntimeStatus{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rt := s.runtime
	if rt == nil {
		return s.statusLocked()
	}
	rt.settingsMu.Lock()
	defer rt.settingsMu.Unlock()
	state, err := loadServeConfigState(RunOptions{ConfigPath: ConfigPath()})
	if err != nil {
		return ChannelRuntimeStatus{}, err
	}
	if err := rt.applyConfigUpdate(state.Snapshot()); err != nil {
		return ChannelRuntimeStatus{}, err
	}
	rt.setConfigState(state)
	return s.statusLocked()
}
func (s *ChannelService) Stop() (ChannelRuntimeStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runtime != nil {
		s.runtime.stop()
		s.runtime = nil
	}
	return s.statusLocked()
}
func (s *ChannelService) Close() { _, _ = s.Stop() }

func (s *ChannelService) Login(ctx context.Context, platform, action string) (ChannelLoginView, error) {
	if platform != "wechat" && platform != "qq" {
		return ChannelLoginView{}, fmt.Errorf("QR login supports wechat and qq")
	}
	if action != "start" && action != "status" && action != "cancel" {
		return ChannelLoginView{}, fmt.Errorf("login action must be start, status or cancel")
	}
	if action == "start" {
		if _, err := s.Start(); err != nil {
			return ChannelLoginView{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runtime == nil {
		return ChannelLoginView{Platform: platform, State: "idle"}, nil
	}
	return s.runtime.channelLogin(ctx, ConfigPath(), platform, action)
}

func (rt *channelRuntime) channelLogin(ctx context.Context, configPath, platform, action string) (ChannelLoginView, error) {
	rt.loginMu.Lock()
	defer rt.loginMu.Unlock()
	if rt.stopped {
		return ChannelLoginView{}, fmt.Errorf("channel runtime is stopped")
	}
	var current *channelLoginSession
	rt.mu.RLock()
	if platform == "wechat" {
		current = rt.wechatLogin
	} else {
		current = rt.qqLogin
	}
	rt.mu.RUnlock()
	if action == "start" {
		if current != nil {
			current.cancelLogin()
			if current.done != nil {
				<-current.done
			}
		}
		var loginCtx context.Context
		current, loginCtx = newWechatLoginSession()
		current.done = make(chan struct{})
		rt.mu.Lock()
		if platform == "wechat" {
			rt.wechatLogin = current
		} else {
			rt.qqLogin = current
		}
		rt.mu.Unlock()
		rt.loginWG.Add(1)
		go func(sess *channelLoginSession) {
			defer rt.loginWG.Done()
			defer close(sess.done)
			if platform == "wechat" {
				rt.runWechatLogin(loginCtx, sess, configPath, rt.wechatCredPath())
			} else {
				rt.runQQLogin(loginCtx, sess, configPath)
			}
		}(current)
		timer := time.NewTimer(15 * time.Second)
		select {
		case <-ctx.Done():
		case <-current.ready:
		case <-timer.C:
		}
		timer.Stop()
	}
	if action == "cancel" && current != nil {
		current.cancelLogin()
		if current.done != nil {
			<-current.done
		}
	}
	view := ChannelLoginView{Platform: platform, State: "idle"}
	if current == nil {
		return view, nil
	}
	current.mu.Lock()
	view.State, view.Message = current.state, current.err
	source := current.qrURL
	view.QRDataURL = current.qrDataURL
	current.mu.Unlock()
	switch view.State {
	case "starting":
		view.State = "pending"
	case "confirmed":
		view.State = "connected"
	}
	if view.State != "pending" && view.State != "scanned" {
		view.QRDataURL = ""
		return view, nil
	}
	if view.QRDataURL == "" && source != "" {
		var data []byte
		var mediaType string
		var err error
		if platform == "qq" {
			data, err = qrcode.Encode(source, qrcode.Medium, 256)
			mediaType = "image/png"
		} else {
			if strings.HasPrefix(source, "data:image/") {
				header, encoded, ok := strings.Cut(source, ",")
				if !ok || !strings.HasSuffix(header, ";base64") {
					return view, fmt.Errorf("invalid channel QR image")
				}
				data, err = base64.StdEncoding.DecodeString(encoded)
			} else {
				data, _, err = fetchWechatQRImage(ctx, source)
			}
			if err == nil {
				data, err = channelQRPNG(data)
			}
			mediaType = "image/png"
		}
		if err != nil {
			return view, fmt.Errorf("load channel QR image failed")
		}
		if len(data) > 0 {
			view.QRDataURL = "data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString(data)
		}
		current.mu.Lock()
		if current.qrURL == source {
			current.qrDataURL = view.QRDataURL
		}
		current.mu.Unlock()
	}
	return view, nil
}

func (rt *channelRuntime) runQQLogin(ctx context.Context, sess *channelLoginSession, path string) {
	creds, err := qq.Login(ctx, qq.LoginOptions{
		OnQRCode: func(url string) {
			sess.update("pending", func() {
				sess.qrURL = url
				sess.qrDataURL = ""
				sess.err = ""
			})
		},
		OnExpired: func() { sess.update("expired", nil) },
	})
	if ctx.Err() != nil {
		sess.update("cancelled", nil)
		return
	}
	if err != nil {
		sess.update("error", func() { sess.err = err.Error() })
		return
	}
	rt.settingsMu.Lock()
	defer rt.settingsMu.Unlock()
	if ctx.Err() != nil {
		sess.update("cancelled", nil)
		return
	}
	state := rt.configStateSnapshot(path, ConfigLayerGlobal)
	body, _ := json.Marshal(map[string]any{"enabled": true, "appId": creds.AppID, "appSecret": creds.AppSecret})
	_, err = state.UpdateChannel("qq", body, rt.applyConfigUpdate)
	if err != nil {
		sess.update("error", func() { sess.err = "QQ credentials could not be applied" })
		return
	}
	sess.update("confirmed", func() {
		sess.err = ""
		sess.qrURL = ""
		sess.qrDataURL = ""
	})
}

func (rt *channelRuntime) handleQQLogin(configPath string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		action := ""
		switch r.Method {
		case http.MethodGet:
			action = "status"
		case http.MethodPost:
			action = "start"
		case http.MethodDelete:
			action = "cancel"
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		view, err := rt.channelLogin(r.Context(), configPath, "qq", action)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, view)
	}
}

func channelQRPNG(data []byte) ([]byte, error) {
	if len(data) > 4<<20 {
		return nil, fmt.Errorf("channel QR image exceeds size limit")
	}
	dimensions, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || dimensions.Width <= 0 || dimensions.Height <= 0 || int64(dimensions.Width)*int64(dimensions.Height) > 4<<20 {
		return nil, fmt.Errorf("invalid channel QR dimensions")
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("invalid channel QR image")
	}
	var output bytes.Buffer
	if err := png.Encode(&output, decoded); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
