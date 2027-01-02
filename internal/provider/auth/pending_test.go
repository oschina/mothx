package auth

import (
	"os"
	"testing"

	"github.com/oschina/mothx/internal/config"
)

func TestPendingCreationRoundTrip(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	id, err := StorePending(PendingCreation{
		Provider: "moark", Account: "personal", AccountID: 1,
		Namespace: "team", SpaceID: 2, Organization: true, Name: "MothX-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	pending, err := ListPending()
	if err != nil || len(pending) != 1 || pending[0].ID != id || pending[0].Name != "MothX-test" {
		t.Fatalf("ListPending = %#v, %v", pending, err)
	}
	read, err := ReadPending(id)
	if err != nil || read.SpaceID != 2 || !read.Organization {
		t.Fatalf("ReadPending = %#v, %v", read, err)
	}
	if err := ForgetPending(id); err != nil {
		t.Fatal(err)
	}
	if pending, err := ListPending(); err != nil || len(pending) != 0 {
		t.Fatalf("pending after Forget = %#v, %v", pending, err)
	}
}

func TestForgetRemovedCredentialRefs(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	oldRef, err := (Binding{Provider: "moark", ClientID: "client", AccountID: 1, Account: "a", SpaceID: 1, Namespace: "a"}).Store("old-key")
	if err != nil {
		t.Fatal(err)
	}
	liveRef, err := (Binding{Provider: "moark", ClientID: "client", AccountID: 2, Account: "b", SpaceID: 2, Namespace: "b"}).Store("live-key")
	if err != nil {
		t.Fatal(err)
	}
	before := &config.Settings{Providers: map[string]*config.ProviderConfig{
		"moark": {CredentialRef: oldRef},
		"other": {CredentialRef: liveRef},
	}}
	after := &config.Settings{Providers: map[string]*config.ProviderConfig{
		"other": {CredentialRef: liveRef},
	}}
	if err := ForgetRemoved(before, after); err != nil {
		t.Fatal(err)
	}
	oldPath, _ := credentialPath(oldRef)
	livePath, _ := credentialPath(liveRef)
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("removed credential still present: %v", err)
	}
	if _, err := os.Stat(livePath); err != nil {
		t.Fatalf("live credential removed: %v", err)
	}
}
