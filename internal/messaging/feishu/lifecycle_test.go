package feishu

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"
)

type blockedHandshake struct {
	called chan struct{}
	once   sync.Once
}

func (stub *blockedHandshake) RoundTrip(req *http.Request) (*http.Response, error) {
	stub.once.Do(func() { close(stub.called) })
	<-req.Context().Done()
	return nil, req.Context().Err()
}
func TestReadyWaitsForWebsocketHandshake(t *testing.T) {
	saved := http.DefaultTransport
	stub := &blockedHandshake{called: make(chan struct{})}
	http.DefaultTransport = stub
	defer func() { http.DefaultTransport = saved }()
	bot := NewBot(BotOptions{AppID: "test-app", AppSecret: t.Name()})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- bot.Start(ctx, nil) }()
	defer func() { cancel(); <-done }()
	select {
	case <-stub.called:
	case <-time.After(2 * time.Second):
		t.Fatal("no simulated handshake")
	}
	select {
	case err := <-bot.Ready():
		if err == nil {
			t.Errorf("ready signalled with handshake still blocked, connected=%v", bot.IsConnected())
		}
	default:
	}
}
