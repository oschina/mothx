package qq

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/oschina/mothx/internal/messaging"
	"github.com/oschina/mothx/internal/session"
)

func testBot(t *testing.T, handler http.HandlerFunc) *Bot {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	bot := NewBot(BotOptions{AppID: "test-app", AppSecret: "test-secret"})
	bot.client.apiURL, bot.client.tokenURL = server.URL, server.URL
	bot.client.http = server.Client()
	return bot
}
func writeToken(w http.ResponseWriter) {
	fmt.Fprint(w, `{"access_token":"test-token","expires_in":"7200"}`)
}

func TestTokenRefreshAndSecretFreeErrors(t *testing.T) {
	var tokens, sends atomic.Int32
	bot := testBot(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			tokens.Add(1)
			writeToken(w)
		case "/v2/users/user/messages":
			if r.Header.Get("Authorization") != "QQBot test-token" {
				t.Error("missing authorization")
			}
			if sends.Add(1) == 1 {
				w.WriteHeader(401)
				fmt.Fprint(w, `{"code":11244,"message":"test-secret test-token"}`)
				return
			}
			fmt.Fprint(w, `{"id":"reply"}`)
		}
	})
	if err := bot.SendMessage(context.Background(), "c2c:user", "hello"); err != nil {
		t.Fatal(err)
	}
	if tokens.Load() != 2 || sends.Load() != 2 {
		t.Fatalf("token/send count %d/%d", tokens.Load(), sends.Load())
	}
	if err := bot.SendMessage(context.Background(), "unknown:user", "hello"); err == nil {
		t.Fatal("invalid target accepted")
	}
}

func TestDurableTextCheckpointsAndAmbiguousSend(t *testing.T) {
	var mu sync.Mutex
	var sequences []float64
	var messages []string
	fail := true
	bot := testBot(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app/getAppAccessToken" {
			writeToken(w)
			return
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("invalid body")
		}
		mu.Lock()
		defer mu.Unlock()
		if body["msg_id"] != "incoming" {
			t.Error("reply anchor missing")
		}
		sequences = append(sequences, body["msg_seq"].(float64))
		if len(sequences) == 2 && fail {
			w.WriteHeader(429)
			fmt.Fprint(w, `{"code":429}`)
			return
		}
		messages = append(messages, body["content"].(string))
		fmt.Fprint(w, `{"id":"reply"}`)
	})
	var checkpoint []byte
	req := messaging.DurableDeliveryRequest{Intent: session.DeliveryIntent{Platform: "qq", TargetID: "group:group", TransportContext: []byte(`{"replyMessageId":"incoming"}`)}, Operation: session.DeliveryOperation{ID: "caption", OperationKind: "send_text"}, Caption: strings.Repeat("字", 4200), Checkpoint: func(_ context.Context, data []byte) error { checkpoint = append([]byte(nil), data...); return nil }}
	result, err := bot.ExecuteDurableDelivery(context.Background(), req)
	if err != nil || result.Status != "retry_wait" {
		t.Fatalf("retry result %#v %v", result, err)
	}
	req.Operation.ProviderState = checkpoint
	mu.Lock()
	fail = false
	mu.Unlock()
	result, err = bot.ExecuteDurableDelivery(context.Background(), req)
	if err != nil || result.Status != "delivered" {
		t.Fatalf("delivery result %#v %v", result, err)
	}
	mu.Lock()
	if strings.Join(messages, "") != req.Caption || sequences[1] != sequences[2] {
		t.Error("checkpoint replay changed payload or sequence")
	}
	mu.Unlock()
	bot.client.http = &http.Client{Transport: failedTransport{}}
	result, err = bot.ExecuteDurableDelivery(context.Background(), req)
	if err != nil || result.Status != "uncertain" {
		t.Fatalf("ambiguous send must remain uncertain, got %#v %v", result, err)
	}
}

type failedTransport struct{}

func (failedTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("offline")
}

func TestMediaUploadAndDeliveryClaims(t *testing.T) {
	var uploads, sends atomic.Int32
	bot := testBot(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app/getAppAccessToken" {
			writeToken(w)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch r.URL.Path {
		case "/v2/users/user/files":
			uploads.Add(1)
			if body["file_data"] != base64.StdEncoding.EncodeToString([]byte("report")) || body["srv_send_msg"] != false {
				t.Error("upload bypassed artifact contract")
			}
			fmt.Fprint(w, `{"file_info":"opaque-asset"}`)
		case "/v2/users/user/messages":
			sends.Add(1)
			fmt.Fprint(w, `{"id":"media-reply"}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	var phases []string
	a := messaging.OutboundAttachment{TargetID: "c2c:user", Kind: messaging.AttachmentFile, Filename: "report.txt", ReplyContext: `{"messageId":"input"}`, SendOperationID: "send-media", Open: func(context.Context) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("report")), nil }, Prepare: func(context.Context) error { phases = append(phases, "claim-upload"); return nil }, CompleteUpload: func(_ context.Context, status, asset, _, _ string) {
		phases = append(phases, status)
		if asset != "opaque-asset" {
			t.Error("asset missing")
		}
	}, PrepareSend: func(context.Context) error { phases = append(phases, "claim-send"); return nil }, CompleteSend: func(_ context.Context, status, _, _, _ string) { phases = append(phases, status) }}
	if err := bot.deliverAttachment(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	if strings.Join(phases, ",") != "claim-upload,uploaded,claim-send,delivered" {
		t.Fatalf("phases %v", phases)
	}
	a.Prepare = func(context.Context) error { return errors.New("already owned") }
	if err := bot.deliverAttachment(context.Background(), a); err == nil {
		t.Fatal("claim failure ignored")
	}
	if uploads.Load() != 1 || sends.Load() != 1 {
		t.Fatal("failed claim still performed network I/O")
	}
}

func TestInboundIdentityAndOpaqueAttachments(t *testing.T) {
	bot := NewBot(BotOptions{})
	for _, typ := range []string{"C2C_MESSAGE_CREATE", "GROUP_AT_MESSAGE_CREATE"} {
		msg, err := bot.inbound(gatewayEvent{Type: typ, Data: []byte(`{"id":"event","content":"<@!123> hello","author":{"user_openid":"user","member_openid":"member"},"group_openid":"group","attachments":[{"url":"https://multimedia.nt.qq.com/file?token=private","filename":"image.png","content_type":"image/png"}]}`)})
		if err != nil {
			t.Fatal(err)
		}
		want := "c2c:user"
		if typ == "GROUP_AT_MESSAGE_CREATE" {
			want = "group:group"
		}
		if msg.Platform != "qq" || msg.ChatID != want || msg.Text != "hello" || len(msg.Attachments) != 1 {
			t.Fatalf("invalid inbound projection %#v", msg)
		}
		if strings.Contains(msg.Attachments[0].Reference, "private") || msg.Attachments[0].Open == nil {
			t.Fatal("download URL escaped into attachment reference")
		}
	}
	for _, source := range []string{"https://qq.com.evil.test/a", "http://qq.com/a", "https://user:password@qq.com/a", "https://127.0.0.1/a", "https://qq.com:8080/a"} {
		if validMediaURL(source) {
			t.Errorf("unsafe media URL accepted %s", source)
		}
	}
}

func TestGatewayReadyResumeAndStop(t *testing.T) {
	var connections atomic.Int32
	received := make(chan messaging.InboundMessage, 1)
	resumed := make(chan struct{}, 1)
	upgrader := websocket.Upgrader{}
	var address string
	bot := testBot(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			writeToken(w)
		case "/gateway":
			_ = json.NewEncoder(w).Encode(map[string]string{"url": "ws" + strings.TrimPrefix(address, "http") + "/socket"})
		case "/socket":
			c, err := upgrader.Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer c.Close()
			_ = c.WriteJSON(map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 1000}})
			var auth struct {
				Op   int            `json:"op"`
				Data map[string]any `json:"d"`
			}
			if c.ReadJSON(&auth) != nil {
				return
			}
			if connections.Add(1) == 1 {
				if auth.Op != 2 || auth.Data["intents"] != float64(1<<25) {
					t.Error("invalid identify")
				}
				_ = c.WriteJSON(map[string]any{"op": 0, "t": "READY", "s": 1, "d": map[string]any{"session_id": "gateway-session"}})
				_ = c.WriteJSON(map[string]any{"op": 0, "t": "C2C_MESSAGE_CREATE", "s": 2, "d": map[string]any{"id": "message", "content": "hello", "author": map[string]string{"user_openid": "user"}}})
				_ = c.WriteJSON(map[string]any{"op": 7})
			} else {
				if auth.Op != 6 || auth.Data["session_id"] != "gateway-session" {
					t.Error("resume identity lost")
				}
				_ = c.WriteJSON(map[string]any{"op": 0, "t": "RESUMED", "s": 3})
				resumed <- struct{}{}
			}
			for {
				var heartbeat map[string]any
				if c.ReadJSON(&heartbeat) != nil {
					return
				}
				_ = c.WriteJSON(map[string]any{"op": 11})
			}
		}
	})
	address = bot.client.apiURL
	done := make(chan error, 1)
	go func() {
		done <- bot.Start(context.Background(), func(_ context.Context, msg messaging.InboundMessage) (messaging.MessageResponse, error) {
			received <- msg
			return messaging.MessageResponse{}, nil
		})
	}()
	select {
	case err := <-bot.Ready():
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("gateway readiness missing")
	}
	select {
	case <-received:
	case <-time.After(5 * time.Second):
		t.Fatal("message missing")
	}
	select {
	case <-resumed:
	case <-time.After(5 * time.Second):
		t.Fatal("gateway did not resume")
	}
	if err := bot.Stop(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stop leaked gateway")
	}
	if bot.IsConnected() {
		t.Fatal("stopped bot appears connected")
	}
}

func TestQRLoginRefreshDecryptAndCancel(t *testing.T) {
	var key []byte
	var creates, polls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lite/create_bind_task":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			key, _ = base64.StdEncoding.DecodeString(body["key"])
			creates++
			fmt.Fprintf(w, `{"retcode":0,"data":{"task_id":"task-%d"}}`, creates)
		case "/lite/poll_bind_result":
			polls++
			if polls == 1 {
				fmt.Fprint(w, `{"retcode":0,"data":{"status":3}}`)
				return
			}
			block, _ := aes.NewCipher(key)
			gcm, _ := cipher.NewGCM(block)
			nonce := make([]byte, gcm.NonceSize())
			sealed := gcm.Seal(nonce, nonce, []byte("synthetic-secret"), nil)
			_ = json.NewEncoder(w).Encode(map[string]any{"retcode": 0, "data": map[string]any{"status": 2, "bot_appid": 12345, "bot_encrypt_secret": base64.StdEncoding.EncodeToString(sealed)}})
		}
	}))
	defer server.Close()
	client := newClient("", "")
	client.http = server.Client()
	var codes []string
	creds, err := login(context.Background(), client, server.URL, time.Millisecond, LoginOptions{OnQRCode: func(qr string) { codes = append(codes, qr) }})
	if err != nil || creds.AppID != "12345" || creds.AppSecret != "synthetic-secret" || len(codes) != 2 {
		t.Fatal("QR login failed to refresh and return credentials")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := login(ctx, client, server.URL, time.Millisecond, LoginOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel result %v", err)
	}
	if _, err := decodeSecret("bad", key); err == nil {
		t.Fatal("invalid envelope accepted")
	}
}

func TestGatewayCursorWaitsForDurableAdmission(t *testing.T) {
	cursor := &gatewayCursor{}
	first, ok := cursor.begin(10)
	if !ok {
		t.Fatal("first event rejected")
	}
	second, ok := cursor.begin(11)
	if !ok {
		t.Fatal("second event rejected")
	}
	second(true)
	if cursor.checkpoint() != 0 {
		t.Fatal("resume skipped unaccepted input")
	}
	if _, ok := cursor.begin(10); ok {
		t.Fatal("replay started an in-flight handler")
	}
	first(false)
	retry, ok := cursor.begin(10)
	if !ok {
		t.Fatal("failed admission could not replay")
	}
	retry(true)
	if cursor.checkpoint() != 11 {
		t.Fatal("accepted batch did not advance")
	}
	if _, ok := cursor.begin(11); ok {
		t.Fatal("accepted event replayed")
	}
}
