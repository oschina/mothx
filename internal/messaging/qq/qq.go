package qq

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/oschina/mothx/internal/messaging"
)

type BotOptions struct{ AppID, AppSecret string }

type Bot struct {
	client    *Client
	mu        sync.Mutex
	cancel    context.CancelFunc
	done      chan struct{}
	stopped   bool
	callback  func(bool)
	connected atomic.Bool
	ready     chan error
	readyOnce sync.Once
	seq       atomic.Int64
	sessionID string
	cursor    *gatewayCursor
}

func NewBot(opts BotOptions) *Bot {
	return &Bot{client: newClient(opts.AppID, opts.AppSecret), ready: make(chan error, 1), cursor: &gatewayCursor{}}
}
func (b *Bot) Name() string        { return "qq" }
func (b *Bot) IsConnected() bool   { return b.connected.Load() }
func (b *Bot) Ready() <-chan error { return b.ready }
func (b *Bot) SetStatusCallback(fn func(bool)) {
	b.mu.Lock()
	b.callback = fn
	b.mu.Unlock()
}
func (b *Bot) setConnected(connected bool) {
	if b.connected.Swap(connected) == connected {
		return
	}
	b.mu.Lock()
	fn := b.callback
	b.mu.Unlock()
	if fn != nil {
		fn(connected)
	}
	if connected {
		b.readyOnce.Do(func() { b.ready <- nil })
	}
}
func (b *Bot) Stop() error {
	b.mu.Lock()
	b.stopped = true
	cancel, done := b.cancel, b.done
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	return nil
}

func (b *Bot) Start(ctx context.Context, handler messaging.MessageHandler) error {
	b.mu.Lock()
	if b.stopped || b.done != nil {
		b.mu.Unlock()
		return errors.New("QQ bot already started or stopped")
	}
	ctx, b.cancel = context.WithCancel(ctx)
	b.done = make(chan struct{})
	b.mu.Unlock()
	var handlers sync.WaitGroup
	defer func() {
		b.setConnected(false)
		handlers.Wait()
		close(b.done)
	}()
	delay := time.Second
	for ctx.Err() == nil {
		err := b.connect(ctx, handler, &handlers)
		b.setConnected(false)
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			log.Printf("[qq] gateway disconnected: %v", err)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
		case <-timer.C:
		}
		delay = min(delay*2, 30*time.Second)
	}
	return nil
}

type gatewayEvent struct {
	Op   int             `json:"op"`
	Seq  *int64          `json:"s,omitempty"`
	Type string          `json:"t,omitempty"`
	Data json.RawMessage `json:"d"`
}

func (b *Bot) connect(ctx context.Context, handler messaging.MessageHandler, handlers *sync.WaitGroup) error {
	var gateway struct {
		URL string `json:"url"`
	}
	if err := b.client.call(ctx, "GET", "/gateway", nil, &gateway); err != nil {
		return err
	}
	u, err := url.Parse(gateway.URL)
	if err != nil || u.Host == "" || (u.Scheme != "wss" && u.Scheme != "ws") {
		return errors.New("invalid QQ gateway URL")
	}
	token, err := b.client.accessToken(ctx)
	if err != nil {
		return err
	}
	dialer := websocket.Dialer{HandshakeTimeout: 30 * time.Second, Proxy: nil}
	// Honor the host's proxy settings through the standard dialer.
	dialer.Proxy = websocket.DefaultDialer.Proxy
	conn, _, err := dialer.DialContext(ctx, gateway.URL, nil)
	if err != nil {
		return errors.New("QQ gateway connection failed")
	}
	defer conn.Close()
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	conn.SetReadLimit(4 << 20)
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	var hello gatewayEvent
	if err := conn.ReadJSON(&hello); err != nil {
		return errors.New("QQ gateway hello failed")
	}
	var params struct {
		Heartbeat int `json:"heartbeat_interval"`
	}
	if hello.Op != 10 || json.Unmarshal(hello.Data, &params) != nil || params.Heartbeat < 100 || params.Heartbeat > 300000 {
		return errors.New("invalid QQ heartbeat interval")
	}
	interval := time.Duration(params.Heartbeat) * time.Millisecond
	auth := map[string]any{"token": "QQBot " + token, "intents": 1 << 25, "shard": []int{0, 1}}
	op := 2
	if b.sessionID != "" {
		op = 6
		auth = map[string]any{"token": "QQBot " + token, "session_id": b.sessionID, "seq": b.cursor.checkpoint()}
	}
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := conn.WriteJSON(map[string]any{"op": op, "d": auth}); err != nil {
		return errors.New("QQ gateway authentication failed")
	}
	heartbeatCtx, cancel := context.WithCancel(ctx)
	heartbeatDone := make(chan struct{})
	var heartbeatPending atomic.Bool
	defer func() {
		cancel()
		<-heartbeatDone
	}()
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatCtx.Done():
				return
			case <-ticker.C:
				if heartbeatPending.Swap(true) {
					_ = conn.Close()
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if conn.WriteJSON(map[string]any{"op": 1, "d": b.seq.Load()}) != nil {
					_ = conn.Close()
					return
				}
			}
		}
	}()
	for {
		_ = conn.SetReadDeadline(time.Now().Add(interval*2 + 10*time.Second))
		var event gatewayEvent
		if err := conn.ReadJSON(&event); err != nil {
			if websocket.IsCloseError(err, 4004, 4006, 4007, 4009) {
				b.sessionID = ""
				b.client.mu.Lock()
				b.client.token = ""
				b.client.mu.Unlock()
			}
			return errors.New("QQ gateway stream interrupted")
		}
		if event.Seq != nil {
			b.seq.Store(*event.Seq)
		}
		switch event.Op {
		case 11:
			heartbeatPending.Store(false)
		case 7:
			return errors.New("QQ gateway requested reconnect")
		case 9:
			b.sessionID = ""
			return errors.New("QQ gateway session expired")
		case 0:
			switch event.Type {
			case "READY":
				var ready struct {
					SessionID string `json:"session_id"`
				}
				if json.Unmarshal(event.Data, &ready) != nil || ready.SessionID == "" {
					return errors.New("invalid QQ ready event")
				}
				b.sessionID = ready.SessionID
				b.cursor = &gatewayCursor{}
				if event.Seq != nil {
					ack, _ := b.cursor.begin(*event.Seq)
					if ack != nil {
						ack(true)
					}
				}
				b.setConnected(true)
			case "RESUMED":
				if event.Seq != nil {
					ack, _ := b.cursor.begin(*event.Seq)
					if ack != nil {
						ack(true)
					}
				}
				b.setConnected(true)
			case "C2C_MESSAGE_CREATE", "GROUP_AT_MESSAGE_CREATE":
				msg, err := b.inbound(event)
				if err != nil {
					log.Printf("[qq] invalid message event")
					continue
				}
				var finish func(bool)
				if event.Seq != nil {
					var process bool
					finish, process = b.cursor.begin(*event.Seq)
					if !process {
						continue
					}
					msg.Accepted = func() { finish(true) }
				}
				handlers.Add(1)
				go func() {
					defer handlers.Done()
					b.handle(ctx, handler, msg, finish)
				}()
			}
		}
	}
}

func (b *Bot) handle(ctx context.Context, handler messaging.MessageHandler, msg messaging.InboundMessage, finish func(bool)) {
	if handler == nil {
		if finish != nil {
			finish(false)
		}
		return
	}
	response, err := handler(ctx, msg)
	if finish != nil {
		finish(err == nil)
	}
	if err != nil {
		log.Printf("[qq] message handler failed: %v", err)
		return
	}
	if err := b.deliver(ctx, msg, response); err != nil {
		log.Printf("[qq] reply failed: %v", err)
	}
}
