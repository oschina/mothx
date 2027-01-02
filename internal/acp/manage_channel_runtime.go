package acp

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/oschina/mothx/internal/serve"
)

func (s *server) managedChannelService() (*serve.ChannelService, error) {
	s.channelServiceMu.Lock()
	defer s.channelServiceMu.Unlock()
	if s.channelService == nil {
		settings, err := s.manageSettings()
		if err != nil {
			return nil, err
		}
		s.cronMu.Lock()
		scheduler := s.cronScheduler
		s.cronMu.Unlock()
		s.channelService = serve.NewChannelService(settings, s.version, scheduler)
	}
	return s.channelService, nil
}
func (s *server) closeManagedChannels() {
	s.channelServiceMu.Lock()
	defer s.channelServiceMu.Unlock()
	if s.channelService != nil {
		s.channelService.Close()
		s.channelService = nil
	}
}
func (s *server) handleManageChannelRuntime(req rpcRequest) {
	service, err := s.managedChannelService()
	if err != nil {
		s.writeResponse(req.ID, nil, acpStructuredRPCError(-32000, "channel_runtime_unavailable", err.Error(), nil))
		return
	}
	var result any
	switch strings.TrimPrefix(req.Method, "mothx/manage/channels/") {
	case "status":
		result, err = service.Status()
	case "start":
		result, err = service.Start()
	case "stop":
		result, err = service.Stop()
	case "apply":
		result, err = service.Apply()
	case "login":
		var in struct {
			Platform string `json:"platform"`
			Action   string `json:"action"`
		}
		if json.Unmarshal(req.Params, &in) != nil || (in.Platform != "qq" && in.Platform != "wechat") || (in.Action != "start" && in.Action != "status" && in.Action != "cancel") {
			s.writeResponse(req.ID, nil, acpStructuredRPCError(-32602, "invalid_params", "platform (qq or wechat) and action (start, status or cancel) are required", nil))
			return
		}
		result, err = service.Login(context.Background(), in.Platform, in.Action)
	}
	if err != nil {
		s.writeResponse(req.ID, nil, acpStructuredRPCError(-32000, "channel_runtime_failed", err.Error(), nil))
		return
	}
	s.writeResponse(req.ID, result, nil)
}
