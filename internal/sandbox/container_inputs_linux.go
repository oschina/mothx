package sandbox

import (
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Resolve every component relative to the pinned workspace. Reject links,
// submounts and special files before reading any bytes into the archive.
func (policy filePolicy) containerInput(ctx context.Context, root *os.File, name string, remaining int64) ([]byte, bool, error) {
	if ctx.Err() != nil || !fs.ValidPath(name) || strings.Contains(name, "\\") || policy.CheckFileAccess(filepath.Join(policy.projectDir, name), false) != nil {
		return nil, false, ErrPolicyRejected
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return nil, false, ErrPolicyRejected
		}
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".key", ".pem", ".p12", ".pfx", ".kdbx", ".env":
		return nil, false, ErrPolicyRejected
	}
	switch strings.ToLower(filepath.Base(name)) {
	case "id_rsa", "id_ed25519", "id_ecdsa", "id_dsa", "kubeconfig":
		return nil, false, ErrPolicyRejected
	}
	fd, err := unix.Openat2(int(root.Fd()), name, &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_NONBLOCK | unix.O_CLOEXEC | unix.O_NOCTTY, Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV})
	if err != nil {
		return nil, false, ErrPolicyRejected
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Size > remaining {
		return nil, false, ErrPolicyRejected
	}
	data, err := io.ReadAll(io.LimitReader(file, remaining+1))
	if err != nil || int64(len(data)) != st.Size || ctx.Err() != nil {
		return nil, false, ErrPolicyRejected
	}
	return data, st.Mode&0111 != 0, nil
}
