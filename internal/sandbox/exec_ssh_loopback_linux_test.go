package sandbox

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Explicit opt-in: use a private loopback-only sshd, a disposable client and
// host identity, and a single forced Runner command for the current user.
func TestSSHTransportLoopback(t *testing.T) {
	if os.Getenv("MOTHX_TEST_SSH_LOOPBACK") != "1" {
		t.Skip("set MOTHX_TEST_SSH_LOOPBACK=1 to exercise OpenSSH locally")
	}
	// OpenSSH checks every parent of AuthorizedKeysFile for writable permissions.
	runtimeDir := fmt.Sprintf("/run/user/%d", os.Getuid())
	if info, err := os.Stat(runtimeDir); err == nil && info.IsDir() && info.Mode().Perm() == 0700 {
		t.Setenv("TMPDIR", runtimeDir)
	}
	t.Run("on-demand", func(t *testing.T) { testSSHTransport(t, nil, true) })
	t.Run("resident", func(t *testing.T) { testSSHTransport(t, new(ExecResidence), true) })
}

func loopbackSSH(t *testing.T, target SSHTarget, runner string) string {
	t.Helper()
	dir := t.TempDir()
	if !sshWorkspace.MatchString(dir) || !sshWorkspace.MatchString(os.Getenv("MOTHX_TEST_EXEC_SERVER")) {
		t.Fatal("expected simple absolute test paths")
	}
	host, client := filepath.Join(dir, "host"), filepath.Join(dir, "client")
	for _, identity := range []string{host, client} {
		if err := exec.CommandContext(t.Context(), "/usr/bin/ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", identity).Run(); err != nil {
			t.Fatal("creating disposable SSH identity:", err)
		}
	}
	if err := os.Chmod(client+".pub", 0600); err != nil {
		t.Fatal(err)
	}
	addr, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := addr.Addr().(*net.TCPAddr).Port
	addr.Close()
	public, err := os.ReadFile(host + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	known := filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(known, append([]byte(fmt.Sprintf("[127.0.0.1]:%d ", port)), public...), 0600); err != nil {
		t.Fatal(err)
	}
	user, _, _ := strings.Cut(target.Name, "@")
	config := fmt.Sprintf(`ListenAddress 127.0.0.1
Port %d
HostKey %s
AuthorizedKeysFile %s.pub
PidFile none
AllowUsers %s
AuthenticationMethods publickey
PasswordAuthentication no
KbdInteractiveAuthentication no
DisableForwarding yes
PermitTTY no
PermitUserRC no
Subsystem %s %s
ForceCommand %s
`, port, host, client, user, target.subsystem(), runner, runner)
	path := filepath.Join(dir, "sshd_config")
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	server := exec.CommandContext(t.Context(), "/usr/sbin/sshd", "-D", "-e", "-f", path)
	server.Env = []string{"PATH=/usr/bin:/bin", "LANG=C"}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		server.Process.Kill()
		server.Wait()
	})
	deadline := time.Now().Add(3 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
		if err == nil {
			conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("loopback sshd did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	return fmt.Sprintf(`/usr/bin/ssh -p %d -i '%s' -oIdentitiesOnly=yes -oIdentityAgent=none -oGlobalKnownHostsFile=/dev/null -oUserKnownHostsFile='%s' "$@"`, port, client, known)
}
