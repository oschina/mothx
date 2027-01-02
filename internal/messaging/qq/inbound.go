package qq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/messaging"
)

var mentionPrefix = regexp.MustCompile(`^\s*<@!?[0-9]+>\s*`)

func (b *Bot) inbound(event gatewayEvent) (messaging.InboundMessage, error) {
	var data struct {
		ID        string    `json:"id"`
		Content   string    `json:"content"`
		Timestamp time.Time `json:"timestamp"`
		Group     string    `json:"group_openid"`
		Author    struct {
			User   string `json:"user_openid"`
			Member string `json:"member_openid"`
			Name   string `json:"username"`
			Bot    bool   `json:"bot"`
		} `json:"author"`
		Attachments []struct {
			URL  string `json:"url"`
			Name string `json:"filename"`
			Type string `json:"content_type"`
			Size int64  `json:"size"`
		} `json:"attachments"`
	}
	if json.Unmarshal(event.Data, &data) != nil || data.ID == "" || data.Author.Bot {
		return messaging.InboundMessage{}, errors.New("invalid QQ message")
	}
	user, target := data.Author.User, "c2c:"+data.Author.User
	if event.Type == "GROUP_AT_MESSAGE_CREATE" {
		user, target = data.Author.Member, "group:"+data.Group
		if data.Group == "" {
			return messaging.InboundMessage{}, errors.New("QQ group is missing")
		}
	}
	if user == "" {
		return messaging.InboundMessage{}, errors.New("QQ sender is missing")
	}
	reply, _ := json.Marshal(map[string]string{"messageId": data.ID})
	msg := messaging.InboundMessage{Platform: "qq", ChatID: target, UserID: user, UserName: data.Author.Name, MessageID: data.ID, Text: strings.TrimSpace(mentionPrefix.ReplaceAllString(data.Content, "")), Timestamp: data.Timestamp, ReplyContext: string(reply)}
	for i, attachment := range data.Attachments {
		source := attachment.URL
		if strings.HasPrefix(source, "//") {
			source = "https:" + source
		}
		if !validMediaURL(source) {
			return messaging.InboundMessage{}, errors.New("QQ attachment has an unsupported download host")
		}
		kind := messaging.AttachmentFile
		switch {
		case strings.HasPrefix(attachment.Type, "image/"):
			kind = messaging.AttachmentImage
		case strings.HasPrefix(attachment.Type, "audio/"):
			kind = messaging.AttachmentAudio
		case strings.HasPrefix(attachment.Type, "video/"):
			kind = messaging.AttachmentVideo
		}
		filename := path.Base(attachment.Name)
		if filename == "." || filename == "/" || filename == "" {
			filename = fmt.Sprintf("attachment-%d", i+1)
		}
		msg.Attachments = append(msg.Attachments, messaging.PlatformAttachment{
			Reference: fmt.Sprintf("qq:%s:%d", data.ID, i), MessageID: data.ID, Kind: kind, Filename: filename, MediaType: attachment.Type, SizeHint: attachment.Size,
			Open: func(ctx context.Context) (messaging.AttachmentStream, error) {
				return b.openAttachment(ctx, source, filename, attachment.Type)
			},
		})
	}
	return msg, nil
}

func validMediaURL(source string) bool {
	u, err := url.Parse(source)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, domain := range []string{"qq.com", "qpic.cn", "gtimg.cn", "gtimg.com"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

func (b *Bot) openAttachment(ctx context.Context, source, filename, mediaType string) (messaging.AttachmentStream, error) {
	if !validMediaURL(source) {
		return messaging.AttachmentStream{}, errors.New("invalid QQ attachment URL")
	}
	client := *b.client.http
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !validMediaURL(req.URL.String()) {
			return errors.New("invalid QQ attachment redirect")
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return messaging.AttachmentStream{}, errors.New("invalid QQ attachment request")
	}
	resp, err := client.Do(req)
	if err != nil {
		return messaging.AttachmentStream{}, errors.New("QQ attachment download failed")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return messaging.AttachmentStream{}, errors.New("QQ attachment download rejected")
	}
	return messaging.AttachmentStream{Reader: resp.Body, Filename: filename, MediaType: mediaType, ContentSize: resp.ContentLength}, nil
}
