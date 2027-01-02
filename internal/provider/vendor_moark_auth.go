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
	session       *auth.Session
	spaces        []LoginSpace
	selected      int
	keys          []LoginKey
	lastPendingID string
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
	if err := session.JSON(ctx, "userinfo", "GET", "/userinfo", nil, &account, "user_info"); err != nil {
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
		if err := l.session.JSON(ctx, "organizations", "GET", path, nil, &result, "organizations"); err != nil {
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

func (l *Login) tokenRequest(ctx context.Context, space LoginSpace, step, method, suffix string, body []byte, out any, scope string) error {
	scopes := []string{scope}
	if space.Organization {
		scopes = append(scopes, "organizations")
	}
	return l.session.JSON(ctx, step, method, "/"+url.PathEscape(space.Login)+"/tokens"+suffix, bytes.NewReader(body), out, scopes...)
}

func (l *Login) Keys(ctx context.Context, index int) ([]LoginKey, error) {
	l.selected = -1
	l.keys = nil
	keys, err := l.fetchKeys(ctx, index)
	if err != nil {
		return nil, err
	}
	l.selected = index
	l.keys = keys
	return slices.Clone(keys), nil
}

func (l *Login) fetchKeys(ctx context.Context, index int) ([]LoginKey, error) {
	if index < 0 || index >= len(l.spaces) || (index > 0 && l.spaces[index].Status != "enable") {
		return nil, errors.New("space unavailable")
	}
	space := l.spaces[index]
	var keys []LoginKey
	if err := l.tokenRequest(ctx, space, "keys.list", "GET", "", nil, &keys, "api_key:read"); err != nil {
		return nil, err
	}
	available := make([]LoginKey, 0, len(keys))
	for _, key := range keys {
		if key.ID > 0 && (key.ExpiresAt == 0 || key.ExpiresAt > time.Now().UnixMilli()) {
			key.Name = label(key.Name)
			available = append(available, key)
		}
	}
	return available, nil
}

func NewKeyName() string { return "MothX-" + rand.Text()[:12] }

func (l *Login) pendingForSelected() ([]auth.PendingCreation, error) {
	if l.selected < 0 || l.selected >= len(l.spaces) {
		return nil, errors.New("select a space first")
	}
	account, space := l.spaces[0], l.spaces[l.selected]
	all, err := auth.ListPending()
	if err != nil {
		return nil, err
	}
	var pending []auth.PendingCreation
	for _, item := range all {
		if item.Provider == "moark" && item.AccountID == account.ID && item.Account == account.Login &&
			item.SpaceID == space.ID && item.Namespace == space.Login && item.Organization == space.Organization {
			pending = append(pending, item)
		}
	}
	return pending, nil
}

// Pending returns unresolved key creations for the selected account and space.
func (l *Login) Pending() ([]auth.PendingCreation, error) {
	return l.pendingForSelected()
}

// Recover resolves an uncertain creation only by finding the uniquely named
// key already present in the selected space. It never creates a new key.
func (l *Login) Recover(ctx context.Context, pendingID string) (string, error) {
	if l.selected < 0 || l.selected >= len(l.spaces) {
		return "", errors.New("select a space first")
	}
	pending, err := auth.ReadPending(pendingID)
	if err != nil {
		return "", err
	}
	account, space := l.spaces[0], l.spaces[l.selected]
	if pending.Provider != "moark" || pending.AccountID != account.ID || pending.Account != account.Login ||
		pending.SpaceID != space.ID || pending.Namespace != space.Login || pending.Organization != space.Organization {
		return "", errors.New("pending key belongs to another space")
	}
	keys, err := l.fetchKeys(ctx, l.selected)
	if err != nil {
		return "", err
	}
	match := -1
	for i := range keys {
		if keys[i].Name != pending.Name {
			continue
		}
		if match >= 0 {
			return "", errors.New("multiple keys match the pending name")
		}
		match = i
	}
	if match < 0 {
		return "", errors.New("no matching key found; check Moark before trying again")
	}
	l.keys = keys
	ref, err := l.Connect(ctx, match, "")
	if err != nil {
		return "", err
	}
	l.lastPendingID = pendingID
	return ref, nil
}

// CommitPending clears the pending creation record after the credential has
// been activated in global settings.
func (l *Login) CommitPending() error {
	if l.lastPendingID == "" {
		return nil
	}
	if err := auth.ForgetPending(l.lastPendingID); err != nil {
		return err
	}
	l.lastPendingID = ""
	return nil
}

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
	var pendingID string
	if createName != "" {
		if keyIndex != -1 || !strings.HasPrefix(createName, "MothX-") || len(createName) > 32 {
			return "", errors.New("invalid creation request")
		}
		pendingID, err = auth.StorePending(auth.PendingCreation{
			Provider:     "moark",
			Account:      l.spaces[0].Login,
			AccountID:    l.spaces[0].ID,
			Namespace:    space.Login,
			SpaceID:      space.ID,
			Organization: space.Organization,
			Name:         createName,
		})
		if err != nil {
			return "", err
		}
		// Match Moark's timezone-less example in China Standard Time.
		expiry := time.Now().In(time.FixedZone("UTC+8", 8*60*60)).AddDate(0, 0, 90).Truncate(time.Second)
		body, _ := json.Marshal(map[string]any{
			"name":                 createName,
			"expired_at":           expiry.Format(time.DateTime),
			"resources_grant_type": "all",
			"resources":            []int64{},
		})
		err = l.tokenRequest(ctx, space, "key.create", "POST", "", body, &result, "api_key:create")
		if err != nil {
			var response *auth.HTTPError
			if errors.As(err, &response) && (response.Status == 400 || response.Status == 422) {
				_ = auth.ForgetPending(pendingID)
			}
			return "", err
		}
		if result.ExpiresAt == 0 {
			result.ExpiresAt = expiry.UnixMilli()
		}
	} else {
		if keyIndex < 0 || keyIndex >= len(l.keys) {
			return "", errors.New("select an available key")
		}
		id := l.keys[keyIndex].ID
		err = l.tokenRequest(ctx, space, "key.detail", "GET", "/"+strconv.FormatInt(id, 10), nil, &result, "api_key:read")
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
	ref, err := binding.Store(result.APIKey)
	if err != nil {
		return "", err
	}
	if pendingID != "" {
		l.lastPendingID = pendingID
	}
	return ref, nil
}
