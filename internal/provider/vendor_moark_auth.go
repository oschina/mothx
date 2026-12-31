package provider

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/oschina/mothx/internal/provider/auth"
)

type LoginSpace struct {
	ID                  int64
	Login, Name, Status string
	Organization        bool
}

type LoginKey struct {
	ID        int64
	Name      string
	ExpiresAt int64 `json:"expired_at"`
}

// Login retains the server-provided choices. Adapters select by index, never
// by supplying a management URL or a namespace from editable settings.
type Login struct {
	session  *auth.Session
	spaces   []LoginSpace
	selected int
	keys     []LoginKey
}

func validLogin(login string) bool {
	return login != "" && login != "." && login != ".." && !strings.ContainsAny(login, "/\\%?#") && strings.IndexFunc(login, func(r rune) bool { return !unicode.IsPrint(r) || unicode.IsSpace(r) }) < 0
}

func label(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, value)
}

func NewLogin(ctx context.Context, session *auth.Session) (*Login, error) {
	var account LoginSpace
	if err := session.JSON(ctx, "GET", "/userinfo", nil, &account, "user_info"); err != nil {
		return nil, err
	}
	if account.ID <= 0 || !validLogin(account.Login) {
		return nil, errors.New("invalid Moark account")
	}
	account.Organization = false
	account.Name = label(account.Name)
	return &Login{session: session, spaces: []LoginSpace{account}, selected: -1}, nil
}

// Spaces returns the personal account alongside an error if organizations
// cannot be loaded. The caller must explicitly offer that choice to the user.
func (l *Login) Spaces(ctx context.Context) ([]LoginSpace, error) {
	personal := l.spaces[:1:1]
	l.spaces = personal
	l.selected = -1
	l.keys = nil
	spaces := personal
	seen := map[int64]bool{}
	count := 0
	for page := 1; page <= 100; page++ {
		var result struct {
			Total int
			Items []LoginSpace
		}
		path := fmt.Sprintf("/organizations?page=%d&size=100", page)
		if err := l.session.JSON(ctx, "GET", path, nil, &result, "organizations"); err != nil {
			return slices.Clone(personal), err
		}
		if result.Items == nil || result.Total < 0 {
			break
		}
		for _, org := range result.Items {
			if org.ID <= 0 || !validLogin(org.Login) || seen[org.ID] {
				continue
			}
			seen[org.ID] = true
			org.Organization = true
			org.Name = label(org.Name)
			spaces = append(spaces, org)
		}
		count += len(result.Items)
		if count >= result.Total {
			l.spaces = spaces
			return slices.Clone(spaces), nil
		}
		if len(result.Items) == 0 {
			break
		}
	}
	return slices.Clone(personal), errors.New("incomplete organization list")
}

func (l *Login) tokenRequest(ctx context.Context, method, suffix string, body []byte, out any, scope string) error {
	space := l.spaces[l.selected]
	scopes := []string{scope}
	if space.Organization {
		scopes = append(scopes, "organizations")
	}
	return l.session.JSON(ctx, method, "/"+url.PathEscape(space.Login)+"/tokens"+suffix, bytes.NewReader(body), out, scopes...)
}

func (l *Login) Keys(ctx context.Context, index int) ([]LoginKey, error) {
	l.selected = -1
	l.keys = nil
	if index < 0 || index >= len(l.spaces) || (index > 0 && l.spaces[index].Status != "enable") {
		return nil, errors.New("space unavailable")
	}
	l.selected = index
	var keys []LoginKey
	if err := l.tokenRequest(ctx, "GET", "", nil, &keys, "api_key:read"); err != nil {
		l.selected = -1
		return nil, err
	}
	for _, key := range keys {
		if key.ID > 0 && (key.ExpiresAt == 0 || key.ExpiresAt > time.Now().UnixMilli()) {
			key.Name = label(key.Name)
			l.keys = append(l.keys, key)
		}
	}
	return slices.Clone(l.keys), nil
}

func NewKeyName() string { return "MothX-" + rand.Text()[:12] }

// Connect obtains an existing key by ID or creates a named 90-day key after
// review. Store the result privately before returning only its reference.
func (l *Login) Connect(ctx context.Context, keyIndex int, createName string) (string, error) {
	if l.selected < 0 {
		return "", errors.New("select a space first")
	}
	space := l.spaces[l.selected]
	var result struct {
		LoginKey
		APIKey string `json:"api_key"`
	}
	var err error
	if createName != "" {
		if keyIndex != -1 || !strings.HasPrefix(createName, "MothX-") || len(createName) > 32 {
			return "", errors.New("invalid creation request")
		}
		// Match Moark's timezone-less example in China Standard Time.
		expiry := time.Now().In(time.FixedZone("UTC+8", 8*60*60)).AddDate(0, 0, 90).Truncate(time.Second)
		body, _ := json.Marshal(map[string]any{
			"name":                 createName,
			"expired_at":           expiry.Format(time.DateTime),
			"resources_grant_type": "all",
			"resources":            []int64{},
		})
		err = l.tokenRequest(ctx, "POST", "", body, &result, "api_key:create")
		if result.ExpiresAt == 0 {
			result.ExpiresAt = expiry.UnixMilli()
		}
	} else {
		if keyIndex < 0 || keyIndex >= len(l.keys) {
			return "", errors.New("select an available key")
		}
		id := l.keys[keyIndex].ID
		err = l.tokenRequest(ctx, "GET", "/"+strconv.FormatInt(id, 10), nil, &result, "api_key:read")
		if err == nil && result.ID != id {
			return "", errors.New("unexpected key ID")
		}
	}
	if err != nil {
		return "", err
	}
	if result.ID <= 0 {
		return "", errors.New("missing key ID")
	}
	reg, _ := ProviderOAuth("moark")
	binding := auth.Binding{Provider: "moark", ClientID: reg.ClientID, AccountID: l.spaces[0].ID, Account: l.spaces[0].Login, SpaceID: space.ID, Namespace: space.Login, Organization: space.Organization, KeyID: result.ID, ExpiresAt: result.ExpiresAt}
	return binding.Store(result.APIKey)
}
