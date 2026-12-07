package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDecisionResponseSuccessResolvesOnlyAfterWrite(t *testing.T) {
	a, queue := connectTestApp(t)
	setLaunchBinaryOverride(acpChildShim(t, "serve"))
	go a.connect()
	if !queue.runUntil(t, 20*time.Second, func() bool {
		return a.conn == connReady && connectAttemptsIdle(a)
	}) {
		t.Fatalf("runtime did not connect: %s", a.connErr)
	}
	a.currentSession = "s1"
	stale := &decision{client: newACPClient(nil, nil, nil), ID: json.RawMessage(`"decision-1"`), Kind: "permission"}
	a.answerDecision(stale, "allow_once")
	a.cancelDecision(stale)
	if stale.sending || stale.Resolved {
		t.Fatal("decision from a replaced connection accepted a response")
	}
	d := &decision{client: a.client(), ID: json.RawMessage(`"decision-1"`), Kind: "permission",
		Options: []decisionOption{{ID: "allow_once", Label: "允许一次"}}}
	a.appendMessage(&chatMessage{ID: "decision:decision-1", Kind: messageDecision, Decision: d})
	a.answerDecision(d, "allow_once")
	a.markRunDone("end_turn")
	if !d.sending || !queue.runUntil(t, 5*time.Second, func() bool { return !d.sending }) || !d.Resolved || d.Error != "" || d.ResolvedValue != Tf("已选择：%s", "允许一次") {
		t.Fatalf("successful response did not resolve decision: %+v", d)
	}
}

func TestFailedCancelRestoresRunningProjection(t *testing.T) {
	a, queue := connectTestApp(t)
	setLaunchBinaryOverride(acpChildShim(t, "failcancel"))
	go a.connect()
	if !queue.runUntil(t, 20*time.Second, func() bool {
		return a.conn == connReady && connectAttemptsIdle(a)
	}) {
		t.Fatalf("runtime did not connect: %s", a.connErr)
	}
	a.currentSession = "s1"
	a.running = true
	a.cancelSessionRun("s1")
	if !queue.runUntil(t, 20*time.Second, func() bool { return strings.Contains(a.status, "取消失败") }) {
		t.Fatal("cancel failure was not reported")
	}
	if !a.running {
		t.Fatal("failed cancel stranded the visible run in a non-running state")
	}
}

func TestUnsupportedProtocolVersionFailsConnection(t *testing.T) {
	a, queue := connectTestApp(t)
	setLaunchBinaryOverride(acpChildShim(t, "badprotocol"))
	go a.connect()
	if !queue.runUntil(t, 20*time.Second, func() bool {
		return a.conn == connFailed && connectAttemptsIdle(a)
	}) {
		t.Fatalf("unsupported protocol was accepted: conn=%d err=%q", a.conn, a.connErr)
	}
	if !strings.Contains(a.connErr, "协议版本不兼容") {
		t.Fatalf("unexpected protocol error: %q", a.connErr)
	}
}

func TestWriteFileAtomicReplacesAndCleansUp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prefs.json")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(path, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "new" {
		t.Fatalf("atomic replacement = %q, %v", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files were not cleaned up: %v, %v", entries, err)
	}
	if err := writeFileAtomic(filepath.Join(path, "child"), []byte("x"), 0o600); err == nil {
		t.Fatal("writing beneath a regular file must fail")
	}
}

func TestPreferencesSaveReturnsFilesystemErrors(t *testing.T) {
	a := testApp()
	blocker := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.prefsPath = filepath.Join(blocker, nativePreferencesFile)
	if err := a.saveNativePreferences(); err == nil {
		t.Fatal("preference save silently ignored a filesystem error")
	}
}

func TestReadBoundedFileEnforcesActualBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.bin")
	if err := os.WriteFile(path, []byte("123456"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readBoundedFile(path, 5); err == nil {
		t.Fatal("oversized file was not rejected")
	}
	data, err := readBoundedFile(path, 6)
	if err != nil || string(data) != "123456" {
		t.Fatalf("bounded read = %q, %v", data, err)
	}
}

func TestRepoFallbackRequiresCheckoutRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/oschina/mothx\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "native"), 0o755); err != nil {
		t.Fatal(err)
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	if got := mothxCheckoutRoot(); got != root {
		t.Fatalf("checkout root = %q, want %q", got, root)
	}
	if err := os.Remove(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	if got := mothxCheckoutRoot(); got != "" {
		t.Fatalf("untrusted directory resolved as checkout: %q", got)
	}
}

func TestMothxCheckoutRootFindsParent(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/oschina/mothx\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "native"), 0o755); err != nil {
		t.Fatal(err)
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "native", "internal")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(nested); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	if got := mothxCheckoutRoot(); got != root {
		t.Fatalf("parent checkout root = %q, want %q", got, root)
	}
}
