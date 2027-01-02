package qq

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"time"
)

type Credentials struct{ AppID, AppSecret string }

type LoginOptions struct {
	OnQRCode  func(string)
	OnExpired func()
}

// Login implements the QQ Bot connector's create_bind_task/poll_bind_result
// protocol. The generated key and decrypted credentials stay on the host.
func Login(ctx context.Context, opts LoginOptions) (*Credentials, error) {
	return login(ctx, newClient("", ""), "https://q.qq.com", 2*time.Second, opts)
}
func login(ctx context.Context, client *Client, base string, interval time.Duration, opts LoginOptions) (*Credentials, error) {
	for ctx.Err() == nil {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		var created struct {
			Code int `json:"retcode"`
			Data struct {
				TaskID string `json:"task_id"`
			} `json:"data"`
		}
		if err := client.request(ctx, "POST", base+"/lite/create_bind_task", "", map[string]string{"key": base64.StdEncoding.EncodeToString(key)}, &created); err != nil {
			return nil, err
		}
		if created.Code != 0 || created.Data.TaskID == "" {
			return nil, errors.New("QQ login task creation failed")
		}
		if opts.OnQRCode != nil {
			opts.OnQRCode("https://q.qq.com/qqbot/openclaw/connect.html?task_id=" + url.QueryEscape(created.Data.TaskID) + "&source=&_wv=2")
		}
		for ctx.Err() == nil {
			var result struct {
				Code int `json:"retcode"`
				Data struct {
					Status int             `json:"status"`
					AppID  json.RawMessage `json:"bot_appid"`
					Secret string          `json:"bot_encrypt_secret"`
				} `json:"data"`
			}
			err := client.request(ctx, "POST", base+"/lite/poll_bind_result", "", map[string]string{"task_id": created.Data.TaskID}, &result)
			if err == nil && result.Code == 0 {
				switch result.Data.Status {
				case 2:
					secret, err := decodeSecret(result.Data.Secret, key)
					if err != nil {
						return nil, err
					}
					var id string
					if json.Unmarshal(result.Data.AppID, &id) != nil {
						id = string(result.Data.AppID)
					}
					if id == "" || id == "null" || secret == "" {
						return nil, errors.New("QQ login credentials are incomplete")
					}
					return &Credentials{AppID: id, AppSecret: secret}, nil
				case 3:
					if opts.OnExpired != nil {
						opts.OnExpired()
					}
					goto refresh
				}
			}
			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
	refresh:
	}
	return nil, ctx.Err()
}
func decodeSecret(encoded string, key []byte) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", errors.New("invalid QQ credential envelope")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize()+gcm.Overhead() {
		return "", errors.New("incomplete QQ credential envelope")
	}
	plain, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
	if err != nil {
		return "", errors.New("QQ credential authentication failed")
	}
	return string(plain), nil
}
